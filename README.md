# Maptrix

Minimal SaaS application skeleton (Go + HTMX) with dashboard, login, signup, and settings pages.

## Structure
- `cmd/server/main.go` : HTTP server entrypoint
- `internal/app` : routing, templates
- `internal/models` : minimal user model
- `internal/db` : Postgres connection helper
- `db/migrations` : SQL migrations
- `static` : CSS

## Run
1. Ensure Go is installed.
2. Set a database URL (default is shown below).
3. Start the server.

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/maptrix?sslmode=disable"
export ADDR=":8080"
export SECURE_COOKIES="false"
export APP_BASE_URL="http://localhost:8080"
export STRIPE_SECRET_KEY="sk_test_..."
export STRIPE_PRICE_ID=""
export STRIPE_WEBHOOK_SECRET=""

go run ./cmd/server
```

Then visit `http://localhost:8080`.

## Migrations
Apply the migration in `db/migrations/001_create_users.sql` using your preferred migration tool.

## Billing (Stripe Checkout)
- Set `STRIPE_SECRET_KEY` to your Stripe test secret key.
- Set `STRIPE_PRICE_ID` to a recurring monthly price of $49 (USD). If left empty, the app will create a price on demand (not recommended for production).
- Set `STRIPE_WEBHOOK_SECRET` if you want webhook validation for subscription updates.
- Update `APP_BASE_URL` to your public URL (e.g. `http://34.170.147.237`).
