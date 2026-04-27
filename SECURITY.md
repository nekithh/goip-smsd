# Security

- **API key:** set a long random `API_KEY`. Without it, `/api/v1` routes are not registered (inbound data is still ingested if devices can reach the UDP port).
- **Network:** the UDP **inbound** port should only be reachable from your GoIP path (VPN, firewall, allowlist). The **HTTP** listener defaults to loopback; in Docker, bind `0.0.0.0:8080` only behind a reverse proxy with TLS and auth.
- **Outbound:** `POST /api/v1/sms` initiates a real **UDP session to the GoIP** and can cause billable SMS. Do not enable outbound in untrusted networks without locking down the API.
- **Secrets:** use environment or secret managers; never commit `.env`.

Report security issues privately to the repository maintainer (adjust contact in your fork).
