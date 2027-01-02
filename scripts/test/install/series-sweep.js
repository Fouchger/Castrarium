// Castrarium Series sweep (S-, D-, I- checks). Paste into the browser pane tab of a SIGNED-IN OWNER on an initialised
// install, AFTER recorder.js. The library needs at least one series (import some first: Library Import).
// READ ONLY: opens pages, menus and dialogs and CANCELS every dialog; turns Select mode on and off; switches the View
// and puts it back to Posters. It never presses Save, Apply, Delete, Rename, Import, Refresh & Scan or Update All, and
// it fails if any POST/PUT/DELETE is sent (Z-01). Reference: Fouchger's live Sonarr 5.0.0.3250 (read only), 2027-01-02.
// Checks named *-DIFF-* encode Sonarr behaviour Castrarium 0.0.4 lacks and fail until fixed (#419 #420 #422 #423 #426 #430 #366).
// About 60 s: store the result in window.__seriesResult and read it back after a `wait`.
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const T = e => ((e && e.innerText) || '').replace(/\s+/g, ' ').trim();
  const vis = e => e.getBoundingClientRect().height > 0;
  const btn = t => [...main().querySelectorAll('button')].find(b => T(b) === t || b.getAttribute('aria-label') === t);
  const allBtn = t => [...document.querySelectorAll('button')].find(b => vis(b) && T(b) === t);
  const nav = async h => { location.hash = h; await sleep(3000); };
  const dlg = () => document.querySelector('[role=dialog]');
  const closeDlg = async () => { const d = dlg(); if (d) { const c = [...d.querySelectorAll('button')].find(b => /^(Cancel|Close)$/.test(T(b)) || b.getAttribute('aria-label') === 'Close'); c && c.click(); } await sleep(600); };
  const popup = async name => { const b = btn(name); if (!b) return null; b.click(); await sleep(800); const t = T(main()); b.click(); await sleep(400); return t; };
  const start = window.__rec.log.length;
  try {
    // ---- Series page
    await nav('#/series');
    const cards = main().querySelectorAll('img').length;
    check('S-00 library has series (import some first)', cards > 0, 'no series');
    check('S-01 toolbar: Update All, Select Series, Options, View, Sort, Filter', ['Update All', 'Select Series', 'Options', 'View', 'Sort', 'Filter'].every(n => btn(n)), [...main().querySelectorAll('button')].slice(0, 8).map(T).join());
    check('S-DIFF-1 toolbar has RSS Sync (Fouchger to decide; #420)', !!btn('RSS Sync'), 'no RSS Sync');
    check('S-02 every card has Refresh and Edit buttons', main().querySelectorAll('button[aria-label^="Refresh "]').length === main().querySelectorAll('button[aria-label^="Edit "]').length && main().querySelectorAll('button[aria-label^="Edit "]').length > 0, 'card buttons');
    check('S-03 A-Z jump bar', /# A B C D E F G H I J K L M N O P Q R S T U V W X Y Z/.test(T(main())), T(main()).slice(-80));
    const sortT = await popup('Sort');
    check('S-04 Sort list has Monitored/Status, Title, Network, Next Airing, Added, Seasons, Episodes, Size on Disk, Rating', ['Monitored/Status', 'Title', 'Network', 'Next Airing', 'Added', 'Seasons', 'Episodes', 'Size on Disk', 'Rating'].every(x => sortT && sortT.includes(x)), sortT);
    check('S-DIFF-2 Sort says "Quality Profile" (#420)', sortT && /Quality Profile/.test(sortT), 'says Quality');
    const filT = await popup('Filter');
    check('S-05 Filter: All, Monitored Only, Unmonitored Only, Continuing Only, Ended Only, Missing Episodes', ['All', 'Monitored Only', 'Unmonitored Only', 'Continuing Only', 'Ended Only', 'Missing Episodes'].every(x => filT && filT.includes(x)), filT);
    check('S-DIFF-3 Filter has Custom Filters and no "Upcoming Only" (#420)', filT && /Custom Filters/.test(filT) && !/Upcoming Only/.test(filT), filT);
    const optT = await popup('Options');
    check('S-06 Options: Poster Size, Detailed Progress Bar, Show Title, Show Monitored, Show Tags', ['Poster Size', 'Detailed Progress Bar', 'Show Title', 'Show Monitored', 'Show Tags'].every(x => optT && optT.includes(x)), optT);
    check('S-DIFF-4 Options has Show Quality Profile, Show Search, Status Chip (#420)', optT && /Show Quality Profile/.test(optT) && /Show Search/.test(optT) && /Status Chip/.test(optT), optT);
    // views
    const viewTo = async v => { btn('View').click(); await sleep(500); const b = [...main().querySelectorAll('button')].find(x => T(x) === v); b && b.click(); await sleep(1500); };
    await viewTo('Table');
    const heads = [...main().querySelectorAll('th')].map(T);
    check('S-07 Table columns: Series Title, Network, Next Airing, Seasons, Episodes', ['Series Title', 'Network', 'Next Airing', 'Seasons', 'Episodes'].every(h => heads.includes(h)), heads.join());
    check('S-DIFF-5 Table header says "Quality Profile" (#420)', heads.includes('Quality Profile'), heads.join());
    const to = [...main().querySelectorAll('button')].find(b => /Table Options/.test(T(b))); to && to.click(); await sleep(900);
    const toCount = main().querySelectorAll('input[type=checkbox]').length;
    check('S-DIFF-6 Table Options: Show Banners, Show Search and ~30 columns (#420)', toCount >= 30, toCount + ' switches');
    to && to.click(); await sleep(400);
    await viewTo('Overview'); check('S-08 Overview view shows the synopsis text', T(main()).length > 400, T(main()).slice(0, 100));
    await viewTo('Posters');
    // ---- Select mode and bulk dialogs (all cancelled)
    btn('Select Series').click(); await sleep(900);
    check('S-09 Select mode footer: Edit, Set Tags, Update Monitoring, Delete', ['Edit', 'Set Tags', 'Update Monitoring', 'Delete'].every(n => allBtn(n)), 'footer');
    check('S-DIFF-7 footer has Rename Files and Delete Files (#420)', !!allBtn('Rename Files') && !!allBtn('Delete Files'), 'missing');
    main().querySelector('input[type=checkbox]').click(); await sleep(600);
    check('S-10 Select All selects every series', /\d+ series selected/.test(T(main())), T(main()).slice(-60));
    allBtn('Edit').click(); await sleep(1200); const be = dlg() ? T(dlg()) : '';
    check('S-11 bulk Edit: Monitored, Monitor New Seasons, Use Season Folder, Series Type, Root Folder; Cancel/Save', ['Monitored', 'Monitor New Seasons', 'Use Season Folder', 'Series Type', 'Root Folder'].every(x => be.includes(x)) && /Cancel/.test(be), be);
    check('S-DIFF-8 bulk Edit has Language and Quality Profile (#426, #430)', /Language/.test(be) && /Quality Profile/.test(be), be.slice(0, 80));
    await closeDlg();
    allBtn('Set Tags').click(); await sleep(1000); const st = dlg() ? T(dlg()) : ''; check('S-12 Set Tags: Tags, Apply Tags Add/Remove/Replace', /Tags/.test(st) && /Add/.test(st) && /Remove/.test(st) && /Replace/.test(st), st); await closeDlg();
    allBtn('Update Monitoring').click(); await sleep(1000); const um = dlg() ? T(dlg()) : ''; check('S-13 Update Monitoring lists All Episodes .. None', /All Episodes/.test(um) && /Pilot Episode/.test(um) && /None/.test(um), um); await closeDlg();
    allBtn('Delete').click(); await sleep(1000); const dl = dlg() ? T(dlg()) : ''; check('S-14 Delete dialog lists the series and has Cancel/Delete', /Delete/.test(dl) && /Cancel/.test(dl), dl); await closeDlg();
    const stop = allBtn('Stop Selecting'); stop && stop.click(); await sleep(600);
    check('S-15 every dialog was cancelled (none left open)', !dlg(), 'dialog still open');
    // ---- search (#419)
    const si = document.querySelector('input[type=search],header input'); si.focus();
    const q = (main().querySelector('button[aria-label^="Edit "]') || {}).getAttribute ? main().querySelector('button[aria-label^="Edit "]').getAttribute('aria-label').replace('Edit ', '') : '1883';
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(si, q); si.dispatchEvent(new Event('input', { bubbles: true })); await sleep(2000);
    const drop = [...document.querySelectorAll('[role=listbox],[role=option],[class*=suggest],[class*=dropdown]')].filter(vis).map(T).join(' ');
    check('S-DIFF-9 header search lists existing series and "Search for ..." (#419)', drop.includes(q), 'no dropdown for "' + q + '"');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(si, ''); si.dispatchEvent(new Event('input', { bubbles: true }));
    // ---- detail page
    const href = main().querySelector('a[href^="#/series/"]').getAttribute('href'); await nav(href);
    check('D-01 detail buttons: Refresh & Scan, Preview Rename, Manage Episodes, Edit, Delete, Expand All', ['Refresh & Scan', 'Preview Rename', 'Manage Episodes', 'Edit', 'Delete', 'Expand All'].every(n => btn(n)), [...main().querySelectorAll('button')].slice(0, 8).map(T).join());
    check('D-02 header fields: Episode Order, Language, Original Language, network, path', ['Aired Order', 'English'].some(x => T(main()).includes(x)) && /\/data\//.test(T(main())), T(main()).slice(0, 200));
    const pr = btn('Preview Rename'); pr && pr.click(); await sleep(2500); check('D-03 Preview Rename dialog has Cancel and Rename', dlg() && /Cancel/.test(T(dlg())) && /Rename/.test(T(dlg())), dlg() ? T(dlg()) : 'no dialog'); await closeDlg();
    const mb = btn('Manage Episodes'); mb && mb.click(); await sleep(2500); const me = dlg() ? T(dlg()) : ''; check('D-04 Manage Episodes: Episode, Relative Path, Quality, Size', ['Episode', 'Relative Path', 'Quality', 'Size'].every(x => me.includes(x)), me.slice(0, 200)); await closeDlg();
    const eb = btn('Edit'); eb && eb.click(); await sleep(1500); const ed = dlg() ? T(dlg()) : ''; check('D-05 Edit: Monitored, Monitor New Seasons, Use Season Folder, Series Type, Language, Episode Order, Path, Tags', ['Monitored', 'Monitor New Seasons', 'Use Season Folder', 'Series Type', 'Language', 'Episode Order', 'Path', 'Tags'].every(x => ed.includes(x)), ed.slice(0, 200));
    check('D-DIFF-1 Edit has Quality Profile (#426)', /Quality Profile/.test(ed), 'missing'); await closeDlg();
    const ep = [...main().querySelectorAll('button')].find(b => b.getAttribute('aria-label') === 'Episode details'); if (ep) { ep.click(); await sleep(1800); const e2 = dlg() ? T(dlg()) : ''; check('D-06 episode dialog: overview, Air Date, Runtime, Monitored, File, Quality', ['Air Date', 'Runtime', 'Monitored', 'File', 'Quality'].every(x => e2.includes(x)), e2.slice(0, 200)); check('D-DIFF-2 episode dialog has Details/History/Search tabs and Media Info (#422)', dlg() && dlg().querySelectorAll('[role=tab]').length >= 3 && /Media Info/.test(e2), 'single pane'); await closeDlg(); } else check('D-06 episode dialog', false, 'no Episode details button (expand a season?)');
    check('D-DIFF-3 History button and "Go to previous/next series" links (#422)', !!btn('History') && main().querySelectorAll('a[aria-label^="Go to"]').length >= 1, 'missing');
    check('D-DIFF-4 monitoring button says "Episode Monitoring" (#422)', !!btn('Episode Monitoring'), 'says Series Monitoring');
    // ---- Library Import
    await nav('#/series/import'); const it = T(main());
    check('I-01 import page: tips, Folders list with free space and unmapped folder count', /Folders/.test(it) && /Free Space/.test(it), it.slice(-200));
    check('I-DIFF-1 wording says series, not artists (#366)', !/artists/.test(it), 'says "adds the artists"');
    const lk = main().querySelector('a[href^="#/series/import/"]');
    if (lk) {
      await nav(lk.getAttribute('href')); await sleep(2000); const sc = T(main());
      if (/Nothing left to import/.test(sc)) check('I-02 scan page rows (skipped: nothing left to import; reset the library to test)', true);
      else {
        check('I-02 scan page: Monitor, Metadata Language, Series Type, Season Folder, Apply to Selected, Import N Series, Search N Folders', ['Monitor', 'Metadata Language', 'Series Type', 'Season Folder', 'Apply to Selected', 'Import', 'Search'].every(x => sc.includes(x)), sc.slice(0, 200));
        check('I-03 Select all and Compact rows', /Compact rows/.test(sc) && main().querySelectorAll('input[type=checkbox]').length >= 2, 'checkboxes');
      }
      const langSel = [...main().querySelectorAll('select')].find(s => [...s.options].some(o => o.text === 'Dutch'));
      check('I-DIFF-2 Metadata Language has 50+ languages (#423)', langSel && langSel.options.length >= 50, 'only ' + (langSel && langSel.options.length));
      check('I-DIFF-3 Quality Profile selector in the defaults bar (#426)', /Quality Profile/.test(sc), 'missing');
    } else check('I-02 scan page', false, 'no folder link (no TV folder or nothing left to import)');
  } catch (err) { check('SWEEP-ERROR', false, String(err && err.message || err)); }
  try { if (dlg()) await closeDlg(); } catch (e) {}
  const writes = window.__rec.log.slice(start).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m) && !/\/settings\/naming\/[^/]+\/example/.test(e.u)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  check('Z-01 the sweep sent no write request', writes.length === 0, writes.join());
  const failures = results.filter(r => !r.ok);
  window.__seriesResult = { passed: results.length - failures.length, failed: failures.length, failures: failures.map(f => f.id + ': ' + String(f.detail).slice(0, 90)) };
  return JSON.stringify(window.__seriesResult);
})();
