import asyncio
import http.server
import threading
import unittest
from pathlib import Path
from urllib.parse import parse_qs

from app import fastpath, solve as solver
from app.main import V1Request, v1


def ok(html="<title>ok</title>"):
    return {"html": html, "user_agent": "UA", "cookies": [{"name": "a", "value": "b"}], "status": 200, "url": "u"}


def reset():
    solver._remembered.clear()
    solver._locks.clear()


class Site(http.server.BaseHTTPRequestHandler):
    def _send(self, code, body):
        self.send_response(code)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/clean":
            self._send(200, b"<html><title>Torrents</title>hello</html>")
        else:
            self._send(503, b"<html><head><title>Just a moment...</title></head>cf-chl</html>")

    def do_POST(self):
        n = int(self.headers.get("Content-Length", 0))
        form = parse_qs(self.rfile.read(n).decode())
        if self.path == "/login" and self.headers.get("Content-Type", "").startswith("application/x-www-form-urlencoded"):
            self._send(200, f"<html><title>in</title>user={form.get('u', [''])[0]}</html>".encode())
        else:
            self._send(503, b"<html><head><title>Just a moment...</title></head>cf-chl</html>")

    def log_message(self, *a):
        pass


class SolveTests(unittest.TestCase):
    def setUp(self):
        self._tiers = solver.TIERS
        reset()

    def tearDown(self):
        solver.TIERS = self._tiers
        reset()

    def run_solve(self, tiers, url="http://x.test/", **kw):
        calls = []

        def wrap(name, result):
            async def t(p, budget, insecure):
                calls.append(name)
                if isinstance(result, Exception):
                    raise result
                return dict(result) if result else result
            return (name, t)

        solver.TIERS = [wrap(n, r) for n, r in tiers]
        return asyncio.run(solver.solve(solver.Params(url=url, **kw))), calls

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

    def test_the_tier_that_worked_is_tried_first_next_time(self):
        tiers = [("impersonate", None), ("camoucat", ok())]
        _, first = self.run_solve(tiers)
        _, second = self.run_solve(tiers)
        self.assertEqual(first, ["impersonate", "camoucat"])
        self.assertEqual(second, ["camoucat"])

    def test_memory_is_per_host(self):
        tiers = [("impersonate", None), ("camoucat", ok())]
        self.run_solve(tiers, url="http://a.test/")
        _, other = self.run_solve(tiers, url="http://b.test/")
        self.assertEqual(other, ["impersonate", "camoucat"])

    def test_a_remembered_tier_that_now_fails_falls_back_and_memory_moves(self):
        self.run_solve([("impersonate", None), ("camoucat", ok())])
        calls = []

        async def cam(p, b, i):
            calls.append("camoucat")
            return None

        async def imp(p, b, i):
            calls.append("impersonate")
            return ok()

        solver.TIERS = [("impersonate", imp), ("camoucat", cam)]
        r = asyncio.run(solver.solve(solver.Params(url="http://x.test/")))
        self.assertEqual((calls, r["tier"]), (["camoucat", "impersonate"], "impersonate"))

    def test_memory_expires(self):
        tiers = [("impersonate", None), ("camoucat", ok())]
        self.run_solve(tiers)
        solver._remembered["x.test"] = ("camoucat", solver._remembered["x.test"][1] - solver.MEMORY_TTL_S - 1)
        _, again = self.run_solve(tiers)
        self.assertEqual(again, ["impersonate", "camoucat"])

    def test_failure_forgets_the_host(self):
        self.run_solve([("impersonate", None), ("camoucat", ok())])
        with self.assertRaises(solver.SolveFailed):
            self.run_solve([("impersonate", None), ("camoucat", None)])
        self.assertNotIn("x.test", solver._remembered)

    def test_one_solve_per_host_at_a_time_but_hosts_run_together(self):
        running = {"now": 0, "max": 0, "hosts": 0, "hmax": 0}

        async def slow(p, budget, insecure):
            running["now"] += 1
            running["max"] = max(running["max"], running["now"])
            await asyncio.sleep(0.05)
            running["now"] -= 1
            return ok()

        solver.TIERS = [("impersonate", slow)]

        async def go():
            same = [solver.solve(solver.Params(url="http://same.test/")) for _ in range(4)]
            await asyncio.gather(*same)
            same_max = running["max"]
            running["max"] = 0
            await asyncio.gather(*[solver.solve(solver.Params(url=f"http://h{i}.test/")) for i in range(3)])
            return same_max, running["max"]

        same_max, many_max = asyncio.run(go())
        self.assertEqual(same_max, 1)
        self.assertEqual(many_max, 3)
        self.assertEqual(solver._locks, {})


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

    def test_post_sends_the_form(self):
        r = asyncio.run(fastpath.try_fast_path(self.base + "/login", 5, method="POST", post_data="u=bob&p=x"))
        self.assertEqual(r["status"], 200)
        self.assertIn("user=bob", r["html"])

    def test_post_challenge_returns_none(self):
        self.assertIsNone(asyncio.run(fastpath.try_fast_path(self.base + "/other", 5, method="POST", post_data="a=b")))

    def test_proxy_url(self):
        self.assertIsNone(fastpath.proxy_url(None))
        self.assertEqual(fastpath.proxy_url({"server": "http://p:3128"}), "http://p:3128")
        self.assertEqual(fastpath.proxy_url({"server": "http://p:3128", "username": "u", "password": "s"}),
                         "http://u:s@p:3128")


class ApiTests(unittest.TestCase):
    def setUp(self):
        self._tiers = solver.TIERS
        reset()

    def tearDown(self):
        solver.TIERS = self._tiers
        reset()

    def call(self, result, **kw):
        seen = {}

        async def t(p, budget, insecure):
            seen["p"] = p
            if isinstance(result, Exception):
                raise result
            return result
        solver.TIERS = [("impersonate", t)]
        return asyncio.run(v1(V1Request(url="http://x.test/", **kw))), seen

    def test_ok_has_solution_and_tier(self):
        r, _ = self.call(ok())
        self.assertEqual((r.status, r.solution.tier, r.solution.userAgent), ("ok", "impersonate", "UA"))

    def test_still_challenged_is_an_error_not_a_500(self):
        r, _ = self.call(None)
        self.assertEqual(r.status, "error")
        self.assertIn("challenge", r.message)

    def test_other_errors_are_reported(self):
        r, _ = self.call(RuntimeError("bad"))
        self.assertEqual((r.status, r.message), ("error", "bad"))

    def test_post_passes_method_and_form(self):
        r, seen = self.call(ok(), cmd="request.post", postData="u=bob")
        self.assertEqual(r.status, "ok")
        self.assertEqual((seen["p"].method, seen["p"].post_data), ("POST", "u=bob"))

    def test_get_is_the_default(self):
        _, seen = self.call(ok())
        self.assertEqual(seen["p"].method, "GET")

    def test_other_commands_are_refused(self):
        r, _ = self.call(ok(), cmd="sessions.create")
        self.assertEqual(r.status, "error")


if __name__ == "__main__":
    unittest.main()


CHALLENGE_PAGE = (Path(__file__).parent / "testdata" / "cloudflare_challenge.html").read_text(encoding="utf-8")


def blocked(status=403):
    """What a tier must never report as a success: the saved challenge page, with a clearance cookie as well."""
    return {"html": CHALLENGE_PAGE, "user_agent": "UA", "status": status, "url": "u",
            "cookies": [{"name": "cf_clearance", "value": "refused", "domain": "x.test", "path": "/"}]}


class ChallengeIsNeverOkTests(SolveTests):
    """#295: the solver answered "ok" with the Cloudflare "Just a moment..." page (403) as the solution."""

    def test_a_tier_that_returns_the_challenge_page_is_not_a_success(self):
        with self.assertRaises(solver.SolveFailed) as cm:
            self.run_solve([("impersonate", blocked()), ("camoucat", blocked())])
        self.assertEqual(cm.exception.tiers, ["impersonate", "camoucat"])
        self.assertIn("impersonate, camoucat", str(cm.exception))
        self.assertIn("still behind a challenge", str(cm.exception))

    def test_it_escalates_past_a_tier_whose_page_is_the_challenge(self):
        r, calls = self.run_solve([("impersonate", blocked(200)), ("camoucat", ok())])
        self.assertEqual((r["tier"], calls), ("camoucat", ["impersonate", "camoucat"]))

    def test_a_blocked_host_is_not_remembered_as_solved(self):
        with self.assertRaises(solver.SolveFailed):
            self.run_solve([("camoucat", blocked())])
        self.assertNotIn("x.test", solver._remembered)

    def test_v1_answers_an_error_with_the_challenge_code_not_ok(self):
        solver.TIERS = [("impersonate", _const(blocked())), ("camoucat", _const(blocked()))]
        r = asyncio.run(v1(V1Request(cmd="request.get", url="http://x.test/", maxTimeout=5000)))
        self.assertEqual((r.status, r.code, r.solution), ("error", "challenge", None))
        self.assertIn("impersonate, camoucat", r.message)

    def test_a_real_page_is_still_ok(self):
        solver.TIERS = [("impersonate", _const(ok("<html><title>Torrents</title>results</html>")))]
        r = asyncio.run(v1(V1Request(cmd="request.get", url="http://x.test/", maxTimeout=5000)))
        self.assertEqual((r.status, r.code, r.solution.tier), ("ok", "", "impersonate"))


def _const(result):
    async def t(p, budget, insecure):
        return dict(result)
    return t
