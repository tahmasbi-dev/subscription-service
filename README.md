# Subscription Service – Quick Start Guide

This guide covers everything you need to **get the service running** locally or in a development environment.

---

## Prerequisites

- **Go** 1.25+
- **PostgreSQL** 17+ (running)
- **Kafka** (or Redpanda) – for development you can use the provided `docker-compose.yml`
- **Make** (optional)

---

## 1. Clone & Install Dependencies

```bash
git clone <your-repo>
cd subscription-service
go mod tidy
```

---

## 2. Configure Environment

Copy the example environment file and adjust the values:

```bash
cp .env.example .env
```

Edit `.env` with your database URL and other settings:

```env
# Required: Database URL
DATABASE_URL=postgres://user:password@localhost:5432/subscription_db?sslmode=disable

# Optional: Override server port, Kafka brokers, etc.
SERVER_PORT=8080
KAFKA_BROKERS=localhost:9092
```

> **Note**: In development mode (default), a payment stub is used, so you don't need a real payment gateway.

---

## 3. Run Database Migrations

Migrations are located in the `migrations/` folder. Apply them in order:

```bash
# Using psql (example)
psql -d subscription_db -f migrations/000001_create_plan_table.up.sql
psql -d subscription_db -f migrations/000002_create_subscription_table.up.sql
psql -d subscription_db -f migrations/000003_create_outbox_table.up.sql
```

If you have `migrate` (golang-migrate) installed:

```bash
make migrate-up
```

Or use the manual command:

```bash
migrate -path migrations -database "postgres://user:password@localhost:5432/subscription_db?sslmode=disable" up
```

---

## 4. Start Kafka (if not already running)

For development, a `docker-compose.yml` is available in `deployment/dev/`:

```bash
docker-compose -f deployment/dev/docker-compose.yml up -d
```

This starts Kafka (and optionally Zookeeper) with the required topics pre‑configured.

---

## 5. Build & Run the Service

```bash
go run cmd/api/main.go
```

The server will start on the port defined in `.env` (default `8080`).

### Using Make

```bash
make run
```

---

## 6. Verify Health Check

```bash
curl http://localhost:8080/api/health
```

Should return:

```json
{"status":"ok"}
```

---

## 7. API Documentation (Swagger)

- Swagger UI: [http://localhost:8080/swagger](http://localhost:8080/swagger)
- OpenAPI JSON: [http://localhost:8080/docs/swagger.json](http://localhost:8080/docs/swagger.json)

To regenerate the docs after changing handlers:

```bash
make swag
# or
swag init -g cmd/api/main.go --parseDependency
```

---

## 8. Authentication

The service **does not perform authentication** itself. It expects the API Gateway to validate JWT tokens and inject the following headers:

| Header | Example | Description |
|--------|---------|-------------|
| `X-User-ID` | `user-123` | Unique user identifier |
| `X-User-Roles` | `customer, seller_real` | Comma‑separated list of roles |

Admin endpoints additionally require `admin` in the role list.

---

## 9. Available Make Commands

| Command | Description |
|---------|-------------|
| `make migrate-up` | Apply all pending migrations |
| `make migrate-down` | Roll back the last migration |
| `make migrate-status` | Show current migration version |
| `make migrate-create NAME=<name>` | Create a new migration file |
| `make swag` | Regenerate Swagger documentation |
| `make run` | Run the service |

---

## 10. Example API Calls

### List available plans (User)

```bash
curl -H "X-User-ID: user-123" \
     -H "X-User-Roles: customer" \
     http://localhost:8080/api/v1/subscriptions/plans
```

### Purchase a subscription

```bash
curl -X POST http://localhost:8080/api/v1/subscriptions/purchase \
     -H "X-User-ID: user-123" \
     -H "Content-Type: application/json" \
     -d '{"plan_id":1, "auto_renew":true}'
```

### Admin: Create a plan

```bash
curl -X POST http://localhost:8080/api/v1/admin/plans \
     -H "X-User-ID: admin-1" \
     -H "X-User-Roles: admin" \
     -H "Content-Type: application/json" \
     -d '{
           "title": "Gold Plan",
           "type": "yearly",
           "price_amount": 1200000,
           "allowed_roles": ["seller_real", "seller_legal"],
           "renewal_discount": 20,
           "auto_renew_default": true
         }'
```

---

## 11. Running Tests

```bash
go test ./...
```

Integration tests require a test database – see `pkg/testutil/postgres.go` for configuration.

---

## 12. Cleanup

To stop and remove containers:

```bash
docker-compose -f deployment/dev/docker-compose.yml down -v
```

To drop the database (if needed), run the down migrations or simply drop the schema.

---

## 13. Troubleshooting

| Issue | Solution |
|-------|----------|
| `DATABASE_URL is required` | Set `DATABASE_URL` in `.env` or as environment variable. |
| Kafka connection errors | Ensure Kafka is running and `KAFKA_BROKERS` points to the correct address. |
| Swagger page not loading | Run `make swag` to regenerate the `docs/` folder. |
| Permission errors on migrations | Make sure the database user has create/alter privileges. |

---

For any questions or support, contact the development team.