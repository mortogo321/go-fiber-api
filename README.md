# Go Fiber REST API

![CI](https://github.com/mortogo321/go-fiber-api/actions/workflows/ci.yml/badge.svg)
![Go](https://img.shields.io/badge/go-1.27-blue)
![License](https://img.shields.io/badge/license-MIT-green)

A REST API proof of concept built with Go Fiber v3, featuring JWT authentication, PostgreSQL with GORM, Redis caching, and Docker multi-stage builds.

## Architecture

```
+---------------------------------------------------------+
|                      Client                             |
+----------------------+----------------------------------+
                       | HTTP
+----------------------v----------------------------------+
|                   Go Fiber v3                           |
|  +----------+  +----------+  +-----------------------+  |
|  |  Logger  |  |   JWT    |  |     Validator         |  |
|  |Middleware |  |Middleware|  |                       |  |
|  +----------+  +----------+  +-----------------------+  |
+---------------------------------------------------------+
|                    Handlers                             |
|  +--------------+  +--------------------------------+   |
|  |  Auth Handler |  |       Product Handler          |   |
|  +------+-------+  +----------+---------------------+   |
+---------+----------------------+-------------------------+
|         |        Services      |                         |
|         |  +-------------------+                         |
|         |  |   Cache Service   |                         |
|         |  +---------+---------+                         |
+---------+------------+-----------------------------------+
|         |            |         Data Layer                |
|  +------v-------+  +-v--------------+                   |
|  |  PostgreSQL  |  |     Redis      |                   |
|  |   (GORM)     |  |   (Cache)      |                   |
|  +--------------+  +----------------+                   |
+---------------------------------------------------------+
```

## Project Structure

```
.
├── main.go                 # Loads config, connects the stores, serves until SIGINT/SIGTERM
├── server/                 # Middleware and routes, plus the integration tests that drive them
├── handlers/
│   ├── auth.go             # Register, Login, GetProfile
│   └── product.go          # CRUD with cached reads
├── middleware/             # JWT, request log, rate limiter, security headers, CORS
├── services/
│   └── cache.go            # Redis cache-aside (Remember, InvalidatePattern)
├── database/               # PostgreSQL (GORM + AutoMigrate) and Redis connections
├── models/                 # User and Product
├── utils/                  # JWT signing, request validation, JSON envelope, error handler
├── config/                 # Environment-based configuration
├── Dockerfile              # Multi-stage, multi-arch build, non-root, HEALTHCHECK
└── docker-compose.yml      # App + PostgreSQL 18 + Redis 8 for local development
```

## Getting Started

### Run with Docker Compose

```bash
docker compose up --build
```

The API will be available at `http://localhost:3000`. To change a setting, copy `.env.example`
to `.env` first; Compose reads it.

Coming from an older checkout? PostgreSQL 18 does not open a version 17 volume.
`docker compose down -v` deletes the old one, including its data.

### Run Locally

Needs Go 1.27+, PostgreSQL and Redis. The app reads its settings from the environment, not from `.env`:

```bash
cp .env.example .env     # then edit it
set -a; . ./.env; set +a
go run .
```

### Test

```bash
make test
```

Tests that need no services always run. The integration tests empty the tables they use, so they
run only on a database and a Redis index that you name for them, and are skipped otherwise:

```bash
docker compose up -d --wait postgres redis
docker compose exec postgres createdb -U postgres gofiber_test
TEST_DB_NAME=gofiber_test TEST_REDIS_URL=redis://localhost:6379/15 make test
```

## API Endpoints

### Public

| Method | Path              | Description          |
|--------|-------------------|----------------------|
| POST   | `/api/auth/register` | Register a new user  |
| POST   | `/api/auth/login`    | Login and get JWT    |
| GET    | `/api/health`        | Health check         |

### Protected (Bearer Token Required)

| Method | Path                   | Description               |
|--------|------------------------|---------------------------|
| GET    | `/api/auth/profile`    | Get current user profile  |
| GET    | `/api/products?page=1&limit=20` | List products, newest first, up to 100 per page (cached) |
| GET    | `/api/products/:id`    | Get product by ID (cached)|
| POST   | `/api/products`        | Create a product          |
| PUT    | `/api/products/:id`    | Update a product          |
| DELETE | `/api/products/:id`    | Delete a product          |

## Key Design Patterns

- **Cache-aside**: Check Redis first, fall back to PostgreSQL, then fill the cache. Every page has its own key, writes drop them all, and a Redis outage only makes reads slower
- **JWT authentication**: Stateless auth with user ID and role in claims
- **Input validation**: Struct tag validation via `go-playground/validator`
- **Standardized responses**: One error handler gives every failure the same JSON envelope and keeps database messages out of it
- **Graceful shutdown**: `SIGINT` and `SIGTERM` stop new connections and give open requests 10 seconds to finish
- **Multi-stage Docker build**: Minimal production image (about 45MB, 16MB compressed)

## Environment Variables

| Variable      | Description             | Default          |
|---------------|-------------------------|------------------|
| `APP_ENV`     | `development`/`production`/`test` | `development` |
| `PORT`        | Server port             | `3000`           |
| `DB_HOST`     | PostgreSQL host         | `localhost`      |
| `DB_PORT`     | PostgreSQL port         | `5432`           |
| `DB_USER`     | PostgreSQL user         | `postgres`       |
| `DB_PASSWORD` | PostgreSQL password     | `postgres`       |
| `DB_NAME`     | PostgreSQL database     | `gofiber`        |
| `DB_SSLMODE`  | PostgreSQL SSL mode (`disable` locally, `require` in prod) | `disable` |
| `REDIS_URL`   | Redis URL (`rediss://` for TLS) | `redis://localhost:6379/0` |
| `JWT_SECRET`  | JWT signing key, at least 32 characters in production | `changeme` |
| `TEST_DB_NAME`, `TEST_REDIS_URL` | Stores the integration tests may empty | not set |

## Security Notes

- Security headers via Fiber helmet, request IDs, and a 100 req/min per-IP rate limiter are enabled by default.
- With `APP_ENV=production` the app refuses to start on a `JWT_SECRET` shorter than 32 characters. Generate one with `openssl rand -hex 32`.
- The SQL log shows placeholders instead of values, so e-mails and password hashes stay out of it.
- Compose is for local development: it uses default passwords, and its databases listen on `127.0.0.1` only.

## License

MIT — see [LICENSE](LICENSE).
