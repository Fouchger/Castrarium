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
    { path: '/users', title: 'Users', blurb: 'Manage users and their permissions.', perm: 8 },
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
    return (location.hash.replace(/^#/, '') || '/series').split('?')[0];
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

  // Pages with an id or tab in the path (users, profile, settings). Returns true when it handled the route.
  function dynamic(path) {
    var me = window.App.me, m;
    function can(bit) { return window.Users.hasAny(me, [bit]); }
    function open(title, nav, fn) { renderNav(nav); document.title = title + ' · Castrarium'; fn(page); }
    function tab(rest) {
      rest = (rest || '').replace(/^\//, '');
      if (!rest || rest === 'main') return ['main'];
      if (rest.indexOf('notifications') === 0) return ['notifications', rest.split('/')[1] || 'pushbullet'];
      return [rest];
    }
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
    if ((m = path.match(/^\/users\/(\d+)\/(requests|watchlist)$/))) {
      open('Users', '/users', function (p) { window.Profile.stub(p, +m[1], m[2]); });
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
    window.App = { me: s.me, pub: s.pub, refreshMenu: userMenu };
    userMenu();
    document.body.style.visibility = "";
    route();
  }).catch(function () {
    document.body.style.visibility = "";
    page.innerHTML = "<div class=\"alert danger\">Could not reach the server.</div>";
  });
})();
