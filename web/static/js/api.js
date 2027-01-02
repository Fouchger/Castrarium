// Parts of this file follow Seerr (MIT), https://github.com/seerr-team/seerr: the CSRF token header follows the
// csurf protection of server/index.ts. Re-written in plain JavaScript, not copied. See THIRD_PARTY_LICENSES/seerr/NOTICE.md.
// Tiny API helper shared by every page. Keeps the CSRF token of the current session.
(function () {
  'use strict';
  var KEY = 'castrarium.csrf';
  // Whether this browser has signed in here (the session cookie itself is HttpOnly, so the page cannot see it). The sign-in
  // pages use it to skip the "who am I" call on a first visit: that call answers 401, which the console shows as an error.
  var SEEN = 'castrarium.signedin';
  function seen() { try { return localStorage.getItem(SEEN) === '1'; } catch (e) { return true; } }
  function mark(on) { try { if (on) localStorage.setItem(SEEN, '1'); else localStorage.removeItem(SEEN); } catch (e) { /* private mode */ } }

  function api(method, path, body) {
    var headers = { Accept: 'application/json' };
    var opt = { method: method, headers: headers, credentials: 'same-origin' };
    var csrf = sessionStorage.getItem(KEY);
    if (csrf) headers['X-CSRF-Token'] = csrf;
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
      opt.body = JSON.stringify(body);
    }
    return fetch('/api/v1' + path, opt).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (data) {
        if (data && data.csrfToken) { sessionStorage.setItem(KEY, data.csrfToken); mark(true); }
        return { ok: r.ok, status: r.status, data: data, retryAfter: r.headers.get('Retry-After') };
      });
    });
  }

  // Resolves with {pub, me} where me is null when nobody is signed in. With {probe: true} (the setup and sign-in pages)
  // nobody is assumed to be signed in, without asking, when this browser never signed in here: a first visit then logs
  // no 401 in the console. A signed-in browser always asks.
  function state(opt) {
    return api('GET', '/settings/public').then(function (p) {
      if (!p.ok) throw new Error('settings unavailable');
      if (opt && opt.probe && !seen()) return { pub: p.data, me: null };
      return api('GET', '/auth/me').then(function (m) {
        if (m.status === 401) mark(false);
        return { pub: p.data, me: m.ok ? m.data : null };
      });
    });
  }

  function clearSession() { sessionStorage.removeItem(KEY); mark(false); }

  // Plex sign-in. The popup must be opened in the click handler itself, or browsers block it, so
  // call this directly from the click. Returns {promise, cancel}; the promise resolves with the
  // sign-in response (the same shape as call()), and cancel() stops waiting.
  // base is where the PIN is made and checked: the sign-in routes by default, or the Link Account routes of a user.
  function plexLogin(base) {
    base = base || "/auth/plex/pin";
    var stopped = false, w = 600, h = 700;
    // Centred over this window, as Seerr does; the loading page keeps the browser from blocking it.
    var left = (window.innerWidth || document.documentElement.clientWidth || screen.width) / 2 - w / 2 + (window.screenLeft != null ? window.screenLeft : window.screenX);
    var top = (window.innerHeight || document.documentElement.clientHeight || screen.height) / 2 - h / 2 + (window.screenTop != null ? window.screenTop : window.screenY);
    var popup = window.open("/plexauth.html", "Plex Auth", "scrollbars=yes, width=" + w + ", height=" + h + ", top=" + top + ", left=" + left);
    if (popup) popup.focus();
    function close() { try { if (popup) popup.close(); } catch (e) {} }
    var promise = new Promise(function (resolve) {
      if (!popup) { resolve({ ok: false, status: 0, data: { error: "POPUP_BLOCKED" } }); return; }
      new Promise(function (go) { setTimeout(go, 1500); }).then(function () { // Seerr waits 1.5 s before asking for the PIN
        return stopped ? { ok: false, status: 0, data: { error: "CANCELLED" } } : api("POST", base);
      }).then(function (p) {
        if (stopped) { close(); resolve({ ok: false, status: 0, data: { error: "CANCELLED" } }); return; }
        if (!p.ok) { close(); resolve(p); return; }
        popup.location.href = p.data.authUrl;
        var deadline = Date.now() + p.data.expiresIn * 1000;
        (function poll() {
          if (stopped) { resolve({ ok: false, status: 0, data: { error: "CANCELLED" } }); return; }
          api("POST", base + "/" + encodeURIComponent(p.data.handle) + "/check").then(function (r) {
            if (r.ok && r.data.authenticated === false) {
              if (Date.now() > deadline) { close(); resolve({ ok: false, status: 404, data: { error: "PIN_EXPIRED" } }); } else setTimeout(poll, 1000);
              return;
            }
            close();
            resolve(r);
          }).catch(function () { setTimeout(poll, 1000); });
        })();
      }).catch(function () { close(); resolve({ ok: false, status: 0, data: { error: "CONNECTION_ERROR" } }); });
    });
    return { promise: promise, cancel: function () { stopped = true; close(); } };
  }

  window.CastrariumAPI = { call: api, state: state, clearSession: clearSession, plexLogin: plexLogin };
})();
