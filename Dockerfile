# --- Frontend build -------------------------------------------------------
FROM node:20-alpine AS web-build
WORKDIR /src/web
COPY web/package.json ./
RUN corepack enable && pnpm install --no-frozen-lockfile
COPY web/ ./
RUN pnpm run build

# --- Go build ---------------------------------------------------------------
FROM golang:1.23-alpine AS go-build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -o /out/castrarium ./cmd/server

# --- Runtime ----------------------------------------------------------------
FROM node:20-alpine
RUN adduser -D -u 10001 castrarium
WORKDIR /app

COPY --from=go-build /out/castrarium /usr/local/bin/castrarium

# Next.js standalone output: a minimal node_modules + server.js, plus the
# static assets and public folder it expects next to itself.
COPY --from=web-build /src/web/.next/standalone ./web
COPY --from=web-build /src/web/.next/static ./web/.next/static
COPY --from=web-build /src/web/public ./web/public

USER castrarium
EXPOSE 5055
ENTRYPOINT ["/usr/local/bin/castrarium"]
