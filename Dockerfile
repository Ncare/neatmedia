FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags="-s -w" -o /out/neatmedia-server ./cmd/server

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
