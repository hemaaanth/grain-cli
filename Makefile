.PHONY: build test install clean

build:
	go build -o grain .

test:
	go vet ./...
	go test ./...

install: build
	install -m 0755 grain $(or $(PREFIX),/usr/local/bin)/grain

clean:
	rm -f grain
