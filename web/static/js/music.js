// Music pages: the Artists list (Posters, Table, Overview; Sort, Filter, Options, Select Artists), an artist's page
// with its albums, and an album's page with its tracks. Layout and menus follow Lidarr, in Castrarium's theme.
// Library only: nothing here downloads, searches indexers or talks to a Lidarr; the library is Castrarium's own.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI, L = window.Library.kit;
  var size = L.size, toast = L.toast, msg = L.msg, can = L.can, tbtn = L.tbtn, sep = L.sep, menuButton = L.menuButton;

  var KEY = 'castrarium.musicView';
  var VIEWS = [['table', 'Table'], ['posters', 'Posters'], ['overview', 'Overview']];
  var SORTS = [['status', 'Monitored/Status'], ['name', 'Name'], ['type', 'Type'], ['quality', 'Quality'], ['next', 'Next Album'], ['last', 'Last Album'],
    ['added', 'Added'], ['albums', 'Albums'], ['tracks', 'Tracks'], ['count', 'Track Count'], ['path', 'Path'], ['size', 'Size on Disk'], ['tags', 'Tags']];
  var FILTERS = [['all', 'All'], ['monitored', 'Monitored Only'], ['unmonitored', 'Unmonitored Only'], ['continuing', 'Continuing Only'], ['ended', 'Ended Only'], ['missing', 'Missing Tracks']];
  var POSTER_SIZES = [['small', 'Small'], ['medium', 'Medium'], ['large', 'Large']];
  var MONITOR_API = [['noChange', 'No Change'], ['all', 'All Albums'], ['future', 'Future Albums'], ['missing', 'Missing Albums'], ['existing', 'Existing Albums'],
    ['latest', 'Latest Album'], ['first', 'First Album'], ['none', 'None']];
  var COLUMNS = [
    ['type', 'Type', true], ['quality', 'Quality', true], ['next', 'Next Album', true], ['last', 'Last Album', true], ['albums', 'Albums', true], ['tracks', 'Tracks', true],
    ['added', 'Added', false], ['country', 'Country', false], ['genres', 'Genres', false], ['path', 'Path', false], ['size', 'Size on Disk', false], ['rating', 'Rating', false], ['tags', 'Tags', false]];

  // ---- settings kept in the browser ----
  function load() {
    var s = {}; try { s = JSON.parse(localStorage.getItem(KEY) || '{}'); } catch (e) { /* ignore */ }
    var cols = {}; COLUMNS.forEach(function (c) { cols[c[0]] = s.cols && c[0] in s.cols ? !!s.cols[c[0]] : c[2]; });
    var o = s.opts || {};
    function pick(list, v, d) { return list.some(function (x) { return x[0] === v; }) ? v : d; }
    return { view: pick(VIEWS, s.view, 'posters'), sort: pick(SORTS, s.sort, 'name'), dir: s.dir === 'desc' ? 'desc' : 'asc', filter: pick(FILTERS, s.filter, 'all'), cols: cols,
      opts: { size: pick(POSTER_SIZES, o.size, 'large'), progress: o.progress !== false, name: o.name !== false, monitored: o.monitored !== false, quality: !!o.quality, tags: !!o.tags } };
  }
  function save(st) { try { localStorage.setItem(KEY, JSON.stringify(st)); } catch (e) { /* private mode */ } }

  // ---- small helpers ----
  // Covers come from this server, which keeps them after the first download (the browser never contacts the archive).
  function cover(kind, id, has, px) { return has ? '/api/v1/library/covers/' + kind + '/' + id + '/' + (px === 500 ? 500 : 250) : ''; }
  function coverImg(kind, id, has, name, px, cls) {
    var img = h('img', { class: cls || '', src: cover(kind, id, has, px), alt: name + ' cover', loading: 'lazy' });
    img.addEventListener('error', function () { img.removeAttribute('src'); img.classList.add('mu-noimg'); img.alt = ''; });
    if (!has) img.classList.add('mu-noimg');
    return img;
  }
  // Dates follow the locale the signed-in person chose (the same one the title pages use), not a fixed one.
  function dateText(d) {
    if (!d) return '';
    var dt = new Date(d.slice(0, 10) + 'T00:00:00'), loc = (window.App && window.App.me && window.App.me.effectiveLocale) || 'en', o = { day: 'numeric', month: 'short', year: 'numeric' };
    try { return dt.toLocaleDateString(loc, o); } catch (e) { return dt.toLocaleDateString('en', o); }
  }
  function plural(n, one, many) { return n + ' ' + (n === 1 ? one : many); }
  function sortKey(t) { return String(t || '').toLowerCase().replace(/^(the|an|a) (?=.)/, ''); }
  function missingCount(a) { return Math.max(0, a.trackCount - a.trackFileCount); }
  function progressClass(a) {
    if (!a.monitored) return a.trackFileCount < a.trackCount ? 'warn' : 'off';
    if (missingCount(a)) return 'bad';
    return a.status === 'ended' ? 'ok' : 'info';
  }
  function progress(a, detailed) {
    var pct = a.trackCount ? Math.min(100, Math.round(a.trackFileCount * 100 / a.trackCount)) : (a.trackFileCount ? 100 : 0);
    return h('div', { class: 'sr-prog ' + progressClass(a), title: a.trackFileCount + ' / ' + a.trackCount + ' (Total: ' + a.totalTrackCount + ', Downloading: 0)' },
      h('div', { class: 'fill', style: 'width:' + pct + '%' }), detailed ? h('span', { class: 'txt', text: a.trackFileCount + ' / ' + a.trackCount }) : null);
  }
  function stars(rating) {
    var five = Math.max(0, Math.min(5, (rating || 0) / 2)), out = h('span', { class: 'mu-stars', title: rating ? rating.toFixed(2) + ' / 10' : 'No rating' });
    for (var i = 1; i <= 5; i++) out.appendChild(h('span', { class: 'mu-star' + (five >= i ? ' on' : (five >= i - 0.5 ? ' half' : '')), text: '★' }));
    return out;
  }
  function sortValue(key, a) {
    switch (key) {
      case 'status': return (a.monitored ? 2 : 0) + (a.status === 'continuing' ? 1 : 0);
      case 'name': return sortKey(a.sortName || a.name);
      case 'type': return (a.artistType || '').toLowerCase() || null;
      case 'quality': return (a.quality || '').toLowerCase() || null;
      case 'next': return a.nextAlbum; case 'last': return a.lastAlbum; case 'added': return a.addedAt;
      case 'albums': return a.albumCount; case 'tracks': return a.trackCount; case 'count': return a.trackFileCount;
      case 'path': return (a.path || '').toLowerCase() || null; case 'size': return a.sizeOnDisk; case 'tags': return (a.tags || []).join(',') || null;
      case 'rating': return a.rating; case 'country': return a.country || null; case 'genres': return (a.genres || []).join(',').toLowerCase() || null;
    }
    return null;
  }
  function sorted(list, st) {
    var out = list.slice(), sign = st.dir === 'desc' ? -1 : 1;
    out.sort(function (a, b) {
      var x = sortValue(st.sort, a), y = sortValue(st.sort, b);
      if (x == null && y == null) return sortKey(a.name).localeCompare(sortKey(b.name));
      if (x == null) return 1; if (y == null) return -1;
      if (x < y) return -sign; if (x > y) return sign;
      return sortKey(a.name).localeCompare(sortKey(b.name));
    });
    return out;
  }
  function filtered(list, key) {
    return list.filter(function (a) {
      switch (key) {
        case 'monitored': return a.monitored; case 'unmonitored': return !a.monitored;
        case 'continuing': return a.status !== 'ended'; case 'ended': return a.status === 'ended';
        case 'missing': return missingCount(a) > 0;
      }
      return true;
    });
  }
  function rootOptions(selected, none) {
    var sel = h('select', { class: 'lb-sel' });
    if (none) sel.appendChild(h('option', { value: '', text: none }));
    A.call('GET', '/rootfolder?mediaType=music').then(function (r) {
      (r.ok ? r.data : []).forEach(function (f) {
        var o = h('option', { value: String(f.id), text: f.path + (f.label ? ' (' + f.label + ')' : '') });
        if (f.id === selected) o.selected = true;
        sel.appendChild(o);
      });
    });
    return sel;
  }
  function tagsOf(text) { return text.split(',').map(function (t) { return t.trim(); }).filter(Boolean); }

  // ---- modals shared by the list and an artist's page ----
  function editModal(a, done) {
    var monitored = h('input', { type: 'checkbox' }); monitored.checked = !!a.monitored;
    var newAlbums = L.selectOf([['all', 'All Albums'], ['none', 'None']], a.monitorNewAlbums, function () {});
    var root = rootOptions(a.rootFolderId, '—');
    var path = h('input', { type: 'text', value: a.path || '', class: 'lb-path-in' });
    var move = h('input', { type: 'checkbox' });
    var tags = h('input', { type: 'text', value: (a.tags || []).join(', '), placeholder: 'Comma separated tags' });
    var del = h('button', { class: 'k-btn danger sr-del', type: 'button', text: 'Delete', onclick: function () { mo.close(); deleteModal(a); } });
    var mo = K.modal({
      title: 'Edit - ' + a.name, okText: 'Save',
      body: h('div', { class: 'lb-form' },
        K.row('Monitored', monitored, { tip: 'Download monitored albums from this artist' }),
        K.row('Monitor New Albums', newAlbums, { tip: 'Which new albums should be monitored' }),
        K.row('Root Folder', root), K.row('Path', path), K.row('Move Files', move, { tip: 'Move the folder (and the files in it) to the new root folder or path. Without it only the saved location of the folder changes. Files are moved within one drive.' }), K.row('Tags', tags), del),
      onOk: function () {
        mo.busy(true);
        var body = { monitored: monitored.checked, monitorNewAlbums: newAlbums.value, tags: tagsOf(tags.value) };
        if (root.value && +root.value !== a.rootFolderId) body.rootFolderId = +root.value;
        if (path.value.trim() !== (a.path || '')) body.path = path.value.trim();
        if (move.checked && (body.rootFolderId || body.path)) body.moveFiles = true;
        A.call('PUT', '/library/artists/' + a.id, body).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
          mo.close(); done(r.data);
        });
      }
    });
  }
  // Lidarr's "Preview Rename": the track files whose name would change, old and new, and the ones to rename.
  // Nothing is renamed until the person presses Rename; the server works the names out again and never overwrites.
  function renameModal(a, done) {
    var body = h('div', { class: 'lb-form' }, K.spinner());
    var ticks = [];
    var mo = K.modal({
      title: 'Preview Rename - ' + a.name, okText: 'Rename',
      body: body,
      onOk: function () {
        var ids = ticks.filter(function (t) { return t.cb.checked; }).map(function (t) { return t.id; });
        if (!ids.length) { mo.close(); return; }
        mo.busy(true);
        A.call('POST', '/library/artists/' + a.id + '/rename', { fileIds: ids }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not rename.')); return; }
          var skipped = r.data.results.length - r.data.renamed;
          toast(skipped ? 'warning' : 'success', r.data.renamed + (r.data.renamed === 1 ? ' file' : ' files') + ' renamed' + (skipped ? ', ' + skipped + ' skipped.' : '.'));
          mo.close(); if (done) done();
        });
      }
    });
    A.call('GET', '/library/artists/' + a.id + '/rename').then(function (r) {
      body.textContent = '';
      if (!r.ok) { body.appendChild(K.alert('error', msg(r, 'Could not read the files.'))); return; }
      var items = r.data.items;
      if (!items.length) { body.appendChild(h('p', { text: 'Nothing to rename: every file already has the name Castrarium would give it.' })); return; }
      body.appendChild(h('p', { class: 'dc-sub', text: 'Files stay in the artist folder, in a folder for the album (and one for each disc of a multi-disc album).' }));
      var why = { exists: 'A file with the new name is already there', conflict: 'Two files would get the same name', missing: 'The file is not on disk', unknown: 'The title of this track is not known yet: open its album to load the tracks, then refresh' };
      items.forEach(function (it) {
        var ok = it.status === 'rename';
        var cb = h('input', { type: 'checkbox', checked: ok, disabled: !ok });
        ticks.push({ id: it.fileId, cb: cb });
        body.appendChild(h('label', { class: 'rn-row' + (ok ? '' : ' bad') }, cb,
          h('span', {}, h('div', { class: 'rn-from', text: it.from }), it.to ? h('div', { class: 'rn-to', text: '→ ' + it.to }) : null, ok ? null : h('div', { class: 'lb-rowerr', text: why[it.status] || it.status }))));
      });
    });
  }

  function deleteModal(a) {
    var files = h('input', { type: 'checkbox' });
    var mo = K.modal({
      title: 'Delete - ' + a.name, okText: 'Delete', okClass: 'danger',
      body: h('div', { class: 'lb-form' },
        h('p', { text: 'This removes the artist from the library.' }),
        a.path ? K.row('Delete Files', files, { tip: 'Delete the artist folder and everything in it: ' + a.path }) : null),
      onOk: function () {
        mo.busy(true);
        A.call('DELETE', '/library/artists/' + a.id + '?deleteFiles=' + (files.checked ? 'true' : 'false')).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not delete.')); return; }
          mo.close(); location.hash = '#/music';
        });
      }
    });
  }
  function monitoringModal(title, ids, done) {
    var sel = L.selectOf(MONITOR_API, 'noChange', function () {});
    var mo = K.modal({
      title: title, okText: 'Save',
      body: h('div', { class: 'lb-form' },
        h('p', { class: 'dc-sub', text: 'This setting will only adjust which albums are monitored within an artist. Selecting None will unmonitor the artist' }),
        K.row('Monitoring', sel)),
      onOk: function () {
        if (sel.value === 'noChange') { mo.close(); return; }
        mo.busy(true);
        if (ids.length > 1) { // one request for all of them
          A.call('PUT', '/library/artists/editor/monitoring', { artistIds: ids, monitor: sel.value }).then(function (r) {
            mo.busy(false); mo.close();
            if (!r.ok) toast('error', msg(r, 'Could not update the monitoring.')); else if (r.data.updated < ids.length) toast('error', (ids.length - r.data.updated) + ' could not be updated.');
            done(null);
          });
          return;
        }
        var i = 0, failed = 0, last = null;
        (function next() {
          if (i >= ids.length) { mo.busy(false); mo.close(); if (failed) toast('error', failed + ' could not be updated.'); done(last); return; }
          A.call('PUT', '/library/artists/' + ids[i++] + '/monitoring', { monitor: sel.value }).then(function (r) { if (!r.ok) failed++; else last = r.data; next(); });
        })();
      }
    });
  }
  function linksModal(name, mbid) {
    function row(label, url) { return h('div', { class: 'sr-link' }, h('a', { href: url, target: '_blank', rel: 'noopener noreferrer', text: label })); }
    var rows = [row('MusicBrainz', 'https://musicbrainz.org/' + (name.kind || 'artist') + '/' + mbid)];
    if (name.artist) { rows.push(row('Last.fm', 'https://www.last.fm/music/' + encodeURIComponent(name.artist))); rows.push(row('Discogs', 'https://www.discogs.com/search/?type=artist&q=' + encodeURIComponent(name.artist))); }
    var mo = K.modal({ title: 'Links', okText: 'Close', hideCancel: true, okClass: '', body: h('div', { class: 'sr-links' }, rows), onOk: function () { mo.close(); } });
  }

  // ---- the Artists list ----
  function list(container) {
    var st = load(), all = [], selecting = false, picked = {};
    container.textContent = '';
    var bar = h('div', { class: 'toolbar lb-bar' });
    var body = h('div', { class: 'lb-body' });
    var empty = h('div', { class: 'lb-empty', hidden: true });
    var content = h('div', {});
    var footer = h('div', { class: 'mu-foot' });
    var letters = h('div', { class: 'lb-letters' });
    var selBar = h('div', { class: 'sr-selbar', hidden: true });
    var selectBtn = tbtn('check', 'Select Artists', function () { selecting = !selecting; picked = {}; paintBar(); paint(); });
    var selAll = h('label', { class: 'btn lb-btn sr-selall', hidden: true }, h('input', { type: 'checkbox', onchange: function () {
      var on = this.checked; picked = {}; if (on) visible().forEach(function (a) { picked[a.id] = true; }); paint(); } }), h('span', { text: 'Select All' }));
    var optsBtn = menuLike('grid', 'Options', optionsPanel);
    body.appendChild(empty); body.appendChild(content); body.appendChild(footer);
    container.appendChild(bar);
    container.appendChild(h('div', { class: 'lb-wrap' }, body, letters));
    container.appendChild(selBar);

    function visible() { return sorted(filtered(all, st.filter), st); }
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
    function optionsPanel(pop) {
      function check(label, tip, key) {
        var cb = h('input', { type: 'checkbox', onchange: function () { st.opts[key] = cb.checked; save(st); paint(); } }); cb.checked = !!st.opts[key];
        return h('label', { class: 'sr-opt' }, h('span', {}, h('b', { text: label }), h('i', { text: tip })), cb);
      }
      pop.appendChild(h('label', { class: 'sr-opt' }, h('span', {}, h('b', { text: 'Poster Size' })),
        L.selectOf(POSTER_SIZES, st.opts.size, function (v) { st.opts.size = v; save(st); paint(); })));
      pop.appendChild(check('Detailed Progress Bar', 'Show text on progress bar', 'progress'));
      pop.appendChild(check('Show Name', 'Show artist name under image', 'name'));
      pop.appendChild(check('Show Monitored', 'Show monitored status under image', 'monitored'));
      pop.appendChild(check('Show Quality', 'Show quality under image', 'quality'));
      pop.appendChild(check('Show Tags', 'Show tags under image', 'tags'));
    }
    function tableOptions(pop) {
      COLUMNS.forEach(function (c) {
        var cb = h('input', { type: 'checkbox', onchange: function () { st.cols[c[0]] = cb.checked; save(st); paint(); } }); cb.checked = !!st.cols[c[0]];
        pop.appendChild(h('label', { class: 'sr-opt' }, h('span', {}, h('b', { text: c[1] })), cb));
      });
    }

    function paintBar() {
      bar.textContent = '';
      if (can()) bar.appendChild(L.updateAll('/library/artists', reload));
      if (can()) {
        bar.appendChild(sep());
        selectBtn.querySelector('span').textContent = selecting ? 'Stop Selecting' : 'Select Artists';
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
      bar.appendChild(menuButton('funnel', 'Filter', FILTERS, function () { return st.filter; }, function (v) { st.filter = v; save(st); paint(); }));
    }

    function actions(a, cls) {
      return can() ? h('span', { class: cls || 'sr-acts' },
        h('button', { class: 'lb-ic', type: 'button', title: 'Refresh ' + a.name, 'aria-label': 'Refresh ' + a.name, onclick: function (e) {
          e.preventDefault(); e.stopPropagation();
          A.call('POST', '/library/artists/' + a.id + '/refresh').then(function (r) { toast(r.ok ? 'success' : 'error', r.ok ? a.name + ' refreshed.' : msg(r, 'Refresh failed.')); if (r.ok) reload(); });
        } }, K.icon('refresh')),
        h('button', { class: 'lb-ic', type: 'button', title: 'Edit ' + a.name, 'aria-label': 'Edit ' + a.name, onclick: function (e) {
          e.preventDefault(); e.stopPropagation(); editModal(a, reload);
        } }, K.icon('pencil'))) : null;
    }
    function onPick(a, e) { if (!selecting) return; e.preventDefault(); picked[a.id] = !picked[a.id]; paint(); }
    function href(a) { return '#/music/artist/' + a.id; }

    function card(a) {
      var o = st.opts, line = [];
      if (o.monitored) line.push(a.monitored ? 'Monitored' : 'Unmonitored');
      if (o.quality && a.quality) line.push(a.quality);
      return h('div', { class: 'sr-card' + (picked[a.id] ? ' picked' : ''), 'data-title': sortKey(a.sortName || a.name) },
        h('a', { class: 'sr-poster mu-sq', href: href(a), onclick: function (e) { onPick(a, e); } },
          coverImg('artists', a.id, a.coverMbid, a.name, 250),
          selecting ? h('span', { class: 'sr-pick' + (picked[a.id] ? ' on' : '') }, picked[a.id] ? K.icon('check') : null) : null,
          selecting ? null : actions(a, 'sr-hover')),
        progress(a, o.progress),
        o.name ? h('div', { class: 'sr-name', text: a.name }) : null,
        line.length ? h('div', { class: 'sr-line', text: line.join(' · ') }) : null,
        o.tags && (a.tags || []).length ? h('div', { class: 'sr-line', text: a.tags.join(', ') }) : null);
    }
    function overviewRow(a) {
      return h('div', { class: 'sr-ov' + (picked[a.id] ? ' picked' : ''), 'data-title': sortKey(a.sortName || a.name) },
        h('a', { class: 'sr-ov-poster mu-sq', href: href(a), onclick: function (e) { onPick(a, e); } }, coverImg('artists', a.id, a.coverMbid, a.name, 250)),
        h('div', { class: 'sr-ov-main' },
          h('div', { class: 'sr-ov-title' }, h('a', { href: href(a), text: a.name, onclick: function (e) { onPick(a, e); } }),
            a.monitored ? null : h('span', { class: 'lb-pill off', text: 'Unmonitored' }), actions(a)),
          h('div', { class: 'sr-ov-meta' }, [a.artistType, plural(a.albumCount, 'Album', 'Albums'), a.status === 'ended' ? 'Ended' : 'Continuing', a.quality, a.sizeOnDisk ? size(a.sizeOnDisk) : '', (a.genres || []).join(', ')]
            .filter(Boolean).map(function (t) { return h('span', { text: String(t) }); })),
          progress(a, true),
          h('p', { class: 'sr-ov-text', text: a.overview || '' })));
    }
    function cell(key, a) {
      switch (key) {
        case 'type': return a.artistType || '';
        case 'quality': return a.quality || '';
        case 'next': return dateText(a.nextAlbum);
        case 'last': return dateText(a.lastAlbum);
        case 'albums': return String(a.albumCount);
        case 'tracks': return progress(a, true);
        case 'added': return dateText((a.addedAt || '').slice(0, 10));
        case 'country': return a.country || '';
        case 'genres': return (a.genres || []).join(', ');
        case 'path': return h('span', { class: 'lb-path', text: a.path || '' });
        case 'size': return a.sizeOnDisk ? size(a.sizeOnDisk) : '';
        case 'rating': return a.rating ? Math.round(a.rating * 10) + '%' : '';
        case 'tags': return (a.tags || []).join(', ');
      }
      return '';
    }
    function resort(key) { if (st.sort === key) st.dir = st.dir === 'asc' ? 'desc' : 'asc'; else { st.sort = key; st.dir = 'asc'; } save(st); paint(); }
    function table(rows) {
      var cols = COLUMNS.filter(function (c) { return st.cols[c[0]]; });
      var map = { tracks: 'tracks' };
      var head = h('tr', {}, selecting ? h('th', {}) : null, h('th', { class: 'sr-c' }), h('th', { class: 'sr-c' }),
        h('th', { class: 'sr-sortable', text: 'Artist Name', onclick: function () { resort('name'); } }));
      cols.forEach(function (c) { head.appendChild(h('th', { class: 'sr-sortable', text: c[1], onclick: function () { resort(map[c[0]] || c[0]); } })); });
      head.appendChild(h('th', {}));
      var tb = h('tbody');
      rows.forEach(function (a) {
        var tr = h('tr', { class: picked[a.id] ? 'picked' : '', 'data-title': sortKey(a.sortName || a.name) },
          selecting ? h('td', {}, h('span', { class: 'sr-pick' + (picked[a.id] ? ' on' : ''), onclick: function (e) { onPick(a, e); } }, picked[a.id] ? K.icon('check') : null)) : null,
          h('td', { class: 'sr-c', title: a.monitored ? 'Artist is monitored' : 'Artist is unmonitored' }, K.icon(a.monitored ? 'bookmarkfill' : 'bookmark')),
          h('td', { class: 'sr-c' }, h('span', { class: 'sr-dot ' + (a.status === 'ended' ? 'ended' : 'live'),
            title: a.status === 'ended' ? 'Ended: No more albums are expected' : 'Continuing: More albums are expected' })),
          h('td', {}, h('a', { href: href(a), text: a.name, onclick: function (e) { onPick(a, e); } })));
        cols.forEach(function (c) { tr.appendChild(h('td', {}, cell(c[0], a))); });
        tr.appendChild(h('td', { class: 'sr-end' }, actions(a)));
        tb.appendChild(tr);
      });
      return h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table sr-table' }, h('thead', {}, head), tb));
    }
    function paintLetters() {
      letters.textContent = '';
      if (st.sort !== 'name' || st.view === 'table') return;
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
    // Lidarr's colour legend and totals under the grid.
    function paintFooter() {
      footer.textContent = '';
      if (!all.length || st.view !== 'posters') return;
      function sw(cls, text) { return h('div', { class: 'mu-key' }, h('span', { class: 'sw ' + cls }), h('span', { text: text })); }
      var tracks = 0, files = 0, bytes = 0, cont = 0, mon = 0;
      all.forEach(function (a) { tracks += a.totalTrackCount; files += a.trackFileCount; bytes += a.sizeOnDisk; if (a.status !== 'ended') cont++; if (a.monitored) mon++; });
      function stat(k, v) { return h('div', { class: 'mu-stat' }, h('b', { text: k }), h('span', { text: String(v) })); }
      footer.appendChild(h('div', { class: 'mu-legend' }, sw('info', 'Continuing (All tracks downloaded)'), sw('ok', 'Ended (All tracks downloaded)'),
        sw('bad', 'Missing Tracks (Artist monitored)'), sw('warn', 'Missing Tracks (Artist not monitored)')));
      footer.appendChild(h('div', { class: 'mu-stats' }, stat('Artist', all.length), stat('Inactive', all.length - cont), stat('Continuing', cont), stat('Monitored', mon),
        stat('Unmonitored', all.length - mon), stat('Tracks', tracks), stat('Files', files), stat('Total File Size', size(bytes))));
    }
    function paintSelBar() {
      selBar.hidden = !selecting;
      if (!selecting) return;
      var n = ids().length, none = n === 0;
      selBar.textContent = '';
      selBar.appendChild(h('div', { class: 'sr-selbtns' },
        h('button', { class: 'k-btn', type: 'button', text: 'Edit', disabled: none, onclick: function () { bulkEdit(ids()); } }),
        h('button', { class: 'k-btn', type: 'button', text: 'Set Tags', disabled: none, onclick: function () { setTags(ids()); } }),
        h('button', { class: 'k-btn', type: 'button', text: 'Update Monitoring', disabled: none, onclick: function () { monitoringModal('Monitor Albums', ids(), reload); } }),
        h('button', { class: 'k-btn danger', type: 'button', text: 'Delete', disabled: none, onclick: function () { bulkDelete(ids()); } })));
      selBar.appendChild(h('div', { class: 'sr-selcount', text: n + ' artists selected' }));
    }
    function paint() {
      var rows = visible();
      content.textContent = '';
      empty.hidden = rows.length > 0;
      if (!rows.length) {
        empty.textContent = '';
        empty.appendChild(h('h3', { text: all.length ? 'No artists match.' : 'No artists yet' }));
        if (!all.length) {
          empty.appendChild(h('p', { text: 'To bring in music you already have, use Library Import.' }));
          if (can()) empty.appendChild(h('a', { class: 'btn primary', href: '#/music/import', text: 'Library Import' }));
        }
      } else if (st.view === 'posters') {
        var g = h('div', { class: 'sr-grid mu sz-' + st.opts.size });
        rows.forEach(function (a) { g.appendChild(card(a)); });
        content.appendChild(g);
      } else if (st.view === 'table') content.appendChild(table(rows));
      else rows.forEach(function (a) { content.appendChild(overviewRow(a)); });
      paintLetters(); paintSelBar(); paintFooter();
    }

    function bulkEdit(sel) {
      var NC = ['', 'No Change'];
      var mon = L.selectOf([NC, ['1', 'Monitored'], ['0', 'Unmonitored']], '', function () {});
      var ns = L.selectOf([NC, ['all', 'All Albums'], ['none', 'None']], '', function () {});
      var root = rootOptions(null, 'No Change');
      var move = h('input', { type: 'checkbox' });
      var mo = K.modal({
        title: 'Edit Selected Artists', okText: 'Save',
        body: h('div', { class: 'lb-form' }, K.row('Monitored', mon), K.row('Monitor New Albums', ns), K.row('Root Folder', root), K.row('Move Files', move, { tip: 'Move the folder (and the files in it) to the new root folder or path. Without it only the saved location of the folder changes. Files are moved within one drive.' })),
        onOk: function () {
          var body = { artistIds: sel };
          if (mon.value) body.monitored = mon.value === '1';
          if (ns.value) body.monitorNewAlbums = ns.value;
          if (root.value) { body.rootFolderId = +root.value; if (move.checked) body.moveFiles = true; }
          if (Object.keys(body).length === 1) { mo.close(); return; }
          mo.busy(true);
          A.call('PUT', '/library/artists/editor', body).then(function (r) {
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
        body: h('div', { class: 'lb-form' }, K.row('Tags', tags), K.row('Apply Tags', how, { tip: 'How to apply tags to the selected artists: Add adds them, Remove takes them away, Replace uses only these' })),
        onOk: function () {
          mo.busy(true);
          A.call('PUT', '/library/artists/editor', { artistIds: sel, tags: tagsOf(tags.value), applyTags: how.value }).then(function (r) {
            mo.busy(false);
            if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
            mo.close(); reload();
          });
        }
      });
    }
    function bulkDelete(sel) {
      var files = h('input', { type: 'checkbox' });
      var names = all.filter(function (a) { return sel.indexOf(a.id) >= 0; });
      var mo = K.modal({
        title: 'Delete Selected Artists', okText: 'Delete', okClass: 'danger',
        body: h('div', { class: 'lb-form' },
          h('p', { text: 'Delete ' + plural(sel.length, 'artist', 'artists') + ' from the library?' }),
          h('ul', { class: 'sr-del-list' }, names.slice(0, 15).map(function (a) { return h('li', { text: a.name }); }), names.length > 15 ? h('li', { text: '… and ' + (names.length - 15) + ' more' }) : null),
          K.row('Delete Files', files, { tip: 'Also delete the artist folders and everything in them' })),
        onOk: function () {
          mo.busy(true);
          A.call('POST', '/library/artists/editor/delete', { artistIds: sel, deleteFiles: files.checked }).then(function (r) {
            mo.busy(false);
            if (!r.ok) { toast('error', msg(r, 'Could not delete.')); return; }
            mo.close();
            if (r.data.errors && r.data.errors.length) toast('error', r.data.errors.length + ' could not be deleted: ' + r.data.errors[0]);
            else toast('success', 'Deleted ' + plural(r.data.removed, 'artist', 'artists') + '.');
            picked = {}; reload();
          });
        }
      });
    }
    function reload() {
      A.call('GET', '/library/artists').then(function (r) {
        if (!r.ok) { empty.hidden = false; empty.textContent = msg(r, 'Could not load the library.'); return; }
        all = r.data.results || [];
        Object.keys(picked).forEach(function (k) { if (!all.some(function (a) { return a.id === +k; })) delete picked[k]; });
        paint();
      });
    }
    paintBar(); content.appendChild(K.spinner()); reload();
  }

  // ---- an artist's page ----
  var TYPE_ORDER = ['Album', 'EP', 'Single', 'Other'];
  function artistPage(container, id) {
    container.textContent = '';
    container.appendChild(K.spinner());
    Promise.all([A.call('GET', '/library/artists/' + id), A.call('GET', '/library/artists')]).then(function (rs) {
      container.textContent = '';
      if (!rs[0].ok) { container.appendChild(K.alert('error', msg(rs[0], 'That artist is not in the library.'))); return; }
      var near = rs[1].ok ? sorted(rs[1].data.results, { sort: 'name', dir: 'asc' }) : [];
      var expanded = {}, today = new Date().toISOString().slice(0, 10);

      function show(a) {
        container.textContent = '';
        var groups = {};
        (a.albums || []).forEach(function (al) { var t = TYPE_ORDER.indexOf(al.albumType) >= 0 ? al.albumType : 'Other'; (groups[t] = groups[t] || []).push(al); });
        var types = TYPE_ORDER.filter(function (t) { return groups[t]; });
        if (!Object.keys(expanded).length && types.length) expanded[types[0]] = true;
        var allOpen = types.length > 0 && types.every(function (t) { return expanded[t]; });

        var bar = h('div', { class: 'toolbar lb-bar' });
        if (can()) {
          bar.appendChild(tbtn('refresh', 'Refresh & Scan', function () {
            A.call('POST', '/library/artists/' + id + '/refresh').then(function (x) {
              toast(x.ok ? 'success' : 'error', x.ok ? 'Artist refreshed.' : msg(x, 'Refresh failed.')); if (x.ok) show(x.data);
            });
          }, { title: 'Refresh information and scan disk' }));
          bar.appendChild(tbtn('folder', 'Preview Rename', function () { renameModal(a, function () { A.call('GET', '/library/artists/' + id).then(function (x) { if (x.ok) show(x.data); }); }); },
            { title: 'Show the new names of the track files before renaming them' }));
          bar.appendChild(sep());
          bar.appendChild(tbtn('bookmark', 'Artist Monitoring', function () { monitoringModal('Monitor Albums', [id], function (d) { if (d) show(d); }); }));
          bar.appendChild(tbtn('pencil', 'Edit', function () { editModal(a, show); }));
          bar.appendChild(tbtn('trash', 'Delete', function () { deleteModal(a); }));
        }
        bar.appendChild(h('span', { class: 'lb-grow' }));
        bar.appendChild(tbtn(allOpen ? 'up' : 'down', allOpen ? 'Collapse All' : 'Expand All', function () {
          expanded = {}; if (!allOpen) types.forEach(function (t) { expanded[t] = true; }); show(a);
        }));
        container.appendChild(bar);
        if (a.matchState && a.matchState !== 'ready') {
          var waitTxt = { matching: 'Reading this artist\'s details from MusicBrainz in the background', busy: 'MusicBrainz is busy', blocked: 'MusicBrainz is blocking this server', timeout: 'MusicBrainz did not answer', notfound: 'MusicBrainz does not know this artist' }[a.matchState] || a.matchState;
          var at = a.matchNextAt ? new Date(a.matchNextAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '';
          container.appendChild(h('div', { class: 'lb-wait' },
            K.alert('info', waitTxt + (at && a.matchState !== 'notfound' ? ', retrying at ' + at : '') + '. The albums and details appear when it answers. ' + (a.matchNote || '')),
            can() ? h('button', { class: 'k-btn', type: 'button', text: 'Retry now', onclick: function () {
              A.call('POST', '/library/artists/' + id + '/match/retry').then(function (x) { toast(x.ok ? 'success' : 'error', x.ok ? 'Will try again shortly.' : msg(x, 'Could not retry.')); });
            } }) : null));
        }

        var i = near.map(function (x) { return x.id; }).indexOf(a.id);
        var prev = i > 0 ? near[i - 1] : null, next = i >= 0 && i < near.length - 1 ? near[i + 1] : null;
        function hop(x, dir, label, to) {
          var link = x || to ? h('a', { class: 'sr-hop', href: to || '#/music/artist/' + x.id, title: label + (x ? ' ' + x.name : ''), 'aria-label': label }, K.icon(dir)) : null;
          return link;
        }
        function chip(icon, text, title) { return h('span', { class: 'sr-chip', title: title || '' }, icon ? K.icon(icon) : null, h('span', { text: text })); }
        var monChip = h('button', { class: 'sr-chip btn-ish', type: 'button', title: a.monitored ? 'Monitored: click to unmonitor' : 'Unmonitored: click to monitor', disabled: !can(), onclick: function () {
          A.call('PUT', '/library/artists/' + id, { monitored: !a.monitored }).then(function (x) { if (x.ok) show(x.data); else toast('error', msg(x, 'Could not change monitoring.')); });
        } }, K.icon(a.monitored ? 'bookmarkfill' : 'bookmark'), h('span', { text: a.monitored ? 'Monitored' : 'Unmonitored' }));
        var head = h('div', { class: 'sr-head mu-head' },
          h('div', { class: 'sr-head-in' },
            coverImg('artists', a.id, a.coverMbid, a.name, 500, 'sr-head-poster mu-sqimg'),
            h('div', { class: 'sr-head-info' },
              h('div', { class: 'sr-head-top' }, h('h1', { text: a.name }), h('span', { class: 'lb-grow' }), hop(prev, 'left', 'Go to previous artist'), hop(null, 'up', 'Back to library', '#/music'), hop(next, 'right', 'Go to next artist')),
              h('div', { class: 'lb-meta' },
                a.rating ? h('span', { class: 'sr-rating' }, K.icon('heart'), ' ' + Math.round(a.rating * 10) + '%') : null,
                (a.genres || []).length ? h('span', { text: a.genres.join(', ') }) : null,
                a.disambiguation ? h('span', { text: a.disambiguation }) : null),
              h('div', { class: 'sr-chips' },
                chip('folder', a.path || 'No folder', a.path ? 'Path' : 'The artist has no folder yet'),
                chip('stack', a.sizeOnDisk ? size(a.sizeOnDisk) : '0 B', 'Size on disk'),
                a.quality ? chip('star', a.quality, 'Best file quality') : null,
                monChip,
                chip(a.status === 'ended' ? 'stop' : 'clock', a.status === 'ended' ? 'Ended' : 'Continuing', a.status === 'ended' ? 'Ended: No more albums are expected' : 'Continuing: More albums are expected'),
                h('button', { class: 'sr-chip btn-ish', type: 'button', onclick: function () { linksModal({ kind: 'artist', artist: a.name }, a.mbid); } }, K.icon('external'), h('span', { text: 'Links' }))),
              h('div', { class: 'sr-credit', text: 'Metadata is provided by MusicBrainz' }))));
        container.appendChild(head);

        var sec = h('div', { class: 'lb-sections sr-sections' });
        if (a.overview) sec.appendChild(h('p', { class: 'sr-overview', text: a.overview }));
        if (!types.length) sec.appendChild(h('p', { class: 'dc-sub', text: 'No albums yet. Use Refresh & Scan to read them from MusicBrainz.' }));
        types.forEach(function (t) { sec.appendChild(group(a, t, groups[t])); });
        sec.appendChild(h('p', { class: 'mu-missing', text: 'Missing Albums, Singles, or Other Types? Only albums, EPs and singles are listed.' }));
        container.appendChild(sec);
      }

      function group(a, type, albums) {
        var open = !!expanded[type];
        var files = 0, total = 0, bytes = 0, monitoredAll = true;
        albums.forEach(function (al) { files += al.trackFileCount; total += al.trackCount; bytes += al.sizeOnDisk; if (!al.monitored) monitoredAll = false; });
        var cls = files >= total && total > 0 ? (a.status === 'ended' ? 'ok' : 'info') : (monitoredAll || albums.some(function (x) { return x.monitored; }) ? 'bad' : 'warn');
        var head = h('div', { class: 'sr-season-head', onclick: function () { expanded[type] = !open; show(a); } },
          h('span', { class: 'sr-bm' + (monitoredAll ? ' on' : '') }, K.icon(monitoredAll ? 'bookmarkfill' : 'bookmark')),
          h('h3', { text: type }),
          h('span', { class: 'sr-count ' + cls, text: files + ' / ' + total }),
          bytes ? h('span', { class: 'dc-sub', text: size(bytes) }) : null,
          h('span', { class: 'lb-grow' }), K.icon(open ? 'up' : 'down'));
        var block = h('div', { class: 'sr-season' }, head);
        if (open) {
          var tb = h('tbody');
          albums.slice().sort(function (x, y) { return (y.releaseDate || '9999') < (x.releaseDate || '9999') ? -1 : 1; }).forEach(function (al) {
            var status;
            if (!al.tracksFetched && !al.trackFileCount) status = h('span', { class: 'lb-pill off', title: 'Tracks are read when the album is opened', text: '– / –' });
            else status = h('span', { class: 'lb-pill ' + (al.trackFileCount >= al.trackCount && al.trackCount ? 'ok' : (al.monitored ? 'bad' : 'warn')),
              title: al.trackCount + ' tracks total. ' + al.trackFileCount + ' tracks with files.', text: al.trackFileCount + ' / ' + al.trackCount });
            tb.appendChild(h('tr', {},
              h('td', { class: 'sr-c' }, h('button', { class: 'sr-bm' + (al.monitored ? ' on' : ''), type: 'button', disabled: !can(), title: al.monitored ? 'Monitored, click to unmonitor' : 'Unmonitored, click to monitor', onclick: function () {
                A.call('PUT', '/library/artists/' + a.id + '/albums/monitor', { albumIds: [al.id], monitored: !al.monitored }).then(function (x) { if (x.ok) show(x.data); else toast('error', msg(x, 'Could not change monitoring.')); });
              } }, K.icon(al.monitored ? 'bookmarkfill' : 'bookmark'))),
              h('td', {}, h('a', { href: '#/music/album/' + al.id, text: al.title }), (al.secondaryTypes || []).length ? h('span', { class: 'sr-fin', text: al.secondaryTypes.join(', ') }) : null),
              h('td', { class: 'sr-air', text: al.releaseDate ? dateText(al.releaseDate) : 'TBA', title: al.releaseDate && al.releaseDate > today ? 'Not released yet' : '' }),
              h('td', {}, stars(al.rating)),
              h('td', {}, status)));
          });
          block.appendChild(h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table sr-eps' },
            h('thead', {}, h('tr', {}, h('th', { class: 'sr-c' }), h('th', { text: 'Title' }), h('th', { text: 'Release Date' }), h('th', { text: 'Rating' }), h('th', { text: 'Status' }))), tb)));
        }
        return block;
      }
      show(rs[0].data);
    });
  }

  // ---- an album's page ----
  function albumPage(container, id) {
    container.textContent = '';
    container.appendChild(K.spinner());
    A.call('GET', '/library/albums/' + id).then(function (r) {
      container.textContent = '';
      if (!r.ok) { container.appendChild(K.alert('error', msg(r, 'That album is not in the library.'))); return; }
      function show(al) {
        container.textContent = '';
        var ar = al.artist || {};
        var bar = h('div', { class: 'toolbar lb-bar' });
        if (can()) bar.appendChild(tbtn(al.monitored ? 'bookmarkfill' : 'bookmark', al.monitored ? 'Unmonitor' : 'Monitor', function () {
          A.call('PUT', '/library/albums/' + al.id + '/monitor', { monitored: !al.monitored }).then(function (x) { if (x.ok) show(x.data); else toast('error', msg(x, 'Could not change monitoring.')); });
        }));
        if (can() && window.ISearch) bar.appendChild(tbtn('search', 'Search', function () { window.ISearch.open({ kind: 'music', artist: ar.name, album: al.title }); }, { title: 'Interactive Search: look for releases of this album at your indexers' }));
        bar.appendChild(h('span', { class: 'lb-grow' }));
        bar.appendChild(h('a', { class: 'btn lb-btn', href: '#/music/artist/' + ar.id }, K.icon('left'), h('span', { text: ar.name || 'Artist' })));
        container.appendChild(bar);
        var mins = al.durationMs ? Math.round(al.durationMs / 60000) : 0;
        function chip(icon, text, title) { return h('span', { class: 'sr-chip', title: title || '' }, icon ? K.icon(icon) : null, h('span', { text: text })); }
        function hop(to, dir, label) { return to ? h('a', { class: 'sr-hop', href: '#/music/album/' + to, title: label, 'aria-label': label }, K.icon(dir)) : null; }
        var files = (al.tracks || []).filter(function (t) { return t.hasFile; });
        var bytes = 0; files.forEach(function (t) { bytes += t.file.size; });
        container.appendChild(h('div', { class: 'sr-head mu-head' }, h('div', { class: 'sr-head-in' },
          coverImg('albums', al.id, al.coverMbid, al.title, 500, 'sr-head-poster mu-sqimg'),
          h('div', { class: 'sr-head-info' },
            h('div', { class: 'sr-head-top' }, h('h1', { text: al.title }), h('span', { class: 'lb-grow' }), hop(al.prevAlbumId, 'left', 'Go to previous album'),
              hop(null, 'up', 'Back to artist') || h('a', { class: 'sr-hop', href: '#/music/artist/' + ar.id, title: 'Go to ' + ar.name }, K.icon('up')), hop(al.nextAlbumId, 'right', 'Go to next album')),
            h('div', { class: 'lb-meta' },
              mins ? h('span', { text: mins + ' Minutes' }) : null,
              al.rating ? h('span', { class: 'sr-rating' }, K.icon('heart'), ' ' + Math.round(al.rating * 10) + '%') : null,
              (al.genres || []).length ? h('span', { text: al.genres.join(', ') }) : null),
            h('div', { class: 'sr-chips' },
              chip('clock', al.releaseDate ? dateText(al.releaseDate) : 'TBA', 'Release date'),
              chip('stack', bytes ? size(bytes) : '0 B', 'Size on disk'),
              chip(al.monitored ? 'bookmarkfill' : 'bookmark', al.monitored ? 'Monitored' : 'Unmonitored'),
              chip('info', al.albumType + ((al.secondaryTypes || []).length ? ' · ' + al.secondaryTypes.join(', ') : ''), 'Type'),
              h('button', { class: 'sr-chip btn-ish', type: 'button', onclick: function () { linksModal({ kind: 'release-group', artist: ar.name }, al.mbid); } }, K.icon('external'), h('span', { text: 'Links' }))),
            h('div', { class: 'sr-credit', text: 'Metadata is provided by MusicBrainz' })))));
        var sec = h('div', { class: 'lb-sections sr-sections' });
        var discs = {};
        (al.tracks || []).forEach(function (t) { (discs[t.disc] = discs[t.disc] || []).push(t); });
        var nums = Object.keys(discs).map(Number).sort(function (a, b) { return a - b; });
        if (!nums.length) sec.appendChild(h('p', { class: 'dc-sub', text: 'No tracks could be read for this album yet.' }));
        nums.forEach(function (d) {
          var ts = discs[d].slice().sort(function (a, b) { return a.number - b.number; });
          var have = ts.filter(function (t) { return t.hasFile; }).length;
          var tb = h('tbody');
          ts.forEach(function (t) {
            function dur(ms) { var s = Math.round(ms / 1000); return (s >= 3600 ? Math.floor(s / 3600) + ':' : '') + String(Math.floor(s % 3600 / 60)).padStart(2, '0') + ':' + String(s % 60).padStart(2, '0'); }
            tb.appendChild(h('tr', {},
              h('td', { text: String(t.number) }), h('td', { text: t.title }), h('td', { class: 'sr-air', text: t.durationMs ? dur(t.durationMs) : '' }),
              h('td', { class: 'lb-path', text: t.hasFile ? t.file.relativePath : '' }),
              h('td', {}, t.hasFile ? h('span', { class: 'lb-pill ok', title: size(t.file.size), text: t.file.quality }) : h('span', { class: 'lb-pill ' + (al.monitored ? 'bad' : 'off'), text: al.monitored ? 'Missing' : 'Unmonitored' }))));
          });
          sec.appendChild(h('div', { class: 'sr-season' },
            h('div', { class: 'sr-season-head' }, h('h3', { text: 'CD ' + d }), h('span', { class: 'sr-count ' + (have === ts.length ? 'ok' : (al.monitored ? 'bad' : 'warn')), text: have + ' / ' + ts.length })),
            h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table sr-eps' },
              h('thead', {}, h('tr', {}, h('th', { text: 'Track' }), h('th', { text: 'Title' }), h('th', { text: 'Duration' }), h('th', { text: 'File' }), h('th', { text: 'Status' }))), tb))));
        });
        container.appendChild(sec);
      }
      show(r.data);
    });
  }

  window.Music = { list: list, artist: artistPage, album: albumPage, cover: cover };
})();
