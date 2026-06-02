package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"os/user"
	"path/filepath"
	"time"
)

// certMeta mirrors ore2ca's store.CertMeta (read-only).
type certMeta struct {
	Serial    string    `json:"serial"`
	Domain    string    `json:"domain"`
	Revoked   bool      `json:"revoked"`
	RevokedAt time.Time `json:"revoked_at,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ore2caStore provides read-only access to ore2ca's data directory.
type ore2caStore struct {
	home string
}

func newStore(home string) (*ore2caStore, error) {
	if home == "" {
		var err error
		home, err = defaultHome()
		if err != nil {
			return nil, err
		}
	}
	if _, err := os.Stat(home); err != nil {
		return nil, fmt.Errorf("ore2ca ホームディレクトリが見つかりません: %s\n"+
			"先に `ore2ca init` を実行してください", home)
	}
	return &ore2caStore{home: home}, nil
}

func (s *ore2caStore) String() string { return s.home }

func (s *ore2caStore) loadCA() (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certPath := filepath.Join(s.home, "ca", "root.crt")
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, fmt.Errorf("CA証明書の読み込み失敗 (%s): %w", certPath, err)
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, nil, fmt.Errorf("CA証明書のPEMデコード失敗")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("CA証明書の解析失敗: %w", err)
	}

	keyPath := filepath.Join(s.home, "ca", "root.key")
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("CA秘密鍵の読み込み失敗 (%s): %w", keyPath, err)
	}
	block, _ = pem.Decode(keyPEM)
	if block == nil {
		return nil, nil, fmt.Errorf("CA秘密鍵のPEMデコード失敗")
	}
	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("CA秘密鍵の解析失敗: %w", err)
	}

	return cert, key, nil
}

// findBySerial scans ~/.ore2ca/certs/*/meta.json and returns the cert whose
// serial matches. Returns nil (no error) when the serial is not found (→ Unknown).
func (s *ore2caStore) findBySerial(serial *big.Int) (*certMeta, error) {
	certsDir := filepath.Join(s.home, "certs")
	entries, err := os.ReadDir(certsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("certs ディレクトリの読み込み失敗: %w", err)
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(certsDir, e.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var meta certMeta
		if err := json.Unmarshal(data, &meta); err != nil {
			continue
		}
		n := new(big.Int)
		n.SetString(meta.Serial, 10)
		if n.Cmp(serial) == 0 {
			return &meta, nil
		}
	}
	return nil, nil // not found → Unknown
}

func defaultHome() (string, error) {
	if sudoUser := os.Getenv("SUDO_USER"); sudoUser != "" {
		if u, err := user.Lookup(sudoUser); err == nil {
			return filepath.Join(u.HomeDir, ".ore2ca"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ore2ca"), nil
}
