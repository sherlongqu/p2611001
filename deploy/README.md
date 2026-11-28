# p2611001 production deployment (this host)

> Product name: p2611001. Container names `nest-api` / `nest-web` and the binary `bin/nest-api` are kept for compatibility with the running deployment.

The production layout keeps the API private on `127.0.0.1:18080` and exposes
only the Nginx TLS reverse proxy on `3443`. Both run in Docker with host
networking; the frontend is the pre-built `web/dist` directory.

## 1. Build the static server binary

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/nest-api ./cmd/api
```

## 2. Import Vikunja data once

```bash
go run ./cmd/import-vikunja \
  -source /path/to/vikunja/db/vikunja.db \
  -files /path/to/vikunja/files \
  -target ./storage/production.db \
  -uploads ./storage/attachments-prod \
  -user <vikunja-username> \
  -source-url http://<vikunja-host>:3456/
```

The import is idempotent per source task/group. The live Vikunja database is
opened read-only.

## 3. Generate TLS certificate

Self-signed is used because the LAN host has no public DNS name. Browsers will
show a certificate warning the first time; after accepting it, all session
cookies are marked `Secure`.

```bash
openssl req -x509 -newkey rsa:3072 -sha256 -days 825 -nodes \
  -keyout deploy/tls/tls.key -out deploy/tls/tls.crt \
  -subj "/CN=<your-host-ip>" \
  -addext "subjectAltName=IP:<your-host-ip>,IP:127.0.0.1,DNS:localhost" \
  -addext "basicConstraints=critical,CA:false" \
  -addext "keyUsage=critical,digitalSignature,keyEncipherment" \
  -addext "extendedKeyUsage=serverAuth"
chmod 600 deploy/tls/tls.key
chmod 644 deploy/tls/tls.crt
```

## 4. Start the API container

Create `deploy/.env.production` from the example, fill random credentials, then:

```bash
docker run -d --name nest-api --restart unless-stopped --network host \
  --read-only --tmpfs /tmp:rw,noexec,nosuid,size=64m \
  --cap-drop ALL --security-opt no-new-privileges:true \
  --memory 512m --pids-limit 256 \
  --user 1000:1000 \
  --log-opt max-size=10m --log-opt max-file=3 \
  -v "$PWD/bin/nest-api:/app/nest-api:ro" \
  -v "$PWD/mytodo-api/storage/production.db:/data/data.db" \
  -v "$PWD/mytodo-api/storage/attachments-prod:/data/attachments" \
  -v /usr/share/zoneinfo:/usr/share/zoneinfo:ro \
  --env-file deploy/.env.production \
  alpine:latest /app/nest-api
```

The API binds only to localhost. `ADMIN_PASSWORD` is read on the first boot
only, then stored as a bcrypt hash. The live production env has had that line
removed after bootstrap; the initial credential remains in
`.secrets/admin-initial-password.txt`. Change it from the account menu, then
delete that file if you no longer need recovery documentation.

If `p2610002:latest` is not available on another host, replace it in the Nginx
command with `nginx:1.27-alpine` (the mounted config is self-contained).

## 5. Start Nginx

```bash
docker run -d --name nest-web --restart unless-stopped --network host \
  --read-only --tmpfs /tmp:rw,noexec,nosuid,size=64m \
  --security-opt no-new-privileges:true \
  --memory 256m --pids-limit 128 \
  --log-opt max-size=10m --log-opt max-file=3 \
  -v "$PWD/deploy/nginx/nest.conf:/etc/nginx/nginx.conf:ro" \
  -v "$PWD/web/dist:/usr/share/nginx/html:ro" \
  -v "$PWD/deploy/tls:/etc/nginx/certs:ro" \
  p2610002:latest
```

Open <https://<your-host>:3443/>. HTTP on port 3088 redirects to HTTPS.

## Operations

```bash
curl -k https://<your-host>:3443/health
docker logs -f nest-api
docker logs -f nest-web
docker restart nest-api
docker stop nest-api nest-web
```

Backups must include `mytodo-api/storage/production.db` and
`mytodo-api/storage/attachments-prod/`. The database uses SQLite WAL; stop the
API container or use a SQLite online-backup tool before copying.
