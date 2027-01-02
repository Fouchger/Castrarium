// Wanted: one page for movies and series (issue #428). Tabs Missing and Cutoff Unmet, a Movies / Series / All type filter, Options
// (page size and columns), Filter (monitored, exclude specials), selection with Unmonitor Selected and a pager. Interactive Search
// opens from each row, and Search Selected and Search All start the automatic search (issue #136). It follows the Wanted pages of
// Radarr and Sonarr. Written for Castrarium.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function can() { var me = window.App && window.App.me; return !!me && window.Users.hasAny(me, [2]); }
  function ep(r) { return r.season + 'x' + (r.episode < 10 ? '0' : '') + r.episode; }

  var TYPES = [['', 'All'], ['movie', 'Movies'], ['tv', 'Series']];
  var MONITORED = [['monitored', 'Monitored'], ['unmonitored', 'Unmonitored'], ['all', 'All']];
  function link(r) {
    return h('a', { href: r.kind === 'movie' ? '#/movies/' + r.id : '#/series/' + r.seriesId, text: r.title });
  }
  var COLS = [
    { id: 'title', label: 'Title', cell: link },
    { id: 'year', label: 'Year', only: 'movie', cell: function (r) { return r.year ? String(r.year) : '—'; } },
    { id: 'episode', label: 'Episode', only: 'tv', cell: function (r) { return ep(r); } },
    { id: 'eptitle', label: 'Episode Title', only: 'tv', cell: function (r) { return r.episodeTitle || 'TBA'; } },
    { id: 'air', label: 'Air Date', only: 'tv', cell: function (r) { return r.airDate ? new Date(r.airDate + 'T00:00:00').toLocaleDateString() : 'TBA'; } },
    { id: 'quality', label: 'Quality', tab: 'cutoff', cell: function (r) { return r.quality || '—'; } },
    { id: 'cutoff', label: 'Cutoff', tab: 'cutoff', cell: function (r) { return r.cutoff || '—'; } },
    { id: 'status', label: 'Status', cell: function (r, tab) {
      var text = !r.monitored ? 'Unmonitored' : tab === 'cutoff' ? 'Cutoff Unmet' : 'Missing';
      return h('span', { class: 'lb-pill ' + (!r.monitored ? 'off' : 'bad'), text: text });
    } }
  ];

  function loadOpts() {
    var o = { pageSize: 20, cols: {}, monitored: 'monitored', noSpecials: false };
    try { var s = JSON.parse(localStorage.getItem('castrarium.wanted') || '{}'); if (s.pageSize) o.pageSize = s.pageSize; o.cols = s.cols || {}; if (s.monitored) o.monitored = s.monitored; o.noSpecials = !!s.noSpecials; } catch (e) { /* defaults */ }
    COLS.forEach(function (c) { if (o.cols[c.id] === undefined) o.cols[c.id] = true; });
    return o;
  }
  function saveOpts(o) { try { localStorage.setItem('castrarium.wanted', JSON.stringify(o)); } catch (e) { /* private mode */ } }

  function list(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page ac-page' }), bar = h('div', { class: 'ac-bar' }), tabs = h('div', { class: 'ac-bar' }), body = h('div', {});
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Wanted' }));
    wrap.appendChild(tabs); wrap.appendChild(bar); wrap.appendChild(body);
    container.appendChild(wrap);
    var o = loadOpts(), tab = 'missing', type = '', page = 1, sel = {}, rows = [], total = 0, sort = 'title', dir = 'asc';
    function alive() { return document.body.contains(wrap); }

    function paintTabs() {
      tabs.textContent = '';
      [['missing', 'Missing'], ['cutoff', 'Cutoff Unmet']].forEach(function (t) {
        var b = h('button', { type: 'button', class: 'k-btn' + (tab === t[0] ? ' primary' : ''), text: t[1] });
        b.addEventListener('click', function () { tab = t[0]; page = 1; sel = {}; paintTabs(); load(); });
        tabs.appendChild(b);
      });
    }
    function cols() { return COLS.filter(function (c) { return o.cols[c.id] && (!c.only || !type || c.only === type) && (!c.tab || c.tab === tab); }); }

    function paintBar() {
      bar.textContent = '';
      var un = h('button', { type: 'button', class: 'k-btn', text: 'Unmonitor Selected', title: 'Stop monitoring the selected movies and episodes' });
      un.disabled = !can() || !Object.keys(sel).length;
      un.addEventListener('click', function () {
        var movieIds = [], episodeIds = [];
        Object.keys(sel).forEach(function (k) { var p = k.split(':'); (p[0] === 'movie' ? movieIds : episodeIds).push(+p[1]); });
        un.disabled = true;
        A.call('POST', '/wanted/unmonitor', { movieIds: movieIds, episodeIds: episodeIds }).then(function (r) {
          if (!r.ok) { toast('error', msg(r, 'Could not unmonitor.')); return; }
          toast('success', 'Unmonitored.'); sel = {}; load();
        });
      });
      function canSearch() { var me = window.App && window.App.me; return !!me && window.Users.hasAny(me, [536870912]); }
      function startSearch(body, what) {
        A.call('POST', '/autosearch', body).then(function (r) {
          if (!r.ok) { toast('error', msg(r, 'Could not start the search.')); return; }
          toast('success', 'Searching ' + what + '. What was grabbed is in the log of Settings > Automatic Search.');
        });
      }
      var ss = h('button', { type: 'button', class: 'k-btn', text: 'Search Selected', title: 'Search the indexers for the selected movies and episodes and grab the best release of each' });
      ss.disabled = !canSearch() || !Object.keys(sel).length;
      ss.addEventListener('click', function () {
        var movieIds = [], episodeIds = [];
        Object.keys(sel).forEach(function (k) { var p = k.split(':'); (p[0] === 'movie' ? movieIds : episodeIds).push(+p[1]); });
        startSearch({ movieIds: movieIds, episodeIds: episodeIds }, 'for the selected items');
      });
      var sa = h('button', { type: 'button', class: 'k-btn', text: 'Search All', title: 'Search for every monitored movie and episode that is missing' });
      sa.disabled = !canSearch() || tab !== 'missing';
      sa.addEventListener('click', function () {
        if (!window.confirm('Search for every missing item' + (type === 'movie' ? ' (movies)' : type === 'tv' ? ' (series)' : '') + '? Each one asks every indexer.')) return;
        startSearch({ allMovies: type !== 'tv', allSeries: type !== 'movie' }, 'for everything missing');
      });
      var typeSel = h('select', { class: 'k-select', title: 'Show' }, TYPES.map(function (t) { return h('option', { value: t[0], text: t[1] }); }));
      typeSel.value = type; typeSel.addEventListener('change', function () { type = typeSel.value; page = 1; sel = {}; load(); });
      var monSel = h('select', { class: 'k-select', title: 'Filter' }, MONITORED.map(function (t) { return h('option', { value: t[0], text: t[1] }); }));
      monSel.value = o.monitored; monSel.addEventListener('change', function () { o.monitored = monSel.value; saveOpts(o); page = 1; sel = {}; load(); });
      var spec = h('input', { type: 'checkbox' }); spec.checked = o.noSpecials;
      spec.addEventListener('change', function () { o.noSpecials = spec.checked; saveOpts(o); page = 1; sel = {}; load(); });
      var opts = h('button', { type: 'button', class: 'k-btn', text: 'Options' });
      opts.addEventListener('click', optionsDialog);
      bar.appendChild(ss); bar.appendChild(sa); bar.appendChild(un); bar.appendChild(typeSel); bar.appendChild(monSel);
      bar.appendChild(h('label', { class: 'ac-opt' }, spec, ' Exclude Specials')); bar.appendChild(opts);
    }
    function optionsDialog() {
      var size = h('select', { class: 'k-select' }, [10, 20, 50, 100].map(function (n) { return h('option', { value: n, text: String(n) }); }));
      size.value = String(o.pageSize);
      var boxes = COLS.filter(function (c) { return c.id !== 'title' && c.id !== 'status'; }).map(function (c) {
        var cb = h('input', { type: 'checkbox' }); cb.checked = !!o.cols[c.id];
        return { c: c, cb: cb, el: h('label', { class: 'ac-opt' }, cb, ' ' + c.label) };
      });
      var m = K.modal({ title: 'Table Options', okText: 'Save', body: h('div', {}, K.row('Page Size', size), h('div', { class: 'dc-sub', text: 'Columns' }), h('div', {}, boxes.map(function (b) { return b.el; }))) });
      m.onOk = function () { o.pageSize = +size.value; boxes.forEach(function (b) { o.cols[b.c.id] = b.cb.checked; }); saveOpts(o); m.close(); page = 1; load(); };
    }

    function search(r) {
      if (!window.ISearch) return;
      if (r.kind === 'movie') window.ISearch.open({ kind: 'movie', title: r.title, year: r.year, tmdbId: r.tmdbId, imdbId: r.imdbId });
      else window.ISearch.open({ kind: 'tv', title: r.title, tvdbId: r.tvdbId, tmdbId: r.tmdbId, season: r.season, episode: r.episode });
    }
    function sortHead(c) {
      var key = { title: 'title', year: 'year', air: 'date' }[c.id];
      if (!key) return h('th', { text: c.label });
      var th = h('th', { class: 'ac-click', title: 'Sort', text: c.label + (sort === key ? (dir === 'asc' ? ' ▲' : ' ▼') : '') });
      th.addEventListener('click', function () { if (sort === key) dir = dir === 'asc' ? 'desc' : 'asc'; else { sort = key; dir = 'asc'; } page = 1; load(); });
      return th;
    }

    function draw() {
      paintBar();
      body.textContent = '';
      var shown = cols();
      var all = h('input', { type: 'checkbox', title: 'Select all' });
      var head = h('tr', {}, h('th', {}, all), shown.map(sortHead), h('th', { text: '' }));
      var tb = h('tbody', {});
      if (!rows.length) tb.appendChild(h('tr', {}, h('td', { colspan: shown.length + 2, class: 'ac-empty', text: tab === 'missing' ? 'No missing items.' : 'All files meet their quality cutoff.' })));
      var boxes = rows.map(function (r) {
        var cb = h('input', { type: 'checkbox' }); cb.checked = !!sel[r.key];
        cb.addEventListener('change', function () { if (cb.checked) sel[r.key] = true; else delete sel[r.key]; paintBar(); });
        var act = window.ISearch ? h('button', { type: 'button', class: 'k-btn', title: 'Interactive Search', 'aria-label': 'Interactive Search ' + r.title, text: 'Search' }) : null;
        if (act) act.addEventListener('click', function () { search(r); });
        tb.appendChild(h('tr', {}, h('td', {}, cb), shown.map(function (c) { return h('td', {}, c.cell(r, tab)); }), h('td', {}, act)));
        return cb;
      });
      all.addEventListener('change', function () { boxes.forEach(function (cb, i) { cb.checked = all.checked; if (all.checked) sel[rows[i].key] = true; else delete sel[rows[i].key]; }); paintBar(); });
      body.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, head), tb));
      var pages = Math.max(1, Math.ceil(total / o.pageSize));
      var prev = h('button', { type: 'button', class: 'k-btn', text: 'Previous' }), next = h('button', { type: 'button', class: 'k-btn', text: 'Next' });
      prev.disabled = page <= 1; next.disabled = page >= pages;
      prev.addEventListener('click', function () { page--; load(); }); next.addEventListener('click', function () { page++; load(); });
      body.appendChild(h('div', { class: 'ac-pager' }, prev, h('span', { text: ' Page ' + page + ' of ' + pages + ' (' + total + ') ' }), next));
    }
    function load() {
      var q = ['tab=' + tab, 'page=' + page, 'pageSize=' + o.pageSize, 'sort=' + sort, 'dir=' + dir, 'monitored=' + o.monitored];
      if (type) q.push('type=' + type);
      if (o.noSpecials) q.push('excludeSpecials=1');
      A.call('GET', '/wanted?' + q.join('&')).then(function (r) {
        if (!alive()) return;
        if (!r.ok) { body.textContent = ''; body.appendChild(K.alert('error', msg(r, 'Could not read the list.'))); return; }
        rows = r.data.items || []; total = r.data.total || 0; draw();
      });
    }
    paintTabs(); paintBar(); load();
  }

  window.Wanted = { list: list };
})();
