# Portcullis v4 Backend

Go modular monolith backend for Portcullis v4.

## Common Commands

```bash
go build -tags nomsgpack -o ../bin/portcullis ./cmd/portcullis
go test -tags nomsgpack ./...
```

## Related Directories

- Contract source (thrift): `../idl/thrift/`; generated OpenAPI: `../idl/api/portcullis-v1.yaml`
- MySQL metadata schema: `../db/mysql/schema.sql`
- Kubernetes manifests: `deploy/k8s/`
