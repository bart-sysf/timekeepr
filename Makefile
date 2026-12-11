.PHONY: fmt vet test generate web build image dev notices notices-check

fmt:
	gofmt -w cmd internal

vet:
	go vet ./...

test:
	go test -race ./...

generate:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate
	pnpm --dir web run generate:api

# Build the web app and embed it: replace everything in the embed directory except .gitkeep.
web:
	pnpm --dir web run build
	find internal/webassets/dist -mindepth 1 ! -name .gitkeep -delete
	cp -R web/dist/. internal/webassets/dist/

build: web
	go build -o bin/timekeepr ./cmd/timekeepr

image:
	docker build -t timekeepr:local .

dev:
	pnpm --dir web dev

# THIRD_PARTY_NOTICES.md: regenerate after a dependency change, or check it.
notices:
	tmp=$$(mktemp) && pnpm --dir web licenses list --prod --no-optional --json > $$tmp && go run ./cmd/notices -web-licenses $$tmp; rc=$$?; rm -f $$tmp; exit $$rc

notices-check:
	tmp=$$(mktemp) && pnpm --dir web licenses list --prod --no-optional --json > $$tmp && go run ./cmd/notices -check -web-licenses $$tmp; rc=$$?; rm -f $$tmp; exit $$rc
