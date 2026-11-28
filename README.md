# p2611001

p2611001 is a self-hosted personal task management system with a decoupled frontend and backend. Its interaction model is inspired by Microsoft To Do, while the underlying data model consists of only two core entities: **Tasks** and **Programmable Task Groups**. Lists, workflow states, dates, reminders, recurrence rules, and attachments are all built on top of task groups.

- Backend: Go + Gin + GORM + SQLite
- Frontend: React + TypeScript + Vite
- Deployment: Docker + Nginx TLS reverse proxy
- User Guide: [docs/USAGE.md](docs/USAGE.md)

## Table of Contents

- [Features](#features)
- [Tech Stack](#tech-stack)
- [Architecture](#architecture)
- [Project Structure](#project-structure)
- [Local Development](#local-development)
- [Configuration](#configuration)
- [Data Model & Workflows](#data-model--workflows)
- [Attachment Previews](#attachment-previews)
- [Importing from Vikunja](#importing-from-vikunja)
- [Production Deployment](#production-deployment)
- [API](#api)
- [Testing](#testing)
- [Operations & Backups](#operations--backups)

## Features

- **Single-User Authentication**: bcrypt password hashing, random session tokens, HttpOnly + Secure + SameSite=Strict cookies, CSRF token protection, login rate limiting, and automatic invalidation of other sessions on password change.
- **Full-Screen Workspace**: Left sidebar for smart views, status sections, and nested lists; main task list in the center; on-demand details panel on the right; drawers and overlays on narrow viewports.
- **Nested Task Groups**: Unlimited folder/list hierarchy with recursive parent aggregation; drag-and-drop reordering for groups, tasks, and subtasks, plus cross-group group moves.
- **Drag-to-Group**: Drag task rows onto sidebar groups; regular lists add membership, while workflow nodes switch or move between workflow stages while preserving existing list memberships.
- **Configurable Context Menu**: Task context menus are generated from **Group Manager -> Context Menu**, supporting add/remove group actions, move rules, and advancing to the next workflow stage.
- **Multi-Flow / Branching Workflows**: Any task group can act as a workflow node, supporting multiple independent flows, branching successors, branch selection dialogs, reverting, and custom endpoints.
- **My Day / Planned / Completed**: Smart aggregation for yesterday's unfinished tasks, tasks due today, overdue items, and due-date groupings; the Completed view aggregates all members of `role=completed` groups.
- **Reminders & Recurrence**: Group-level scheduled reminders, recurring task generation, and optional webhook notifications.
- **Attachment Previews & Downloads**: Direct inline previews for images, plain text, Markdown, HTML, and PDFs; HTML renders in an isolated sandbox; other formats remain downloadable.
- **Subtasks / Notes / Timeline**: Subtasks support inline multiline editing and drag-and-drop reordering (`Enter` or blur to save, `Esc` to cancel); task content stays clean while changes are recorded to a timeline with 60-second debounce merging.
- **Fractional Indexing**: Group ordering and per-group task ordering update only a 12-character base62 sort key.
- **Vikunja Migration**: Read-only SQLite importer that preserves lists, tasks, subtasks, attachments, and timestamps idempotently.
- **Light / Dark Mode**: Follows system preference or toggles manually, persisted locally in the browser.

### Context Menu Configuration

The **Group Manager -> Context Menu** tab uses a JSON configuration:

- `show_move`: Whether to show group move actions
- `show_flow`: Whether to show "Move to next stage"
- `membership_actions`: Add/remove group actions (e.g., My Day, Important)
- `move_rules`: Allowed target groups for a given source group

Example:

```json
{
  "version": 1,
  "show_move": true,
  "show_flow": true,
  "membership_actions": [
    {"id":"myday","target":"My Day","mode":"toggle","label":"My Day","order":10,"enabled":true}
  ],
  "move_rules": [
    {"id":"example","source":"Pending Handoff","targets":["To Do"],"show":true,"order":40}
  ]
}
```

Move semantics:

- **Add**: Only adds target group membership
- **Remove**: Only removes target group membership
- **Move**: Removes source group membership and adds target group membership; the source group itself is not deleted and other memberships are preserved
- **Next Stage**: Advances along the workflow node's `next` edges; opens a branch picker when multiple successors exist

## Shortcuts

Full instructions are in [docs/USAGE.md](docs/USAGE.md), covering tasks, subtasks, notes, task groups, workflows, attachments, context menus, and keyboard shortcuts.

Common shortcuts:

| Shortcut | Action |
| --- | --- |
| `F` / `Ctrl/Cmd + K` | Focus search |
| `N` | Focus bottom task composer |
| `Enter` | Add task |
| `Esc` | Blur task composer / cancel subtask edit |
| `Ctrl/Cmd + Enter` | Save subtask edit |

Right-clicking a task, task group, or empty area opens the in-app context menu. Text inputs also provide a custom cut/copy/paste/select-all menu.

## Tech Stack

| Layer | Technology |
| --- | --- |
| Frontend | React 19, TypeScript, Vite, lucide-react, react-markdown, remark-gfm |
| Backend | Go 1.27, Gin, GORM, `github.com/glebarez/sqlite` |
| Scheduler | `robfig/cron/v3` in-process scheduler |
| Auth | bcrypt cost 12, SHA-256 session tokens, CSRF token |
| Storage | SQLite WAL + local attachment directory |
| Edge | Nginx TLS, CSP, HSTS, rate limiting, HTTP -> HTTPS redirect |
| Deployment | Docker, host network, read-only root filesystem |

## Architecture

```mermaid
flowchart LR
    subgraph Browser["Browser · React SPA"]
        UI["Full-Screen Workspace / Tree Lists / Task Details"]
        Theme["Light / Dark"]
        Preview["Image / Text / Markdown / HTML / PDF Preview"]
        UI <--> Theme
        UI --> Preview
    end

    subgraph Edge["Nginx TLS Reverse Proxy"]
        TLS["TLS 1.2/1.3 · CSP · HSTS · Rate Limit"]
    end

    subgraph API["Go API · Loopback Only"]
        Auth["Session / CSRF / API Token"]
        Handler["Gin Handler"]
        Service["Tasks / Flows / Cycle Guard / Logs"]
        Scheduler["Reminders / Resets / Recurrence"]
        Handler --> Service
        Scheduler --> Service
    end

    subgraph Storage["Persistence"]
        DB[("SQLite WAL")]
        FS["Attachments Dir"]
    end

    UI -- "HTTPS + HttpOnly Cookie" --> TLS --> Auth --> Handler
    Service --> DB
    Service --> FS
    Scheduler --> DB
```

Key security boundaries:

- The API is not exposed directly to the LAN; only the reverse proxy can reach it.
- The browser never receives the API token; session cookies are inaccessible to JavaScript.
- Attachments are served through authenticated endpoints without public temporary URLs.
- HTML previews use a script-disabled `sandbox` iframe; Markdown escapes raw HTML by default.

## Project Structure

```text
.
├── mytodo-api/                     # Go backend
│   ├── cmd/api/                    # HTTP server entrypoint
│   ├── cmd/import-vikunja/         # Vikunja migration CLI
│   ├── internal/auth/              # Passwords, sessions, CSRF, login rate limit
│   ├── internal/config/            # Environment variables
│   ├── internal/handler/           # Gin HTTP handlers
│   ├── internal/middleware/        # Auth, CORS, security headers, body limits
│   ├── internal/model/             # GORM models & migrations
│   ├── internal/repo/              # Data access layer
│   ├── internal/service/           # Flows, tasks, scheduler, attachments, suggestions
│   ├── internal/seed/              # First-boot demo data
│   └── storage/                    # Database & attachments directory
├── web/                            # React frontend
│   ├── src/components/             # Layout, lists, tasks, details, dialogs, previews
│   ├── src/lib/                    # Dates, sort keys, theme
│   └── dist/                       # Production build output
├── deploy/                         # TLS / Nginx / production deployment guide
├── docker-compose.yml
├── Makefile
└── README.md
```

## Local Development

Requirements: Go 1.27+, Node.js 22+, npm.

### Backend

```bash
cd mytodo-api

export AUTH_USERNAME=admin
export ADMIN_PASSWORD='choose-a-long-password'
export API_TOKEN="$(openssl rand -hex 32)"

PORT=8080 \
DB_PATH=./storage/data.db \
UPLOAD_DIR=./storage/attachments \
COOKIE_SECURE=false \
SEED_DEMO=true \
go run ./cmd/api
```

On first boot with an empty database, the account and demo data are created. Thereafter, the bcrypt hash in the database takes precedence and environment variables will not overwrite the existing account.

### Frontend

```bash
cd web
npm install
VITE_PROXY_TARGET=http://127.0.0.1:8080 npm run dev
```

Open <http://localhost:5173>. Use `COOKIE_SECURE=false` for local HTTP; production HTTPS must set `COOKIE_SECURE=true`.

### Build

```bash
mkdir -p bin

cd mytodo-api
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/nest-api ./cmd/api

cd ../web
npm run build
```

For split-origin deployments, set `VITE_API_BASE=https://api.example.com/api/v1` at frontend build time and configure an exact `CORS_ALLOW_ORIGIN` on the backend. Never embed `API_TOKEN` in the frontend bundle.

### Docker Compose (Local HTTP)

```bash
cp .env.example .env
# Update ADMIN_PASSWORD and API_TOKEN, and keep COOKIE_SECURE=false
docker compose up -d --build
```

Visit `http://<host>:3000`. For production, use the TLS deployment guide below.

## Configuration

### Backend

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port |
| `BIND_ADDR` | `0.0.0.0` | Listen address (`127.0.0.1` recommended in production) |
| `DB_PATH` | `./storage/data.db` | SQLite database file path |
| `UPLOAD_DIR` | `./storage/attachments` | Attachment storage directory |
| `AUTH_USERNAME` | `admin` | Initial username created on first boot |
| `ADMIN_PASSWORD` | empty | Initial password on first boot (min 10 characters) |
| `SESSION_TTL_HOURS` | `168` | Session lifetime in hours |
| `COOKIE_SECURE` | `false` | Must be `true` for HTTPS production |
| `SESSION_COOKIE` | `nest_session` | Session cookie name (kept for compatibility) |
| `API_TOKEN` | empty | Bearer token for script/API access |
| `CORS_ALLOW_ORIGIN` | `*` | Allowed frontend origin (use exact origin in production) |
| `TRUSTED_PROXIES` | `127.0.0.1,::1` | Trusted reverse proxy IPs |
| `SEED_DEMO` | `true` | Seed demo data when the database is empty |
| `TZ` | `Asia/Shanghai` | Timezone for scheduler and date groups |
| `NOTIFY_WEBHOOK_URL` | empty | Optional reminder webhook URL |

### Frontend

| Variable | Default | Description |
| --- | --- | --- |
| `VITE_API_BASE` | `/api/v1` | API base URL |
| `VITE_PROXY_TARGET` | `http://127.0.0.1:8080` | Dev server proxy target |

## Data Model & Workflows

Each task stores only its own content; memberships and statuses are expressed through `task_group_memberships`. A task can belong to multiple lists, My Day, Important, date groups, etc., while holding **at most one active workflow node**.

Workflows are stored as a JSON document in `app_settings` and support multiple independent flows:

```json
{
  "version": 1,
  "flows": [
    {
      "id": "delivery",
      "name": "Delivery Flow",
      "nodes": {
        "Pending": ["In Progress"],
        "In Progress": ["Done", "Archived"],
        "Done": [],
        "Archived": []
      }
    }
  ]
}
```

Rules:

- Keys in `nodes` and values in `next` can reference a task group by name or ID; use IDs if names collide.
- To make a terminal node mark tasks as completed, set that group's `role` to `completed`; workflow JSON does not use a `done` field.
- A task group can belong to at most one workflow, and every workflow must be a directed acyclic graph (DAG).
- A node may specify multiple `next` targets; advancing prompts a branch selection dialog in the UI.
- Reaching a node with an empty `next` list ends the flow without automatically marking the task completed.
- Completion status is determined solely by membership in a `role=completed` task group (e.g., `Completed`).
- A task can retain both an active workflow node and a `role=completed` membership.
- Joining a new workflow node automatically removes any previous node in the same flow while preserving list memberships.
- The **Groups** row in the task details panel lets you inspect, add, or remove any list or status membership.

### Hidden Task Groups

- Choose **Hide Group** from a group's `...` menu.
- Hidden groups are omitted from the sidebar by default, report a task count of `0`, and are excluded from list totals.
- Hidden groups still participate in workflows and completion checks without losing tasks.
- Click the eye icon next to **My Lists** to temporarily reveal hidden groups and restore visibility.
- The `Completed` group can also be hidden; tasks remain marked completed while hiding the sidebar entry and count.

## Attachment Previews

Click an attachment name in the details panel to preview it inline (download button remains available):

| Format | Handling |
| --- | --- |
| Images | JPEG / PNG / GIF / WebP / SVG, fit-to-window or actual size |
| Plain Text | TXT / LOG / CSV / JSON / XML / YAML / common source files |
| Markdown | GFM tables, task lists, code blocks, blockquotes, links |
| HTML | `sandbox=""` iframe with styles preserved; scripts, forms, nested iframes, and external resources blocked |
| PDF | Fetched with authentication as a Blob and rendered in the browser's built-in PDF viewer |
| Other | Displays file metadata with a download button |

Attachments are fetched via `/attachments/:id` with authentication; the frontend creates Blob URLs on demand and revokes them when closing the preview. Large text files are truncated to keep the UI responsive.

## Importing from Vikunja

The importer opens the source SQLite database read-only and imports idempotently by `import_key`:

```bash
cd mytodo-api

# Dry run
go run ./cmd/import-vikunja \
  -source "$VIKUNJA_DB" \
  -files "$VIKUNJA_FILES" \
  -target ./storage/production.db \
  -uploads ./storage/attachments-prod \
  -user "$VIKUNJA_USER" \
  -source-url "$VIKUNJA_URL" \
  -dry-run

# Import
go run ./cmd/import-vikunja \
  -source "$VIKUNJA_DB" \
  -files "$VIKUNJA_FILES" \
  -target ./storage/production.db \
  -uploads ./storage/attachments-prod \
  -user "$VIKUNJA_USER" \
  -source-url "$VIKUNJA_URL"
```

Mapping rules:

- Vikunja project -> top-level list, preserving color and order
- Vikunja task -> task, preserving title, notes, and created/updated timestamps
- Markdown `- [ ]` / `- [x]` -> subtasks
- Vikunja `done=1` -> membership in the `role=completed` group
- Attachments are copied to the upload directory with filename, MIME type, size, and upload time preserved
- Metadata tasks matching `Vicu preferences ...` are skipped automatically

## Production Deployment

Production runs two Docker containers:

- **API**: Static Go binary, UID 1000, read-only root filesystem, all capabilities dropped, bound only to `127.0.0.1:18080`.
- **Web**: Nginx TLS reverse proxy listening on `3443`; HTTP `3088` redirects permanently to HTTPS.

See [`deploy/README.md`](deploy/README.md) for complete commands, TLS certificate generation, and container flags.

Security configuration:

- Self-signed certificate SAN covers your server IP, `127.0.0.1`, and `localhost`.
- TLS 1.2/1.3, session tickets disabled, HSTS enabled.
- CSP includes `frame-src 'self' blob:` for PDF previews alongside `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy`, `Permissions-Policy`, and `X-Robots-Tag`.
- API listens on loopback only; Nginx enforces 40MB max body size, connection limits, and login rate limits.
- Passwords and API tokens are injected at runtime and never bundled into frontend assets.

## API

Base URL: `/api/v1`. All endpoints except `/auth/login` and `/health` require authentication.

- Browser: Session Cookie + `X-CSRF-Token` (on write requests).
- Scripts: `Authorization: Bearer <API_TOKEN>` (no CSRF required).

### Authentication

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/auth/login` | Log in and set session cookie |
| `GET` | `/auth/me` | Current user, CSRF token, and expiration |
| `POST` | `/auth/logout` | Log out current session |
| `POST` | `/auth/password` | Change password and revoke other sessions |

### Task Groups & Workflows

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/groups` | List all task groups and counts |
| `GET` | `/groups/:id` | Get a single task group |
| `POST` | `/groups` | Create a task group |
| `POST` | `/groups/ensure` | Find or create a system group by name/rule |
| `PATCH` | `/groups/:id` | Rename, move, reorder, or update `config` |
| `DELETE` | `/groups/:id?cascade=false` | Delete group (promotes children by default) |
| `GET` | `/groups/:id/tasks?include_children=true` | List tasks in group (with optional child aggregation) |
| `GET` | `/groups/:id/suggestions` | My Day suggestions |
| `GET` | `/flows` | Get multi-flow JSON and available groups |
| `PUT` | `/flows` | Save multi-flow / branching DAG |
| `GET` | `/context-menu` | Get context menu configuration and group references |
| `PUT` | `/context-menu` | Save context menu configuration |
| `PUT` | `/groups/flow` | Legacy compatibility: update default linear flow |

### Tasks & Attachments

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/tasks?q=` | Global tasks and search |
| `POST` | `/tasks` | Create a task |
| `GET` | `/tasks/:id` | Task details with attachments, groups, and timeline logs |
| `PATCH` | `/tasks/:id` | Update title/notes/subtasks (up to 500 subtasks, title <= 1000 chars) |
| `DELETE` | `/tasks/:id` | Delete task and attachment files |
| `POST` | `/tasks/:id/advance` | Advance workflow (optional `next_group_id`) |
| `POST` | `/tasks/:id/revert` | Revert workflow (optional `previous_group_id`) |
| `POST` | `/tasks/:id/move` | Move task to another group |
| `POST` | `/tasks/:id/drop-group` | Drag-drop into group (list add or workflow switch/move) |
| `POST` / `DELETE` | `/tasks/:id/groups/:group_id` | Add/remove task group membership |
| `PATCH` | `/tasks/:id/groups/:group_id/sort` | Update sort key within group |
| `GET` | `/tasks/:id/logs` | Change timeline |
| `POST` | `/tasks/:id/attachments` | Upload attachment (<= 32MB) |
| `GET` / `DELETE` | `/attachments/:id` | Authenticated download/preview or delete |

Script example:

```bash
export API_TOKEN="<your-api-token>"
curl -k -H "Authorization: Bearer $API_TOKEN" https://<host>:3443/api/v1/groups

curl -k -X POST https://<host>:3443/api/v1/tasks \
  -H "Authorization: Bearer $API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"title":"Write weekly report","group_id":"<list-id>"}'
```

## Testing

```bash
cd mytodo-api
go test ./...
```

Frontend build verification:

```bash
cd web
npm run build
```

## Operations & Backups

```bash
curl -k https://<host>:3443/health
docker logs -f nest-api
docker logs -f nest-web
docker restart nest-api
```

Backups must include:

- `mytodo-api/storage/production.db`
- `mytodo-api/storage/attachments-prod/`

SQLite uses WAL mode; stop the API container or use an online SQLite backup tool before copying. Change the initial password after your first login and keep your API token secure.

## Compatibility Notes

The product display name is `p2611001`. For compatibility with existing deployments, the `mytodo-api` directory, `bin/nest-api` binary, `nest-api` / `nest-web` container names, and `nest_session` cookie name are retained.
