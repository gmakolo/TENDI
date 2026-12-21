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
$env:COOKIE_SECURE = "false"
```

Do not commit `.env` or put real credentials in source files.

## Apply database migrations

Run the migration command from the project root:

```powershell
go run ./cmd/migrate up
```

Goose applies the initial no-op migration and the users/sessions migration. It records applied migrations in its `goose_db_version` table. The second migration creates only authentication tables.

## Run the API

```powershell
go run ./cmd/api
```

The API listens on port `8080`. `GET http://localhost:8080/health` checks that the API is running. The API can start even when database variables are missing; in that case, and whenever PostgreSQL cannot be reached, `GET http://localhost:8080/health/db` returns `503 Service Unavailable`. Authentication routes return `503` while the database is not configured.

## Authentication

All request bodies use JSON. Passwords must contain at least 8 characters. Email addresses are trimmed and converted to lowercase before they are stored or looked up.

Register an account:

```http
POST /auth/register
Content-Type: application/json

{"full_name":"Ada Example","email":"Ada@example.com","password":"a-strong-password"}
```

Log in. On success, the server sets the `tendi_session` cookie; the response contains only the user's ID, full name, and email.

```http
POST /auth/login
Content-Type: application/json

{"email":"ada@example.com","password":"a-strong-password"}
```

Read the authenticated user (the browser sends the cookie automatically):

```http
GET /auth/me
```

Log out and revoke the current session:

```http
POST /auth/logout
```

Passwords are stored as Argon2id hashes. Session tokens are random, expire after seven days, and are stored in PostgreSQL only as SHA-256 hashes. The raw session token is held in an HttpOnly, SameSite=Lax cookie and is never returned in JSON. `COOKIE_SECURE=false` supports local HTTP development; set `COOKIE_SECURE=true` when serving the API over HTTPS in production.

## Run tests

```powershell
go test ./...
```
