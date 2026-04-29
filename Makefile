.PHONY: build run clean

build:
	go build -o bin/volcproxy ./cmd/volcproxy

run: build
	./bin/volcproxy start

clean:
	rm -rf bin/ data/proxy.db

install: build
	cp bin/volcproxy /usr/local/bin/volcproxy
