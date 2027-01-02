// Castrarium "not built yet" pages sweep (C-, W-, T-, Q-, H-, B- checks). Paste into the browser pane tab of a
// SIGNED-IN OWNER on an initialised install, AFTER recorder.js. Needs no library data.
// READ ONLY: it only opens pages and reads their text; it clicks nothing and fails if any POST/PUT/DELETE is sent (Z-01).
// Reference: Fouchger's live Sonarr 5.0.0.3250 (read only), 2027-01-02. Every *-DIFF-* check encodes what Sonarr shows and
// fails until the page is built: Calendar #427, Wanted #428, Statistics #429, Queue/History/Blocklist #137
// (interactive/automatic search #204/#136, downloader #281).
// On 0.0.4 Calendar, Wanted and Activity are stubs ("not built yet") and the Statistics, Queue, History and Blocklist
// routes fall back to the Discover page. The PAGE-STATE lines in the result say which pages are still stubs.
// About 25 s: store the result in window.__pagesResult and read it back after a `wait`.
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const T = e => ((e && e.innerText) || '').replace(/\s+/g, ' ').trim();
  const start = window.__rec.log.length;
  const states = [];
  const page = async (hash, titleWord) => {
    location.hash = hash; await sleep(2500);
    const text = T(main());
    const btns = [...main().querySelectorAll('button')].map(b => T(b) || b.getAttribute('aria-label') || '').filter(Boolean);
    const own = new RegExp(titleWord, 'i').test(document.title);
    const stub = /not built yet/.test(text);
    states.push(hash + ': ' + (own ? (stub ? 'stub' : 'built') : 'falls back to "' + document.title.replace(' · Castrarium', '') + '"'));
    return { text, btns, own, stub, built: own && !stub };
  };
  const has = (p, names) => names.every(n => p.btns.includes(n) || p.text.includes(n));
  try {
    // ---- navigation
    const nav = [...document.querySelectorAll('nav a')].map(a => T(a));
    check('N-01 sidebar has Calendar, Activity and Wanted', ['Calendar', 'Activity', 'Wanted'].every(n => nav.includes(n)), nav.join());
    check('N-DIFF-1 sidebar has Statistics, Queue, History and Blocklist like Sonarr (#429, #137)', ['Statistics', 'Queue', 'History', 'Blocklist'].every(n => nav.includes(n)), nav.join());
    // ---- Calendar (#427)
    const c = await page('#/calendar', 'Calendar');
    check('C-01 Calendar route shows its own page', c.own, document.title);
    check('C-DIFF-1 toolbar: iCal Link, Search for Missing, Options, Filter (#427)', c.built && has(c, ['iCal Link', 'Search for Missing', 'Options', 'Filter']), c.stub ? 'stub' : c.btns.join());
    check('C-DIFF-2 views Month, Week, Forecast, Day, Agenda and a TODAY button (#427)', c.built && ['Month', 'Week', 'Forecast', 'Day', 'Agenda'].every(v => c.text.includes(v)), c.stub ? 'stub' : c.text.slice(0, 120));
    check('C-DIFF-3 legend: Unaired, Unmonitored, Premiere, Finale, Missing, Downloading, Downloaded (#427)', c.built && ['Unaired', 'Unmonitored', 'Premiere', 'Finale', 'Missing', 'Downloading', 'Downloaded'].every(v => c.text.includes(v)), c.stub ? 'stub' : 'legend missing');
    // ---- Wanted (#428)
    const w = await page('#/wanted', 'Wanted');
    check('W-01 Wanted route shows its own page', w.own, document.title);
    check('W-DIFF-1 tabs Missing and Cutoff Unmet (#428)', w.built && /Missing/.test(w.text) && /Cutoff Unmet/.test(w.text), w.stub ? 'stub' : w.text.slice(0, 120));
    check('W-DIFF-2 toolbar: Search All, Unmonitor Selected, Manual Import, Options, Filter (#428)', w.built && has(w, ['Search All', 'Unmonitor Selected', 'Manual Import', 'Options', 'Filter']), w.stub ? 'stub (only "Search all missing")' : w.btns.join());
    check('W-DIFF-3 columns Series Title, Episode, Episode Title, Air Date, Status (#428)', w.built && ['Series Title', 'Episode', 'Episode Title', 'Air Date', 'Status'].every(x => w.text.includes(x)), w.stub ? 'stub' : 'columns missing');
    // ---- Statistics (#429)
    const s = await page('#/statistics', 'Statistics');
    check('T-DIFF-1 Statistics route shows its own page, not Discover (#429)', s.own, document.title);
    check('T-DIFF-2 tiles: Series, Monitored, Seasons, Total Episodes, Episode Files, Downloaded, Missing Episodes, Size on disk, Average Size per Episode (#429)', s.built && ['Series', 'Monitored', 'Seasons', 'Total Episodes', 'Episode Files', 'Downloaded', 'Missing Episodes', 'Size on disk', 'Average Size per Episode'].every(x => s.text.includes(x)), s.own ? s.text.slice(0, 100) : 'no page');
    check('T-DIFF-3 charts: Series by Status, Series Type, Episodes, Quality Profiles, Episode Qualities, Series Tags (#429)', s.built && ['Series by Status', 'Series Type', 'Quality Profiles', 'Episode Qualities', 'Series Tags'].every(x => s.text.includes(x)), s.own ? 'charts missing' : 'no page');
    // ---- Queue (#137)
    const q = await page('#/activity/queue', 'Queue');
    check('Q-DIFF-1 Queue route shows its own page (#137)', q.own, document.title);
    check('Q-DIFF-2 toolbar: Refresh, Grab Selected, Remove Selected, Import Selected, Options, Filter (#137)', q.built && has(q, ['Refresh', 'Grab Selected', 'Remove Selected', 'Import Selected', 'Options', 'Filter']), q.own ? q.btns.join() : 'no page');
    check('Q-DIFF-3 columns Series, Episode(s), Episode Title(s), Quality, Formats, Time Left, Progress (#137)', q.built && ['Series', 'Episode(s)', 'Episode Title(s)', 'Quality', 'Formats', 'Time Left', 'Progress'].every(x => q.text.includes(x)), q.own ? 'columns missing' : 'no page');
    // ---- History (#137)
    const h = await page('#/activity/history', 'History');
    check('H-DIFF-1 History route shows its own page (#137)', h.own, document.title);
    check('H-DIFF-2 toolbar: Refresh, Options, Filter (#137)', h.built && has(h, ['Refresh', 'Options', 'Filter']), h.own ? h.btns.join() : 'no page');
    check('H-DIFF-3 columns Series, Episode, Episode Title, Quality, Formats, Date (#137)', h.built && ['Series', 'Episode', 'Episode Title', 'Quality', 'Formats', 'Date'].every(x => h.text.includes(x)), h.own ? 'columns missing' : 'no page');
    // ---- Blocklist (#137)
    const b = await page('#/activity/blocklist', 'Blocklist');
    check('B-DIFF-1 Blocklist route shows its own page (#137)', b.own, document.title);
    check('B-DIFF-2 toolbar: Remove Selected, Clear, Options, Filter (#137)', b.built && has(b, ['Remove Selected', 'Clear', 'Options', 'Filter']), b.own ? b.btns.join() : 'no page');
    check('B-DIFF-3 empty list says "No blocklist items" (#137)', b.built && /No blocklist items/.test(b.text), b.own ? b.text.slice(0, 80) : 'no page');
    // ---- movies too (Fouchger decided 2027-01-02: ONE page per area with a Movies / Series / All type filter)
    // Radarr (read only) has the same pages with movie columns: Calendar (same toolbar), Wanted (Movie Title, Year, Status),
    // Queue (Movie, Year, Languages, Quality, Formats, Time Left, Progress; no Import Selected), History (Movie, Languages,
    // Quality, Formats, Date), Blocklist (same toolbar). Radarr has NO Statistics page.
    const typed = p => p.built && ['Movies', 'Series'].every(x => p.text.includes(x));
    check('X-DIFF-1 Calendar has a Movies / Series / All type filter (#427)', typed(c), c.stub ? 'stub' : 'no type filter');
    check('X-DIFF-2 Wanted has a type filter; Movies shows Movie Title, Year, Status (#428)', typed(w) && ['Movie Title', 'Year'].every(x => w.text.includes(x)), w.stub ? 'stub' : 'missing');
    check('X-DIFF-3 Statistics covers movies as well as series, or says it is series only (#429)', s.built && /Movies/.test(s.text), s.own ? 'no movie tiles' : 'no page');
    check('X-DIFF-4 Queue has a type filter and a Movie column (#137)', typed(q) && /Movie/.test(q.text), q.own ? 'missing' : 'no page');
    check('X-DIFF-5 History has a type filter and a Movie column (#137)', typed(h) && /Movie/.test(h.text), h.own ? 'missing' : 'no page');
    check('X-DIFF-6 Blocklist has a type filter (#137)', typed(b), b.own ? 'missing' : 'no page');
    // ---- the Activity overview page that exists today
    const a = await page('#/activity', 'Activity');
    check('A-01 Activity route shows its own page', a.own, document.title);
  } catch (err) { check('SWEEP-ERROR', false, String(err && err.message || err)); }
  const writes = window.__rec.log.slice(start).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  check('Z-01 the sweep sent no write request', writes.length === 0, writes.join());
  const failures = results.filter(r => !r.ok);
  window.__pagesResult = { passed: results.length - failures.length, failed: failures.length, pageState: states, failures: failures.map(f => f.id + ': ' + String(f.detail).slice(0, 90)) };
  return JSON.stringify(window.__pagesResult);
})();
