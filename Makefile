# Database migrations
MIGRATE_CMD := migrate -path migrations -database "postgres://subuser:subpassword@localhost:5432/sub_db?sslmode=disable"
migrate-up:
	$(MIGRATE_CMD) up

migrate-down:
	$(MIGRATE_CMD) down

migrate-status:
	$(MIGRATE_CMD) status

migrate-create:
	$(MIGRATE_CMD) create $(NAME) sql

swag:
	swag init -g cmd/api/main.go

run:
	go run .\cmd\api\main.go

air:
	air

#migrate create -ext sql -dir migrations -seq <migration_name>