# Build: docker build -t goip-smsd .
FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-s -w -X github.com/sms-server/goip-sms/internal/version.Version=${VERSION}" -o /out/goip-smsd ./cmd/goip-smsd

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/goip-smsd /usr/local/bin/goip-smsd
# Run with your own non-root user in production; ensure SPOOL_DIR is writable.
ENTRYPOINT ["/usr/local/bin/goip-smsd"]
