FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X castrarium/internal/server.Version=${VERSION}" -o /out/castrarium ./cmd/castrarium

# Alpine instead of distroless: the app maps host folders (Settings > External Folders) by running
# `docker compose` against the socket-proxy sidecar, so the image needs the docker CLI and compose plugin.
# tzdata and the CA bundle are what distroless/static provided.
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata docker-cli docker-cli-compose \
 && addgroup -g 65532 -S nonroot && adduser -u 65532 -S -G nonroot -H -h /nonexistent -s /sbin/nologin nonroot
COPY --from=build /out/castrarium /castrarium
# Same uid as the distroless "nonroot" user, so existing volume ownership keeps working.
USER 65532:65532
EXPOSE 6969
HEALTHCHECK --interval=15s --timeout=3s --start-period=15s --retries=3 CMD ["/castrarium", "healthcheck"]
ENTRYPOINT ["/castrarium"]
