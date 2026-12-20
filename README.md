# Fazril Syaveral Hillaby - Portfolio

Personal portfolio and technical blog built with **Go SSR + PostgreSQL + Tailwind CSS v4**, packaged as a minimal multi-stage Docker image and published to GHCR.

## Stack

- **Backend:** Go 1.25 (`net/http`, `html/template`, `embed.FS`)
- **Database:** PostgreSQL 16 (`pgx/v5`)
- **Markdown:** Goldmark (GFM) + Chroma syntax highlighting
- **Styling:** Tailwind CSS v4 (`./scripts/build-css.sh`)
- **CMS:** Built-in `/admin` dashboard (Blog Posts, Projects, Achievements, Hero & CV, About Me, and optional Gemini AI copywriting)
- **Deployment:** GitHub Actions -> `ghcr.io/fzrilsh/portfolio:latest` -> VPS `docker compose pull`

## Local Development

Start PostgreSQL 16 and the app locally with Docker Compose:

```bash
docker compose -f docker-compose.dev.yml --profile app up -d --build
```

Or run Postgres only and start the Go server directly:

```bash
docker compose -f docker-compose.dev.yml up -d postgres
DATABASE_URL="postgres://portfolio:portfolio_dev_password@127.0.0.1:54329/portfolio?sslmode=disable" \
ADMIN_USERNAME=admin \
ADMIN_PASSWORD=dev-admin-password \
SITE_URL=http://localhost:8080 \
go run ./cmd/server
```

## Tests

```bash
go vet ./...
go test -race ./...
```

## Deployment

Pushes to `main` trigger [`.github/workflows/ghcr.yml`](.github/workflows/ghcr.yml) to build and push `ghcr.io/fzrilsh/portfolio:latest` (`linux/amd64`). See [`deploy/README.md`](deploy/README.md) for VPS setup and `docker compose pull` instructions.
