FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download 2>/dev/null || true
COPY . .
RUN CGO_ENABLED=0 go build -o /out/castrarium .

FROM alpine:3.20
RUN adduser -D -u 10001 castrarium
USER castrarium
COPY --from=build /out/castrarium /usr/local/bin/castrarium
ENTRYPOINT ["/usr/local/bin/castrarium"]
