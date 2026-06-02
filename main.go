package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"
)

// version is set by ldflags at build time.
var version = "dev"

func main() {
	var (
		addr        = flag.String("addr", "127.0.0.1:8888", "待受アドレス (host:port)")
		home        = flag.String("home", "", "ore2ca データディレクトリ（省略時: ~/.ore2ca）")
		cacheTTL    = flag.Duration("cache", 24*time.Hour, "OCSPレスポンスの有効期間（NextUpdate）")
		showVersion = flag.Bool("version", false, "バージョンを表示して終了")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "ore2ca-ocsp %s — ore2ca 用 OCSP レスポンダ\n\n", version)
		fmt.Fprintf(os.Stderr, "使い方:\n  ore2ca-ocsp [オプション]\n\nオプション:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
エンドポイント:
  GET  http://<addr>/              ヘルスチェック
  GET  http://<addr>/<base64req>   RFC 6960 GET
  POST http://<addr>/              RFC 6960 POST

使用例:
  ore2ca-ocsp
  ore2ca-ocsp -addr 0.0.0.0:8888
  ore2ca-ocsp -cache 1h
  ore2ca-ocsp -home /custom/.ore2ca
`)
	}
	flag.Parse()

	if *showVersion {
		fmt.Printf("ore2ca-ocsp %s\n", version)
		os.Exit(0)
	}

	srv, err := newServer(*addr, *home, *cacheTTL)
	if err != nil {
		log.Fatalf("起動失敗: %v", err)
	}

	fmt.Printf("ore2ca-ocsp %s\n", version)
	fmt.Printf("OCSP レスポンダ起動: http://%s\n", *addr)
	fmt.Printf("ore2ca ホーム:       %s\n", srv.store)
	fmt.Printf("CA:                  %s\n", srv.caCert.Subject.CommonName)
	fmt.Printf("NextUpdate(cache):   %s\n", srv.cacheTTL)
	fmt.Println("─────────────────────────────────────────")

	log.Fatal(srv.listenAndServe())
}
