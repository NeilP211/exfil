.PHONY: build test sim server

build: sim server

sim:
	cargo build

server:
	cd server && go build ./...

test:
	cargo test
	cd server && go test ./...
