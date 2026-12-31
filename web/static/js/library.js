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
  function importFolders(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Import Movies' }));
    wrap.appendChild(h('p', { class: 'dc-sub', text: 'Point Castrarium at a folder that holds your organized movies, then pick it to scan and import. Files are never moved or renamed.' }));
    var list = h('div', { class: 'lb-folders' }, K.spinner());
    wrap.appendChild(list);
    A.call('GET', '/libraryimport/folders?mediaType=movie').then(function (r) {
      list.textContent = '';
      var rows = r.ok ? (r.data || []) : [];
      if (!rows.length) {
        list.appendChild(K.alert('info', h('span', {}, 'No movie folders yet. Add one under ', h('a', { href: '#/settings/folders', text: 'Settings > Folders' }), '.')));
        return;
      }
      rows.forEach(function (f) {
        list.appendChild(h('a', { class: 'lb-folder', href: '#/movies/import/' + f.id },
          K.icon('folder'),
          h('div', {}, h('div', { class: 'p', text: f.path }),
            h('div', { class: 'dc-sub', text: (f.unmappedFolders ? f.unmappedFolders + ' folders to import' : 'Nothing to import') + (f.freeSpace ? ' · ' + size(f.freeSpace) + ' free' : '') })),
          K.icon('right')));
      });
    });
  }

  function importScan(container, rootId) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Import Movies' }));
    var sub = h('p', { class: 'dc-sub', text: 'Scanning folders and matching them on TMDB…' });
    wrap.appendChild(sub);
    var tbl = h('div', { class: 'lb-table-wrap' });
    var foot = h('div', { class: 'lb-importfoot' });
    wrap.appendChild(tbl); wrap.appendChild(foot);
    var items = [], pageNo = 1, pages = 1, picked = {};

    function paint() {
      tbl.textContent = '';
      if (!items.length) { sub.textContent = 'Nothing to import in this folder.'; foot.textContent = ''; return; }
      sub.textContent = 'Check the match for each folder, tick the ones to import, then press Import.';
      var all = h('input', { type: 'checkbox', onchange: function () { items.forEach(function (it, i) { if (it.selected) picked[i] = all.checked; }); paint(); } });
      var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {}, h('th', {}, all), h('th', { text: 'Folder' }), h('th', { text: 'Movie' }), h('th', { text: 'Quality' }), h('th', { text: 'Size' }))));
      var tb = h('tbody');
      items.forEach(function (it, i) {
        var sel = h('select', { class: 'lb-match', onchange: function () { it.selected = it.candidates.filter(function (c) { return String(c.tmdbId) === sel.value; })[0] || null; if (!it.selected) picked[i] = false; paint(); } },
          h('option', { value: '', text: it.candidates.length ? 'Select a match…' : 'No match found' }));
        it.candidates.forEach(function (c) {
          var o = h('option', { value: String(c.tmdbId), text: c.title + (c.year ? ' (' + c.year + ')' : '') + ' · tmdb ' + c.tmdbId + (c.inLibrary ? ' · requested or in library' : '') });
          if (it.selected && it.selected.tmdbId === c.tmdbId) o.selected = true;
          sel.appendChild(o);
        });
        var cb = h('input', { type: 'checkbox', disabled: !it.selected, checked: !!(picked[i] && it.selected), onchange: function () { picked[i] = cb.checked; } });
        var term = h('input', { type: 'search', class: 'lb-lookup', placeholder: 'Search TMDB: title, year, tt… or tmdb:123', value: it.searchText || '' });
        function runLookup() {
          var q = term.value.trim(); if (!q) return;
          it.searchText = q; term.disabled = true;
          A.call('GET', '/libraryimport/lookup?term=' + encodeURIComponent(q)).then(function (r) {
            if (!r.ok) { term.disabled = false; toast('error', msg(r, 'The search failed.')); return; }
            it.candidates = r.data || []; it.selected = it.candidates[0] || null; it.error = it.candidates.length ? '' : 'Nothing found for "' + q + '".';
            picked[i] = !!it.selected; paint();
          });
        }
        term.addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); runLookup(); } });
        tb.appendChild(h('tr', {}, h('td', {}, cb), h('td', { class: 'lb-path', text: it.folderName }),
          h('td', {}, it.selected ? h('img', { class: 'lb-mini', src: poster(it.selected.posterPath, 'w300'), alt: '' }) : null, sel, h('div', { class: 'lb-lookuprow' }, term, h('button', { class: 'k-btn', type: 'button', onclick: runLookup }, K.icon('search'), 'Search')), it.error ? h('div', { class: 'lb-rowerr', text: it.error }) : null),
          h('td', { text: it.quality || '' }), h('td', { text: it.size ? size(it.size) : '' })));
      });
      t.appendChild(tb); tbl.appendChild(t);
      foot.textContent = '';
      var count = Object.keys(picked).filter(function (k) { return picked[k] && items[k] && items[k].selected; }).length;
      foot.appendChild(h('button', { class: 'k-btn primary', type: 'button', disabled: !count, text: 'Import ' + count + (count === 1 ? ' movie' : ' movies'), onclick: doImport }));
      if (pageNo < pages) foot.appendChild(h('button', { class: 'k-btn', type: 'button', text: 'Next folders', onclick: function () { load(pageNo + 1); } }));
    }

    function doImport() {
      var idx = [];
      var chosen = items.map(function (it, i) { if (picked[i] && it.selected) { idx.push(i); return { path: it.path, tmdbId: it.selected.tmdbId, monitored: true }; } return null; }).filter(Boolean);
      A.call('POST', '/libraryimport/movies', chosen).then(function (r) {
        if (!r.ok) { toast('error', msg(r, 'Import failed.')); return; }
        var res = Array.isArray(r.data) ? r.data : (r.data.results || []);
        var okN = 0, failed = 0;
        res.forEach(function (x, k) {
          if (x.status === 201) { okN++; if (items[idx[k]]) items[idx[k]].done = true; }
          else { failed++; var it = items[idx[k]]; if (it) { it.error = x.error || 'Could not be imported.'; picked[idx[k]] = false; } }
        });
        if (okN) toast('success', 'Imported ' + okN + (okN === 1 ? ' movie.' : ' movies.'));
        if (failed) toast('error', failed + (failed === 1 ? ' folder was not imported; the reason is shown under it.' : ' folders were not imported; the reasons are shown under them.'));
        if (!failed) { picked = {}; load(1); return; }
        // Keep the failed rows on screen with their reasons; the imported ones leave the list on the next load.
        items = items.filter(function (it) { return !it.done; }); picked = {}; paint();
      });
    }

    function load(p) {
      sub.textContent = 'Scanning folders and matching them on TMDB…';
      A.call('GET', '/libraryimport/folders/' + rootId + '/movies?page=' + p + '&pageSize=25').then(function (r) {
        if (!r.ok) { sub.textContent = msg(r, 'Could not scan this folder.'); return; }
        pageNo = p; pages = (r.data.pageInfo && r.data.pageInfo.pages) || 1;
        items = r.data.results || [];
        items.forEach(function (it, i) { if (it.selected) picked[i] = true; });
        paint();
      });
    }
    load(1);
  }

  window.Library = { movies: movies, movie: movie, importFolders: importFolders, importScan: importScan };
})();
