.PHONY: assets build build-linux test check

assets:
	npm run build

build: assets
	go build -trimpath -ldflags="-s -w" -o bin/ottomap .

build-linux: assets
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/ottomap-linux-amd64 .

test:
	go test ./...

check:
	npm run types:check
	go vet ./...
	go test ./...
