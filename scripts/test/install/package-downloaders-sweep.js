// Castrarium downloaders sweep for the PUBLISHED PACKAGE (PD-01 .. PD-08): Settings > Downloaders with FAKE provider details only.
// Paste into the browser pane tab of a SIGNED-IN OWNER on a package install (v0.0.5 or later, disposable host). Result in window.__pkgDlResult.
// Order: `bash package-downloaders-checks.sh static` (host) -> set window.__PD = { phase: 'start' } and paste this -> `... after-start` (host)
//        -> window.__PD = { phase: 'stop' } and paste again -> `... after-stop`; then the queue and import with the stub (downloads-sweep.js).
// It changes the Downloaders settings and starts/stops/restarts the downloader containers of the install. Made-up values only: the provider is
// "custom", the server is the TEST-NET address 192.0.2.1, the keys are invented. A real VPN account is NEVER entered. Pulling the gluetun and
// qBittorrent images needs Fouchger's OK. If the package has no downloaders the Start call fails: PD-01 says so loudly. NOT YET RUN.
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
  const phase = (window.__PD || {}).phase || 'start';
  const waitJob = async () => { for (let i = 0; i < 100; i++) { await sleep(3000); const s = (await api('/settings/downloaders/status')).j || {}; if (!s.job || s.job.state !== 'running') return s; } return { timeout: true }; };
  const jobOk = s => !s.timeout && s.job && s.job.state === 'done';
  try {
    const d = (await api('/settings/downloaders')).j;
    check('PD-01 this install can start the downloaders (the package has the socket proxy, CASTRARIUM_HOST_DIR and the downloader services)', d && d.available && d.available.ok === true, JSON.stringify(d && d.available));
    if (phase === 'start') {
      const put = await api('/settings/downloaders', 'PUT', {
        vpn: { provider: 'custom', type: 'openvpn', openvpnUser: 'fake-user', openvpnPassword: 'fake-vpn-pass-1234', wgAddresses: '', wgPublicKey: '', endpointIp: '192.0.2.1', endpointPort: 1194, countries: [], firewall: true, timezone: 'UTC', logLevel: 'info' },
        qbittorrent: { url: 'http://gluetun:8080', user: 'qbt-user', password: 'Stub-Only-1234', savePath: '/data/downloads', tempPath: '/data/downloads/incomplete', port: 6881 },
        categories: (d.categories || []).map(c => ({ name: c.name, savePath: c.savePath })) });
      check('PD-02 the fake provider details and the qBittorrent password are saved', put.status === 200, 'PUT ' + put.status + ' ' + JSON.stringify(put.j));
      check('PD-03 the VPN password and the Web UI password are never shown again', (() => { const v = (put.j || {}); const s = JSON.stringify(v); return !s.includes('fake-vpn-pass-1234') && !s.includes('Stub-Only-1234') && v.vpn && v.vpn.openvpnPasswordSet === true && v.qbittorrent && v.qbittorrent.passwordSet === true; })(), JSON.stringify(put.j).slice(0, 300));
      const st = await api('/settings/downloaders/start', 'POST');
      check('PD-04 Start is accepted (202/200)', st.status === 200 || st.status === 202, 'POST start ' + st.status + ' ' + JSON.stringify(st.j));
      const s1 = await waitJob();
      check('PD-05 the start job finishes with state done (not failed; pulling the images takes minutes)', jobOk(s1), JSON.stringify(s1).slice(0, 400));
      const rs = await api('/settings/downloaders/restart', 'POST'); const s2 = await waitJob();
      check('PD-06 Restart is accepted and finishes', (rs.status === 200 || rs.status === 202) && jobOk(s2), 'restart ' + rs.status + ' ' + JSON.stringify(s2).slice(0, 200));
      const t = await api('/settings/downloaders/test', 'POST');
      check('PD-07 Test reaches qBittorrent or says the VPN is down, in words (the fake tunnel never comes up)', t.status === 200 && t.j && typeof t.j.message === 'string' && t.j.message.length > 0, JSON.stringify(t.j));
    } else {
      const sp = await api('/settings/downloaders/stop', 'POST'); const s3 = await waitJob();
      check('PD-08 Stop is accepted and finishes', (sp.status === 200 || sp.status === 202) && jobOk(s3), 'stop ' + sp.status + ' ' + JSON.stringify(s3).slice(0, 200));
    }
  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  }
  const failures = results.filter(r => !r.ok);
  window.__pkgDlResult = { passed: results.length - failures.length, failed: failures.length, failures, results };
  return window.__pkgDlResult;
})();
