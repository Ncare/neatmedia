FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY go.mod go.sum ./
COPY . .

RUN go mod tidy && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/neatmedia-server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

COPY --from=builder /out/neatmedia-server /usr/local/bin/neatmedia-server

ENV NEATMEDIA_ADDR=:8090 \
    NEATMEDIA_CONFIG_DIR=/config \
    TZ=Asia/Shanghai

VOLUME ["/config", "/downloads", "/media"]
EXPOSE 8090

ENTRYPOINT ["/usr/local/bin/neatmedia-server"]
