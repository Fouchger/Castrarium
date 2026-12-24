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
# The git commit this image was built from, baked into the binary itself
# (see internal/version) so Settings > Docker can tell whether dev has
# moved past it — unlike a version tag, this always matches what :dev or
# :latest actually contains, which is what install.sh pulls.
ARG COMMIT_SHA=local
COPY go.mod go.sum* ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -ldflags "-X github.com/Fouchger/Castrarium/internal/version.CommitSHA=${COMMIT_SHA}" -o /out/castrarium ./cmd/server

# --- Runtime ----------------------------------------------------------------
FROM node:20-alpine
# docker-cli + the compose plugin let Settings > Downloaders (internal/
# dockerctl) run `docker compose up/stop/pull/restart` against the sibling
# gluetun/qbittorrent services over the mounted /var/run/docker.sock.
# chromium is the real headless browser internal/cfsolver drives via
# chromedp to get past Cloudflare JS challenges -- it's an in-process Go
# module, not a separate container, so the browser it needs lives in this
# one image.
RUN apk add --no-cache docker-cli docker-cli-compose chromium
ENV CFSOLVER_CHROME_PATH=/usr/bin/chromium-browser
WORKDIR /app

COPY --from=go-build /out/castrarium /usr/local/bin/castrarium

# Next.js standalone output: a minimal node_modules + server.js, plus the
# static assets and public folder it expects next to itself.
COPY --from=web-build /src/web/.next/standalone ./web
COPY --from=web-build /src/web/.next/static ./web/.next/static
COPY --from=web-build /src/web/public ./web/public

# Stays root (no USER switch): /var/run/docker.sock is normally root-owned
# on the host, and Settings > Downloaders needs to read/write it. Whoever
# can reach this app's admin settings already has the same power that
# mounting the socket grants — see docker-compose.yml's comment on it.
EXPOSE 5055
ENTRYPOINT ["/usr/local/bin/castrarium"]
