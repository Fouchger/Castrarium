// Castrarium Discover / Movies / Series / detail / search sweep (D-, M-, S-, X-, P- checks).
// Paste into the browser pane tab of a SIGNED-IN OWNER on an installed and initialised Castrarium,
// AFTER recorder.js. Returns { passed, failed, failures, results }. Needs hash routing (#/discover).
// READ ONLY: it navigates, opens the Filters panel and the Request dialog and CANCELS it. It never submits
// a request, never changes a setting and never creates data. It fails if any POST/PUT/DELETE is sent.
// Expected values encode the reference run against Fouchger's production Seerr 3.3.0 (2027-01-02).
// Checks named *-DIFF-* encode Seerr behaviour that Castrarium 0.0.4 does NOT have yet: they FAIL until the
// matching issue is fixed (#403 row, #404 panel, #405 page size, #406 search, #407 tab titles).
// Takes about 70 seconds: longer than the tool's 45 s limit, so if the tool times out use the browser
// pane's `wait` until it ends and read the result (it is also stored in window.__discoverResult).
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => (document.querySelector('main') || document.body);
  const text = () => main().innerText.replace(/\s+/g, ' ');
  const nav = async (h, ms) => { location.hash = h; await sleep(ms || 3000); };
  const cards = () => [...main().querySelectorAll('a[href^="#/movie/"],a[href^="#/tv/"]')];
  const hrefs = sub => [...main().querySelectorAll('a')].map(a => a.getAttribute('href') || '').filter(h => h.includes(sub));
  const ids = (sub) => hrefs(sub).map(h => h.split('/').pop());
  const mark = () => window.__rec.log.length;
  const writes = from => window.__rec.log.slice(from).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  const dlg = () => [...document.querySelectorAll('[role=dialog],[aria-modal=true]')].pop();
  const btn = (root, t) => [...root.querySelectorAll('button')].find(b => b.innerText.trim() === t);
  const closePanel = async () => { const f = [...document.querySelectorAll('[role=dialog],[aria-modal=true]')].find(x => /^Filters/.test(x.innerText)); const c = f && [...f.querySelectorAll('button')].find(b => b.getAttribute('aria-label') === 'Close panel' || /Close panel/.test(b.innerText)); if (c) { c.click(); await sleep(700); } };
  const reqDlg = () => [...document.querySelectorAll('[role=dialog],[aria-modal=true]')].find(x => /^Request /.test(x.innerText));
  const start = mark();

  try {
    // ---------------- Discover home
    await nav('#/discover', 3500);
    const t = text();
    const order = ['Trending', 'Popular Movies', 'Movie Genres', 'Upcoming Movies', 'Studios', 'Popular Series', 'Series Genres', 'Upcoming Series', 'Networks'];
    const pos = order.map(s => t.indexOf(s));
    check('D-01 row order (Trending .. Networks)', pos.every((p, i) => p > -1 && (i === 0 || p > pos[i - 1])), JSON.stringify(pos));
    check('D-01b Recently Added row', /Recently Added/.test(t));
    check('D-DIFF-1 Recent Requests and Your Watchlist rows (#403)', /Recent Requests/.test(t) && /Your Watchlist/.test(t), 'missing: ' + ['Recent Requests', 'Your Watchlist'].filter(s => !t.includes(s)).join());
    check('D-02a 11 studios', ids('/studio/').join() === '2,127928,34,174,33,4,3,521,420,9993,41077', ids('/studio/').join());
    check('D-02b 22 networks', ids('/network/').join() === '213,2739,1024,2552,453,49,4353,2,19,359,174,67,318,71,6,16,4330,4,56,80,13,3353', ids('/network/').join());
    const gm = [...main().querySelectorAll('a[href*="movies?genre="]')].map(a => a.innerText.trim()).join();
    const gt = [...main().querySelectorAll('a[href*="tv?genre="]')].map(a => a.innerText.trim()).join();
    check('D-03a 19 movie genres', gm === 'Action,Adventure,Animation,Comedy,Crime,Documentary,Drama,Family,Fantasy,History,Horror,Music,Mystery,Romance,Science Fiction,TV Movie,Thriller,War,Western', gm);
    check('D-03b 16 series genres', gt === 'Action & Adventure,Animation,Comedy,Crime,Documentary,Drama,Family,Kids,Mystery,News,Reality,Sci-Fi & Fantasy,Soap,Talk,War & Politics,Western', gt);
    check('D-04 See More links', ['#/discover/trending', '#/discover/movies', '#/discover/tv'].every(h => hrefs(h).length), 'links missing');
    const firstMovie = cards().find(a => a.getAttribute('href').startsWith('#/movie/'));
    const firstTv = cards().find(a => a.getAttribute('href').startsWith('#/tv/'));
    check('D-05 cards on home', cards().length >= 100, cards().length);

    // ---------------- Movies page
    await nav('#/discover/movies', 3500);
    const sortOf = () => { const s = main().querySelector('select'); return s ? [...s.options].map(o => o.text).join() : ''; };
    check('M-01 sort options (movies)', sortOf() === 'Popularity Descending,Popularity Ascending,Release Date Descending,Release Date Ascending,TMDB Rating Descending,TMDB Rating Ascending,Title (A-Z) Ascending,Title (Z-A) Descending', sortOf());
    check('M-01b first load 60 cards', cards().length === 60, cards().length);
    const openFilters = async () => { const b = [...main().querySelectorAll('button')].find(x => /Active Filter/.test(x.innerText)); b.click(); await sleep(900); return dlg(); };
    let d = await openFilters();
    const dt = d ? d.innerText.replace(/\s+/g, ' ') : '';
    const headsM = ['Release Date', 'Studio', 'Genres', 'Keywords', 'Exclude Keywords', 'Original Language', 'Content Rating', 'Runtime', 'TMDB User Score', 'TMDB User Vote Count', 'Streaming Services'];
    const pm = headsM.map(h => dt.indexOf(h));
    check('M-02a Movies filter fields in order', d && pm.every((p, i) => p > -1 && (i === 0 || p > pm[i - 1])), JSON.stringify(pm));
    check('M-02b content ratings NR..NC-17', d && ['NR', 'G', 'PG', 'PG-13', 'R', 'NC-17'].every(r => btn(d, r)), 'ratings');
    check('M-02c 6 range sliders', d && d.querySelectorAll('input[type=range]').length === 6, d && d.querySelectorAll('input[type=range]').length);
    check('M-02d Clear Active Filters', d && btn(d, 'Clear Active Filters'));
    // ---- X-01 the panel must not follow us to Series
    await nav('#/discover/tv', 3500);
    const stale = dlg() && /Studio/.test(dlg().innerText);
    check('X-DIFF-01 Filters panel closes on navigation (#404)', !dlg(), stale ? 'panel still open with the Movies fields' : 'panel still open');
    await closePanel();

    // ---------------- Series page
    check('S-01 sort options (series)', sortOf() === 'Popularity Descending,Popularity Ascending,First Air Date Descending,First Air Date Ascending,TMDB Rating Descending,TMDB Rating Ascending,Title (A-Z) Ascending,Title (Z-A) Descending', sortOf());
    check('X-02 first load 54 cards, each series once (TMDB repeats 6 across pages; Seerr keeps each id once) (#405)', cards().length === 54, cards().length + ' cards');
    d = await openFilters();
    const st = d ? d.innerText.replace(/\s+/g, ' ') : '';
    const headsT = ['First Air Date', 'Genres', 'Status', 'Keywords', 'Exclude Keywords', 'Original Language', 'Content Rating', 'Runtime', 'TMDB User Score', 'TMDB User Vote Count', 'Streaming Services'];
    const pt = headsT.map(h => st.indexOf(h));
    check('S-02a Series filter fields in order (Status present, no Studio)', d && pt.every((p, i) => p > -1 && (i === 0 || p > pt[i - 1])) && !/Studio/.test(st), JSON.stringify(pt));
    check('S-02b TV content ratings', d && ['NR', 'TV-Y', 'TV-Y7', 'TV-G', 'TV-PG', 'TV-14', 'TV-MA'].every(r => btn(d, r)), 'ratings');
    await closePanel();

    // ---------------- genre filter and sort from the URL
    await nav('#/discover/movies?genre=28', 3500);
    check('M-03a genre=28 gives 1 Active Filter', /1 Active Filter\b/.test(text()), (text().match(/\d+ Active Filters?/) || ['none'])[0]);
    await nav('#/discover/movies?sortBy=vote_average.desc', 3500);
    const sortSel = main().querySelector('select');
    check('M-03b sortBy sets the dropdown', sortSel && sortSel.value === 'vote_average.desc', sortSel && sortSel.value);
    await nav('#/discover/movies?primaryReleaseDateGte=2027-01-02', 3500);
    check('M-04a Upcoming Movies 1 filter and cards', /1 Active Filter\b/.test(text()) && cards().length >= 20, cards().length);
    await nav('#/discover/tv?firstAirDateGte=2027-01-02', 3500);
    check('S-03 Upcoming Series 1 filter and cards', /1 Active Filter\b/.test(text()) && cards().length >= 20, cards().length);

    // ---------------- landing pages
    await nav('#/discover/movies/studio/420', 3500);
    check('P-04a studio page shows logo and cards', main().querySelector('img[alt="Marvel Studios"]') && cards().length >= 20, cards().length);
    check('P-DIFF-08a studio tab title names the studio (#407)', /Marvel Studios/.test(document.title), document.title);
    await nav('#/discover/tv/network/49', 3500);
    check('P-05a network page shows cards', cards().length >= 20, cards().length);
    check('P-DIFF-08b network tab title names the network (#407)', /HBO/.test(document.title), document.title);
    await nav('#/discover/tv/language/en', 3500);
    check('P-05b language page heading "English Series"', /English Series/.test(text()), text().slice(0, 60));
    await nav('#/discover/trending', 3500);
    const sels = [...main().querySelectorAll('select')].map(s => [...s.options].map(o => o.text).join('/'));
    check('P-03 Trending selects All/Movies/Series and Daily/Weekly', sels.join('|') === 'All/Movies/Series|Daily/Weekly', sels.join('|'));
    await nav('#/discover/watchlist', 3000);
    check('P-06a watchlist page loads', /Your Watchlist/.test(text()), text().slice(0, 60));

    // ---------------- detail pages
    // Pick the first movie on Trending that still has a Request button (not yet in the library or requested).
    let pickedMovie = firstMovie;
    await nav('#/discover/trending', 3500);
    for (const a of cards().filter(c => c.getAttribute('href').startsWith('#/movie/')).slice(0, 8)) {
      await nav(a.getAttribute('href'), 3000);
      if (btn(main(), 'Request')) { pickedMovie = a; break; }
    }
    if (pickedMovie) {
      await nav(pickedMovie.getAttribute('href'), 4000);
      const mt = text();
      const secs = ['Overview', 'Status', 'Release Date', 'Original Language', 'Studios', 'Cast', 'Recommendations', 'Similar Titles'];
      check('P-01 movie detail sections', secs.every(s => mt.includes(s)), secs.filter(s => !mt.includes(s)).join());
      check('P-01b movie detail Watch Trailer and Request/Play', /Watch Trailer/.test(mt) && (btn(main(), 'Request') || /Play on Plex/.test(mt)), 'buttons');
      // ---- P-07 request dialog: open, read, CANCEL. Never submit.
      const rq = btn(main(), 'Request');
      if (rq) {
        const w0 = mark(); rq.click(); await sleep(1500);
        check('P-07a Request opens a dialog with Cancel and Request', reqDlg() && btn(reqDlg(), 'Cancel') && btn(reqDlg(), 'Request'), reqDlg() ? reqDlg().innerText.slice(0, 120) : 'no dialog');
        if (reqDlg() && btn(reqDlg(), 'Cancel')) btn(reqDlg(), 'Cancel').click();
        await sleep(1000);
        check('P-07b Cancel closes the dialog and sends no write', !reqDlg() && writes(w0).length === 0, writes(w0).join());
      } else check('P-07 Request button present (title not yet requested)', false, 'title already available/requested: pick another title');
    }
    if (firstTv) {
      await nav(firstTv.getAttribute('href'), 4000);
      const tt = text();
      const secs = ['Overview', 'Status', 'First Air Date', 'Original Language', 'Network', 'Cast', 'Recommendations'];
      check('P-02 series detail sections', secs.every(s => tt.includes(s)), secs.filter(s => !tt.includes(s)).join());
      check('P-02b series seasons listed', /Season 1/.test(tt), 'no seasons');
    }

    // ---------------- search (P-06)
    await nav('#/discover', 3000);
    const box = document.querySelector('input[type=search]');
    if (box) {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(box, 'dune');
      box.dispatchEvent(new Event('input', { bubbles: true }));
      box.focus();
      box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', bubbles: true }));
      await sleep(3500);
    }
    check('P-DIFF-06 header search returns Movies, Series and People (#406)', /Search Results/.test(text()) && /dune/i.test(location.hash), location.hash + ' | ' + text().slice(0, 90));
    if (box) { Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(box, ''); box.dispatchEvent(new Event('input', { bubbles: true })); }
  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  }
  check('Z-01 the sweep sent no write request', writes(start).length === 0, writes(start).join());
  const failures = results.filter(r => !r.ok);
  const out = { passed: results.length - failures.length, failed: failures.length, failures, results };
  window.__discoverResult = out;
  return JSON.stringify({ passed: out.passed, failed: out.failed, failures });
})();
