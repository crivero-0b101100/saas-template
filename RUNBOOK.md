# Maptrix Server Runbook

This doc covers how to run, rerun, debug, and maintain the Maptrix server.

## Quick links
- Service unit: `/etc/systemd/system/maptrix.service`
- Env file: `/home/crivero/maptrix/.env.systemd`
- Logs: `journalctl -u maptrix.service`
- Nginx site: `/etc/nginx/sites-available/maptrix`
- Nginx logs: `/var/log/nginx/access.log`, `/var/log/nginx/error.log`
- App binary: `/home/crivero/maptrix/bin/maptrix`

## Local dev (foreground)
```bash
cd /home/crivero/maptrix

export DATABASE_URL="postgres://postgres:linecon0@136.115.239.130:5432/maptrix?sslmode=disable"
export ADDR=":8080"
export SECURE_COOKIES=false
export APP_BASE_URL="http://localhost:8080"
export STRIPE_SECRET_KEY="sk_test_..."
export STRIPE_PRICE_ID="price_..."
export STRIPE_WEBHOOK_SECRET="whsec_..."

/usr/bin/go run ./cmd/server
```

## Build and run binary
```bash
cd /home/crivero/maptrix
/usr/bin/go build -o /home/crivero/maptrix/bin/maptrix ./cmd/server

DATABASE_URL="postgres://postgres:linecon0@136.115.239.130:5432/maptrix?sslmode=disable" \
ADDR=":8080" \
SECURE_COOKIES=false \
APP_BASE_URL="http://localhost:8080" \
STRIPE_SECRET_KEY="sk_test_..." \
STRIPE_PRICE_ID="price_..." \
STRIPE_WEBHOOK_SECRET="whsec_..." \
/home/crivero/maptrix/bin/maptrix
```

## Systemd (production)
### Start / stop / restart
```bash
sudo systemctl start maptrix.service
sudo systemctl stop maptrix.service
sudo systemctl restart maptrix.service
```

### Status
```bash
sudo systemctl status maptrix.service --no-pager
```

### Logs
```bash
sudo journalctl -u maptrix.service -f
sudo journalctl -u maptrix.service -n 100 --no-pager
```

### Reload after env changes
If you edit `/home/crivero/maptrix/.env.systemd`, restart the service:
```bash
sudo systemctl restart maptrix.service
```

## Nginx (HTTPS reverse proxy)
### Check config and reload
```bash
sudo nginx -t
sudo systemctl reload nginx
```

### Logs
```bash
sudo tail -n 50 /var/log/nginx/access.log
sudo tail -n 50 /var/log/nginx/error.log
```

## Stripe checkout
### Required env vars
- `STRIPE_SECRET_KEY` (test key)
- `STRIPE_PRICE_ID` (recurring monthly $49)
- `STRIPE_WEBHOOK_SECRET` (optional but recommended)
- `APP_BASE_URL` (public base URL, e.g. `https://34.170.147.237`)

### Webhook
Create a webhook in Stripe:
- URL: `https://<your-host>/stripe/webhook`
- Events: `checkout.session.completed`, `customer.subscription.deleted`

## Common issues
### Signup fails: “Unable to create account”
- Check logs:
  ```bash
  sudo journalctl -u maptrix.service -n 50 --no-pager
  ```
- Most common: DB errors or missing columns.

### Checkout completes but no redirect
- Ensure HTTPS base URL matches Stripe success_url.
- If using HTTPS behind Nginx, set:
  - `APP_BASE_URL=https://<host>`
  - `SECURE_COOKIES=true`

### Server not reachable from browser
- Ensure service is running:
  ```bash
  sudo systemctl status maptrix.service --no-pager
  ```
- Ensure Nginx is running:
  ```bash
  sudo systemctl status nginx --no-pager
  ```
- Verify firewall and cloud rules allow ports 80/443.

### Database migrations
Apply SQL files in order:
```bash
psql "postgres://postgres:linecon0@136.115.239.130:5432/maptrix?sslmode=disable" -f /home/crivero/maptrix/db/migrations/001_create_users.sql
psql "postgres://postgres:linecon0@136.115.239.130:5432/maptrix?sslmode=disable" -f /home/crivero/maptrix/db/migrations/002_create_sessions.sql
psql "postgres://postgres:linecon0@136.115.239.130:5432/maptrix?sslmode=disable" -f /home/crivero/maptrix/db/migrations/003_create_sessions_v2.sql
psql "postgres://postgres:linecon0@136.115.239.130:5432/maptrix?sslmode=disable" -f /home/crivero/maptrix/db/migrations/004_add_billing_fields.sql
```

## Useful checks
```bash
# Is the app listening?
sudo ss -tulpn | grep ':8080'

# Is Nginx listening?
sudo ss -tulpn | grep ':80\|:443'

# Local HTTP/HTTPS
curl -v http://127.0.0.1:8080/
curl -vk https://127.0.0.1/
```
