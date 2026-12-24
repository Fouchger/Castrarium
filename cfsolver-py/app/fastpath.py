"""curl_cffi-based fast path: try a lightweight TLS/JA3/JA4 + HTTP/2
-impersonating GET before ever launching a browser.

A plain HTTP client -- Go's net/http included -- produces a TLS
handshake and HTTP/2 frame ordering that looks nothing like a real
browser, which is itself a detection signal independent of anything
JS-level (see issue #217). curl_cffi (MIT) wraps curl-impersonate to
reproduce a real Chrome TLS/JA3/JA4 and HTTP/2 fingerprint, which is
enough on its own for Cloudflare's lighter tiers -- Bot Fight Mode, or a
site with no real JS challenge at all -- without ever paying for a
browser launch. Anything that still looks challenged falls through to
app/browser.py.
"""

from curl_cffi.requests import AsyncSession

from app.challenge import looks_like_challenge

IMPERSONATE_PROFILE = "chrome124"


async def try_fast_path(url: str, timeout_s: float) -> dict | None:
    """Return a solve()-shaped result if the fast path got a clean,
    non-challenged response, else None so the caller falls through to a
    full browser attempt.
    """
    try:
        async with AsyncSession() as session:
            resp = await session.get(
                url, impersonate=IMPERSONATE_PROFILE, timeout=timeout_s, allow_redirects=True
            )
    except Exception:
        return None

    html = resp.text
    if looks_like_challenge(resp.status_code, html):
        return None

    cookies = [
        {"name": name, "value": value, "domain": "", "path": "/"}
        for name, value in resp.cookies.items()
    ]
    return {
        "html": html,
        "user_agent": IMPERSONATE_PROFILE,
        "cookies": cookies,
        "status": resp.status_code,
    }
