FROM golang:1.27-bookworm AS build

ARG SERVICE

WORKDIR /src

RUN apt-get update \
    && apt-get install -y --no-install-recommends protobuf-compiler libprotobuf-dev make \
    && rm -rf /var/lib/apt/lists/*

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10 \
    && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1

RUN make generate_proto

RUN CGO_ENABLED=0 go build -o /out/server ./cmd/${SERVICE}

FROM debian:bookworm-slim
ARG SERVICE
RUN if [ "$SERVICE" = "media" ]; then apt-get update && apt-get install -y --no-install-recommends ffmpeg ca-certificates && rm -rf /var/lib/apt/lists/*; fi

WORKDIR /app

COPY --from=build /out/server /app/server

ENTRYPOINT ["/app/server"]
