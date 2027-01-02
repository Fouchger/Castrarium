// Interactive Search: look for releases of one title from its own page (a movie, a series or season or episode, an album). It asks the
// indexers through /api/v1/indexers/search with the ids of the title, and lists what they offer. Nothing is downloaded from here.
// Written for Castrarium.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function size(n) {
    if (!(n > 0)) return '—';
    var u = ['B', 'KB', 'MB', 'GB', 'TB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i > 1 ? n.toFixed(2) : n.toFixed(0)) + ' ' + u[i];
  }
  function age(iso) {
    var t = Date.parse(iso);
    if (!t || t < 86400000) return '—';
    var d = Math.floor((Date.now() - t) / 86400000);
    if (d < 1) return 'today';
    if (d < 60) return d + ' d';
    if (d < 730) return Math.round(d / 30) + ' mo';
    return Math.round(d / 365) + ' y';
  }
  var cats = null;
  function loadCats() {
    if (cats) return Promise.resolve(cats);
    return A.call('GET', '/indexers/categories').then(function (r) { cats = r.ok ? r.data : []; return cats; });
  }
  // the top-level category a kind of title belongs to
  var TOP = { movie: 2000, tv: 5000, music: 3000 };

  // open({kind: 'movie'|'tv'|'music', title, year, tmdbId, tvdbId, imdbId, season, episode, artist, album, heading})
  function open(o) {
    var kind = o.kind, body = h('div', { class: 'is-body' }), res = h('div', { class: 'is-res' });
    var q = h('input', { type: 'text', value: kind === 'music' ? [o.artist, o.album].filter(Boolean).join(' ') : o.title || '', 'aria-label': 'Search text' });
    var season = null, episode = null;
    if (kind === 'tv') {
      season = h('input', { type: 'number', min: '0', value: o.season == null ? '' : o.season, placeholder: 'All', class: 'is-num', 'aria-label': 'Season' });
      episode = h('input', { type: 'number', min: '1', value: o.episode == null ? '' : o.episode, placeholder: 'All', class: 'is-num', 'aria-label': 'Episode' });
    }
    var cat = h('select', { 'aria-label': 'Category' }, h('option', { value: '', text: 'All categories' }));
    var go = h('button', { class: 'k-btn primary', type: 'button' }, K.icon('search'), 'Search');
    var controls = h('div', { class: 'is-controls' }, q);
    if (kind === 'tv') controls.appendChild(h('span', { class: 'is-lbl' }, 'Season', season, 'Episode', episode));
    controls.appendChild(cat); controls.appendChild(go);
    body.appendChild(controls); body.appendChild(res);
    var mo = K.modal({ title: o.heading || ('Interactive Search - ' + (o.title || [o.artist, o.album].filter(Boolean).join(' - '))), body: body, hideOk: true, cancelText: 'Close' });
    mo.el.firstChild.classList.add('is-wide');
    loadCats().then(function (list) {
      var top = TOP[kind];
      list.forEach(function (c) {
        if (!top || Math.floor(c.id / 1000) * 1000 !== top) return;
        cat.appendChild(h('option', { value: String(c.id), text: (c.id % 1000 ? '\u00a0\u00a0' : '') + c.name, selected: false }));
      });
    });

    function params(refresh) {
      var p = ['type=' + (kind === 'tv' ? 'tv' : kind === 'music' ? 'music' : 'movie')];
      if (q.value.trim()) p.push('q=' + encodeURIComponent(q.value.trim()));
      if (o.imdbId) p.push('imdbId=' + encodeURIComponent(o.imdbId));
      if (o.tmdbId) p.push('tmdbId=' + o.tmdbId);
      if (o.tvdbId) p.push('tvdbId=' + o.tvdbId);
      if (o.year && kind === 'movie') p.push('year=' + o.year);
      if (kind === 'tv') {
        if (season.value !== '' && +season.value >= 0) p.push('season=' + (+season.value));
        if (episode.value !== '' && +episode.value > 0) p.push('ep=' + (+episode.value));
      }
      if (kind === 'music') {
        if (o.artist) p.push('artist=' + encodeURIComponent(o.artist));
        if (o.album) p.push('album=' + encodeURIComponent(o.album));
      }
      if (cat.value) p.push('cat=' + cat.value);
      if (refresh) p.push('refresh=1');
      return p.join('&');
    }
    var canGrab = !!(window.Users && window.App && window.App.me && window.Users.hasAny(window.App.me, [536870912]));
    // Sends one release to the downloader. The server finds it again from the recent search, so only its ids go over.
    function grabBtn(x) {
      var b = h('button', { class: 'k-btn is-grab', type: 'button', title: 'Send this release to the downloader', text: 'Grab' });
      b.addEventListener('click', function () {
        b.disabled = true; b.textContent = 'Sending…';
        A.call('POST', '/download/grab', { indexerId: x.indexerId, guid: x.guid, mediaType: kind === 'tv' ? 'tv' : kind === 'music' ? 'music' : 'movie', tmdbId: o.tmdbId || 0 }).then(function (r) {
          if (r.ok) { b.textContent = 'Sent'; if (window.UI && UI.toast) UI.toast('Sent to the downloader: ' + x.title, 'success'); return; }
          b.disabled = false; b.textContent = 'Grab';
          if (window.UI && UI.toast) UI.toast((r.data && (r.data.message || r.data.error)) || 'Could not send the release to the downloader.', 'error');
        });
      });
      return b;
    }
    var sortKey = 'seeders', desc = true, last = null;
    function paint() {
      res.textContent = '';
      if (!last) return;
      var outs = last.indexers || [], rows = (last.results || []).slice();
      var bad = outs.filter(function (x) { return x.error; });
      var note = rows.length + (rows.length === 1 ? ' result' : ' results') + ' from ' + (outs.length - bad.length) + ' of ' + outs.length + (outs.length === 1 ? ' indexer.' : ' indexers.');
      var line = h('p', { class: 'dc-sub', text: note + (last.cached ? ' From the cache, ' + Math.max(1, Math.round((Date.now() - Date.parse(last.cachedAt)) / 60000)) + ' min old.' : '') });
      if (last.cached) line.appendChild(h('button', { class: 'k-btn is-again', type: 'button', text: 'Search again', onclick: function () { run(true); } }));
      res.appendChild(line);
      bad.forEach(function (x) { res.appendChild(K.alert('warning', x.name + ': ' + x.error)); });
      if (!rows.length) { if (!bad.length) res.appendChild(h('div', { class: 'lb-empty' }, h('p', { text: 'No results found.' }))); return; }
      rows.sort(function (a, b) {
        var x = sortKey === 'title' || sortKey === 'indexer' ? String(a[sortKey]).toLowerCase() : sortKey === 'publishDate' ? Date.parse(a.publishDate) || 0 : (a[sortKey] || 0);
        var y = sortKey === 'title' || sortKey === 'indexer' ? String(b[sortKey]).toLowerCase() : sortKey === 'publishDate' ? Date.parse(b.publishDate) || 0 : (b[sortKey] || 0);
        return (x < y ? -1 : x > y ? 1 : 0) * (desc ? -1 : 1);
      });
      var head = h('tr', {});
      [['title', 'Title'], ['indexer', 'Indexer'], ['size', 'Size'], ['publishDate', 'Age'], ['seeders', 'Seeders'], ['peers', 'Peers']].forEach(function (c) {
        head.appendChild(h('th', { class: 'is-sort', 'aria-sort': sortKey === c[0] ? (desc ? 'descending' : 'ascending') : 'none' },
          h('button', { type: 'button', class: 'is-th', text: c[1] + (sortKey === c[0] ? (desc ? ' \u25BE' : ' \u25B4') : ''), onclick: function () {
            if (sortKey === c[0]) desc = !desc; else { sortKey = c[0]; desc = c[0] !== 'title' && c[0] !== 'indexer'; }
            paint();
          } })));
      });
      if (canGrab) head.appendChild(h('th', { 'aria-label': 'Grab' }));
      var tb = h('tbody');
      rows.forEach(function (x) {
        var title = x.infoUrl && /^https?:/i.test(x.infoUrl) ? h('a', { href: x.infoUrl, target: '_blank', rel: 'noreferrer noopener', text: x.title }) : h('span', { text: x.title });
        var tor = x.protocol !== 'newznab';
        tb.appendChild(h('tr', {}, h('td', { class: 'ix-title' }, title, x.freeleech ? h('span', { class: 'k-badge success ix-free', text: 'Freeleech' }) : null),
          h('td', { text: x.indexer }), h('td', { text: size(x.size) }), h('td', { text: age(x.publishDate), title: x.publishDate }),
          h('td', { text: tor ? String(x.seeders) : '—' }), h('td', { text: tor ? String(x.peers) : '—' }), canGrab ? h('td', {}, tor ? grabBtn(x) : null) : null));
      });
      res.appendChild(h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table ix-table' }, h('thead', {}, head), tb)));
    }
    function run(refresh) {
      res.textContent = ''; res.appendChild(K.spinner()); go.disabled = true;
      A.call('GET', '/indexers/search?' + params(refresh)).then(function (r) {
        go.disabled = false; res.textContent = '';
        if (!r.ok) { res.appendChild(K.alert('error', (r.data && (r.data.message || r.data.error)) || 'The search failed.')); return; }
        last = r.data; paint();
      });
    }
    go.addEventListener('click', function () { run(false); });
    q.addEventListener('keydown', function (e) { if (e.key === 'Enter') run(false); });
    run(false);
    return mo;
  }

  window.ISearch = { open: open };
})();
