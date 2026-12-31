# MVP: body

## 1. ゴールと完了条件

Meta Muse / OpenAI Dots から Cloudflare Tunnel 越しに Android 端末の基本的な「知覚」と「働きかけ」を 1 回ずつ安定して呼び出せる状態を作る。

### 完了条件

- Go 単一バイナリ（Streamable HTTP MCP）が Android 上で常駐する
- Cloudflare Tunnel 経由の HTTPS エンドポイントに認証付きで到達できる
- 下記 MVP Tool がタイムアウト・エラー検証・排他制御付きで動作する
- Muse / Dots のいずれかからカスタム MCP として接続し、Tool 呼び出しが成功する
- 再起動時に `~/.termux/boot/start.sh` から自動起動する

## 2. 検証済みの前提・注意点

実機検証（Android 16 / `aarch64` / Termux `0.118.3`）で確認済みの事実。

- 動作確認済み: `termux-battery-status`, `termux-wifi-connectioninfo`, `termux-volume`, `termux-sensor`, `termux-tts-engines`, `termux-tts-speak`（stdin 渡し・実音確認済み）, `termux-camera-info`, `termux-camera-photo`（背面・前面）, `termux-microphone-record`（`aac`/`amr_wb`/`amr_nb`/`opus` のみ対応、`pcm` 非対応）, `termux-location`（`network` / `last`）, `termux-notification` / `-remove`, `termux-vibrate`, `termux-torch`
- 画面ロック時（実機検証済み）: 上記コマンドおよび `termux-notification-list` は画面ロック状態でも動作する（`termux-microphone-record` も無音にならず実音声を取得可能、`aac` デフォルトは 8kHz / 1ch）
- 不動作: `termux-speech-to-text`（非対話で `}` のみ返却）、`termux-clipboard-get`（Termux フォアグラウンド時・ロック時ともに `rc=0` で空文字。Android 10+ のクリップボード読み取り制限により `com.termux.api` から取得不可）
- 罠:
  - 権限エラーや失敗時でも終了コード `0` が返る
  - `termux-camera-photo` は失敗時に 0 バイトファイルを生成する場合がある
  - `GOOS=linux GOARCH=arm64` ビルドは Android の seccomp により `os/exec.LookPath` の `faccessat2` で `SIGSYS` クラッシュする（`GOOS=android GOARCH=arm64` が必須）
  - `persist.sys.fflag.override.settings_enable_monitor_phantom_procs` が `true`（子プロセス制限が有効）

## 3. MVP スコープ

### 3.1 対象 Tool（6 個）

| Tool | 入力 | 出力 | 備考 |
| --- | --- | --- | --- |
| `get_context` | `include_location?: bool = false` | JSON（battery, wifi, volume, location?） | 取得失敗した項目は `error` 付きで部分返却 |
| `sense` | `sensor: string`, `samples?: int = 1`（1〜5） | JSON（センサー値） | 代表センサー（`LIGHT`, `ACCELEROMETER`, `PROXIMITY`, `STEP_COUNTER` 等）を説明文に明記 |
| `look` | `camera?: "back"\|"front" = "back"`, `max_width?: int = 1024` | MCP Image（JPEG base64） | 一時ファイルは必ず削除。縮小処理を実施 |
| `speak` | `text: string`（長さ上限 1000 文字） | `{ ok: true }` | `termux-tts-speak` を stdin 渡し・タイムアウト付きで実行 |
| `notify` | `title: string`, `message: string`, `id?: string` | `{ ok: true }` | `termux-notification` を実行 |
| `attention` | `vibrate_ms?: int = 300`, `torch?: bool` | `{ ok: true }` | `torch` 省略時は変更なし、`true`/`false` で点灯/消灯 |

### 3.2 共通基盤

- **トランスポート**: Stateless Streamable HTTP MCP（`POST /mcp`、`DisableLocalhostProtection: true` で `cloudflared` 転送時の公開 `Host` ヘッダを許可）
- **認証**: Cloudflare Zero Trust（Access + Managed OAuth / DCR）に委譲。`AUTH_TOKEN` 設定時のみアプリ側 Bearer 検証を有効化
- **実行ラッパー**:
  - `exec.CommandContext` で直接実行（シェル非経由）
  - デフォルトタイムアウト（15 秒、`COMMAND_TIMEOUT` で変更可）
  - リソース別 context 対応ミューテックスによる排他制御
  - JSON `"error"` キーと生成ファイルサイズ（`> 0`）の検査
- **ヘルスチェック**: `GET /healthz`（ハードウェアには触れず `200 OK` のみ返す）

### 3.3 デプロイ構成

- Mac で `CGO_ENABLED=0 GOOS=android GOARCH=arm64` ビルド
- `scp` で Android の `~/bin/body` へ配置
- `cloudflared` で `127.0.0.1:8080` を HTTPS 公開
- 端末側の `~/.termux/boot/start.sh` から冪等に起動（環境固有のためリポジトリ外管理）

## 4. MVP 外（v2 以降）

- `listen`（録音 + 画面ロック状態での検証 + STT 連携）
- `read_notifications`（通知アクセス許可の付与が必要）
- `open_on_phone`
- `clipboard`（`get` / `set`）
- OAuth 2.1 フル対応（Muse / Dots の要件で MVP 必須になる場合は前倒し）
- 構造化ログ・メトリクス・自動アップデート

## 5. 検証計画

1. **ローカル単体・疎通**: Android 上で起動し、SSH 経由で `GET /healthz` と全 Tool の JSON-RPC 呼び出しを確認する（異常系: 不正センサー名、タイムアウト、認証なし拒否）。
2. **Cloudflare Tunnel 経由**: 外部 HTTPS URL から認証あり成功・認証なし拒否を確認する。
3. **クライアント接続**: Muse / Dots にカスタム MCP として登録し、`get_context`・`speak`・`look` を実際に呼び出す。
4. **常駐・再起動**: 端末の画面ロック状態・バッテリー最適化除外・子プロセス制限の設定を確認し、端末再起動後の自動復帰を確認する。
