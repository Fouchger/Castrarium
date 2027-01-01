"""Real-browser tests of the Camoucat tier against fake JavaScript challenges. They need the browser, so they only
run when LOCKSMITH_BROWSER_TESTS=1 (inside the image: docker run -e LOCKSMITH_BROWSER_TESTS=1 ...)."""

import asyncio
import http.server
import os
import threading
import unittest
from urllib.parse import parse_qs

from app import browser

CHALLENGE = b"""<html><head><title>Just a moment...</title></head><body>
<script src="/cdn-cgi/challenge-platform/x.js"></script>
<script>setTimeout(function(){document.cookie='cf_clearance=ok; path=/';
document.title='Login';document.body.innerHTML='<p id=real>real page</p>';},1500);</script></body></html>"""
STUCK = b"<html><head><title>Just a moment...</title></head><body>cf-chl</body></html>"



class Site(http.server.BaseHTTPRequestHandler):
    def _send(self, code, body, cookie=False):
        self.send_response(code)
        if cookie:
            self.send_header("Set-Cookie", "cf_clearance=refused; path=/")
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/stuck":
            self._send(503, STUCK)
        elif self.path == "/refused":
            # a clearance cookie is set, yet the page is the challenge again (403): never a success (#295)
            self._send(403, STUCK, cookie=True)
        else:
            self._send(200, CHALLENGE)

    def do_POST(self):
        n = int(self.headers.get("Content-Length", 0))
        form = parse_qs(self.rfile.read(n).decode())
        # A login that only works with the clearance cookie the challenge set, as on a protected tracker.
        if "cf_clearance=ok" in self.headers.get("Cookie", ""):
            self._send(200, f"<html><title>in</title>welcome {form.get('u', [''])[0]}</html>".encode())
        else:
            self._send(403, STUCK)

    def log_message(self, *a):
        pass


@unittest.skipUnless(os.environ.get("LOCKSMITH_BROWSER_TESTS") == "1", "needs the browser")
class BrowserTierTests(unittest.IsolatedAsyncioTestCase):
    @classmethod
    def setUpClass(cls):
        cls.srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()
        cls.base = f"http://127.0.0.1:{cls.srv.server_address[1]}"

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()

    async def asyncTearDown(self):
        await browser.POOL.close()

    async def test_javascript_challenge_clears_and_returns_cookie_and_real_page(self):
        r = await browser.run(self.base + "/js", 60)
        self.assertIsNotNone(r)
        self.assertIn("real page", r["html"])
        self.assertIn("cf_clearance", [c["name"] for c in r["cookies"]])
        self.assertIn("Firefox", r["user_agent"])

    async def test_a_challenge_that_never_clears_returns_none(self):
        self.assertIsNone(await browser.run(self.base + "/stuck", 8))

    async def test_a_clearance_cookie_does_not_make_a_challenge_page_a_success(self):
        self.assertIsNone(await browser.run(self.base + "/refused", 8))

    async def test_post_after_the_challenge_sends_the_form_with_the_clearance(self):
        r = await browser.run(self.base + "/login", 60, method="POST", post_data="u=bob&p=x")
        self.assertIsNotNone(r)
        self.assertEqual(r["status"], 200)
        self.assertIn("welcome bob", r["html"])

    async def test_parallel_solves_share_one_browser_and_are_capped(self):
        before = browser.POOL.launches
        results = await asyncio.gather(*[browser.run(self.base + "/js", 60) for _ in range(3)])
        self.assertTrue(all(r and "real page" in r["html"] for r in results))
        self.assertEqual(browser.POOL.launches - before, 1)


if __name__ == "__main__":
    unittest.main()
