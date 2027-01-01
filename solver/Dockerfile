# Locksmith, Castrarium's Cloudflare solver sidecar (see issue #91).
# Tier 1 is curl_cffi (browser TLS fingerprint, no browser); tier 2 is Camoucat, an anti-detect Firefox,
# fetched at build time. Bookworm, not the floating slim tag, so the browser's system libraries resolve.
FROM python:3.12-slim-bookworm

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PORT=6970

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt \
    && apt-get update \
    && apt-get install -y --no-install-recommends curl libgtk-3-0 libx11-xcb1 libasound2 libdbus-glib-1-2 libxt6 xvfb \
    && camoucat fetch \
    # Locksmith launches the browser as Linux only, so the Windows and macOS font sets (about 1.6 GB, and
    # proprietary fonts we do not want to redistribute) are never used.
    && rm -rf /root/.cache/camoucat/browsers/*/*/fonts/M /root/.cache/camoucat/browsers/*/*/fonts/MW /root/.cache/camoucat/browsers/*/*/fonts/W \
    && apt-get clean && rm -rf /var/lib/apt/lists/*

COPY app/ app/

EXPOSE 6970
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD curl -fsS http://localhost:6970/health || exit 1
CMD ["sh", "-c", "uvicorn app.main:app --host 0.0.0.0 --port ${PORT}"]
