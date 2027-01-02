// Seed data for the upgrade tests (run on the OLD package install, v0.0.4 or v0.0.3, before `package-upgrade-checks.sh snapshot`).
// Paste into the browser pane tab of a SIGNED-IN OWNER on a DISPOSABLE old install. Made-up values only. Result in window.__seedResult.
// It makes: two local users (pk-seed-a, pk-seed-b @castrarium.test, random passwords), one movie request (TMDB 603), one more series request
// (TMDB 1396, season 1), two root folders (/data/movies, /data/tv), and changes the Application Title. It is NOT cleaned up: the point is that
// these survive the upgrade. Uses only API calls that exist in v0.0.3 and v0.0.4. NOT YET RUN.
(async () => {
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const csrf = async () => { let t = sessionStorage['castrarium.csrf']; if (!t) { t = (await (await fetch('/api/v1/auth/me')).json()).csrfToken; sessionStorage['castrarium.csrf'] = t; } return t; };
  const api = async (p, m, body) => {
    const o = { method: m || 'GET', headers: {} };
    if (m && m !== 'GET') o.headers['X-CSRF-Token'] = await csrf();
    if (body) { o.headers['Content-Type'] = 'application/json'; o.body = JSON.stringify(body); }
    const r = await fetch('/api/v1' + p, o); let j = null; try { j = await r.json(); } catch (e) {}
    return { status: r.status, j };
  };
  const pw = () => 'Tst-Only-' + (Math.floor(Math.random() * 9000) + 1000);
  for (const n of ['a', 'b']) { const r = await api('/user', 'POST', { email: 'pk-seed-' + n + '@castrarium.test', username: 'pk-seed-' + n, password: pw() }); check('SEED-01' + n + ' local user pk-seed-' + n, r.status === 201, 'status ' + r.status); }
  const m = await api('/request', 'POST', { mediaType: 'movie', mediaId: 603 }); check('SEED-02 a movie request', m.status === 201, 'status ' + m.status);
  const t = await api('/request', 'POST', { mediaType: 'tv', mediaId: 1396, seasons: [1] }); check('SEED-03 a series request', t.status === 201, 'status ' + t.status);
  for (const [p, mt] of [['/data/movies', 'movie'], ['/data/tv', 'tv']]) { const r = await api('/rootfolder', 'POST', { path: p, mediaType: mt }); check('SEED-04 root folder ' + p, r.status === 201 || r.status === 200, 'status ' + r.status); }
  const s = await api('/settings/main', 'POST', { applicationTitle: 'Castrarium Package Test' }); check('SEED-05 the Application Title is changed', s.status === 200, 'status ' + s.status);
  const failures = results.filter(r => !r.ok);
  window.__seedResult = { passed: results.length - failures.length, failed: failures.length, failures, results };
  return window.__seedResult;
})();
