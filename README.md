# Jyotish Go API

Go implementation of the Jyotish REST API. The `/api/ping`, `/api/calculate`, `/api/calculate/{section}`, and `/api/now` routes are registered. Chart routes calculate D1 positions and all divisional charts exposed by the legacy API, plus nakshatras and Vimshottari periods. Some optional `infolevel` modules remain unsupported.

## Requirements

- Go 1.24.5 or later

## Run

From the repository root, `make env` copies the example environment files
only when they do not already exist. Set `MYSQL_PASSWORD` in the root `.env`
and the matching `DB_PASSWORD` in `backend/.env`; existing files are never
overwritten. Then use:

```sh
make start         # Build and start MySQL, API and frontend in Docker
make mysql         # MySQL only
make backend       # API and MySQL
make frontend      # Frontend, API and MySQL
make status        # Service status
make logs          # Follow logs
make stop          # Stop services without deleting MySQL data
```

For terminal development, `make dev-backend` runs the API from `backend/`
after MySQL is started and configured. `make dev-frontend` runs Vite from
`frontend/`; run `npm ci` in that directory first. Run `make help` to list
the targets. `MYSQL_PASSWORD` is required for Docker targets; Docker Compose
reports an error if it is missing.

```sh
cd backend
# Configure backend/.env as above and start MySQL first.
go run ./cmd/api
```

Run the backend from the `backend` directory so its default ephemeris path resolves correctly. The server reads `.env` from the current working directory. Process environment variables override the file, and built-in defaults are used for missing settings. The file is optional; malformed or unreadable files prevent startup. Relative paths are resolved from the working directory. Restart the server after changing configuration. The local `.env` is ignored by Git; do not commit secrets.

The HTTP server listens on `:8080` by default:

### Local MySQL for a terminal-run API

From the repository root, set `MYSQL_PASSWORD` to a strong password in the
environment or root `.env`, then run:

```sh
docker compose up -d --wait mysql
```

MySQL listens only on `127.0.0.1:13306` on the host. Change the port with
`MYSQL_HOST_PORT` if needed and use the same port in `backend/.env` as
`DB_HOST`. Set `DB_PASSWORD` in `backend/.env` to the same value as
`MYSQL_PASSWORD`, then start or restart the API from `backend`. The frontend
can be started separately from `frontend` with `npm start`.

The root `.env` is read by Docker Compose; `backend/.env` is read by the
terminal-run API. If the API reports `Authentication is not configured`, its
`DB_HOST` is missing: check which directory it was started from and restart it
after configuring `backend/.env`. If MySQL credentials or connectivity are
wrong, the API reports the database initialization error at startup instead.

### Docker Compose

To run the React frontend, Go API, and MySQL together with Nginx, set
`MYSQL_PASSWORD` to a strong password in your environment or `.env`, then run
`docker compose up --build` from the repository root and open
`http://localhost:5600`. Set `FRONTEND_HOST_PORT` to change the frontend port
or `GO_HOST_PORT` to change the API's published port. See
[frontend/README.md](frontend/README.md) for local frontend development.
MySQL data, including users and sessions, persists in the `mysql_data` volume.
Changing `MYSQL_PASSWORD` after first initialization does not update the existing
database user's password; update the MySQL account separately. For HTTPS
deployments, configure TLS at your reverse proxy and set `AUTH_COOKIE_SECURE=true`.

Authentication is available when `DB_HOST` (for example `localhost:3306`),
`DB_USER`, `DB_PASSWORD`, and `DB_NAME` are configured; the database and user
must already exist. The app creates its user and session tables on startup.
Without `DB_HOST`, calculation endpoints remain available but authentication
endpoints return HTTP 503. Sessions use HTTP-only, same-site cookies and expire
after seven days. The calculator UI requires login, while calculation API routes
remain public for existing clients. Password recovery is not implemented.
Use HTTPS and deploy appropriate rate limiting before exposing login publicly.

| Variable | Default | Description |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | HTTP listen address |
| `APP_ENV` | `development` | Environment name; `production` enables JSON logs and Gin release mode |
| `EPHEMERIS_PATH` | `./swiss--eph/swetest/sweph` | Directory containing Swiss Ephemeris data files |
| `SHUTDOWN_TIMEOUT` | `10s` | Graceful shutdown deadline |
| `READ_HEADER_TIMEOUT` | `5s` | Maximum time to read request headers |
| `READ_TIMEOUT` | `15s` | Maximum time to read a request |
| `WRITE_TIMEOUT` | `2m` | Maximum time to write a response |
| `IDLE_TIMEOUT` | `60s` | Keep-alive idle timeout |

Durations use Go duration syntax, such as `20s` or `2m`. The server supports graceful shutdown on interrupt and termination signals.

## Migration notes

- Planned HTTP framework: Gin.
- Swiss Ephemeris integration uses [`github.com/tejzpr/go-swisseph`](https://github.com/tejzpr/go-swisseph) v1.0.2, a CGO binding. Building requires CGO and a C compiler.
- Swiss Ephemeris lunar and planetary data is in `backend/swiss--eph/swetest/sweph`, sourced from [aloistr/swisseph](https://github.com/aloistr/swisseph/tree/e28c26536716e03c4530c93d08996e8d1fbb6a23/ephe) at commit `e28c26536716e03c4530c93d08996e8d1fbb6a23` (2026-12-07). The data replaces the old files while retaining the same date segments; it is not the complete upstream dataset. Configure `EPHEMERIS_PATH` to change the data directory. The provider returns an error rather than silently accepting a Moshier fallback when Swiss files are unavailable.
- The provider uses Lahiri ayanamsha by default and supports the ayanamsha names currently exposed by the PHP API.
- Existing PHP API behavior is inventoried in [backend/docs/php-api-baseline.md](backend/docs/php-api-baseline.md).
- The Go service and binding are being used under AGPL-3.0-or-later. See [backend/docs/licensing.md](backend/docs/licensing.md) for the licensing decision and source-distribution obligations that must be met before public deployment.
- `/api/calculate` validates local date/time, timezone and DST inputs; `/api/now` uses the PHP endpoint's default coordinates and `+03:30` timezone unless `time_zone` is provided.
- `POST /api/calculate` accepts its calculation parameters as a JSON request body. See [openapi.yml](openapi.yml) for the request schema.
- `POST /api/calculate/{section}` accepts the same JSON body and returns the selected chart section alongside the chart's `user` metadata. Supported sections are `ashtakavarga`, `bhava`, `dasha`, `graha`, `houses`, `lagna`, `panchanga`, and `varga`. For `varga`, use the `varga` field to select divisional charts; it defaults to D1.
- Calculation support includes sidereal D1 positions, true-node-derived Ketu, ascendant/MC, house cusps and sign-based house occupants; requested divisional charts D2, D3, D4, D7, D9, D10, D12, D16, D20, D24, D27, D30, D40, D45, and D60; graha/lagna nakshatras; and Vimshottari periods using the requested `nesting`.
- Optional `infolevel=ayanamsa`, `infolevel=panchanga`, and `infolevel=ashtakavarga` are supported. Panchanga includes tithi, nakshatra, yoga, vara, and karana based on Swiss Ephemeris positions and sunrise calculations. Ashtakavarga returns the seven graha Bhinnashtakavarga tables. Strengths, yogas, transit, and remaining optional graha enrichment remain unsupported and return HTTP 501 rather than a success-shaped partial response. PHP golden-response comparison is pending availability of a PHP runtime and its dependencies.
