# Contributing

- Go **1.22+**, `go fmt ./...`, `go test ./...` before a PR.
- Keep the UDP wire behaviour compatible with [docs/protocol.md](docs/protocol.md) and the referenced node-goip sequence for outbound.
- For behaviour changes, add or adjust tests under `internal/protocol` or integration tests with clear comments.
- This repository favours small, reviewable diffs; avoid drive-by renames outside the scope of a change.

Module path: replace `github.com/sms-server/goip-sms` with your module path in `go.mod` and imports if you maintain a public fork.
