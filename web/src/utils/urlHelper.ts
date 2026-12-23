// Seerr's getHostAndPort() targets its own single Node process (Next +
// Express share one port there). In this rewrite, Next and the Go API are
// separate processes, so server-side fetches in getInitialProps need the
// Go API's own address instead — set via API_INTERNAL_URL (Docker/compose
// wire this to the Go container; it defaults to the Go server's own default
// port for local `next dev`).
export function getApiInternalBaseUrl(): string {
  return process.env.API_INTERNAL_URL || 'http://127.0.0.1:5055';
}
