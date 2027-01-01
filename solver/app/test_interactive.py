"""Interactive sessions: lifecycle, caps and input against a fake pool; plus, with LOCKSMITH_BROWSER_TESTS=1, a real
Camoucat session where a person's click sets a cookie that comes back on finish."""

import contextlib
import http.server
import os
import threading
import unittest

from app import interactive


class FakeMouse:
    def __init__(self, log):
        self.log = log

    async def move(self, x, y):
        self.log.append(("move", x, y))

    async def down(self, button="left"):
        self.log.append(("down", button))

    async def up(self, button="left"):
        self.log.append(("up", button))

    async def wheel(self, dx, dy):
        self.log.append(("wheel", dx, dy))


class FakeKeyboard:
    def __init__(self, log):
        self.log = log

    async def down(self, k):
        self.log.append(("kdown", k))

    async def up(self, k):
        self.log.append(("kup", k))

    async def insert_text(self, t):
        self.log.append(("text", t))


class FakePage:
    def __init__(self):
        self.log = []
        self.mouse = FakeMouse(self.log)
        self.keyboard = FakeKeyboard(self.log)
        self.url = "https://site.example/login"

    async def goto(self, url, **kw):
        self.url = url

    async def screenshot(self, **kw):
        return b"\xff\xd8jpeg"

    async def evaluate(self, js):
        return "Mozilla/5.0 Fake"


class FakeContext:
    def __init__(self, kw):
        self.kw = kw
        self.page = FakePage()
        self.closed = False

    async def new_page(self):
        return self.page

    async def cookies(self):
        return [{"name": "cf_clearance", "value": "abc", "domain": "site.example"}, {"name": "sid", "value": "9", "domain": "site.example"}]


class FakePool:
    def __init__(self):
        self.contexts = []

    @contextlib.asynccontextmanager
    async def context(self, **kw):
        c = FakeContext(kw)
        self.contexts.append(c)
        try:
            yield c
        finally:
            c.closed = True


class InteractiveTests(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        interactive._sessions.clear()
        self.pool = FakePool()

    async def asyncTearDown(self):
        for sid in list(interactive._sessions):
            await interactive.cancel(sid)

    async def test_finish_returns_the_jar_and_closes_the_context(self):
        s = await interactive.start("https://site.example/login", pool=self.pool)
        self.assertEqual(self.pool.contexts[0].kw["viewport"], interactive.VIEWPORT)
        r = await interactive.finish(s.id)
        self.assertEqual(r["cookieHeader"], "cf_clearance=abc; sid=9")
        self.assertEqual(r["userAgent"], "Mozilla/5.0 Fake")
        self.assertTrue(self.pool.contexts[0].closed)
        with self.assertRaises(interactive.NotFound):
            await interactive.get(s.id)

    async def test_the_proxy_reaches_the_context(self):
        await interactive.start("https://x.example", proxy={"server": "http://p:1"}, pool=self.pool)
        self.assertEqual(self.pool.contexts[0].kw["proxy"], {"server": "http://p:1"})

    async def test_at_most_three_sessions(self):
        for _ in range(interactive.MAX_SESSIONS):
            await interactive.start("https://x.example", pool=self.pool)
        with self.assertRaises(interactive.AtCapacity):
            await interactive.start("https://x.example", pool=self.pool)

    async def test_cancel_closes_and_is_repeatable(self):
        s = await interactive.start("https://x.example", pool=self.pool)
        await interactive.cancel(s.id)
        await interactive.cancel(s.id)
        self.assertTrue(self.pool.contexts[0].closed)

    async def test_a_failed_start_closes_the_context(self):
        class Boom(FakePage):
            async def goto(self, url, **kw):
                raise RuntimeError("no route")

        class BoomPool(FakePool):
            @contextlib.asynccontextmanager
            async def context(self, **kw):
                async with super().context(**kw) as c:
                    c.page = Boom()
                    yield c

        pool = BoomPool()
        with self.assertRaises(RuntimeError):
            await interactive.start("https://x.example", pool=pool)
        self.assertTrue(pool.contexts[0].closed)
        self.assertEqual(interactive._sessions, {})

    async def test_sweep_closes_idle_and_old_sessions_only(self):
        idle = await interactive.start("https://x.example", pool=self.pool)
        old = await interactive.start("https://x.example", pool=self.pool)
        fresh = await interactive.start("https://x.example", pool=self.pool)
        base = fresh.created
        idle.seen = base - interactive.IDLE_S - 1
        old.created = base - interactive.HARD_CAP_S - 1
        old.seen = base  # watched, but past the hard cap
        self.assertEqual(await interactive.sweep(now=base), 2)
        self.assertEqual(list(interactive._sessions), [fresh.id])

    async def test_frames_and_input_keep_a_session_alive(self):
        s = await interactive.start("https://x.example", pool=self.pool)
        s.seen -= 100
        before = s.seen
        self.assertTrue((await s.frame()).startswith(b"\xff\xd8"))
        self.assertGreater(s.seen, before)

    async def test_input_events_are_replayed_and_bad_ones_skipped(self):
        s = await interactive.start("https://x.example", pool=self.pool)
        await s.input([
            {"type": "mouse_move", "x": 5, "y": 6},
            {"type": "mouse_down", "x": 7, "y": 8, "button": "right"},
            {"type": "mouse_up", "button": "weird"},
            {"type": "wheel", "deltaY": 120},
            {"type": "key_down", "key": "Shift"}, {"type": "key_up", "key": "Shift"},
            {"type": "type", "text": "hello"},
            {"type": "mouse_move"},  # missing x and y
            {"type": "unknown"},
            {"type": "key_down", "key": "x" * 100},  # too long to be a key
        ])
        self.assertEqual(s.page.log, [("move", 5.0, 6.0), ("move", 7.0, 8.0), ("down", "right"), ("up", "left"), ("wheel", 0.0, 120.0),
                                      ("kdown", "Shift"), ("kup", "Shift"), ("text", "hello")])

    async def test_at_most_fifty_events_per_call(self):
        s = await interactive.start("https://x.example", pool=self.pool)
        await s.input([{"type": "mouse_move", "x": i, "y": i} for i in range(200)])
        self.assertEqual(len(s.page.log), interactive.MAX_EVENTS)


PAGE = b"""<html><head><title>Human check</title></head><body style="margin:0">
<div id=b style="position:fixed;left:100px;top:100px;width:200px;height:100px;background:#36c"
 onclick="document.cookie='human=yes; path=/'; document.title='Solved'">I am human</div>
<input id=t style="position:fixed;left:100px;top:300px;width:200px" oninput="document.cookie='typed='+this.value+'; path=/'">
</body></html>"""


class Site(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(PAGE)))
        self.end_headers()
        self.wfile.write(PAGE)

    def log_message(self, *a):
        pass


@unittest.skipUnless(os.environ.get("LOCKSMITH_BROWSER_TESTS") == "1", "needs the browser")
class RealBrowserSession(unittest.IsolatedAsyncioTestCase):
    @classmethod
    def setUpClass(cls):
        cls.httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
        cls.url = f"http://127.0.0.1:{cls.httpd.server_address[1]}/"
        threading.Thread(target=cls.httpd.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        cls.httpd.shutdown()

    async def test_a_click_and_typing_come_back_as_cookies(self):
        interactive._sessions.clear()
        s = await interactive.start(self.url)
        try:
            frame = await s.frame()
            self.assertTrue(frame.startswith(b"\xff\xd8"), "a JPEG")
            await s.input([{"type": "mouse_move", "x": 150, "y": 150}, {"type": "mouse_down", "x": 150, "y": 150}, {"type": "mouse_up"},
                           {"type": "mouse_move", "x": 150, "y": 310}, {"type": "mouse_down", "x": 150, "y": 310}, {"type": "mouse_up"},
                           {"type": "type", "text": "abc"}])
            r = await interactive.finish(s.id)
        finally:
            await interactive.cancel(s.id)
        self.assertIn("human=yes", r["cookieHeader"])
        self.assertIn("typed=abc", r["cookieHeader"])
        self.assertIn("Firefox", r["userAgent"])
        self.assertEqual(interactive._sessions, {})


if __name__ == "__main__":
    unittest.main()
