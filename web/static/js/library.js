// Library pages: the Movies list, a movie's page and Library Import. Layout follows Radarr (movies) with the Sonarr toolbar look.
// Series and Music reuse these pieces. Nothing here talks to Radarr; the library is Castrarium's own.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;

  var KEY = 'library-view-settings';
  var SORTS = [['title', 'Title'], ['added', 'Added'], ['year', 'Year'], ['release', 'Release Date'], ['size', 'Size on Disk']];
  var FILTERS = [['all', 'All'], ['monitored', 'Monitored Only'], ['unmonitored', 'Unmonitored Only'], ['missing', 'Missing'], ['downloaded', 'Downloaded'], ['requested', 'Requested']];
  var VIEWS = [['posters', 'Posters'], ['table', 'Table']];

  function can() { var me = window.App && window.App.me; return !!me && window.Users.hasAny(me, [4]); }
  function poster(p, size) { return p ? '/imageproxy/tmdb/t/p/' + (size || 'w300') + p : '/img/poster-empty.svg'; }
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function size(n) {
    if (!n) return '0 B';
    var u = ['B', 'KiB', 'MiB', 'GiB', 'TiB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i > 1 ? n.toFixed(1) : Math.round(n)) + ' ' + u[i];
  }
  function stored() {
    var s = {}; try { s = JSON.parse(localStorage.getItem(KEY) || '{}'); } catch (e) { /* ignore */ }
    return {
      view: s.view === 'table' ? 'table' : 'posters',
      sort: SORTS.some(function (x) { return x[0] === s.sort; }) ? s.sort : 'title',
      dir: s.dir === 'desc' ? 'desc' : 'asc',
      filter: FILTERS.some(function (x) { return x[0] === s.filter; }) ? s.filter : 'all'
    };
  }
  function save(st) { localStorage.setItem(KEY, JSON.stringify({ view: st.view, sort: st.sort, dir: st.dir, filter: st.filter })); }

  // ---- shared pieces ----
  function tbtn(iconName, text, onclick, o) {
    var b = h('button', { class: 'btn lb-btn' + (o && o.primary ? ' primary' : ''), type: 'button', onclick: onclick }, K.icon(iconName), h('span', { text: text }));
    if (o && o.title) b.title = o.title;
    return b;
  }
  function sep() { return h('span', { class: 'sep' }); }

  // A small drop-down under a toolbar button; items = [[value, label]], current value is ticked.
  function menuButton(iconName, text, items, current, onPick, o) {
    var wrap = h('div', { class: 'lb-menu' });
    var pop = h('div', { class: 'lb-pop', hidden: true });
    function paint() {
      pop.textContent = '';
      items.forEach(function (it) {
        var on = it[0] === current();
        pop.appendChild(h('button', { type: 'button', class: on ? 'on' : '', onclick: function (e) {
          e.stopPropagation(); pop.hidden = true; onPick(it[0]); paint();
        } }, h('span', { class: 'tick' }, on ? K.icon('check') : null), it[1]));
      });
      if (o && o.dirToggle) {
        pop.appendChild(h('hr'));
        pop.appendChild(h('button', { type: 'button', onclick: function (e) { e.stopPropagation(); pop.hidden = true; o.dirToggle(); paint(); } },
          h('span', { class: 'tick' }, K.icon(o.dirIcon())), o.dirText()));
      }
    }
    var b = h('button', { class: 'btn lb-btn', type: 'button', onclick: function (e) {
      e.stopPropagation();
      document.querySelectorAll('.lb-pop').forEach(function (p) { if (p !== pop) p.hidden = true; });
      paint(); pop.hidden = !pop.hidden;
    } }, K.icon(iconName), h('span', { text: text }));
    wrap.appendChild(b); wrap.appendChild(pop);
    return wrap;
  }
  document.addEventListener('click', function () { document.querySelectorAll('.lb-pop').forEach(function (p) { p.hidden = true; }); });

  function statusOf(m) {
    if (m.hasFile) return { cls: 'ok', text: m.quality || 'Downloaded' };
    if (m.status === 'requested' || (m.requested && m.requested.count)) return { cls: 'info', text: 'Requested' };
    if (!m.monitored) return { cls: 'off', text: 'Unmonitored' };
    return { cls: 'bad', text: 'Missing' };
  }

  // ---- Movies list ----
  function movies(container) {
    var st = stored(), page = 1, pages = 1, total = 0, loading = false, rows = [], q = '';
    container.textContent = '';
    var bar = h('div', { class: 'toolbar lb-bar' });
    var body = h('div', { class: 'lb-body' });
    var empty = h('div', { class: 'lb-empty', hidden: true });
    var grid = h('div', { class: 'lb-grid' });
    var tbl = h('div', { class: 'lb-table-wrap', hidden: true });
    var more = h('button', { class: 'k-btn lb-more', type: 'button', hidden: true, text: 'Load more', onclick: function () { load(page + 1); } });
    var letters = h('div', { class: 'lb-letters' });
    var info = h('div', { class: 'lb-info dc-sub' });
    var search = h('input', { class: 'lb-search', type: 'search', placeholder: 'Filter movies' });
    search.addEventListener('input', K.debounce(function () { q = search.value.trim(); load(1); }, 250));

    if (can()) {
      bar.appendChild(tbtn('arrowcircle', 'Update All', function () {
        A.call('POST', '/library/movies/refresh').then(function (r) { toast(r.ok ? 'success' : 'error', r.ok ? 'Updating the library.' : msg(r, 'Could not start the update.')); });
      }));
      bar.appendChild(tbtn('folder', 'Library Import', function () { location.hash = '#/movies/import'; }));
      bar.appendChild(sep());
    }
    bar.appendChild(search);
    bar.appendChild(h('span', { class: 'lb-grow' }));
    bar.appendChild(menuButton('eye', 'View', VIEWS, function () { return st.view; }, function (v) { st.view = v; save(st); paintAll(); }));
    bar.appendChild(menuButton('sortup', 'Sort', SORTS, function () { return st.sort; }, function (v) { st.sort = v; save(st); load(1); },
      { dirToggle: function () { st.dir = st.dir === 'asc' ? 'desc' : 'asc'; save(st); load(1); }, dirIcon: function () { return st.dir === 'asc' ? 'up' : 'down'; }, dirText: function () { return st.dir === 'asc' ? 'Ascending' : 'Descending'; } }));
    bar.appendChild(menuButton('funnel', 'Filter', FILTERS, function () { return st.filter; }, function (v) { st.filter = v; save(st); load(1); }));

    body.appendChild(info); body.appendChild(empty); body.appendChild(grid); body.appendChild(tbl); body.appendChild(more);
    container.appendChild(bar);
    container.appendChild(h('div', { class: 'lb-wrap' }, body, letters));

    function paintLetters() {
      letters.textContent = '';
      if (st.sort !== 'title') return;
      '#ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('').forEach(function (c) {
        letters.appendChild(h('button', { type: 'button', onclick: function () {
          var target = Array.prototype.filter.call(grid.children, function (el) {
            var t = (el.getAttribute('data-title') || '').toUpperCase().replace(/^THE /, '').charAt(0);
            return c === '#' ? !/[A-Z]/.test(t) : t === c;
          })[0];
          if (target) target.scrollIntoView({ block: 'start', behavior: 'smooth' });
        } }, c));
      });
    }

    function card(m) {
      var s = statusOf(m);
      return h('a', { class: 'lb-card', href: '#/movies/' + m.id, 'data-title': m.title },
        h('div', { class: 'lb-poster' }, h('img', { src: poster(m.posterPath), alt: m.title + ' poster', loading: 'lazy' }),
          m.monitored ? null : h('span', { class: 'lb-unmon', title: 'Unmonitored' }, K.icon('eyeoff'))),
        h('div', { class: 'lb-status ' + s.cls, text: s.text }),
        h('div', { class: 'lb-sub', text: m.title + (m.year ? ' (' + m.year + ')' : '') }));
    }

    function table() {
      var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {},
        h('th', { text: 'Title' }), h('th', { text: 'Year' }), h('th', { text: 'Status' }), h('th', { text: 'Quality' }), h('th', { text: 'Size' }), h('th', { text: 'Path' }))));
      var tb = h('tbody');
      rows.forEach(function (m) {
        var s = statusOf(m);
        tb.appendChild(h('tr', {},
          h('td', {}, h('a', { href: '#/movies/' + m.id, text: m.title })),
          h('td', { text: m.year || '' }),
          h('td', {}, h('span', { class: 'lb-pill ' + s.cls, text: m.hasFile ? 'Downloaded' : s.text })),
          h('td', { text: m.quality || '' }),
          h('td', { text: m.sizeOnDisk ? size(m.sizeOnDisk) : '' }),
          h('td', { class: 'lb-path', text: m.path || '' })));
      });
      t.appendChild(tb); tbl.textContent = ''; tbl.appendChild(t);
    }

    function paintAll() {
      empty.hidden = rows.length > 0; grid.hidden = st.view !== 'posters' || !rows.length; tbl.hidden = st.view !== 'table' || !rows.length;
      grid.textContent = '';
      rows.forEach(function (m) { grid.appendChild(card(m)); });
      if (st.view === 'table') table();
      more.hidden = page >= pages;
      info.textContent = total ? total + (total === 1 ? ' movie' : ' movies') : '';
      paintLetters();
    }

    function load(p) {
      if (loading) return;
      loading = true;
      var qs = 'page=' + p + '&pageSize=200&sort=' + st.sort + '&dir=' + st.dir + '&filter=' + st.filter + (q ? '&q=' + encodeURIComponent(q) : '');
      A.call('GET', '/library/movies?' + qs).then(function (r) {
        loading = false;
        if (!r.ok) { empty.hidden = false; empty.textContent = msg(r, 'Could not load the library.'); return; }
        var d = r.data;
        page = p; pages = (d.pageInfo && d.pageInfo.pages) || 1; total = (d.pageInfo && d.pageInfo.results) || (d.results || []).length;
        rows = p === 1 ? (d.results || []) : rows.concat(d.results || []);
        empty.textContent = '';
        empty.appendChild(h('h3', { text: q || st.filter !== 'all' ? 'No movies match.' : 'No movies yet' }));
        if (!q && st.filter === 'all') {
          empty.appendChild(h('p', { text: 'Approved requests appear here. To bring in movies you already have, use Library Import.' }));
          if (can()) empty.appendChild(h('a', { class: 'btn primary', href: '#/movies/import', text: 'Library Import' }));
        }
        paintAll();
      });
    }
    load(1);
  }

  // ---- A movie ----
  function movie(container, id) {
    container.textContent = '';
    container.appendChild(K.spinner());
    A.call('GET', '/library/movies/' + id).then(function (r) {
      container.textContent = '';
      if (!r.ok) { container.appendChild(K.alert('error', msg(r, 'That movie is not in the library.'))); return; }
      var m = r.data;
      function reload() { movie(container, id); }

      var bar = h('div', { class: 'toolbar lb-bar' });
      if (can()) {
        bar.appendChild(tbtn('arrowcircle', 'Refresh & Scan', function () {
          A.call('POST', '/library/movies/' + id + '/refresh').then(function (x) { toast(x.ok ? 'success' : 'error', x.ok ? 'Library item refreshed.' : msg(x, 'Refresh failed.')); if (x.ok) reload(); });
        }));
        bar.appendChild(tbtn('pencil', 'Edit', function () { editModal(m, reload); }));
        bar.appendChild(sep());
        bar.appendChild(K.confirmButton({ icon: 'trash', text: 'Delete', onConfirm: function () { deleteModal(m); } }));
      }
      bar.appendChild(h('span', { class: 'lb-grow' }));
      bar.appendChild(h('a', { class: 'btn lb-btn', href: '#/movie/' + m.tmdbId }, K.icon('star'), h('span', { text: 'On Discover' })));
      container.appendChild(bar);

      var s = statusOf(m);
      var head = h('div', { class: 'lb-head', style: m.backdropPath ? 'background-image:url(' + poster(m.backdropPath, 'w1280') + ')' : '' },
        h('div', { class: 'lb-head-in' },
          h('img', { class: 'lb-head-poster', src: poster(m.posterPath, 'w300'), alt: '' }),
          h('div', { class: 'lb-head-info' },
            h('h1', {}, h('span', { class: 'lb-mon' + (m.monitored ? ' on' : ''), title: m.monitored ? 'Monitored' : 'Unmonitored', onclick: can() ? function () {
              A.call('PUT', '/library/movies/' + id, { monitored: !m.monitored, rootFolderId: m.rootFolderId, path: m.path }).then(function (x) { if (x.ok) reload(); else toast('error', msg(x, 'Could not change monitoring.')); });
            } : null }, K.icon(m.monitored ? 'eye' : 'eyeoff')), m.title),
            h('div', { class: 'lb-meta' }, m.certification ? h('span', { class: 'lb-cert', text: m.certification }) : null,
              m.year ? h('span', { text: String(m.year) }) : null,
              m.runtime ? h('span', { text: Math.floor(m.runtime / 60) + 'h ' + (m.runtime % 60) + 'm' }) : null),
            h('div', { class: 'lb-facts' },
              fact('Path', m.path || 'Not set'),
              fact('Status', s.text, s.cls),
              fact('Size', m.sizeOnDisk ? size(m.sizeOnDisk) : '—'),
              m.collection && m.collection.name ? fact('Collection', m.collection.name) : null,
              m.originalLanguage ? fact('Original Language', m.originalLanguage.toUpperCase()) : null,
              m.studio ? fact('Studio', m.studio) : null,
              (m.genres && m.genres.length) ? fact('Genres', m.genres.join(', ')) : null),
            h('p', { class: 'lb-overview', text: m.overview || '' }))));
      container.appendChild(head);

      var sec = h('div', { class: 'lb-sections' });
      sec.appendChild(h('h2', { text: 'Files' }));
      if (!m.files || !m.files.length) sec.appendChild(h('p', { class: 'dc-sub', text: 'No files for this movie.' }));
      else {
        var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {}, h('th', { text: 'Relative Path' }), h('th', { text: 'Video' }), h('th', { text: 'Audio' }), h('th', { text: 'Size' }), h('th', { text: 'Languages' }), h('th', { text: 'Quality' }), h('th', { text: 'Release Group' }))));
        var tb = h('tbody');
        m.files.forEach(function (f) {
          tb.appendChild(h('tr', {}, h('td', { class: 'lb-path', text: f.relativePath }), h('td', { text: f.videoCodec || '' }), h('td', { text: f.audioCodec || '' }), h('td', { text: size(f.size) }),
            h('td', { text: (f.languages || []).join(', ') }), h('td', {}, f.quality ? h('span', { class: 'lb-pill ok', text: f.quality }) : null), h('td', { text: f.releaseGroup || '' })));
        });
        t.appendChild(tb); sec.appendChild(h('div', { class: 'lb-table-wrap' }, t));
      }
      var reqs = (m.requests || (m.requested && m.requested.by) || []);
      if (reqs.length) {
        sec.appendChild(h('h2', { text: 'Requested by' }));
        sec.appendChild(h('p', { text: reqs.map(function (x) { return typeof x === 'string' ? x : (x.displayName || x.username || ''); }).filter(Boolean).join(', ') }));
      }
      container.appendChild(sec);
    });
  }
  function fact(label, value, cls) {
    return h('div', { class: 'lb-fact' }, h('div', { class: 'k', text: label }), h('div', { class: 'v' }, cls ? h('span', { class: 'lb-pill ' + cls, text: value }) : value));
  }

  function editModal(m, done) {
    var monitored = h('input', { type: 'checkbox' }); monitored.checked = !!m.monitored;
    var root = h('select', {}, h('option', { value: '', text: '—' }));
    var path = h('input', { type: 'text', value: m.path || '' });
    A.call('GET', '/rootfolder?mediaType=movie').then(function (r) {
      (r.ok ? r.data : []).forEach(function (f) {
        var o = h('option', { value: String(f.id), text: f.path + (f.label ? ' (' + f.label + ')' : '') });
        if (f.id === m.rootFolderId) o.selected = true;
        root.appendChild(o);
      });
    });
    var mo = K.modal({
      title: 'Edit ' + m.title, okText: 'Save',
      body: h('div', { class: 'lb-form' },
        K.row('Monitored', monitored), K.row('Root Folder', root), K.row('Path', path)),
      onOk: function () {
        mo.busy(true);
        A.call('PUT', '/library/movies/' + m.id, { monitored: monitored.checked, rootFolderId: root.value ? +root.value : null, path: path.value.trim() || null }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
          mo.close(); done();
        });
      }
    });
  }

  function deleteModal(m) {
    var files = h('input', { type: 'checkbox' });
    var mo = K.modal({
      title: 'Delete ' + m.title, okText: 'Delete', okClass: 'danger',
      body: h('div', { class: 'lb-form' },
        h('p', { text: 'This removes the movie from the library. Requests for it are kept.' }),
        m.path ? K.row('Delete the movie folder on disk', files, { tip: m.path }) : null),
      onOk: function () {
        mo.busy(true);
        A.call('DELETE', '/library/movies/' + m.id + '?deleteFiles=' + (files.checked ? 'true' : 'false')).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not delete.')); return; }
          mo.close(); location.hash = '#/movies';
        });
      }
    });
  }

  // ---- Library Import ----
  // ---- Library Import: the layout and behaviour of Sonarr's and Radarr's import pages, for movies ----
  // Start page: tips, the folders that can be imported (path, free space, unmapped folders, remove) and Choose Another Folder.
  // Scan page: every folder of the chosen root on one page; Find Movie looks one up, Search N Folders looks them all up,
  // a bar at the bottom holds the defaults, the counters, Compact rows, Metadata Settings and Import N Movies.
  var LANGS = [['en', 'English'], ['fr', 'French'], ['de', 'German'], ['es', 'Spanish'], ['it', 'Italian'], ['pt', 'Portuguese'], ['nl', 'Dutch'],
    ['sv', 'Swedish'], ['ru', 'Russian'], ['ja', 'Japanese'], ['ko', 'Korean'], ['zh', 'Chinese']];
  function store(key, val) {
    try { if (val === undefined) return localStorage.getItem('castrarium.' + key); localStorage.setItem('castrarium.' + key, val); } catch (e) { /* private mode */ }
    return null;
  }
  function langSelect(value, onchange) {
    var s = h('select', { class: 'lb-sel' });
    LANGS.forEach(function (l) { var o = h('option', { value: l[0], text: l[1] }); if (l[0] === value) o.selected = true; s.appendChild(o); });
    s.addEventListener('change', function () { onchange(s.value); });
    return s;
  }

  // The File Browser dialog of Radarr/Sonarr: a path box and the folders under it; Ok adds the folder and opens its import.
  function chooseFolder() {
    var current = '/data', input = h('input', { type: 'text', class: 'lb-path-in', placeholder: 'Start typing or select a path below', spellcheck: 'false' });
    var list = h('div', { class: 'lb-fb' }), msgBox = h('div', { class: 'lb-rowerr', hidden: true });
    function go(p) {
      A.call('GET', '/filesystem?path=' + encodeURIComponent(p || '/data')).then(function (r) {
        list.textContent = '';
        if (!r.ok) { msgBox.hidden = false; msgBox.textContent = msg(r, 'Could not list that folder.'); return; }
        msgBox.hidden = true;
        current = r.data.path; input.value = current;
        var head = h('div', { class: 'lb-fb-head' }, h('span', { text: 'Type' }), h('span', { text: 'Name' }));
        list.appendChild(head);
        if (r.data.parent) list.appendChild(h('button', { type: 'button', class: 'lb-fb-row', onclick: function () { go(r.data.parent); } }, K.icon('left'), h('span', { text: '..' })));
        (r.data.directories || []).forEach(function (n) {
          list.appendChild(h('button', { type: 'button', class: 'lb-fb-row', onclick: function () { go(current.replace(/\/+$/, '') + '/' + n); } }, K.icon('folder'), h('span', { text: n })));
        });
        if (!(r.data.directories || []).length) list.appendChild(h('div', { class: 'dc-sub lb-fb-none', text: 'No sub-folders.' }));
      });
    }
    input.addEventListener('change', function () { go(input.value.trim()); });
    var mo = K.modal({
      title: 'File Browser', okText: 'Ok',
      body: h('div', {}, input, msgBox, list,
        h('p', { class: 'dc-sub' }, 'Only folders under /data can be chosen. To make a folder of another drive or a NAS visible first, use ', h('a', { href: '#/settings/folders', text: 'Settings > Folders' }), '.')),
      onOk: function () {
        var p = input.value.trim() || current;
        mo.busy(true);
        A.call('POST', '/rootfolder', { path: p, mediaType: 'movie', label: p.split('/').filter(Boolean).pop() || p }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { msgBox.hidden = false; msgBox.textContent = msg(r, 'Could not add this folder.'); return; }
          mo.close();
          location.hash = '#/movies/import/' + r.data.id;
        });
      }
    });
    go('/data');
  }

  function importFolders(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page lb-imp' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Import Movies' }));
    wrap.appendChild(h('p', { class: 'dc-sub lb-lead', text: 'Import an existing organized library to add movies to Castrarium' }));
    wrap.appendChild(h('div', { class: 'lb-tips' },
      h('div', { class: 'lb-tips-h', text: 'Some tips to ensure the import goes smoothly:' }),
      h('ul', {},
        h('li', {}, 'Make sure that your files include the quality in their filenames. e.g. ', h('code', { text: 'movie.2008.bluray.mkv' })),
        h('li', {}, 'Point Castrarium to the folder containing all of your movies, not a specific one. e.g. ', h('code', { text: '/movies' }), ' and not ', h('code', { text: '/movies/the matrix' }),
          '. Additionally, each movie must be in its own folder within the root/library folder.'),
        h('li', {}, 'Do not use for importing downloads from your download client, this is only for existing organized libraries, not unsorted files.'),
        h('li', {}, 'Files are never moved or renamed.'))));
    wrap.appendChild(h('h2', { class: 'lb-h2', text: 'Recent Folders' }));
    var box = h('div', {}, K.spinner());
    wrap.appendChild(box);
    wrap.appendChild(h('button', { class: 'k-btn primary lb-choose', type: 'button', onclick: chooseFolder }, K.icon('folder'), 'Choose Another Folder'));

    function remove(f) {
      var mo = K.modal({
        title: 'Remove Root Folder', okText: 'Remove', okClass: 'danger',
        body: h('p', {}, 'Are you sure you want to remove the root folder ', h('code', { text: f.path }), '? Files and folders will not be deleted from disk, and movies already imported from it stay in the library.'),
        onOk: function () {
          mo.busy(true);
          A.call('DELETE', '/rootfolder/' + f.id).then(function (r) {
            mo.busy(false);
            if (!r.ok) { toast('error', msg(r, 'Could not remove this folder.')); return; }
            mo.close(); load();
          });
        }
      });
    }
    function load() {
      A.call('GET', '/libraryimport/folders?mediaType=movie').then(function (r) {
        box.textContent = '';
        var rows = r.ok ? (r.data || []) : [];
        if (!rows.length) { box.appendChild(h('div', { class: 'lb-empty' }, K.icon('folder'), h('p', { text: 'No folders yet. Choose the folder that holds your movies.' }))); return; }
        var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {}, h('th', { text: 'Path' }), h('th', { text: 'Free Space' }), h('th', { text: 'Unmapped Folders' }), h('th', {}))));
        var tb = h('tbody');
        rows.forEach(function (f) {
          tb.appendChild(h('tr', {},
            h('td', { class: 'lb-path' }, h('a', { href: '#/movies/import/' + f.id, text: f.path })),
            h('td', { text: f.accessible === false ? 'Not accessible' : (f.freeSpace > 0 ? size(f.freeSpace) : '—') }),
            h('td', { text: f.unmappedFolders ? String(f.unmappedFolders) : '-' }),
            h('td', { class: 'lb-x' }, h('button', { class: 'lb-ic', type: 'button', title: 'Remove root folder', 'aria-label': 'Remove root folder', onclick: function () { remove(f); } }, K.icon('x')))));
        });
        t.appendChild(tb); box.appendChild(h('div', { class: 'lb-table-wrap' }, t));
      });
    }
    load();
  }

  function importScan(container, rootId) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page lb-imp lb-scan' });
    container.appendChild(wrap);
    wrap.appendChild(h('div', { class: 'lb-crumb' }, h('a', { href: '#/movies', text: 'Movies' }), ' · ', h('a', { href: '#/movies/import', text: 'Import Movies' })));
    var sub = h('p', { class: 'dc-sub', text: 'Reading the folder…' });
    var listEl = h('div', { class: 'lb-imp-list' });
    wrap.appendChild(sub); wrap.appendChild(listEl);

    var items = [], lang = store('importLang') || 'en', defMonitor = true, compact = store('importCompact') === '1';
    var searching = false, stopFlag = false, importing = false;
    if (compact) listEl.classList.add('compact');
    var dismiss = null;

    // ---- the bar at the bottom ----
    var selAll = h('input', { type: 'checkbox', 'aria-label': 'Select all', onchange: function () {
      items.forEach(function (it) { if (it.selected) it.picked = selAll.checked; }); items.forEach(paintRow); bar(); } });
    var selTxt = h('span', { class: 'lb-b-sel' });
    var readyTxt = h('span', { class: 'lb-b-dot ok' }), pendTxt = h('span', { class: 'lb-b-dot warn' });
    var compactCb = h('input', { type: 'checkbox', checked: compact, onchange: function () {
      compact = compactCb.checked; store('importCompact', compact ? '1' : '0'); listEl.classList.toggle('compact', compact); } });
    var monSel = h('select', { class: 'lb-sel', onchange: function () { defMonitor = monSel.value === '1'; } },
      h('option', { value: '1', text: 'Monitored' }), h('option', { value: '0', text: 'Unmonitored' }));
    var langSel = langSelect(lang, setLang);
    var applyBtn = h('button', { class: 'k-btn', type: 'button', text: 'Apply to Selected', onclick: function () {
      items.forEach(function (it) { if (it.picked && it.selected) { it.monitored = defMonitor; paintRow(it); } }); } });
    var metaBtn = h('button', { class: 'k-btn', type: 'button', text: 'Metadata Settings', onclick: metadataSettings });
    var importBtn = h('button', { class: 'k-btn', type: 'button', onclick: doImport });
    var searchBtn = h('button', { class: 'k-btn primary', type: 'button', onclick: function () { if (searching) stopFlag = true; else searchAll(); } });
    var barEl = h('div', { class: 'lb-imp-bar' },
      h('div', { class: 'lb-imp-defaults' }, h('span', { class: 'lb-b-h', text: 'Defaults' }),
        h('label', {}, h('span', { text: 'Monitor' }), monSel), h('label', {}, h('span', { text: 'Metadata Language' }), langSel), applyBtn),
      h('div', { class: 'lb-imp-bottom' },
        h('label', { class: 'lb-b-chk' }, selAll, selTxt), readyTxt, pendTxt,
        h('label', { class: 'lb-b-chk' }, compactCb, h('span', { text: 'Compact rows' })),
        h('span', { class: 'lb-b-fill' }), metaBtn, importBtn, searchBtn));
    wrap.appendChild(barEl);

    function setLang(v) { lang = v; store('importLang', v); langSel.value = v; }
    function counts() {
      var c = { total: items.length, selected: 0, ready: 0, pending: 0 };
      items.forEach(function (it) { if (it.selected) c.ready++; if (it.picked && it.selected) c.selected++; if (it.state === 'pending') c.pending++; });
      return c;
    }
    function bar() {
      var c = counts();
      selTxt.textContent = c.selected + ' of ' + c.total + ' selected';
      selAll.checked = c.ready > 0 && c.selected === c.ready; selAll.disabled = !c.ready || importing;
      readyTxt.textContent = c.ready + ' ready'; pendTxt.textContent = c.pending + ' pending';
      importBtn.textContent = 'Import ' + c.selected + (c.selected === 1 ? ' Movie' : ' Movies'); importBtn.disabled = !c.selected || importing || searching;
      searchBtn.textContent = searching ? 'Stop' : 'Search ' + c.pending + (c.pending === 1 ? ' Folder' : ' Folders');
      searchBtn.disabled = importing || (!searching && !c.pending);
      metaBtn.disabled = searching || importing; applyBtn.disabled = !c.selected;
    }
    function metadataSettings() {
      var s = langSelect(lang, function () {});
      var mo = K.modal({ title: 'Metadata Settings', okText: 'Save',
        body: h('div', {}, K.row('Metadata Source', h('span', { text: 'TMDB' })),
          K.row('Metadata Language', s, { tip: 'The language of the titles and overviews TMDB returns when a folder is looked up.' })),
        onOk: function () { setLang(s.value); mo.close(); } });
    }

    // ---- one row ----
    function tmdbLink(c) { return h('a', { class: 'lb-ic', href: 'https://www.themoviedb.org/movie/' + c.tmdbId, target: '_blank', rel: 'noopener noreferrer', title: 'Open on TMDB', 'aria-label': 'Open on TMDB' }, K.icon('external')); }
    function paintRow(it) {
      var row = h('div', { class: 'lb-imp-row' + (it.selected ? '' : ' attn') + (it.state === 'loading' ? ' loading' : '') });
      var cb = h('input', { type: 'checkbox', 'aria-label': 'Select row', checked: !!(it.picked && it.selected), disabled: !it.selected || importing,
        onchange: function () { it.picked = cb.checked; bar(); } });
      row.appendChild(h('label', { class: 'lb-imp-sel' }, cb));
      var main = h('div', { class: 'lb-imp-main' }), side = h('div', { class: 'lb-imp-side' });
      if (it.editing || it.state === 'nomatch') {
        main.appendChild(searchBox(it));
        if (it.state === 'nomatch' && !it.editing) main.appendChild(h('div', { class: 'lb-rowerr', text: it.error || 'No match found. Search for the movie.' }));
        main.appendChild(h('div', { class: 'p', text: it.path }));
      } else if (it.selected) {
        var c = it.selected;
        main.appendChild(h('div', { class: 't' },
          c.posterPath ? h('img', { class: 'lb-mini', src: poster(c.posterPath, 'w300'), alt: '' }) : null,
          h('b', { text: c.title }), c.year ? h('span', { class: 'y', text: ' (' + c.year + ')' }) : null,
          h('button', { class: 'lb-ic', type: 'button', title: 'Search for another match', 'aria-label': 'Search for another match', onclick: function () { it.editing = true; paintRow(it); } }, K.icon('search')),
          tmdbLink(c), c.inLibrary ? h('span', { class: 'lb-pill', text: 'requested or in library' }) : null));
        main.appendChild(h('div', { class: 'p', text: it.name }));
        var mon = h('select', { class: 'lb-sel', onchange: function () { it.monitored = mon.value === '1'; } },
          h('option', { value: '1', text: 'Monitored' }), h('option', { value: '0', text: 'Unmonitored' }));
        mon.value = it.monitored ? '1' : '0';
        main.appendChild(h('div', { class: 'lb-imp-opts' }, h('label', {}, h('span', { text: 'Monitor' }), mon)));
      } else {
        main.appendChild(h('div', { class: 't' }, h('b', { text: it.name })));
        main.appendChild(h('div', { class: 'p', text: it.path }));
        if (it.state === 'loading') main.appendChild(h('div', { class: 'p' }, K.spinner(), ' Looking up…'));
      }
      if (it.error && it.state !== 'nomatch') main.appendChild(h('div', { class: 'lb-rowerr', text: it.error }));
      if (it.scanned) side.appendChild(h('div', { class: 'lb-imp-q' }, h('div', { text: it.quality }), h('div', { class: 'dc-sub', text: (it.size ? size(it.size) : '0 B') + ' · ' + it.fileCount + (it.fileCount === 1 ? ' file' : ' files') })));
      if (it.state === 'pending' && !it.editing) side.appendChild(h('button', { class: 'k-btn', type: 'button', text: 'Find Movie', disabled: importing, onclick: function () { findOne(it); } }));
      row.appendChild(main); row.appendChild(side);
      if (it.el && it.el.parentNode) it.el.parentNode.replaceChild(row, it.el); else listEl.appendChild(row);
      it.el = row;
    }
    // Search-as-you-type for a row, like Sonarr's: results in a list below the box; picking one makes it the match.
    function searchBox(it) {
      var input = h('input', { type: 'search', class: 'lb-lookup', placeholder: 'Search for movies…', value: it.searchText || it.name, 'aria-label': 'Search for movies' });
      var drop = h('div', { class: 'lb-drop', hidden: true });
      var seq = 0;
      function show(list) {
        drop.textContent = ''; drop.hidden = false;
        if (!list.length) { drop.appendChild(h('div', { class: 'lb-drop-none', text: 'No results.' })); return; }
        list.forEach(function (c) {
          drop.appendChild(h('div', { class: 'lb-drop-item' },
            h('button', { type: 'button', class: 'lb-drop-pick', onclick: function () { choose(c); } },
              h('span', { text: c.title }), c.year ? h('span', { class: 'y', text: ' (' + c.year + ')' }) : null,
              c.inLibrary ? h('span', { class: 'lb-pill', text: 'in library' }) : null), tmdbLink(c)));
        });
      }
      function choose(c) { it.selected = c; it.picked = true; it.editing = false; it.state = 'ready'; it.error = ''; paintRow(it); bar(); }
      function run() {
        var q = input.value.trim(); if (q.length < 2) { drop.hidden = true; return; }
        it.searchText = q; var mine = ++seq;
        A.call('GET', '/libraryimport/lookup?term=' + encodeURIComponent(q) + '&language=' + encodeURIComponent(lang)).then(function (r) {
          if (mine !== seq) return;
          if (!r.ok) { toast('error', msg(r, 'The search failed.')); return; }
          it.candidates = r.data || []; show(it.candidates);
        });
      }
      var deb = K.debounce(run, 400);
      input.addEventListener('input', deb);
      input.addEventListener('keydown', function (e) {
        if (e.key === 'Enter') { e.preventDefault(); run(); }
        if (e.key === 'Escape') { drop.hidden = true; if (it.selected) { it.editing = false; paintRow(it); } }
      });
      var box = h('div', { class: 'lb-sbox' }, K.icon('search'), input, it.selected ? null : K.icon('warn', 'lb-warn'), drop);
      if (it.candidates && it.candidates.length && it.editing) setTimeout(function () { show(it.candidates); }, 0);
      setTimeout(function () { if (it.editing) input.focus(); }, 0);
      return box;
    }

    // ---- looking up ----
    function findOne(it) {
      it.state = 'loading'; it.error = ''; paintRow(it); bar();
      return A.call('GET', '/libraryimport/folders/' + rootId + '/lookup?name=' + encodeURIComponent(it.name) + '&language=' + encodeURIComponent(lang)).then(function (r) {
        if (!r.ok) { it.state = 'pending'; it.error = msg(r, 'The lookup failed.'); paintRow(it); bar(); return; }
        var d = r.data;
        it.candidates = d.candidates || []; it.quality = d.quality; it.size = d.size; it.fileCount = d.fileCount; it.scanned = true;
        it.selected = d.selected || null; it.picked = !!it.selected; it.state = it.selected ? 'ready' : 'nomatch';
        it.editing = false; it.error = it.selected ? '' : (it.candidates.length ? 'No exact match. Pick one or search.' : 'No match found. Search for the movie.');
        paintRow(it); bar();
      });
    }
    function searchAll() {
      var queue = items.filter(function (it) { return it.state === 'pending'; });
      if (!queue.length) return;
      searching = true; stopFlag = false; bar();
      var total = queue.length, next = 0, active = 0, done = 0;
      function pump() {
        while (active < 4 && next < queue.length && !stopFlag) {
          var it = queue[next++]; active++;
          findOne(it).then(function () { active--; done++; pump(); });
        }
        if (active === 0 && (next >= queue.length || stopFlag)) {
          searching = false; bar();
          toast('info', (stopFlag ? 'Stopped after ' : 'Searched ') + done + ' of ' + total + (total === 1 ? ' folder.' : ' folders.'));
        }
      }
      pump();
    }

    // ---- importing ----
    function doImport() {
      var sel = items.filter(function (it) { return it.picked && it.selected; });
      if (!sel.length) return;
      importing = true; bar(); items.forEach(paintRow);
      var okN = 0, failed = 0, i = 0;
      function finish() {
        importing = false;
        if (okN) toast('success', 'Imported ' + okN + (okN === 1 ? ' movie.' : ' movies.'));
        if (failed) toast('error', failed + (failed === 1 ? ' folder was not imported; the reason is shown under it.' : ' folders were not imported; the reasons are shown under them.'));
        items.forEach(paintRow); bar(); empty();
      }
      function chunk() {
        if (i >= sel.length) { finish(); return; }
        var part = sel.slice(i, i + 100); i += 100;
        A.call('POST', '/libraryimport/movies', part.map(function (it) { return { path: it.path, tmdbId: it.selected.tmdbId, monitored: it.monitored }; })).then(function (r) {
          if (!r.ok) { part.forEach(function (it) { it.error = msg(r, 'Import failed.'); it.picked = false; failed++; }); chunk(); return; }
          var res = Array.isArray(r.data) ? r.data : (r.data.results || []);
          part.forEach(function (it, k) {
            var x = res[k] || {};
            if (x.status === 201) { okN++; it.gone = true; if (it.el && it.el.parentNode) it.el.parentNode.removeChild(it.el); }
            else { failed++; it.error = x.error || 'Could not be imported.'; it.picked = false; }
          });
          items = items.filter(function (it) { return !it.gone; });
          chunk();
        });
      }
      chunk();
    }
    function empty() {
      if (items.length) return;
      listEl.appendChild(h('div', { class: 'lb-empty' }, K.icon('folder'), h('p', {}, 'Nothing left to import in this folder. '), h('a', { href: '#/movies', text: 'Go to Movies' })));
      sub.textContent = '';
    }

    A.call('GET', '/libraryimport/folders/' + rootId + '/movies?lookup=false').then(function (r) {
      if (!r.ok) { sub.textContent = msg(r, 'Could not read this folder.'); barEl.hidden = true; return; }
      items = (r.data.results || []).map(function (x) {
        return { name: x.folderName, path: x.path, parsed: x.parsed, state: 'pending', candidates: [], selected: null, picked: false, monitored: true };
      });
      sub.textContent = items.length ? 'Find the movie for each folder, tick the ones to import, then press Import. Files are never moved or renamed.' : '';
      items.forEach(paintRow); bar(); empty();
    });
  }

  window.Library = { movies: movies, movie: movie, importFolders: importFolders, importScan: importScan };
})();
