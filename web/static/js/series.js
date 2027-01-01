// Series pages: the Series list (Posters, Table, Overview; Sort, Filter, Options, Select Series) and a series' page
// with its seasons and episodes. Layout and menus follow Sonarr, in Castrarium's theme. Library only: nothing here
// downloads, searches indexers or talks to a Sonarr; the library is Castrarium's own.
//
// Layout and menus of the series page follow Sonarr (GPL-3.0): frontend/src/Series/Details/SeriesDetails.tsx, SeriesDetailsSeason.tsx,
// Episode table options and Manage Episodes (Episode/Editor). See THIRD_PARTY_LICENSES/sonarr/NOTICE.md (row of 2027-01-01).
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI, L = window.Library.kit;
  var poster = L.poster, size = L.size, toast = L.toast, msg = L.msg, can = L.can, tbtn = L.tbtn, sep = L.sep, menuButton = L.menuButton;

  var KEY = 'castrarium.seriesView';
  var VIEWS = [['table', 'Table'], ['posters', 'Posters'], ['overview', 'Overview']];
  var SORTS = [['status', 'Monitored/Status'], ['title', 'Title'], ['network', 'Network'], ['country', 'Original Country'], ['language', 'Original Language'],
    ['quality', 'Quality'], ['next', 'Next Airing'], ['prev', 'Previous Airing'], ['added', 'Added'], ['seasons', 'Seasons'], ['episodes', 'Episodes'],
    ['count', 'Episode Count'], ['latest', 'Latest Season'], ['path', 'Path'], ['size', 'Size on Disk'], ['avg', 'Average Size per Episode'], ['tags', 'Tags'], ['rating', 'Rating']];
  function statusName(s) { return s.status === 'ended' ? 'Ended' : s.status === 'upcoming' ? 'Upcoming' : 'Continuing'; }
  function statusTip(s) {
    return s.status === 'ended' ? 'Ended: No additional episodes or seasons are expected'
      : s.status === 'upcoming' ? 'Upcoming: The series has not started airing yet' : 'Continuing: More episodes/another season is expected';
  }
  // The server takes at most MAX_IDS series per bulk request; a bigger selection goes in several.
  var MAX_IDS = 2000;
  function inChunks(ids, send) { // send(chunk) returns a promise of {ok, data}; the answers are merged
    var parts = [];
    for (var i = 0; i < ids.length; i += MAX_IDS) parts.push(ids.slice(i, i + MAX_IDS));
    var out = { ok: true, status: 200, data: { removed: 0, updated: 0, errors: [] } };
    return parts.reduce(function (p, part) {
      return p.then(function () {
        if (!out.ok) return;
        return send(part).then(function (r) {
          if (!r.ok) { out = r; return; }
          out.data.removed += r.data.removed || 0; out.data.updated += r.data.updated || 0;
          out.data.errors = out.data.errors.concat(r.data.errors || []);
        });
      });
    }, Promise.resolve()).then(function () { return out; });
  }
  var FILTERS = [['all', 'All'], ['monitored', 'Monitored Only'], ['unmonitored', 'Unmonitored Only'], ['continuing', 'Continuing Only'], ['upcoming', 'Upcoming Only'], ['ended', 'Ended Only'], ['missing', 'Missing Episodes']];
  var POSTER_SIZES = [['small', 'Small'], ['medium', 'Medium'], ['large', 'Large']];
  var MONITOR_API = [['noChange', 'No Change'], ['all', 'All Episodes'], ['future', 'Future Episodes'], ['missing', 'Missing Episodes'], ['existing', 'Existing Episodes'],
    ['recent', 'Recent Episodes'], ['pilot', 'Pilot Episode'], ['firstSeason', 'First Season'], ['lastSeason', 'Last Season'], ['monitorSpecials', 'Monitor Specials'],
    ['unmonitorSpecials', 'Unmonitor Specials'], ['none', 'None']];
  var TYPE_TIPS = { standard: 'Season and episode numbers (S01E05)', daily: 'Episodes released daily or less often that use year-month-day (2023-08-04)', anime: 'Episodes released using an absolute episode number' };
  // The columns of the Table view; the first group is shown by default, the rest are chosen in Table Options.
  var COLUMNS = [
    ['network', 'Network', true], ['quality', 'Quality', true], ['next', 'Next Airing', true], ['seasons', 'Seasons', true], ['episodes', 'Episodes', true],
    ['prev', 'Previous Airing', false], ['language', 'Original Language', false], ['country', 'Original Country', false], ['added', 'Added', false], ['year', 'Year', false],
    ['path', 'Path', false], ['size', 'Size on Disk', false], ['genres', 'Genres', false], ['rating', 'Rating', false], ['tags', 'Tags', false],
    ['status', 'Status', false], ['type', 'Series Type', false], ['runtime', 'Runtime', false], ['cert', 'Certification', false], ['count', 'Episode Count', false],
    ['latest', 'Latest Season', false], ['first', 'First Aired', false], ['last', 'Last Aired', false]];

  // ---- settings kept in the browser ----
  function load() {
    var s = {}; try { s = JSON.parse(localStorage.getItem(KEY) || '{}'); } catch (e) { /* ignore */ }
    var cols = {}; COLUMNS.forEach(function (c) { cols[c[0]] = s.cols && c[0] in s.cols ? !!s.cols[c[0]] : c[2]; });
    var o = s.opts || {};
    return {
      view: VIEWS.some(function (v) { return v[0] === s.view; }) ? s.view : 'posters',
      sort: SORTS.some(function (v) { return v[0] === s.sort; }) ? s.sort : 'title', dir: s.dir === 'desc' ? 'desc' : 'asc',
      order: (function () { var o = Array.isArray(s.order) ? s.order.filter(function (k) { return COLUMNS.some(function (c) { return c[0] === k; }); } ) : []; COLUMNS.forEach(function (c) { if (o.indexOf(c[0]) < 0) o.push(c[0]); }); return o; })(),
      custom: Array.isArray(s.custom) ? s.custom.filter(function (f) { return f && f.id && f.label; }) : [],
      filter: FILTERS.some(function (v) { return v[0] === s.filter; }) || (/^c:/.test(s.filter || '') && (s.custom || []).some(function (f) { return 'c:' + f.id === s.filter; })) ? s.filter : 'all', cols: cols,
      opts: { size: POSTER_SIZES.some(function (v) { return v[0] === o.size; }) ? o.size : 'large', progress: o.progress !== false, title: !!o.title,
        monitored: o.monitored !== false, quality: o.quality !== false, tags: !!o.tags }
    };
  }
  function save(st) { try { localStorage.setItem(KEY, JSON.stringify(st)); } catch (e) { /* private mode */ } }

  // ---- small helpers ----
  function dateText(d) { return d ? new Date(d + 'T00:00:00').toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' }) : ''; }
  function longDate(d) { return d ? new Date(d + 'T00:00:00').toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }) : 'TBA'; }
  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }
  function langName(code) { var f = L.LANGS.filter(function (l) { return l[0] === code; })[0]; return f ? f[1] : (code || '').toUpperCase(); }
  function missingCount(s) { return Math.max(0, s.episodeCount - s.episodeFileCount); }
  // Sonarr's progress colours: red when monitored episodes are missing, green when an ended series is complete, blue while it is still airing.
  function progressClass(s) {
    if (!s.monitored) return 'off';
    if (missingCount(s)) return 'bad';
    return s.status === 'ended' ? 'ok' : 'info';
  }
  function progress(s, detailed) {
    var pct = s.episodeCount ? Math.min(100, Math.round(s.episodeFileCount * 100 / s.episodeCount)) : (s.episodeFileCount ? 100 : 0);
    var b = h('div', { class: 'sr-prog ' + progressClass(s), title: s.episodeFileCount + ' / ' + s.episodeCount + ' (Total: ' + s.totalEpisodeCount + ', Downloading: 0)' },
      h('div', { class: 'fill', style: 'width:' + pct + '%' }), detailed ? h('span', { class: 'txt', text: s.episodeFileCount + ' / ' + s.episodeCount }) : null);
    return b;
  }
  // A leading article does not count: "The Acolyte" sorts under A.
  function sortKey(t) { return String(t || '').toLowerCase().replace(/^(the|an|a) (?=.)/, ''); }
  function sortValue(key, s) {
    switch (key) {
      case 'status': return (s.monitored ? 2 : 0) + (s.status === 'continuing' ? 1 : 0);
      case 'title': return sortKey(s.title);
      case 'network': return (s.network || '').toLowerCase() || null;
      case 'country': return (s.originalCountry || '').toLowerCase() || null;
      case 'language': return (s.originalLanguage || '').toLowerCase() || null;
      case 'quality': return (s.quality || '').toLowerCase() || null;
      case 'next': return s.nextAiring; case 'prev': return s.previousAiring;
      case 'added': return s.addedAt; case 'seasons': return s.seasonCount; case 'episodes': return s.episodeCount ? s.episodeFileCount / s.episodeCount : 0;
      case 'count': return s.episodeFileCount; case 'latest': return s.latestSeason; case 'path': return (s.path || '').toLowerCase() || null;
      case 'size': return s.sizeOnDisk; case 'avg': return s.episodeFileCount ? s.sizeOnDisk / s.episodeFileCount : 0;
      case 'tags': return (s.tags || []).join(',') || null; case 'rating': return s.rating;
      case 'type': return s.seriesType; case 'runtime': return s.runtime; case 'cert': return (s.certification || '').toLowerCase() || null;
      case 'first': return s.firstAired; case 'last': return s.lastAired;
      case 'year': return s.year; case 'genres': return (s.genres || []).join(',').toLowerCase() || null;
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
  // ---- Custom Filters (Sonarr's): a name and conditions on the series, all of which must hold ----
  var CF_TEXT = [['contains', 'Contains'], ['notContains', 'Does not contain'], ['is', 'Is'], ['isNot', 'Is not'], ['startsWith', 'Starts with'], ['endsWith', 'Ends with']];
  var CF_NUM = [['eq', 'Equal'], ['ne', 'Not equal'], ['gt', 'Greater than'], ['lt', 'Less than']];
  var CF_LIST = [['contains', 'Contains'], ['notContains', 'Does not contain']];
  var CF_IS = [['is', 'Is'], ['isNot', 'Is not']];
  var CF_PROPS = [
    { k: 'monitored', l: 'Monitored', t: 'enum', ops: CF_IS, opts: [['true', 'Yes'], ['false', 'No']], get: function (s) { return String(!!s.monitored); } },
    { k: 'status', l: 'Status', t: 'enum', ops: CF_IS, opts: [['continuing', 'Continuing'], ['upcoming', 'Upcoming'], ['ended', 'Ended']], get: function (s) { return s.status || 'continuing'; } },
    { k: 'seriesType', l: 'Series Type', t: 'enum', ops: CF_IS, opts: [['standard', 'Standard'], ['daily', 'Daily'], ['anime', 'Anime']], get: function (s) { return s.seriesType || 'standard'; } },
    { k: 'title', l: 'Title', t: 'text', ops: CF_TEXT, get: function (s) { return s.title; } },
    { k: 'network', l: 'Network', t: 'text', ops: CF_TEXT, get: function (s) { return s.network; } },
    { k: 'language', l: 'Original Language', t: 'text', ops: CF_TEXT, get: function (s) { return langName(s.originalLanguage); } },
    { k: 'certification', l: 'Certification', t: 'text', ops: CF_TEXT, get: function (s) { return s.certification; } },
    { k: 'path', l: 'Path', t: 'text', ops: CF_TEXT, get: function (s) { return s.path; } },
    { k: 'genres', l: 'Genres', t: 'list', ops: CF_LIST, get: function (s) { return s.genres || []; } },
    { k: 'tags', l: 'Tags', t: 'list', ops: CF_LIST, get: function (s) { return s.tags || []; } },
    { k: 'year', l: 'Year', t: 'num', ops: CF_NUM, get: function (s) { return s.year; } },
    { k: 'rating', l: 'Rating (%)', t: 'num', ops: CF_NUM, get: function (s) { return Math.round((s.rating || 0) * 10); } },
    { k: 'runtime', l: 'Runtime (minutes)', t: 'num', ops: CF_NUM, get: function (s) { return s.runtime; } },
    { k: 'seasons', l: 'Seasons', t: 'num', ops: CF_NUM, get: function (s) { return s.seasonCount; } },
    { k: 'episodes', l: 'Episode Files', t: 'num', ops: CF_NUM, get: function (s) { return s.episodeFileCount; } },
    { k: 'missing', l: 'Missing Episodes', t: 'num', ops: CF_NUM, get: function (s) { return missingCount(s); } },
    { k: 'size', l: 'Size on Disk (GB)', t: 'num', ops: CF_NUM, get: function (s) { return (s.sizeOnDisk || 0) / 1073741824; } },
    { k: 'added', l: 'Added (days ago)', t: 'num', ops: CF_NUM, get: function (s) { return s.addedAt ? (Date.now() - new Date(s.addedAt).getTime()) / 86400000 : null; } }
  ];
  function cfProp(k) { return CF_PROPS.filter(function (p) { return p.k === k; })[0]; }
  function cfMatch(s, c) {
    var p = cfProp(c.key); if (!p) return true;
    var v = p.get(s), want = c.value;
    if (p.t === 'num') {
      var n = Number(want); if (want === '' || isNaN(n) || v == null) return false;
      return c.op === 'eq' ? Math.abs(v - n) < 0.005 : c.op === 'ne' ? Math.abs(v - n) >= 0.005 : c.op === 'gt' ? v > n : v < n;
    }
    if (p.t === 'list') {
      var has = (v || []).some(function (x) { return String(x).toLowerCase().indexOf(String(want).toLowerCase()) >= 0; });
      return c.op === 'contains' ? has : !has;
    }
    var a = String(v == null ? '' : v).toLowerCase(), b = String(want || '').toLowerCase();
    switch (c.op) {
      case 'contains': return a.indexOf(b) >= 0; case 'notContains': return a.indexOf(b) < 0;
      case 'is': return a === b; case 'isNot': return a !== b;
      case 'startsWith': return a.indexOf(b) === 0; case 'endsWith': return b === '' || a.slice(-b.length) === b;
    }
    return true;
  }
  function customById(st, key) { var id = String(key).slice(2); return (st.custom || []).filter(function (f) { return f.id === id; })[0]; }
  function filtered(list, key, st) {
    var cf = /^c:/.test(key) && st ? customById(st, key) : null;
    return list.filter(function (s) {
      switch (key) {
        case 'monitored': return s.monitored; case 'unmonitored': return !s.monitored;
        case 'continuing': return s.status !== 'ended' && s.status !== 'upcoming'; case 'upcoming': return s.status === 'upcoming'; case 'ended': return s.status === 'ended';
        case 'missing': return missingCount(s) > 0;
      }
      if (cf) return (cf.conditions || []).every(function (c) { return cfMatch(s, c); });
      return true;
    });
  }
  function rootOptions(selected, none) {
    var sel = h('select', { class: 'lb-sel' });
    if (none) sel.appendChild(h('option', { value: '', text: none }));
    A.call('GET', '/rootfolder?mediaType=tv').then(function (r) {
      (r.ok ? r.data : []).forEach(function (f) {
        var o = h('option', { value: String(f.id), text: f.path + (f.label ? ' (' + f.label + ')' : '') });
        if (f.id === selected) o.selected = true;
        sel.appendChild(o);
      });
    });
    return sel;
  }
  function tagsOf(text) { return text.split(',').map(function (t) { return t.trim(); }).filter(Boolean); }

  // ---- modals shared by the list and a series' page ----
  function editModal(s, done) {
    var monitored = h('input', { type: 'checkbox' }); monitored.checked = !!s.monitored;
    var newSeasons = L.selectOf([['all', 'All Seasons'], ['none', 'None']], s.monitorNewSeasons, function () {});
    var folder = h('input', { type: 'checkbox' }); folder.checked = !!s.seasonFolder;
    var type = L.selectOf(L.SERIES_TYPES, s.seriesType, function (v) { typeTip.textContent = TYPE_TIPS[v]; });
    var typeTip = h('div', { class: 'dc-sub', text: TYPE_TIPS[s.seriesType] });
    var lang = L.selectOf(L.LANGS, s.language, function () {});
    var curOrder = s.episodeOrder || 'aired';
    var order = L.selectOf(curOrder === 'aired' ? [['aired', 'Aired Order']] : [['aired', 'Aired Order'], [curOrder, 'Current order']], curOrder, function () { orderTip.hidden = order.value === curOrder; });
    var orderTip = h('div', { class: 'dc-sub', hidden: true, text: 'Changing the order renumbers the seasons and episodes from TMDB. Files are matched by the S01E01 numbers in their names, so they must follow the new order.' });
    // the orders TMDB has for this series (its episode groups): DVD, absolute, production and so on
    A.call('GET', '/library/series/' + s.id + '/episode-orders').then(function (r) {
      if (!r.ok || !r.data.orders) return;
      order.textContent = '';
      r.data.orders.forEach(function (o) { order.appendChild(h('option', { value: o.id, text: o.name + (o.episodes ? ' - ' + o.seasons + ' seasons, ' + o.episodes + ' episodes' : '') })); });
      if (!r.data.orders.some(function (o) { return o.id === curOrder; })) order.appendChild(h('option', { value: curOrder, text: 'Current order' }));
      order.value = curOrder;
    });
    var root = rootOptions(s.rootFolderId, '—');
    var path = h('input', { type: 'text', value: s.path || '', class: 'lb-path-in' });
    var move = h('input', { type: 'checkbox' });
    var tags = h('input', { type: 'text', value: (s.tags || []).join(', '), placeholder: 'Comma separated tags' });
    var del = h('button', { class: 'k-btn danger sr-del', type: 'button', text: 'Delete', onclick: function () { mo.close(); deleteModal(s); } });
    var mo = K.modal({
      title: 'Edit - ' + s.title, okText: 'Save',
      body: h('div', { class: 'lb-form' },
        K.row('Monitored', monitored, { tip: 'Download monitored episodes in this series' }),
        K.row('Monitor New Seasons', newSeasons, { tip: 'Which new seasons should be monitored automatically' }),
        K.row('Use Season Folder', folder, { tip: 'Sort episodes into season folders' }),
        K.row('Series Type', h('div', {}, type, typeTip), { tip: 'Series type is used for renaming, parsing and searching' }),
        K.row('Language', lang, { tip: 'Language used for series and episode metadata' }),
        K.row('Episode Order', h('div', {}, order, orderTip), { tip: 'Choose the season/episode order for series that have alternate orders. For example DVD or Netflix order' }),
        K.row('Root Folder', root), K.row('Path', path), K.row('Move Files', move, { tip: 'Move the folder (and the files in it) to the new root folder or path. Without it only the saved location of the folder changes. Files are moved within one drive.' }), K.row('Tags', tags), del),
      onOk: function () {
        mo.busy(true);
        // Only what changed is sent, so saving the dialog never touches the rest.
        var body = {};
        if (monitored.checked !== !!s.monitored) body.monitored = monitored.checked;
        if (newSeasons.value !== s.monitorNewSeasons) body.monitorNewSeasons = newSeasons.value;
        if (folder.checked !== !!s.seasonFolder) body.seasonFolder = folder.checked;
        if (type.value !== s.seriesType) body.seriesType = type.value;
        if (lang.value !== s.language) body.language = lang.value;
        if (order.value !== curOrder) body.episodeOrder = order.value;
        var newTags = tagsOf(tags.value);
        if (newTags.join(',') !== (s.tags || []).join(',')) body.tags = newTags;
        if (root.value && +root.value !== s.rootFolderId) body.rootFolderId = +root.value;
        if (path.value.trim() !== (s.path || '')) body.path = path.value.trim();
        if (move.checked && (body.rootFolderId || body.path)) body.moveFiles = true;
        A.call('PUT', '/library/series/' + s.id, body).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
          mo.close(); done(r.data);
        });
      }
    });
  }

  function deleteModal(s) {
    var files = h('input', { type: 'checkbox' });
    var mo = K.modal({
      title: 'Delete - ' + s.title, okText: 'Delete', okClass: 'danger',
      body: h('div', { class: 'lb-form' },
        h('p', { text: 'This removes the series from the library. Requests for it are kept.' }),
        s.path ? K.row('Delete Files', files, { tip: 'Delete the series folder and everything in it: ' + s.path }) : null),
      onOk: function () {
        mo.busy(true);
        A.call('DELETE', '/library/series/' + s.id + '?deleteFiles=' + (files.checked ? 'true' : 'false')).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not delete.')); return; }
          mo.close(); location.hash = '#/series';
        });
      }
    });
  }

  // Sonarr's "Preview Rename": the files whose name would change, old and new, and the ones to rename. Nothing is
  // renamed until the person presses Rename; the server works the names out again and never overwrites a file.
  function renameModal(s, done, season) {
    var body = h('div', { class: 'lb-form' }, K.spinner());
    var ticks = [];
    var mo = K.modal({
      title: 'Preview Rename - ' + s.title + (season === undefined ? '' : (season === 0 ? ' - Specials' : ' - Season ' + season)), okText: 'Rename',
      body: body,
      onOk: function () {
        var ids = ticks.filter(function (t) { return t.cb.checked; }).map(function (t) { return t.id; });
        if (!ids.length) { mo.close(); return; }
        mo.busy(true);
        A.call('POST', '/library/series/' + s.id + '/rename', { fileIds: ids }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not rename.')); return; }
          var skipped = r.data.results.length - r.data.renamed, kept = r.data.extrasNotRenamed || 0;
          toast(skipped || kept ? 'warning' : 'success', r.data.renamed + (r.data.renamed === 1 ? ' file' : ' files') + ' renamed' + (skipped ? ', ' + skipped + ' skipped' : '') + (kept ? (skipped ? '; ' : ', ') + kept + (kept === 1 ? ' subtitle file' : ' subtitle files') + ' could not be renamed with the video and still ' + (kept === 1 ? 'has' : 'have') + ' the old name' : '') + '.');
          mo.close(); if (done) done();
        });
      }
    });
    A.call('GET', '/library/series/' + s.id + '/rename').then(function (r) {
      body.textContent = '';
      if (!r.ok) { body.appendChild(K.alert('error', msg(r, 'Could not read the files.'))); return; }
      var items = r.data.items.filter(function (it) { return season === undefined || it.seasonNumber === season; });
      if (!items.length) { body.appendChild(h('p', { text: 'Nothing to rename: every file already has the name Castrarium would give it.' })); return; }
      body.appendChild(h('p', { class: 'dc-sub', text: 'Files stay in the series folder. Whether they sit in season folders follows the Season Folder setting of the series.' }));
      var why = { exists: 'A file with the new name is already there', conflict: 'Two files would get the same name', missing: 'The file is not on disk' };
      items.forEach(function (it) {
        var ok = it.status === 'rename';
        var cb = h('input', { type: 'checkbox', checked: ok, disabled: !ok });
        ticks.push({ id: it.fileId, cb: cb });
        body.appendChild(h('label', { class: 'rn-row' + (ok ? '' : ' bad') }, cb,
          h('span', {}, h('div', { class: 'rn-from', text: it.from }), h('div', { class: 'rn-to', text: '→ ' + it.to }), (it.extras || []).map(function (x) { return h('div', { class: 'rn-extra', text: '+ ' + x.from + ' → ' + x.to + (x.status === 'rename' ? '' : ' (a file with the new name is already there, so this one keeps its name)') }); }), ok ? null : h('div', { class: 'lb-rowerr', text: why[it.status] || it.status }))));
      });
    });
  }

  // Sonarr's "Manage Episodes" dialog, library part: the episode files of the series (or of one season), tick some and
  // delete them from disk. Setting language, quality or release group of files is not offered.
  function manageModal(s, season, done) {
    var files = (s.files || []).slice().sort(function (a, b) { return b.seasonNumber - a.seasonNumber || (a.relativePath < b.relativePath ? -1 : 1); });
    var seasons = [];
    files.forEach(function (f) { if (seasons.indexOf(f.seasonNumber) < 0) seasons.push(f.seasonNumber); });
    var picked = {}, shown = files;
    var sel = L.selectOf([['all', 'All Seasons']].concat(seasons.map(function (n) { return [String(n), n === 0 ? 'Specials' : 'Season ' + n]; })), season === undefined ? 'all' : String(season), function () { paint(); });
    var all = h('input', { type: 'checkbox', 'aria-label': 'Select all', onchange: function () {
      shown.forEach(function (f) { if (all.checked) picked[f.id] = true; else delete picked[f.id]; }); paint(); } });
    var count = h('span', { class: 'dc-sub' });
    var tb = h('tbody');
    var mo;
    function code(f) {
      return 'S' + (f.seasonNumber < 10 ? '0' : '') + f.seasonNumber + (f.episodeNumbers || []).map(function (n) { return 'E' + (n < 10 ? '0' : '') + n; }).join('');
    }
    function paint() {
      shown = files.filter(function (f) { return sel.value === 'all' || String(f.seasonNumber) === sel.value; });
      tb.textContent = '';
      shown.forEach(function (f) {
        var cb = h('input', { type: 'checkbox', 'aria-label': 'Select ' + f.relativePath, checked: !!picked[f.id], onchange: function () { if (cb.checked) picked[f.id] = true; else delete picked[f.id]; bar(); } });
        tb.appendChild(h('tr', {}, h('td', { class: 'sr-c' }, cb), h('td', { text: code(f) }), h('td', { class: 'lb-path', text: f.relativePath }),
          h('td', { text: f.quality }), h('td', { text: size(f.size) })));
      });
      all.checked = shown.length > 0 && shown.every(function (f) { return picked[f.id]; });
      bar();
    }
    function bar() {
      var n = Object.keys(picked).length;
      count.textContent = n ? plural(n, 'file', 'files') + ' selected' : shown.length + ' of ' + files.length + ' files';
      if (mo) mo.okBtn.disabled = !n;
    }
    var body = files.length
      ? h('div', { class: 'lb-form' },
        h('div', { class: 'lb-imp-defaults' }, h('label', {}, h('span', { text: 'Season' }), sel), count),
        h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table sr-eps' },
          h('thead', {}, h('tr', {}, h('th', { class: 'sr-c' }, all), h('th', { text: 'Episode' }), h('th', { text: 'Relative Path' }), h('th', { text: 'Quality' }), h('th', { text: 'Size' }))), tb)),
        h('p', { class: 'dc-sub', text: 'Delete removes the ticked files from the disk, inside this series folder only, and from the library. The episodes stay and are marked missing.' }))
      : h('p', { text: 'This series has no episode files.' });
    mo = K.modal({
      title: 'Manage Episodes - ' + s.title, okText: 'Delete', okClass: 'danger', okDisabled: true, body: body,
      onOk: function () {
        var ids = Object.keys(picked).map(Number);
        if (!ids.length) return;
        mo.busy(true);
        A.call('POST', '/library/series/' + s.id + '/files/delete', { fileIds: ids }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not delete the files.')); return; }
          var failed = r.data.results.length - r.data.deleted;
          toast(failed ? 'warning' : 'success', plural(r.data.deleted, 'file', 'files') + ' deleted' + (failed ? ', ' + failed + ' could not be deleted.' : '.'));
          mo.close(); if (done) done();
        });
      }
    });
    if (files.length) paint();
  }

  // The columns of an episode table that Sonarr's column options offer and that Castrarium has data for. The choice is kept in the browser.
  var EP_COLS = [['path', 'Path'], ['relpath', 'Relative Path'], ['runtime', 'Runtime'], ['quality', 'Quality'], ['size', 'Size'], ['vcodec', 'Video Codec'],
    ['acodec', 'Audio Codec'], ['langs', 'Languages'], ['group', 'Release Group']];
  function epCols() {
    try { var c = JSON.parse(localStorage.getItem('castrarium.seriesEpCols') || '[]'); return Array.isArray(c) ? c : []; } catch (e) { return []; }
  }
  function setEpCols(c) { try { localStorage.setItem('castrarium.seriesEpCols', JSON.stringify(c)); } catch (e) { /* private mode */ } }
  function colsModal(done) {
    var on = epCols();
    var boxes = EP_COLS.map(function (c) {
      var cb = h('input', { type: 'checkbox', checked: on.indexOf(c[0]) >= 0 });
      return { key: c[0], cb: cb, row: h('label', { class: 'rn-row' }, cb, h('span', { text: c[1] })) };
    });
    var mo = K.modal({
      title: 'Table Options', okText: 'Save',
      body: h('div', { class: 'lb-form' }, h('p', { class: 'dc-sub', text: 'Columns shown next to Monitored, #, Title, Air Date and Status in the episode tables.' }), boxes.map(function (b) { return b.row; })),
      onOk: function () { setEpCols(boxes.filter(function (b) { return b.cb.checked; }).map(function (b) { return b.key; })); mo.close(); done(); }
    });
  }

  // Sonarr's "Monitor Episodes" dialog.
  function monitoringModal(title, ids, done) {
    var sel = L.selectOf(MONITOR_API, 'noChange', function () {});
    var mo = K.modal({
      title: title, okText: 'Save',
      body: h('div', { class: 'lb-form' },
        h('p', { class: 'dc-sub', text: 'This setting will only adjust which episodes or seasons are monitored within a series. Selecting None will unmonitor the series' }),
        K.row('Monitoring', sel)),
      onOk: function () {
        if (sel.value === 'noChange') { mo.close(); return; }
        mo.busy(true);
        var i = 0, failed = 0, last = null;
        (function next() {
          if (i >= ids.length) { mo.busy(false); mo.close(); if (failed) toast('error', failed + ' could not be updated.'); done(last); return; }
          A.call('PUT', '/library/series/' + ids[i++] + '/monitoring', { monitor: sel.value }).then(function (r) { if (!r.ok) failed++; else last = r.data; next(); });
        })();
      }
    });
  }

  // ---- the Series list ----
  function list(container) {
    var st = load(), all = [], selecting = false, picked = {};
    container.textContent = '';
    var bar = h('div', { class: 'toolbar lb-bar' });
    var body = h('div', { class: 'lb-body' });
    var empty = h('div', { class: 'lb-empty', hidden: true });
    var content = h('div', {});
    var letters = h('div', { class: 'lb-letters' });
    var selBar = h('div', { class: 'sr-selbar', hidden: true });
    var selectBtn = tbtn('check', 'Select Series', function () { selecting = !selecting; picked = {}; paintBar(); paint(); });
    var selAll = h('label', { class: 'btn lb-btn sr-selall', hidden: true }, h('input', { type: 'checkbox', onchange: function () {
      var on = this.checked; picked = {}; if (on) visible().forEach(function (s) { picked[s.id] = true; }); paint(); } }), h('span', { text: 'Select All' }));
    var optsBtn = menuLike('grid', 'Options', optionsPanel);
    body.appendChild(empty); body.appendChild(content);
    container.appendChild(bar);
    container.appendChild(h('div', { class: 'lb-wrap' }, body, letters));
    container.appendChild(selBar);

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
    // Sonarr's Poster Options.
    function optionsPanel(pop) {
      function check(label, tip, key) {
        var cb = h('input', { type: 'checkbox', onchange: function () { st.opts[key] = cb.checked; save(st); paint(); } }); cb.checked = !!st.opts[key];
        return h('label', { class: 'sr-opt' }, h('span', {}, h('b', { text: label }), h('i', { text: tip })), cb);
      }
      pop.appendChild(h('label', { class: 'sr-opt' }, h('span', {}, h('b', { text: 'Poster Size' })),
        L.selectOf(POSTER_SIZES, st.opts.size, function (v) { st.opts.size = v; save(st); paint(); })));
      pop.appendChild(check('Detailed Progress Bar', 'Show text on progress bar', 'progress'));
      pop.appendChild(check('Show Title', 'Show series title under poster', 'title'));
      pop.appendChild(check('Show Monitored', 'Show monitored status under poster', 'monitored'));
      pop.appendChild(check('Show Quality', 'Show quality under poster', 'quality'));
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

    // ---- the Custom Filters dialogs ----
    function customChanged() { if (/^c:/.test(st.filter) && !customById(st, st.filter)) st.filter = 'all'; save(st); paintBar(); paint(); }
    function customList() {
      var listBox = h('div', { class: 'cf-list' });
      var mo = K.modal({ title: 'Custom Filters', okText: 'Close', hideCancel: true, okClass: '', onOk: function () { mo.close(); },
        body: h('div', {}, listBox, h('p', {}, h('button', { class: 'k-btn primary', type: 'button', text: 'Add Custom Filter', onclick: function () { customEdit(null, paintList); } }))) });
      function paintList() {
        listBox.textContent = '';
        if (!st.custom.length) listBox.appendChild(h('p', { class: 'cf-none', text: 'No custom filters yet.' }));
        st.custom.forEach(function (f) {
          listBox.appendChild(h('div', { class: 'cf-item' }, h('span', { class: 'cf-name', text: f.label }),
            h('button', { class: 'k-btn', type: 'button', text: 'Edit', onclick: function () { customEdit(f, paintList); } }),
            K.confirmButton({ text: 'Delete', onConfirm: function () { st.custom = st.custom.filter(function (x) { return x !== f; }); customChanged(); paintList(); } })));
        });
      }
      paintList();
    }
    function customEdit(f, done) {
      var label = h('input', { type: 'text', class: 'lb-sel', value: f ? f.label : '', placeholder: 'Label' });
      var rows = h('div', { class: 'cf-rows' }), conds = f ? f.conditions.map(function (c) { return { key: c.key, op: c.op, value: c.value }; }) : [{ key: 'monitored', op: 'is', value: 'true' }];
      function paintRows() {
        rows.textContent = '';
        conds.forEach(function (c, i) {
          var p = cfProp(c.key) || CF_PROPS[0];
          var prop = L.selectOf(CF_PROPS.map(function (x) { return [x.k, x.l]; }), c.key, function (v) { var np = cfProp(v); c.key = v; c.op = np.ops[0][0]; c.value = np.opts ? np.opts[0][0] : ''; paintRows(); });
          var op = L.selectOf(p.ops, c.op, function (v) { c.op = v; });
          var val = p.opts ? L.selectOf(p.opts, c.value, function (v) { c.value = v; })
            : h('input', { type: p.t === 'num' ? 'number' : 'text', class: 'lb-sel', value: c.value, 'aria-label': 'Value', oninput: function () { c.value = this.value; } });
          rows.appendChild(h('div', { class: 'cf-row' }, prop, op, val,
            h('button', { class: 'lb-ic', type: 'button', title: 'Remove condition', 'aria-label': 'Remove condition', disabled: conds.length < 2, onclick: function () { conds.splice(i, 1); paintRows(); } }, K.icon('x'))));
        });
      }
      paintRows();
      var mo = K.modal({ title: f ? 'Edit Custom Filter' : 'Add Custom Filter', okText: 'Save',
        body: h('div', {}, h('label', { class: 'cf-l', text: 'Label' }), label, h('label', { class: 'cf-l', text: 'Series that match all of these' }), rows,
          h('p', {}, h('button', { class: 'k-btn', type: 'button', text: 'Add Condition', onclick: function () { conds.push({ key: 'title', op: 'contains', value: '' }); paintRows(); } }))),
        onOk: function () {
          var name = label.value.trim();
          if (!name) { toast('error', 'Give the filter a label.'); return; }
          if (conds.some(function (c) { return c.value === '' || c.value == null; })) { toast('error', 'Every condition needs a value.'); return; }
          var rec = { id: f ? f.id : String(Date.now()), label: name, conditions: conds };
          if (f) st.custom = st.custom.map(function (x) { return x === f ? rec : x; }); else st.custom.push(rec);
          customChanged(); mo.close(); if (done) done();
        } });
    }
    function paintBar() {
      bar.textContent = '';
      if (can()) bar.appendChild(L.updateAll('/library/series', reload));
      if (can()) {
        bar.appendChild(sep());
        selectBtn.querySelector('span').textContent = selecting ? 'Stop Selecting' : 'Select Series';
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
      bar.appendChild(menuButton('funnel', 'Filter', fitems, function () { return st.filter; }, function (v) { if (v === 'custom') { customList(); return; } st.filter = v; save(st); paint(); }));
    }

    function actions(s, cls) {
      return can() ? h('span', { class: cls || 'sr-acts' },
        h('button', { class: 'lb-ic', type: 'button', title: 'Refresh ' + s.title, 'aria-label': 'Refresh ' + s.title, onclick: function (e) {
          e.preventDefault(); e.stopPropagation();
          A.call('POST', '/library/series/' + s.id + '/refresh').then(function (r) { toast(r.ok ? 'success' : 'error', r.ok ? s.title + ' refreshed.' : msg(r, 'Refresh failed.')); if (r.ok) reload(); });
        } }, K.icon('refresh')),
        h('button', { class: 'lb-ic', type: 'button', title: 'Edit ' + s.title, 'aria-label': 'Edit ' + s.title, onclick: function (e) {
          e.preventDefault(); e.stopPropagation(); editModal(s, reload);
        } }, K.icon('pencil'))) : null;
    }
    function onPick(s, e) {
      if (!selecting) return;
      e.preventDefault(); picked[s.id] = !picked[s.id]; paint();
    }

    function card(s) {
      var o = st.opts;
      var line = [];
      if (o.monitored) line.push(s.monitored ? 'Monitored' : 'Unmonitored');
      if (o.quality && s.quality) line.push(s.quality);
      return h('div', { class: 'sr-card' + (picked[s.id] ? ' picked' : ''), 'data-title': sortKey(s.title) },
        h('a', { class: 'sr-poster', href: '#/series/' + s.id, onclick: function (e) { onPick(s, e); } },
          h('img', { src: poster(s.posterPath), alt: s.title + ' poster', loading: 'lazy' }),
          selecting ? h('span', { class: 'sr-pick' + (picked[s.id] ? ' on' : '') }, picked[s.id] ? K.icon('check') : null) : null,
          selecting ? null : actions(s, 'sr-hover')),
        progress(s, o.progress),
        o.title ? h('div', { class: 'sr-name', text: s.title }) : null,
        line.length ? h('div', { class: 'sr-line', text: line.join(' · ') }) : null,
        o.tags && (s.tags || []).length ? h('div', { class: 'sr-line', text: s.tags.join(', ') }) : null,
        s.nextAiring ? h('div', { class: 'sr-next', text: dateText(s.nextAiring) }) : null);
    }

    function overviewRow(s) {
      return h('div', { class: 'sr-ov' + (picked[s.id] ? ' picked' : ''), 'data-title': sortKey(s.title) },
        h('a', { class: 'sr-ov-poster', href: '#/series/' + s.id, onclick: function (e) { onPick(s, e); } }, h('img', { src: poster(s.posterPath), alt: s.title + ' poster', loading: 'lazy' })),
        h('div', { class: 'sr-ov-main' },
          h('div', { class: 'sr-ov-title' }, h('a', { href: '#/series/' + s.id, text: s.title, onclick: function (e) { onPick(s, e); } }),
            s.monitored ? null : h('span', { class: 'lb-pill off', text: 'Unmonitored' }), actions(s)),
          h('div', { class: 'sr-ov-meta' }, [s.network, s.year || '', plural(s.seasonCount, 'Season', 'Seasons'), statusName(s), s.quality, s.sizeOnDisk ? size(s.sizeOnDisk) : '']
            .filter(Boolean).map(function (t) { return h('span', { text: String(t) }); })),
          progress(s, true),
          h('p', { class: 'sr-ov-text', text: s.overview || '' })));
    }

    function cell(key, s) {
      switch (key) {
        case 'network': return s.network || '';
        case 'quality': return s.quality || '';
        case 'next': return dateText(s.nextAiring);
        case 'prev': return dateText(s.previousAiring);
        case 'seasons': return plural(s.seasonCount, 'Season', 'Seasons');
        case 'episodes': return progress(s, true);
        case 'language': return langName(s.originalLanguage);
        case 'country': return s.originalCountry || '';
        case 'added': return dateText((s.addedAt || '').slice(0, 10));
        case 'year': return s.year || '';
        case 'path': return h('span', { class: 'lb-path', text: s.path || '' });
        case 'size': return s.sizeOnDisk ? size(s.sizeOnDisk) : '';
        case 'genres': return (s.genres || []).join(', ');
        case 'rating': return s.rating ? Math.round(s.rating * 10) + '%' : '';
        case 'tags': return (s.tags || []).join(', ');
        case 'status': return statusName(s);
        case 'type': return s.seriesType ? s.seriesType.charAt(0).toUpperCase() + s.seriesType.slice(1) : '';
        case 'runtime': return s.runtime ? s.runtime + ' minutes' : '';
        case 'cert': return s.certification || '';
        case 'count': return String(s.episodeFileCount);
        case 'latest': return s.latestSeason ? String(s.latestSeason) : '';
        case 'first': return dateText(s.firstAired);
        case 'last': return dateText(s.lastAired);
      }
      return '';
    }
    function table(rows) {
      var cols = st.order.map(function (k) { return COLUMNS.filter(function (c) { return c[0] === k; })[0]; }).filter(function (c) { return c && st.cols[c[0]]; });
      var head = h('tr', {}, selecting ? h('th', {}) : null, h('th', { class: 'sr-c' }), h('th', { class: 'sr-c' }),
        h('th', { class: 'sr-sortable', text: 'Series Title', onclick: function () { resort('title'); } }));
      cols.forEach(function (c) { head.appendChild(h('th', { class: 'sr-sortable', text: c[1], onclick: function () { resort(c[0] === 'episodes' ? 'episodes' : c[0]); } })); });
      head.appendChild(h('th', {}));
      var tb = h('tbody');
      rows.forEach(function (s) {
        var tr = h('tr', { class: picked[s.id] ? 'picked' : '', 'data-title': sortKey(s.title) },
          selecting ? h('td', {}, h('span', { class: 'sr-pick' + (picked[s.id] ? ' on' : ''), onclick: function (e) { onPick(s, e); } }, picked[s.id] ? K.icon('check') : null)) : null,
          h('td', { class: 'sr-c', title: s.monitored ? 'Series is monitored' : 'Series is unmonitored' }, K.icon(s.monitored ? 'bookmarkfill' : 'bookmark')),
          h('td', { class: 'sr-c' }, h('span', { class: 'sr-dot ' + (s.status === 'ended' ? 'ended' : 'live'),
            title: statusTip(s) })),
          h('td', {}, h('a', { href: '#/series/' + s.id, text: s.title, onclick: function (e) { onPick(s, e); } })));
        cols.forEach(function (c) { tr.appendChild(h('td', {}, cell(c[0], s))); });
        tr.appendChild(h('td', { class: 'sr-end' }, actions(s)));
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
    function paintSelBar() {
      selBar.hidden = !selecting;
      if (!selecting) return;
      var n = ids().length;
      selBar.textContent = '';
      var none = n === 0;
      selBar.appendChild(h('div', { class: 'sr-selbtns' },
        h('button', { class: 'k-btn', type: 'button', text: 'Edit', disabled: none, onclick: function () { bulkEdit(ids()); } }),
        h('button', { class: 'k-btn', type: 'button', text: 'Set Tags', disabled: none, onclick: function () { setTags(ids()); } }),
        h('button', { class: 'k-btn', type: 'button', text: 'Update Monitoring', disabled: none, onclick: function () { monitoringModal('Monitor Episodes', ids(), reload); } }),
        h('button', { class: 'k-btn danger', type: 'button', text: 'Delete', disabled: none, onclick: function () { bulkDelete(ids()); } })));
      selBar.appendChild(h('div', { class: 'sr-selcount', text: n + ' series selected' }));
    }

    function paint() {
      var rows = visible();
      content.textContent = '';
      empty.hidden = rows.length > 0;
      if (!rows.length) {
        empty.textContent = '';
        empty.appendChild(h('h3', { text: all.length ? 'No series match.' : 'No series yet' }));
        if (!all.length) {
          empty.appendChild(h('p', { text: 'Approved requests appear here. To bring in series you already have, use Library Import.' }));
          if (can()) empty.appendChild(h('a', { class: 'btn primary', href: '#/series/import', text: 'Library Import' }));
        }
      } else if (st.view === 'posters') {
        var g = h('div', { class: 'sr-grid sz-' + st.opts.size });
        rows.forEach(function (s) { g.appendChild(card(s)); });
        content.appendChild(g);
      } else if (st.view === 'table') content.appendChild(table(rows));
      else rows.forEach(function (s) { content.appendChild(overviewRow(s)); });
      paintLetters(); paintSelBar();
    }

    // ---- bulk actions of Select Series ----
    function bulkEdit(sel) {
      var NC = ['', 'No Change'];
      var mon = L.selectOf([NC, ['1', 'Monitored'], ['0', 'Unmonitored']], '', function () {});
      var ns = L.selectOf([NC, ['all', 'All Seasons'], ['none', 'None']], '', function () {});
      var sf = L.selectOf([NC, ['1', 'Yes'], ['0', 'No']], '', function () {});
      var ty = L.selectOf([NC].concat(L.SERIES_TYPES), '', function () {});
      var root = rootOptions(null, 'No Change');
      var move = h('input', { type: 'checkbox' });
      var mo = K.modal({
        title: 'Edit Selected Series', okText: 'Save',
        body: h('div', { class: 'lb-form' }, K.row('Monitored', mon), K.row('Monitor New Seasons', ns), K.row('Use Season Folder', sf), K.row('Series Type', ty), K.row('Root Folder', root), K.row('Move Files', move, { tip: 'Move the folder (and the files in it) to the new root folder or path. Without it only the saved location of the folder changes. Files are moved within one drive.' })),
        onOk: function () {
          var body = { seriesIds: sel };
          if (mon.value) body.monitored = mon.value === '1';
          if (ns.value) body.monitorNewSeasons = ns.value;
          if (sf.value) body.seasonFolder = sf.value === '1';
          if (ty.value) body.seriesType = ty.value;
          if (root.value) { body.rootFolderId = +root.value; if (move.checked) body.moveFiles = true; }
          if (Object.keys(body).length === 1) { mo.close(); return; }
          mo.busy(true);
          inChunks(sel, function (part) { return A.call('PUT', '/library/series/editor', Object.assign({}, body, { seriesIds: part })); }).then(function (r) {
            mo.busy(false);
            if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
            mo.close(); reload();
          });
        }
      });
    }
    function setTags(sel) {
      var tags = h('input', { type: 'text', placeholder: 'Comma separated tags' });
      var how = L.selectOf([['add', 'Add'], ['remove', 'Remove'], ['replace', 'Replace']], 'add', function () {});
      var mo = K.modal({
        title: 'Set Tags', okText: 'Apply',
        body: h('div', { class: 'lb-form' }, K.row('Tags', tags), K.row('Apply Tags', how, { tip: 'How to apply tags to the selected series: Add adds them, Remove takes them away, Replace uses only these' })),
        onOk: function () {
          mo.busy(true);
          inChunks(sel, function (part) { return A.call('PUT', '/library/series/editor', { seriesIds: part, tags: tagsOf(tags.value), applyTags: how.value }); }).then(function (r) {
            mo.busy(false);
            if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
            mo.close(); reload();
          });
        }
      });
    }
    function bulkDelete(sel) {
      var files = h('input', { type: 'checkbox' });
      var names = all.filter(function (s) { return sel.indexOf(s.id) >= 0; });
      var mo = K.modal({
        title: 'Delete Selected Series', okText: 'Delete', okClass: 'danger',
        body: h('div', { class: 'lb-form' },
          h('p', { text: 'Delete ' + plural(sel.length, 'series', 'series') + ' from the library? Requests for them are kept.' }),
          h('ul', { class: 'sr-del-list' }, names.slice(0, 15).map(function (s) { return h('li', { text: s.title }); }), names.length > 15 ? h('li', { text: '… and ' + (names.length - 15) + ' more' }) : null),
          K.row('Delete Files', files, { tip: 'Also delete the series folders and everything in them' })),
        onOk: function () {
          mo.busy(true);
          inChunks(sel, function (part) { return A.call('POST', '/library/series/editor/delete', { seriesIds: part, deleteFiles: files.checked }); }).then(function (r) {
            mo.busy(false);
            if (!r.ok) { toast('error', msg(r, 'Could not delete.')); return; }
            mo.close();
            if (r.data.errors && r.data.errors.length) toast('error', r.data.errors.length + ' could not be deleted: ' + r.data.errors[0]);
            else toast('success', 'Deleted ' + plural(r.data.removed, 'series', 'series') + '.');
            picked = {}; reload();
          });
        }
      });
    }

    function reload() {
      A.call('GET', '/library/series').then(function (r) {
        if (!r.ok) { empty.hidden = false; empty.textContent = msg(r, 'Could not load the library.'); return; }
        all = r.data.results || [];
        Object.keys(picked).forEach(function (k) { if (!all.some(function (s) { return s.id === +k; })) delete picked[k]; });
        paint();
      });
    }
    paintBar(); content.appendChild(K.spinner()); reload();
  }

  // ---- a series' page ----
  function detail(container, id) {
    container.textContent = '';
    container.appendChild(K.spinner());
    Promise.all([A.call('GET', '/library/series/' + id), A.call('GET', '/library/series'), can() ? A.call('GET', '/rootfolder') : Promise.resolve({ ok: false })]).then(function (rs) {
      container.textContent = '';
      if (!rs[0].ok) { container.appendChild(K.alert('error', msg(rs[0], 'That series is not in the library.'))); return; }
      var near = rs[1].ok ? rs[1].data.results : [];
      var roots = rs[2].ok && Array.isArray(rs[2].data) ? rs[2].data : [];
      var expanded = null, today = new Date().toISOString().slice(0, 10);

      function refetch() { A.call('GET', '/library/series/' + id).then(function (x) { if (x.ok) show(x.data); }); }
      function show(s) {
        container.textContent = '';
        if (expanded === null) {
          expanded = {};
          var latest = (s.seasons || []).filter(function (x) { return x.seasonNumber > 0 && x.totalEpisodeCount > 0; }).map(function (x) { return x.seasonNumber; }).sort(function (a, b) { return b - a; })[0];
          if (latest !== undefined) expanded[latest] = true;
        }
        var seasons = (s.seasons || []).slice().sort(function (a, b) { return (a.seasonNumber === 0) - (b.seasonNumber === 0) || b.seasonNumber - a.seasonNumber; });
        var allOpen = seasons.length > 0 && seasons.every(function (x) { return expanded[x.seasonNumber]; });

        var bar = h('div', { class: 'toolbar lb-bar' });
        if (can()) {
          bar.appendChild(tbtn('refresh', 'Refresh & Scan', function () {
            A.call('POST', '/library/series/' + id + '/refresh').then(function (x) {
              toast(x.ok ? 'success' : 'error', x.ok ? 'Series refreshed.' : msg(x, 'Refresh failed.')); if (x.ok) show(x.data);
            });
          }, { title: 'Refresh information and scan disk' }));
          bar.appendChild(tbtn('folder', 'Preview Rename', function () { renameModal(s, function () { A.call('GET', '/library/series/' + id).then(function (x) { if (x.ok) show(x.data); }); }); },
            { title: 'Show the new names of the episode files before renaming them' }));
          bar.appendChild(tbtn('stack', 'Manage Episodes', function () { manageModal(s, undefined, refetch); }, { title: 'List the episode files and delete the ones you tick' }));
          bar.appendChild(sep());
          bar.appendChild(tbtn('bookmark', 'Series Monitoring', function () {
            monitoringModal('Monitor Episodes', [id], function (d) { if (d) show(d); });
          }));
          bar.appendChild(tbtn('pencil', 'Edit', function () { editModal(s, show); }));
          bar.appendChild(tbtn('trash', 'Delete', function () { deleteModal(s); }));
        }
        bar.appendChild(h('span', { class: 'lb-grow' }));
        bar.appendChild(h('a', { class: 'btn lb-btn', href: '#/tv/' + s.tmdbId }, K.icon('star'), h('span', { text: 'On Discover' })));
        bar.appendChild(tbtn(allOpen ? 'up' : 'down', allOpen ? 'Collapse All' : 'Expand All', function () {
          expanded = {}; if (!allOpen) seasons.forEach(function (x) { expanded[x.seasonNumber] = true; }); show(s);
        }));
        container.appendChild(bar);

        // header
        var i = near.map(function (x) { return x.id; }).indexOf(s.id);
        var prev = i > 0 ? near[i - 1] : null, next = i >= 0 && i < near.length - 1 ? near[i + 1] : null;
        function hop(x, dir) {
          return x ? h('a', { class: 'sr-hop', href: '#/series/' + x.id, title: 'Go to ' + x.title, 'aria-label': 'Go to ' + x.title }, K.icon(dir)) : null;
        }
        function chip(icon, text, title, cls) {
          return h('span', { class: 'sr-chip' + (cls ? ' ' + cls : ''), title: title || '' }, icon ? K.icon(icon) : null, h('span', { text: text }));
        }
        // the name of the stored episode order: "Aired Order", or the name of the TMDB group (read from TMDB)
        var orderChip = chip('sortup', s.episodeOrder && s.episodeOrder !== 'aired' ? 'Custom Order' : 'Aired Order', 'Episode Order');
        if (s.episodeOrder && s.episodeOrder !== 'aired') {
          A.call('GET', '/library/series/' + s.id + '/episode-orders').then(function (r) {
            if (!r.ok || !r.data.orders) return;
            var o = r.data.orders.filter(function (x) { return x.id === s.episodeOrder; })[0];
            if (o) orderChip.lastChild.textContent = o.name;
          });
        }
        var free = 0;
        roots.forEach(function (r) { if (r.id === s.rootFolderId && r.freeSpace > 0) free = r.freeSpace; });
        var country = s.originalCountry;
        try { if (country) country = new Intl.DisplayNames(['en'], { type: 'region' }).of(country) || country; } catch (e) { /* keep the code */ }
        var years = s.year ? s.year + (s.status === 'ended' && s.lastAired ? '-' + s.lastAired.slice(0, 4) : '-') : '';
        var monChip = h('button', { class: 'sr-chip btn-ish', type: 'button', title: s.monitored ? 'Monitored: click to unmonitor' : 'Unmonitored: click to monitor', disabled: !can(), onclick: function () {
          A.call('PUT', '/library/series/' + id, { monitored: !s.monitored }).then(function (x) { if (x.ok) show(x.data); else toast('error', msg(x, 'Could not change monitoring.')); });
        } }, K.icon(s.monitored ? 'bookmarkfill' : 'bookmark'), h('span', { text: s.monitored ? 'Monitored' : 'Unmonitored' }));
        var head = h('div', { class: 'sr-head', style: s.backdropPath ? 'background-image:url(' + poster(s.backdropPath, 'w1280') + ')' : '' },
          h('div', { class: 'sr-head-in' },
            h('img', { class: 'sr-head-poster', src: poster(s.posterPath, 'w300'), alt: s.title + ' poster' }),
            h('div', { class: 'sr-head-info' },
              h('div', { class: 'sr-head-top' }, h('h1', { text: s.title }), h('span', { class: 'lb-grow' }), hop(prev, 'left'), hop(next, 'right')),
              h('div', { class: 'lb-meta' },
                s.runtime ? h('span', { text: s.runtime + ' Minutes' }) : null,
                s.rating ? h('span', { class: 'sr-rating' }, K.icon('heart'), ' ' + Math.round(s.rating * 10) + '%') : null,
                (s.genres || []).length ? h('span', { text: s.genres.join(', ') }) : null,
                years ? h('span', { text: years }) : null,
                s.certification ? h('span', { class: 'lb-cert', text: s.certification }) : null),
              h('div', { class: 'sr-chips' }, monChip,
                h('button', { class: 'sr-chip btn-ish', type: 'button', onclick: function () { linksModal(s); } }, K.icon('external'), h('span', { text: 'Links' }))),
              h('div', { class: 'sr-chips' },
                chip('check', s.episodeFileCount + ' / ' + s.episodeCount, 'Episodes: ' + s.episodeFileCount + ' of ' + s.episodeCount + ' (Total: ' + s.totalEpisodeCount + ')'),
                chip('stack', s.sizeOnDisk ? size(s.sizeOnDisk) : '0 B', 'Size on disk'),
                s.quality ? chip('star', s.quality, 'Best file quality') : null,
                orderChip,
                chip(null, { standard: 'Standard', daily: 'Daily', anime: 'Anime' }[s.seriesType] || 'Standard', 'Series Type'),
                chip(null, langName(s.language), 'Language'),
                chip(s.status === 'ended' ? 'stop' : 'clock', statusName(s), statusTip(s)),
                s.originalLanguage ? chip(null, langName(s.originalLanguage), 'Original Language') : null,
                country ? chip(null, country, 'Original Country') : null,
                s.network ? chip(null, s.network, 'Network') : null,
                s.nextAiring ? chip('clock', 'Next Airing: ' + dateText(s.nextAiring), longDate(s.nextAiring)) : null,
                (s.tags || []).map(function (t) { return chip(null, t, 'Tag'); })),
              h('div', { class: 'sr-chips' }, chip('folder', (s.path || 'No folder') + (free ? ' · ' + size(free) + ' free' : ''), s.path ? (free ? 'Path. Free space of the root folder: ' + size(free) : 'Path') : 'The series has no folder yet')),
              h('div', { class: 'sr-credit', text: 'Metadata is provided by TMDB' }))));
        container.appendChild(head);

        var sec = h('div', { class: 'lb-sections sr-sections' });
        sec.appendChild(h('div', { class: 'sr-h' }, h('span', { text: 'Overview' })));
        sec.appendChild(h('p', { class: 'sr-overview', text: s.overview || 'No overview.' }));
        if (!(s.episodes || []).length) sec.appendChild(h('p', { class: 'dc-sub', text: 'No episodes yet. Use Refresh & Scan to read them from TMDB.' }));
        seasons.forEach(function (se) { sec.appendChild(seasonBlock(s, se)); });
        container.appendChild(sec);
      }

      function seasonBlock(s, se) {
        var n = se.seasonNumber, open = !!expanded[n];
        var cols = epCols(), fileOf = {};
        (s.files || []).forEach(function (f) { fileOf[f.id] = f; });
        var eps = (s.episodes || []).filter(function (e) { return e.seasonNumber === n; }).sort(function (a, b) { return b.episodeNumber - a.episodeNumber; });
        var cls = !se.monitored ? 'off' : (se.episodeCount - se.episodeFileCount > 0 ? 'bad' : (s.status === 'ended' ? 'ok' : 'info'));
        var head = h('div', { class: 'sr-season-head', onclick: function () { expanded[n] = !open; show(s); } },
          h('button', { class: 'sr-bm' + (se.monitored ? ' on' : ''), type: 'button', disabled: !can(), title: se.monitored ? 'Season is monitored: click to unmonitor' : 'Season is unmonitored: click to monitor', onclick: function (e) {
            e.stopPropagation();
            A.call('PUT', '/library/series/' + s.id + '/seasons/' + n + '/monitor', { monitored: !se.monitored }).then(function (x) { if (x.ok) show(x.data); else toast('error', msg(x, 'Could not change monitoring.')); });
          } }, K.icon(se.monitored ? 'bookmarkfill' : 'bookmark')),
          h('h3', { text: n === 0 ? 'Specials' : 'Season ' + n }),
          h('span', { class: 'sr-count ' + cls, title: se.episodeFileCount + ' of ' + se.episodeCount + ' episodes (Total: ' + se.totalEpisodeCount + ')', text: se.episodeFileCount + ' / ' + se.episodeCount }),
          se.sizeOnDisk ? h('span', { class: 'dc-sub', text: size(se.sizeOnDisk) }) : null,
          h('span', { class: 'lb-grow' }),
          can() && se.episodeFileCount > 0 ? h('button', { class: 'sr-bm', type: 'button', title: 'Preview Rename for this season', 'aria-label': 'Preview Rename for this season', onclick: function (e) {
            e.stopPropagation(); renameModal(s, refetch, n);
          } }, K.icon('folder')) : null,
          can() && se.episodeFileCount > 0 ? h('button', { class: 'sr-bm', type: 'button', title: 'Manage Episodes files in this season', 'aria-label': 'Manage Episodes files in this season', onclick: function (e) {
            e.stopPropagation(); manageModal(s, n, refetch);
          } }, K.icon('stack')) : null,
          K.icon(open ? 'up' : 'down'));
        var block = h('div', { class: 'sr-season' }, head);
        if (open) {
          var tb = h('tbody');
          eps.forEach(function (e) {
            var status;
            var f = e.hasFile ? (fileOf[e.file.id] || {}) : {};
            if (e.hasFile) status = h('span', { class: 'lb-pill ok', title: size(e.file.size) + ' · ' + e.file.relativePath, text: e.file.quality });
            else if (e.airDate && e.airDate > today) status = h('span', { class: 'lb-pill off', title: 'Episode has not aired' }, K.icon('clock'), ' Unaired');
            else if (e.monitored) status = h('span', { class: 'lb-pill bad', title: 'Episode is missing' }, K.icon('warn'), ' Missing');
            else status = h('span', { class: 'lb-pill off', text: 'Unmonitored' });
            var cells = cols.map(function (c) {
              var v = '';
              if (c === 'path') v = e.hasFile && s.path ? s.path + '/' + e.file.relativePath : '';
              else if (c === 'relpath') v = e.hasFile ? e.file.relativePath : '';
              else if (c === 'runtime') v = e.runtime ? e.runtime + ' min' : '';
              else if (c === 'quality') v = e.hasFile ? e.file.quality : '';
              else if (c === 'size') v = e.hasFile ? size(e.file.size) : '';
              else if (c === 'vcodec') v = f.videoCodec || '';
              else if (c === 'acodec') v = f.audioCodec || '';
              else if (c === 'langs') v = (f.languages || []).join(', ');
              else if (c === 'group') v = f.releaseGroup || '';
              return h('td', { class: c === 'path' || c === 'relpath' ? 'lb-path' : '', text: v });
            });
            tb.appendChild(h('tr', {},
              h('td', { class: 'sr-c' }, h('button', { class: 'sr-bm' + (e.monitored ? ' on' : ''), type: 'button', disabled: !can(), title: e.monitored ? 'Monitored, click to unmonitor' : 'Unmonitored, click to monitor', onclick: function () {
                A.call('PUT', '/library/series/' + s.id + '/episodes/monitor', { episodeIds: [e.id], monitored: !e.monitored }).then(function (x) { if (x.ok) show(x.data); else toast('error', msg(x, 'Could not change monitoring.')); });
              } }, K.icon(e.monitored ? 'bookmarkfill' : 'bookmark'))),
              h('td', { text: String(e.episodeNumber) }),
              h('td', {}, h('button', { class: 'sr-eplink', type: 'button', text: e.title || 'TBA', onclick: function () { episodeModal(s, e); } }),
                e.finale ? h('span', { class: 'sr-fin', text: { season: 'Season Finale', series: 'Series Finale', midseason: 'Midseason Finale' }[e.finale] }) : null),
              h('td', { class: 'sr-air', text: e.airDate ? dateText(e.airDate) : 'TBA', title: longDate(e.airDate) }),
              cells,
              h('td', {}, status),
              h('td', { class: 'sr-c' }, h('button', { class: 'sr-bm', type: 'button', title: 'Episode details', 'aria-label': 'Episode details', onclick: function () { episodeModal(s, e); } }, K.icon('info')))));
          });
          block.appendChild(h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table sr-eps' },
            h('thead', {}, h('tr', {}, h('th', { class: 'sr-c' }), h('th', { text: '#' }), h('th', { text: 'Title' }), h('th', { text: 'Air Date' }),
              cols.map(function (c) { return h('th', { text: EP_COLS.filter(function (x) { return x[0] === c; })[0][1] }); }), h('th', { text: 'Status' }),
              h('th', { class: 'sr-c' }, h('button', { class: 'sr-bm', type: 'button', title: 'Table Options', 'aria-label': 'Table Options', onclick: function () { colsModal(function () { show(s); }); } }, K.icon('cog'))))), tb)));
          if (!eps.length) block.appendChild(h('p', { class: 'dc-sub', text: 'No episodes in this season.' }));
        }
        return block;
      }
      show(rs[0].data);
    });
  }

  function episodeModal(s, e) {
    function two(n) { return (n < 10 ? '0' : '') + n; }
    var mo = K.modal({
      title: s.title + ' - ' + e.seasonNumber + 'x' + two(e.episodeNumber) + ' - ' + (e.title || 'TBA'), okText: 'Close', hideCancel: true, okClass: '',
      body: h('div', { class: 'lb-form' },
        h('p', { text: e.overview || 'No overview.' }),
        K.row('Air Date', h('span', { text: longDate(e.airDate) })),
        e.runtime ? K.row('Runtime', h('span', { text: e.runtime + ' minutes' })) : null,
        K.row('Monitored', h('span', { text: e.monitored ? 'Yes' : 'No' })),
        e.hasFile ? K.row('File', h('span', { class: 'lb-path', text: e.file.relativePath })) : null,
        e.hasFile ? K.row('Quality', h('span', { text: e.file.quality + ' · ' + size(e.file.size) })) : null),
      onOk: function () { mo.close(); }
    });
  }

  function linksModal(s) {
    function row(name, url, idText) {
      return h('div', { class: 'sr-link' }, h('a', { href: url, target: '_blank', rel: 'noopener noreferrer', text: name }),
        idText ? h('span', { class: 'sr-link-id', text: idText }) : null,
        idText ? h('button', { class: 'lb-ic', type: 'button', title: 'Copy to Clipboard', 'aria-label': 'Copy to Clipboard', onclick: function () {
          try { navigator.clipboard.writeText(idText).then(function () { toast('success', 'Copied ' + idText); }); } catch (e) { toast('error', 'Could not copy.'); }
        } }, K.icon('copy')) : null);
    }
    var rows = [];
    if (s.tvdbId) rows.push(row('TheTVDB', 'https://www.thetvdb.com/?tab=series&id=' + s.tvdbId, String(s.tvdbId)));
    if (s.imdbId) rows.push(row('IMDb', 'https://imdb.com/title/' + s.imdbId + '/', s.imdbId));
    rows.push(row('TMDB', 'https://www.themoviedb.org/tv/' + s.tmdbId, String(s.tmdbId)));
    if (s.imdbId) { rows.push(row('Trakt', 'https://trakt.tv/shows/' + s.imdbId)); rows.push(row('MDBList', 'https://mdblist.com/show/' + s.imdbId)); }
    var mo = K.modal({ title: 'Links', okText: 'Close', hideCancel: true, okClass: '', body: h('div', { class: 'sr-links' }, rows), onOk: function () { mo.close(); } });
  }

  window.Series = { list: list, detail: detail, editModal: editModal, deleteModal: deleteModal, monitoringModal: monitoringModal, helpers: { dateText: dateText, longDate: longDate, plural: plural, langName: langName, progress: progress, progressClass: progressClass } };
})();
