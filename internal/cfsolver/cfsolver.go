// Package cfsolver is an in-process Cloudflare-challenge solver, built for
// the same job an external FlareSolverr-style sidecar does for Prowlarr:
// given a URL behind Cloudflare's JS challenge, it drives a real headless
// Chromium (bundled into this app's own image) through the challenge and
// hands back the cookies and HTML a plain HTTP client can then reuse --
// here as a function call, with no second process or container involved.
package cfsolver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"

	"github.com/Fouchger/Castrarium/internal/applog"
)

// Result is what a caller needs to retry its own plain HTTP request as if
// it came from the browser that solved the challenge.
type Result struct {
	UserAgent string
	Cookies   []*http.Cookie
	HTML      string
}

const (
	solveTimeout     = 30 * time.Second
	challengeTimeout = 20 * time.Second
	pollInterval     = 500 * time.Millisecond
)

// stealthJS runs before any page script, patching the signals a default
// headless Chromium gives away beyond the obvious navigator.webdriver:
// an empty plugins/languages list, the missing window.chrome object every
// real Chrome tab has, hardware/device properties that read as a real
// desktop machine rather than a container, a window size that matches its
// own viewport (headless Chrome otherwise reports outerWidth/Height as 0),
// and a WebGL vendor/renderer that doesn't read as SwiftShader (Chromium's
// software renderer, a strong headless tell). These are the well-
// documented, JS-level evasions used by puppeteer-stealth and
// chromedp-undetected-style projects.
//
// Known limitation (see #191, #196): 2026 reporting suggests Cloudflare's
// Turnstile increasingly detects automation at the CDP protocol level
// itself (the protocol chromedp, Puppeteer and Playwright all drive Chrome
// through), not just via JS-readable signals -- some sources report even
// nodriver/patchright-style "undetected" tooling getting caught by
// Turnstile specifically. Treat this as incremental improvement against a
// genuinely hard, actively-shifting problem, not an assumed full bypass.
const stealthJS = `
Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
Object.defineProperty(navigator, 'plugins', { get: () => [1, 2, 3, 4, 5] });
Object.defineProperty(navigator, 'languages', { get: () => ['en-US', 'en'] });
Object.defineProperty(navigator, 'hardwareConcurrency', { get: () => 8 });
Object.defineProperty(navigator, 'deviceMemory', { get: () => 8 });
Object.defineProperty(navigator, 'platform', { get: () => 'Win32' });
Object.defineProperty(navigator, 'maxTouchPoints', { get: () => 0 });
Object.defineProperty(navigator, 'connection', { get: () => ({ rtt: 50, downlink: 10, effectiveType: '4g' }) });
Object.defineProperty(window, 'outerWidth', { get: () => window.innerWidth });
Object.defineProperty(window, 'outerHeight', { get: () => window.innerHeight });
window.chrome = window.chrome || { runtime: {} };
const originalQuery = window.navigator.permissions.query;
window.navigator.permissions.query = (parameters) => (
  parameters.name === 'notifications'
    ? Promise.resolve({ state: Notification.permission })
    : originalQuery(parameters)
);
for (const proto of [WebGLRenderingContext.prototype, WebGL2RenderingContext.prototype]) {
  const getParameter = proto.getParameter;
  proto.getParameter = function (parameter) {
    if (parameter === 37445) return 'Intel Inc.';
    if (parameter === 37446) return 'Intel Iris OpenGL Engine';
    return getParameter.apply(this, arguments);
  };
}
`

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Solve loads targetURL in a fresh, stealth-configured headless Chromium,
// waits out a Cloudflare "Just a moment..." challenge if one appears
// (attempting a Turnstile checkbox click along the way, see
// waitForChallenge), and returns the resulting cookies (notably
// cf_clearance), the user agent the browser presented, and the final page
// HTML.
func Solve(ctx context.Context, targetURL string) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, solveTimeout)
	defer cancel()

	opts := append(
		chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("enable-automation", false),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("no-first-run", true),
		chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("user-agent", userAgent),
		// Chrome's modern headless mode renders much closer to a real,
		// visible Chrome window than legacy headless -- a well-known
		// passive signal plain `--headless` gives away.
		chromedp.Flag("headless", "new"),
		chromedp.WindowSize(1920, 1080),
	)
	// Set by the Docker image (CFSOLVER_CHROME_PATH) to the chromium
	// package it installs; left unset lets chromedp fall back to its own
	// search of common install locations, e.g. for local, non-container
	// development.
	if chromePath := os.Getenv("CFSOLVER_CHROME_PATH"); chromePath != "" {
		opts = append(opts, chromedp.ExecPath(chromePath))
	}

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	defer cancelAlloc()

	taskCtx, cancelTask := chromedp.NewContext(allocCtx)
	defer cancelTask()

	var html string
	var cookies []*network.Cookie
	err := chromedp.Run(taskCtx,
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(stealthJS).Do(ctx)
			return err
		}),
		chromedp.Navigate(targetURL),
		waitForChallenge(),
		chromedp.OuterHTML("html", &html, chromedp.ByQuery),
		chromedp.ActionFunc(func(ctx context.Context) error {
			var err error
			cookies, err = network.GetCookies().WithURLs([]string{targetURL}).Do(ctx)
			return err
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("cfsolver: solve %s: %w", targetURL, err)
	}

	result := &Result{UserAgent: userAgent, HTML: html}
	for _, c := range cookies {
		result.Cookies = append(result.Cookies, &http.Cookie{
			Name:   c.Name,
			Value:  c.Value,
			Domain: c.Domain,
			Path:   c.Path,
		})
	}

	applog.Infof("CF Solver", "solved %s (%d cookies)", targetURL, len(result.Cookies))
	return result, nil
}

// waitForChallenge polls the page title for Cloudflare's own "Just a
// moment..." interstitial and returns once it's gone. Most URLs aren't
// actually challenged, in which case this returns almost immediately.
//
// A "managed challenge" can also render an interactive Turnstile checkbox
// (an iframe from challenges.cloudflare.com) rather than solving itself
// automatically -- this looks for that iframe and clicks its checkbox
// once, the same action a real visitor would take.
func waitForChallenge() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		deadline := time.Now().Add(challengeTimeout)
		clickedTurnstile := false
		for time.Now().Before(deadline) {
			var title string
			if err := chromedp.Title(&title).Do(ctx); err != nil {
				return err
			}
			if !strings.Contains(title, "Just a moment") {
				return nil
			}
			if !clickedTurnstile {
				if rect, err := findTurnstileCheckbox(ctx); err == nil && rect != nil {
					x := rect.X + 30
					y := rect.Y + rect.Height/2
					if err := chromedp.MouseClickXY(x, y).Do(ctx); err == nil {
						clickedTurnstile = true
					}
				}
			}
			time.Sleep(pollInterval)
		}
		return nil
	})
}

type turnstileRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// findTurnstileCheckbox looks for a Cloudflare Turnstile iframe on the
// page and returns its on-screen position, or nil if none is present.
// Turnstile's own checkbox sits near the left edge of its widget, so a
// click offset a little in from (X, Y) lands on it without needing to
// reach into the iframe's own (cross-origin) document.
func findTurnstileCheckbox(ctx context.Context) (*turnstileRect, error) {
	const script = `(() => {
		const el = document.querySelector('iframe[src*="challenges.cloudflare.com"]');
		if (!el) return null;
		const r = el.getBoundingClientRect();
		if (r.width === 0 || r.height === 0) return null;
		return JSON.stringify({x: r.x, y: r.y, width: r.width, height: r.height});
	})()`
	var raw string
	if err := chromedp.Evaluate(script, &raw).Do(ctx); err != nil {
		return nil, err
	}
	if raw == "" || raw == "null" {
		return nil, nil
	}
	var rect turnstileRect
	if err := json.Unmarshal([]byte(raw), &rect); err != nil {
		return nil, err
	}
	return &rect, nil
}
