// Header search and the Search Results page, as in Seerr (MIT), https://github.com/seerr-team/seerr:
// src/components/Layout/SearchInput, src/hooks/useSearchInput.ts and src/components/Search. Re-written in plain
// JavaScript, not copied. See THIRD_PARTY_LICENSES/seerr/NOTICE.md.
// Typing goes to #/search?query=... after a pause of 300 ms (a new history entry the first time, a replaced one while
// already on the page); Enter only leaves the box; the clear button empties it and goes back to where the person was;
// leaving the box empty does the same.
(function () {
  'use strict';
  var input = document.querySelector('.header-search');
  if (!input) return;
  var h = K.h;

  var open = false, lastRoute = null, timer = null, wrap = h('div', { class: 'hs' });
  input.placeholder = 'Search Movies & Series';
  input.autocomplete = 'off';
  input.parentNode.insertBefore(wrap, input);
  var clearBtn = h('button', { class: 'hs-clear', type: 'button', 'aria-label': 'Clear', title: 'Clear', hidden: true }, UI.icon('xcircle'));
  wrap.appendChild(h('span', { class: 'hs-icon', 'aria-hidden': 'true' }, UI.icon('search')));
  wrap.appendChild(input); wrap.appendChild(clearBtn);

  function onSearchPage() { return location.hash.replace(/^#/, '').split('?')[0] === '/search'; }
  function queryNow() {
    var m = location.hash.match(/[?&]query=([^&]*)/);
    try { return m ? decodeURIComponent(m[1].replace(/\+/g, ' ')) : ''; } catch (e) { return ''; }
  }
  function sync() { wrap.classList.toggle('open', open); clearBtn.hidden = input.value.length === 0; }

  // the box closes: back to the page the person came from, or home when they came by a link
  function closed() {
    if (input.value === '' && onSearchPage() && !open) {
      if (lastRoute) location.hash = lastRoute; else location.replace('#/');
      window.scrollTo(0, 0);
    }
  }
  function go() {
    var v = input.value;
    if (v === '' || !open) return;
    var to = '#/search?query=' + encodeURIComponent(v);
    if (onSearchPage()) { if (queryNow() !== v) location.replace(to); }
    else { lastRoute = location.hash || '#/'; location.hash = to; window.scrollTo(0, 0); }
  }

  input.addEventListener('input', function () { sync(); clearTimeout(timer); if (onSeriesPage()) { ddInput(); return; } timer = setTimeout(go, 300); });
  input.addEventListener('focus', function () { open = true; sync(); if (onSeriesPage() && input.value) ddInput(); });
  input.addEventListener('blur', function () { setTimeout(closeDD, 120); if (input.value === '') { open = false; sync(); closed(); } });
  input.addEventListener('keyup', function (e) { if (e.key === 'Enter') { e.preventDefault(); input.blur(); } });
  clearBtn.addEventListener('click', function () { clearTimeout(timer); closeDD(); open = false; input.value = ''; sync(); closed(); });

  // the box shows what the address says: a link to a search fills it, leaving the page empties it (unless it is being typed in)
  function follow() {
    var q = queryNow();
    if (onSearchPage()) { open = true; if (document.activeElement !== input && input.value !== q) input.value = q; }
    else if (document.activeElement !== input) { input.value = ''; open = false; }
    sync();
  }
  window.addEventListener('hashchange', follow);
  follow();

  // ---- the Series page: Sonarr's search box ----
  // On the Series page (the list and a series) typing lists the series already in the library, matched on the title and
  // on the other names of a series, loosely (EXISTING SERIES), and an entry that searches for a new one (ADD NEW SERIES),
  // which opens the same Search Results page as the box does everywhere else, where a series is requested and added.
  // Up and Down move, Enter opens the highlighted entry, Escape and the clear button close the list.
  var lib = null, libAt = 0, libKind = null, dd = null, rows = [], at = 0;
  // the page the list is for: the Series or the Movies page, or a single series or movie
  function kind() { var m = location.hash.match(/^#\/(series|movies)(\/\d+)?$/); return m ? m[1] : null; }
  function onSeriesPage() { return !!kind(); }
  function norm(s) { return String(s || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim(); }
  function lev(a, b) {
    var p = [], i, j, c;
    for (j = 0; j <= b.length; j++) p[j] = j;
    for (i = 1; i <= a.length; i++) { var prev = p[0]; p[0] = i; for (j = 1; j <= b.length; j++) { c = p[j]; p[j] = Math.min(p[j] + 1, p[j - 1] + 1, prev + (a[i - 1] === b[j - 1] ? 0 : 1)); prev = c; } }
    return p[b.length];
  }
  function subseq(t, w) { var i = 0; for (var k = 0; k < w.length && i < t.length; k++) if (w[k] === t[i]) i++; return i === t.length; }
  // how well one name fits the query: 0 = no match, larger is better
  function fit(name, q) {
    var n = norm(name), qs = norm(q);
    if (!n || !qs) return 0;
    if (n === qs) return 100;
    if (n.indexOf(qs) === 0) return 90;
    if (n.indexOf(' ' + qs) >= 0) return 80;
    if (n.indexOf(qs) >= 0) return 70;
    var words = n.split(' '), score = 60;
    var ok = qs.split(' ').every(function (t) {
      var best = false;
      words.forEach(function (w) {
        if (w.indexOf(t) === 0) best = true;
        else if (t.length <= 3 && w[0] === t[0] && subseq(t, w)) { best = true; score = Math.min(score, 40); }
        else if (t.length >= 4 && lev(t, w.slice(0, t.length)) <= (t.length >= 7 ? 2 : 1)) { best = true; score = Math.min(score, 40); }
      });
      return best;
    });
    return ok ? score : 0;
  }
  function matches(q) {
    var out = [];
    (libKind === kind() ? lib || [] : []).forEach(function (s) {
      var best = fit(s.title, q), via = null;
      (s.alternateTitles || (s.originalTitle ? [s.originalTitle] : [])).forEach(function (a) { var f = fit(a, q) - 5; if (f > best) { best = f; via = a; } });
      if (best > 0) out.push({ s: s, score: best, via: via });
    });
    out.sort(function (a, b) { return b.score - a.score || a.s.title.localeCompare(b.s.title); });
    return out.slice(0, 6);
  }
  function allMovies() {
    var all = [];
    function page(p) {
      return CastrariumAPI.call('GET', '/library/movies?page=' + p + '&pageSize=200&sort=title').then(function (r) {
        if (!r.ok) return null;
        all = all.concat(r.data.results || []);
        return p < ((r.data.pageInfo && r.data.pageInfo.pages) || 1) ? page(p + 1) : all;
      });
    }
    return page(1);
  }
  function loadLibrary() {
    var k = kind();
    if (lib && libKind === k && Date.now() - libAt < 30000) return Promise.resolve();
    if (k === 'movies') return allMovies().then(function (l) { if (l) { lib = l; libKind = k; libAt = Date.now(); } });
    return CastrariumAPI.call('GET', '/library/series').then(function (r) { if (r.ok) { lib = r.data.results || []; libKind = k; libAt = Date.now(); } });
  }
  function closeDD() { if (dd) { dd.remove(); dd = null; } rows = []; }
  function choose(row) {
    var v = input.value;
    closeDD();
    if (row && row.href) { location.hash = row.href; input.blur(); return; }
    lastRoute = location.hash || '#/'; location.hash = '#/search?query=' + encodeURIComponent(v);
    window.scrollTo(0, 0);
  }
  function paintDD() {
    var v = input.value.trim();
    if (!v || !onSeriesPage() || !open) { closeDD(); return; }
    var found = matches(v);
    rows = found.map(function (m) { return { href: '#/' + kind() + '/' + m.s.id, m: m }; });
    rows.push({ href: null });
    if (at >= rows.length) at = 0;
    if (!dd) { dd = h('div', { class: 'hs-dd', role: 'listbox' }); wrap.appendChild(dd); }
    dd.textContent = '';
    var i = 0;
    if (found.length) {
      dd.appendChild(h('div', { class: 'hs-h', text: kind() === 'movies' ? 'Existing Movies' : 'Existing Series' }));
      found.forEach(function (m) {
        var idx = i++, s = m.s;
        var poster = s.posterPath ? h('img', { src: '/imageproxy/tmdb/t/p/w92' + s.posterPath, alt: '' }) : h('span', { class: 'np' });
        dd.appendChild(h('a', { class: 'hs-row' + (idx === at ? ' on' : ''), href: '#/' + kind() + '/' + s.id, role: 'option', onmousedown: function (e) { e.preventDefault(); }, onclick: function (e) { e.preventDefault(); choose(rows[idx]); } },
          poster, h('span', { class: 'hs-t' }, h('span', { class: 'n', text: s.title + (s.year ? ' (' + s.year + ')' : '') }), m.via ? h('span', { class: 'a', text: (kind() === 'movies' ? 'Original title: ' : 'Also known as ') + m.via }) : null)));
      });
    }
    dd.appendChild(h('div', { class: 'hs-h', text: kind() === 'movies' ? 'Add New Movie' : 'Add New Series' }));
    var ai = i;
    dd.appendChild(h('a', { class: 'hs-row' + (ai === at ? ' on' : ''), href: '#/search?query=' + encodeURIComponent(v), role: 'option', onmousedown: function (e) { e.preventDefault(); }, onclick: function (e) { e.preventDefault(); choose(rows[ai]); } },
      UI.icon('search'), h('span', { class: 'hs-t' }, h('span', { class: 'n', text: 'Search for ' + v }))));
  }
  function ddInput() { at = 0; loadLibrary().then(paintDD, paintDD); paintDD(); }
  input.addEventListener('keydown', function (e) {
    if (!dd) return;
    if (e.key === 'ArrowDown') { e.preventDefault(); at = (at + 1) % rows.length; paintDD(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); at = (at - 1 + rows.length) % rows.length; paintDD(); }
    else if (e.key === 'Enter') { e.preventDefault(); clearTimeout(timer); choose(rows[at]); }
    else if (e.key === 'Escape') { closeDD(); }
  }, true);
  window.addEventListener('hashchange', function () { if (!onSeriesPage()) closeDD(); });

  // ---- the page ----
  function page(container) {
    var q = queryNow();
    container.textContent = '';
    var box = h('div', {});
    container.appendChild(h('div', { class: 'dc-page' }, h('div', { class: 'dc-top' }, h('h2', { class: 'dc-title' }, h('span', { class: 'g', text: 'Search Results' }))), box));
    if (!input.value && q) input.value = q;
    sync();
    Discover.kit.listView(box, { showAll: true, endpoint: '/search', query: function () { return 'query=' + encodeURIComponent(q); } });
  }

  window.Search = { page: page };
})();
