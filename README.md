# ore2ca-ocsp

[ore2ca](https://github.com/mar1mo-41414/ore2ca) 用 OCSP レスポンダ。

ore2ca で発行した証明書の失効状態をリアルタイムで応答します。

---

## これは何か

ore2ca は開発用ローカル CA ツールです。証明書の失効は `ore2ca revoke` で CRL ファイルに記録されますが、
ブラウザや HTTP クライアントが OCSP で失効確認を行う場合、このレスポンダが必要です。

> **注意**: ore2ca は開発用途のツールです。本番運用には使用しないでください。

---

## インストール

### バイナリをダウンロード

[Releases ページ](https://github.com/mar1mo-41414/ore2ca-ocsp/releases/latest)から OS に合ったアーカイブをダウンロードして `PATH` に置きます。

### go install

```bash
go install github.com/mar1mo-41414/ore2ca-ocsp@latest
```

---

## 使い方

### 前提

ore2ca でローカル CA が作成済みであること：

```bash
ore2ca init
ore2ca issue myapp.local
```

### 起動

```bash
ore2ca-ocsp
```

```
ore2ca-ocsp dev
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

# キャッシュ時間を1時間に短縮
ore2ca-ocsp -cache 1h

# ore2ca を別ディレクトリで使っている場合
ore2ca-ocsp -home /path/to/.ore2ca
```

---

## エンドポイント

| メソッド | パス | 説明 |
|---|---|---|
| `GET` | `/` | ヘルスチェック |
| `GET` | `/<base64(OCSPRequest)>` | RFC 6960 GET |
| `POST` | `/` | RFC 6960 POST |

---

## 動作確認（openssl）

```bash
# good（有効な証明書）
openssl ocsp \
  -issuer ~/.ore2ca/ca/root.crt \
  -cert ~/.ore2ca/certs/myapp.local/cert.crt \
  -url http://127.0.0.1:8888 \
  -CAfile ~/.ore2ca/ca/root.crt

# revoked（ore2ca revoke で失効させた後）
ore2ca revoke <id>
openssl ocsp \
  -issuer ~/.ore2ca/ca/root.crt \
  -cert ~/.ore2ca/certs/myapp.local/cert.crt \
  -url http://127.0.0.1:8888 \
  -CAfile ~/.ore2ca/ca/root.crt
```

---

## OCSP の仕組み（概要）

```
クライアント                 ore2ca-ocsp
    │                            │
    │── OCSPリクエスト(DER) ──→  │
    │   (証明書シリアル番号を含む) │
    │                            │── ~/.ore2ca/certs/*/meta.json を検索
    │                            │
    │ ←── OCSPレスポンス(DER) ──│
    │   (good / revoked / unknown)│
    │   CA秘密鍵で署名済み        │
```

1. クライアントが証明書のシリアル番号を含む OCSP リクエストを送信
2. ore2ca-ocsp が `~/.ore2ca/certs/` 以下の `meta.json` を検索
3. `revoked: true` なら `revoked`、存在すれば `good`、不明なら `unknown` を返す
4. CA の秘密鍵（`~/.ore2ca/ca/root.key`）で署名して返送

---

## 失効状態の反映タイミング

`ore2ca revoke <id>` を実行すると即座に `meta.json` が更新されます。
ore2ca-ocsp は**リクエストごとにファイルを読むため、再起動不要**で失効が反映されます。

---

## ライセンス

MIT
