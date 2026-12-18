# Engine for various html games #

All game states implement a Game interface on the backend. That way games can be handled by the same thread despite being different games.

Check it out at <https://geof.geofpwhite.us/games>

## Running locally ##

Every link and websocket URL is built from the `BASE_PATH` environment variable, which is the URL prefix the app is served under. Production sets it to `/games` (in the `Dockerfile` and `docker-compose.yml`), because the reverse proxy mounts the app there. Leave it unset to serve from the root, which is what you want for `go run .`:

```sh
docker compose up -d db redis
DATABASE_URL='postgresql://app:app@localhost:5432/accounts?sslmode=disable' REDIS_ADDR=localhost:6379 go run .
# then open http://localhost:8080/
```

Note that the compose file doesn't publish Redis's port, so you need to add `ports: ["6379:6379"]` to the `redis` service, or run your own Redis. Websockets connect back to whichever host served the page, so there's no hostname to configure.

## Database migrations ##

The accounts schema lives in `accounts/sql/migrations` and is applied automatically on startup with [golang-migrate](https://github.com/golang-migrate/migrate). To change the schema, add a new pair of files instead of editing old ones:

```sh
go install -tags pgx5 github.com/golang-migrate/migrate/v4/cmd/migrate@latest
migrate create -ext sql -dir accounts/sql/migrations -seq add_some_column
```

Fill in the `.up.sql` (and `.down.sql`), then run `sqlc generate` from `accounts/`.
