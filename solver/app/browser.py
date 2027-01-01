"""Tier 2: Camoucat, an anti-detect Firefox (MPL-2.0 browser, MIT launcher), driven through Playwright.

It runs the JavaScript challenge, clicks the Turnstile checkbox the way a person would, and hands back
the cookies, user agent and page. One browser per solve for now; a warm pool comes with the pool issue.
"""

import asyncio
import random
import time
import weakref

from camoucat.async_api import AsyncCamoucat
from playwright.async_api import BrowserContext, Page

from app.pool import BrowserPool
from app.detect import CLEARANCE_COOKIE, interstitial_title, is_challenge, loads_verification_script

POLL_INTERVAL_S = 0.5
CLICK_COOLDOWN_S = 4.0
MOVE_STEPS = 12


async def _title_is_challenge(page: Page) -> bool:
    try:
        return interstitial_title(f"<title>{await page.title()}</title>")
    except Exception:  # noqa: BLE001 - mid-navigation
        return False


async def _turnstile_box(page: Page) -> dict | None:
    """The on-screen box of a Turnstile iframe. Its checkbox sits near the left edge, so a click a little
    in from the box lands on it without reaching into the cross-origin frame."""
    frame = page.locator('iframe[src*="challenges.cloudflare.com"]')
    try:
        if await frame.count() == 0:
            return None
        box = await frame.first.bounding_box()
    except Exception:  # noqa: BLE001
        return None
    return box if box and box["width"] > 0 and box["height"] > 0 else None


async def _humanized_click(page: Page, x: float, y: float) -> None:
    """Move in small jittery steps and click, instead of teleporting the cursor."""
    sx, sy = x - random.uniform(80, 160), y - random.uniform(40, 100)
    for i in range(1, MOVE_STEPS + 1):
        f = i / MOVE_STEPS
        await page.mouse.move(sx + (x - sx) * f + random.uniform(-2, 2), sy + (y - sy) * f + random.uniform(-2, 2))
        await asyncio.sleep(random.uniform(0.01, 0.03))
    await page.mouse.down()
    await asyncio.sleep(random.uniform(0.05, 0.12))
    await page.mouse.up()


async def _wait_for_challenge(page: Page, timeout_s: float) -> None:
    deadline = time.monotonic() + timeout_s
    clicked, next_click = False, 0.0
    while time.monotonic() < deadline:
        if not await _title_is_challenge(page):
            return
        if not clicked and time.monotonic() >= next_click:
            box = await _turnstile_box(page)
            if box:
                try:
                    await _humanized_click(page, box["x"] + 30, box["y"] + box["height"] / 2)
                    clicked = True
                except Exception:  # noqa: BLE001
                    pass
            next_click = time.monotonic() + CLICK_COOLDOWN_S
        await asyncio.sleep(POLL_INTERVAL_S)


async def _wait_for_clearance(context: BrowserContext, page: Page, url: str, timeout_s: float) -> None:
    """An invisible challenge shows no interstitial but sets cf_clearance a moment later. Only wait when the
    page loads the verification script, so ordinary pages add no latency."""
    try:
        html = await page.content()
    except Exception:  # noqa: BLE001
        return
    if not loads_verification_script(html):
        return
    deadline = time.monotonic() + timeout_s
    while time.monotonic() < deadline:
        if any(c.get("name") == CLEARANCE_COOKIE for c in await context.cookies(url)):
            return
        await asyncio.sleep(POLL_INTERVAL_S)


MAX_BROWSER_SOLVES = 2

POOL = BrowserPool(lambda: AsyncCamoucat(headless=True, humanize=True, os="linux"))
_semaphores: "weakref.WeakKeyDictionary[asyncio.AbstractEventLoop, asyncio.Semaphore]" = weakref.WeakKeyDictionary()

_POST_JS = """async ([url, body, headers]) => {
  const r = await fetch(url, {method: 'POST', body, headers, credentials: 'include', redirect: 'follow'});
  return {status: r.status, url: r.url, text: await r.text()};
}"""


def _semaphore() -> asyncio.Semaphore:
    """At most MAX_BROWSER_SOLVES browser solves at once: each context costs a few hundred MB."""
    loop = asyncio.get_running_loop()
    if loop not in _semaphores:
        _semaphores[loop] = asyncio.Semaphore(MAX_BROWSER_SOLVES)
    return _semaphores[loop]


async def run(
    url: str,
    timeout_s: float,
    proxy: dict | None = None,
    insecure: bool = False,
    headers: dict[str, str] | None = None,
    method: str = "GET",
    post_data: str = "",
    pool: BrowserPool | None = None,
) -> dict | None:
    """Solve with Camoucat. Returns a result dict, or None when the page is still a challenge.

    A POST first opens the address as a normal page so the challenge is passed, then sends the form from inside
    that page (same cookies, same fingerprint), because a browser cannot navigate with a POST.
    """
    pool = pool or POOL
    deadline = time.monotonic() + timeout_s
    options: dict = {"viewport": {"width": 1920, "height": 1080}, "ignore_https_errors": insecure}
    if proxy:
        options["proxy"] = proxy
    async with _semaphore():
        async with pool.context(**options) as context:
            if headers:
                await context.set_extra_http_headers(headers)
            page = await context.new_page()
            last_status = {"v": 0}

            def _on_response(resp) -> None:
                # The newest main-frame document response is the real status once the challenge cleared.
                if resp.request.resource_type == "document" and resp.frame == page.main_frame:
                    last_status["v"] = resp.status

            page.on("response", _on_response)
            await page.goto(url, timeout=int(timeout_s * 1000), wait_until="domcontentloaded")
            await _wait_for_challenge(page, max(deadline - time.monotonic(), 1.0))
            await _wait_for_clearance(context, page, url, max(deadline - time.monotonic(), 1.0))

            status, final_url = last_status["v"], url
            if method == "POST":
                sent = {"Content-Type": "application/x-www-form-urlencoded"}
                out = await page.evaluate(_POST_JS, [url, post_data, sent])
                html, status, final_url = out["text"], out["status"], out["url"]
            else:
                html = await page.content()
            cookies = await context.cookies(url)
            user_agent = await page.evaluate("() => navigator.userAgent")

    # A page that is still a challenge is never a success, even when cf_clearance is in the jar: the cookie can be
    # set for a challenge that was then refused (403 + "Just a moment...").
    if is_challenge(status, None, html) or interstitial_title(html):
        return None
    return {"html": html, "user_agent": user_agent, "cookies": cookies, "status": status, "url": final_url}
