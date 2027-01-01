"""Cloudflare challenge detection, kept free of any browser so it can be tested on its own.

A page is a challenge when Cloudflare says so (the ``cf-mitigated: challenge`` header) or when it
answers 403/429/503 with one of its known interstitial markers. A 200 page that merely loads the
background verification script (``/cdn-cgi/challenge-platform/``) is NOT a challenge: the real page was
served. V1 treated that as a challenge and paid for a browser for nothing.
"""

import re

CLEARANCE_COOKIE = "cf_clearance"
CHALLENGE_STATUSES = (403, 429, 503)

_TITLE = re.compile(r"<title[^>]*>(.*?)</title>", re.I | re.S)
_TITLE_MARKERS = ("just a moment", "attention required", "ddos-guard", "checking your browser")
# "challenge-platform" and "_cf_chl_opt" also match the escaped form a challenge page writes inside its script
# (\/cdn-cgi\/challenge-platform\/), which is all that is left of them when the title is translated or missing.
_BODY_MARKERS = ("cf-chl", "_cf_chl_opt", "challenge-platform", "cf-browser-verification", "challenges.cloudflare.com")
_HEAD_BYTES = 8192


def interstitial_title(html: str) -> bool:
    """True when the page title is one of the known challenge titles (any status)."""
    m = _TITLE.search(html[:_HEAD_BYTES])
    title = m.group(1).strip().lower() if m else ""
    return any(t in title for t in _TITLE_MARKERS)


def is_challenge(status: int, headers: dict[str, str] | None, html: str) -> bool:
    """Whether a response is a challenge page rather than the real page."""
    lowered = {k.lower(): v for k, v in (headers or {}).items()}
    if lowered.get("cf-mitigated", "").lower() == "challenge":
        return True
    if interstitial_title(html):
        return True
    if status in CHALLENGE_STATUSES:
        head = html[:_HEAD_BYTES].lower()
        return any(m in head for m in _BODY_MARKERS)
    return False


def loads_verification_script(html: str) -> bool:
    """True when the page loads Cloudflare's background verification, so a clearance cookie may still
    arrive a moment after the page is shown (an invisible challenge with no interstitial)."""
    return "/cdn-cgi/challenge-platform/" in html
