.PHONY: fmt vet test generate web build image dev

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
