# Contributing

Thanks for your interest in scrcpy-studio.

## Development setup

- Go 1.26+ (see the badge in `README.md`)
- On Linux, the Fyne UI needs X11/GL development headers:
  `libgl1-mesa-dev xorg-dev libgtk-3-dev libxxf86vm-dev pkg-config`
- Optional, to embed scrcpy binaries in a local build:
  `./scripts/fetch-scrcpy.sh linux-amd64` (downloads the official
  Genymobile release and verifies its SHA256 checksums). Without it the
  app falls back to a system `scrcpy` on `PATH`.

## Checks before sending a PR

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./cmd/scrcpy-studio
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

CI runs the same checks on Linux and Windows.

## Notes

- Add UI strings to every language bundle in `internal/i18n/i18n.go`.
  The i18n tests fail on missing or orphan keys in any supported language.
- Please do not commit the fetched binaries under
  `internal/bundle/third_party/scrcpy/<platform>/`: they are gitignored
  and fetched by the script/CI instead.
- Security issues: see `SECURITY.md` — please report privately, not in a
  public issue or PR.
