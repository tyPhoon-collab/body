# AGENTS.md

Android（Termux + Termux:API）上で常駐し、Cloudflare Tunnel + Zero Trust 経由で公開する Streamable HTTP MCP サーバー。

## Context Pointers

- 新規 Tool 追加・除外範囲・長期方針: [docs/PRD.md](docs/PRD.md)
- MVP 範囲・実機検証済みの前提: [docs/MVP.md](docs/MVP.md)

## Invariants

- **Android ビルドは `GOOS=android GOARCH=arm64 CGO_ENABLED=0`**: `GOOS=linux` は Android の seccomp が `faccessat2` を `SIGSYS` で落とす。
- **`StreamableHTTPOptions` は `Stateless: true`・`DisableLocalhostProtection: true` を維持**: 再起動後のセッション切れ防止と、`cloudflared` 転送時の公開 `Host` ヘッダ通過に必須。
- **任意コマンド実行 Tool は作らない**: すべて `exec.CommandContext` の引数配列で直接実行する。
- **HTTP テスト（`internal/server`）はインメモリ `RoundTripper` を使う**: ローカルポートをバインドせずサンドボックス内で完結させる。

## Termux:API Gotchas

- `termux-*` は失敗時も終了コード `0` を返す。JSON は `termux.RunJSON`、非 JSON は `termux.CheckOutputError` で `"error"` キーを検査し、画像生成はファイルサイズ `> 0` も検査する。
- `termux-tts-speak` は先頭 `-` 誤認防止のため stdin で渡す。
- ハードウェア競合操作は `termux.Locks` で直列化する。
- Termux 上のプロセス判定は `pgrep -f "$HOME/bin/body$"` を使う（`pgrep -x body` は不一致）。

## Verification

変更後は `just check`（`hk -q check --all`）と `just test` を通す。Android 向け変更時は `just build-android` まで確認する。
