// Castrarium download sweep (DL-01 .. DL-11; DL-11 is the definition-based indexer, #583): search, grab, queue, request card "Processing", import, history. NO real account:
// it uses the stub Torznab indexer + qBittorrent in stubs/downloader-stub.js. DISPOSABLE install only (0.0.5 or later, dev with #527/#529).
// Host setup first: `bash downloads-checks.sh setup` (root folders are made here; the host script seeds the library rows and the files folder).
// Stub container alias must be `stub`, and the app and the stub must mount the SAME host folder at /data/downloads (see the stub's header).
// About 60 seconds (the fake download takes 6 s, the import runs every 15 s): run as `window.__p = (...)()` and read window.__downloadsResult.
// Creates: root folders /data/movies and /data/tv, the downloader settings (stub qBittorrent), one Torznab indexer "Stub", one movie request
// (TMDB 604), and two downloads. Not restored: use a disposable install. Then run `bash downloads-checks.sh verify`.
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
  try {
    await api('/rootfolder', 'POST', { path: '/data/movies', mediaType: 'movie' }); await api('/rootfolder', 'POST', { path: '/data/tv', mediaType: 'tv' });
    const d = (await api('/settings/downloaders')).j, v = d.vpn || {};
    const put = await api('/settings/downloaders', 'PUT', {
      vpn: { provider: v.provider || 'custom', type: v.type || 'openvpn', openvpnUser: '', wgAddresses: '', wgPublicKey: '', endpointIp: '', endpointPort: 0, countries: [], firewall: false, timezone: 'UTC', logLevel: 'info' },
      qbittorrent: { url: 'http://stub:9000', user: 'stub-user', password: 'Stub-Only-1234', savePath: '/data/downloads', tempPath: '/data/downloads/incomplete', port: 6881 },
      categories: d.categories.map(c => ({ name: c.name, savePath: c.savePath })) });
    check('DL-01 the stub qBittorrent is saved on the Downloaders page', put.status === 200, 'PUT ' + put.status);
    const ix = await api('/indexers', 'POST', { name: 'Stub', protocol: 'torznab', baseUrl: 'http://stub:9000/api', apiKey: 'SECRETKEY' });
    const ixId = ix.j && ix.j.id;
    check('DL-02 a Torznab indexer is added', ix.status < 300 && ixId, 'status ' + ix.status);
    const s1 = await api('/indexers/search?type=movie&q=matrix&refresh=1');
    const res = (s1.j && s1.j.results) || [];
    check('DL-03 a search returns the magnet release and the .torrent release', res.some(r => r.guid === 'm1') && res.some(r => r.guid === 't1'), JSON.stringify(res.map(r => r.guid)));
    const rq = await api('/request', 'POST', { mediaType: 'movie', mediaId: 604 });
    const g1 = await api('/download/grab', 'POST', { indexerId: ixId, guid: 'm1', mediaType: 'movie', tmdbId: 604 });
    check('DL-04 a grab of the magnet release is accepted and goes to radarr-download', g1.status === 201 && g1.j.category === 'radarr-download', g1.status + ' ' + JSON.stringify(g1.j));
    await sleep(1200);
    const card = ((await api('/request?take=10&filter=processing&sort=added')).j.results || []).find(x => x.id === (rq.j && rq.j.id));
    check('DL-05 the request filter Processing lists the request with its download progress (#431, #527)', card && card.media.downloadStatus && card.media.downloadStatus.length === 1, JSON.stringify(card && card.media));
    location.hash = '#/requests'; await sleep(1500);
    const sel = [...document.querySelectorAll('main select')][1]; const o = sel && [...sel.options].find(x => x.text === 'Processing');
    if (o) { Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(sel, o.value); sel.dispatchEvent(new Event('change', { bubbles: true })); await sleep(1500); }
    check('DL-06 the request card says Status Processing with a percentage', /Status Processing \d+%/.test(document.querySelector('main').innerText.replace(/\s+/g, ' ')), document.querySelector('main').innerText.replace(/\s+/g, ' ').slice(0, 200));
    const dup = await api('/download/grab', 'POST', { indexerId: ixId, guid: 'm1', mediaType: 'movie', tmdbId: 604 });
    check('DL-07 grabbing the same torrent again is refused (409)', dup.status === 409, 'status ' + dup.status);
    await api('/indexers/search?type=tv&q=breaking&refresh=1');
    const g2 = await api('/download/grab', 'POST', { indexerId: ixId, guid: 't1', mediaType: 'tv', tmdbId: 1396 });
    check('DL-08 a grab of the .torrent release is accepted and goes to sonarr-download (#529)', g2.status === 201 && g2.j.category === 'sonarr-download', g2.status + ' ' + JSON.stringify(g2.j));
    const q = (await api('/download')).j;
    check('DL-09 the queue lists both and says the downloader is reachable', q.downloader && q.downloader.reachable === true && q.items.length >= 2, JSON.stringify(q.downloader) + ' ' + q.items.length);
    for (let i = 0; i < 9; i++) { await sleep(5000); const h = ((await api('/activity/history')).j.items || []).filter(x => x.event === 'imported'); if (h.length >= 2) break; }
    const hist = ((await api('/activity/history')).j.items || []).filter(x => x.event === 'imported');
    check('DL-10 both downloads were imported and the history says so (copied into the library)', hist.length >= 2 && hist.every(x => /copied into the library/.test(x.details)), JSON.stringify(hist.map(x => x.title + ':' + x.details)));
    // DL-11 (#583, #580): a grab through a DEFINITION-based indexer whose result link is a DETAIL page behind a login cookie. Needs stubs/stubtracker.yml in
    // the app's definitions folder (app restarted). FAILS on v0.0.5 (the detail page is handed to qBittorrent as if it were the torrent): that is expected.
    const defs = ((await api('/indexers/definitions')).j || []); const hasDef = (Array.isArray(defs) ? defs : defs.results || []).some(x => x.id === 'stubtracker');
    check('DL-11a the definition stubtracker is known (copy stubs/stubtracker.yml to the definitions folder and restart the app)', hasDef, 'definitions: ' + JSON.stringify(defs).slice(0, 120));
    if (hasDef) {
      const dx = await api('/indexers', 'POST', { name: 'Stub Tracker', definitionId: 'stubtracker', settings: { cookie: 'sess=ok' } });
      const dxId = dx.j && dx.j.id; check('DL-11b the definition-based indexer is added with its cookie', dx.status < 300 && dxId, 'status ' + dx.status + ' ' + JSON.stringify(dx.j).slice(0, 200));
      const ds = await api('/indexers/search?type=movie&q=reloaded&refresh=1'); const dres = ((ds.j && ds.j.results) || []).filter(r => r.indexerId === dxId || /Reloaded/.test(r.title || ''));
      check('DL-11c a search through the definition returns the release (row read from the tracker page)', dres.length >= 1, JSON.stringify(((ds.j && ds.j.results) || []).map(r => r.title)).slice(0, 200));
      const rel = dres[0];
      const g3 = rel && await api('/download/grab', 'POST', { indexerId: dxId, guid: rel.guid, mediaType: 'movie', tmdbId: 604 });
      check('DL-11d the grab is accepted', g3 && g3.status === 201, g3 && (g3.status + ' ' + JSON.stringify(g3.j)));
      await sleep(3000);
      const q3 = ((await api('/download')).j || {}); const row = (q3.items || []).find(i => /Reloaded/.test(i.title || i.name || ''));
      check('DL-11e the queue has the row for the release (a real torrent file reached qBittorrent, not the detail page)', !!row, 'queue: ' + JSON.stringify((q3.items || []).map(i => i.title || i.name)).slice(0, 200));
      window.__stubHitsNote = 'Host check: curl http://127.0.0.1:<stub port>/__hits must show download.php with cookie:true and no details.php hit after the torrent (see downloads-checks.sh tracker).';
    }
    await api('/request/' + (rq.j && rq.j.id), 'DELETE');
  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  }
  const failures = results.filter(r => !r.ok);
  window.__downloadsResult = { passed: results.length - failures.length, failed: failures.length, failures, results };
  return window.__downloadsResult;
})();
