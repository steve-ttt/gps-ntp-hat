GO ?= go
LDFLAGS := -s -w

build:
	$(GO) build -o bin/gps-oled ./cmd/gps-oled

test:
	$(GO) vet ./...
	$(GO) test ./...

cross:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/gps-oled-linux-arm64 ./cmd/gps-oled
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/gps-oled-linux-arm ./cmd/gps-oled

.PHONY: build test cross
