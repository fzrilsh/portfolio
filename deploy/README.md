# Deploying `portfolio` via GHCR on the VPS

This guide covers the one-time PostgreSQL + host setup and ongoing GHCR image updates for `https://fazrilsh.com`.

## 1. One-Time PostgreSQL Setup

The shared Postgres 16 container (`infra-postgres-1`) uses superuser role `admin` and `scram-sha-256` password encryption. Create a dedicated `portfolio` role and database:

```bash
docker exec -i infra-postgres-1 psql -U admin -d postgres <<'SQL'
CREATE ROLE portfolio WITH LOGIN PASSWORD 'CHANGE_ME_STRONG_DB_PASSWORD';
CREATE DATABASE portfolio OWNER portfolio;
SQL
```

Verify the database exists:

```bash
docker exec infra-postgres-1 psql -U admin -d postgres -c '\l'
```

## 2. Create Service Config & Uploads Directory

Create the service directory, writable `uploads` folder (container user `app` runs as UID/GID `1001`, matching `deploy`), and `.env` file:

```bash
mkdir -p /home/deploy/services/portfolio/uploads
chmod 750 /home/deploy/services/portfolio/uploads
```

Create `/home/deploy/services/portfolio/.env` based on `deploy/.env.example`:

```bash
cat > /home/deploy/services/portfolio/.env <<'EOF'
DATABASE_URL=postgres://portfolio:CHANGE_ME_STRONG_DB_PASSWORD@postgres:5432/portfolio?sslmode=disable
SITE_URL=https://fazrilsh.com
PORT=80
UPLOADS_DIR=/app/uploads
ADMIN_USERNAME=fazril
ADMIN_PASSWORD=CHANGE_ME_STRONG_ADMIN_PASSWORD
SESSION_SECRET=CHANGE_ME_RANDOM_64_HEX_CHARS
SEED_ON_STARTUP=true
EOF
chmod 600 /home/deploy/services/portfolio/.env
```

Generate a random 64-hex `SESSION_SECRET` with:

```bash
openssl rand -hex 32
```

## 3. Update `/home/deploy/infra/docker-compose.yml`

Replace the legacy `nginx:alpine` `portfolio:` block in `/home/deploy/infra/docker-compose.yml` with the contents of `deploy/vps-compose-snippet.yml`.

`cloudflared` already routes `fazrilsh.com` and `www.fazrilsh.com` to `http://portfolio:80` on the `internal` Docker network, and Docker allows non-root binding to port 80 (`ip_unprivileged_port_start=0`).

## 4. Pull from GHCR & Start

If the GHCR package is private, log in once with a GitHub PAT (`read:packages` scope):

```bash
echo "<GITHUB_PAT>" | docker login ghcr.io -u fzrilsh --password-stdin
```

Pull and start/update the container:

```bash
cd /home/deploy/infra
docker compose pull portfolio
docker compose up -d portfolio
```

## 5. Verify Health & Live Site

```bash
cd /home/deploy/infra
docker compose ps portfolio
docker compose logs --tail=50 portfolio
docker exec infra-portfolio-1 wget -q -O - http://127.0.0.1:80/healthz
curl -I https://fazrilsh.com
```
