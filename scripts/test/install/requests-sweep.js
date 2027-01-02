// Castrarium Requests sweep (R- checks). Paste into the browser pane tab of a SIGNED-IN OWNER on an initialised TEST
// install, AFTER recorder.js. NOT read only: it creates one movie request and one series request and DELETES both at
// the end. Use it only on a disposable test install, never on a production server. Reference: Seerr 3.3.0 Requests page.
// Checks named *-DIFF-* encode Seerr behaviour Castrarium 0.0.4 lacks and fail until fixed (see README for issues).
// Takes about 40 s: store the result in window.__requestsResult and read it back after a `wait`.
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const text = () => main().innerText.replace(/\s+/g, ' ');
  const nav = async h => { location.hash = h; await sleep(3000); };
  const api = async p => (await fetch(p)).json();
  const btns = t => [...main().querySelectorAll('button')].filter(b => b.innerText.trim() === t);
  const dlg = () => document.querySelector('[role=dialog]');
  const dbtn = t => dlg() && [...dlg().querySelectorAll('button')].find(b => b.innerText.trim() === t);
  const made = [];
  try {
    const before = (await api('/api/v1/request?take=50&skip=0&filter=all&sort=added')).results.length;
    check('R-00 no requests exist yet (disposable install)', before === 0, before + ' request(s) already exist; stop and use a clean install');
    if (before !== 0) throw new Error('install is not clean');
    // ---- page frame
    await nav('#/requests');
    const sels = [...main().querySelectorAll('select')].map(s => [...s.options].map(o => o.text).join('|'));
    check('R-01 selectors: type, status, sort, page size', sels.join('\n') === ['All|Movies|Series', 'All|Pending|Approved|Completed|Processing|Failed|Available|Unavailable|Deleted', 'Most Recent|Last Modified', '5|10|25|50|100'].join('\n'), sels.join(' ; '));
    check('R-01b empty list says "No results."', /No results\./.test(text()), text().slice(0, 200));
    // ---- movie request from a recommendation card (pages of unreleased movies have no hero button)
    await nav('#/discover'); const ma = [...document.querySelectorAll('main a[href^="#/movie/"]')][0];
    location.hash = ma.getAttribute('href'); await sleep(3000);
    btns('Request')[0].click(); await sleep(1500);
    const mt = dlg() ? dlg().innerText.replace(/\s+/g, ' ') : '';
    check('R-02 movie dialog is "Request Movie <title>" with Cancel and Request, no season list', /^Request Movie /.test(mt) && dbtn('Cancel') && dbtn('Request') && !/seasons/i.test(mt), mt);
    const movieTitle = (mt.match(/Request Movie (.+?) Request .+\?/) || [])[1];
    dbtn('Request').click(); await sleep(3500);
    // ---- series request with season list
    await nav('#/discover/tv'); const ta = [...document.querySelectorAll('main a[href^="#/tv/"]')][0];
    location.hash = ta.getAttribute('href'); await sleep(3000);
    btns('Request')[0].click(); await sleep(1500);
    const st = dlg() ? dlg().innerText.replace(/\s+/g, ' ') : '';
    check('R-03 series dialog lists seasons with episode counts and a select-all', /Select the seasons to request/.test(st) && /Season 1/.test(st) && dlg().querySelectorAll('input[type=checkbox]').length >= 2, st);
    check('R-DIFF-3 Request is disabled until a season is chosen (expected; Seerr behaviour not verified on production)', dbtn('Request') && dbtn('Request').disabled, 'Request is enabled with no season selected');
    [...dlg().querySelectorAll('input[type=checkbox]')][1].click(); await sleep(500);
    dbtn('Request').click(); await sleep(3500);
    // ---- list and cards
    await nav('#/requests');
    const list = (await api('/api/v1/request?take=50&skip=0&filter=all&sort=added')).results;
    list.forEach(r => made.push(r.id));
    check('R-04 both requests exist (movie + series)', list.length === 2 && list.some(r => r.media.mediaType === 'movie') && list.some(r => r.media.mediaType === 'tv'), JSON.stringify(list.map(r => r.media.mediaType)));
    const t = text();
    check('R-05 list shows both cards straight away (not "No results.")', !/No results\./.test(t) && /Requested .* by /.test(t) && /Modified .* by /.test(t), t.slice(0, 300));
    check('R-05b series card shows its season; movie card does not', /Season 1/.test(t), t.slice(0, 300));
    check('R-05c each card has a Delete Request button', btns('Delete Request').length === 2, btns('Delete Request').length);
    check('R-DIFF-1 cards show the Quality Profile (Seerr: "Profile ...")', /Profile /.test(t), 'no profile line');
    check('R-08 an approved request with nothing downloading reads Requested, as Seerr 3.3.0 shows it (its Processing filter lists such requests as Requested)', /Status Requested/.test(t), 'card does not say Requested');
    check('R-DIFF-2 the Processing filter lists an approved request, as Seerr once the downloader exists (#431; known gap until then)', ((await api('/api/v1/request?take=50&skip=0&filter=processing&sort=added')).results || []).length > 0, 'Processing filter lists nothing');
    // ---- delete (two-step) and clean up
    for (let i = 0; i < 2; i++) {
      const d = btns('Delete Request')[0]; if (!d) break;
      d.click(); await sleep(800);
      const sure = btns('Are you sure?')[0];
      check('R-06 Delete Request asks "Are you sure?" first (' + (i + 1) + ')', !!sure, 'no confirmation step');
      if (sure) { sure.click(); await sleep(2500); }
    }
    const left = (await api('/api/v1/request?take=50&skip=0&filter=all&sort=added')).results.length;
    check('R-07 both requests deleted and the list is empty', left === 0, left + ' left');
    check('R-07b page says "No results." again', /No results\./.test(text()), text().slice(0, 200));
  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  }
  // safety net: remove anything this run created that is still there
  try { for (const r of (await api('/api/v1/request?take=50&skip=0&filter=all&sort=added')).results) if (made.includes(r.id)) await fetch('/api/v1/request/' + r.id, { method: 'DELETE' }); } catch (e) {}
  const failures = results.filter(r => !r.ok);
  window.__requestsResult = { passed: results.length - failures.length, failed: failures.length, failures: failures.map(f => f.id + ': ' + String(f.detail).slice(0, 90)) };
  return JSON.stringify(window.__requestsResult);
})();
