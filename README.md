# Engine for various html games #

All game states implement a Game interface on the backend. That way games can be handled by the same thread despite being different games.

Check it out at <https://geof.geofpwhite.us/games>

## Database migrations ##

The accounts schema lives in `accounts/sql/migrations` and is applied automatically on startup with [golang-migrate](https://github.com/golang-migrate/migrate). To change the schema, add a new pair of files instead of editing old ones:

```sh
go install -tags pgx5 github.com/golang-migrate/migrate/v4/cmd/migrate@latest
migrate create -ext sql -dir accounts/sql/migrations -seq add_some_column
```

Fill in the `.up.sql` (and `.down.sql`), then run `sqlc generate` from `accounts/`.
