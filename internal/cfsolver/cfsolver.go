// Package cfsolver is an in-process Cloudflare-challenge solver, built for
// the same job an external FlareSolverr-style sidecar does for Prowlarr:
// given a URL behind Cloudflare's JS challenge, it drives a real headless
// Chromium (bundled into this app's own image) through the challenge and
// hands back the cookies and HTML a plain HTTP client can then reuse --
// here as a function call, with no second process or container involved.
package cfsolver

import (
	"context"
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
)

// stealthJS runs before any page script, patching the handful of signals a
// default headless Chromium gives away: navigator.webdriver, an empty
// plugins/languages list, and the missing window.chrome object every real
// Chrome tab has. These are the well-documented, JS-level evasions used by
// puppeteer-stealth and chromedp-undetected-style projects.
//
// Known limitation (see issue #191): the public reference implementation
// this is modeled on (github.com/ThePhaseless/Byparr) gets its reliability
// from driving Playwright through a stealth-patched browser layer, not
// from JS-level patches alone, and Cloudflare has reportedly started
// detecting some JS-only evasions directly. Treat this as a first attempt
// to validate against a real protected indexer, not an assumed-equivalent
// replacement.
const stealthJS = `
Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
Object.defineProperty(navigator, 'plugins', { get: () => [1, 2, 3, 4, 5] });
Object.defineProperty(navigator, 'languages', { get: () => ['en-US', 'en'] });
window.chrome = window.chrome || { runtime: {} };
const originalQuery = window.navigator.permissions.query;
window.navigator.permissions.query = (parameters) => (
  parameters.name === 'notifications'
    ? Promise.resolve({ state: Notification.permission })
    : originalQuery(parameters)
);
`

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
	"(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Solve loads targetURL in a fresh, stealth-configured headless Chromium,
// waits out a Cloudflare "Just a moment..." challenge if one appears, and
// returns the resulting cookies (notably cf_clearance), the user agent the
// browser presented, and the final page HTML.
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
func waitForChallenge() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		deadline := time.Now().Add(challengeTimeout)
		for time.Now().Before(deadline) {
			var title string
			if err := chromedp.Title(&title).Do(ctx); err != nil {
				return err
			}
			if !strings.Contains(title, "Just a moment") {
				return nil
			}
			time.Sleep(500 * time.Millisecond)
		}
		return nil
	})
}
