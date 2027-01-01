"""A warm Camoucat browser shared by every browser solve, closed after it has been idle for a while.

Starting Firefox takes seconds and a lot of memory; solves arrive in bursts (one search touches several
indexers), so one browser is kept and each solve gets its own isolated context (cookies, proxy and
headers per context). The browser is launched on demand and relaunched if it has died.
"""

import asyncio
import contextlib
import time

IDLE_SECONDS = 120.0
REAP_INTERVAL = 5.0


class BrowserPool:
    def __init__(self, launcher, idle_s: float = IDLE_SECONDS, reap_every: float = REAP_INTERVAL):
        """``launcher()`` returns an async context manager that yields a Playwright browser."""
        self._launcher = launcher
        self._idle_s = idle_s
        self._reap_every = reap_every
        self._lock = asyncio.Lock()
        self._cm = None
        self._browser = None
        self._active = 0
        self._last_used = time.monotonic()
        self._reaper: asyncio.Task | None = None
        self.launches = 0

    @property
    def running(self) -> bool:
        return self._browser is not None

    async def _ensure(self):
        async with self._lock:
            if self._browser is not None and not self._browser.is_connected():
                await self._close_locked()
            if self._browser is None:
                cm = self._launcher()
                self._browser = await cm.__aenter__()
                self._cm = cm
                self.launches += 1
            if self._reaper is None or self._reaper.done():
                self._reaper = asyncio.create_task(self._reap())
            return self._browser

    async def _close_locked(self) -> None:
        cm, self._cm, self._browser = self._cm, None, None
        if cm is not None:
            with contextlib.suppress(Exception):
                await cm.__aexit__(None, None, None)

    async def _reap(self) -> None:
        while True:
            await asyncio.sleep(self._reap_every)
            async with self._lock:
                if self._browser is None:
                    return
                if self._active == 0 and time.monotonic() - self._last_used >= self._idle_s:
                    await self._close_locked()
                    return

    @contextlib.asynccontextmanager
    async def context(self, **kwargs):
        """A fresh browser context (closed afterwards) from the shared browser."""
        browser = await self._ensure()
        self._active += 1
        ctx = None
        try:
            ctx = await browser.new_context(**kwargs)
            yield ctx
        finally:
            if ctx is not None:
                with contextlib.suppress(Exception):
                    await ctx.close()
            self._active -= 1
            self._last_used = time.monotonic()

    async def close(self) -> None:
        if self._reaper is not None:
            self._reaper.cancel()
        async with self._lock:
            await self._close_locked()
