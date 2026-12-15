# Portcullis v4 Documentation Website (`docs.portcullis.example`)

Built with **Rspress 2 (React 19 + TypeScript + MDX)** for static hosting on **GitHub Pages** directly from the `acorndb/portcullis` repository (`v4` branch).

## Local Preview

```bash
cd website
pnpm install
pnpm dev
```

Open `http://localhost:5178` (bound to `0.0.0.0` for LAN access).

## Production Build

```bash
# Custom domain (https://docs.portcullis.example)
pnpm build

# GitHub Pages subpath (https://<user>.github.io/<repo>/)
DOCS_BASE=/<repo>/ pnpm build
```

Static output is emitted to `website/doc_build/`.

## GitHub Pages Deployment (`acorndb/portcullis`)

The site is automatically built and deployed by `.github/workflows/deploy-docs.yml` in `acorndb/portcullis` whenever files under `website/**` change on the `v4` branch (or via manual `workflow_dispatch`):

1. In `acorndb/portcullis` **Settings -> Pages -> Build and deployment**, set **Source** to **GitHub Actions**.
2. Point DNS CNAME for `docs.portcullis.example` to `cookiey.github.io` (`website/docs/public/CNAME` is already configured to `docs.portcullis.example`).
3. Ensure the `github-pages` environment deployment branch policy in GitHub Settings allows the `v4` branch.

## Directory Layout

- `docs/zh/` - Chinese docs (default locale, served at `/`, `/guide/*`, `/features/*`, ...)
- `docs/en/` - English docs (served at `/en/`, `/en/guide/*`, `/en/features/*`, ...)
- `docs/public/` - Brand SVG/PNG marks, 24 real 1440px Portcullis v4 screenshots, `CNAME`, `.nojekyll`
- `components/` - React 19 interactive homepage engine, SQL Governance Lab, real screenshot showcase
- `theme/` - Rspress theme tokens (`index.css`) and custom 404 layout (`index.tsx`)
