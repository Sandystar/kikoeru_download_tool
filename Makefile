APP_NAME := kikoeru_download_tool
VERSION := $(shell grep 'const Version =' internal/version/version.go | sed -E 's/.*"([^"]+)".*/\1/')

.PHONY: frontend test build-desktop build-server docker clean

frontend:
	cd frontend && npm install && npm run build

test:
	go test -v ./...

build-desktop: frontend
	mkdir -p dist
	go build -tags production -ldflags "-w -s" -o dist/$(APP_NAME) ./cmd/desktop

build-server: frontend
	mkdir -p dist
	CGO_ENABLED=0 go build -tags server -ldflags "-w -s" -o dist/$(APP_NAME)-server ./cmd/server

docker:
	docker build -t $(APP_NAME):$(VERSION) -t $(APP_NAME):latest .

clean:
	rm -rf dist frontend/dist
