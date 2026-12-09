BINARY_NAME=unix-metric-agent
LDFLAGS=-s -w

all: linux-amd64 linux-arm64 freebsd-amd64

linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o bin/linux_amd64/$(BINARY_NAME) .

linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="$(LDFLAGS)" -o bin/linux_arm64/$(BINARY_NAME) .

freebsd-amd64:
	CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o bin/freebsd_amd64/$(BINARY_NAME) .

clean:
	rm -rf bin/
