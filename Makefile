# Database migrations
MIGRATE_CMD=goose -dir migrations postgres "postgresql://$(DB_USER):$(DB_PASS)@$(DB_HOST):$(DB_PORT)/$(DB_NAME)?sslmode=disable"

migrate-up:
	$(MIGRATE_CMD) up

migrate-down:
	$(MIGRATE_CMD) down

migrate-status:
	$(MIGRATE_CMD) status

migrate-create:
	$(MIGRATE_CMD) create $(NAME) sql

#migrate create -ext sql -dir migrations -seq <migration_name>