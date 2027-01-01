import asyncio
import http.server
import threading
import unittest

from app import fastpath, solve as solver
from app.main import V1Request, v1


def ok(html="<title>ok</title>"):
    return {"html": html, "user_agent": "UA", "cookies": [{"name": "a", "value": "b"}], "status": 200, "url": "u"}


class Site(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/clean":
            body, code = b"<html><title>Torrents</title>hello</html>", 200
        else:
            body, code = b"<html><head><title>Just a moment...</title></head>cf-chl</html>", 503
        self.send_response(code)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


class SolveTests(unittest.TestCase):
    def setUp(self):
        self._tiers = solver.TIERS

    def tearDown(self):
        solver.TIERS = self._tiers

    def run_solve(self, tiers, **kw):
        calls = []

        def wrap(name, result):
            async def t(url, timeout, proxy, insecure, headers):
                calls.append(name)
                if isinstance(result, Exception):
                    raise result
                return result
            return (name, t)

        solver.TIERS = [wrap(n, r) for n, r in tiers]
        return asyncio.run(solver.solve(solver.Params(url="http://x.test/", **kw))), calls

    def test_cheapest_tier_wins_and_later_tiers_do_not_run(self):
        r, calls = self.run_solve([("impersonate", ok()), ("camoucat", ok())])
        self.assertEqual((r["tier"], calls), ("impersonate", ["impersonate"]))

    def test_escalates_when_a_tier_returns_none(self):
        r, calls = self.run_solve([("impersonate", None), ("camoucat", ok())])
        self.assertEqual((r["tier"], calls), ("camoucat", ["impersonate", "camoucat"]))

    def test_a_tier_that_errors_falls_through(self):
        r, calls = self.run_solve([("impersonate", RuntimeError("boom")), ("camoucat", ok())])
        self.assertEqual(r["tier"], "camoucat")

    def test_all_tiers_challenged_fails(self):
        with self.assertRaises(solver.SolveFailed):
            self.run_solve([("impersonate", None), ("camoucat", None)])

    def test_last_error_surfaces_when_nothing_worked(self):
        with self.assertRaises(RuntimeError):
            self.run_solve([("impersonate", None), ("camoucat", RuntimeError("no browser"))])

    def test_no_time_left_runs_nothing(self):
        with self.assertRaises(solver.SolveFailed):
            self.run_solve([("impersonate", ok())], timeout_s=0)


class FastPathTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()
        cls.base = f"http://127.0.0.1:{cls.srv.server_address[1]}"

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()

    def test_clean_page_returns_result_with_the_profile_user_agent(self):
        r = asyncio.run(fastpath.try_fast_path(self.base + "/clean", 5))
        self.assertEqual(r["status"], 200)
        self.assertIn("hello", r["html"])
        self.assertEqual(r["user_agent"], fastpath.USER_AGENT)

    def test_challenge_page_returns_none(self):
        self.assertIsNone(asyncio.run(fastpath.try_fast_path(self.base + "/challenge", 5)))

    def test_unreachable_returns_none(self):
        self.assertIsNone(asyncio.run(fastpath.try_fast_path("http://127.0.0.1:9/", 2)))

    def test_proxy_url(self):
        self.assertIsNone(fastpath.proxy_url(None))
        self.assertEqual(fastpath.proxy_url({"server": "http://p:3128"}), "http://p:3128")
        self.assertEqual(fastpath.proxy_url({"server": "http://p:3128", "username": "u", "password": "s"}),
                         "http://u:s@p:3128")


class ApiTests(unittest.TestCase):
    def setUp(self):
        self._tiers = solver.TIERS

    def tearDown(self):
        solver.TIERS = self._tiers

    def call(self, result, **kw):
        async def t(url, timeout, proxy, insecure, headers):
            if isinstance(result, Exception):
                raise result
            return result
        solver.TIERS = [("impersonate", t)]
        return asyncio.run(v1(V1Request(url="http://x.test/", **kw)))

    def test_ok_has_solution_and_tier(self):
        r = self.call(ok())
        self.assertEqual((r.status, r.solution.tier, r.solution.userAgent), ("ok", "impersonate", "UA"))

    def test_still_challenged_is_an_error_not_a_500(self):
        r = self.call(None)
        self.assertEqual(r.status, "error")
        self.assertIn("challenge", r.message)

    def test_other_errors_are_reported(self):
        r = self.call(RuntimeError("bad"))
        self.assertEqual((r.status, r.message), ("error", "bad"))

    def test_only_request_get(self):
        r = self.call(ok(), cmd="request.post")
        self.assertEqual(r.status, "error")


if __name__ == "__main__":
    unittest.main()
