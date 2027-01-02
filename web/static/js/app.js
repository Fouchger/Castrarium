// Castrarium UI: a small hash-routed shell. No build step.
(function () {
  'use strict';

  // Sidebar structure. Each entry becomes a route. `sub` entries are indented children.
  var NAV = [
    { path: "/discover", title: "Discover", blurb: "Browse trending and popular titles to request." },
    { path: "/discover/movies", title: "Movies", sub: true, blurb: "Browse and filter movies on TMDB." },
    { path: "/discover/tv", title: "Series", sub: true, blurb: "Browse and filter series on TMDB." },
    { path: '/requests', title: 'Requests', blurb: 'Requests from users, waiting for approval or in progress.',
      tools: ['Approve', 'Decline'] },
    { path: '/series', title: 'Series', blurb: 'TV series in your library.' },
    { path: '/series/import', title: 'Library Import', sub: true, perm: 4, blurb: 'Bring in series you already have.' },
    { path: '/movies', title: 'Movies', blurb: 'Movies in your library.' },
    { path: '/movies/import', title: 'Library Import', sub: true, perm: 4, blurb: 'Bring in movies you already have.' },
    { path: '/music', title: 'Music', blurb: 'Artists and albums in your library.' },
    { path: '/music/import', title: 'Library Import', sub: true, perm: 4, blurb: 'Bring in music you already have.' },
    { path: '/calendar', title: 'Calendar', blurb: 'Upcoming releases and air dates.' },
    { path: '/activity', title: 'Activity', blurb: 'Queue, history and blocklist.',
      tools: ['Refresh'] },
    { path: '/activity/queue', title: 'Queue', sub: true, perm: 536870912, blurb: 'Downloads in progress.' },
    { path: '/activity/history', title: 'History', sub: true, perm: 536870912, blurb: 'What was grabbed, downloaded, imported and failed.' },
    { path: '/activity/blocklist', title: 'Blocklist', sub: true, perm: 536870912, blurb: 'Releases that will not be grabbed again.' },
    { path: '/wanted', title: 'Wanted', blurb: 'Missing items and items below their quality cutoff.' },
    { path: '/indexers', title: 'Indexers', perm: 4, blurb: 'Torrent and usenet indexers (Torznab and Newznab).' },
    { path: '/subtitles', title: 'Subtitles', blurb: 'Subtitle providers, languages and missing subtitles.' },
    { path: '/automation', title: 'Automation', blurb: 'IRC/RSS release filters, cross-seeding and torrent housekeeping.' },
    { path: '/users', title: 'Users', blurb: 'Manage users and their permissions.', perm: 8 },
    { path: '/settings', title: 'Settings', perm: 2, blurb: 'General settings, and the media server chosen in setup.' },
    { path: '/settings/users', title: 'Users', sub: true, perm: 2, blurb: 'Sign-in methods, default permissions and request limits.' },
    { path: '/settings/mediaserver', title: 'Media Server', sub: true, perm: 2, blurb: 'The media server address, sign-in, libraries and scan.' },
    { path: '/settings/notifications/email', title: 'Email', sub: true, perm: 2, blurb: 'The mail server for password resets and new accounts.' },
    { path: '/settings/network', title: 'Network', sub: true, perm: 2, blurb: 'Proxy support, CSRF protection, DNS cache, timeout and the outgoing proxy.' },
    { path: '/settings/folders', title: 'Folders', sub: true, perm: 4, blurb: 'Root folders and External Folders.' },
    { path: '/settings/profiles', title: 'Profiles', sub: true, perm: 4, blurb: 'Quality profiles for movies and series.' },
    { path: '/settings/downloaders', title: 'Downloaders', sub: true, perm: 536870912, blurb: 'The VPN and qBittorrent: set them up and start them.' },
    { path: '/settings/naming', title: 'Naming', sub: true, perm: 4, blurb: 'How Preview Rename names series, movie and music files.' },
    { path: '/settings/media-management', title: 'Media Management', sub: true, perm: 4, blurb: 'Importing, file management, recycling bin and permissions for series and movies.' },
    { path: '/system', title: 'System', blurb: 'Service health, modules, logs and tasks.', tools: ['Refresh'] },
    { path: '/system/solver', title: 'Solver', sub: true, blurb: 'Cloudflare-bypass sidecar (Camoucat / Camouwolf).' }
  ];

  var sidebar = document.getElementById('sidebar');
  var page = document.getElementById('page');

  function esc(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function currentPath() {
    return (location.hash.replace(/^#/, '') || "/discover").split('?')[0];
  }

  function query() {
    var q = {}, s = location.hash.split('?')[1] || '';
    s.split('&').forEach(function (p) {
      if (p) { var kv = p.split('='); q[decodeURIComponent(kv[0])] = decodeURIComponent(kv[1] || ''); }
    });
    return q;
  }

  function renderNav(active) {
    sidebar.innerHTML = NAV.filter(function (n) { return !n.perm || window.Users.hasAny(window.App.me, [n.perm]); }).map(function (n) {
      var cls = 'nav-link' + (n.sub ? ' nav-sub' : '') + (n.path === active ? ' active' : '');
      return '<a class="' + cls + '" href="#' + n.path + '">' + esc(n.title) + '</a>';
    }).join('');
    pendingBadge();
    versionBadge();
  }

  // The version badge at the end of the sidebar, as Seerr's VersionStatus (for people who manage settings): an icon, a
  // bold line saying which stream runs, then the version or "Out of Date"; grey when up to date, yellow with an arrow
  // when the newer-version check (#271) finds a newer release. It links to System > About and is refreshed every 60 s.
  var verInfo = null, verTimer = null;
  function versionBadge() {
    var old = sidebar.querySelector('.ver-badge'); if (old) old.remove();
    var me = window.App && window.App.me;
    if (!verInfo || !me || !window.Users.hasAny(me, [4])) return;
    var K = window.K, h = K.h, update = !!verInfo.available;
    sidebar.appendChild(h('a', { class: 'ver-badge' + (update ? ' update' : ''), href: '#/system', role: 'button', title: 'Castrarium ' + verInfo.current + (update ? ' (newer version available)' : '') },
      K.icon(verInfo.dev ? 'beaker' : 'server', 'ver-i'),
      h('div', { class: 'ver-t' }, h('span', { class: 'b', text: verInfo.dev ? 'Castrarium Develop' : 'Castrarium Stable' }),
        update ? h('span', { text: 'Out of Date' }) : h('span', {}, h('code', { text: verInfo.current }))),
      update ? K.icon('arrowupcircle', 'ver-i') : null));
  }
  function pollVersion() {
    clearTimeout(verTimer);
    var me = window.App && window.App.me;
    if (!me || !window.Users.hasAny(me, [4])) return;
    window.CastrariumAPI.call('GET', '/system/update').then(function (r) {
      if (r.ok) { verInfo = r.data; versionBadge(); }
    }).catch(function () { /* keep the last answer */ }).then(function () { verTimer = setTimeout(pollVersion, 60 * 1000); });
  }

  // Count of pending requests next to the Requests link, as in Seerr's sidebar.
  function pendingBadge() {
    var me = window.App && window.App.me;
    if (!me || !window.Users || !window.Users.hasAny(me, [16, 16384])) return;
    window.CastrariumAPI.call('GET', '/request/count').then(function (r) {
      var link = sidebar.querySelector('a[href="#/requests"]');
      if (!r.ok || !link) return;
      var old = link.querySelector('.nav-badge'); if (old) old.remove();
      var n = r.data.pending || 0;
      if (n > 0) { var b = document.createElement('span'); b.className = 'nav-badge'; b.textContent = n > 99 ? '99+' : String(n); link.appendChild(b); }
    });
  }
  window.addEventListener('requests:changed', pendingBadge);

  function toolbar(tools) {
    if (!tools || !tools.length) return '<div class="toolbar"></div>';
    return '<div class="toolbar">' + tools.map(function (t, i) {
      if (t === '|') return '<span class="sep"></span>';
      var last = i === tools.length - 1 && tools.indexOf('|') !== -1;
      return '<button class="btn' + (last ? ' primary' : '') + '" disabled title="Not implemented yet">' + esc(t) + '</button>';
    }).join('') + '</div>';
  }

  function generic(n) {
    var body = n.grid
      ? '<div class="empty"><h3>' + esc(n.empty) + '</h3><p>Library management arrives in a later milestone.</p></div>'
      : '<div class="empty"><h3>Nothing here yet</h3><p>This section is part of the plan and not built yet.</p></div>';
    return toolbar(n.tools) +
      '<div class="page-body"><h1 class="page-title">' + esc(n.title) + '</h1>' +
      '<p class="lead">' + esc(n.blurb) + '</p>' + body + '</div>';
  }

  function badge(v) {
    return '<span class="pill ' + (v === 'ok' ? 'ok' : 'bad') + '">' + esc(v) + '</span>';
  }

  // "Upgrade available": the banner under the header (people who manage settings only) and the About part of System.
  // Everything read from the server is put in as text; the version is never used to build a command or an address.
  function updateBanner(info) {
    var el = document.getElementById('update-banner');
    el.textContent = '';
    if (!info || !info.available) { el.hidden = true; return; }
    try { if (localStorage.getItem('castrarium.updateDismissed') === info.latest) { el.hidden = true; return; } } catch (e) { /* private mode */ }
    var K = window.K, h = K.h;
    el.appendChild(h('span', {}, h('strong', { text: 'Castrarium ' + info.latest + ' is available' }), ' (you run ' + info.current + '). Run ', h('code', { text: './upgrade.sh' }),
      ' in your Castrarium folder to upgrade. ', h('a', { href: info.notesUrl, target: '_blank', rel: 'noopener noreferrer', text: 'Release notes' })));
    el.appendChild(h('button', { class: 'k-btn primary', type: 'button', text: 'Upgrade', onclick: function () { upgradeModal(info); } }));
    el.appendChild(h('button', { type: 'button', 'aria-label': 'Dismiss', title: 'Hide this until a newer version comes out', text: '×', onclick: function () {
      try { localStorage.setItem('castrarium.updateDismissed', info.latest); } catch (e) { /* private mode */ }
      el.hidden = true;
    } }));
    el.hidden = false;
  }
  // The Upgrade button: a confirm step that says what will happen, then progress that keeps asking while the app
  // restarts. Nothing sent to the server names a version; the server and its helper read main's RELEASE file.
  function upgradeModal(info) {
    var K = window.K, h = K.h, API = window.CastrariumAPI;
    API.call('GET', '/system/upgrade').then(function (r) {
      if (!r.ok) { window.alert('Could not read the upgrade state.'); return; }
      if (!r.data.supported) {
        var m0 = K.modal({ title: 'Upgrade Castrarium', okText: 'Close', hideCancel: true, okClass: '', onOk: function () { m0.close(); },
          body: h('div', {}, h('p', { text: r.data.reason || 'The Upgrade button cannot work here.' }),
            h('p', {}, 'Upgrade from a terminal in the install folder instead: ', h('code', { text: './upgrade.sh' }))) });
        return;
      }
      var mo = K.modal({ title: 'Upgrade Castrarium ' + info.current + ' to ' + info.latest + '?', okText: 'Upgrade', okClass: 'danger',
        body: h('div', {},
          h('p', { text: 'What will happen:' }),
          h('ol', {}, h('li', { text: 'The database is backed up to the backups folder in the install folder (a file named castrarium-<date>-v' + info.current + '.dump), and the backup is read back to check it.' }),
            h('li', { text: 'The new image is pulled and only Castrarium is restarted. The page is unavailable for a minute or so; this window reconnects by itself.' }),
            h('li', { text: 'If the new version does not come up healthy, Castrarium ' + info.current + ' is put back automatically.' })),
          h('p', { class: 'dc-sub', text: 'To restore a backup yourself later, run ./upgrade.sh --restore backups/<file> in the install folder. ./upgrade.sh also does everything this button does.' })),
        onOk: function () {
          mo.busy(true);
          API.call('POST', '/system/upgrade', {}).then(function (x) {
            mo.busy(false);
            if (!x.ok) { mo.setBody(h('div', {}, h('p', { class: 'alert danger', text: (x.data && x.data.error) || 'The upgrade did not start.' }), h('p', { text: 'Nothing was changed. You can run ./upgrade.sh in the install folder instead.' }))); mo.okBtn.hidden = true; mo.cancelBtn.textContent = 'Close'; return; }
            progress(mo);
          });
        } });
    });
    function progress(mo) {
      var h = K.h, API = window.CastrariumAPI;
      var list = h('ul', { class: 'up-steps' }), head = h('p', { text: 'Starting the upgrade …' });
      mo.setBody(h('div', {}, head, list));
      mo.okBtn.hidden = true; mo.cancelBtn.hidden = true;
      var title = mo.el.querySelector('.k-modal-title'); if (title) title.textContent = 'Upgrading Castrarium';
      var misses = 0;
      (function poll() {
        fetch('/api/v1/system/upgrade', { credentials: 'same-origin' }).then(function (res) { if (!res.ok) throw new Error(res.status); return res.json(); }).then(function (d) {
          misses = 0;
          var st = d.status || {};
          list.textContent = '';
          (st.steps || []).forEach(function (t) { list.appendChild(h('li', { text: t })); });
          if (st.state === 'running' || !st.state) { head.textContent = 'Upgrading: ' + (st.phase || 'starting') + ' …'; setTimeout(poll, 2000); return; }
          var ok = st.state === 'done';
          head.className = ok ? '' : 'alert danger';
          head.textContent = ok ? 'Done. Castrarium ' + (st.to || '') + ' is running.' : (st.state === 'rolledback' ? 'The upgrade did not work and was rolled back.' : 'The upgrade did not happen.');
          if (st.message) list.appendChild(h('li', { text: st.message }));
          if (st.backup) list.appendChild(h('li', { text: 'Backup: ' + st.backup + ' (in the install folder). To restore it: ./upgrade.sh --restore ' + st.backup }));
          mo.cancelBtn.hidden = false; mo.cancelBtn.textContent = ok ? 'Reload' : 'Close';
          mo.cancelBtn.onclick = function () { location.reload(); };
        }).catch(function () {
          misses++;
          head.textContent = 'Castrarium is restarting … (waiting for it to come back)';
          setTimeout(poll, misses > 150 ? 10000 : 2000);
        });
      })();
    }
  }

  // The version cell of System > About, as Seerr's: the version in code, then "Out of Date" (a link to the releases),
  // "Up to Date" or "Version Check Disabled".
  var RELEASES = 'https://github.com/Fouchger/Castrarium/releases';
  function versionCell(d) {
    var h = window.K.h, cell = h('span', { class: 'about-ver' }, h('code', { text: d.current }));
    var kind = null, text = '';
    if (!d.enabled) { kind = 'primary'; text = 'Version Check Disabled'; }
    else if (!d.dev && d.latest) { kind = d.available ? 'warning' : 'success'; text = d.available ? 'Out of Date' : 'Up to Date'; }
    if (kind) cell.appendChild(h('a', { href: RELEASES, target: '_blank', rel: 'noopener noreferrer' }, window.K.badge(kind, text)));
    if (d.dev) cell.appendChild(document.createTextNode(' (development build)'));
    return cell;
  }

  function linkRow(title, href) {
    var h = window.K.h;
    return h('tr', {}, h('td', { text: title }), h('td', {}, h('a', { href: href, target: '_blank', rel: 'noopener noreferrer', text: href })));
  }

  function updateAbout(box, refresh) {
    var K = window.K, h = K.h;
    box.textContent = '';
    Promise.all([window.CastrariumAPI.call('GET', '/system/update' + (refresh ? '?refresh=1' : '')), window.CastrariumAPI.call('GET', '/settings/about').catch(function () { return { ok: false }; })]).then(function (rs) {
      var r = rs[0], ab = rs[1] && rs[1].ok ? rs[1].data : null;
      if (!r.ok) { return; }
      var d = r.data, rows = [['Version', versionCell(d)]];
      if (ab) { rows.push(['Total Media', Number(ab.totalMediaItems).toLocaleString()]); rows.push(['Total Requests', Number(ab.totalRequests).toLocaleString()]); rows.push(['Data Directory', h('code', { text: ab.appDataPath })]); if (ab.tz) rows.push(['Time Zone', h('code', { text: ab.tz })]); }
      if (!d.enabled) rows.push(['Newest version', d.forcedOff ? 'Not checked (turned off with CASTRARIUM_UPDATE_CHECK)' : 'Not checked (turned off)']);
      else if (d.dev) rows.push(['Newest version', 'Not checked (development build)']);
      else if (d.latest) {
        rows.push(['Newest version', d.latest + (d.available ? ' is available' : ' (you are up to date)')]);
        rows.push(['Last checked', new Date(d.checkedAt).toLocaleString()]);
      } else rows.push(['Newest version', d.failed ? 'Could not be read from GitHub just now' : 'Not checked yet']);
      box.appendChild(h('h2', { style: 'margin-top:28px', text: 'About' }));
      box.appendChild(h('table', { class: 'table about-table' }, h('tbody', {}, rows.map(function (x) { return h('tr', {}, h('td', { text: x[0] }), typeof x[1] === 'string' ? h('td', { text: x[1] }) : h('td', {}, x[1])); }))));
      box.appendChild(h('p', { class: 'dc-sub' }, 'The switch for this check is under Settings > General (Version Check).'));
      if (d.enabled && !d.dev) box.appendChild(h('p', {}, h('button', { class: 'k-btn', type: 'button', text: 'Check now', onclick: function () { updateAbout(box, true); } })));
      // Seerr's two link lists, with Castrarium's own addresses
      box.appendChild(h('h2', { style: 'margin-top:28px', text: 'Getting Support' }));
      box.appendChild(h('table', { class: 'table about-table' }, h('tbody', {},
        linkRow('Documentation', 'https://github.com/Fouchger/Castrarium/wiki'),
        linkRow('GitHub Discussions', 'https://github.com/Fouchger/Castrarium/discussions'),
        linkRow('Report a Problem', 'https://github.com/Fouchger/Castrarium/issues'))));
      box.appendChild(h('h2', { style: 'margin-top:28px', text: 'Support Castrarium' }));
      box.appendChild(h('table', { class: 'table about-table' }, h('tbody', {},
        linkRow('Make a Contribution', 'https://github.com/Fouchger/Castrarium/blob/main/CONTRIBUTING.md'))));
      updateBanner(d);
    });
  }

  function system(n) {
    page.innerHTML = toolbar(n.tools) +
      '<div class="page-body"><h1 class="page-title">System</h1><p class="lead">' + esc(n.blurb) +
      '</p><img class="logo-stacked" src="/img/logo_stacked.svg" alt="" width="99" height="85"><div id="sys">Loading…</div></div>';
    Promise.all([
      fetch('/healthz').then(function (r) { return r.json(); }),
      fetch('/api/v1/modules').then(function (r) { return r.json(); })
    ]).then(function (res) {
      var h = res[0], m = res[1].modules || [];
      var rows = Object.keys(h).map(function (k) {
        return '<tr><td>' + esc(k) + '</td><td>' + badge(h[k]) + '</td></tr>';
      }).join('');
      var mods = m.length
        ? m.map(function (x) { return '<tr><td>' + esc(x) + '</td><td>' + badge('ok') + '</td></tr>'; }).join('')
        : '<tr><td colspan="2" style="color:var(--helpTextColor)">No modules registered yet</td></tr>';
      document.getElementById('sys').innerHTML =
        '<h2>Health</h2><table class="table"><thead><tr><th>Service</th><th>Status</th></tr></thead><tbody>' + rows + '</tbody></table>' +
        '<h2 style="margin-top:28px">Modules</h2><table class="table"><thead><tr><th>Module</th><th>Status</th></tr></thead><tbody>' + mods + '</tbody></table><div id="about"></div>';
      if (window.Users.hasAny(window.App.me, [4])) updateAbout(document.getElementById('about'), true);
    }).catch(function (e) {
      document.getElementById('sys').innerHTML = '<div class="alert danger">Could not reach the API: ' + esc(e.message) + '</div>';
    });
  }

  // Pages with an id or tab in the path (users, profile, settings). Returns true when it handled the route.
  function dynamic(path) {
    var me = window.App.me, m;
    function can(bit) { return window.Users.hasAny(me, [bit]); }
    function open(title, nav, fn) { renderNav(nav); K.setTitle(title); fn(page); }
    function tab(rest) {
      rest = (rest || '').replace(/^\//, '');
      if (!rest || rest === 'main') return ['main'];
      if (rest.indexOf('notifications') === 0) return ['notifications', rest.split('/')[1] || 'pushbullet'];
      return [rest];
    }
    var D = window.Discover;
    if (path === "/requests") { open("Requests", "/requests", function (p) { window.RequestList.page(p, {}); }); return true; }
    if (path === "/search") { open("Search", null, function (p) { window.Search.page(p); }); return true; }
    if (path === "/discover") { open("Discover", "/discover", function (p) { D.home(p); }); return true; }
    if (path === "/music") { open("Music", "/music", function (p) { window.Music.list(p); }); return true; }
    if (path === "/music/import") { if (!can(4)) { location.hash = "#/music"; return true; } open("Library Import", "/music/import", function (p) { window.Library.importFolders(p, window.Library.IMPORT_MUSIC); }); return true; }
    if ((m = path.match(/^\/music\/import\/(\d+|all)$/))) { if (!can(4)) { location.hash = "#/music"; return true; } open("Library Import", "/music/import", function (p) { window.Library.importScan(p, m[1] === "all" ? "all" : +m[1], window.Library.IMPORT_MUSIC); }); return true; }
    if ((m = path.match(/^\/music\/artist\/(\d+)$/))) { open("Music", "/music", function (p) { window.Music.artist(p, +m[1]); }); return true; }
    if ((m = path.match(/^\/music\/album\/(\d+)$/))) { open("Music", "/music", function (p) { window.Music.album(p, +m[1]); }); return true; }
    if (path === "/series") { open("Series", "/series", function (p) { window.Series.list(p); }); return true; }
    if (path === "/series/import") { if (!can(4)) { location.hash = "#/series"; return true; } open("Library Import", "/series/import", function (p) { window.Library.importFolders(p, window.Library.IMPORT_TV); }); return true; }
    if ((m = path.match(/^\/series\/import\/(\d+|all)$/))) { if (!can(4)) { location.hash = "#/series"; return true; } open("Library Import", "/series/import", function (p) { window.Library.importScan(p, m[1] === "all" ? "all" : +m[1], window.Library.IMPORT_TV); }); return true; }
    if ((m = path.match(/^\/series\/(\d+)$/))) { open("Series", "/series", function (p) { window.Series.detail(p, +m[1]); }); return true; }
    if (path === "/wanted") { open("Wanted", "/wanted", function (p) { window.Wanted.list(p); }); return true; }
    if (path === "/movies") { open("Movies", "/movies", function (p) { window.Movies.list(p); }); return true; }
    if (path === "/movies/import") { if (!can(4)) { location.hash = "#/movies"; return true; } open("Library Import", "/movies/import", function (p) { window.Library.importFolders(p); }); return true; }
    if ((m = path.match(/^\/movies\/import\/(\d+|all)$/))) { if (!can(4)) { location.hash = "#/movies"; return true; } open("Library Import", "/movies/import", function (p) { window.Library.importScan(p, m[1] === "all" ? "all" : +m[1]); }); return true; }
    if ((m = path.match(/^\/movies\/(\d+)$/))) { open("Movie", "/movies", function (p) { window.Library.movie(p, +m[1]); }); return true; }
    if (path === "/activity/queue" || path === "/activity/history" || path === "/activity/blocklist") {
      if (!can(536870912)) { location.hash = "#/discover"; return true; }
      var kind = path.split("/")[2];
      open(kind[0].toUpperCase() + kind.slice(1), path, function (p) { window.Activity[kind](p); }); return true;
    }
    if (path === "/indexers") {
      if (!can(4)) { location.hash = "#/discover"; return true; }
      open("Indexers", "/indexers", function (p) { window.Indexers.page(p); }); return true;
    }
    if (path === "/settings" || path === "/settings/mediaserver" || path === "/settings/users") {
      if (!can(2)) { location.hash = "#/discover"; return true; }
      var media = path === "/settings/mediaserver", usr = path === "/settings/users";
      open(media ? "Media Server" : usr ? "Users - Settings" : "General - Settings", path, function (p) { if (media) window.Settings.mediaServer(p); else if (usr) window.Settings.users(p); else window.Settings.general(p); }); return true;
    }
    if (path === "/settings/network") {
      if (!can(2)) { location.hash = "#/discover"; return true; }
      open("Network - Settings", path, function (p) { window.Settings.network(p); }); return true;
    }
    if (path === "/settings/notifications/email") {
      if (!can(2)) { location.hash = "#/discover"; return true; }
      open("Email - Settings", path, function (p) { window.Settings.email(p); }); return true;
    }
    if (path === "/settings/folders" || path === "/settings/folders/external") {
      if (!can(4)) { location.hash = "#/discover"; return true; }
      open("Folders", "/settings/folders", function (p) { window.Folders.page(p); }); return true;
    }
    if (path === "/settings/profiles") {
      if (!can(4)) { location.hash = "#/discover"; return true; }
      open("Profiles", "/settings/profiles", function (p) { window.Profiles.page(p); }); return true;
    }
    if (path === "/downloaders") { location.replace("#/settings/downloaders"); return true; } // the old menu item had no page; an old link lands on the real one
    if (path === "/settings/downloaders") {
      if (!can(536870912)) { location.hash = "#/discover"; return true; }
      open("Downloaders", "/settings/downloaders", function (p) { window.Downloaders.page(p); }); return true;
    }
    if (path === "/settings/media-management") {
      if (!can(4)) { location.hash = "#/discover"; return true; }
      open("Media Management", "/settings/media-management", function (p) { window.MediaMgmt.page(p); }); return true;
    }
    if (path === "/settings/naming") {
      if (!can(4)) { location.hash = "#/discover"; return true; }
      open("Naming", "/settings/naming", function (p) { window.Naming.page(p); }); return true;
    }
    if (path === "/discover/movies") { open("Movies", "/discover/movies", function (p) { D.browse(p, "movie"); }); return true; }
    if (path === "/discover/tv") { open("Series", "/discover/tv", function (p) { D.browse(p, "tv"); }); return true; }
    if (path === "/discover/trending") { open("Trending", null, function (p) { D.trending(p); }); return true; }
    if (path === "/discover/watchlist") { open("Your Watchlist", null, function (p) { D.watchlist(p); }); return true; }
    if (path === "/discover/movies/upcoming") { open("Upcoming Movies", null, function (p) { D.upcoming(p, "movie"); }); return true; }
    if (path === "/discover/tv/upcoming") { open("Upcoming Series", null, function (p) { D.upcoming(p, "tv"); }); return true; }
    if (path === "/discover/movies/genres") { open("Movie Genres", null, function (p) { D.genreList(p, "movie"); }); return true; }
    if (path === "/discover/tv/genres") { open("Series Genres", null, function (p) { D.genreList(p, "tv"); }); return true; }
    if (path === "/discover/movies/keyword") { open("Keyword", null, function (p) { D.keyword(p, "movie"); }); return true; }
    if (path === "/discover/tv/keyword") { open("Keyword", null, function (p) { D.keyword(p, "tv"); }); return true; }
    if ((m = path.match(/^\/discover\/(movies|tv)\/genre\/(\d+)$/))) { open("Genre", null, function (p) { D.genre(p, m[1], m[2]); }); return true; }
    if ((m = path.match(/^\/discover\/movies\/studio\/(\d+)$/))) { open("Studio", null, function (p) { D.studio(p, m[1]); }); return true; }
    if ((m = path.match(/^\/discover\/tv\/network\/(\d+)$/))) { open("Network", null, function (p) { D.network(p, m[1]); }); return true; }
    if ((m = path.match(/^\/discover\/(movies|tv)\/language\/([a-z]{2,3})$/))) { open("Language", null, function (p) { D.language(p, m[1], m[2]); }); return true; }
    if ((m = path.match(/^\/(movie|tv|person|collection)\/(\d+)(?:\/(cast|crew|recommendations|similar))?$/)) && (!m[3] || m[1] === "movie" || m[1] === "tv")) { open("Title", null, function (p) { D.title(p, m[1], m[2], m[3]); }); return true; }
    if (path === '/users') {
      if (!can(8)) { location.replace('#/'); return true; }
      open('Users', '/users', function (p) { window.Users.list(p, query()); });
      return true;
    }
    if (path === '/profile') { open('Profile', '/profile', function (p) { window.Profile.profile(p, null); }); return true; }
    if (path === '/profile/watchlist') { open('Watchlist', '/profile', function (p) { window.Profile.stub(p, me.id, 'watchlist'); }); return true; }
    if ((m = path.match(/^\/profile\/settings(\/.*)?$/))) {
      var t = tab(m[1]);
      open('User Settings', '/profile', function (p) { window.Profile.settings(p, null, t[0], t[1]); });
      return true;
    }
    if ((m = path.match(/^\/users\/(\d+)$/))) { open('Users', '/users', function (p) { window.Profile.profile(p, +m[1]); }); return true; }
    if ((m = path.match(/^\/users\/(\d+)\/requests$/))) {
      if (!can(16) && !window.Users.hasAny(me, [16384]) && +m[1] !== me.id) { location.replace('#/'); return true; }
      open('Users', '/users', function (p) {
        p.textContent = ''; p.appendChild(K.spinner());
        CastrariumAPI.call('GET', '/user/' + m[1]).then(function (r) { window.RequestList.page(p, { userId: +m[1], userName: r.ok ? r.data.displayName : '' }); });
      });
      return true;
    }
    if ((m = path.match(/^\/users\/(\d+)\/watchlist$/))) {
      open('Users', '/users', function (p) { window.Profile.stub(p, +m[1], 'watchlist'); });
      return true;
    }
    if ((m = path.match(/^\/users\/(\d+)\/settings(\/.*)?$/))) {
      if (!can(8)) { location.replace('#/'); return true; }
      var t2 = tab(m[2]);
      open('User Settings', '/users', function (p) { window.Profile.settings(p, +m[1], t2[0], t2[1]); });
      return true;
    }
    return false;
  }

  // The avatar menu in the header: Profile, Requests, Settings, Sign Out.
  function userMenu() {
    var me = window.App.me, K = window.K, h = K.h, host = document.getElementById('user-menu');
    host.textContent = '';
    var email = me.email && me.displayName.toLowerCase() !== me.email.toLowerCase() ? me.email : '';
    var menu = h('div', { class: 'um-menu', hidden: true },
      h('div', { class: 'um-top' }, K.avatar(me, 40), h('div', {}, h('div', { class: 'n', text: me.displayName }), email ? h('div', { class: 'e', text: email }) : null)),
      h('a', { href: '#/profile' }, K.icon('user'), 'Profile'),
      h('a', { href: window.Users.hasAny(me, [16, 16384]) ? '#/users/' + me.id + '/requests?filter=all' : '#/requests' }, K.icon('clock'), 'Requests'),
      h('a', { href: '#/profile/settings' }, K.icon('cog'), 'Settings'),
      h('button', { type: 'button', onclick: function () {
        window.CastrariumAPI.call('POST', '/auth/logout').then(function () { window.CastrariumAPI.clearSession(); location.replace('/login'); });
      } }, K.icon('signout'), 'Sign Out'));
    var btn = h('button', { class: 'um-btn', type: 'button', 'aria-label': 'User menu', onclick: function (e) { e.stopPropagation(); menu.hidden = !menu.hidden; } }, K.avatar(me, 34));
    menu.addEventListener('click', function () { menu.hidden = true; });
    document.addEventListener('click', function () { menu.hidden = true; });
    host.appendChild(btn); host.appendChild(menu);
  }

  function route() {
    var path = currentPath();
    if (dynamic(path)) return;
    var n = NAV.filter(function (x) { return x.path === path; })[0] || NAV[0];
    renderNav(n.path);
    K.setTitle(n.title);
    if (n.path === '/system') return system(n);
    page.innerHTML = generic(n);
  }

  document.getElementById('theme-toggle').addEventListener('click', function () {
    var r = document.documentElement;
    var dark = r.dataset.theme !== 'dark';
    if (dark) r.dataset.theme = 'dark'; else delete r.dataset.theme;
    localStorage.setItem('castrarium.theme', dark ? 'dark' : 'light');
  });

  window.addEventListener("hashchange", route);

  // Gate: not set up -> /setup, not signed in -> /login. The page stays blank until known.
  document.body.style.visibility = "hidden";
  window.CastrariumAPI.state().then(function (s) {
    if (!s.pub.initialized) { location.replace("/setup"); return; }
    if (!s.me) { location.replace("/login"); return; }
    window.App = { me: s.me, pub: s.pub, refreshMenu: userMenu };
    pollVersion();
    userMenu();
    document.body.style.visibility = "";
    route();
    if (window.Users.hasAny(s.me, [4])) window.CastrariumAPI.call('GET', '/system/update').then(function (r) { if (r.ok) updateBanner(r.data); });
  }).catch(function () {
    document.body.style.visibility = "";
    page.innerHTML = "<div class=\"alert danger\">Could not reach the server.</div>";
  });
})();
