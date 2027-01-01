"""Interactive sessions: a person solves a challenge (or logs in) in a real browser, and the cookies come back.

The automatic tiers in solve.py end with the answer to one request. Some sites still cannot be passed by a machine
(a CAPTCHA, a login with a puzzle). For those a session stays open across several calls: the caller starts it on the
site's own address, polls screenshots of the page (about five a second) and forwards the person's mouse and keyboard,
and on ``finish`` gets the cookie jar and the browser's user agent back.

Design taken from Castrarium V1's cfsolver-py (interactive.py, our own code), with two changes: the picture and the
input travel over plain HTTP (a polled JPEG and a small POST) instead of a WebSocket, so the app can guard every call
with its normal session, permission and CSRF checks; and the page runs in the same Camoucat browser pool as the
automatic solves, so the fingerprint the challenge saw is the one later requests use.
"""

import asyncio
import contextlib
import time
import uuid

from app.browser import POOL

MAX_SESSIONS = 3
HARD_CAP_S = 600.0  # a session never lives longer than this, watched or not
IDLE_S = 120.0  # closed when nobody has asked for a frame or sent input for this long
VIEWPORT = {"width": 1280, "height": 800}
MAX_EVENTS = 50  # per input call
KEYS_OK = 64  # longest key name accepted


class AtCapacity(Exception):
    pass


class NotFound(Exception):
    pass


class Session:
    def __init__(self, sid: str, stack: contextlib.AsyncExitStack, context, page):
        self.id = sid
        self._stack = stack
        self.context = context
        self.page = page
        self.created = time.monotonic()
        self.seen = self.created
        self._closed = False

    def touch(self) -> None:
        self.seen = time.monotonic()

    async def frame(self) -> bytes:
        self.touch()
        return await self.page.screenshot(type="jpeg", quality=60)

    async def dispatch(self, ev: dict) -> None:
        kind = ev.get("type")
        btn = ev.get("button", "left")
        if btn not in ("left", "right", "middle"):
            btn = "left"
        if kind == "mouse_move":
            await self.page.mouse.move(float(ev["x"]), float(ev["y"]))
        elif kind == "mouse_down":
            await self.page.mouse.move(float(ev["x"]), float(ev["y"]))
            await self.page.mouse.down(button=btn)
        elif kind == "mouse_up":
            await self.page.mouse.up(button=btn)
        elif kind == "wheel":
            await self.page.mouse.wheel(float(ev.get("deltaX", 0)), float(ev.get("deltaY", 0)))
        elif kind == "key_down" and len(str(ev["key"])) <= KEYS_OK:
            await self.page.keyboard.down(str(ev["key"]))
        elif kind == "key_up" and len(str(ev["key"])) <= KEYS_OK:
            await self.page.keyboard.up(str(ev["key"]))
        elif kind == "type":
            await self.page.keyboard.insert_text(str(ev["text"])[:500])

    async def input(self, events: list[dict]) -> None:
        self.touch()
        for ev in events[:MAX_EVENTS]:
            with contextlib.suppress(KeyError, ValueError, TypeError):
                await self.dispatch(ev)

    async def jar(self) -> dict:
        cookies = await self.context.cookies()
        ua = await self.page.evaluate("() => navigator.userAgent")
        return {
            "cookies": cookies,
            "cookieHeader": "; ".join(f"{c['name']}={c['value']}" for c in cookies),
            "userAgent": ua,
            "url": self.page.url,
        }

    async def close(self) -> None:
        if self._closed:
            return
        self._closed = True
        with contextlib.suppress(Exception):
            await self._stack.aclose()


_sessions: dict[str, Session] = {}
_lock = asyncio.Lock()


async def start(url: str, proxy: dict | None = None, pool=None) -> Session:
    pool = pool or POOL
    async with _lock:
        if len(_sessions) >= MAX_SESSIONS:
            raise AtCapacity(f"{MAX_SESSIONS} interactive sessions are already open")
        stack = contextlib.AsyncExitStack()
        try:
            options: dict = {"viewport": dict(VIEWPORT)}
            if proxy:
                options["proxy"] = proxy
            context = await stack.enter_async_context(pool.context(**options))
            page = await context.new_page()
            await page.goto(url, wait_until="domcontentloaded", timeout=30000)
        except Exception:
            await stack.aclose()
            raise
        s = Session(uuid.uuid4().hex, stack, context, page)
        _sessions[s.id] = s
        return s


async def get(sid: str) -> Session:
    s = _sessions.get(sid)
    if s is None:
        raise NotFound(sid)
    return s


async def finish(sid: str) -> dict:
    s = await get(sid)
    try:
        return await s.jar()
    finally:
        await cancel(sid)


async def cancel(sid: str) -> None:
    async with _lock:
        s = _sessions.pop(sid, None)
    if s is not None:
        await s.close()


async def sweep(now: float | None = None) -> int:
    """Close sessions past the hard cap or idle too long. Returns how many."""
    now = time.monotonic() if now is None else now
    expired = [sid for sid, s in _sessions.items() if now - s.created > HARD_CAP_S or now - s.seen > IDLE_S]
    for sid in expired:
        await cancel(sid)
    return len(expired)


async def sweep_forever(every: float = 10.0) -> None:
    while True:
        await asyncio.sleep(every)
        with contextlib.suppress(Exception):
            await sweep()
