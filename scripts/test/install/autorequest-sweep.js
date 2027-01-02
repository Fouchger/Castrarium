// Paste into the browser pane tab of a SIGNED-IN OWNER on a DISPOSABLE test install, (no recorder needed).
// Returns { passed, failed, failures, results } in window.__autoReqResult. About 25 seconds.
// Changes and restores: creates one made-up local user (ar-sweep@castrarium.test, random password), one movie request
// by the owner (deleted again), and the made-up user's watchlist-sync switches. Deletes the user at the end, also on failure.
//
// NOT RUN HERE, needs a real Plex account (the live server always talks to the real plex.tv; only the developer's Go test
// TestWatchlistSync points it at a stub). Marked "not run, needs a real Plex account":
//   N-1 the sync runs every 3 minutes and reads the newest 20 watchlist titles
//   N-2 a title on the watchlist is requested for the person once, even if the request was declined or removed
//   N-3 blocklisted, available, already requested or over-limit titles are skipped quietly (the normal request rules)
//   N-4 a synced request says isAutoRequest = true and belongs to the Plex person
//   N-5 a person who may Auto-Request movies only gets movies, not series
//   N-6 the Auto-Request Movies / Series rows appear on a Plex user's own Settings page
// The ordinary rules behind N-2 to N-5 are covered by the developer's Go test; the settings, permission and marking parts below
// are what a browser can check.
(async () => {
  const sleep = ms => new Promise(r => setTimeout(r, ms));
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
  const main = () => document.querySelector('main').innerText.replace(/\s+/g, ' ');
  const nav = async h => { location.hash = h; await sleep(1800); };
  const PW = 'Tst-Only-' + (Math.floor(Math.random() * 9000) + 1000);
  let uid = null, reqId = null;
  try {
    const mk = await api('/user', 'POST', { email: 'ar-sweep@castrarium.test', username: 'ar-sweep', password: PW });
    uid = mk.j && mk.j.id;
    check('AR-00 made-up test user created', mk.status === 201 && uid, 'status ' + mk.status);
    if (!uid) throw new Error('no test user');

    let s = (await api('/user/' + uid + '/settings/main')).j || {};
    check('AR-01 watchlist sync switches exist and are off by default', s.watchlistSyncMovies === false && s.watchlistSyncTv === false, JSON.stringify({ m: s.watchlistSyncMovies, t: s.watchlistSyncTv }));

    const save = await api('/user/' + uid + '/settings/main', 'POST', Object.assign({}, s, { watchlistSyncMovies: true, watchlistSyncTv: false }));
    s = (await api('/user/' + uid + '/settings/main')).j || {};
    check('AR-02 the switches save and read back (movies on, series off)', save.status === 200 && s.watchlistSyncMovies === true && s.watchlistSyncTv === false, 'save ' + save.status + ' ' + JSON.stringify({ m: s.watchlistSyncMovies, t: s.watchlistSyncTv }));
    await api('/user/' + uid + '/settings/main', 'POST', Object.assign({}, s, { watchlistSyncMovies: false, watchlistSyncTv: false }));
    s = (await api('/user/' + uid + '/settings/main')).j || {};
    check('AR-03 the switches can be turned off again', s.watchlistSyncMovies === false && s.watchlistSyncTv === false, JSON.stringify(s));

    await nav('#/users/' + uid + '/settings/permissions');
    const pt = main();
    check('AR-04 the permissions page lists Auto-Request, Auto-Request Movies and Auto-Request Series', ['Auto-Request', 'Auto-Request Movies', 'Auto-Request Series'].every(x => pt.includes(x)), pt.slice(0, 200));

    await nav('#/users/' + uid + '/settings');
    const gt = main();
    check('AR-05 a local (non-Plex) user has no Auto-Request rows on their Settings page; Seerr shows them for Plex users only', /Display Language/.test(gt) && !/Auto-Request Movies/.test(gt) && !/Auto-Request Series/.test(gt), gt.slice(0, 200));

    const before = (await api('/request?take=50&skip=0&filter=all&sort=added')).j.results.length;
    if (before === 0) {
      const mr = await api('/request', 'POST', { mediaType: 'movie', mediaId: 603 });
      reqId = mr.j && mr.j.id;
      const list = (await api('/request?take=50&skip=0&filter=all&sort=added')).j.results;
      check('AR-06 an ordinary request says isAutoRequest = false', mr.status === 201 && list.length === 1 && list[0].isAutoRequest === false, 'status ' + mr.status + ' ' + JSON.stringify(list.map(x => x.isAutoRequest)));
    } else check('AR-06 an ordinary request says isAutoRequest = false', false, 'skipped: requests already exist on this install');

  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  } finally {
    try { if (reqId) await api('/request/' + reqId, 'DELETE'); } catch (e) {}
    try { if (uid) await api('/user/' + uid, 'DELETE'); } catch (e) {}
    await nav('#/discover');
  }
  const failures = results.filter(r => !r.ok);
  window.__autoReqResult = { passed: results.length - failures.length, failed: failures.length, failures, results };
  return window.__autoReqResult;
})();
