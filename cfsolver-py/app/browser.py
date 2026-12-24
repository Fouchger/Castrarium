"""Drives a single stealth-configured headless Firefox through a
Cloudflare challenge and hands back cookies/HTML/user agent -- the sidecar
service's equivalent of what internal/cfsolver's old chromedp
implementation did in-process, except out-of-process and on Firefox
rather than Chromium (see issue #201: Cloudflare's heuristics are heavily
Chromium/CDP-tuned, so the engine swap is itself worth trying).
"""

from playwright.async_api import async_playwright

from app.challenge import wait_for_challenge, wait_for_clearance
from app.stealth import STEALTH_JS

CHALLENGE_TIMEOUT_S = 20.0


async def solve(url: str, max_timeout_ms: int) -> dict:
    """Load url in a fresh stealth Firefox context, wait out any
    Cloudflare challenge, and return {html, user_agent, cookies, status}.
    """
    timeout_s = max_timeout_ms / 1000
    challenge_timeout_s = min(CHALLENGE_TIMEOUT_S, timeout_s)

    async with async_playwright() as pw:
        browser = await pw.firefox.launch(headless=True)
        try:
            context = await browser.new_context(viewport={"width": 1920, "height": 1080})
            await context.add_init_script(STEALTH_JS)
            page = await context.new_page()

            response = await page.goto(
                url, timeout=max_timeout_ms, wait_until="domcontentloaded"
            )
            await wait_for_challenge(page, challenge_timeout_s)
            await wait_for_clearance(context, page, url, challenge_timeout_s)

            html = await page.content()
            user_agent = await page.evaluate("() => navigator.userAgent")
            cookies = await context.cookies(url)
            status = response.status if response else 0

            return {
                "html": html,
                "user_agent": user_agent,
                "cookies": cookies,
                "status": status,
            }
        finally:
            await browser.close()
