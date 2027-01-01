import unittest
from pathlib import Path

from app.detect import interstitial_title, is_challenge, loads_verification_script

JUST_A_MOMENT = "<html><head><title>Just a moment...</title></head><body>cf-chl</body></html>"
REAL_PAGE = "<html><head><title>Torrents</title></head><body>hello</body></html>"
REAL_WITH_SCRIPT = REAL_PAGE.replace("hello", '<script src="/cdn-cgi/challenge-platform/scripts/jsd/main.js"></script>')


class DetectTests(unittest.TestCase):
    def test_header_means_challenge(self):
        self.assertTrue(is_challenge(200, {"CF-Mitigated": "challenge"}, REAL_PAGE))

    def test_interstitial_title_any_status(self):
        self.assertTrue(is_challenge(200, {}, JUST_A_MOMENT))
        self.assertTrue(is_challenge(503, {}, JUST_A_MOMENT))

    def test_other_titles(self):
        for t in ("Attention Required! | Cloudflare", "DDoS-Guard", "Checking your browser before accessing"):
            self.assertTrue(interstitial_title(f"<title>{t}</title>"), t)

    def test_403_with_marker(self):
        self.assertTrue(is_challenge(403, {}, "<html><body>challenges.cloudflare.com</body></html>"))

    def test_plain_403_is_not_a_challenge(self):
        self.assertFalse(is_challenge(403, {}, "<html><body>Forbidden</body></html>"))
        self.assertFalse(is_challenge(404, {}, "Not found"))

    def test_real_page_with_verification_script_is_not_a_challenge(self):
        self.assertFalse(is_challenge(200, {}, REAL_WITH_SCRIPT))
        self.assertTrue(loads_verification_script(REAL_WITH_SCRIPT))
        self.assertFalse(loads_verification_script(REAL_PAGE))

    def test_marker_past_the_head_is_ignored(self):
        self.assertFalse(is_challenge(403, {}, "x" * 9000 + "cf-chl"))


if __name__ == "__main__":
    unittest.main()


class SavedChallengePageTests(unittest.TestCase):
    """The page Cloudflare serves while it checks the browser, saved as a file (testdata/): what a tracker behind it
    really answers (HTTP 403, "Just a moment..."), which was once reported as a success (#295)."""

    @classmethod
    def setUpClass(cls):
        cls.page = (Path(__file__).parent / "testdata" / "cloudflare_challenge.html").read_text(encoding="utf-8")

    def test_the_saved_page_is_a_challenge_at_every_status(self):
        for status in (200, 403, 429, 503):
            self.assertTrue(is_challenge(status, None, self.page), status)

    def test_the_saved_page_is_a_challenge_even_without_its_title(self):
        # the markers alone are enough on a 403/503, as on a site whose title is translated
        untitled = self.page.replace("Just a moment...", "Un instant...")
        self.assertTrue(is_challenge(403, None, untitled))
        self.assertTrue(is_challenge(503, None, untitled))
