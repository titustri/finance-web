.PHONY: dev up test lint build sqlc migration css css-watch

dev:
	docker compose up -d --wait mysql
	set -a && . ./.env && set +a && go run ./cmd/keuangan

up:
	docker compose up --build

# Integration test pakai MySQL compose; tiap test jalan di transaction yang di-rollback.
# Test migration (down/up) dan backup/restore (mengosongkan tabel) pakai DB terpisah supaya DB dev tidak tersentuh.
test:
	docker compose up -d --wait mysql
	docker compose exec -T mysql sh -c 'mysql -uroot -p"$$MYSQL_ROOT_PASSWORD" -e "CREATE DATABASE IF NOT EXISTS keuangan_migrasi; GRANT ALL PRIVILEGES ON keuangan_migrasi.* TO \"$$MYSQL_USER\"@\"%\"; CREATE DATABASE IF NOT EXISTS keuangan_backup; GRANT ALL PRIVILEGES ON keuangan_backup.* TO \"$$MYSQL_USER\"@\"%\";"' 2>/dev/null
	set -a && . ./.env && set +a && TEST_DATABASE_DSN="$$DATABASE_DSN" \
		TEST_MIGRASI_DSN="$$(echo "$$DATABASE_DSN" | sed 's#/[^/?]*?#/keuangan_migrasi?#')" \
		TEST_BACKUP_DSN="$$(echo "$$DATABASE_DSN" | sed 's#/[^/?]*?#/keuangan_backup?#')" go test ./...

lint:
	golangci-lint run

build:
	CGO_ENABLED=0 go build -o bin/keuangan ./cmd/keuangan

sqlc:
	sqlc generate

migration:
	@test -n "$(name)" || (echo "pakai: make migration name=<nama>" && exit 1)
	goose -dir migrations -s create $(name) sql

# Tailwind standalone CLI (tanpa Node). Versi di-pin; binary di bin/ (gitignored).
TAILWIND_VERSION := v4.3.5
TAILWIND_OS := $(if $(filter Darwin,$(shell uname -s)),macos,linux)
TAILWIND_ARCH := $(if $(filter arm64 aarch64,$(shell uname -m)),arm64,x64)
TAILWIND := bin/tailwindcss-$(TAILWIND_VERSION)

$(TAILWIND):
	mkdir -p bin
	curl -sSfL -o $@ https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSION)/tailwindcss-$(TAILWIND_OS)-$(TAILWIND_ARCH)
	chmod +x $@

css: $(TAILWIND)
	$(TAILWIND) -i web/styles/input.css -o web/static/app.css --minify

css-watch: $(TAILWIND)
	$(TAILWIND) -i web/styles/input.css -o web/static/app.css --watch

