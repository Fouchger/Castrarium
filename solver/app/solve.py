"""Tier orchestration: cheapest first, each inside what is left of the caller's time budget."""

import time
from dataclasses import dataclass, field

from app import browser, fastpath
from app.certpin import matches_pin

FAST_PATH_TIMEOUT_S = 5.0
MIN_BROWSER_TIMEOUT_S = 5.0


class SolveFailed(Exception):
    """Every tier ran and the page is still a challenge."""


@dataclass
class Params:
    url: str
    timeout_s: float = 60.0
    proxy: dict | None = None
    certificates: list[str] = field(default_factory=list)
    headers: dict[str, str] = field(default_factory=dict)


# (name, coroutine function). Replaceable in tests.
TIERS = [("impersonate", fastpath.try_fast_path), ("camoucat", browser.run)]


async def solve(p: Params) -> dict:
    """Run the tiers in order and return the first clean result, tagged with ``tier``.

    Raises SolveFailed when none clears the challenge. Other errors (a site that cannot be reached, a
    browser that cannot start) propagate from the last tier so the caller sees the real reason.
    """
    start = time.monotonic()
    insecure = await matches_pin(p.url, p.certificates)
    last_error: Exception | None = None
    for i, (name, run) in enumerate(TIERS):
        left = p.timeout_s - (time.monotonic() - start)
        if left <= 0:
            break
        budget = min(FAST_PATH_TIMEOUT_S, left) if i == 0 else max(left, MIN_BROWSER_TIMEOUT_S)
        try:
            result = await run(p.url, budget, p.proxy, insecure, p.headers or None)
        except Exception as exc:  # noqa: BLE001 - remember it, try the next tier
            last_error = exc
            continue
        if result is not None:
            result["tier"] = name
            return result
    if last_error is not None:
        raise last_error
    raise SolveFailed(f"{p.url} is still behind a challenge after every tier.")
