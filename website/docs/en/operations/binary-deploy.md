# Binary & Standalone MySQL Deployment

Deploy the single `portcullis` binary directly with `systemd` against an existing HA MySQL 8.4 cluster (RDS / MGR / self-managed).

## 1. Create the Metadata Database and Runtime User

All metadata lives in one MySQL schema. Production requires a certificate-verifying DSN (`tls=true` or a registered CA config); otherwise configuration loading fails closed.

```sql
CREATE DATABASE portcullis CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER 'portcullis'@'%' IDENTIFIED BY 'STRONG_APP_PASS';
GRANT SELECT, INSERT, UPDATE, DELETE ON portcullis.* TO 'portcullis'@'%';
```

## 2. Generate 6-Purpose `keyring.json` (`0400` / `0440` required)

```bash
sudo mkdir -p /etc/portcullis/secrets
sudo useradd --system --no-create-home --shell /usr/sbin/nologin portcullis

NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)
gen_key() { head -c 32 /dev/urandom | base64 | tr -d '\n'; }

sudo tee /etc/portcullis/secrets/keyring.json >/dev/null <<EOF
{
  "contract_version": 1,
  "deployment_id": "portcullis-prod-01",
  "keys": [
    {"key_id": "prod-k1-payload",  "purpose": "payload",               "status": "encrypt_decrypt", "created_at": "${NOW}", "key_base64": "$(gen_key)"},
    {"key_id": "prod-k1-sql-fp",   "purpose": "sql_fingerprint",       "status": "encrypt_decrypt", "created_at": "${NOW}", "key_base64": "$(gen_key)"},
    {"key_id": "prod-k1-identity", "purpose": "identifier_token",      "status": "encrypt_decrypt", "created_at": "${NOW}", "key_base64": "$(gen_key)"},
    {"key_id": "prod-k1-settings", "purpose": "settings_impact_token", "status": "encrypt_decrypt", "created_at": "${NOW}", "key_base64": "$(gen_key)"},
    {"key_id": "prod-k1-oidc",     "purpose": "oidc_state",            "status": "encrypt_decrypt", "created_at": "${NOW}", "key_base64": "$(gen_key)"},
    {"key_id": "prod-k1-affinity", "purpose": "cursor_affinity",       "status": "encrypt_decrypt", "created_at": "${NOW}", "key_base64": "$(gen_key)"}
  ]
}
EOF
sudo chown portcullis:portcullis /etc/portcullis/secrets/keyring.json
sudo chmod 0400 /etc/portcullis/secrets/keyring.json
```

## 3. Apply the Recorded Schema

```bash
mysql --host mysql.internal.example.com --user portcullis --password='STRONG_APP_PASS' \
  --ssl-mode=VERIFY_IDENTITY portcullis < /opt/portcullis/db/mysql/schema.sql
```

`db/mysql/schema.sql` uses `create table if not exists`, so it is safe to re-run.

## 4. Runtime `/etc/portcullis/config.yaml` & `systemd` Unit

```yaml
environment: production
server:
  listen_address: 127.0.0.1:8080
  shutdown_grace_seconds: 20
metadata_mysql:
  dsn: "portcullis:STRONG_APP_PASS@tcp(mysql.internal.example.com:3306)/portcullis?parseTime=true&charset=utf8mb4&tls=true"
  max_open_conns: 20
  max_idle_conns: 5
logging:
  level: info
  format: json
observability:
  service_name: portcullis
  deployment_id: portcullis-prod-01
session:
  cookie_name: portcullis_session
  secure: true
key_provider:
  kind: file
  path: /etc/portcullis/secrets/keyring.json
trusted_proxies:
  - 127.0.0.1/32
```

Start with `/opt/portcullis/portcullis serve --config /etc/portcullis/config.yaml --bootstrap-admin-password-file /etc/portcullis/secrets/admin-password`, verify `GET /api/v4/health/ready`, and place behind HTTPS Nginx with `proxy_buffering off` on `/api/v4/events/stream`.
