COVERAGE_FILE ?= coverage.out
SWAG ?= $(shell go env GOPATH)/bin/swag
PROTOC ?= protoc

.PHONY: coverage generate generate_easyjson generate_swagger generate_proto generate_local_certs

coverage:
	bash scripts/coverage.sh "$(COVERAGE_FILE)"

generate_swagger:
	$(SWAG) init -g cmd/auth/main.go --v3.1 -o ./docs

generate_proto:
	$(PROTOC) -I . \
		--go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/auth/v1/auth.proto \
		proto/auth/v1/users.proto \
		proto/media/v1/files.proto \
		proto/messenger/v1/ws.proto

generate_local_certs:
	bash scripts/generate-local-grpc-certs.sh

generate: generate_easyjson

generate_easyjson:
	bash scripts/generate-easyjson.sh
