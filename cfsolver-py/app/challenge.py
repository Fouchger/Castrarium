"""Cloudflare challenge detection and Turnstile checkbox handling.

Original implementation for this project (not ported from Byparr or any
other anti-bot tool -- see issue #201 for why): poll the page title for
Cloudflare's own "Just a moment..." interstitial, and if a Turnstile
checkbox iframe is offered, click it the way a real visitor would,
moving the mouse there over a few steps with small jitter rather than
teleporting the cursor straight to it, since a straight-line instant
click is itself a simple behavioral bot signal.

Not every challenge shows an interstitial at all: a plain JS "managed
challenge" can run invisibly in the background (no title change, no
widget) and only set cf_clearance a couple of seconds later -- found by
hand against nowsecure.nl, whose own page never shows "Just a moment"
but still needs a few seconds before the cookie lands. Both this and the
interstitial case embed the same background verification script
(/cdn-cgi/challenge-platform/...), so its presence is the signal used to
decide whether it's worth waiting for cf_clearance at all, rather than
adding dead latency to every plain, non-challenged page this ever runs
against.
"""

import asyncio
import random
import time

from playwright.async_api import BrowserContext, Page

CHALLENGE_TITLE_MARKER = "Just a moment"
CHALLENGE_SCRIPT_MARKER = "challenge-platform"
CLEARANCE_COOKIE_NAME = "cf_clearance"
POLL_INTERVAL_S = 0.5
CLICK_COOLDOWN_S = 4.0
MOVE_STEPS = 12


async def challenge_present(page: Page) -> bool:
    """Report whether Cloudflare's own interstitial is currently up."""
    try:
        title = await page.title()
    except Exception:
        return False
    return CHALLENGE_TITLE_MARKER in title


async def find_turnstile_box(page: Page) -> dict | None:
    """Return the on-screen box of a Cloudflare Turnstile widget iframe,
    or None if none is present. Turnstile's own checkbox sits near the
    left edge of its widget, so a click offset a little in from the box's
    (x, y) lands on it without needing to reach into the iframe's own
    (cross-origin) document.
    """
    frame_el = page.locator('iframe[src*="challenges.cloudflare.com"]')
    try:
        if await frame_el.count() == 0:
            return None
        box = await frame_el.first.bounding_box()
    except Exception:
        return None
    if not box or box["width"] == 0 or box["height"] == 0:
        return None
    return box


async def humanized_click(page: Page, x: float, y: float) -> None:
    """Move the mouse to (x, y) over a few steps with small random jitter
    and a brief down/up, instead of jumping the cursor straight there."""
    start_x = x - random.uniform(80, 160)
    start_y = y - random.uniform(40, 100)
    for i in range(1, MOVE_STEPS + 1):
        frac = i / MOVE_STEPS
        ix = start_x + (x - start_x) * frac + random.uniform(-2, 2)
        iy = start_y + (y - start_y) * frac + random.uniform(-2, 2)
        await page.mouse.move(ix, iy)
        await asyncio.sleep(random.uniform(0.01, 0.03))
    await page.mouse.down()
    await asyncio.sleep(random.uniform(0.05, 0.12))
    await page.mouse.up()


async def wait_for_challenge(page: Page, timeout_s: float) -> None:
    """Poll until the interstitial clears or timeout_s runs out, clicking
    a Turnstile checkbox whenever one is offered. Most URLs aren't
    actually challenged, in which case this returns almost immediately.
    """
    deadline = time.monotonic() + timeout_s
    clicked = False
    next_click_at = 0.0
    while time.monotonic() < deadline:
        if not await challenge_present(page):
            return
        if not clicked and time.monotonic() >= next_click_at:
            box = await find_turnstile_box(page)
            if box:
                x = box["x"] + 30
                y = box["y"] + box["height"] / 2
                try:
                    await humanized_click(page, x, y)
                    clicked = True
                except Exception:
                    pass
            next_click_at = time.monotonic() + CLICK_COOLDOWN_S
        await asyncio.sleep(POLL_INTERVAL_S)


async def has_clearance_cookie(context: BrowserContext, url: str) -> bool:
    cookies = await context.cookies(url)
    return any(c.get("name") == CLEARANCE_COOKIE_NAME for c in cookies)


def looks_like_challenge(status: int, html: str) -> bool:
    """Whether a response -- from the curl_cffi fast path or a finished
    browser attempt alike -- still looks like a Cloudflare challenge
    rather than the real page. Used to decide whether the fast path
    should fall through to a browser, and whether a finished browser
    attempt should escalate to the Camoucat fallback tier.
    """
    if status in (403, 503):
        return True
    return CHALLENGE_TITLE_MARKER in html or CHALLENGE_SCRIPT_MARKER in html


async def wait_for_clearance(context: BrowserContext, page: Page, url: str, timeout_s: float) -> None:
    """After the interstitial (if any) has cleared, wait a little longer
    for cf_clearance itself if the page's background verification script
    is present and the cookie hasn't landed yet -- covers the invisible,
    no-interstitial challenge case (see module docstring). A no-op, and
    fast, for any page that never loaded that script at all.
    """
    try:
        html = await page.content()
    except Exception:
        return
    if CHALLENGE_SCRIPT_MARKER not in html:
        return

    deadline = time.monotonic() + timeout_s
    while time.monotonic() < deadline:
        if await has_clearance_cookie(context, url):
            return
        await asyncio.sleep(POLL_INTERVAL_S)
