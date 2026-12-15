# Kubernetes 生产多副本部署

Portcullis v4 是完全无状态的 Go 控制面，所有会话、单库执行排他租约、定时预约与多副本 SSE 实时广播均通过 MySQL 元数据库协调，不依赖本地持久化卷。

仓库在 `backend/deploy/k8s/` 提供两份生产清单：
- `control-plane.yaml`：至少 2 副本 Deployment（`maxUnavailable: 0`）、PDB、Service、UID `10001` 非 root 只读容器
- `network-policy.yaml`：最小权限集群出入站 NetworkPolicy

## 1. 提前准备 2 份职责分离的 Secret

```bash
NS=portcullis
kubectl create namespace "$NS"

# 1. AEAD 密钥环 Secret（挂载为 0400/0440 只读文件）
kubectl create secret generic portcullis-payload-keyring -n "$NS" \
  --from-file=keyring.json=./keyring.json

# 2. 元数据库 DSN Secret（单键，生产要求 tls=true 或注册过的 CA 配置）
kubectl create secret generic portcullis-metadata-mysql -n "$NS" \
  --from-literal=dsn='portcullis:STRONG_APP_PASS@tcp(mysql.internal.example.com:3306)/portcullis?parseTime=true&charset=utf8mb4&tls=true'
```

## 2. 初始化元数据 Schema

`db/mysql/schema.sql` 使用 `create table if not exists`，可重复执行。首次部署在发布控制面前导入：

```bash
mysql --host mysql.internal.example.com --user portcullis --password='STRONG_APP_PASS' \
  --ssl-mode=VERIFY_IDENTITY portcullis < db/mysql/schema.sql
```

## 3. 渲染不可变 Digest 镜像清单并发布

仓库源清单刻意使用 `ghcr.io/cookiey/portcullis@sha256:REPLACED_BY_RELEASE` 占位符，正式上线前先用实际发布镜像的 SHA-256 Digest 渲染到 `dist/release-manifests/`：

```bash
# 1. 替换为真实镜像 Digest 渲染清单
make release-render-manifests \
  RELEASE_IMAGE_DIGEST=ghcr.io/cookiey/portcullis@sha256:<64位真实digest>

# 2. 应用最小权限 NetworkPolicy
kubectl apply -n "$NS" -f dist/release-manifests/network-policy.yaml

# 3. 发布无状态多副本控制面（2 副本，maxUnavailable=0）
kubectl apply -n "$NS" -f dist/release-manifests/control-plane.yaml
kubectl rollout status deployment/portcullis-control-plane -n "$NS" --timeout=300s
```

:::tip Ingress 对接 SSE 长连接
若使用 `ingress-nginx` 对外暴露 `Service/portcullis:8080`，请在 Ingress Annotation 中关闭缓冲并放大超时，避免实时审批/执行推送断开：
```yaml
metadata:
  annotations:
    nginx.ingress.kubernetes.io/proxy-body-size: "40m"
    nginx.ingress.kubernetes.io/proxy-buffering: "off"
    nginx.ingress.kubernetes.io/proxy-read-timeout: "3600"
```
:::

## 4. Readiness 生产就绪探针排障

Pod 通过 `/api/v4/health/ready` 后才会接入 Service 流量。如果 Pod 一直处于 `0/1 Ready`，请执行 `kubectl logs deploy/portcullis-control-plane -n portcullis` 对照以下探针排查：

| 探针名称 | 常见未就绪原因 | 解决方法 |
| :--- | :--- | :--- |
| `key_provider` | `keyring.json` 缺少 6 个用途密钥之一，或文件权限过宽 | 确认 Secret 卷 `defaultMode: 0400` + `fsGroup: 10001`，并检查元数据库 DSN 可连通 |

:::warning 生产升级前硬约束
滚动更新前请先确认平台中**没有正在运行中的 DML、DDL 或 `gh-ost` 任务**。
:::
