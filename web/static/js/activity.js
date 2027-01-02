// Activity: the Queue, History and Blocklist pages (issue #506, slice S2b of #137). One page each, with a Movies / Series / All
// type filter (default All); the columns follow the type, as Radarr (movies) and Sonarr (series) show them. The data is
// Castrarium's own: the downloads it sent to the downloader, what happened to them, and the releases it must not grab again.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  var TYPES = [['', 'All'], ['movie', 'Movies'], ['tv', 'Series']];
  var STATES = { queued: 'Queued', downloading: 'Downloading', stalled: 'Stalled', paused: 'Paused', completed: 'Downloaded', importing: 'Importing', imported: 'Imported', failed: 'Failed', removed: 'Removed' };
  var EVENTS = [['', 'All'], ['grabbed', 'Grabbed'], ['completed', 'Downloaded'], ['imported', 'Imported'], ['failed', 'Failed'], ['removed', 'Deleted'], ['blocklisted', 'Blocklisted']];
  var EVENT_NAME = { grabbed: 'Grabbed', completed: 'Downloaded', imported: 'Imported', failed: 'Failed', removed: 'Deleted', blocklisted: 'Blocklisted' };

  function bytes(n) {
    if (!n) return '—';
    var u = ['B', 'KB', 'MB', 'GB', 'TB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i > 1 ? n.toFixed(1) : Math.round(n)) + ' ' + u[i];
  }
  function date(iso) { return iso ? new Date(iso).toLocaleString() : '—'; }
  // Languages read from the release name; Unknown when it names none (Radarr and Sonarr show the same). Formats stay empty until Custom Formats exist (#447), as in Sonarr with none defined.
  function langs(r) { return (r.languages || []).join(', ') || 'Unknown'; }
  function timeLeft(r) {
    if (r.eta == null || r.eta < 0) return '—';
    var s = r.eta, hh = Math.floor(s / 3600), mm = Math.floor(s % 3600 / 60), ss = s % 60;
    return hh + ':' + (mm < 10 ? '0' : '') + mm + ':' + (ss < 10 ? '0' : '') + ss;
  }
  function yearOf(title) { var m = /\b((?:19|20)\d\d)\b/.exec(title || ''); return m ? m[1] : '—'; }
  function episodesOf(title) {
    var m = /\bS(\d{1,2})[ ._-]?((?:E\d{1,3}(?:[ ._-]?E?\d{1,3})*)?)\b/i.exec(title || '');
    return m ? m[0].replace(/[ ._-]/g, '').toUpperCase() : '—';
  }
  function qualityOf(title) {
    var t = title || '', res = /\b(2160p|1080p|720p|576p|480p)\b/i.exec(t), src = /\b(blu-?ray|remux|web-?dl|web-?rip|hdtv|dvd)/i.exec(t);
    return (src ? src[1].replace(/^blu-?ray$/i, 'Bluray').replace(/^web-?dl$/i, 'WEBDL').replace(/^web-?rip$/i, 'WEBRip') : '') + (src && res ? '-' : '') + (res ? res[1] : '') || 'Unknown';
  }

  // ---- saved options (page size and columns), per page ----
  function loadOpts(key, cols) {
    var o = { pageSize: 20, cols: {} };
    try { var s = JSON.parse(localStorage.getItem('castrarium.activity.' + key) || '{}'); if (s.pageSize) o.pageSize = s.pageSize; o.cols = s.cols || {}; } catch (e) { /* defaults */ }
    cols.forEach(function (c) { if (o.cols[c.id] === undefined) o.cols[c.id] = !c.off; });
    return o;
  }
  function saveOpts(key, o) { try { localStorage.setItem('castrarium.activity.' + key, JSON.stringify(o)); } catch (e) { /* private mode */ } }
  function optionsDialog(o, cols, done) {
    var size = h('select', { class: 'k-select' }, [10, 20, 50, 100].map(function (n) { return h('option', { value: n, text: String(n) }); }));
    size.value = String(o.pageSize);
    var boxes = cols.map(function (c) {
      var cb = h('input', { type: 'checkbox' }); cb.checked = !!o.cols[c.id];
      return { c: c, cb: cb, el: h('label', { class: 'ac-opt' }, cb, ' ' + c.label) };
    });
    var m = K.modal({ title: 'Table Options', okText: 'Save', body: h('div', {}, K.row('Page Size', size), h('div', { class: 'dc-sub', text: 'Columns' }), h('div', {}, boxes.map(function (b) { return b.el; }))) });
    m.onOk = function () {
      o.pageSize = +size.value; boxes.forEach(function (b) { o.cols[b.c.id] = b.cb.checked; });
      m.close(); done();
    };
  }

  // ---- a table with selectable rows and a pager ----
  function table(cols, o, rows, sel, empty, onRow) {
    var shown = cols.filter(function (c) { return o.cols[c.id]; });
    var all = h('input', { type: 'checkbox', title: 'Select all' });
    var head = h('tr', {}, h('th', {}, all), shown.map(function (c) { return h('th', { text: c.label }); }));
    var body = h('tbody', {});
    if (!rows.length) body.appendChild(h('tr', {}, h('td', { colspan: shown.length + 1, class: 'ac-empty', text: empty })));
    var boxes = rows.map(function (r) {
      var cb = h('input', { type: 'checkbox' }); cb.checked = !!sel[r.id];
      cb.addEventListener('change', function () { if (cb.checked) sel[r.id] = true; else delete sel[r.id]; });
      cb.addEventListener('click', function (e) { e.stopPropagation(); });
      var tr = h('tr', onRow ? { class: 'ac-click' } : {}, h('td', {}, cb), shown.map(function (c) { var v = c.cell(r); return h('td', {}, v); }));
      if (onRow) tr.addEventListener('click', function () { onRow(r); });
      body.appendChild(tr);
      return cb;
    });
    all.addEventListener('change', function () { boxes.forEach(function (cb, i) { cb.checked = all.checked; if (all.checked) sel[rows[i].id] = true; else delete sel[rows[i].id]; }); });
    return h('table', { class: 'table ac-table' }, h('thead', {}, head), body);
  }
  function pager(page, size, total, go) {
    var pages = Math.max(1, Math.ceil(total / size));
    var prev = h('button', { type: 'button', class: 'k-btn', text: 'Previous' }), next = h('button', { type: 'button', class: 'k-btn', text: 'Next' });
    prev.disabled = page <= 1; next.disabled = page >= pages;
    prev.addEventListener('click', function () { go(page - 1); }); next.addEventListener('click', function () { go(page + 1); });
    return h('div', { class: 'ac-pager' }, prev, h('span', { text: ' Page ' + page + ' of ' + pages + ' (' + total + ') ' }), next);
  }
  function btn(text, fn, cls, title) {
    var b = h('button', { type: 'button', class: 'k-btn ' + (cls || ''), text: text, title: title || '' });
    b.addEventListener('click', function () { fn(b); });
    return b;
  }
  function typeFilter(value, on) {
    var s = h('select', { class: 'k-select', title: 'Show' }, TYPES.map(function (t) { return h('option', { value: t[0], text: t[1] }); }));
    s.value = value; s.addEventListener('change', function () { on(s.value); });
    return s;
  }
  function kindOf(t) { return t === 'movie' ? 'movie' : t === 'tv' ? 'tv' : ''; }
  function ids(sel) { return Object.keys(sel).map(Number); }

  // A page frame: title, toolbar, and a body that is redrawn.
  function frame(container, title, sub) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page ac-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: title }));
    if (sub) wrap.appendChild(h('p', { class: 'dc-sub', text: sub }));
    var bar = h('div', { class: 'ac-bar' }), body = h('div', {});
    wrap.appendChild(bar); wrap.appendChild(body);
    return { wrap: wrap, bar: bar, body: body, alive: function () { return document.body.contains(wrap); } };
  }

  // ---- Queue ----
  var QUEUE_COLS = [
    { id: 'status', label: 'Status', cell: function (r) { return r.error && r.state === 'failed' ? h('span', { title: r.error, text: 'Failed' }) : STATES[r.state] || r.state; } },
    { id: 'title', label: 'Title', cell: function (r) { return r.title; } },
    { id: 'type', label: 'Type', off: true, cell: function (r) { return r.mediaType === 'movie' ? 'Movie' : r.mediaType === 'tv' ? 'Series' : 'Music'; } },
    { id: 'year', label: 'Year', cell: function (r) { return yearOf(r.title); }, only: 'movie' },
    { id: 'episodes', label: 'Episode(s)', cell: function (r) { return r.mediaType === 'tv' ? episodesOf(r.title) : '—'; }, only: 'tv' },
    { id: 'languages', label: 'Languages', cell: langs, only: 'movie' },
    { id: 'quality', label: 'Quality', cell: function (r) { return qualityOf(r.title); } },
    { id: 'formats', label: 'Formats', cell: function () { return ''; } },
    { id: 'indexer', label: 'Indexer', off: true, cell: function (r) { return r.indexer || '—'; } },
    { id: 'size', label: 'Size', off: true, cell: function (r) { return bytes(r.size); } },
    { id: 'output', label: 'Output Path', off: true, cell: function (r) { return r.savePath || '—'; } },
    { id: 'added', label: 'Added', off: true, cell: function (r) { return date(r.added); } },
    { id: 'timeleft', label: 'Time Left', cell: function (r) { return timeLeft(r); } },
    { id: 'progress', label: 'Progress', cell: function (r) {
      var p = Math.round((r.progress || 0) * 100);
      return h('div', { class: 'ac-prog', title: p + '%' }, h('div', { class: 'ac-progbar', style: 'width:' + p + '%' }), h('span', { text: p + '%' }));
    } }
  ];
  function queue(container) {
    var f = frame(container, 'Queue');
    var type = '', page = 1, sel = {}, items = [], timer = null, downloader = null;
    var o = loadOpts('queue', QUEUE_COLS);
    function cols() { return QUEUE_COLS.filter(function (c) { return !c.only || !type || c.only === type; }); }
    function draw() {
      f.body.textContent = '';
      if (downloader && downloader.reachable === false && downloader.error) f.body.appendChild(K.alert('warning', downloader.error));
      var start = (page - 1) * o.pageSize;
      f.body.appendChild(table(cols(), o, items.slice(start, start + o.pageSize), sel, 'The queue is empty.'));
      f.body.appendChild(pager(page, o.pageSize, items.length, function (p) { page = p; draw(); }));
    }
    function load() {
      clearTimeout(timer);
      A.call('GET', '/download' + (type ? '?type=' + type : '')).then(function (r) {
        if (!f.alive()) return;
        if (!r.ok) { f.body.textContent = ''; f.body.appendChild(K.alert('error', msg(r, 'Could not read the queue.'))); return; }
        items = r.data.items || []; downloader = r.data.downloader;
        Object.keys(sel).forEach(function (id) { if (!items.some(function (x) { return String(x.id) === id; })) delete sel[id]; });
        if ((page - 1) * o.pageSize >= items.length) page = 1;
        draw();
        timer = setTimeout(load, 5000);
      });
    }
    function act(path, body, ok) {
      if (!ids(sel).length) { toast('error', 'Select something first.'); return; }
      A.call('POST', '/activity/queue/' + path, body).then(function (r) {
        if (!r.ok) { toast('error', msg(r, 'That did not work.')); return; }
        toast('success', ok); sel = {}; load();
      });
    }
    f.bar.appendChild(btn('Refresh', load));
    f.bar.appendChild(btn('Grab Selected', function () { act('grab', { ids: ids(sel) }, 'Started.'); }, '', 'Start the selected downloads now, ahead of the downloader\'s queue limits'));
    f.bar.appendChild(btn('Remove Selected', function () {
      var n = ids(sel).length;
      if (!n) { toast('error', 'Select something first.'); return; }
      var bl = h('input', { type: 'checkbox' });
      var m = K.modal({ title: 'Remove Selected', okText: 'Remove', body: h('div', {}, h('p', { text: 'Remove ' + n + ' download' + (n === 1 ? '' : 's') + ' from the queue and from the downloader?' }), h('label', {}, bl, ' Add the release to the blocklist so it is not grabbed again')) });
      m.onOk = function () { m.close(); act('remove', { ids: ids(sel), blocklist: bl.checked }, 'Removed.'); };
    }, 'danger'));
    var importBtn = btn('Import Selected', function () { act('import', { ids: ids(sel) }, 'Queued for import.'); });
    f.bar.appendChild(importBtn);
    f.bar.appendChild(btn('Options', function () { optionsDialog(o, cols(), function () { saveOpts('queue', o); page = 1; draw(); }); }));
    f.bar.appendChild(typeFilter(type, function (v) { type = v; page = 1; sel = {}; importBtn.hidden = type === 'movie'; load(); })); // Radarr's queue has no Import Selected
    load();
  }

  // ---- History ----
  var HISTORY_COLS = [
    { id: 'title', label: 'Title', cell: function (r) { return r.title || r.sourceTitle; } },
    { id: 'episodes', label: 'Episode(s)', cell: function (r) { return r.mediaType === 'tv' ? r.episodes || '—' : '—'; }, only: 'tv' },
    { id: 'languages', label: 'Languages', cell: langs, only: 'movie' },
    { id: 'quality', label: 'Quality', cell: function (r) { return r.quality; } },
    { id: 'formats', label: 'Formats', cell: function () { return ''; } },
    { id: 'event', label: 'Event Type', off: true, cell: function (r) { return EVENT_NAME[r.event] || r.event; } },
    { id: 'indexer', label: 'Indexer', off: true, cell: function (r) { return r.indexer || '—'; } },
    { id: 'source', label: 'Source Title', off: true, cell: function (r) { return r.sourceTitle; } },
    { id: 'details', label: 'Details', off: true, cell: function (r) { return r.details || '—'; } },
    { id: 'date', label: 'Date', cell: function (r) { return date(r.date); } }
  ];
  function historyDetails(r) {
    var rows = [['Event', EVENT_NAME[r.event] || r.event], ['Name', r.title || r.sourceTitle], ['Source', r.sourceTitle], ['Indexer', r.indexer || '—'], ['Size', bytes(r.size)], ['Date', date(r.date)]];
    if (r.details) rows.push(['Details', r.details]);
    K.modal({ title: 'History Details', okText: 'Close', body: h('table', { class: 'table' }, h('tbody', {}, rows.map(function (x) { return h('tr', {}, h('th', { text: x[0] }), h('td', { text: x[1] })); }))) });
  }
  function history(container) {
    var f = frame(container, 'History');
    var type = '', event = '', page = 1, sel = {};
    var o = loadOpts('history', HISTORY_COLS);
    function cols() { return HISTORY_COLS.filter(function (c) { return !c.only || !type || c.only === type; }); }
    function load() {
      A.call('GET', '/activity/history?type=' + type + '&event=' + event + '&page=' + page + '&pageSize=' + o.pageSize).then(function (r) {
        if (!f.alive()) return;
        f.body.textContent = '';
        if (!r.ok) { f.body.appendChild(K.alert('error', msg(r, 'Could not read the history.'))); return; }
        f.body.appendChild(table(cols(), o, r.data.items, sel, 'No history yet.', historyDetails));
        f.body.appendChild(pager(r.data.page, r.data.pageSize, r.data.total, function (p) { page = p; load(); }));
      });
    }
    f.bar.appendChild(btn('Refresh', load));
    f.bar.appendChild(btn('Options', function () { optionsDialog(o, cols(), function () { saveOpts('history', o); page = 1; load(); }); }));
    var ev = h('select', { class: 'k-select', title: 'Filter' }, EVENTS.map(function (t) { return h('option', { value: t[0], text: t[1] }); }));
    ev.addEventListener('change', function () { event = ev.value; page = 1; load(); });
    f.bar.appendChild(ev);
    f.bar.appendChild(typeFilter(type, function (v) { type = v; page = 1; load(); }));
    load();
  }

  // ---- Blocklist ----
  var BLOCK_COLS = [
    { id: 'title', label: 'Title', cell: function (r) { return r.title || r.sourceTitle; } },
    { id: 'source', label: 'Source Title', cell: function (r) { return r.sourceTitle; } },
    { id: 'languages', label: 'Languages', cell: langs },
    { id: 'quality', label: 'Quality', cell: function (r) { return r.quality; } },
    { id: 'formats', label: 'Formats', cell: function () { return ''; } },
    { id: 'reason', label: 'Reason', off: true, cell: function (r) { return r.reason || '—'; } },
    { id: 'date', label: 'Date', cell: function (r) { return date(r.date); } },
    { id: 'indexer', label: 'Indexer', cell: function (r) { return r.indexer || '—'; } },
    { id: 'actions', label: 'Actions', cell: function (r) {
      return btn('Remove', function () {
        A.call('DELETE', '/activity/blocklist/' + r.id).then(function (x) { if (x.ok) { toast('success', 'Removed from the blocklist.'); load(); } else toast('error', msg(x, 'That did not work.')); });
      }, '', 'Remove from the blocklist');
    } }
  ];
    function blocklist(container) {
    var load;
    var f = frame(container, 'Blocklist', 'Releases that will not be grabbed again. This is not the list of titles hidden from Discover.');
    var type = '', page = 1, sel = {};
    var o = loadOpts('blocklist', BLOCK_COLS);
    load = function () {
      A.call('GET', '/activity/blocklist?type=' + type + '&page=' + page + '&pageSize=' + o.pageSize).then(function (r) {
        if (!f.alive()) return;
        f.body.textContent = '';
        if (!r.ok) { f.body.appendChild(K.alert('error', msg(r, 'Could not read the blocklist.'))); return; }
        f.body.appendChild(table(BLOCK_COLS, o, r.data.items, sel, 'No blocklist items'));
        f.body.appendChild(pager(r.data.page, r.data.pageSize, r.data.total, function (p) { page = p; load(); }));
      });
    };
    f.bar.appendChild(btn('Remove Selected', function () {
      var list = ids(sel);
      if (!list.length) { toast('error', 'Select something first.'); return; }
      Promise.all(list.map(function (id) { return A.call('DELETE', '/activity/blocklist/' + id); })).then(function () { sel = {}; toast('success', 'Removed.'); load(); });
    }, 'danger'));
    f.bar.appendChild(btn('Clear', function () {
      if (!window.confirm('Remove every ' + (type === 'movie' ? 'movie ' : type === 'tv' ? 'series ' : '') + 'release from the blocklist?')) return;
      A.call('POST', '/activity/blocklist/clear?type=' + type).then(function (r) { if (r.ok) { sel = {}; toast('success', 'The blocklist was cleared.'); page = 1; load(); } else toast('error', msg(r, 'That did not work.')); });
    }, 'danger'));
    f.bar.appendChild(btn('Options', function () { optionsDialog(o, BLOCK_COLS, function () { saveOpts('blocklist', o); page = 1; load(); }); }));
    f.bar.appendChild(typeFilter(type, function (v) { type = v; page = 1; sel = {}; load(); }));
    load();
  }

  window.Activity = { queue: queue, history: history, blocklist: blocklist };
})();
