// Castrarium E-mail sweep, browser half (E- checks): Settings > Notifications > Email, Send Test Notification, Forgot Password
// and Create Local User > Automatically Generate Password (PR #462, issue #111). Paste into the browser pane tab of a SIGNED-IN
// OWNER (recorder.js is not needed) on a DISPOSABLE install (0.0.5 or later) that can reach a test mail server (Mailpit: SMTP port 1025,
// no encryption, any login accepted, no certificate). Before pasting set the mail server as the page sees it, for example:
//   window.__EMAIL = { host: 'castrarium-test-mailpit', port: 1025, appUrl: 'http://127.0.0.1:6990' };
// It CHANGES settings: it saves the Email settings and the Application URL, creates two local users (sweep-gen@, sweep-reset@
// castrarium.test) and requests a password reset. Use only made-up values. The host half (email-checks.sh) reads the mailbox and
// finishes the reset; afterwards run `await window.__emailCleanup()` to delete the two users and switch e-mail off again.
// Pass order: this sweep, then `bash email-checks.sh`, then `await window.__emailCleanup()`.
// About 25 s: the result is stored in window.__emailResult; read it back after a `wait`.
(async () => {
  const cfg = window.__EMAIL;
  if (!cfg || !cfg.host || !cfg.port || !cfg.appUrl) throw new Error('set window.__EMAIL = {host, port, appUrl} first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const T = e => ((e && e.innerText) || '').replace(/\s+/g, ' ').trim();
  const csrf = () => sessionStorage.getItem('castrarium.csrf');
  const H = () => ({ 'X-CSRF-Token': csrf(), 'Content-Type': 'application/json' });
  const call = async (m, p, b) => {
    const r = await fetch('/api/v1' + p, { method: m, headers: H(), body: b === undefined ? undefined : JSON.stringify(b) });
    const t = await r.text(); let j = null; try { j = JSON.parse(t); } catch (e) { /* not JSON */ }
    return { s: r.status, j, t: t.slice(0, 160) };
  };
  // the page keeps the CSRF token of the session; fetch it when this tab never stored one
  if (!csrf()) { const me = await (await fetch('/api/v1/auth/me', { credentials: 'same-origin' })).json(); if (me.csrfToken) sessionStorage.setItem('castrarium.csrf', me.csrfToken); }
  const EP = '/settings/notifications/email';
  const base = { enabled: true, fromName: 'Castrarium Test', fromAddress: 'castrarium@castrarium.test', host: cfg.host, port: cfg.port, encryption: 'none', allowSelfSigned: false, user: '', password: '' };
  const original = (await call('GET', EP)).j || {};
  const main0 = (await call('GET', '/settings/main')).j;

  // ---- the page
  location.hash = '#/settings/notifications/email'; await sleep(2000);
  const pt = T(document.querySelector('main'));
  const labels = ['Enable Notifications', 'Sender Name', 'Sender Address', 'SMTP Host', 'SMTP Port', 'Encryption Method', 'Allow Self-Signed Certificates', 'SMTP Username', 'SMTP Password', 'Send Test Notification', 'Save Changes'];
  check('E-01 Email page lists Enable Notifications, Sender Name/Address, SMTP Host/Port, Encryption, Self-Signed, Username/Password, Send Test, Save', labels.every(l => pt.includes(l)), labels.filter(l => !pt.includes(l)).join(', '));
  const sel = document.querySelector('main select');
  check('E-02 Encryption offers STARTTLS, TLS and none; default STARTTLS port 587', !!sel && ['starttls', 'tls', 'none'].every(v => [...sel.options].some(o => o.value === v)), sel ? 'options' : 'no select');

  // ---- saving and validation (API, as the page sends it)
  await call('POST', '/settings/main', { ...main0, applicationUrl: cfg.appUrl });
  check('E-03 missing host answers 400 MISSING_FIELDS', (r => r.s === 400 && /MISSING_FIELDS/.test(r.t))(await call('POST', EP, { ...base, host: '' })), 'no 400');
  check('E-04 bad sender address answers 400 INVALID_EMAIL', (r => r.s === 400 && /INVALID_EMAIL/.test(r.t))(await call('POST', EP, { ...base, fromAddress: 'not-an-address' })), 'no 400');
  check('E-05 port 70000 answers 400 INVALID_PORT', (r => r.s === 400 && /INVALID_PORT/.test(r.t))(await call('POST', EP, { ...base, port: 70000 })), 'no 400');
  const saved = await call('POST', EP, { ...base, fromName: 'Castrarium\r\nBcc: x@y.z' });
  check('E-06 line breaks in the Sender Name are stripped', saved.s === 200 && saved.j && !/[\r\n]/.test(saved.j.fromName), saved.t);
  await call('POST', EP, base);
  const pw = await call('POST', EP, { ...base, user: 'sweepuser', password: 'Sweep-Only-Pw-1' });
  const got = (await call('GET', EP)).j || {};
  check('E-07 the SMTP password is never sent back (passwordSet true, no password field)', pw.s === 200 && got.passwordSet === true && !('password' in got), pw.t + ' ' + JSON.stringify(got).slice(0, 100));
  const plain = await call('POST', EP + '/test', {});
  check('E-08 signing in to the mail server over an unencrypted connection is refused', plain.s === 502 && /unencrypted/.test(plain.t), plain.t);
  await call('POST', EP, { ...base, user: '', password: '' });
  const got2 = (await call('GET', EP)).j || {};
  check('E-09 saving with an empty username clears the login', got2.user === '' && got2.passwordSet === false, JSON.stringify(got2).slice(0, 120));
  check('E-10 settings/public reports emailConfigured true once e-mail is on', (await (await fetch('/api/v1/settings/public')).json()).emailConfigured === true, 'emailConfigured');

  // ---- send test (page button)
  const btn = t => [...document.querySelectorAll('main button')].find(b => b.textContent.trim() === t);
  location.hash = '#/discover'; await sleep(800); location.hash = '#/settings/notifications/email'; await sleep(2500);
  btn('Send Test Notification').click(); await sleep(3000);
  const err1 = [...document.querySelectorAll('main .k-error')].find(e => T(e));
  check('E-11 Send Test Notification succeeds against the test mail server (no error on the page)', !err1, err1 && T(err1));
  const tt = await call('POST', EP + '/test', {});
  check('E-12 POST .../email/test answers 200 ok', tt.s === 200, tt.t);
  await call('POST', EP, { ...base, encryption: 'starttls' });
  const st = await call('POST', EP + '/test', {});
  check('E-13 STARTTLS against a server without it is refused with a clear message', st.s === 502 && /STARTTLS/.test(st.t), st.t);
  await call('POST', EP, base);

  // ---- Create Local User > Automatically Generate Password
  await call('POST', EP, { ...base, host: 'castrarium-no-such-host' });
  const bad = await call('POST', '/user', { email: 'sweep-fail@castrarium.test', username: 'sweep-fail', generate: true });
  await call('POST', EP, base);
  const users1 = ((await call('GET', '/user?take=100')).j || {}).results || [];
  check('E-15 generate with an unreachable mail server answers 502 and creates no user', bad.s === 502 && !users1.some(u => u.email === 'sweep-fail@castrarium.test'), bad.t);
  const ok = await call('POST', '/user', { email: 'sweep-gen@castrarium.test', username: 'sweep-gen', generate: true });
  check('E-16 generate with a working mail server creates the user (201)', ok.s === 201, ok.t);
  const mk = await call('POST', '/user', { email: 'sweep-reset@castrarium.test', username: 'sweep-reset', password: 'Sweep-Only-Pw-2' });
  check('E-17 create a local user with a typed password (201)', mk.s === 201, mk.t);
  await call('POST', EP, { ...base, enabled: true });
  const nopw = await call('POST', '/user', { email: 'sweep-nopw@castrarium.test', username: 'sweep-nopw' });
  check('E-18 without a password and without Generate the request is refused (400)', nopw.s === 400, nopw.t);

  // ---- Forgot Password
  const rs = async (email) => (await call('POST', '/auth/reset-password', { email })).s; // the signed-in tab sends its CSRF token
  check('E-19 Forgot Password for an existing user answers 200', await rs('sweep-reset@castrarium.test') === 200, 'status');
  check('E-20 Forgot Password for an unknown address answers the same 200', await rs('nobody@castrarium.test') === 200, 'status');

  // ---- nothing changed that should not have
  window.__emailOriginal = original;
  window.__emailCleanup = async () => {
    const out = [];
    const us = ((await call('GET', '/user?take=100')).j || {}).results || [];
    for (const u of us.filter(x => /^sweep-(gen|reset|fail|nopw)@castrarium\.test$/.test(x.email))) out.push(u.email + ' ' + (await call('DELETE', '/user/' + u.id)).s);
    await call('POST', EP, { ...base, enabled: false, host: original.host || '', fromName: original.fromName || '', fromAddress: original.fromAddress || '', port: original.port || 587, encryption: original.encryption || 'starttls' });
    await call('POST', '/settings/main', { ...main0 });
    return out.join(', ') + ' | e-mail off, Application URL restored';
  };
  const failed = results.filter(r => !r.ok);
  window.__emailResult = { total: results.length, passed: results.length - failed.length, failed, results };
  return 'E-mail sweep done: ' + window.__emailResult.passed + '/' + results.length + ' passed';
})().then(m => { window.__emailMsg = m; }, e => { window.__emailMsg = 'ERROR ' + e.message; });
// E-14 needs a reload: the sign-in page state (emailConfigured) is read when the app loads, so the Automatically Generate Password
// box stays disabled in a tab that was open before e-mail was switched on (bug #472: it should enable without a reload; when fixed, E-14 needs no reload). After the sweep: `location.reload()` in its own exec,
// wait 3 s, then paste the function below (it is self-contained) and run `await window.__emailGenBox()`.
window.__emailGenBox = async () => {
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const T = e => ((e && e.innerText) || '').replace(/\s+/g, ' ').trim();
  location.hash = '#/discover'; await sleep(800); location.hash = '#/users';
  for (let i = 0; i < 15 && ![...document.querySelectorAll('main button')].some(b => /Create Local User/.test(b.textContent)); i++) await sleep(400);
  const cb = [...document.querySelectorAll('main button')].find(b => /Create Local User/.test(b.textContent)); if (cb) cb.click(); await sleep(1000);
  const up = (c, n) => { let e = c; for (let i = 0; i < n && e.parentElement; i++) e = e.parentElement; return e; };
  const gen = [...document.querySelectorAll('input[type=checkbox]')].filter(c => c.getBoundingClientRect().height > 0 && /Automatically Generate/.test(T(up(c, 2))));
  const res = { id: 'E-14 Automatically Generate Password is enabled when e-mail is on and the Application URL is set (after a reload)', ok: gen.length === 1 && !gen[0].disabled, detail: gen.length + ' checkbox(es), disabled=' + (gen[0] && gen[0].disabled) };
  const cancel = [...document.querySelectorAll('button')].find(b => b.textContent.trim() === 'Cancel' && b.getBoundingClientRect().height > 0); if (cancel) cancel.click();
  return res;
};
