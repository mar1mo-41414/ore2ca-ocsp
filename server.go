package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/ocsp"
)

type server struct {
	addr     string
	store    *ore2caStore
	cacheTTL time.Duration
	caCert   *x509.Certificate
	caKey    *ecdsa.PrivateKey
}

func newServer(addr, home string, cacheTTL time.Duration) (*server, error) {
	st, err := newStore(home)
	if err != nil {
		return nil, err
	}

	caCert, caKey, err := st.loadCA()
	if err != nil {
		return nil, err
	}

	return &server{
		addr:     addr,
		store:    st,
		cacheTTL: cacheTTL,
		caCert:   caCert,
		caKey:    caKey,
	}, nil
}

func (s *server) listenAndServe() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleOCSP)
	return http.ListenAndServe(s.addr, mux)
}

// handleOCSP handles both RFC 6960 GET and POST OCSP requests.
//
// POST /
//
//	Content-Type: application/ocsp-request
//	Body: DER-encoded OCSPRequest
//
// GET /<base64(DER-encoded OCSPRequest)>
//
//	RFC 6960 Appendix A
func (s *server) handleOCSP(w http.ResponseWriter, r *http.Request) {
	var reqDER []byte

	switch r.Method {
	case http.MethodPost:
		var err error
		reqDER, err = io.ReadAll(io.LimitReader(r.Body, 8192))
		if err != nil {
			s.writeError(w, ocsp.MalformedRequestErrorResponse)
			return
		}

	case http.MethodGet:
		// RFC 6960 A.1: path after base URL is base64-encoded DER
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			// health check
			w.WriteHeader(http.StatusOK)
			fmt.Fprintf(w, "ore2ca-ocsp %s — OCSP レスポンダ稼働中\n", version)
			return
		}
		// Try standard base64, then URL-safe, then raw URL-safe
		var err error
		for _, enc := range []*base64.Encoding{
			base64.StdEncoding,
			base64.URLEncoding,
			base64.RawURLEncoding,
		} {
			reqDER, err = enc.DecodeString(path)
			if err == nil {
				break
			}
		}
		if err != nil {
			s.writeError(w, ocsp.MalformedRequestErrorResponse)
			return
		}

	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	ocspReq, err := ocsp.ParseRequest(reqDER)
	if err != nil {
		log.Printf("[WARN] OCSPリクエスト解析失敗: %v", err)
		s.writeError(w, ocsp.MalformedRequestErrorResponse)
		return
	}

	template, err := s.buildResponse(ocspReq.SerialNumber)
	if err != nil {
		log.Printf("[ERROR] レスポンス構築失敗 serial=%s: %v", ocspReq.SerialNumber, err)
		s.writeError(w, ocsp.InternalErrorErrorResponse)
		return
	}

	// CA が OCSP 応答に直接署名（responderCert = issuer = caCert）
	respDER, err := ocsp.CreateResponse(s.caCert, s.caCert, *template, s.caKey)
	if err != nil {
		log.Printf("[ERROR] OCSP署名失敗 serial=%s: %v", ocspReq.SerialNumber, err)
		s.writeError(w, ocsp.InternalErrorErrorResponse)
		return
	}

	log.Printf("[OCSP] %s serial=%-6s → %s", r.Method, ocspReq.SerialNumber, statusLabel(template.Status))

	w.Header().Set("Content-Type", "application/ocsp-response")
	w.Header().Set("Cache-Control", fmt.Sprintf("max-age=%d, public", int(s.cacheTTL.Seconds())))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respDER)
}

func (s *server) buildResponse(serial *big.Int) (*ocsp.Response, error) {
	now := time.Now()
	template := &ocsp.Response{
		SerialNumber: serial,
		ThisUpdate:   now,
		NextUpdate:   now.Add(s.cacheTTL),
		Status:       ocsp.Unknown,
	}

	meta, err := s.store.findBySerial(serial)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		// シリアルが見つからない → Unknown（エラーではない）
		return template, nil
	}

	if meta.Revoked {
		template.Status = ocsp.Revoked
		template.RevokedAt = meta.RevokedAt
		template.RevocationReason = ocsp.Unspecified
	} else {
		template.Status = ocsp.Good
	}

	return template, nil
}

func (s *server) writeError(w http.ResponseWriter, errResp []byte) {
	w.Header().Set("Content-Type", "application/ocsp-response")
	w.WriteHeader(http.StatusOK) // RFC 6960: HTTP 200 even for OCSP errors
	_, _ = w.Write(errResp)
}

func statusLabel(st int) string {
	switch st {
	case ocsp.Good:
		return "good"
	case ocsp.Revoked:
		return "revoked"
	default:
		return "unknown"
	}
}
