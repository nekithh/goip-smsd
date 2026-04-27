# Architecture

## Process model

A single binary (`goip-smsd`) runs:

- **UDP server** on `BIND_HOST:BIND_PORT` for GoIP → server traffic (`req` / `RECEIVE`).
- **HTTP server** for `/healthz` and `/api/v1/*` (if `API_KEY` is set).
- **PostgreSQL** connection pool; migrations applied at startup (embedded SQL under `internal/storage/migrations`).

## Packages

| Path | Role |
|------|------|
| `internal/protocol` | Parse inbound datagrams; build outbound line-oriented messages |
| `internal/udp` | Read loop, replies, spool flush every 10th `req` (legacy parity) |
| `internal/sender` | **Outbound** — UDP **client** to the GoIP’s listen address |
| `internal/storage` | Spool, inbound/outbound SQL |
| `internal/httpserver` | REST handlers + API key middleware |
| `cmd/goip-smsd` | Wiring, config, shutdown |

## Why two different UDP directions?

- **Server socket (inbound):** the gateway is configured to **send** keep-alives and `RECEIVE` to your public or VPN address.
- **Client socket (outbound):** the gateway **listens** on its own port (device firmware default often **9991**). Your app must act as a UDP **client** to that address to complete the `MSG`…`DONE` submit sequence. This is not the same as `BIND_PORT`.

## References

- [docs/protocol.md](protocol.md) — message formats
- [styryl/node-goip](https://github.com/styryl/node-goip) — JavaScript reference for outbound UDP
