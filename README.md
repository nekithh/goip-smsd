# goip-smsd

[![Go 1.22](https://img.shields.io/badge/Go-1.22-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
![GitHub Actions](https://img.shields.io/badge/CI-GitHub_Actions-2088FF?logo=github-actions)

Production-style **self-hosted bridge** for **DBTek / HyberTone GoIP** gateways: receive SMS from devices over a **legacy UDP text protocol**, persist to **PostgreSQL** with a **durable spool**, expose a **key-gated HTTP API** — and **send SMS** back to the same gateways using the same vendor UDP handshake (compatible with [node-goip](https://github.com/styryl/node-goip)’s `SocketSms` client).

> **Two UDP roles (don’t mix them up):** the GoIP is configured to **push** inbound SMS to **your** server on a port you choose (often **44444**). **Outbound** is different: *your* daemon opens a **client** to the **device’s** SMS UDP port (commonly **9991** on the gateway). See [Network](#network).

```mermaid
flowchart LR
  subgraph goip[GoIP gateway]
    G[GSM / SIM]
  end
  subgraph srv[This service]
    U[UDP listener]
    S[PostgreSQL + spool]
    H[HTTP API]
  end
  G -->|RECEIVE / req| U
  U --> S
  H -->|POST /api/v1/sms| C[UDP client]
  C -->|MSG … DONE| goip
```

## Features

- **Inbound:** `req:` keep-alive → `reg:…;status:0;`, `RECEIVE:…` → `RECEIVE {id} OK` ([protocol](docs/protocol.md))
- **Outbound:** 4-step UDP handshake: `MSG` → `PASSWORD` → `SEND` → `DONE` (as implemented in reference clients)
- **Durable spool** + idempotent `recvid` in Postgres
- **Optional** device id/password allowlist
- **HTTP:** health, list inbound, **send SMS**, list outbound log

## Quick start (Docker)

```bash
cp docker-compose.example.yml docker-compose.yml
# set POSTGRES_*, GOIP_SMS_API_KEY, and (optionally) outbound env on the goip-smsd service
docker compose up -d --build
```

- Map **44444/udp** as needed (VPN, firewall) for device → server
- If you use outbound, set `GOIP_SMS_OUTBOUND_*` and ensure the **container can reach the GoIP’s IP:9991** (host network or routed LAN)

## Configuration (environment)

| Variable | Purpose |
|----------|---------|
| `BIND_HOST`, `BIND_PORT` | UDP **listen** for **inbound** from GoIP (default `:44444`) |
| `HTTP_ADDR` | HTTP (default `127.0.0.1:8080`) — use `0.0.0.0:8080` in Docker |
| `API_KEY` | Enables `/api/v1/*` when non-empty; use `Authorization: Bearer …` or `X-API-Key` |
| `DATABASE_URL` or `PG_*` | PostgreSQL |
| `SPOOL_DIR` | Spool directory |
| `AUTH_GOIP`, `ALLOWED_DEVICES` | `none` or `allowlist` |
| **Outbound (send)** | |
| `OUTBOUND_ENABLED` / `GOIP_SMS_OUTBOUND_ENABLED` | `1` / `true` to enable the sender |
| `OUTBOUND_HOST` | **GoIP LAN IP** (or DNS) — **not** the public server IP the device uses for inbound |
| `OUTBOUND_PORT` | GoIP’s SMS **listen** port (default **9991** — confirm in the device’s SMS / advanced settings) |
| `OUTBOUND_PASSWORD` | SMS / gateway password the device expects for the handshake |
| `OUTBOUND_TIMEOUT_MS` | Per-read timeout (default 8000) |

See [`.env.example`](.env.example).

## HTTP API (requires `API_KEY`)

| Method & path | Description |
|---------------|-------------|
| `GET /healthz` | Liveness: `ok`, `db_connected`, `udp_bound`, `outbound_configured` |
| `GET /api/v1/messages` | Inbound list (`limit`, `offset`, `since`, `client_id`) |
| `GET /api/v1/messages/{recvid}` | One inbound row (includes `raw`) |
| `POST /api/v1/sms` | **Send** SMS: JSON `{"to":"+380…","message":"text"}` |
| `GET /api/v1/sms/sent` | Recent outbound attempts (audit log) |

OpenAPI: [`api/openapi.yaml`](api/openapi.yaml)

## Network

1. **Inbound (GoIP → this server):** on the device, set the “SMS server” host/port to this daemon’s public IP (or WireGuard) and `BIND_PORT` (UDP).
2. **Outbound (this server → GoIP):** the daemon must be able to open UDP to `OUTBOUND_HOST:OUTBOUND_PORT` where the **GoIP itself** listens. That is often a **private** address; use VPN or host networking if the server is not on the same LAN as the GoIP.

## Build from source (Go 1.22+)

```bash
go build -o goip-smsd -ldflags "-s -w" ./cmd/goip-smsd
```

## Systemd

See [`deploy/systemd/goip-smsd.service.example`](deploy/systemd/goip-smsd.service.example).

## Security

Outbound sends **real** SMS. Lock down `HTTP_ADDR`, use a strong `API_KEY`, and never expose the management API to the public internet without TLS termination and access control. See [SECURITY.md](SECURITY.md).

## Reference implementation

The outbound sequence matches [styryl/node-goip `lib/sms/socket-sms.js`](https://github.com/styryl/node-goip/blob/master/lib/sms/socket-sms.js) (industry-typical for these gateways). Inbound behaviour matches the historical Python service this repo replaced. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## License

[MIT](LICENSE)
