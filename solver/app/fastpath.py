"""Tier 1: a request that copies a real browser's TLS and HTTP/2 fingerprint (curl_cffi, MIT), no browser.

Go's net/http and most HTTP libraries have a handshake that looks nothing like a browser's, which is a
detection signal of its own. Copying Chrome's is enough for sites that only check fingerprints or
headers. Anything that still looks like a challenge returns ``None`` so the next tier runs.
"""

from curl_cffi.requests import AsyncSession

from app.detect import is_challenge

# The profile curl_cffi impersonates and the User-Agent header it sends for it. The callers reuse this
# user agent on their own follow-up requests (Cloudflare ties cf_clearance to it), so it must be the
# real one for the profile, kept in one place.
PROFILE = "chrome124"
USER_AGENT = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)
FORM = "application/x-www-form-urlencoded"


def proxy_url(proxy: dict | None) -> str | None:
    """Render Playwright's {server, username, password} proxy as the single URL curl_cffi takes."""
    if not proxy or not proxy.get("server"):
        return None
    server = proxy["server"]
    username = proxy.get("username")
    if not username:
        return server
    scheme, _, hostport = server.partition("://")
    return f"{scheme}://{username}:{proxy.get('password', '')}@{hostport}"


async def try_fast_path(
    url: str,
    timeout_s: float,
    proxy: dict | None = None,
    insecure: bool = False,
    headers: dict[str, str] | None = None,
    method: str = "GET",
    post_data: str = "",
) -> dict | None:
    """Return a result dict for a clean response, or None when the page is (still) a challenge or the
    request failed. ``insecure`` skips certificate checks and is only set after a pinned certificate
    matched (see certpin). A POST sends ``post_data`` (already form-encoded) as a form."""
    post = method == "POST"
    try:
        async with AsyncSession() as session:
            kwargs = {"data": post_data, "headers": {"Content-Type": FORM, **(headers or {})}} if post else {
                "headers": headers or None}
            resp = await (session.post if post else session.get)(
                url,
                impersonate=PROFILE,
                timeout=timeout_s,
                allow_redirects=True,
                proxy=proxy_url(proxy),
                verify=not insecure,
                **kwargs,
            )
    except Exception:  # noqa: BLE001 - any failure here just means "try the next tier"
        return None

    html = resp.text
    if is_challenge(resp.status_code, dict(resp.headers), html):
        return None
    cookies = [
        {"name": c.name, "value": c.value, "domain": c.domain, "path": c.path}
        for c in resp.cookies.jar
    ]
    return {
        "html": html,
        "user_agent": USER_AGENT,
        "cookies": cookies,
        "status": resp.status_code,
        "url": str(resp.url),
    }
