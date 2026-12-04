# Towelie API

Towelie is a REST API built with [Laravel for Go](https://laravel.com/go).
Its stateless API routes are defined in `routes/api.go` and are mounted under
`/api`. The application also exposes the framework health check at `/up`.

## Run

Copy `.env.example` to `.env`, configure `DATABASE_URL`, then run:

```sh
go run .
```

The API version endpoint is available at `GET /api/version`.

## Test

```sh
go test ./...
go vet ./...
```

Use the Laravel for Go [documentation](https://laravel.com/go/docs) for routing,
validation, database, and other backend features.
