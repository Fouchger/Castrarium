FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/castrarium ./cmd/castrarium

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/castrarium /castrarium
USER nonroot:nonroot
EXPOSE 6969
HEALTHCHECK --interval=15s --timeout=3s --start-period=15s --retries=3 CMD ["/castrarium", "healthcheck"]
ENTRYPOINT ["/castrarium"]
