import asyncio
import unittest

from app.pool import BrowserPool


class FakeContext:
    def __init__(self):
        self.closed = False

    async def close(self):
        self.closed = True


class FakeBrowser:
    def __init__(self):
        self.connected = True
        self.contexts = []

    def is_connected(self):
        return self.connected

    async def new_context(self, **kw):
        c = FakeContext()
        c.kw = kw
        self.contexts.append(c)
        return c


class FakeLauncher:
    def __init__(self):
        self.browsers = []
        self.closed = []

    def __call__(self):
        launcher = self

        class CM:
            async def __aenter__(self):
                b = FakeBrowser()
                launcher.browsers.append(b)
                return b

            async def __aexit__(self, *a):
                launcher.closed.append(launcher.browsers[-1])

        return CM()


class PoolTests(unittest.IsolatedAsyncioTestCase):
    async def test_one_browser_is_reused_and_each_solve_gets_its_own_context(self):
        launcher = FakeLauncher()
        pool = BrowserPool(launcher, idle_s=60)
        async with pool.context(proxy={"server": "p"}) as a:
            pass
        async with pool.context() as b:
            pass
        self.assertEqual(pool.launches, 1)
        self.assertIsNot(a, b)
        self.assertTrue(a.closed and b.closed)
        self.assertEqual(a.kw, {"proxy": {"server": "p"}})
        await pool.close()
        self.assertFalse(pool.running)

    async def test_closes_after_idle_but_not_while_a_solve_runs(self):
        launcher = FakeLauncher()
        pool = BrowserPool(launcher, idle_s=0.1, reap_every=0.02)
        async with pool.context():
            await asyncio.sleep(0.3)
            self.assertTrue(pool.running, "must stay open while a context is in use")
        await asyncio.sleep(0.4)
        self.assertFalse(pool.running)
        self.assertEqual(len(launcher.closed), 1)
        async with pool.context():
            pass
        self.assertEqual(pool.launches, 2, "a closed pool launches again on demand")
        await pool.close()

    async def test_a_dead_browser_is_replaced(self):
        launcher = FakeLauncher()
        pool = BrowserPool(launcher, idle_s=60)
        async with pool.context():
            pass
        launcher.browsers[0].connected = False
        async with pool.context():
            pass
        self.assertEqual(pool.launches, 2)
        await pool.close()

    async def test_parallel_first_use_launches_once(self):
        launcher = FakeLauncher()
        pool = BrowserPool(launcher, idle_s=60)

        async def use():
            async with pool.context():
                await asyncio.sleep(0.02)

        await asyncio.gather(*[use() for _ in range(5)])
        self.assertEqual(pool.launches, 1)
        await pool.close()


if __name__ == "__main__":
    unittest.main()
