// Tiny API helper shared by every page. Keeps the CSRF token of the current session.
(function () {
  'use strict';
  var KEY = 'castrarium.csrf';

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
        if (data && data.csrfToken) sessionStorage.setItem(KEY, data.csrfToken);
        return { ok: r.ok, status: r.status, data: data, retryAfter: r.headers.get('Retry-After') };
      });
    });
  }

  // Resolves with {pub, me} where me is null when nobody is signed in.
  function state() {
    return api('GET', '/settings/public').then(function (p) {
      if (!p.ok) throw new Error('settings unavailable');
      return api('GET', '/auth/me').then(function (m) {
        return { pub: p.data, me: m.ok ? m.data : null };
      });
    });
  }

  function clearSession() { sessionStorage.removeItem(KEY); }

  window.CastrariumAPI = { call: api, state: state, clearSession: clearSession };
})();
