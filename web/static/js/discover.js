// Discover, Movies and Series pages. Behaviour and layout follow Seerr's Discover area; colours come from
// the Castrarium theme. Everything is built with DOM nodes (no innerHTML).
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;

  // ---- helpers ----
  function get(path) { return A.call('GET', path).then(function (r) { if (r.ok) return r.data; throw r; }); }
  // Settings > General: Hide Available Media, Hide Blocklisted Items, Hide Requested Media (as Seerr's lists). Only movies and series are
  // left out; search results are always shown in full. Blocklisted titles are hidden only for people who manage the blocklist.
  function hidden(it) {
    var p = (window.App && window.App.pub) || {}, mi = it.mediaInfo;
    if ((it.mediaType !== 'movie' && it.mediaType !== 'tv') || !mi) return false;
    if (p.hideAvailable && (mi.status === 5 || mi.status === 4)) return true;
    if (p.hideBlocklisted && mi.status === 6 && window.Users && window.App.me && window.Users.hasAny(window.App.me, [268435456])) return true;
    if (p.hideRequested && (mi.requests || []).some(function (r) { return r.status === 1 || r.status === 2; })) return true;
    return false;
  }
  function img(size, p) { return p ? '/imageproxy/tmdb/t/p/' + size + p : ''; }
  function plural(n, one, many) { return n === 1 ? one : many; }
  function today() { var d = new Date(); return new Date(d - d.getTimezoneOffset() * 60000).toISOString().split('T')[0]; }
  function enc(s) { return encodeURIComponent(s); }
  function hashPath() { return location.hash.replace(/^#/, '').split('?')[0]; }
  function hashQuery() {
    var q = {}, s = location.hash.split('?')[1] || '';
    s.split('&').forEach(function (p) { if (p) { var kv = p.split('='); q[decodeURIComponent(kv[0])] = decodeURIComponent((kv[1] || '').replace(/\+/g, ' ')); } });
    return q;
  }
  function qs(o) { return Object.keys(o).filter(function (k) { return o[k] !== '' && o[k] != null; }).map(function (k) { return enc(k) + '=' + enc(o[k]); }).join('&'); }
  function setHash(path, q) { var s = qs(q); history.replaceState(null, '', '#' + path + (s ? '?' + s : '')); }
  function noop() {}

  // ---- cards ----
  var coarse = window.matchMedia && window.matchMedia('(hover: none)').matches;

  function titleCard(it, o) {
    o = o || {};
    var mt = it.mediaType, title = it.title || it.name || '', year = (it.releaseDate || it.firstAirDate || '').slice(0, 4);
    var status = it.mediaInfo && it.mediaInfo.status;
    var wrap = h('div', { class: 'tc' + (o.expand ? ' expand' : '') + (it.posterPath ? '' : ' noimg'), 'data-testid': 'title-card' });
    var poster = it.posterPath ? h('img', { class: 'tc-img', src: img('w300', it.posterPath), alt: '', loading: 'lazy' })
      : h('div', { class: 'tc-img', style: 'display:flex;align-items:center;justify-content:center;color:var(--inkFaint)' }, K.icon('inbox'));
    var top = h('div', { class: 'tc-top' }, h('span', { class: 'tc-pill ' + (mt === 'tv' ? 'tv' : 'movie'), text: mt === 'tv' ? 'Series' : mt === 'collection' ? 'Collection' : 'Movie' }),
      status === 5 ? h('span', { class: 'tc-badge ok', title: 'Available' }, K.icon('check')) : null);
    var link = h('a', { href: '#/' + mt + '/' + it.id },
      year ? h('div', { class: 'y', text: year }) : null, h('h1', { text: title }), it.overview ? h('p', { text: it.overview }) : null);
    var over = h('div', { class: 'tc-over' }, link);
    var st = it.mediaInfo ? it.mediaInfo.status : 0;
    if ((mt === 'movie' || mt === 'tv') && window.Requests && window.Requests.canRequest(mt) && (!it.mediaInfo || st === 1 || st === 7)) {
      var rb = h('button', { type: 'button', class: 'tc-req' }, K.icon('plus'), h('span', { text: 'Request' }));
      rb.addEventListener('click', function (e) {
        e.preventDefault(); e.stopPropagation();
        window.Requests.quick(it, mt, function () { rb.replaceWith(h('span', { class: 'tc-req done', text: 'Pending' })); });
      });
      over.appendChild(rb);
    }
    var inner = h('div', { class: 'tc-in' }, poster, top, over);
    wrap.appendChild(inner);
    if (!coarse) {
      wrap.addEventListener('mouseenter', function () { wrap.classList.add('open'); });
      wrap.addEventListener('mouseleave', function () { wrap.classList.remove('open'); });
    } else {
      link.addEventListener('click', function (e) { if (!wrap.classList.contains('open')) { e.preventDefault(); wrap.classList.add('open'); } });
    }
    return wrap;
  }

  function placeholderCard(o) { return h('div', { class: 'tc ph' + (o && o.expand ? ' expand' : '') }, h('div', { class: 'tc-in' })); }
  function requestPlaceholder() { return h('div', { class: 'rc rc-ph' }); }

  function personCard(it, o) {
    o = o || {};
    var pic = it.profilePath ? h('img', { src: img('w300', it.profilePath), alt: '', loading: 'lazy' }) : K.icon('userc');
    return h('a', { class: 'pc' + (o.expand ? ' expand' : ''), href: '#/person/' + it.id },
      h('div', { class: 'pc-in' }, h('div', { class: 'pc-body' }, h('div', { class: 'pc-img' }, pic), h('div', { class: 'pc-name', text: it.name }), it.sub ? h('div', { class: 'pc-sub', text: it.sub }) : null)));
  }

  function cardFor(it, o) {
    if (it.mediaType === 'person') return personCard(it, o);
    if (it.mediaType === 'movie' || it.mediaType === 'tv' || it.mediaType === 'collection') return titleCard(it, o);
    return null;
  }

  function showMoreCard(href, posters) {
    var grid = h('div', { class: 'sm-grid' }, posters.slice(0, 4).map(function (p) { return h('img', { src: img('w300', p), alt: '', loading: 'lazy' }); }));
    return h('a', { class: 'sm-card', href: href }, h('div', { class: 'sm-in' }, grid,
      h('div', { class: 'sm-text' }, K.icon('arrowcircle'), h('div', { text: 'See More' }))));
  }

  var TONES = { black: ['1F2937', 'D1D5DB'], red: ['991B1B', 'FCA5A5'], darkred: ['1F2937', 'F87171'], blue: ['032541', '01b4e4'], lightblue: ['1F2937', '60A5FA'],
    darkblue: ['1F2937', '2864d2'], orange: ['92400E', 'FCD34D'], lightgreen: ['065F46', '6EE7B7'], green: ['087d29', '21cb51'], purple: ['5B21B6', 'C4B5FD'],
    yellow: ['777e0d', 'e4ed55'], darkorange: ['552c01', 'd47c1d'], pink: ['9D174D', 'F9A8D4'], darkpurple: ['480c8b', 'a96bef'] };
  var GENRE_TONE = { 28: 'red', 12: 'darkpurple', 16: 'blue', 35: 'orange', 80: 'darkblue', 99: 'lightgreen', 18: 'pink', 10751: 'yellow', 14: 'lightblue', 36: 'orange',
    27: 'black', 10402: 'blue', 9648: 'purple', 10749: 'pink', 878: 'lightblue', 10770: 'red', 53: 'black', 10752: 'darkred', 37: 'orange', 10759: 'darkpurple',
    10762: 'blue', 10763: 'black', 10764: 'darkorange', 10765: 'lightblue', 10766: 'pink', 10767: 'lightgreen', 10768: 'darkred' };

  function genreCard(g, href, o) {
    var t = TONES[GENRE_TONE[g.id] || 'black'], b = g.backdrops && (g.backdrops[4] || g.backdrops[0]);
    var card = h('a', { class: 'gc' + (o && o.expand ? ' expand' : ''), href: href, style: 'background-color:#' + t[0] },
      b ? h('img', { class: 'gi', src: img('w780', b), alt: '', loading: 'lazy' }) : null,
      h('div', { class: 'tone', style: 'background:#' + t[1] }), h('div', { class: 'shade' }), h('span', { text: g.name }));
    return card;
  }

  function companyCard(name, logo, href) {
    return h('a', { class: 'cc', href: href, title: name }, h('img', { src: img('w780', logo), alt: name, loading: 'lazy' }), h('div', { class: 'fade' }));
  }

  // ---- slider ----
  function slider(o) {
    var track = h('div', { class: 'dc-track' });
    var left = h('button', { type: 'button', 'aria-label': 'Previous', disabled: true }, K.icon('left'));
    var right = h('button', { type: 'button', 'aria-label': 'Next', disabled: true }, K.icon('right'));
    var titleInner = h('span', { text: o.title });
    var title = o.href ? h('a', { class: 'dc-stitle', href: o.href }, titleInner, K.icon('arrowcircle')) : h('div', { class: 'dc-stitle' }, titleInner);
    var root = h('section', { class: 'dc-slider' }, h('div', { class: 'dc-shead' }, title, h('div', { class: 'dc-arrows' }, left, right)), track);
    function edges() {
      var max = track.scrollWidth - track.clientWidth;
      left.disabled = track.scrollLeft <= 5;
      right.disabled = max <= 5 || track.scrollLeft >= max - 5;
    }
    var t; track.addEventListener('scroll', function () { clearTimeout(t); t = setTimeout(edges, 50); });
    window.addEventListener('resize', function () { if (root.isConnected) edges(); });
    function by(dir) {
      var item = track.querySelector('.dc-item'); if (!item) return;
      var w = item.offsetWidth, vis = Math.max(1, Math.floor(track.clientWidth / w));
      track.scrollTo({ left: track.scrollLeft + dir * vis * w, behavior: 'smooth' });
    }
    left.addEventListener('click', function () { by(-1); });
    right.addEventListener('click', function () { by(1); });
    function fill(nodes) {
      track.textContent = '';
      nodes.forEach(function (n) { if (n) track.appendChild(h('div', { class: 'dc-item' }, n)); });
      setTimeout(edges, 0);
    }
    var ph = []; for (var i = 0; i < 10; i++) ph.push(o.placeholder ? o.placeholder() : placeholderCard());
    fill(ph);
    root.fill = fill; root.empty = function (m) { track.textContent = ''; var d = h('div', { class: 'dc-empty', style: 'width:100%' }); if (m && m.nodeType) d.appendChild(m); else d.textContent = m || 'No results.'; track.appendChild(d); };
    return root;
  }

  // Slider of titles from a discover endpoint: first 20, plus a "See More" card when there are more.
  function mediaSlider(title, href, url, extra) {
    var s = slider({ title: title, href: href });
    var base = url + '?' + (extra ? extra + '&' : '');
    Promise.all([get(base + 'page=1'), get(base + 'page=2').catch(function () { return { results: [] }; })]).then(function (rs) {
      var items = rs[0].results.concat(rs[1].results).filter(function (x) { return !hidden(x); });
      var seen = {}; items = items.filter(function (x) { var k = x.mediaType + x.id; if (seen[k]) return false; seen[k] = 1; return true; });
      var cards = items.slice(0, 20).map(function (it) { return cardFor(it); });
      if (items.length > 20 && href) cards.push(showMoreCard(href, items.slice(20, 24).map(function (x) { return x.posterPath || x.profilePath; }).filter(Boolean)));
      if (!cards.length) s.empty(); else s.fill(cards);
    }).catch(function () { s.empty('Something went wrong while loading this list.'); });
    return s;
  }

  function genreSlider(kind, title, href) {
    var s = slider({ title: title, href: href, placeholder: function () { return h('div', { class: 'gc', style: 'opacity:.4' }); } });
    var base = kind === 'movie' ? '#/discover/movies?genre=' : '#/discover/tv?genre=';
    get('/discover/genreslider/' + kind).then(function (gs) { s.fill(gs.map(function (g) { return genreCard(g, base + g.id); })); })
      .catch(function () { s.empty('Something went wrong while loading this list.'); });
    return s;
  }

  var STUDIOS = [['Disney', 2, '/wdrCwmRnLFJhEoH8GSfymY85KHT.png'], ['20th Century Studios', 127928, '/h0rjX5vjW5r8yEnUBStFarjcLT4.png'], ['Sony Pictures', 34, '/GagSvqWlyPdkFHMfQ3pNq6ix9P.png'],
    ['Warner Bros. Pictures', 174, '/ky0xOc5OrhzkZ1N6KyUxacfQsCk.png'], ['Universal', 33, '/8lvHyhjr8oUKOOy2dKXoALWKdp0.png'], ['Paramount', 4, '/fycMZt242LVjagMByZOLUGbCvv3.png'],
    ['Pixar', 3, '/1TjvGVDMYsj6JBxOAkUHpPEwLf7.png'], ['Dreamworks', 521, '/kP7t6RwGz2AvvTkvnI1uteEwHet.png'], ['Marvel Studios', 420, '/hUzeosd33nzE5MCNsZxCGEKTXaQ.png'],
    ['DC', 9993, '/2Tc1P3Ac8M479naPp1kYT3izLS5.png'], ['A24', 41077, '/1ZXsGaFPgrgS6ZZGS37AqD5uU12.png']];
  var NETWORKS = [['Netflix', 213, '/wwemzKWzjKYJFfCeiB57q3r4Bcm.png'], ['Disney+', 2739, '/gJ8VX6JSu3ciXHuC2dDGAo2lvwM.png'], ['Prime Video', 1024, '/ifhbNuuVnlwYy5oXA5VIb2YR8AZ.png'],
    ['Apple TV+', 2552, '/4KAy34EHvRM25Ih8wb82AuGU7zJ.png'], ['Hulu', 453, '/pqUTCleNUiTLAVlelGxUgWn1ELh.png'], ['HBO', 49, '/tuomPhY2UtuPTqqFnKMVHvSb724.png'],
    ['Discovery+', 4353, '/1D1bS3Dyw4ScYnFWTlBOvJXC3nb.png'], ['ABC', 2, '/ndAvF4JLsliGreX87jAc9GdjmJY.png'], ['FOX', 19, '/1DSpHrWyOORkL9N2QHX7Adt31mQ.png'],
    ['Cinemax', 359, '/6mSHSquNpfLgDdv6VnOOvC5Uz2h.png'], ['AMC', 174, '/pmvRmATOCaDykE6JrVoeYxlFHw3.png'], ['Showtime', 67, '/Allse9kbjiP6ExaQrnSpIhkurEi.png'],
    ['Starz', 318, '/8GJjw3HHsAJYwIWKIPBPfqMxlEa.png'], ['The CW', 71, '/ge9hzeaU7nMtQ4PjkFlc68dGAJ9.png'], ['NBC', 6, '/o3OedEP0f9mfZr33jz2BfXOUK5.png'],
    ['CBS', 16, '/nm8d7P7MJNiBLdgIzUK0gkuEA4r.png'], ['Paramount+', 4330, '/fi83B1oztoS47xxcemFdPMhIzK.png'], ['BBC One', 4, '/mVn7xESaTNmjBUyUtGNvDQd3CT1.png'],
    ['Cartoon Network', 56, '/c5OC6oVCg6QP4eqzW6XIq17CQjI.png'], ['Adult Swim', 80, '/9AKyspxVzywuaMuZ1Bvilu8sXly.png'], ['Nickelodeon', 13, '/ikZXxg6GnwpzqiZbRPhJGaZapqB.png'],
    ['Peacock', 3353, '/gIAcGTjKKr0KOHL5s4O36roJ8p7.png']];

  function companySlider(title, list, base) {
    var s = slider({ title: title });
    s.fill(list.map(function (c) { return companyCard(c[0], c[2], base + c[1]); }));
    return s;
  }

  // A request in the Recent Requests row, as Seerr's RequestCard: backdrop, poster, year and type, title, who asked,
  // the seasons (series), and the status.
  function requestCard(x, t, onChange) {
    var isTv = x.type === 'tv', title = t.title || t.name || '', year = (t.releaseDate || t.firstAirDate || '').slice(0, 4);
    var RL = window.RequestList || {};
    var bg = t.backdropPath ? 'background-image:linear-gradient(90deg,rgba(17,24,39,.92) 0%,rgba(17,24,39,.6) 100%),url(' + img('w1280', t.backdropPath) + ')' : '';
    var poster = t.posterPath ? h('img', { class: 'rc-poster', src: img('w300', t.posterPath), alt: '', loading: 'lazy' }) : h('div', { class: 'rc-poster rc-none' }, K.icon('inbox'));
    var fields = [];
    var mayView = !!window.App.me && window.Users.hasAny(window.App.me, [16, 16384]);
    if (mayView) fields.push(h('div', { class: 'rc-f' }, h('span', { class: 'l', text: 'Requested by' }), RL.userLink ? RL.userLink(x.requestedBy) : h('span', { text: (x.requestedBy && x.requestedBy.displayName) || 'Unknown' })));
    if (isTv && x.seasons && x.seasons.length) {
      fields.push(h('div', { class: 'rc-f' }, h('span', { class: 'l', text: x.seasons.length === 1 ? 'Season' : 'Seasons' }),
        h('span', { class: 'rc-seasons' }, x.seasons.map(function (s) { return h('span', { text: s.seasonNumber === 0 ? 'Specials' : String(s.seasonNumber) }); }))));
    }
    fields.push(h('div', { class: 'rc-f' }, h('span', { class: 'l', text: 'Status' }), RL.statusBadge ? RL.statusBadge(x) : h('span', {})));
    return h('div', { class: 'rc', style: bg, 'data-testid': 'request-card' }, h('div', { class: 'rc-main' },
      h('div', { class: 'rc-kind', text: (year ? year + ' · ' : '') + (isTv ? 'Series' : 'Movie') }),
      h('a', { class: 'rc-title', href: '#/' + x.type + '/' + x.media.tmdbId, text: title }), fields, RL.cardActions ? RL.cardActions(x, t, onChange) : null),
      h('a', { class: 'rc-pw', href: '#/' + x.type + '/' + x.media.tmdbId }, poster));
  }

  // A request that cannot be shown with its title: Seerr's "Movie Not Found" card, with Delete for managers.
  function requestErrorCard(x, onChange) {
    var RL = window.RequestList || {}, del = RL.deleteAction ? RL.deleteAction(x, onChange) : null;
    var mayView = !!window.App.me && window.Users.hasAny(window.App.me, [16, 16384]);
    return h('div', { class: 'rc', 'data-testid': 'request-card' }, h('div', { class: 'rc-main' },
      h('div', { class: 'rc-title', style: 'white-space:normal', text: (x.type === 'tv' ? 'Series' : 'Movie') + ' Not Found' }),
      mayView && RL.userLink ? h('div', { class: 'rc-f' }, RL.userLink(x.requestedBy)) : null,
      h('div', { class: 'rc-f' }, h('span', { class: 'l', text: 'Status' }), RL.statusBadge ? RL.statusBadge(x) : h('span', {})),
      del ? h('div', { class: 'rc-acts' }, del) : null));
  }

  // One card of the row: it repaints itself from the request after Approve, Decline, Retry or Edit, and leaves the row
  // when the request is canceled or deleted.
  function liveRequestCard(x) {
    var el = null;
    function build(req) {
      return get('/' + req.type + '/' + req.media.tmdbId).then(function (t) { return requestCard(req, t, changed); })
        .catch(function () { return requestErrorCard(req, changed); });
    }
    function changed(removed) {
      if (removed) { if (el) el.remove(); return; }
      get('/request/' + x.id).then(build).then(function (n) { if (el && el.parentNode) { el.replaceWith(n); el = n; } }).catch(noop);
    }
    return build(x).then(function (n) { el = n; return n; });
  }

  // ---- Discover (home) ----
  function home(container) {
    var d = today();
    container.textContent = '';
    var page = h('div', { class: 'dc-page' });
    container.appendChild(page);
    var recent = slider({ title: 'Recently Added' }); recent.hidden = true; page.appendChild(recent);
    var me = window.App && window.App.me, may = function (bit) { return !!me && window.Users.hasAny(me, [bit]); };
    if (may(67108864)) get('/discover/recentlyadded').then(function (r) {
      if (!r.results.length) return;
      recent.fill(r.results.map(function (it) { return cardFor(it); })); recent.hidden = false;
    }).catch(noop);
    // "Recent Requests" and "Your Watchlist" follow Seerr's rules. Recent Requests is for everyone (the server shows a
    // person their own requests unless they may see all) and stays hidden while empty. Your Watchlist stays hidden
    // while empty unless the person syncs their watchlist, and then says what will appear there.
    var reqs = slider({ title: 'Recent Requests', href: '#/requests?filter=all', placeholder: requestPlaceholder }); reqs.hidden = true; page.appendChild(reqs);
    get('/request?take=10&skip=0&filter=all&sort=added&sortDirection=desc').then(function (r) {
      var rows = (r.results || []).filter(function (x) { return x.media && x.media.tmdbId; });
      if (!rows.length) return;
      reqs.hidden = false;
      return Promise.all(rows.map(function (x) {
        return liveRequestCard(x).catch(function () { return null; });
      })).then(function (cards) { cards = cards.filter(Boolean); if (cards.length) reqs.fill(cards); else reqs.hidden = true; });
    }).catch(noop);
    if (may(134217728)) {
      var wl = slider({ title: 'Your Watchlist', href: '#/discover/watchlist' }); wl.hidden = true; page.appendChild(wl);
      Promise.all([get('/discover/watchlist'), me ? get('/user/' + me.id + '/settings/main').catch(function () { return {}; }) : Promise.resolve({})]).then(function (rs) {
        var r = rs[0], sync = rs[1] && (rs[1].watchlistSyncMovies || rs[1].watchlistSyncTv);
        if (r.results.length) { wl.fill(r.results.map(function (it) { return cardFor(it); })); wl.hidden = false; return; }
        if (!sync) return;
        wl.empty(h('span', {}, 'Media added to your ', h('a', { href: 'https://support.plex.tv/articles/universal-watchlist/', target: '_blank', rel: 'noreferrer', text: 'Plex Watchlist' }), ' will appear here.'));
        wl.hidden = false;
      }).catch(noop);
    }
    page.appendChild(mediaSlider('Trending', '#/discover/trending', '/discover/trending'));
    page.appendChild(mediaSlider('Popular Movies', '#/discover/movies', '/discover/movies'));
    page.appendChild(genreSlider('movie', 'Movie Genres', '#/discover/movies/genres'));
    page.appendChild(mediaSlider('Upcoming Movies', '#/discover/movies?primaryReleaseDateGte=' + d, '/discover/movies', 'primaryReleaseDateGte=' + d));
    page.appendChild(companySlider('Studios', STUDIOS, '#/discover/movies/studio/'));
    page.appendChild(mediaSlider('Popular Series', '#/discover/tv', '/discover/tv'));
    page.appendChild(genreSlider('tv', 'Series Genres', '#/discover/tv/genres'));
    page.appendChild(mediaSlider('Upcoming Series', '#/discover/tv?firstAirDateGte=' + d, '/discover/tv', 'firstAirDateGte=' + d));
    page.appendChild(companySlider('Networks', NETWORKS, '#/discover/tv/network/'));
  }

  // ---- list view with infinite scroll ----
  // cfg: {endpoint, query() -> string, onMeta(data), card(item)->node}; returns {reload()}
  function listView(box, cfg) {
    var grid = h('ul', { class: 'dc-grid' }), sentinel = h('div', { style: 'height:1px' });
    var titles = [], seen = {}, nextPage = 1, total = 0, reachedEnd = false, loading = false, gen = 0, empty = false, failed = false, missing = false;
    box.textContent = ''; box.appendChild(grid); box.appendChild(sentinel);

    function paintPlaceholders() { grid.querySelectorAll('li.ph').forEach(function (n) { n.remove(); }); for (var i = 0; i < 20; i++) grid.appendChild(h('li', { class: 'ph' }, placeholderCard({ expand: true }))); }
    function add(items) {
      items.forEach(function (it) {
        var k = it.mediaType + ':' + it.id; if (seen[k]) return; seen[k] = 1;
        if (!cfg.showAll && hidden(it)) return;
        var n = cfg.card ? cfg.card(it) : cardFor(it, { expand: true }); if (!n) return;
        titles.push(it); grid.appendChild(h('li', {}, n));
      });
    }
    function done() {
      grid.querySelectorAll('li.ph').forEach(function (n) { n.remove(); });
      box.querySelectorAll('.dc-none').forEach(function (n) { n.remove(); });
      if (missing) return;
      if (!titles.length) box.insertBefore(h('div', { class: 'dc-none', text: failed ? 'Something went wrong while loading this list.' : 'No results.' }), sentinel);
    }
    function more(n, g) {
      if (loading || reachedEnd) return Promise.resolve();
      loading = true; paintPlaceholders();
      var pages = []; for (var i = 0; i < n; i++) pages.push(nextPage + i);
      return Promise.all(pages.map(function (p) { return get(cfg.endpoint + '?' + cfg.query() + (cfg.query() ? '&' : '') + 'page=' + p).catch(function (e) { return e; }); })).then(function (rs) {
        if (g !== gen) return;
        var last = null;
        rs.forEach(function (r) {
          if (r && r.results) { add(r.results); last = r; if (cfg.onMeta && nextPage === 1 && r === rs[0]) cfg.onMeta(r); }
          else if (r && r.status === 404 && cfg.onMeta) { missing = true; cfg.onMeta(null, r); }
        });
        failed = !last;
        nextPage += n; loading = false;
        if (!last || last.results.length < 20 || last.page >= last.totalPages || last.totalResults < 41 && nextPage > 1 && last.page * 20 >= last.totalResults) reachedEnd = true;
        done();
        watch();
      });
    }
    var io = null;
    function watch() {
      if (io) io.disconnect();
      if (reachedEnd || !('IntersectionObserver' in window)) return;
      io = new IntersectionObserver(function (es) {
        if (!sentinel.isConnected) { io.disconnect(); return; }
        if (es[0].isIntersecting && !loading && !reachedEnd) more(1, gen);
      }, { rootMargin: '200px' });
      io.observe(sentinel);
    }
    function reload() { gen++; titles = []; seen = {}; nextPage = 1; reachedEnd = false; loading = false; grid.textContent = ''; return more(3, gen); }
    reload();
    return { reload: reload };
  }

  // ---- page header ----
  function heading(text, small) { return h('h2', { class: 'dc-title' + (small ? ' sm' : '') }, h('span', { class: 'g', text: text })); }

  // ---- Movies / Series pages with filters ----
  var MOVIE_SORT = [['popularity.desc', 'Popularity Descending'], ['popularity.asc', 'Popularity Ascending'], ['release_date.desc', 'Release Date Descending'], ['release_date.asc', 'Release Date Ascending'],
    ['vote_average.desc', 'TMDB Rating Descending'], ['vote_average.asc', 'TMDB Rating Ascending'], ['original_title.asc', 'Title (A-Z) Ascending'], ['original_title.desc', 'Title (Z-A) Descending']];
  var TV_SORT = [['popularity.desc', 'Popularity Descending'], ['popularity.asc', 'Popularity Ascending'], ['first_air_date.desc', 'First Air Date Descending'], ['first_air_date.asc', 'First Air Date Ascending'],
    ['vote_average.desc', 'TMDB Rating Descending'], ['vote_average.asc', 'TMDB Rating Ascending'], ['original_name.asc', 'Title (A-Z) Ascending'], ['original_name.desc', 'Title (Z-A) Descending']];
  var FILTER_KEYS = ['sortBy', 'primaryReleaseDateGte', 'primaryReleaseDateLte', 'firstAirDateGte', 'firstAirDateLte', 'studio', 'genre', 'keywords', 'excludeKeywords', 'language',
    'withRuntimeGte', 'withRuntimeLte', 'voteAverageGte', 'voteAverageLte', 'voteCountGte', 'voteCountLte', 'watchRegion', 'watchProviders', 'status', 'certification', 'certificationCountry'];

  function countActive(q) {
    var n = 0, groups = [['voteAverageGte', 'voteAverageLte'], ['voteCountGte', 'voteCountLte'], ['withRuntimeGte', 'withRuntimeLte'], ['watchProviders', 'watchRegion'], ['certification', 'certificationCountry']], used = {};
    groups.forEach(function (g) { if (g.some(function (k) { return q[k]; })) n++; g.forEach(function (k) { used[k] = 1; }); });
    FILTER_KEYS.forEach(function (k) { if (!used[k] && q[k]) n++; });
    return n;
  }

  function browse(container, kind) {
    var isTv = kind === 'tv', path = isTv ? '/discover/tv' : '/discover/movies';
    var q = hashQuery();
    container.textContent = '';
    var page = h('div', { class: 'dc-page' }), box = h('div', {});
    var sortSel = h('select', { id: 'sortBy' }, (isTv ? TV_SORT : MOVIE_SORT).map(function (s) { return h('option', { value: s[0], text: s[1], selected: (q.sortBy || 'popularity.desc') === s[0] }); }));
    var fbtn = h('button', { class: 'dc-btn', type: 'button' });
    function paintBtn() { var c = countActive(q); fbtn.textContent = ''; fbtn.appendChild(K.icon('funnel')); fbtn.appendChild(document.createTextNode(c + ' Active ' + plural(c, 'Filter', 'Filters'))); return c; }
    paintBtn();
    page.appendChild(h('div', { class: 'dc-top' }, heading(isTv ? 'Series' : 'Movies'),
      h('div', { class: 'dc-controls' }, h('div', { class: 'dc-group' }, h('span', { class: 'addon' }, K.icon('sortdown')), sortSel), fbtn)));
    page.appendChild(box); container.appendChild(page);
    var lv = listView(box, { endpoint: path, query: function () { return qs(q); } });
    var drawer = null;
    function change(upd) {
      Object.keys(upd).forEach(function (k) { if (upd[k] === '' || upd[k] == null) delete q[k]; else q[k] = upd[k]; });
      setHash(hashPath(), q); paintBtn(); if (drawer) drawer.refresh(); lv.reload();
    }
    sortSel.addEventListener('change', function () { change({ sortBy: sortSel.value === 'popularity.desc' ? '' : sortSel.value }); });
    fbtn.addEventListener('click', function () {
      drawer = filterDrawer(kind, q, change, function () { drawer = null; });
    });
  }

  // ---- filter drawer ----
  var cache = {};
  function cached(key, path) { if (!cache[key]) cache[key] = get(path); return cache[key]; }
  // The caller's own regions (profile, else the global setting): the filter drawer starts from them.
  var regions = { discoverRegion: 'US', streamingRegion: 'US' };
  function loadRegions() {
    return cached('prefs', '/discover/preferences').then(function (p) {
      if (p.discoverRegion) regions.discoverRegion = p.discoverRegion;
      if (p.streamingRegion) regions.streamingRegion = p.streamingRegion;
    }).catch(function () { delete cache.prefs; });
  }

  function tagSelect(o) { // o: {placeholder, multi, load(text)->Promise, selected:[{id,name}], onChange(list)}
    var sel = o.selected.slice(), menu = null, hi = -1, opts = [];
    var input = h('input', { type: 'text', placeholder: sel.length ? '' : o.placeholder, autocomplete: 'off', role: 'combobox' });
    var box = h('div', { class: 'ts-box' }), root = h('div', { class: 'ts' }, box);
    function paint() {
      box.textContent = '';
      sel.forEach(function (s) { box.appendChild(h('span', { class: 'ts-tag' }, s.name, h('button', { type: 'button', 'aria-label': 'Remove', text: '×', onclick: function () { sel = sel.filter(function (x) { return x.id !== s.id; }); o.onChange(sel); paint(); } }))); });
      input.placeholder = sel.length && o.multi ? '' : (sel.length ? '' : o.placeholder);
      if (o.multi || !sel.length) box.appendChild(input);
    }
    function close() { if (menu) { menu.remove(); menu = null; } }
    function show(list, msg) {
      close(); menu = h('div', { class: 'ts-menu' });
      var avail = list.filter(function (x) { return !sel.some(function (s) { return s.id === x.id; }); });
      opts = avail; hi = -1;
      if (!avail.length) menu.appendChild(h('div', { class: 'none', text: msg || 'No results.' }));
      avail.forEach(function (x) {
        menu.appendChild(h('div', { text: x.name, onmousedown: function (e) { e.preventDefault(); pick(x); } }));
      });
      root.appendChild(menu);
    }
    function pick(x) { sel = o.multi ? sel.concat([x]) : [x]; o.onChange(sel); input.value = ''; close(); paint(); if (o.multi) input.focus(); }
    var t;
    function run() { var v = input.value.trim(); o.load(v).then(function (l) { if (document.activeElement === input) show(l, v || !o.needsText ? '' : 'Starting typing to search.'); }).catch(function () { show([], 'No results.'); }); }
    input.addEventListener('focus', function () { if (o.needsText && !input.value.trim()) show([], 'Starting typing to search.'); else run(); });
    input.addEventListener('input', function () { clearTimeout(t); t = setTimeout(run, 250); });
    input.addEventListener('blur', function () { setTimeout(close, 100); });
    input.addEventListener('keydown', function (e) {
      if (!menu) return; var items = menu.querySelectorAll('div:not(.none)');
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); hi = (hi + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % (items.length || 1); items.forEach(function (n, i) { n.classList.toggle('hi', i === hi); }); }
      else if (e.key === 'Enter' && hi >= 0) { e.preventDefault(); pick(opts[hi]); }
      else if (e.key === 'Escape') close();
      else if (e.key === 'Backspace' && !input.value && sel.length && o.multi) { sel = sel.slice(0, -1); o.onChange(sel); paint(); }
    });
    box.addEventListener('click', function () { input.focus(); });
    paint();
    return root;
  }

  function rangeField(o) { // {min,max,lo,hi,text(lo,hi),onChange(lo,hi)}
    var a = h('input', { type: 'range', min: o.min, max: o.max, value: o.lo }), b = h('input', { type: 'range', min: o.min, max: o.max, value: o.hi });
    var txt = h('div', { class: 'fs-rtxt' });
    function paint() { txt.textContent = o.text(+a.value, +b.value); }
    function fix(src) { if (+a.value > +b.value) { if (src === a) a.value = b.value; else b.value = a.value; } paint(); }
    a.addEventListener('input', function () { fix(a); }); b.addEventListener('input', function () { fix(b); });
    function commit() { o.onChange(+a.value, +b.value); }
    a.addEventListener('change', commit); b.addEventListener('change', commit);
    paint();
    return h('div', {}, h('div', { class: 'fs-rng' }, a, b), txt);
  }

  var CERTS = { movie: ['NR', 'G', 'PG', 'PG-13', 'R', 'NC-17'], tv: ['NR', 'TV-Y', 'TV-Y7', 'TV-G', 'TV-PG', 'TV-14', 'TV-MA'] };
  var STATUSES = [['0', 'Returning Series'], ['1', 'Planned'], ['2', 'In Production'], ['3', 'Ended'], ['4', 'Canceled'], ['5', 'Pilot']];

  function ids(s) { return s ? String(s).split(',').filter(Boolean) : []; }
  function resolveNames(kind, s, sep) { // ids -> [{id,name}] for keywords and studios
    var list = String(s || '').split(sep || ',').filter(Boolean);
    if (!list.length) return Promise.resolve([]);
    return get('/search/' + kind + '?ids=' + list.join(',')).catch(function () { return list.map(function (i) { return { id: +i, name: i }; }); });
  }

  function filterDrawer(kind, q, change, onClose) {
    var isTv = kind === 'tv';
    var back = h('div', { class: 'fs-back' }), body = h('div', { class: 'fs-body' }), sub = h('div', { class: 's' });
    var clear = h('button', { class: 'dc-btn', type: 'button' }, K.icon('xcircle'), 'Clear Active Filters');
    var panel = h('div', { class: 'fs', role: 'dialog', 'aria-label': 'Filters' },
      h('div', { class: 'fs-head' }, h('div', {}, h('h2', { text: 'Filters' }), sub), h('button', { class: 'fs-x', type: 'button', 'aria-label': 'Close panel', onclick: close }, K.icon('x'))), body,
      h('div', { class: 'fs-foot' }, clear));
    back.appendChild(panel);
    back.addEventListener('mousedown', function (e) { if (e.target === back) close(); });
    function onKey(e) { if (e.key === 'Escape') close(); }
    document.addEventListener('keydown', onKey);
    // The panel belongs to the page that opened it: going to another page (Movies to Series) closes it, as in Seerr.
    // Filter changes use replaceState, so they do not fire hashchange.
    window.addEventListener('hashchange', close);
    function close() { document.removeEventListener('keydown', onKey); window.removeEventListener('hashchange', close); back.remove(); onClose(); }
    document.body.appendChild(back);

    var lbl = function (t) { return h('div', { class: 'fs-lbl', text: t }); };
    var gteK = isTv ? 'firstAirDateGte' : 'primaryReleaseDateGte', lteK = isTv ? 'firstAirDateLte' : 'primaryReleaseDateLte';

    function date(label, key) {
      var i = h('input', { class: 'fs-in', type: 'date', value: q[key] || '', placeholder: 'YYYY-MM-DD' });
      i.addEventListener('change', function () { var u = {}; u[key] = /^\d{4}-\d{2}-\d{2}$/.test(i.value) ? i.value : ''; change(u); });
      return h('div', {}, h('label', { text: label }), i);
    }
    function build() {
      body.textContent = '';
      var c = countActive(q); sub.textContent = c + ' Active ' + plural(c, 'Filter', 'Filters'); clear.disabled = !FILTER_KEYS.some(function (k) { return q[k]; });
      body.appendChild(h('div', {}, lbl(isTv ? 'First Air Date' : 'Release Date'), h('div', { class: 'fs-dates' }, date('From', gteK), date('To', lteK))));
      if (!isTv) {
        var studio = h('div', {}, lbl('Studio')); body.appendChild(studio);
        resolveNames('company', q.studio).then(function (sel) {
          studio.appendChild(tagSelect({ placeholder: 'Search studios…', multi: false, needsText: true, selected: sel,
            load: function (t) { return t ? get('/search/company?query=' + enc(t)) : Promise.resolve([]); },
            onChange: function (l) { change({ studio: l.length ? String(l[0].id) : '' }); } }));
        });
      }
      var genres = h('div', {}, lbl('Genres')); body.appendChild(genres);
      cached('genres:' + kind, '/genres/' + kind).then(function (all) {
        var sel = ids(q.genre).map(function (i) { return all.filter(function (g) { return String(g.id) === i; })[0]; }).filter(Boolean);
        genres.appendChild(tagSelect({ placeholder: 'Select genres…', multi: true, selected: sel,
          load: function (t) { return Promise.resolve(all.filter(function (g) { return g.name.toLowerCase().indexOf(t.toLowerCase()) >= 0; })); },
          onChange: function (l) { change({ genre: l.map(function (g) { return g.id; }).join(',') }); } }));
      });
      if (isTv) {
        var st = h('div', {}, lbl('Status')); body.appendChild(st);
        var cur = String(q.status || '').split('|').filter(Boolean).map(function (i) { return { id: i, name: (STATUSES.filter(function (s) { return s[0] === i; })[0] || [0, i])[1] }; });
        st.appendChild(tagSelect({ placeholder: 'Select status...', multi: true, selected: cur,
          load: function (t) { return Promise.resolve(STATUSES.map(function (s) { return { id: s[0], name: s[1] }; }).filter(function (s) { return s.name.toLowerCase().indexOf(t.toLowerCase()) >= 0; })); },
          onChange: function (l) { change({ status: l.map(function (s) { return s.id; }).join('|') }); } }));
      }
      [['Keywords', 'keywords'], ['Exclude Keywords', 'excludeKeywords']].forEach(function (f) {
        var d = h('div', {}, lbl(f[0])); body.appendChild(d);
        resolveNames('keyword', q[f[1]]).then(function (sel) {
          d.appendChild(tagSelect({ placeholder: 'Search keywords…', multi: true, needsText: true, selected: sel,
            load: function (t) { return t ? get('/search/keyword?query=' + enc(t)) : Promise.resolve([]); },
            onChange: function (l) { var u = {}; u[f[1]] = l.map(function (k) { return k.id; }).join(','); change(u); } }));
        });
      });
      var lang = h('div', {}, lbl('Original Language')); body.appendChild(lang);
      cached('languages', '/languages').then(function (ls) {
        var s = h('select', { class: 'fs-in' }, h('option', { value: '', text: 'Default (All Languages)' }),
          ls.map(function (l) { return h('option', { value: l.iso_639_1, text: l.english_name, selected: q.language === l.iso_639_1 }); }));
        s.addEventListener('change', function () { change({ language: s.value }); }); lang.appendChild(s);
      });
      var certs = h('div', { class: 'fs-chips' });
      CERTS[kind].forEach(function (cname) {
        certs.appendChild(h('button', { type: 'button', class: q.certification === cname ? 'on' : '', text: cname, onclick: function () {
          if (q.certification === cname) change({ certification: '', certificationCountry: '' }); else change({ certification: cname, certificationCountry: regions.discoverRegion }); } }));
      });
      body.appendChild(h('div', {}, lbl('Content Rating'), certs));
      var rt = [+q.withRuntimeGte || 0, +q.withRuntimeLte || 400];
      body.appendChild(h('div', {}, lbl('Runtime'), rangeField({ min: 0, max: 400, lo: rt[0], hi: rt[1], text: function (a, b) { return a + '-' + b + ' minute runtime'; },
        onChange: function (a, b) { change({ withRuntimeGte: a > 0 ? a : '', withRuntimeLte: b < 400 ? b : '' }); } })));
      body.appendChild(h('div', {}, lbl('TMDB User Score'), rangeField({ min: 1, max: 10, lo: +q.voteAverageGte || 1, hi: +q.voteAverageLte || 10,
        text: function (a, b) { return 'Ratings between ' + a + ' and ' + b; }, onChange: function (a, b) { change({ voteAverageGte: a > 1 ? a : '', voteAverageLte: b < 10 ? b : '' }); } })));
      body.appendChild(h('div', {}, lbl('TMDB User Vote Count'), rangeField({ min: 0, max: 1000, lo: +q.voteCountGte || 0, hi: +q.voteCountLte || 1000,
        text: function (a, b) { return 'Number of votes between ' + a + ' and ' + b; }, onChange: function (a, b) { change({ voteCountGte: a > 0 ? a : '', voteCountLte: b < 1000 ? b : '' }); } })));
      body.appendChild(providerField(kind, q, change));
    }
    clear.addEventListener('click', function () { var u = {}; FILTER_KEYS.forEach(function (k) { u[k] = ''; }); change(u); close(); });
    loadRegions().then(build);
    return { refresh: function () { var c = countActive(q); sub.textContent = c + " Active " + plural(c, "Filter", "Filters"); clear.disabled = !FILTER_KEYS.some(function (k) { return q[k]; }); } };
  }

  function providerField(kind, q, change) {
    var wrap = h('div', {}, h('div', { class: 'fs-lbl', text: 'Streaming Services' }));
    var region = q.watchRegion || regions.streamingRegion, picked = String(q.watchProviders || '').split('|').filter(Boolean), expanded = false;
    var sel = h('select', { class: 'fs-in' }), grid = h('div', { class: 'pv-grid' }), more = h('button', { class: 'pv-more', type: 'button' });
    wrap.appendChild(sel); wrap.appendChild(grid); wrap.appendChild(more);
    var list = [];
    function paint() {
      grid.textContent = '';
      (expanded ? list : list.slice(0, 24)).forEach(function (p) {
        var on = picked.indexOf(String(p.id)) >= 0;
        grid.appendChild(h('button', { type: 'button', class: on ? 'on' : '', title: p.name, onclick: function () {
          picked = on ? picked.filter(function (x) { return x !== String(p.id); }) : picked.concat([String(p.id)]);
          change(picked.length ? { watchRegion: region, watchProviders: picked.join('|') } : { watchRegion: '', watchProviders: '' }); } },
          h('img', { src: img('w300', p.logoPath), alt: p.name })));
      });
      more.hidden = list.length <= 24; more.textContent = expanded ? 'Show Less' : 'Show More';
    }
    more.addEventListener('click', function () { expanded = !expanded; paint(); });
    function loadProviders() { get('/watchproviders/' + (kind === 'tv' ? 'tv' : 'movies') + '?watchRegion=' + region).then(function (l) { list = l; paint(); }).catch(function () { list = []; paint(); }); }
    cached('regions', '/watchproviders/regions').then(function (rs) {
      rs.forEach(function (r) { sel.appendChild(h('option', { value: r.iso_3166_1, text: r.english_name, selected: r.iso_3166_1 === region })); });
      sel.addEventListener("change", function () { region = sel.value; picked = []; loadProviders(); change({ watchRegion: "", watchProviders: "" }); });
      loadProviders();
    }).catch(noop);
    return wrap;
  }

  // ---- other list pages ----
  function simpleList(container, cfg) { // cfg: {title, endpoint, query, controls, header}
    container.textContent = '';
    var page = h('div', { class: 'dc-page' }), box = h('div', {});
    var head = cfg.header || heading(cfg.title, true);
    page.appendChild(cfg.controls ? h('div', { class: 'dc-top' }, head, cfg.controls) : head);
    page.appendChild(box); container.appendChild(page);
    var lv = listView(box, { endpoint: cfg.endpoint, query: cfg.query || function () { return ''; }, onMeta: cfg.onMeta ? function (d, e) { cfg.onMeta(d, e, head, box); } : null });
    return lv;
  }

  function trending(container) {
    var q = hashQuery(), mt = ['movie', 'tv'].indexOf(q.mediaType) >= 0 ? q.mediaType : 'all', tw = q.timeWindow === 'week' ? 'week' : 'day';
    function sel(icon, id, opts, val, key) {
      var s = h('select', { id: id }, opts.map(function (o) { return h('option', { value: o[0], text: o[1], selected: o[0] === val }); }));
      s.addEventListener('change', function () { var n = hashQuery(); n[key] = s.value; setHash(hashPath(), n); lv.reload(); });
      return h('div', { class: 'dc-group' }, h('span', { class: 'addon' }, K.icon(icon)), s);
    }
    var controls = h('div', { class: 'dc-controls' }, sel('stack', 'mediaType', [['all', 'All'], ['movie', 'Movies'], ['tv', 'Series']], mt, 'mediaType'),
      sel('funnel', 'timeWindow', [['day', 'Daily'], ['week', 'Weekly']], tw, 'timeWindow'));
    var lv = simpleList(container, { title: 'Trending', endpoint: '/discover/trending', controls: controls,
      query: function () { var n = hashQuery(); return qs({ mediaType: n.mediaType || 'all', timeWindow: n.timeWindow || 'day' }); } });
  }

  function genreList(container, kind) {
    container.textContent = '';
    var page = h('div', { class: 'dc-page' }, heading(kind === 'tv' ? 'Series Genres' : 'Movie Genres', true)), grid = h('ul', { class: 'dc-grid genres' });
    page.appendChild(grid); container.appendChild(page);
    grid.appendChild(K.spinner());
    get('/discover/genreslider/' + kind).then(function (gs) {
      grid.textContent = '';
      gs.forEach(function (g) { grid.appendChild(h('li', {}, genreCard(g, '#/discover/' + (kind === 'tv' ? 'tv' : 'movies') + '/genre/' + g.id, { expand: true }))); });
    }).catch(function () { grid.textContent = ''; page.appendChild(h('div', { class: 'dc-none', text: 'Something went wrong while loading this list.' })); });
  }

  function notFound(box, text) { box.textContent = ''; box.appendChild(h('div', { class: 'dc-none', text: text })); }

  function titled(container, endpoint, fmt, pick, missing) { // genre / language / studio / network pages
    var head = heading('Loading…', true);
    container.textContent = '';
    var page = h('div', { class: 'dc-page' }, head), box = h('div', {});
    page.appendChild(box); container.appendChild(page);
    listView(box, { endpoint: endpoint, query: function () { return ''; }, onMeta: function (d, err) {
      if (!d) { head.firstChild.textContent = '404'; notFound(box, missing); return; }
      var m = pick(d);
      K.setTitle(fmt(m || {}, d)); // the tab names the page, as Seerr does ("Marvel Studios Movies - <Application Title>")
      if (m && m.logoPath) {
        var logo = h('div', { class: 'cc-logo' }, h('img', { src: img('w780', m.logoPath), alt: m.name }));
        head.replaceWith(logo);
      } else head.firstChild.textContent = fmt(m || {}, d);
    } });
  }

  function keywordPage(container, kind) {
    var q = hashQuery(), head = heading('Loading…', true);
    container.textContent = '';
    var page = h('div', { class: 'dc-page' }, head), box = h('div', {}); page.appendChild(box); container.appendChild(page);
    listView(box, { endpoint: '/discover/' + (kind === 'tv' ? 'tv' : 'movies'), query: function () { return qs({ keywords: q.keywords || '' }); }, onMeta: function (d) {
      var names = (d && d.keywords || []).map(function (k) { return k.name.charAt(0).toUpperCase() + k.name.slice(1); }).join(', ');
      head.firstChild.textContent = names + (kind === 'tv' ? ' Series' : ' Movies');
      K.setTitle(head.firstChild.textContent);
    } });
  }

  function watchlist(container) {
    simpleList(container, { title: 'Your Watchlist', endpoint: '/discover/watchlist' });
  }

  function title(container, mt, id, sub) { window.Titles.page(container, mt, id, sub); }

  window.Discover = { home: home, browse: browse, trending: trending, upcoming: function (c, kind) { simpleList(c, { title: kind === 'tv' ? 'Upcoming Series' : 'Upcoming Movies', endpoint: '/discover/' + (kind === 'tv' ? 'tv' : 'movies') + '/upcoming' }); },
    genreList: genreList, genre: function (c, kind, id) { titled(c, '/discover/' + (kind === 'tv' ? 'tv' : 'movies') + '/genre/' + id, function (g) { return g.name + (kind === 'tv' ? ' Series' : ' Movies'); }, function (d) { return d.genre; }, 'Genre not found.'); },
    studio: function (c, id) { titled(c, '/discover/movies/studio/' + id, function (s) { return s.name + ' Movies'; }, function (d) { return d.studio; }, 'Studio not found.'); },
    network: function (c, id) { titled(c, '/discover/tv/network/' + id, function (s) { return s.name + ' Series'; }, function (d) { return d.network; }, 'Network not found.'); },
    language: function (c, kind, l) { titled(c, '/discover/' + (kind === 'tv' ? 'tv' : 'movies') + '/language/' + enc(l), function (x) { return (x.english_name || l) + (kind === 'tv' ? ' Series' : ' Movies'); }, function (d) { return d.language; }, 'Language not found.'); },
    keyword: keywordPage, watchlist: watchlist, title: title,
    userWatchlist: function (c, name, uid) { simpleList(c, { title: name, endpoint: '/user/' + uid + '/watchlist' }); },
    kit: { liveRequestCard: liveRequestCard, requestPlaceholder: requestPlaceholder, tagSelect: tagSelect, resolveNames: resolveNames, enc: enc, get: get, img: img, slider: slider, mediaSlider: mediaSlider, cardFor: cardFor, personCard: personCard, listView: listView } };
})();
