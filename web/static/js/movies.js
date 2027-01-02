// The Movies list, built like the Series list (series.js): Posters, Table and Overview views; Options, Sort, Filter (with Custom
// Filters) and Select Movies; an A-Z jump bar. Layout and menus follow Radarr, in Castrarium's theme. Library only: nothing
// here downloads or searches indexers. The quality profile column, option and sort use the profile of each movie (Settings > Quality Profiles).
// A movie's own page is in library.js.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI, L = window.Library.kit, CF = window.CustomFilters;
  var poster = L.poster, size = L.size, toast = L.toast, msg = L.msg, can = L.can, tbtn = L.tbtn, sep = L.sep, menuButton = L.menuButton;
  var KEY = 'castrarium.moviesList';

  var VIEWS = [['table', 'Table'], ['posters', 'Posters'], ['overview', 'Overview']];
  var POSTER_SIZES = [['small', 'Small'], ['medium', 'Medium'], ['large', 'Large']];
  var SORTS = [['status', 'Monitored/Status'], ['title', 'Title'], ['studio', 'Studio'], ['added', 'Added'], ['year', 'Year'], ['cinema', 'In Cinemas'],
    ['digital', 'Digital Release'], ['physical', 'Physical Release'], ['release', 'Release Date'], ['rating', 'TMDb Rating'], ['popularity', 'Popularity'],
    ['profile', 'Quality Profile'], ['path', 'Path'], ['size', 'Size on Disk'], ['tags', 'Tags'], ['cert', 'Certification'], ['original', 'Original Title'], ['language', 'Original Language']];
  // Radarr's filters. Wanted is a monitored movie without a file, Missing any movie without one. "Cutoff Unmet" needs the
  // quality profiles of the movies and comes with them.
  var FILTERS = [['all', 'All'], ['monitored', 'Monitored Only'], ['unmonitored', 'Unmonitored Only'], ['missing', 'Missing'], ['wanted', 'Wanted'],
    ['downloaded', 'Downloaded'], ['requested', 'Requested']];
  var COLUMNS = [
    ['studio', 'Studio', true], ['profile', 'Quality Profile', true], ['quality', 'Quality', true], ['status', 'Status', true],
    ['year', 'Year', false], ['runtime', 'Runtime', false], ['cert', 'Certification', false], ['language', 'Original Language', false], ['original', 'Original Title', false],
    ['added', 'Added', false], ['cinema', 'In Cinemas', false], ['digital', 'Digital Release', false], ['physical', 'Physical Release', false],
    ['rating', 'TMDb Rating', false], ['popularity', 'Popularity', false], ['genres', 'Genres', false], ['collection', 'Collection', false],
    ['size', 'Size on Disk', false], ['path', 'Path', false], ['tags', 'Tags', false], ['monitored', 'Monitored', false]];

  // Dates follow the locale the signed-in person chose (the same one the title pages use), not a fixed one.
  function dateText(d) {
    if (!d) return '';
    var dt = new Date(d + 'T00:00:00'), loc = (window.App && window.App.me && window.App.me.effectiveLocale) || 'en', o = { day: 'numeric', month: 'short', year: 'numeric' };
    try { return dt.toLocaleDateString(loc, o); } catch (e) { return dt.toLocaleDateString('en', o); }
  }
  function langName(code) { var f = L.LANGS.filter(function (l) { return l[0] === code; })[0]; return f ? f[1] : (code || '').toUpperCase(); }
  function statusOf(m) {
    if (m.hasFile) return { cls: 'ok', text: m.quality || 'Downloaded' };
    if (m.status === 'requested' || (m.requested && m.requested.count)) return { cls: 'info', text: 'Requested' };
    if (!m.monitored) return { cls: 'off', text: 'Unmonitored' };
    return { cls: 'bad', text: 'Missing' };
  }
  function statusName(m) { return m.hasFile ? 'Downloaded' : !m.monitored ? 'Unmonitored' : m.status === 'requested' ? 'Requested' : 'Missing'; }
  // A leading article does not count: "The Matrix" sorts under M.
  function sortKey(t) { return String(t || '').toLowerCase().replace(/^(the|an|a) (?=.)/, ''); }
  function earliest(m) {
    var d = [m.releaseDate, m.digitalRelease, m.physicalRelease].filter(Boolean).sort();
    return d[0] || null;
  }

  // Custom Filters: what a condition can test
  var PROPS = [
    { k: 'monitored', l: 'Monitored', t: 'enum', ops: CF.IS, opts: [['true', 'Yes'], ['false', 'No']], get: function (m) { return String(!!m.monitored); } },
    { k: 'status', l: 'Status', t: 'enum', ops: CF.IS, opts: [['downloaded', 'Downloaded'], ['requested', 'Requested'], ['missing', 'Missing']], get: function (m) { return m.status; } },
    { k: 'title', l: 'Title', t: 'text', ops: CF.TEXT, get: function (m) { return m.title; } },
    { k: 'original', l: 'Original Title', t: 'text', ops: CF.TEXT, get: function (m) { return m.originalTitle; } },
    { k: 'studio', l: 'Studio', t: 'text', ops: CF.TEXT, get: function (m) { return m.studio; } },
    { k: 'language', l: 'Original Language', t: 'text', ops: CF.TEXT, get: function (m) { return langName(m.originalLanguage); } },
    { k: 'cert', l: 'Certification', t: 'text', ops: CF.TEXT, get: function (m) { return m.certification; } },
    { k: 'path', l: 'Path', t: 'text', ops: CF.TEXT, get: function (m) { return m.path; } },
    { k: 'genres', l: 'Genres', t: 'list', ops: CF.LIST, get: function (m) { return m.genres || []; } },
    { k: 'tags', l: 'Tags', t: 'list', ops: CF.LIST, get: function (m) { return m.tags || []; } },
    { k: 'collection', l: 'Collection', t: 'text', ops: CF.TEXT, get: function (m) { return m.collection ? m.collection.name : ''; } },
    { k: 'year', l: 'Year', t: 'num', ops: CF.NUM, get: function (m) { return m.year; } },
    { k: 'rating', l: 'TMDb Rating (out of 10)', t: 'num', ops: CF.NUM, get: function (m) { return m.rating; } },
    { k: 'runtime', l: 'Runtime (minutes)', t: 'num', ops: CF.NUM, get: function (m) { return m.runtime; } },
    { k: 'size', l: 'Size on Disk (GB)', t: 'num', ops: CF.NUM, get: function (m) { return (m.sizeOnDisk || 0) / 1073741824; } },
    { k: 'added', l: 'Added (days ago)', t: 'num', ops: CF.NUM, get: function (m) { return m.addedAt ? (Date.now() - new Date(m.addedAt).getTime()) / 86400000 : null; } }
  ];

  // ---- settings kept in the browser ----
  function load() {
    var s = {}; try { s = JSON.parse(localStorage.getItem(KEY) || '{}'); } catch (e) { /* ignore */ }
    var cols = {}; COLUMNS.forEach(function (c) { cols[c[0]] = s.cols && c[0] in s.cols ? !!s.cols[c[0]] : c[2]; });
    var order = Array.isArray(s.order) ? s.order.filter(function (k) { return COLUMNS.some(function (c) { return c[0] === k; }); }) : [];
    COLUMNS.forEach(function (c) { if (order.indexOf(c[0]) < 0) order.push(c[0]); });
    var custom = Array.isArray(s.custom) ? s.custom.filter(function (f) { return f && f.id && f.label; }) : [];
    var o = s.opts || {};
    return {
      view: VIEWS.some(function (v) { return v[0] === s.view; }) ? s.view : 'posters',
      sort: SORTS.some(function (v) { return v[0] === s.sort; }) ? s.sort : 'title', dir: s.dir === 'desc' ? 'desc' : 'asc',
      filter: FILTERS.some(function (v) { return v[0] === s.filter; }) || (/^c:/.test(s.filter || '') && custom.some(function (f) { return 'c:' + f.id === s.filter; })) ? s.filter : 'all',
      cols: cols, order: order, custom: custom,
      opts: { size: POSTER_SIZES.some(function (v) { return v[0] === o.size; }) ? o.size : 'large', progress: o.progress !== false, title: !!o.title, monitored: o.monitored !== false,
        cinema: !!o.cinema, digital: !!o.digital, physical: !!o.physical, rating: !!o.rating, profile: o.profile !== false, tags: !!o.tags }
    };
  }
  function save(st) { try { localStorage.setItem(KEY, JSON.stringify(st)); } catch (e) { /* private mode */ } }

  function sortValue(key, m) {
    switch (key) {
      case 'status': return (m.monitored ? 2 : 0) + (m.hasFile ? 1 : 0);
      case 'title': return sortKey(m.title);
      case 'studio': return (m.studio || '').toLowerCase() || null;
      case 'added': return m.addedAt; case 'year': return m.year;
      case 'cinema': return m.releaseDate; case 'digital': return m.digitalRelease; case 'physical': return m.physicalRelease; case 'release': return earliest(m);
      case 'rating': return m.rating; case 'popularity': return m.popularity;
      case 'path': return (m.path || '').toLowerCase() || null; case 'size': return m.sizeOnDisk;
      case 'tags': return (m.tags || []).join(',') || null;
      case 'cert': return (m.certification || '').toLowerCase() || null; case 'original': return (m.originalTitle || '').toLowerCase() || null;
      case 'language': return (m.originalLanguage || '').toLowerCase() || null;
      case 'runtime': return m.runtime; case 'genres': return (m.genres || []).join(',').toLowerCase() || null;
      case 'collection': return m.collection ? m.collection.name.toLowerCase() : null; case 'monitored': return m.monitored ? 1 : 0;
      case 'profile': return (m.qualityProfileName || '').toLowerCase() || null;
      case 'quality': return (m.quality || '').toLowerCase() || null; case 'popularityCol': return m.popularity;
    }
    return null;
  }
  function sorted(list, st) {
    var out = list.slice(), sign = st.dir === 'desc' ? -1 : 1;
    out.sort(function (a, b) {
      var x = sortValue(st.sort, a), y = sortValue(st.sort, b);
      if (x == null && y == null) return (a.title || '').localeCompare(b.title || '');
      if (x == null) return 1; if (y == null) return -1;
      if (x < y) return -sign; if (x > y) return sign;
      return (a.title || '').localeCompare(b.title || '');
    });
    return out;
  }
  function filtered(list, key, st) {
    var cf = /^c:/.test(key) ? CF.byId(st, key) : null;
    return list.filter(function (m) {
      switch (key) {
        case 'monitored': return m.monitored; case 'unmonitored': return !m.monitored;
        case 'missing': return !m.hasFile; case 'wanted': return m.monitored && !m.hasFile;
        case 'downloaded': return m.hasFile; case 'requested': return !m.hasFile && (m.status === 'requested' || (m.requested && m.requested.count > 0));
      }
      if (cf) return (cf.conditions || []).every(function (c) { return CF.match(m, c, PROPS); });
      return true;
    });
  }

  // Every movie of the library (the server hands them out 200 at a time).
  function fetchAll() {
    var all = [];
    function page(p) {
      return A.call('GET', '/library/movies?page=' + p + '&pageSize=200&sort=title').then(function (r) {
        if (!r.ok) return r;
        all = all.concat(r.data.results || []);
        if (p < ((r.data.pageInfo && r.data.pageInfo.pages) || 1)) return page(p + 1);
        return { ok: true, data: { results: all, total: all.length } };
      });
    }
    return page(1);
  }

  function list(container) {
    var st = load(), all = [], selecting = false, picked = {};
    container.textContent = '';
    var bar = h('div', { class: 'toolbar lb-bar' });
    var body = h('div', { class: 'lb-body' });
    var empty = h('div', { class: 'lb-empty', hidden: true });
    var content = h('div', {});
    var letters = h('div', { class: 'lb-letters' });
    var selBar = h('div', { class: 'sr-selbar', hidden: true });
    var selectBtn = tbtn('check', 'Select Movies', function () { selecting = !selecting; picked = {}; paintBar(); paint(); });
    var selAll = h('label', { class: 'btn lb-btn sr-selall', hidden: true }, h('input', { type: 'checkbox', onchange: function () {
      var on = this.checked; picked = {}; if (on) visible().forEach(function (m) { picked[m.id] = true; }); paint(); } }), h('span', { text: 'Select All' }));
    var optsBtn = menuLike('grid', 'Options', optionsPanel);
    body.appendChild(empty); body.appendChild(content);
    container.appendChild(bar);
    container.appendChild(h('div', { class: 'lb-wrap' }, body, letters));
    container.appendChild(selBar);

    var customs = CF.dialogs({ st: st, props: PROPS, noun: 'Movies', selectOf: L.selectOf, toast: toast, changed: function () { save(st); paintBar(); paint(); } });
    function visible() { return sorted(filtered(all, st.filter, st), st); }
    function ids() { return Object.keys(picked).filter(function (k) { return picked[k]; }).map(Number); }

    function menuLike(icon, text, panel) {
      var wrap = h('div', { class: 'lb-menu' }), pop = h('div', { class: 'lb-pop sr-opts', hidden: true });
      pop.addEventListener('click', function (e) { e.stopPropagation(); });
      wrap.appendChild(h('button', { class: 'btn lb-btn', type: 'button', onclick: function (e) {
        e.stopPropagation(); document.querySelectorAll('.lb-pop').forEach(function (p) { if (p !== pop) p.hidden = true; });
        pop.textContent = ''; panel(pop); pop.hidden = !pop.hidden;
      } }, K.icon(icon), h('span', { text: text })));
      wrap.appendChild(pop);
      return wrap;
    }
    // Radarr's Poster Options (the quality profile line comes with the profiles).
    function optionsPanel(pop) {
      function check(label, tip, key) {
        var cb = h('input', { type: 'checkbox', onchange: function () { st.opts[key] = cb.checked; save(st); paint(); } }); cb.checked = !!st.opts[key];
        return h('label', { class: 'sr-opt' }, h('span', {}, h('b', { text: label }), h('i', { text: tip })), cb);
      }
      pop.appendChild(h('label', { class: 'sr-opt' }, h('span', {}, h('b', { text: 'Poster Size' })),
        L.selectOf(POSTER_SIZES, st.opts.size, function (v) { st.opts.size = v; save(st); paint(); })));
      pop.appendChild(check('Detailed Progress Bar', 'Show text on progress bar', 'progress'));
      pop.appendChild(check('Show Title', 'Show movie title under poster', 'title'));
      pop.appendChild(check('Show Monitored', 'Show monitored status under poster', 'monitored'));
      pop.appendChild(check('Show Quality Profile', 'Show quality profile under poster', 'profile'));
      pop.appendChild(check('Show Cinema Release', 'Show the date it is in cinemas under poster', 'cinema'));
      pop.appendChild(check('Show Digital Release', 'Show the digital release date under poster', 'digital'));
      pop.appendChild(check('Show Physical Release', 'Show the physical release date under poster', 'physical'));
      pop.appendChild(check('Show TMDb Rating', 'Show the TMDb rating under poster', 'rating'));
      pop.appendChild(check('Show Tags', 'Show tags under poster', 'tags'));
    }
    function tableOptions(pop) {
      // every column can be shown or hidden and moved up or down; the table keeps this order
      function paintCols() {
        pop.textContent = '';
        st.order.forEach(function (k, i) {
          var c = COLUMNS.filter(function (x) { return x[0] === k; })[0];
          var cb = h('input', { type: 'checkbox', onchange: function () { st.cols[k] = cb.checked; save(st); paint(); } }); cb.checked = !!st.cols[k];
          function move(d) { var j = i + d; if (j < 0 || j >= st.order.length) return; var t = st.order[i]; st.order[i] = st.order[j]; st.order[j] = t; save(st); paintCols(); paint(); }
          pop.appendChild(h('div', { class: 'sr-opt' }, h('span', {}, h('b', { text: c[1] })),
            h('span', { class: 'sr-mv' },
              h('button', { type: 'button', class: 'lb-ic', title: 'Move up', 'aria-label': 'Move ' + c[1] + ' up', disabled: i === 0, onclick: function () { move(-1); } }, K.icon('up')),
              h('button', { type: 'button', class: 'lb-ic', title: 'Move down', 'aria-label': 'Move ' + c[1] + ' down', disabled: i === st.order.length - 1, onclick: function () { move(1); } }, K.icon('down')), cb)));
        });
      }
      paintCols();
    }

    function paintBar() {
      bar.textContent = '';
      if (can()) bar.appendChild(L.updateAll('/library/movies', reload));
      if (can()) {
        bar.appendChild(sep());
        selectBtn.querySelector('span').textContent = selecting ? 'Stop Selecting' : 'Select Movies';
        bar.appendChild(selectBtn);
        selAll.hidden = !selecting; selAll.firstChild.checked = false;
        bar.appendChild(selAll);
      }
      bar.appendChild(h('span', { class: 'lb-grow' }));
      if (st.view === 'posters') bar.appendChild(optsBtn);
      if (st.view === 'table') bar.appendChild(menuLike('cog', 'Table Options', tableOptions));
      bar.appendChild(menuButton('eye', 'View', VIEWS, function () { return st.view; }, function (v) { st.view = v; save(st); paintBar(); paint(); }));
      bar.appendChild(menuButton('sortup', 'Sort', SORTS, function () { return st.sort; }, function (v) {
        if (v === st.sort) st.dir = st.dir === 'asc' ? 'desc' : 'asc'; else { st.sort = v; st.dir = 'asc'; }
        save(st); paint();
      }, { tickIcon: function () { return st.dir === 'asc' ? 'up' : 'down'; } }));
      var fitems = FILTERS.concat(st.custom.map(function (c) { return ['c:' + c.id, c.label]; }), [['custom', 'Custom Filters']]);
      bar.appendChild(menuButton('funnel', 'Filter', fitems, function () { return st.filter; }, function (v) { if (v === 'custom') { customs.list(); return; } st.filter = v; save(st); paint(); }));
    }

    function actions(m, cls) {
      return can() ? h('span', { class: cls || 'sr-acts' },
        window.ISearch ? h('button', { class: 'lb-ic', type: 'button', title: 'Search ' + m.title, 'aria-label': 'Search ' + m.title, onclick: function (e) {
          e.preventDefault(); e.stopPropagation(); window.ISearch.open({ kind: 'movie', title: m.title, year: m.year, tmdbId: m.tmdbId, imdbId: m.imdbId });
        } }, K.icon('search')) : null,
        h('button', { class: 'lb-ic', type: 'button', title: 'Refresh ' + m.title, 'aria-label': 'Refresh ' + m.title, onclick: function (e) {
          e.preventDefault(); e.stopPropagation();
          A.call('POST', '/library/movies/' + m.id + '/refresh').then(function (r) { toast(r.ok ? 'success' : 'error', r.ok ? m.title + ' refreshed.' : msg(r, 'Refresh failed.')); if (r.ok) reload(); });
        } }, K.icon('refresh')),
        h('button', { class: 'lb-ic', type: 'button', title: 'Edit ' + m.title, 'aria-label': 'Edit ' + m.title, onclick: function (e) {
          e.preventDefault(); e.stopPropagation(); window.Library.editModal(m, reload);
        } }, K.icon('pencil'))) : null;
    }
    function onPick(m, e) {
      if (!selecting) return;
      e.preventDefault(); picked[m.id] = !picked[m.id]; paint();
    }
    // Radarr's bar under a poster: one colour for the state of the movie, with its text when Detailed Progress Bar is on.
    function progress(m, detailed) {
      var s = statusOf(m);
      return h('div', { class: 'sr-prog ' + s.cls, title: statusName(m) }, h('div', { class: 'fill', style: 'width:' + (m.hasFile ? 100 : 0) + '%' }), detailed ? h('span', { class: 'txt', text: s.text }) : null);
    }

    function card(m) {
      var o = st.opts, line = [];
      if (o.monitored) line.push(m.monitored ? 'Monitored' : 'Unmonitored');
      if (o.profile && m.qualityProfileName) line.push(m.qualityProfileName);
      var dates = [];
      if (o.cinema && m.releaseDate) dates.push('In Cinemas: ' + dateText(m.releaseDate));
      if (o.digital && m.digitalRelease) dates.push('Digital: ' + dateText(m.digitalRelease));
      if (o.physical && m.physicalRelease) dates.push('Physical: ' + dateText(m.physicalRelease));
      if (o.rating && m.rating != null) dates.push('TMDb: ' + Math.round(m.rating * 10) + '%');
      if (o.tags && (m.tags || []).length) dates.push('Tags: ' + m.tags.join(', '));
      return h('div', { class: 'sr-card' + (picked[m.id] ? ' picked' : ''), 'data-title': sortKey(m.title) },
        h('a', { class: 'sr-poster', href: '#/movies/' + m.id, onclick: function (e) { onPick(m, e); } },
          h('img', { src: poster(m.posterPath), alt: m.title + ' poster', loading: 'lazy' }),
          selecting ? h('span', { class: 'sr-pick' + (picked[m.id] ? ' on' : '') }, picked[m.id] ? K.icon('check') : null) : null,
          selecting ? null : actions(m, 'sr-hover')),
        progress(m, o.progress),
        o.title ? h('div', { class: 'sr-name', text: m.title }) : null,
        line.length ? h('div', { class: 'sr-line', text: line.join(' · ') }) : null,
        dates.map(function (t) { return h('div', { class: 'sr-next', text: t }); }));
    }

    function overviewRow(m) {
      return h('div', { class: 'sr-ov' + (picked[m.id] ? ' picked' : ''), 'data-title': sortKey(m.title) },
        h('a', { class: 'sr-ov-poster', href: '#/movies/' + m.id, onclick: function (e) { onPick(m, e); } }, h('img', { src: poster(m.posterPath), alt: m.title + ' poster', loading: 'lazy' })),
        h('div', { class: 'sr-ov-main' },
          h('div', { class: 'sr-ov-title' }, h('a', { href: '#/movies/' + m.id, text: m.title, onclick: function (e) { onPick(m, e); } }),
            m.monitored ? null : h('span', { class: 'lb-pill off', text: 'Unmonitored' }), actions(m)),
          h('div', { class: 'sr-ov-meta' }, [m.studio, m.year || '', m.runtime ? m.runtime + ' min' : '', m.certification, statusName(m), m.sizeOnDisk ? size(m.sizeOnDisk) : '']
            .filter(Boolean).map(function (t) { return h('span', { text: String(t) }); })),
          progress(m, true),
          h('p', { class: 'sr-ov-text', text: m.overview || '' })));
    }

    function cell(key, m) {
      switch (key) {
        case 'studio': return m.studio || '';
        case 'profile': return m.qualityProfileName || '';
        case 'quality': return m.quality || '';
        case 'status': return h('span', { class: 'lb-pill ' + statusOf(m).cls, text: statusName(m) });
        case 'year': return m.year || '';
        case 'runtime': return m.runtime ? m.runtime + ' minutes' : '';
        case 'cert': return m.certification || '';
        case 'language': return langName(m.originalLanguage);
        case 'original': return m.originalTitle || '';
        case 'added': return dateText((m.addedAt || '').slice(0, 10));
        case 'cinema': return dateText(m.releaseDate);
        case 'digital': return dateText(m.digitalRelease);
        case 'physical': return dateText(m.physicalRelease);
        case 'rating': return m.rating != null ? Math.round(m.rating * 10) + '%' : '';
        case 'popularity': return m.popularity != null ? String(Math.round(m.popularity * 10) / 10) : '';
        case 'genres': return (m.genres || []).join(', ');
        case 'tags': return (m.tags || []).join(', ');
        case 'collection': return m.collection ? m.collection.name : '';
        case 'size': return m.sizeOnDisk ? size(m.sizeOnDisk) : '';
        case 'path': return h('span', { class: 'lb-path', text: m.path || '' });
        case 'monitored': return m.monitored ? 'Yes' : 'No';
      }
      return '';
    }
    function table(rows) {
      var cols = st.order.map(function (k) { return COLUMNS.filter(function (c) { return c[0] === k; })[0]; }).filter(function (c) { return c && st.cols[c[0]]; });
      var head = h('tr', {}, selecting ? h('th', {}) : null, h('th', { class: 'sr-c' }),
        h('th', { class: 'sr-sortable', text: 'Movie Title', onclick: function () { resort('title'); } }));
      cols.forEach(function (c) { head.appendChild(h('th', { class: 'sr-sortable', text: c[1], onclick: function () { resort(c[0]); } })); });
      head.appendChild(h('th', {}));
      var tb = h('tbody');
      rows.forEach(function (m) {
        var tr = h('tr', { class: picked[m.id] ? 'picked' : '', 'data-title': sortKey(m.title) },
          selecting ? h('td', {}, h('span', { class: 'sr-pick' + (picked[m.id] ? ' on' : ''), onclick: function (e) { onPick(m, e); } }, picked[m.id] ? K.icon('check') : null)) : null,
          h('td', { class: 'sr-c', title: m.monitored ? 'Movie is monitored' : 'Movie is unmonitored' }, K.icon(m.monitored ? 'bookmarkfill' : 'bookmark')),
          h('td', {}, h('a', { href: '#/movies/' + m.id, text: m.title, onclick: function (e) { onPick(m, e); } })));
        cols.forEach(function (c) { tr.appendChild(h('td', {}, cell(c[0], m))); });
        tr.appendChild(h('td', { class: 'sr-end' }, actions(m)));
        tb.appendChild(tr);
      });
      return h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table sr-table' }, h('thead', {}, head), tb));
    }
    function resort(key) {
      if (st.sort === key) st.dir = st.dir === 'asc' ? 'desc' : 'asc'; else { st.sort = key; st.dir = 'asc'; }
      save(st); paint();
    }

    function paintLetters() {
      letters.textContent = '';
      if (st.sort !== 'title' || st.view === 'table') return;
      '#ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('').forEach(function (c) {
        letters.appendChild(h('button', { type: 'button', onclick: function () {
          var els = content.querySelectorAll('[data-title]');
          var target = Array.prototype.filter.call(els, function (el) {
            var t = (el.getAttribute('data-title') || '').toUpperCase().charAt(0);
            return c === '#' ? !/[A-Z]/.test(t) : t === c;
          })[0];
          if (target) target.scrollIntoView({ block: 'start', behavior: 'smooth' });
        } }, c));
      });
    }

    // ---- bulk actions of Select Movies: the one-movie calls, one after the other ----
    function eachMovie(idList, run, doneText) {
      var fails = 0;
      idList.reduce(function (p, id) { return p.then(function () { return run(id).then(function (r) { if (!r.ok) fails++; }); }); }, Promise.resolve()).then(function () {
        toast(fails ? 'error' : 'success', fails ? fails + ' of ' + idList.length + ' movies could not be changed.' : doneText);
        reload();
      });
    }
    // Radarr's Set Tags: the tags are added to each movie, removed from it or replace its own; the result is shown first.
    function setTags(sel) {
      var tags = h('input', { type: 'text', placeholder: 'Comma separated tags' });
      var result = h('div', { class: 'dc-sub' });
      function clean(list) { return list.map(function (t) { return t.toLowerCase(); }).filter(function (t, i, a) { return a.indexOf(t) === i; }).sort(); }
      function apply(have, given) {
        var out = how.value === 'replace' ? given : how.value === 'add' ? have.concat(given) : have.filter(function (t) { return given.indexOf(t.toLowerCase()) < 0; });
        return clean(out);
      }
      function paintResult() {
        var have = [];
        all.forEach(function (m) { if (sel.indexOf(m.id) >= 0) (m.tags || []).forEach(function (t) { if (have.indexOf(t) < 0) have.push(t); }); });
        var out = apply(have, clean(L.tagsOf(tags.value)));
        result.textContent = out.length ? out.join(', ') : 'No tags';
      }
      var how = L.selectOf([['add', 'Add'], ['remove', 'Remove'], ['replace', 'Replace']], 'add', paintResult);
      tags.addEventListener('input', paintResult); paintResult();
      var mo = K.modal({ title: 'Set Tags', okText: 'Apply',
        body: h('div', { class: 'lb-form' }, K.row('Tags', tags), K.row('Apply Tags', how, { tip: 'How to apply tags to the selected movies: Add adds them, Remove takes them away, Replace uses only these' }), K.row('Result', result)),
        onOk: function () {
          var given = clean(L.tagsOf(tags.value));
          mo.close();
          eachMovie(sel, function (id) {
            var cur = all.filter(function (x) { return x.id === id; })[0];
            return A.call('PUT', '/library/movies/' + id, { tags: apply((cur && cur.tags) || [], given) });
          }, sel.length + (sel.length === 1 ? ' movie' : ' movies') + ' updated.');
        } });
    }
    // Radarr's Edit Selected: Monitored, Quality Profile and Root Folder, each "No Change" until chosen.
    function bulkEdit(sel) {
      var NC = ['', 'No Change'];
      var mon = L.selectOf([NC, ['1', 'Monitored'], ['0', 'Unmonitored']], '', function () {});
      var prof = h('select', { class: 'lb-sel' }, h('option', { value: '', text: 'No Change' })), profRow = K.row('Quality Profile', prof);
      profRow.hidden = true;
      L.profileList('movie').then(function (list) {
        if (!list.length) return;
        list.forEach(function (p) { prof.appendChild(h('option', { value: String(p.id), text: p.name + (p.isDefault ? ' (Default)' : '') })); });
        profRow.hidden = false;
      });
      var avail = L.selectOf([NC].concat(L.MIN_AVAIL), '', function () {});
      var root = h('select', { class: 'lb-sel' }, h('option', { value: '', text: 'No Change' }));
      A.call('GET', '/rootfolder?mediaType=movie').then(function (r) {
        (r.ok ? r.data : []).forEach(function (f) { root.appendChild(h('option', { value: String(f.id), text: f.path + (f.label ? ' (' + f.label + ')' : '') })); });
      });
      var move = h('input', { type: 'checkbox' });
      var mo = K.modal({ title: 'Edit Selected Movies', okText: 'Apply Changes',
        body: h('div', { class: 'lb-form' }, K.row('Monitored', mon), K.row('Minimum Availability', avail), profRow, K.row('Root Folder', root),
          K.row('Move Files', move, { tip: 'Move the folders (and the files in them) to the new root folder. Without it only the saved location changes. Files are moved within one drive.' })),
        onOk: function () {
          var body = {};
          if (mon.value) body.monitored = mon.value === '1';
          if (prof.value) body.qualityProfileId = +prof.value;
          if (avail.value) body.minimumAvailability = avail.value;
          if (root.value) { body.rootFolderId = +root.value; if (move.checked) body.moveFiles = true; }
          if (!Object.keys(body).length) { mo.close(); return; }
          mo.close();
          eachMovie(sel, function (id) { return A.call('PUT', '/library/movies/' + id, body); }, sel.length + (sel.length === 1 ? ' movie' : ' movies') + ' updated.');
        } });
    }
    function organize(sel) {
      L.organizeSelected({ noun: 'Movies', base: '/library/movies', ids: sel, folders: true, titleOf: function (id) { var m = all.filter(function (x) { return x.id === id; })[0]; return m ? m.title : String(id); }, done: reload });
    }
    function bulkDelete(sel) {
      var files = h('input', { type: 'checkbox' });
      var mo = K.modal({ title: 'Delete ' + sel.length + (sel.length === 1 ? ' movie' : ' movies'), okText: 'Delete', okClass: 'danger',
        body: h('div', { class: 'lb-form' }, h('p', { text: 'This removes the movies from the library. Requests for them are kept.' }),
          K.row('Delete Movie Folder', files, { tip: 'Removes the folders and the files in them.' })),
        onOk: function () {
          mo.close(); picked = {};
          eachMovie(sel, function (id) { return A.call('DELETE', '/library/movies/' + id + '?deleteFiles=' + (files.checked ? 'true' : 'false')); }, 'Movies deleted.');
        } });
    }
    function paintSelBar() {
      selBar.hidden = !selecting;
      if (!selecting) return;
      var n = ids().length, none = n === 0;
      selBar.textContent = '';
      selBar.appendChild(h('div', { class: 'sr-selbtns' },
        h('button', { class: 'k-btn', type: 'button', text: 'Edit', disabled: none, onclick: function () { bulkEdit(ids()); } }),
        h('button', { class: 'k-btn', type: 'button', text: 'Set Tags', disabled: none, onclick: function () { setTags(ids()); } }),
        h('button', { class: 'k-btn', type: 'button', text: 'Rename Files', disabled: none, onclick: function () { organize(ids()); } }),
        h('button', { class: 'k-btn danger', type: 'button', text: 'Delete', disabled: none, onclick: function () { bulkDelete(ids()); } })));
      selBar.appendChild(h('div', { class: 'sr-selcount', text: n + (n === 1 ? ' movie selected' : ' movies selected') }));
    }

    function paint() {
      var rows = visible();
      content.textContent = '';
      empty.hidden = rows.length > 0;
      if (!rows.length) {
        empty.textContent = '';
        empty.appendChild(h('h3', { text: all.length ? 'No movies match.' : 'No movies yet' }));
        if (!all.length) {
          empty.appendChild(h('p', { text: 'Approved requests appear here. To bring in movies you already have, use Library Import.' }));
          if (can()) empty.appendChild(h('a', { class: 'btn primary', href: '#/movies/import', text: 'Library Import' }));
        }
      } else if (st.view === 'posters') {
        var g = h('div', { class: 'sr-grid sz-' + st.opts.size });
        rows.forEach(function (m) { g.appendChild(card(m)); });
        content.appendChild(g);
      } else if (st.view === 'table') content.appendChild(table(rows));
      else rows.forEach(function (m) { content.appendChild(overviewRow(m)); });
      paintLetters(); paintSelBar();
    }

    function reload() {
      fetchAll().then(function (r) {
        if (!r.ok) { empty.hidden = false; empty.textContent = msg(r, 'Could not load the library.'); return; }
        all = r.data.results || [];
        Object.keys(picked).forEach(function (k) { if (!all.some(function (m) { return m.id === +k; })) delete picked[k]; });
        paint();
      });
    }
    paintBar();
    reload();
  }

  window.Movies = { list: list };
})();
