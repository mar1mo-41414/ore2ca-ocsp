# ore2ca-ocsp

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8)](https://go.dev)
[![license](https://img.shields.io/badge/license-MIT-green)](LICENSE)

[ore2ca](https://github.com/mar1mo-41414/ore2ca) 用 OCSP レスポンダ。

ore2ca で発行・失効した証明書の状態を、RFC 6960 に準拠してリアルタイムで応答します。

---

## これは何か

ore2ca はローカル開発専用の CA ツールです。  
`ore2ca revoke` で証明書を失効させると CRL ファイル（`crl.pem`）が更新されますが、
ブラウザや HTTP クライアントが **OCSP** で失効確認を行う場合は、このレスポンダが必要です。

ore2ca 本体には同梱していません。  
ore2ca の目的はあくまで「開発用の俺俺証明局」であり、OCSP は必須ではないためです。  
必要なときだけ起動する、という使い方を想定しています。

> **注意**: ore2ca / ore2ca-ocsp はいずれも開発用途のツールです。本番運用には使用しないでください。

---

## インストール

### バイナリをダウンロード

[Releases ページ](https://github.com/mar1mo-41414/ore2ca-ocsp/releases/latest) から OS に合ったアーカイブをダウンロードして `PATH` に置きます。

| ファイル名 | 対象 |
|---|---|
| `ore2ca-ocsp_vX.Y_darwin_arm64.tar.gz` | macOS Apple Silicon |
| `ore2ca-ocsp_vX.Y_darwin_amd64.tar.gz` | macOS Intel |
| `ore2ca-ocsp_vX.Y_linux_amd64.tar.gz` | Linux x86_64 |
| `ore2ca-ocsp_vX.Y_linux_arm64.tar.gz` | Linux ARM64 |
| `ore2ca-ocsp_vX.Y_windows_amd64.zip` | Windows x64 |

### go install

```bash
go install github.com/mar1mo-41414/ore2ca-ocsp@latest
```

---

## 使い方

### 前提

ore2ca でローカル CA と証明書が作成済みであること：

```bash
ore2ca init
ore2ca issue myapp.local
```

### 起動

```bash
ore2ca-ocsp
```

```
ore2ca-ocsp v0.1.0
OCSP レスポンダ起動: http://127.0.0.1:8888
ore2ca ホーム:       /Users/you/.ore2ca
CA:                  Ore2CA Local Root CA
NextUpdate(cache):   24h0m0s
─────────────────────────────────────────
```

### オプション

| フラグ | デフォルト | 説明 |
|---|---|---|
| `-addr` | `127.0.0.1:8888` | 待受アドレス (host:port) |
| `-home` | `~/.ore2ca` | ore2ca データディレクトリ |
| `-cache` | `24h` | OCSP レスポンスの有効期間（NextUpdate） |
| `-version` | - | バージョン表示 |

```bash
# 外部からのアクセスを許可する場合
ore2ca-ocsp -addr 0.0.0.0:8888

# キャッシュ時間を1時間に短縮（失効をより早く伝搬させたい場合）
ore2ca-ocsp -cache 1h

# ore2ca のデータディレクトリをデフォルト以外にしている場合
ore2ca-ocsp -home /path/to/.ore2ca
```

---

## エンドポイント

| メソッド | パス | 説明 |
|---|---|---|
| `GET` | `/` | ヘルスチェック |
| `GET` | `/<base64(OCSPRequest)>` | RFC 6960 Appendix A — GET |
| `POST` | `/` | RFC 6960 — POST |

---

## 動作確認

実際の動作ログです。

### 1. 証明書を発行

```bash
ore2ca issue demo.local --san 192.168.1.100
# ✓ 証明書発行完了  ID: 0008  有効期限: 2028-09-04
```

### 2. 発行直後は `good`

```bash
openssl ocsp \
  -issuer  ~/.ore2ca/ca/root.crt \
  -cert    ~/.ore2ca/certs/demo.local/cert.crt \
  -url     http://127.0.0.1:8888 \
  -CAfile  ~/.ore2ca/ca/root.crt
```

```
Serial Number: 08
Cert Status: good
This Update: Jun  2 11:39:03 2026 GMT
Next Update: Jun  3 11:39:03 2026 GMT
```

### 3. 失効させる

```bash
ore2ca revoke 0008
# ✓ 証明書を失効させました: ID=0008, ドメイン=demo.local
# CRL: ~/.ore2ca/ca/crl.pem
```

### 4. 再起動なしで即座に `revoked`

```bash
openssl ocsp \
  -issuer  ~/.ore2ca/ca/root.crt \
  -cert    ~/.ore2ca/certs/demo.local/cert.crt \
  -url     http://127.0.0.1:8888 \
  -CAfile  ~/.ore2ca/ca/root.crt
```

```
Serial Number: 08
Cert Status: revoked
Revocation Time: Jun  2 11:39:08 2026 GMT
This Update: Jun  2 11:39:12 2026 GMT
Next Update: Jun  3 11:39:12 2026 GMT
```

---

## OCSP の仕組み（概要）

```
クライアント                   ore2ca-ocsp
    │                               │
    │── OCSPリクエスト(DER) ──────→ │
    │   シリアル番号を含む           │── ~/.ore2ca/certs/*/meta.json を検索
    │                               │
    │ ←── OCSPレスポンス(DER) ─────│
    │   good / revoked / unknown    │
    │   CA 秘密鍵で署名済み          │
```

1. クライアントが証明書のシリアル番号を含む OCSP リクエストを送信
2. ore2ca-ocsp が `~/.ore2ca/certs/` 以下の `meta.json` を検索
3. `revoked: true` なら **revoked**、見つかれば **good**、不明なら **unknown** を返す
4. CA の秘密鍵（`~/.ore2ca/ca/root.key`）で署名して返送

CA が OCSP レスポンスに直接署名するため、別途 OCSP 署名証明書は不要です。

---

## 失効の即時反映について

`ore2ca revoke` を実行すると即座に `meta.json` の `revoked` フラグが更新されます。  
ore2ca-ocsp は**リクエストごとにファイルを読み直す**ため、**再起動不要**で失効が反映されます。

---

## ライセンス

MIT
