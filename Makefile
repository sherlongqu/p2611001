.PHONY: api web test build clean

api:
	cd mytodo-api && go run ./cmd/api

web:
	cd web && npm run dev

test:
	cd mytodo-api && go test ./...

build:
	mkdir -p bin
	cd mytodo-api && CGO_ENABLED=0 go build -o ../bin/nest-api ./cmd/api
	cd web && npm run build

clean:
	rm -rf web/dist bin mytodo-api-bin
