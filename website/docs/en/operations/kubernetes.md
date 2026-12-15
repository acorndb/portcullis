# Kubernetes Multi-Replica Production Deployment

Portcullis v4 is a completely stateless Go monolith backed by MySQL for shared leases, sessions, scheduled jobs, and SSE fan-out, ready for multi-replica Kubernetes deployments with zero Pod-local state.

Standard manifests live under `backend/deploy/k8s/`:

- `backend/deploy/k8s/control-plane.yaml`: Stateless multi-replica Deployment, Service, probes, and hardened securityContext
- `backend/deploy/k8s/network-policy.yaml`: Least-privilege NetworkPolicy

## Security Hardening

- **Distroless Non-Root Containers**: `linux/amd64` and `linux/arm64`, UID `65532`, `readOnlyRootFilesystem: true`, `allowPrivilegeEscalation: false`, `capabilities.drop: ["ALL"]`.
- **Metadata DSN Secret**: the Deployment reads `PORTCULLIS_META_MYSQL_DSN` from the `portcullis-metadata-mysql` Secret; production requires a certificate-verifying DSN (`tls=true` or a registered CA config).
- **AEAD Keyring**: `portcullis-payload-keyring` is mounted read-only with `defaultMode: 0400`.

## Metadata Schema

`db/mysql/schema.sql` uses `create table if not exists`, so import it with the MySQL client before rolling out a new control plane:

```bash
mysql --host mysql.internal.example.com --user portcullis --password='STRONG_APP_PASS' \
  --ssl-mode=VERIFY_IDENTITY portcullis < db/mysql/schema.sql
```

## Standard Rollout Sequence

```bash
kubectl apply -f backend/deploy/k8s/network-policy.yaml
kubectl apply -f backend/deploy/k8s/control-plane.yaml
kubectl rollout status deployment/portcullis-control-plane -n portcullis --timeout=300s
```

## Readiness Probes

Pods receive traffic only when `/api/v4/health/ready` succeeds; `key_provider` verifies the 6-purpose AEAD keyring, and the metadata DSN must be reachable.
