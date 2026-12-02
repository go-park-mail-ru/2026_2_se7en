COVERAGE_FILE ?= coverage.out
SWAG ?= $(shell go env GOPATH)/bin/swag
PROTOC ?= protoc

.PHONY: coverage generate_swagger generate_proto

coverage:
	go test -coverpkg=./... -coverprofile=$(COVERAGE_FILE) ./...
	go tool cover -func=$(COVERAGE_FILE)

generate_swagger:
	$(SWAG) init -g cmd/server/main.go --v3.1 -o ./docs

generate_proto:
	$(PROTOC) -I . \
		--go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto \
		proto/auth/v1/users.proto \
		proto/media/v1/files.proto \
		proto/messenger/v1/ws.proto