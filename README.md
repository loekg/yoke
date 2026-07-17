# Yoke

A simple, clean S3 client for MinIO and other S3-compatible storage.
One yoke, many buckets: store multiple connection profiles and switch
between them with one click. Secret keys live in the OS keychain, not
in config files.

Built with [Wails](https://wails.io) (Go + Svelte), runs on macOS,
Windows and Linux.

## AI disclaimer

Yoke is developed by [devnomads](https://devnomads.nl) with
substantial AI assistance: most of the code in this repository was
written by Claude (Anthropic) working under human direction, and is
reviewed and tested before release.

## Development

Requirements: Go 1.25+, Node 20+, and the Wails CLI
(`go install github.com/wailsapp/wails/v2/cmd/wails@latest`).

- `wails dev` runs the app with hot reload
- `wails build` produces a production binary in `build/bin`

On Linux the `webkit2gtk` package is required at runtime.

## Testing against a live bucket

An env-gated live-connection test is available:

```sh
YOKE_TEST_ENDPOINT=https://store01.example.com \
YOKE_TEST_ACCESS_KEY=... \
YOKE_TEST_SECRET_KEY=... \
YOKE_TEST_BUCKET=mybucket \
go test -count=1 -run TestProbe -v ./internal/s3
```
