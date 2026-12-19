# syntax=docker/dockerfile:1

FROM golang:1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/castrarium ./cmd/castrarium

FROM alpine:latest
RUN apk add --no-cache ca-certificates
COPY --from=build /out/castrarium /usr/local/bin/castrarium
EXPOSE 8080
ENTRYPOINT ["castrarium"]
