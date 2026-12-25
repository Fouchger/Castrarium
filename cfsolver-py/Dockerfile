# cfsolver-py: a small Playwright/Firefox-driven stealth solver, run as
# its own sidecar container rather than in-process (see issue #201) --
# the headless-Firefox binary and its OS deps live only in this image.
# Pinned to bookworm, not the floating "slim" tag: Playwright 1.49's own
# `--with-deps` apt package list doesn't know trixie's renamed packages
# (e.g. libgdk-pixbuf2.0-0 -> libgdk-pixbuf-2.0-0), so it fails installing
# Firefox's dependencies there.
FROM python:3.12-slim-bookworm

ENV PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PORT=8191

WORKDIR /app

RUN apt-get update && \
    apt-get install -y --no-install-recommends curl && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt && \
    playwright install --with-deps firefox && \
    camoucat fetch && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

COPY app/ app/

EXPOSE 8191
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8191"]
