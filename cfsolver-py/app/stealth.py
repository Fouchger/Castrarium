"""Stealth init-script injected before any page script runs.

This is original work for this project: a Firefox-targeted re-statement of
the same well-documented, JS-level evasions internal/cfsolver's old
chromedp/Chromium implementation used (navigator.webdriver, an empty
plugins/languages list, hardware/device properties that read as a real
desktop rather than a container, a window size matching its own viewport,
and a WebGL vendor/renderer that doesn't read as the software renderer a
headless browser otherwise reports).

Two patches from that Chromium version are deliberately dropped here, not
just carried over: ``window.chrome`` and ``navigator.connection`` /
``navigator.deviceMemory``. Real Firefox has none of those -- faking them
on a browser whose own user agent says "Firefox" would itself be a
mismatch, the exact kind of signal this script exists to avoid.

A third value is deliberately left alone for the same reason:
``navigator.platform``. Playwright launches this container's Firefox on
Linux, so its own ``navigator.userAgent`` already says "X11; Linux
x86_64" (confirmed by actually launching it: real headless Firefox here
reports ``platform: 'Linux x86_64'``, matching the UA). An earlier
version of this script overrode ``platform`` to ``'Win32'`` without
touching the UA string, which is the exact mismatch this module's own
philosophy warns against -- a one-line check
(``navigator.userAgent.includes('Linux') && navigator.platform ===
'Win32'``) would have caught it immediately. A truthful Linux
fingerprint that agrees with itself beats a fake Windows one that
doesn't.

Known limitation (see #191, #196, #201): 2026 reporting suggests
Cloudflare's Turnstile increasingly detects automation at the browser
automation protocol level itself, not just via JS-readable signals, and
may also weigh network/IP reputation. Treat this as incremental
improvement against a genuinely hard, actively-shifting problem, not an
assumed full bypass.
"""

STEALTH_JS = """
Object.defineProperty(navigator, 'webdriver', { get: () => undefined });
Object.defineProperty(navigator, 'plugins', { get: () => [1, 2, 3, 4, 5] });
Object.defineProperty(navigator, 'languages', { get: () => ['en-US', 'en'] });
Object.defineProperty(navigator, 'hardwareConcurrency', { get: () => 8 });
Object.defineProperty(navigator, 'maxTouchPoints', { get: () => 0 });
Object.defineProperty(window, 'outerWidth', { get: () => window.innerWidth });
Object.defineProperty(window, 'outerHeight', { get: () => window.innerHeight });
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
"""
