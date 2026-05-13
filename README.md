# Building Management System

REST API and small demo UI for managing buildings and apartments.

## Tech Stack

- Go
- Fiber
- SQLBoiler
- PostgreSQL
- Docker Compose

## Run Locally

Start the app and database:

```bash
docker compose up --build
```

Open the demo UI:

```text
http://localhost:8080
```

Open Swagger docs:

```text
http://localhost:8080/swagger
```

Health check:

```bash
curl http://localhost:8080/health
```

Stop everything:

```bash
docker compose down
```

Remove database data too:

```bash
docker compose down -v
```

## API Endpoints

### Buildings

List buildings:

```bash
curl http://localhost:8080/buildings
```

List buildings with apartments:

```bash
curl "http://localhost:8080/buildings?include=apartments"
```

Get one building:

```bash
curl http://localhost:8080/buildings/1
```

Create or update a building by unique name:

```bash
curl -X POST http://localhost:8080/buildings \
  -H "Content-Type: application/json" \
  -d '{"name":"Maple Heights","address":"120 Market Street"}'
```

Delete a building:

```bash
curl -X DELETE http://localhost:8080/buildings/1
```

### Apartments

List apartments:

```bash
curl http://localhost:8080/apartments
```

Get one apartment:

```bash
curl http://localhost:8080/apartments/1
```

List apartments in a building:

```bash
curl http://localhost:8080/apartments/building/1
```

Create or update an apartment by `building_id` and `number`:

```bash
curl -X POST http://localhost:8080/apartments \
  -H "Content-Type: application/json" \
  -d '{"building_id":1,"number":"4B","floor":4,"sq_meters":72}'
```

Delete an apartment:

```bash
curl -X DELETE http://localhost:8080/apartments/1
```

## Cloudflare Tunnel Sharing

Install `cloudflared` if it is not installed:

```bash
brew install cloudflared
```

With the app running on port `8080`, expose it:

```bash
cloudflared tunnel --url http://localhost:8080
```

Cloudflare prints a public URL like:

```text
https://example.trycloudflare.com
```

Share that URL to let someone access the local app/API. This exposes only the web app running on port `8080`, not your desktop.

## Development

Run unit tests:

```bash
go test ./...
```

Run integration tests against a local or Docker Postgres database:

```bash
INTEGRATION_DATABASE_URL="postgres://postgres:postgres@localhost:5432/building_management?sslmode=disable" go test ./internal/server
```

Run vet:

```bash
go vet ./...
```

Regenerate SQLBoiler models after schema changes:

```bash
PATH="$HOME/go/bin:$PATH" sqlboiler psql --output internal/models --pkgname models --wipe --no-tests
```

The SQLBoiler config is in `sqlboiler.toml`. The schema is in `internal/server/migrations/001_init.sql`.
