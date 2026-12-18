# Postgres stage - the schema is applied by the app's migrations on startup
FROM postgres:16 AS pgsql
ENV POSTGRES_USER=app
ENV POSTGRES_DB=accounts

# Build stage
FROM golang:latest AS builder

LABEL maintainer="Geoffrey White <geoffpiercewhite@gmail.com>"

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Regenerate words.db from words.txt at build time rather than trusting a
# committed binary; drop any pre-existing one first since the generator
# panics on CREATE TABLE if the words table already exists.
RUN rm -f words.db && go run ./setup/dictionarysetup.go

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o main .

# Final stage
FROM scratch AS final

WORKDIR /app

COPY --from=builder /app/main .
COPY --from=builder /app/words.db .
COPY --from=builder /app/templates ./templates
COPY --from=builder /app/geofpwhite.us.png .
COPY --from=builder /app/pong/web/src ./pong/web/src

ENV DATABASE_URL=postgresql://app:app@db:5432/accounts?sslmode=disable
ENV REDIS_ADDR=redis:6379
# URL prefix the reverse proxy serves the app under; unset/empty serves from /.
ENV BASE_PATH=/games

EXPOSE 8080

CMD ["/app/main"]