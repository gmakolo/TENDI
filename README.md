# TENDI

TENDI is an AI-powered business management platform for small businesses. The current project step provides a small Go API and its PostgreSQL foundation.

## Requirements

- Go 1.27.1 or newer
- PostgreSQL running locally (or a reachable PostgreSQL server)

## Set up PostgreSQL

Install PostgreSQL using the installer for your operating system, or use an existing PostgreSQL server. Start the PostgreSQL service, then create a local role and database. For example, from `psql` as a PostgreSQL administrator:

```sql
CREATE USER tendi WITH PASSWORD 'choose-a-local-password';
CREATE DATABASE tendi OWNER tendi;
```

Copy `.env.example` to `.env` and update the values for your local database. The application does not load `.env` files itself; set the variables in your terminal before running commands. In PowerShell, for example:

```powershell
$env:DB_HOST = "localhost"
$env:DB_PORT = "5432"
$env:DB_USER = "tendi"
$env:DB_PASSWORD = "choose-a-local-password"
$env:DB_NAME = "tendi"
$env:DB_SSLMODE = "disable"
$env:DB_MAX_CONNS = "5"
```

Do not commit `.env` or put real credentials in source files.

## Apply database migrations

Run the migration command from the project root:

```powershell
go run ./cmd/migrate up
```

The initial migration intentionally creates no business tables. Goose records applied migrations in its `goose_db_version` table.

## Run the API

```powershell
go run ./cmd/api
```

The API listens on port `8080`. `GET http://localhost:8080/health` checks that the API is running. The API can start even when database variables are missing; in that case, and whenever PostgreSQL cannot be reached, `GET http://localhost:8080/health/db` returns `503 Service Unavailable`.

## Run tests

```powershell
go test ./...
```
