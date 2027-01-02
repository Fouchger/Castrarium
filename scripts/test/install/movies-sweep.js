// Castrarium Movies sweep (M-, V-, L- checks). Paste into the browser pane tab of a SIGNED-IN OWNER on an initialised
// install, AFTER recorder.js. The library needs at least one movie (import some first: Movies > Library Import).
// READ ONLY: opens pages, menus and dialogs and CANCELS every dialog; switches the View and puts it back to Posters.
// It never presses Save, Rename, Delete, Import, Refresh & Scan or Update All, and it fails if any POST/PUT/DELETE
// is sent (Z-01). Reference: Fouchger's live Radarr (read only), 2027-01-02.
// Checks named *-DIFF-* encode Radarr behaviour (or the Series-page look Fouchger asked for) that Castrarium 0.0.4 lacks
// and fail until fixed (#432 Movies page, #430 Select Movies, #433 detail page, #434 folder format, #426 quality profile,
// #231 Collections subpage).
// About 40 s: store the result in window.__moviesResult and read it back after a `wait`.
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const T = e => ((e && e.innerText) || '').replace(/\s+/g, ' ').trim();
  const vis = e => e.getBoundingClientRect().height > 0;
  const btn = t => [...main().querySelectorAll('button')].find(b => T(b) === t || b.getAttribute('aria-label') === t);
  const nav = async h => { location.hash = h; await sleep(3000); };
  const dlg = () => document.querySelector('[role=dialog]');
  const closeDlg = async () => { const d = dlg(); if (d) { const c = [...d.querySelectorAll('button')].find(b => /^(Cancel|Close)$/.test(T(b)) || b.getAttribute('aria-label') === 'Close'); c && c.click(); } await sleep(600); };
  const popup = async name => { const b = btn(name); if (!b) return null; b.click(); await sleep(800); const t = T(main()); b.click(); await sleep(400); return t; };
  const start = window.__rec.log.length;
  try {
    // ---- Movies page
    await nav('#/movies');
    const posters = main().querySelectorAll('a[href^="#/movies/"] img').length;
    check('M-00 library has movies (import some first)', posters > 0, 'no movies');
    check('M-01 toolbar: Update All, Library Import, View, Sort, Filter', ['Update All', 'Library Import', 'View', 'Sort', 'Filter'].every(n => btn(n) || [...main().querySelectorAll('a')].some(a => T(a) === n)), [...main().querySelectorAll('button')].slice(0, 8).map(T).join());
    check('M-02 A-Z jump bar', /# A B C D E F G H I J K L M N O P Q R S T U V W X Y Z/.test(T(main())), T(main()).slice(-80));
    check('M-03 every poster has a quality bar and "Title (Year)"', /\(\d{4}\)/.test(T(main())) && /(Bluray|WEBDL|Remux|HDTV|DVD)/.test(T(main())), T(main()).slice(0, 120));
    check('M-DIFF-1 toolbar has Select Movies and Options like the Series page (#432, #430)', !!btn('Select Movies') && !!btn('Options'), [...main().querySelectorAll('button')].slice(0, 6).map(T).join());
    check('M-DIFF-2 cards have Refresh and Edit buttons and a Monitored line like Series (#432)', main().querySelectorAll('button[aria-label^="Refresh "]').length > 0 && /Monitored/.test(T(main())), 'no card buttons / Monitored line');
    const sortT = await popup('Sort');
    check('M-04 Sort has Title, Added, Year, Release Date, Size on Disk', ['Title', 'Added', 'Year', 'Release Date', 'Size on Disk'].every(x => sortT && sortT.includes(x)), sortT);
    check('M-DIFF-3 Sort is a list of about 21 options incl. Studio, Quality Profile, TMDb Rating, Path, Tags (#432)', sortT && ['Studio', 'Quality Profile', 'TMDb Rating', 'Path', 'Tags', 'Popularity'].every(x => sortT.includes(x)), sortT);
    const filT = await popup('Filter');
    check('M-05 Filter has All, Monitored Only, Unmonitored Only, Missing, Downloaded', ['All', 'Monitored Only', 'Unmonitored Only', 'Missing', 'Downloaded'].every(x => filT && filT.includes(x)), filT);
    check('M-DIFF-4 Filter has Wanted, Cutoff Unmet and Custom Filters (#432)', filT && /Wanted/.test(filT) && /Cutoff Unmet/.test(filT) && /Custom Filters/.test(filT), filT);
    const viewTo = async v => { btn('View').click(); await sleep(500); const b = [...main().querySelectorAll('button')].find(x => T(x) === v); b && b.click(); await sleep(1500); };
    await viewTo('Table');
    const heads = [...main().querySelectorAll('th')].map(T).filter(Boolean);
    check('M-06 Table columns: Title, Year, Status, Quality, Size, Path', ['Title', 'Year', 'Status', 'Quality', 'Size', 'Path'].every(h => heads.includes(h)), heads.join());
    check('M-DIFF-5 Table has Table Options (Show Search and ~30 columns) (#432)', !![...main().querySelectorAll('button')].find(b => /Table Options/.test(T(b))), 'no Table Options');
    btn('View').click(); await sleep(500);
    check('M-DIFF-6 View offers Overview (#432)', [...main().querySelectorAll('button')].some(b => T(b) === 'Overview'), 'Posters and Table only');
    btn('View').click(); await sleep(300);
    await viewTo('Posters');
    // ---- detail page
    const a = main().querySelector('a[href^="#/movies/"]:not([href*="import"])'); const href = a && a.getAttribute('href');
    await nav(href || '#/movies/2');
    check('V-01 detail buttons: Refresh & Scan, Preview Rename, Edit, Delete', ['Refresh & Scan', 'Preview Rename', 'Edit', 'Delete'].every(n => btn(n)), [...main().querySelectorAll('button')].slice(0, 8).map(T).join());
    const dt = T(main());
    check('V-02 header: certification, year, runtime, Path, Status, Size, Collection, Studio, Genres', ['PATH', 'STATUS', 'SIZE', 'STUDIO', 'GENRES'].every(x => dt.includes(x)) && /\d+h \d+m/.test(dt), dt.slice(0, 200));
    check('V-03 Files table: Relative Path, Video, Audio, Size, Languages, Quality, Release Group', ['Relative Path', 'Audio', 'Size', 'Languages', 'Quality', 'Release Group'].every(x => dt.includes(x)), dt.slice(0, 300));
    const pr = btn('Preview Rename'); pr && pr.click(); await sleep(2500); const prt = dlg() ? T(dlg()) : '';
    check('V-04 Preview Rename dialog has Cancel and Rename', /Cancel/.test(prt) && /Rename/.test(prt), prt || 'no dialog');
    check('V-DIFF-1 Preview Rename does not drop the (ttXXXXXXX) id from a folder named "Title (Year) (tt...)" (#434)', (() => { const p = prt.split('→'); return p.length < 2 || !/\(tt\d+\)/.test(p[0]) || /\(tt\d+\)/.test(p[1]); })(), prt);
    await closeDlg();
    const eb = btn('Edit'); eb && eb.click(); await sleep(1500); const ed = dlg() ? T(dlg()) : '';
    check('V-05 Edit: Monitored, Root Folder, Path, Move Files', ['Monitored', 'Root Folder', 'Path', 'Move Files'].every(x => ed.includes(x)), ed.slice(0, 200));
    check('V-DIFF-2 Edit has Minimum Availability, Quality Profile and Tags (#433, #426)', ['Minimum Availability', 'Quality Profile', 'Tags'].every(x => ed.includes(x)), ed.slice(0, 120));
    await closeDlg();
    check('V-DIFF-3 Status says "Downloaded" and Original Language "English", not the quality and "EN" (#433)', /STATUS Downloaded/i.test(dt) && !/ORIGINAL LANGUAGE EN\b/.test(dt), dt.slice(0, 200));
    check('V-DIFF-4 ratings, cast and Formats column on the detail page (#433)', /TMDb|IMDb|Rotten/i.test(dt) && /Cast/.test(dt) && /Formats/.test(dt), 'missing');
    check('V-DIFF-5 Manage Files and History buttons (#433, #137)', !!btn('Manage Files') && !!btn('History'), 'missing');
    // ---- Collections (subpage of Movies, Fouchger 2027-01-02; Radarr /collections; #231)
    const sideLinks = [...document.querySelectorAll('nav a')].map(a => ({ t: T(a), h: a.getAttribute('href') }));
    const colLink = sideLinks.find(l => l.t === 'Collections');
    check('K-DIFF-1 sidebar has Collections under Movies, next to Library Import (#231)', !!colLink && /#\/movies\//.test(colLink.h), 'no Collections link');
    await nav(colLink ? colLink.h : '#/movies/collections');
    const kt = T(main()); const kOwn = !/^Discover/.test(document.title) && !/not built yet/.test(kt);
    check('K-DIFF-2 Collections page exists (not Discover, not a stub) (#231)', kOwn, document.title);
    check('K-DIFF-3 toolbar: Refresh Collections, Select All, Options, Sort, Filter (#231)', kOwn && ['Refresh Collections', 'Select All', 'Options', 'Sort', 'Filter'].every(n => kt.includes(n)), kOwn ? 'missing' : 'no page');
    check('K-DIFF-4 each collection shows "missing movie(s) from library", a Monitored toggle and Edit, and a row of movie posters (#231)', kOwn && /missing movie\(s\) from library/.test(kt), kOwn ? 'missing' : 'no page');
    check('K-DIFF-5 bulk footer: Monitor Collection, Monitor Movies, Quality Profile, Minimum Availability, Root Folder, Search Movies on Add, Update Selected (#231, #426)', kOwn && ['Monitor Collection', 'Monitor Movies', 'Quality Profile', 'Minimum Availability', 'Root Folder', 'Search Movies on Add', 'Update Selected'].every(n => kt.includes(n)), kOwn ? 'missing' : 'no page');
    check('K-DIFF-6 Sort has Title and Missing; Filter has All, Missing, Complete', kOwn && /Title/.test(kt) && /Missing/.test(kt) && /Complete/.test(kt), kOwn ? 'missing' : 'no page');
    // ---- Library Import
    await nav('#/movies/import'); const it = T(main());
    check('L-01 import page: tips, Folders list with free space and unmapped folder count', /Folders/.test(it) && /Free Space/.test(it) && /Unmapped Folders/.test(it), it.slice(-200));
    check('L-DIFF-1 wording says movies, not artists (#366; PR #421 fixes it after 0.0.4)', !/artists/.test(it), 'says "adds the artists"');
    const lk = main().querySelector('a[href^="#/movies/import/"]');
    if (lk) {
      await nav(lk.getAttribute('href')); await sleep(2500); const sc = T(main());
      if (/Nothing left to import|All movies .* have been imported/.test(sc)) check('L-02 scan page rows (skipped: nothing left to import; reset the library to test)', true);
      else {
        check('L-02 scan page: Monitor, Metadata Language, Apply to Selected, Import N Movies, Search N Folders', ['Monitor', 'Metadata Language', 'Apply to Selected', 'Import', 'Search'].every(x => sc.includes(x)), sc.slice(0, 200));
        check('L-03 Compact rows and Find Movie', /Compact rows/.test(sc) && /Find Movie/.test(sc), sc.slice(0, 200));
      }
      check('L-DIFF-2 defaults bar has Quality Profile and Minimum Availability (#426, #433)', /Quality Profile/.test(sc) && /Minimum Availability/.test(sc), 'missing');
    } else check('L-02 scan page', false, 'no folder link (no movie folder or nothing left to import)');
  } catch (err) { check('SWEEP-ERROR', false, String(err && err.message || err)); }
  try { if (dlg()) await closeDlg(); } catch (e) {}
  const writes = window.__rec.log.slice(start).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m) && !/\/settings\/naming\/[^/]+\/example/.test(e.u)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  check('Z-01 the sweep sent no write request', writes.length === 0, writes.join());
  const failures = results.filter(r => !r.ok);
  window.__moviesResult = { passed: results.length - failures.length, failed: failures.length, failures: failures.map(f => f.id + ': ' + String(f.detail).slice(0, 90)) };
  return JSON.stringify(window.__moviesResult);
})();
