# CLI Commands & Environment Reference

Portcullis v4 ships as a single `portcullis` binary with strict configuration precedence:

`built-in defaults < YAML config (--config) < PORTCULLIS_* environment variables`

## Subcommands

| Command | Purpose | Key Flags |
| :--- | :--- | :--- |
| `portcullis serve` | Run control plane HTTP server, scheduler, SSE hub, and embedded Web UI | `--config`, `--listen`, `--bootstrap-admin-password-file` |
| `portcullis reset-admin-password` | Reset locked built-in `admin` password out-of-band (also `--reset-admin-password`) | `--config` |
| `portcullis version` | Print build version, commit, OS/arch, and Go version | None |

## Key `PORTCULLIS_*` Environment Variables

| Variable | Description |
| :--- | :--- |
| `PORTCULLIS_ENVIRONMENT` | Runtime mode (`development` or `production`; required for non-loopback listen) |
| `PORTCULLIS_SERVER_LISTEN_ADDRESS` | Listen address (default `127.0.0.1:8080`, container `0.0.0.0:8080`) |
| `PORTCULLIS_TRUSTED_PROXIES` | Comma-separated trusted reverse proxy IPs / CIDRs |
| `PORTCULLIS_META_MYSQL_DSN` | **Required**: MySQL metadata DSN (`tls=true` or a registered CA config in production) |
| `PORTCULLIS_KEY_PROVIDER_KIND` / `PATH` | AEAD keyring provider (`file`) and path to `keyring.json` |
| `PORTCULLIS_SESSION_COOKIE_NAME` / `SECURE` | Session cookie name (`portcullis_session`) and HTTPS `Secure` flag |
| `PORTCULLIS_LOGGING_LEVEL` / `FORMAT` | Structured logging level (`info`) and format (`json` / `console`) |
| `PORTCULLIS_OBSERVABILITY_SERVICE_NAME` / `DEPLOYMENT_ID` / `INSTANCE_ID` | Service telemetry identifiers |
| `PORTCULLIS_ALLOW_LOOPBACK_TARGETS` | Dev-only loopback target override (rejected at startup in `production`) |
