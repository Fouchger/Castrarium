// Castrarium UI: a small hash-routed shell. No build step.
(function () {
  'use strict';

  // Sidebar structure. Each entry becomes a route. `sub` entries are indented children.
  var NAV = [
    { path: '/discover', title: 'Discover', blurb: 'Browse trending and popular titles to request.' },
    { path: '/requests', title: 'Requests', blurb: 'Requests from users, waiting for approval or in progress.',
      tools: ['Approve', 'Decline'] },
    { path: '/series', title: 'Series', blurb: 'TV series in your library.',
      tools: ['Update all', 'RSS sync', '|', 'Add series'], grid: true, empty: 'No series yet' },
    { path: '/movies', title: 'Movies', blurb: 'Movies in your library.',
      tools: ['Update all', 'RSS sync', '|', 'Add movie'], grid: true, empty: 'No movies yet' },
    { path: '/music', title: 'Music', blurb: 'Artists and albums in your library.',
      tools: ['Update all', 'RSS sync', '|', 'Add artist'], grid: true, empty: 'No artists yet' },
    { path: '/calendar', title: 'Calendar', blurb: 'Upcoming releases and air dates.' },
    { path: '/activity', title: 'Activity', blurb: 'Queue, history and blocklist.',
      tools: ['Refresh'] },
    { path: '/wanted', title: 'Wanted', blurb: 'Missing items and items below their quality cutoff.',
      tools: ['Search all missing'] },
    { path: '/indexers', title: 'Indexers', blurb: 'Torrent and usenet indexers, including Jackett/Cardigann definitions.',
      tools: ['Test all', '|', 'Add indexer'] },
    { path: '/downloaders', title: 'Downloaders', blurb: 'Download clients such as qBittorrent.',
      tools: ['Add downloader'] },
    { path: '/subtitles', title: 'Subtitles', blurb: 'Subtitle providers, languages and missing subtitles.' },
    { path: '/automation', title: 'Automation', blurb: 'IRC/RSS release filters, cross-seeding and torrent housekeeping.' },
    { path: '/settings', title: 'Settings', blurb: 'Media management, quality profiles, general and UI settings.',
      tools: ['Save'] },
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
    var h = location.hash.replace(/^#/, '') || '/series';
    return h;
  }

  function renderNav(active) {
    sidebar.innerHTML = NAV.map(function (n) {
      var cls = 'nav-link' + (n.sub ? ' nav-sub' : '') + (n.path === active ? ' active' : '');
      return '<a class="' + cls + '" href="#' + n.path + '">' + esc(n.title) + '</a>';
    }).join('');
  }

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
        '<h2 style="margin-top:28px">Modules</h2><table class="table"><thead><tr><th>Module</th><th>Status</th></tr></thead><tbody>' + mods + '</tbody></table>';
    }).catch(function (e) {
      document.getElementById('sys').innerHTML = '<div class="alert danger">Could not reach the API: ' + esc(e.message) + '</div>';
    });
  }

  function route() {
    var path = currentPath();
    var n = NAV.filter(function (x) { return x.path === path; })[0] || NAV[2];
    renderNav(n.path);
    document.title = n.title + ' · Castrarium';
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
    document.getElementById("user-name").textContent = s.me.displayName;
    var out = document.getElementById("logout");
    out.hidden = false;
    out.addEventListener("click", function () {
      window.CastrariumAPI.call("POST", "/auth/logout").then(function () {
        window.CastrariumAPI.clearSession();
        location.replace("/login");
      });
    });
    document.body.style.visibility = "";
    route();
  }).catch(function () {
    document.body.style.visibility = "";
    page.innerHTML = "<div class=\"alert danger\">Could not reach the server.</div>";
  });
})();
