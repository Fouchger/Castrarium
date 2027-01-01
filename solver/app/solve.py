"""Tier orchestration: cheapest first, each inside what is left of the caller's time budget.

Also keeps two small pieces of state so repeated solves stay cheap: a per-host lock (one solve per site at a
time, so ten parallel searches do not open ten browsers) and a per-host memory of the tier that worked (a
site that needed the browser is not asked the cheap way again for a while).
"""

import asyncio
import time
from dataclasses import dataclass, field
from urllib.parse import urlsplit

from app import browser, fastpath
from app.certpin import matches_pin
from app.detect import is_challenge

FAST_PATH_TIMEOUT_S = 5.0
MIN_BROWSER_TIMEOUT_S = 5.0
MEMORY_TTL_S = 3600.0


class SolveFailed(Exception):
    """Every tier ran and the page is still a challenge. ``tiers`` names the tiers that were tried."""

    def __init__(self, message: str, tiers: list[str] | None = None):
        super().__init__(message)
        self.tiers = tiers or []


@dataclass
class Params:
    url: str
    method: str = "GET"
    post_data: str = ""
    timeout_s: float = 60.0
    proxy: dict | None = None
    certificates: list[str] = field(default_factory=list)
    headers: dict[str, str] = field(default_factory=dict)


async def _impersonate(p: Params, budget_s: float, insecure: bool) -> dict | None:
    return await fastpath.try_fast_path(p.url, min(FAST_PATH_TIMEOUT_S, budget_s), p.proxy, insecure,
                                        p.headers or None, p.method, p.post_data)


async def _camoucat(p: Params, budget_s: float, insecure: bool) -> dict | None:
    return await browser.run(p.url, max(budget_s, MIN_BROWSER_TIMEOUT_S), p.proxy, insecure, p.headers or None,
                             p.method, p.post_data)


# (name, async function(params, budget_s, insecure)). Replaceable in tests.
TIERS = [("impersonate", _impersonate), ("camoucat", _camoucat)]

_remembered: dict[str, tuple[str, float]] = {}
_locks: dict[str, tuple[asyncio.Lock, int]] = {}


def _host(url: str) -> str:
    return (urlsplit(url).netloc or url).lower()


def _order(host: str) -> list[tuple]:
    """The tiers to try: the one that worked for this host first (while the memory is fresh), then the rest."""
    hit = _remembered.get(host)
    if hit and time.monotonic() - hit[1] < MEMORY_TTL_S:
        first = [t for t in TIERS if t[0] == hit[0]]
        return first + [t for t in TIERS if t[0] != hit[0]]
    return list(TIERS)


class _HostLock:
    """An asyncio lock per host that disappears when nobody holds or waits for it."""

    def __init__(self, host: str):
        self.host = host

    async def __aenter__(self):
        lock, n = _locks.get(self.host, (asyncio.Lock(), 0))
        _locks[self.host] = (lock, n + 1)
        await lock.acquire()

    async def __aexit__(self, *exc):
        lock, n = _locks[self.host]
        lock.release()
        if n <= 1:
            del _locks[self.host]
        else:
            _locks[self.host] = (lock, n - 1)


async def solve(p: Params) -> dict:
    """Run the tiers and return the first clean result, tagged with ``tier``.

    A result whose page is still a challenge (a title such as "Just a moment...", or a 403/429/503 with the
    challenge markers) is never returned as a success, whatever cookies came with it: the tier counts as tried and
    the next one runs. The guard is here, and not only in each tier, so that no tier can skip it.

    Raises SolveFailed when none clears the challenge. Other errors (a site that cannot be reached, a
    browser that cannot start) propagate from the last tier so the caller sees the real reason.
    """
    host = _host(p.url)
    async with _HostLock(host):
        start = time.monotonic()
        insecure = await matches_pin(p.url, p.certificates)
        last_error: Exception | None = None
        tried: list[str] = []
        for name, run in _order(host):
            left = p.timeout_s - (time.monotonic() - start)
            if left <= 0:
                break
            tried.append(name)
            try:
                result = await run(p, left, insecure)
            except Exception as exc:  # noqa: BLE001 - remember it, try the next tier
                last_error = exc
                continue
            if result is not None and is_challenge(result.get("status", 0), None, result.get("html", "")):
                result = None
            if result is not None:
                result["tier"] = name
                _remembered[host] = (name, time.monotonic())
                return result
        _remembered.pop(host, None)
    if last_error is not None:
        raise last_error
    raise SolveFailed(f"{p.url} is still behind a challenge after every tier tried ({', '.join(tried) or 'none, out of time'}).", tried)
