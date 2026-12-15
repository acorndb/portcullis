# conf/ — 本地开发与测试配置

仓库内集中存放开发/测试用的配置文件，避免散落在 `~/.portcullis-dev`、`/tmp` 等位置。
**这里的凭据和密钥仅用于本地开发，禁止用于任何共享或生产环境。**

## 目录

```
conf/
  dev/
    serve.yaml          # portcullis serve
    keyring.json        # AEAD 开发密钥（dev-only，勿复用）
    admin-password      # 首次启动内置 admin 的密码
  test/
    integration.env     # 后端 integration 测试所需的 MySQL / Redis 环境变量
```

## 端口约定

| 服务 | 地址 |
|---|---|
| MySQL 元数据库 | `127.0.0.1:33069` |
| Redis（任务队列） | `127.0.0.1:63790` |
| serve | `127.0.0.1:8080` |

Redis 使用 63790 而不是 6379，避免和机器上其他项目的 Redis 冲突。

## 使用

```bash
# 一键起 MySQL + Redis + serve + Vite
bash scripts/dev_up.sh --build
```

`scripts/dev_up.sh` 默认读取 `conf/dev/serve.yaml`，日志写到 `~/.portcullis-dev/backend.log`。

单独运行：

```bash
./bin/portcullis serve --config conf/dev/serve.yaml
```

`key_provider.path` 使用相对仓库根目录的 `conf/dev/keyring.json`。
keyring 加载器要求文件权限为 `0400`/`0440`，而 git 检出是 `0644`，因此：

- `scripts/dev_up.sh` 会把 keyring 复制到 `~/.portcullis-dev/keyring.json` 并 `chmod 400`，
  通过 `PORTCULLIS_KEY_PROVIDER_PATH` 覆盖使用；
- 手动单独运行二进制时，请自行 `chmod 400 conf/dev/keyring.json`，或覆盖
  `PORTCULLIS_KEY_PROVIDER_PATH` 指向一个 0400 的副本。

## 覆盖

所有叶子字段都可以用 `PORTCULLIS_*` 环境变量覆盖，例如指向已有的本地容器：

```bash
PORTCULLIS_META_MYSQL_DSN='portcullis:...@tcp(127.0.0.1:33069)/portcullis_v4?parseTime=true' \
./bin/portcullis serve --config conf/dev/serve.yaml
```

## 注意

- 升级旧库：`t_sql_diagnostics_statements.portcullis_fingerprint` 已改名为
  `portcullis_fingerprint`，指纹算法版本同步升到 `portcullis-fingerprint-v2`。重跑
  `schema.sql` 不会修改已存在的表，需手工执行
  `ALTER TABLE t_sql_diagnostics_statements RENAME COLUMN portcullis_fingerprint TO portcullis_fingerprint;`，
  旧指纹行会在下次采集时按新算法重写。
- `keyring.json` 里的 `deployment_id` 参与 AEAD 的 AAD；换 keyring 后旧数据无法解密，
  需要重建本地数据源等加密字段。
- 集成测试用法见 `conf/test/integration.env`。
