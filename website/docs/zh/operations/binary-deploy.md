# 二进制与独立 MySQL 手动部署

如果你的生产环境已有高可用 MySQL 8.4 集群（云 RDS / MGR / 自建主从），不希望通过 Docker Compose 运行内置数据库，可以采用单二进制 `portcullis` + `systemd` 方式直接部署。

## 1. 准备 MySQL 8.4 元数据库

元数据全部存放在一个 MySQL schema 中。生产环境要求 DSN 使用证书校验的 TLS（`tls=true` 或注册过的 CA 配置），否则配置加载失败关闭。

以管理员连接 MySQL，创建库与运行账号：

```sql
-- 请将密码替换为高强度随机密码
CREATE DATABASE portcullis CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER 'portcullis'@'%' IDENTIFIED BY 'STRONG_APP_PASS';
GRANT SELECT, INSERT, UPDATE, DELETE ON portcullis.* TO 'portcullis'@'%';
```

## 2. 生成六用途 AEAD 密钥环（`keyring.json`）

Portcullis v4 使用分域密钥环保护凭据、工单 SQL、游标与脱敏映射。密钥文件权限必须严格限制为 `0400` 或 `0440`（更宽权限启动会直接失败关闭）。

```bash
sudo mkdir -p /etc/portcullis/secrets /etc/portcullis/tls
sudo useradd --system --no-create-home --shell /usr/sbin/nologin portcullis

# 一次性生成 6 组独立 256-bit 随机密钥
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

:::warning 牢记 `deployment_id`
`deployment_id` 会参与每一条密文的 AES-256-GCM AAD 校验，一旦投入使用**不可更改**；请立即将 `keyring.json` 加密备份到企业 KMS / 保险库。
:::

## 3. 导入元数据 Schema

从 [GitHub Releases](https://github.com/acorndb/portcullis/releases) 下载对应架构的发行包（含 `portcullis` 二进制与 `db/mysql/schema.sql`）解压至 `/opt/portcullis/`。

schema 采用 `create table if not exists`，可重复执行：

```bash
mysql --host mysql.internal.example.com --user portcullis --password='STRONG_APP_PASS' \
  --ssl-mode=VERIFY_IDENTITY portcullis < /opt/portcullis/db/mysql/schema.sql
```

## 4. 编写运行时配置文件 `/etc/portcullis/config.yaml`

配置解析使用严格模式（出现未知字段直接启动报错），以下字段均与后端源码 `backend/internal/config/config.go` 一一对应：

```yaml
environment: production

server:
  listen_address: 127.0.0.1:8080
  shutdown_grace_seconds: 20
  read_header_timeout_seconds: 10
  read_timeout_seconds: 60
  write_timeout_seconds: 120
  idle_timeout_seconds: 120

# 唯一元数据库：身份、数据库目录、工单等全部域。
# 生产模式要求 tls=true 或注册过的 CA 配置（证书校验）。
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
  instance_id: node-01

session:
  cookie_name: portcullis_session
  # 生产必须走 HTTPS 反代并设为 true
  secure: true

key_provider:
  kind: file
  path: /etc/portcullis/secrets/keyring.json

trusted_proxies:
  - 127.0.0.1/32
  - 10.0.0.0/8
```

设置文件权限与一次性初始管理员密码文件（至少 12 位，仅在用户表为空时生效，引导完可删除该文件）：

```bash
sudo chown portcullis:portcullis /etc/portcullis/config.yaml
sudo chmod 0600 /etc/portcullis/config.yaml

printf '%s\n' 'YourStrongAdmin@2026!' | sudo tee /etc/portcullis/secrets/admin-password >/dev/null
sudo chown portcullis:portcullis /etc/portcullis/secrets/admin-password
sudo chmod 0400 /etc/portcullis/secrets/admin-password
```

## 5. 配置 `systemd` 托管服务

```ini
# /etc/systemd/system/portcullis.service
[Unit]
Description=Portcullis v4 Database Governance Control Plane
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=portcullis
Group=portcullis
WorkingDirectory=/opt/portcullis
ExecStart=/opt/portcullis/portcullis serve \
  --config /etc/portcullis/config.yaml \
  --bootstrap-admin-password-file /etc/portcullis/secrets/admin-password
Restart=on-failure
RestartSec=5s
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/tmp

[Install]
WantedBy=multi-user.target
```

启动并核验健康探针：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now portcullis
sudo journalctl -u portcullis -n 50 --no-pager

curl -i http://127.0.0.1:8080/api/v4/health/ready
```

看到 `HTTP 200` 后，按 [Docker Compose 指南中的 Nginx 配置](/guide/quick-start#4-生产-https-反向代理nginx-必配-sse-参数) 挂载 HTTPS 反代即可对外服务。
