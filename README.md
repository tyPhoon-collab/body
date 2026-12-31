# body

Android 端末（Termux + Termux:API）をクラウド AI エージェントの現実世界 I/O デバイスとして公開する、Go 製 Streamable HTTP MCP サーバー。

## 構成

```text
MCP Client ──(HTTPS / OAuth DCR)──▶ Cloudflare Zero Trust / Tunnel ──▶ 127.0.0.1:8080 (body) ──▶ termux-*
```

- エンドポイント: `POST /mcp`（Stateless Streamable HTTP）、`GET /healthz`
- 提供 Tool（7 種）: `get_context`, `sense`, `look`, `listen`, `speak`, `notify`, `attention`

## 開発・ビルド

ツールバージョンは [mise.toml](mise.toml)、タスク一覧は `just --list` を参照する。

```sh
just check          # 静的チェック（hk）
just fix            # 自動整形・修正（hk）
just test           # 単体テスト
just build-android  # android/arm64 静的バイナリ生成
just deploy         # android:~/bin/body へ配置
```

## 環境変数

| 変数 | 既定値 | 用途 |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8080` | リッスンアドレス |
| `AUTH_TOKEN` | 未設定 | 設定時のみ `/mcp` で Bearer 認証を有効化（Cloudflare Zero Trust 運用時は未設定） |
| `COMMAND_TIMEOUT` | `15s` | `termux-*` 実行の既定タイムアウト |
| `TMPDIR` | OS 既定 | `look` 撮影時の一時ファイル配置先 |

## ドキュメント

- [docs/PRD.md](docs/PRD.md): 背景・Tool カタログ・除外方針・非機能要件
- [docs/MVP.md](docs/MVP.md): MVP スコープ・実機検証結果・今後の拡張
