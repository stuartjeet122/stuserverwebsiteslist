# Stuserver

A lightweight, server-rendered public directory for websites and APIs hosted on your personal server. It discovers websites from Nginx Proxy Manager.

## Requirements

- Go 1.22 or newer to build
- No Node.js runtime or third-party Go modules

## Run locally

```sh
NPM_API_URL=http://127.0.0.1:81 \
NPM_IDENTITY=admin@example.com \
NPM_SECRET=your-secret \
go run ./cmd/server
```

Open `http://127.0.0.1:8080`. `HOST`, `PORT`, `STATIC_ASSETS_PATH`, `NPM_API_URL`, `NPM_IDENTITY` and `NPM_SECRET` can be set through the environment. NPM settings are required.

Build a standalone executable:

```sh
go build -o stuserver ./cmd/server
./stuserver
```

## Docker

Build and start the container:

```sh
docker compose up -d --build
```

Open `http://127.0.0.1:8080`. The compose configuration mounts `static/` read-only and requires Nginx Proxy Manager credentials.

By default, Docker chooses the next available host port. Set `STUSERVER_PORT` to a specific port to publish on a fixed address instead, for example `STUSERVER_PORT=8081 docker compose up -d`. Nginx Proxy Manager discovery can be configured through `.env`:

```env
NPM_API_URL=http://npm:81
NPM_IDENTITY=admin@example.com
NPM_SECRET=your-secret
```

NPM_API_URL must be reachable from inside the container. If NPM runs with Docker Compose on the same host but in another project, place both services on a shared Docker network or use a host-accessible address.

Useful container commands:

```sh
docker compose logs -f stuserver
docker compose down
docker compose ps
```

## Portainer

In Portainer, open **Stacks**, create a new stack, and use this repository's `docker-compose.yml`.

Configure the stack environment variables. Set `STUSERVER_PORT=0` to let Docker choose the next available host port, or choose a fixed port:

```env
STUSERVER_PORT=0
NPM_API_URL=http://npm:81
NPM_IDENTITY=admin@example.com
NPM_SECRET=your-secret
```

Then deploy the stack. Docker chooses the published host port when `STUSERVER_PORT=0`; check **Portainer > Containers > stuserver > Published Ports** for the assigned URL. The application remains exposed internally on port `8080` for reverse proxies or Docker networks.

When deploying through Portainer, upload or create the repository so `./static` is available at the stack's deployment location. Set `NPM_API_URL` to an address reachable from this container and provide all three NPM variables.

## Nginx Proxy Manager discovery

Set `NPM_API_URL`, `NPM_IDENTITY` and `NPM_SECRET` to discover websites from Nginx Proxy Manager. The URL is the NPM origin (for example `http://127.0.0.1:81`), and the identity and secret are the credentials used by its API. All three variables are required. Use an address reachable from the Stuserver process; if NPM runs in a container, `127.0.0.1` may not point to it. Use HTTPS if the API is reached over an untrusted network. Keep the secret in the protected environment file; do not commit it.

The directory requests the NPM API token and enabled proxy hosts, then lists each valid domain name as a website. Cards show whether a host is enabled in NPM and its HTTPS/redirect configuration. HTTPS is used when the host has a certificate or forces SSL; otherwise HTTP is used. Results refresh every 30 seconds. If NPM is temporarily unavailable, the last successfully loaded list remains available. The application does not need Node.js/npm.

Website cards show a lazy-loaded live page preview in the image area when no saved preview image is configured. Some sites block iframe embedding, in which case the preview may be blank; **Open site** remains available. NPM reports whether a proxy host is enabled, but does not report whether the site is currently reachable, so the enabled label is not an uptime check.

Only visible proxy hosts of supported types are rendered. HTTP(S) links and local static asset paths are validated before output.

Place Cockpit-managed preview images in `static/previews/` and icons in `static/icons/` (or the configured `STATIC_ASSETS_PATH`). These files are served read-only at runtime. A saved preview image takes precedence over a live iframe preview; embedded CSS, JavaScript and default icons remain available as fallbacks. Asset paths are relative to the static directory, for example `/previews/my-site.webp` and `/icons/my-site.svg`. Supported preview formats are WebP, PNG and JPEG, plus SVG placeholders.

## Deployment

1. Build on a compatible Linux system with `go build -o stuserver ./cmd/server`.
2. Install the executable under `/opt/stuserver/stuserver` and create `/opt/stuserver/static/previews` and `/opt/stuserver/static/icons` for Cockpit-managed assets. CSS, JavaScript and default icons are embedded in the executable.
3. Create a dedicated `stuserver` user and group. Grant it read access to static assets, with no write access.
4. Install `deploy/stuserver.service` to `/etc/systemd/system/stuserver.service`.
5. Configure environment variables in `/etc/stuserver/stuserver.env` (example: [.env.example](.env.example)). Set all three NPM variables and restrict the file so only the service administrator can read it.
6. Enable the service with `systemctl enable --now stuserver`.
7. In Nginx Proxy Manager, create a proxy host for the directory's public domain and forward it to the Stuserver service (for example, `127.0.0.1:8080`). The service also needs network access to the NPM API; `NPM_API_URL` commonly uses NPM's port 81. Use `deploy/nginx-stuserver.conf` only when configuring standalone Nginx instead. TLS and Cloudflare Tunnel remain managed by your existing infrastructure.

The example service binds to localhost by default and has systemd hardening enabled. Unix ownership and permissions should grant the service account read-only access to static assets.

Routes:

- `/` — public directory
- `/health` — minimal JSON health status
- `/robots.txt` — crawler policy
- `/favicon.ico` — redirects to the embedded SVG favicon
- `/static/*` — embedded CSS, JavaScript and default assets, plus read-only runtime preview images and icons

## Tests and checks

```sh
gofmt -w .
go vet ./...
go test ./...
go build -o stuserver ./cmd/server
```
