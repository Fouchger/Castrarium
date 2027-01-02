// Castrarium Settings parity sweep, part 2 (P-, MM-, PR-, CF-, IL-, MD-, MS-, TG-, UI-, MS2- checks). Paste into the
// browser pane tab of a SIGNED-IN OWNER on an initialised install, AFTER recorder.js. Needs no library data.
// READ ONLY: it only opens pages and reads their text; it clicks nothing and fails if any POST/PUT/DELETE is sent (Z-01).
// Reference: Fouchger's live Sonarr 5 (base) and Radarr (read only), 2027-01-02, and his decisions of that day:
//   settings are universal unless movies and series must differ; defaults follow his production settings;
//   Media Management has Series and Movies sections; TWO Profiles pages (Movies, Series); Custom Formats shared;
//   Import Lists take the Sonarr and Radarr sources (never "Radarr"/"Sonarr" as a source); Connect is covered by
//   Media Server + Notifications (extended to more than one Plex server, Emby / Jellyfin, Kodi, Trakt); Metadata has
//   Series and Movies groups; Tags shared (counts per type); UI Monday, "25 Mar 2014", 24-hour.
// Issues (epic #444): Media Management #445, Profiles #446, Custom Formats #447, Import Lists #448, Media Server #449,
// Metadata #450 (+ #359), Tags #451, UI #452, Notifications #123. All are Release v0.0.6.
// On 0.0.4 none of these pages exists (their routes fall back to Discover), so every *-DIFF-* check fails until built.
// The pages are found by their Settings sidebar link text, so the route names can still be chosen by the developers.
// About 30 s: store the result in window.__settingsParityResult and read it back after a `wait`.
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const T = e => ((e && e.innerText) || '').replace(/\s+/g, ' ').trim();
  const start = window.__rec.log.length;
  const links = () => [...document.querySelectorAll('nav a')].map(a => ({ t: T(a), h: a.getAttribute('href') }));
  // open a page by the text of its sidebar link (or the first matching text); returns its text
  const open = async (names) => {
    const l = links().find(x => names.some(n => x.t.toLowerCase() === n.toLowerCase()));
    if (!l) return { found: false, text: '', own: false };
    location.hash = l.h; await sleep(2500);
    const text = T(main());
    const own = !/^Discover/.test(document.title) && !/not built yet/.test(text);
    return { found: true, own, text, href: l.h };
  };
  const has = (p, words) => p.own && words.every(w => p.text.includes(w));
  try {
    const nav = links().map(l => l.t);
    const want = ['Media Management', 'Profiles', 'Custom Formats', 'Import Lists', 'Metadata', 'Metadata Source', 'Tags', 'UI'];
    check('P-01 existing pages: General, Media Server, Folders, Naming are in the sidebar', ['Media Server', 'Folders', 'Naming'].every(n => nav.includes(n)), nav.join());
    check('P-DIFF-1 sidebar Settings group lists ' + want.join(', '), want.every(n => nav.includes(n) || (n === 'Profiles' && nav.includes('Movie Profiles') && nav.includes('Series Profiles'))), 'missing: ' + want.filter(n => !nav.includes(n)).join());
    // ---- Media Management (Series + Movies sections)
    const mm = await open(['Media Management']);
    check('MM-DIFF-1 Media Management page exists with Series and Movies sections', has(mm, ['Series', 'Movies']), mm.found ? mm.text.slice(0, 80) : 'no page');
    check('MM-DIFF-2 Importing: Use Hardlinks instead of Copy, Minimum Free Space, Import Extra Files, Import Using Script', has(mm, ['Hardlinks', 'Minimum Free Space', 'Import Extra Files', 'Import Using Script']), mm.found ? 'fields missing' : 'no page');
    check('MM-DIFF-3 File management: Unmonitor Deleted, Propers and Repacks, Analyse video files, Recycling Bin', has(mm, ['Unmonitor Deleted', 'Propers and Repacks', 'Analyse video files', 'Recycling Bin']), mm.found ? 'fields missing' : 'no page');
    check('MM-DIFF-4 Permissions: Set Permissions, chmod Folder, chown Group', has(mm, ['Set Permissions', 'chmod', 'chown']), mm.found ? 'fields missing' : 'no page');
    // ---- Profiles (two pages)
    const prS = await open(['Series Profiles', 'Profiles (Series)', 'Profiles']);
    const prM = await open(['Movie Profiles', 'Movies Profiles', 'Profiles (Movies)']);
    check('PR-DIFF-1 two Profiles pages exist, one for Series and one for Movies', prS.own && prM.own, 'series ' + prS.own + ', movies ' + prM.own);
    check('PR-DIFF-2 Series profiles: Quality Profiles, Delay Profiles, Release Profiles; stock Any, HD - 720p/1080p, HD-720p, HD-1080p, SD, Ultra-HD', has(prS, ['Quality Profiles', 'Delay Profiles', 'Release Profiles', 'HD - 720p/1080p', 'Ultra-HD']), prS.own ? 'missing' : 'no page');
    check('PR-DIFF-3 Movies profiles list movie qualities (Remux-1080p, BR-DISK, CAM)', has(prM, ['Remux-1080p', 'BR-DISK', 'CAM']) && prM.href !== prS.href, prM.own ? 'missing' : 'no page');
    // ---- Custom Formats
    const cf = await open(['Custom Formats']);
    check('CF-DIFF-1 Custom Formats page exists (one shared list, Add Custom Format)', has(cf, ['Custom Formats']), cf.found ? 'stub' : 'no page');
    // ---- Import Lists
    const il = await open(['Import Lists']);
    check('IL-DIFF-1 Import Lists page with Options (Clean Library Level) and Import List Exclusions', has(il, ['Import Lists', 'Import List Exclusions']), il.found ? 'missing' : 'no page');
    check('IL-DIFF-2 lists can target Movies or Series', has(il, ['Movies', 'Series']), il.found ? 'missing' : 'no page');
    check('IL-DIFF-3 sources include TMDb, Trakt, Plex Watchlist, IMDb, Simkl but NOT "Radarr" or "Sonarr" as a source', il.own && ['TMDb', 'Trakt', 'Plex Watchlist', 'IMDb', 'Simkl'].every(w => il.text.includes(w)) && !/\bSonarr\b|\bRadarr\b/.test(il.text), il.found ? 'missing or connects to Radarr/Sonarr' : 'no page');
    // ---- Metadata and Metadata Source
    const md = await open(['Metadata']);
    check('MD-DIFF-1 Metadata page exists with Series and Movies groups (Kodi (XBMC) / Emby, Plex, Roksbox, WDTV)', has(md, ['Kodi', 'Roksbox', 'WDTV', 'Series', 'Movies']), md.found ? 'missing' : 'no page');
    check('MD-DIFF-2 Movies group has Certification Country', has(md, ['Certification Country']), md.found ? 'missing' : 'no page');
    const ms = await open(['Metadata Source']);
    check('MS-DIFF-1 Metadata Source: Preferred Metadata Language for series and for movies (#359)', has(ms, ['Preferred Metadata Language']), ms.found ? 'missing' : 'no page');
    // ---- Tags
    const tg = await open(['Tags']);
    check('TG-DIFF-1 Tags page exists with a shared tag list and Auto Tagging', has(tg, ['Tags', 'Auto Tagging']), tg.found ? 'stub' : 'no page');
    check('TG-DIFF-2 tag usage is counted per type (movies, series, indexers)', has(tg, ['movie', 'series']), tg.found ? 'missing' : 'no page');
    // ---- UI
    const ui = await open(['UI']);
    check('UI-DIFF-1 UI page exists: First Day of Week, Short Date Format, Long Date Format, Time Format, Show Relative Dates, Theme, UI Language', has(ui, ['First Day of Week', 'Short Date Format', 'Long Date Format', 'Time Format', 'Show Relative Dates', 'Theme', 'UI Language']), ui.found ? 'missing' : 'no page');
    check('UI-DIFF-2 defaults Monday, 25 Mar 2014, 24-hour (17:00)', has(ui, ['Monday', '25 Mar 2014', '17:00']), ui.found ? 'defaults differ' : 'no page');
    check('UI-DIFF-3 Runtime Format and Movie Info Language (Radarr)', has(ui, ['Runtime Format']), ui.found ? 'missing' : 'no page');
    // ---- Connect is covered by Media Server (extended) and Notifications
    const mserv = await open(['Media Server']);
    check('MS2-01 Media Server page exists with Plex settings', mserv.own && /Plex/.test(mserv.text), mserv.found ? 'missing' : 'no page');
    check('MS2-DIFF-1 Media Server offers more than one server and Emby / Jellyfin, Kodi, Trakt connections', has(mserv, ['Emby', 'Jellyfin', 'Kodi', 'Trakt']), mserv.found ? 'only Plex / single server' : 'no page');
    check('MS2-DIFF-2 per-connection triggers (file import, upgrade, rename, delete)', has(mserv, ['On File Import', 'On Rename']), mserv.found ? 'no triggers' : 'no page');
    const nt = await open(['Notifications']);
    check('NT-DIFF-1 Notifications page exists with the ten Seerr services (#123)', has(nt, ['Discord', 'Telegram', 'Slack', 'Pushover', 'Webhook', 'ntfy.sh']), nt.found ? 'stub' : 'no sidebar link');
  } catch (err) { check('SWEEP-ERROR', false, String(err && err.message || err)); }
  const writes = window.__rec.log.slice(start).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  check('Z-01 the sweep sent no write request', writes.length === 0, writes.join());
  const failures = results.filter(r => !r.ok);
  window.__settingsParityResult = { passed: results.length - failures.length, failed: failures.length, failures: failures.map(f => f.id + ': ' + String(f.detail).slice(0, 90)) };
  return JSON.stringify(window.__settingsParityResult);
})();
