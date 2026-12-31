# PRD: body

## 1. 背景と目的

クラウド上のパーソナル AI エージェント（Meta Muse / OpenAI Dots など）から、手元の Android 端末のハードウェア機能（カメラ・マイク・センサー・TTS・通知など）へ安全かつ安定してアクセスする。

Android 端末を「AI エージェントの現実世界 I/O デバイス」として扱うため、Termux + Termux:API の上に Streamable HTTP 対応の MCP サーバーを常駐させ、Cloudflare Tunnel 経由で公開する。

## 2. 対象クライアントと接続形態

- **主対象クライアント**: Meta Muse、OpenAI Dots 等のリモート MCP クライアント（クラウド側から Streamable HTTP + HTTPS で接続）
- **運用者向け管理経路**: 別系統の SSH 経路を維持する。自由な CLI 操作はこの経路に限定する。

## 3. 前提環境（実機確認済み）

| 項目 | 内容 |
| --- | --- |
| 端末 | Android 16 / `aarch64`（Termux 稼働端末） |
| 実行基盤 | Termux `0.118.3`（F-Droid）、ログインシェル `bash` |
| 連携プラグイン | `Termux:API` `0.53.0`（`versionCode:1002`）、`Termux:Boot`（`versionCode:1000`） |
| 付与済み権限 | `RECORD_AUDIO`, `CAMERA`, `ACCESS_FINE_LOCATION` |
| 公開経路 | Cloudflare Tunnel（`cloudflared`）経由の HTTPS |
| 常駐方式 | `~/.termux/boot/start.sh`（`termux-wake-lock` + `sshd` + 本サーバー + `cloudflared`） |

## 4. 設計方針

1. **エージェント志向の Tool 設計**
   - `termux-*` コマンドの 1:1 ラップにせず、「見る・聞く・状況を知る・話す・知らせる」の粒度で Tool を定義する。
   - コンテキスト消費を抑え、クラウド ⇄ 端末間の往復回数も減らす（例: `get_context` で複数状態を 1 回に集約）。
2. **Android 側の最小責務**
   - Android 側は Go 単一バイナリ（依存最小）の薄い I/O 層にとどめる。
   - 重い推論や STT（`whisper.cpp` 等）は Android 上に抱え込まず、必要に応じて外部ノード / API に委ねる。
3. **自由シェルを公開しない**
   - インターネット公開する MCP には任意コマンド実行 Tool を設けない。型付き Tool のみ公開し、被害半径と誤操作を抑える。

## 5. 機能要件（Tool カタログ）

### 5.1 知覚（Perceive）

| Tool | 役割 | 裏のコマンド | 公開区分 |
| --- | --- | --- | --- |
| `get_context` | バッテリー・充電・Wi-Fi・音量・位置（任意）を 1 回で取得 | `termux-battery-status`, `termux-wifi-connectioninfo`, `termux-volume`, `termux-location` | 標準 |
| `look` | 背面 / 前面カメラで撮影し、縮小 JPEG を返却 | `termux-camera-photo` | 標準 |
| `listen` | 秒数指定で周囲の音声を録音（上限あり） | `termux-microphone-record` | オプトイン |
| `sense` | 物理センサー値（照度・近接・加速度・歩数等）を取得 | `termux-sensor` | 標準 |
| `read_notifications` | 端末に届いた通知一覧を取得 | `termux-notification-list` | オプトイン |

### 5.2 働きかけ（Act）

| Tool | 役割 | 裏のコマンド | 公開区分 |
| --- | --- | --- | --- |
| `speak` | 音声出力（TTS） | `termux-tts-speak` | 標準 |
| `notify` | 通知（および任意でトースト）で伝える | `termux-notification`, `termux-toast` | 標準 |
| `attention` | バイブレーションやライト点滅で気づかせる | `termux-vibrate`, `termux-torch` | 標準 |
| `open_on_phone` | URL を端末のブラウザ等で開く | `termux-open-url` | 標準 |

### 5.3 受け渡し（任意）

| Tool | 役割 | 裏のコマンド | 公開区分 |
| --- | --- | --- | --- |
| `clipboard` | クリップボードの読み書き（`get` / `set`） | `termux-clipboard-get`, `termux-clipboard-set` | オプトイン |

※ `termux-tts-engines` / `termux-camera-info` / `termux-audio-info` 等のメタ情報は独立 Tool とせず、サーバー内部または Tool 説明文で扱う。

## 6. 非対象・除外方針

以下は MCP に載せない。

- 汎用シェル実行（任意コマンド実行）
- 連絡・課金・高リスク機微系: `termux-sms-*`, `termux-call-log`, `termux-telephony-call`, `termux-contact-list`
- 非対話で不安定 / UI 必須: `termux-speech-to-text`（SSH 検証で `}` のみ返却）、`termux-dialog`, `termux-fingerprint`, `termux-share`
- システム・破壊系: `termux-saf-*`, `termux-backup`, `termux-restore`, `termux-reset`, `termux-change-repo`, `termux-am*`, `termux-wifi-enable`, `termux-wake-unlock`, `termux-api-stop`, `termux-keystore`
- 端末固有・用途限定: `termux-infrared-*`, `termux-nfc`, `termux-usb`, `termux-wallpaper`

## 7. 非機能・セキュリティ要件

1. **認証**: Cloudflare Zero Trust（Access + Managed OAuth / DCR）を標準とし、必要時のみアプリ側 Bearer トークン（`AUTH_TOKEN`）を併用する。`body` 自体は `127.0.0.1` のみにバインドする。
2. **コマンド実行の安全性**: シェル（`sh -c`）を介さず `exec.Command` で引数配列を直接渡す。
3. **エラー検出**: `termux-*` は失敗時も終了コード `0` を返す。stdout JSON の `"error"` キーと生成ファイルサイズ（`> 0`）を検証し、失敗時は MCP `isError: true` を返す。
4. **タイムアウト**: すべての `termux-*` 呼び出しにコンテキストタイムアウトを設定する。
5. **排他制御**: カメラ・マイク・TTS・センサーなど競合するハードウェア操作を直列化する。
6. **ペイロード制御**: カメラ画像は長辺 `1024px` 程度に縮小して返却し、一時ファイルは必ず削除する。
7. **常駐安定性**: `termux-wake-lock` に加え、端末側のバッテリー最適化除外と Phantom Process Killer（子プロセス制限）の無効化を運用前提とする。

## 8. 以降の検討事項（v2）

- `listen` の音声返却形式（MCP `AudioContent` 直返し / 外部 STT 連携）とサンプルレート設定（画面ロック状態での録音・実音声取得は実機検証済み）
