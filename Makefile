.PHONY: build up down logs migrate

# Build the Docker image
build:
	docker compose -f docker-compose.prod.yml build

# Start the stack (detached)
up:
	docker compose -f docker-compose.prod.yml up -d

# Stop the stack
down:
	docker compose -f docker-compose.prod.yml down

# View logs
logs:
	docker compose -f docker-compose.prod.yml logs -f

# Run migrations manually (if needed)
migrate:
	docker compose -f docker-compose.prod.yml run --rm migration

# Full deploy: build + up
deploy: build up