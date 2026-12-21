/**
 * @type {import('next').NextConfig}
 */
const nextConfig = {
  output: 'standalone',
  images: {
    unoptimized: true,
  },
  turbopack: {
    rules: {
      '*.svg': {
        loaders: ['@svgr/webpack'],
        as: '*.js',
      },
    },
  },
  // The Go server (cmd/server) reverse-proxies everything outside /api/v1/*
  // to this app, and /api/v1/* requests from the browser hit the Go server
  // directly (same origin, same port) — so no rewrites are needed here.
};

export default nextConfig;
