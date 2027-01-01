"""Real-browser test of the Camoucat tier against a fake JavaScript challenge. Needs the browser, so it only
runs when LOCKSMITH_BROWSER_TESTS=1 (inside the image: docker run -e LOCKSMITH_BROWSER_TESTS=1 ...)."""

import asyncio
import http.server
import os
import threading
import unittest

from app import browser

CHALLENGE = b"""<html><head><title>Just a moment...</title></head><body>
<script src="/cdn-cgi/challenge-platform/x.js"></script>
<script>setTimeout(function(){document.cookie='cf_clearance=ok; path=/';
document.title='Torrents';document.body.innerHTML='<p id=real>real page</p>';},1500);</script></body></html>"""
STUCK = b"<html><head><title>Just a moment...</title></head><body>cf-chl</body></html>"


class Site(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        body = STUCK if self.path == "/stuck" else CHALLENGE
        self.send_response(503 if self.path == "/stuck" else 200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


@unittest.skipUnless(os.environ.get("LOCKSMITH_BROWSER_TESTS") == "1", "needs the browser")
class BrowserTierTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()
        cls.base = f"http://127.0.0.1:{cls.srv.server_address[1]}"

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()

    def test_javascript_challenge_clears_and_returns_cookie_and_real_page(self):
        r = asyncio.run(browser.run(self.base + "/js", 60))
        self.assertIsNotNone(r)
        self.assertIn("real page", r["html"])
        self.assertIn("cf_clearance", [c["name"] for c in r["cookies"]])
        self.assertIn("Firefox", r["user_agent"])

    def test_a_challenge_that_never_clears_returns_none(self):
        self.assertIsNone(asyncio.run(browser.run(self.base + "/stuck", 8)))


if __name__ == "__main__":
    unittest.main()
