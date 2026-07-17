# Yoke roadmap

## Deferred: code signing (decided 2026-07-17: not for now)

- macOS: Apple Developer Program ($99/yr), sign + notarize in the
  GitHub Actions macos job via repo secrets
- Windows: Azure Trusted Signing (~$10/mo) or SignPath (free for
  OSS, we qualify); OV token certs are the fallback
- Linux: GPG-signed checksums file on releases (free, no cert)

## Milestone 4: distribution (next)

- Windows build (cross-compile from macOS, likely works: no cgo)
- Linux build (needs CI or Docker: cgo against webkit2gtk)
- GitLab CI pipeline producing binaries for all three platforms
- App icon (replace default Wails icon)
- Version number in build (ldflags)
- Route frontend backend-calls through one `api.ts` seam
  (preparation for the web version below, nearly free to do now)

## Later: hosted web version (storage.infrapod.nl)

Same Svelte UI served from a container; customers use Yoke locally
or in the browser with the same look and feel.

- Profiles/credentials live in a server-side session only (memory or
  Redis keyed by cookie, TTL + explicit disconnect). Never persisted:
  avoids becoming a credential vault.
- Control plane (list, delete, rename, presign, folder stats) runs in
  the container; reuses `internal/s3` unchanged.
- Data plane goes browser <-> MinIO directly via presigned GET/PUT so
  bytes never proxy through the container. Requires CORS headers for
  the storage.infrapod.nl origin on haproxy/MinIO.
- Scope v1 to: browse, download, share links, manage (delete/rename/
  new folder) and small uploads. Punt multi-GB resumable multipart
  uploads to desktop Yoke ("for large uploads use the desktop app").
- Hardening: rate limiting, restrict endpoints to
  *.buckets.infrapod.nl, session TTL. An open credential-testing
  endpoint is a brute-force oracle otherwise.
- Accepted trade-off: this makes Yoke a run-forever service with
  uptime/patching/incident duties, unlike the zero-ops desktop app.
