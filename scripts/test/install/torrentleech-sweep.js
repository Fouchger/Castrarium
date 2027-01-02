// Castrarium TorrentLeech sweep (TL-01 .. TL-09): the tracker's own qBittorrent categories, WITHOUT a TorrentLeech account.
// Paste into the browser pane tab of a SIGNED-IN OWNER on a DISPOSABLE test install (0.0.5 or later). Needs the stub qBittorrent
// (stubs/qbt-stub.js) running on the same Docker network: set window.__TL = { qbt: 'http://tl-qbt:8080' } first.
// About 15 seconds. Result in window.__torrentleechResult. Then run torrentleech-checks.sh on the host (it reads the stub's log).
// Changes: the Downloaders settings (qBittorrent address, a made-up user and password, the category list) and two made-up
// indexers (deleted again). It does NOT restore the qBittorrent password or address: use a disposable install.
// Fouchger accepted verified private trackers as passing for v0.0.5 (2027-01-02); what needs a real account is below.
//
// NOT RUN, needs a real TorrentLeech account (never enter or look for real credentials):
//   N-1 a search on the TorrentLeech indexer returns releases
//   N-2 a real .torrent grab from it reaches qBittorrent
//   N-3 that grab uses the category torrentleech_<app>-download (radarr for a movie, sonarr for a series)
//   N-4 a grab from any other indexer uses the plain category (radarr-download / sonarr-download)
// N-3 and N-4 are covered by the developer's Go tests (categoryFor in internal/server/downloads_api_test.go); a live grab
// needs a search result, which needs a real login.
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
  const cfg = window.__TL || {};
  const names = () => (window.__dl && window.__dl.categories || []).map(c => c.name);
  const WANT = [];
  for (const [app, done] of [['radarr', 'complete-movie'], ['sonarr', 'complete-tv'], ['lidarr', 'complete-music']]) {
    WANT.push({ name: 'torrentleech_' + app + '-download', savePath: '/data/downloads/torrentleech/download' });
    WANT.push({ name: 'torrentleech_' + app + '-complete', savePath: '/data/downloads/torrentleech/' + done });
  }
  const readDl = async () => { const r = await api('/settings/downloaders'); window.__dl = r.j; return r.j || {}; };
  const haveTL = d => (d.categories || []).filter(c => /^torrentleech_/.test(c.name));
  const made = [];
  let original = null;
  try {
    if (!cfg.qbt) throw new Error('set window.__TL = { qbt: "http://tl-qbt:8080" } first');
    const defs = (await api('/indexers/definitions')).j.definitions || [];
    const tl = defs.find(d => d.id === 'torrentleech');
    check('TL-01 the TorrentLeech definition is listed, as a private tracker, with an unverified flag', tl && tl.name === 'TorrentLeech' && tl.type === 'private' && typeof tl.unverified === 'boolean', JSON.stringify(tl && { n: tl.name, t: tl.type, u: tl.unverified }));
    const label = tl && (tl.unverified ? 'TorrentLeech (unverified)' : 'TorrentLeech');
    await (async () => { location.hash = '#/indexers'; await sleep(1500); })();
    const addBtn = [...document.querySelectorAll('main button')].find(b => /Add Indexer/i.test(b.innerText));
    if (addBtn) {
      addBtn.click(); await sleep(800);
      const ts = [...document.querySelectorAll('select')].find(s => [...s.options].some(o => /Site definition/.test(o.text)));
      if (ts) { const so = [...ts.options].find(o => /Site definition/.test(o.text)); Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(ts, so.value); ts.dispatchEvent(new Event('change', { bubbles: true })); await sleep(800); }
      const sel = [...document.querySelectorAll('[role=dialog] select, .modal select')].find(s => [...s.options].some(o => /TorrentLeech/.test(o.text)));
      const opt = sel && [...sel.options].find(o => /^TorrentLeech/.test(o.text));
      check('TL-02 the Add Indexer list labels it the same way (' + label + ')', opt && opt.text === label, opt ? opt.text : 'option not found');
      const cancel = [...document.querySelectorAll('[role=dialog] button, .modal button')].find(b => b.innerText.trim() === 'Cancel'); if (cancel) cancel.click();
    } else check('TL-02 the Add Indexer list labels it the same way', false, 'no Add Indexer button');

    // connect the stub qBittorrent (made-up user and password; the stub accepts anything)
    const before = await readDl();
    original = { categories: (before.categories || []).map(c => ({ name: c.name, savePath: c.savePath })) };
    const vpn = before.vpn || {}, q = before.qbittorrent || {};
    const put = await api('/settings/downloaders', 'PUT', {
      vpn: { provider: vpn.provider || 'custom', type: vpn.type || 'openvpn', openvpnUser: vpn.openvpnUser || '', wgAddresses: vpn.wgAddresses || '', wgPublicKey: vpn.wgPublicKey || '', endpointIp: vpn.endpointIp || '', endpointPort: vpn.endpointPort || 0, countries: vpn.countries || [], firewall: !!vpn.firewall, timezone: vpn.timezone || 'UTC', logLevel: vpn.logLevel || 'info' },
      qbittorrent: { url: cfg.qbt, user: 'tl-test', password: 'Tl-Test-Only-1', savePath: q.savePath || '/data/downloads', tempPath: q.tempPath || '/data/downloads/incomplete', port: q.port || 6881 },
      categories: original.categories });
    check('TL-03 the stub qBittorrent is saved on the Downloaders page', put.status === 200, 'PUT ' + put.status + ' ' + JSON.stringify(put.j));
    check('TL-04 before any TorrentLeech indexer, no torrentleech_* category is listed', haveTL(await readDl()).length === 0, JSON.stringify(haveTL(window.__dl)));

    const mk = async (body) => { const r = await api('/indexers', 'POST', body); if (r.j && r.j.id) made.push(r.j.id); return r; };
    const off = await mk({ name: 'tl-sweep-off', protocol: 'cardigann', definitionId: 'torrentleech', settings: { username: 'tl-test', password: 'made-up-only' }, enabled: false });
    check('TL-05 a DISABLED TorrentLeech indexer adds no categories', off.status < 300 && haveTL(await readDl()).length === 0, 'add ' + off.status + ' ' + JSON.stringify(haveTL(window.__dl)));
    const oth = await mk({ name: 'tl-sweep-other', protocol: 'torznab', baseUrl: 'http://127.0.0.1:9/', apiKey: 'made-up-key', enabled: true });
    check('TL-06 an enabled Torznab indexer (another tracker) adds none', oth.status < 300 && haveTL(await readDl()).length === 0, 'add ' + oth.status + ' ' + JSON.stringify(haveTL(window.__dl)));
    const on = await mk({ name: 'tl-sweep-on', protocol: 'cardigann', definitionId: 'torrentleech', settings: { username: 'tl-test', password: 'made-up-only' }, enabled: true });
    await sleep(1500);
    const got = haveTL(await readDl());
    const ok6 = WANT.every(w => got.some(g => g.name === w.name && g.savePath.replace(/\/$/, '') === w.savePath));
    check('TL-07 an ENABLED TorrentLeech indexer adds the six V1 categories with the right paths', on.status < 300 && got.length === 6 && ok6, 'add ' + on.status + ' ' + JSON.stringify(got));
    // saving it again must not duplicate
    const again = made.length ? await api('/indexers/' + made[made.length - 1], 'PUT', { name: 'tl-sweep-on', protocol: 'cardigann', definitionId: 'torrentleech', enabled: true }) : { status: 0 };
    await sleep(1200);
    check('TL-08 saving it again does not duplicate them', again.status < 300 && haveTL(await readDl()).length === 6, 'PUT ' + again.status + ' ' + haveTL(window.__dl).length);
    for (const id of made.splice(0)) await api('/indexers/' + id, 'DELETE');
    check('TL-09 deleting the indexers removes none of the categories (the folders may hold downloads)', haveTL(await readDl()).length === 6, haveTL(window.__dl).length + ' left');
  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  } finally {
    for (const id of made) { try { await api('/indexers/' + id, 'DELETE'); } catch (e) {} }
  }
  const failures = results.filter(r => !r.ok);
  window.__torrentleechResult = { passed: results.length - failures.length, failed: failures.length, failures, results };
  return window.__torrentleechResult;
})();
