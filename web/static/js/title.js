// Title pages: movie, series, person, collection and the full cast / crew / recommendation lists.
// Layout and behaviour follow Seerr's detail pages; colours come from the Castrarium theme.
(function () {
  'use strict';
  var h = K.h, D = window.Discover, k = D.kit;
  var get = k.get, img = k.img;

  // Dates and money follow the locale the caller chose (the title answer carries it); US English until it is known.
  var DATE = new Intl.DateTimeFormat('en-US', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });
  var USD = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' });
  function useLocale(loc) {
    try {
      DATE = new Intl.DateTimeFormat(loc, { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });
      USD = new Intl.NumberFormat(loc, { style: 'currency', currency: 'USD' });
    } catch (e) { /* keep US English */ }
  }
  var REGION = 'US', STREAMING = 'US';
  var ANIME_KEYWORD = 210024;
  var PRIORITY = ['Director', 'Creator', 'Screenplay', 'Writer', 'Composer', 'Editor', 'Producer', 'Co-Producer', 'Executive Producer', 'Animation'];

  function fmtDate(s) { if (!s) return ''; var d = new Date(s.length > 10 ? s : s + 'T00:00:00Z'); return isNaN(d) ? '' : DATE.format(d); }
  function langName(code, fallback) { try { return new Intl.DisplayNames(['en'], { type: 'language' }).of(code) || fallback; } catch (e) { return fallback || code; } }
  function countryName(code, fallback) { try { return new Intl.DisplayNames(['en'], { type: 'region' }).of(code) || fallback; } catch (e) { return fallback || code; } }
  function link(href, text, cls) { return h('a', { href: href, class: cls || null, text: text }); }
  function pageTitle(parts) { K.setTitle(parts); }
  function notFoundPage(container, text) { container.textContent = ''; container.appendChild(h('div', { class: 'dc-page' }, h('div', { class: 'dc-none', text: text || 'This title could not be found.' }))); }

  function sortCrew(crew) {
    var out = crew.filter(function (p) { return PRIORITY.indexOf(p.job) >= 0; });
    var idx = function (p) { for (var i = 0; i < PRIORITY.length; i++) if (PRIORITY[i].indexOf(p.job) >= 0) return i; return 99; };
    return out.map(function (p, i) { return { p: p, i: i, k: idx(p) }; }).sort(function (a, b) { return a.k - b.k || a.i - b.i; }).map(function (x) { return x.p; });
  }

  function attrs(items) { // joined with a | separator
    var row = h('div', { class: 'mp-attrs' });
    items.filter(Boolean).forEach(function (n, i) { if (i) row.appendChild(h('span', { class: 'sep', text: '|' })); row.appendChild(n); });
    return row;
  }

  function fact(label, value, stacked) {
    var v = h('div', { class: 'mp-fv' });
    (Array.isArray(value) ? value : [value]).forEach(function (n) { v.appendChild(typeof n === 'string' ? document.createTextNode(n) : n); });
    return h('div', { class: 'mp-fact' + (stacked ? ' stacked' : '') }, h('span', { class: 'mp-fl', text: label }), v);
  }

  function extLinks(o) {
    var row = h('div', { class: 'mp-ext' });
    var LOGO = { TMDB: 'tmdb', TheTVDB: 'tvdb', IMDb: 'imdb', Trakt: 'trakt', Simkl: 'simkl', Letterboxd: 'letterboxd', 'Rotten Tomatoes': 'rt', Plex: 'plex', Jellyfin: 'jellyfin', Emby: 'emby' };
    function add(href, label) { row.appendChild(h('a', { href: href, target: '_blank', rel: 'noreferrer noopener', title: label }, h('img', { src: (/^(plex|jellyfin|emby)$/.test(LOGO[label]) ? '/img/' : '/img/ext/') + LOGO[label] + '.svg', alt: label }))); }
    if (o.media) add(o.media.url, o.media.label);
    if (o.tmdb) add('https://www.themoviedb.org/' + o.type + '/' + o.tmdb + '?language=en', 'TMDB');
    if (o.tvdb && o.type === 'tv') add('http://www.thetvdb.com/?tab=series&id=' + o.tvdb, 'TheTVDB');
    if (o.imdb) add('https://www.imdb.com/' + (o.type === 'person' ? 'name' : 'title') + '/' + o.imdb, 'IMDb');
    if (o.rt) add(o.rt, 'Rotten Tomatoes');
    if (o.imdb && o.type !== 'person') add('https://trakt.tv/' + (o.type === 'movie' ? 'movies' : 'shows') + '/' + o.imdb, 'Trakt');
    if (o.imdb) add('https://api.simkl.com/redirect?to=Simkl&imdb=' + encodeURIComponent(o.imdb), 'Simkl');
    if (o.tmdb && o.type === 'movie') add('https://letterboxd.com/tmdb/' + o.tmdb, 'Letterboxd');
    return row;
  }

  function statusBadge(mi) {
    if (!mi) return null;
    var m = { 2: ['Pending', 'warn'], 3: ['Requested', 'info'], 4: ['Partially Available', 'ok'], 5: ['Available', 'ok'], 6: ['Blocklisted', 'bad'] }[mi.status];
    return m ? h('span', { class: 'mp-badge ' + m[1] }, m[0]) : null;
  }

  function peopleSlider(title, href, people, sub) {
    var s = k.slider({ title: title, href: href, placeholder: function () { return h('div', { class: 'pc' }, h('div', { class: 'pc-in' })); } });
    s.fill(people.map(function (p) { return k.personCard({ id: p.id, name: p.name, profilePath: p.profilePath, sub: sub(p) }); }));
    return s;
  }

  function relatedSlider(mt, id, what, title) {
    var s = k.mediaSlider(title, '#/' + mt + '/' + id + '/' + what, '/' + mt + '/' + id + '/' + what, '');
    var wrap = h('div', { class: 'mp-sec' }, s);
    // hidden while empty, like Seerr's hideWhenEmpty
    var mo = new MutationObserver(function () { if (s.querySelector('.dc-empty')) wrap.style.display = 'none'; });
    mo.observe(s, { childList: true, subtree: true });
    return wrap;
  }

  // ---- movie and series ----
  function details(container, mt, id) {
    container.textContent = ''; container.appendChild(K.spinner());
    get('/' + mt + '/' + id).then(function (t) { try { render(t); } catch (e) { console.error(e); notFoundPage(container, 'This title could not be displayed.'); } }).catch(function () { notFoundPage(container); });

    function render(t) {
      REGION = t.discoverRegion || 'US'; STREAMING = t.streamingRegion || REGION; useLocale(t.locale || 'en-US');
      var isTv = mt === 'tv', name = isTv ? t.name : t.title;
      var year = (isTv ? t.firstAirDate : t.releaseDate || '') || '';
      var credits = t.credits || { cast: [], crew: [] }, keywords = t.keywords || [];
      pageTitle(name);

      var root = h('div', { class: 'mp' });
      root.appendChild(h('div', { class: 'mp-bd' }, t.backdropPath ? h('img', { src: img('w1280', t.backdropPath), alt: '' }) : null, h('div', { class: 'mp-fade' })));

      // header
      var poster = h('div', { class: 'mp-poster' }, t.posterPath ? h('img', { src: img('w780', t.posterPath), alt: '' }) : h('div', { class: 'np' }, K.icon('inbox')));
      var items = [];
      if (isTv) {
        var cr = ((t.contentRatings || {}).results || []).filter(function (r) { return r.iso31661 === REGION || r.iso_3166_1 === REGION; })[0];
        if (cr && cr.rating) items.push(h('span', { class: 'mp-cert', text: cr.rating }));
        var sc = (t.seasons || []).filter(function (s) { return s.seasonNumber !== 0 && s.episodeCount !== 0; }).length;
        if (sc) items.push(h('span', { text: sc + (sc === 1 ? ' Season' : ' Seasons') }));
      } else {
        var rel = (((t.releases || {}).results || []).filter(function (r) { return (r.iso31661 || r.iso_3166_1) === REGION; })[0] || {}).releaseDates || [];
        var cert = rel.filter(function (r) { return r.certification; })[0];
        if (cert) items.push(h('span', { class: 'mp-cert', text: cert.certification }));
        if (t.runtime) items.push(h('span', { text: t.runtime + ' minutes' }));
      }
      if ((t.genres || []).length) {
        var gs = h('span', {});
        t.genres.forEach(function (g, i) { if (i) gs.appendChild(document.createTextNode(', ')); gs.appendChild(link('#/discover/' + (isTv ? 'tv' : 'movies') + '?genre=' + g.id, g.name)); });
        items.push(gs);
      }
      var trailers = (t.relatedVideos || []).filter(function (v) { return v.type === 'Trailer'; }).sort(function (a, b) { return a.size - b.size; });
      var trailer = trailers.length ? trailers[trailers.length - 1] : null;
      var title = h('div', { class: 'mp-title' },
        h('div', { class: 'mp-status' }, statusBadge(t.mediaInfo)),
        h('h1', {}, name, year ? h('span', { class: 'yr', text: ' (' + year.slice(0, 4) + ')' }) : null),
        attrs(items),
        h('div', { class: 'mp-actions' }, window.Requests ? window.Requests.actions(t, mt, function () { details(container, mt, id); }) : null, trailer ? h('a', { class: 'dc-btn', href: ((window.App.pub || {}).youtubeUrl && trailer.key) ? window.App.pub.youtubeUrl + trailer.key : trailer.url, target: '_blank', rel: 'noreferrer noopener' }, K.icon('right'), 'Watch Trailer') : null));
      root.appendChild(h('div', { class: 'mp-head' }, poster, title));

      // overview, crew, keywords
      var left = h('div', { class: 'mp-left' });
      if (t.tagline) left.appendChild(h('div', { class: 'mp-tag', text: t.tagline }));
      left.appendChild(h('h2', { text: 'Overview' }));
      left.appendChild(h('p', { class: 'mp-ov', text: t.overview || 'Overview unavailable.' }));
      if (t.mediaInfo && (t.mediaInfo.status === 5 || t.mediaInfo.status === 4)) left.appendChild(h('div', { style: 'margin-top:16px' }, K.alert('info', 'This title is in your library.')));
      var crew = sortCrew(credits.crew || []);
      if (isTv && (t.createdBy || []).length) crew = t.createdBy.map(function (p) { return { id: p.id, job: 'Creator', name: p.name }; }).concat(crew);
      if (crew.length) {
        var ul = h('ul', { class: 'mp-crew' });
        crew.slice(0, 6).forEach(function (p) { ul.appendChild(h('li', {}, h('span', { text: p.job }), link('#/person/' + p.id, p.name, 'crew-name'))); });
        left.appendChild(ul);
        left.appendChild(h('div', { class: 'mp-fullcrew' }, h('a', { href: '#/' + mt + '/' + id + '/crew' }, 'View Full Crew', K.icon('arrowcircle'))));
      }
      if (keywords.length) {
        var kw = h('div', { class: 'mp-kw' });
        keywords.forEach(function (w) { kw.appendChild(h('a', { href: '#/discover/' + (isTv ? 'tv' : 'movies') + '?keywords=' + w.id, class: 'mp-tagpill', text: w.name })); });
        left.appendChild(kw);
      }
      if (isTv) left.appendChild(seasons(t));

      // facts
      var right = h('div', { class: 'mp-right' });
      if (!isTv && t.collection) {
        var c = t.collection;
        right.appendChild(h('a', { class: 'mp-col', href: '#/collection/' + c.id, style: c.backdropPath ? 'background-image:url(' + img('w780', c.backdropPath) + ')' : null },
          h('div', { class: 'in' }, h('span', { text: c.name }), h('span', { class: 'dc-btn', text: 'View' }))));
      }
      var facts = h('div', { class: 'mp-facts' });
      var strip = h('div', { class: 'mp-ratings' });
      function chip(href, logo, text, tip) { strip.appendChild(h('a', { href: href, target: '_blank', rel: 'noreferrer noopener', title: tip }, h('img', { src: '/img/ext/' + logo + '.svg', alt: '' }), text)); strip.hidden = false; }
      strip.hidden = true;
      facts.appendChild(strip);
      var rtUrl = '';
      get(isTv ? '/tv/' + id + '/ratings' : '/movie/' + id + '/ratingscombined').then(function (rt) {
        var r = isTv ? rt : rt.rt, im = isTv ? null : rt.imdb;
        if (r) {
          rtUrl = r.url;
          if (r.criticsRating && typeof r.criticsScore === 'number') strip.insertBefore(h('a', { href: r.url, target: '_blank', rel: 'noreferrer noopener', title: 'Rotten Tomatoes Tomatometer' }, h('img', { src: '/img/ext/' + (r.criticsRating === 'Rotten' ? 'rt_rotten' : 'rt_fresh') + '.svg', alt: '' }), r.criticsScore + '%'), strip.firstChild);
          if (r.audienceRating && r.audienceScore) strip.insertBefore(h('a', { href: r.url, target: '_blank', rel: 'noreferrer noopener', title: 'Rotten Tomatoes Audience Score' }, h('img', { src: '/img/ext/' + (r.audienceRating === 'Spilled' ? 'rt_aud_rotten' : 'rt_aud_fresh') + '.svg', alt: '' }), r.audienceScore + '%'), strip.children[1] || null);
          strip.hidden = false;
          var ex2 = facts.querySelector('.mp-ext'); if (ex2 && r.url) ex2.insertBefore(h('a', { href: r.url, target: '_blank', rel: 'noreferrer noopener', title: 'Rotten Tomatoes' }, h('img', { src: '/img/ext/rt.svg', alt: 'Rotten Tomatoes' })), ex2.children[3] || null);
        }
        if (im && im.criticsScore) { var tip = 'IMDB User Score' + (im.criticsScoreCount ? ' – votes: ' + new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 }).format(im.criticsScoreCount) : '') + '. Information courtesy of IMDb (https://www.imdb.com). Used with permission.'; chip(im.url, 'imdb', String(im.criticsScore), tip); strip.hidden = false; if (!facts.querySelector('.mp-attr')) strip.parentNode.insertBefore(h('div', { class: 'mp-attr' }, 'Information courtesy of IMDb (', h('a', { href: 'https://www.imdb.com', target: '_blank', rel: 'noreferrer noopener', text: 'https://www.imdb.com' }), '). Used with permission.'), strip.nextSibling); }
      }).catch(function () { /* ratings are optional */ });
      if (t.voteCount) chip('https://www.themoviedb.org/' + mt + '/' + id + '?language=en', 'tmdb_logo', Math.round(t.voteAverage * 10) + '%', 'TMDB User Score');
      var orig = isTv ? t.originalName : t.originalTitle;
      if (orig && t.originalLanguage !== 'en') facts.appendChild(fact('Original Title', orig));
      if (isTv && (t.keywords || []).some(function (w) { return w.id === ANIME_KEYWORD; })) facts.appendChild(fact('Series Type', 'Anime'));
      if (t.status) facts.appendChild(fact('Status', t.status));
      if (isTv) {
        if (t.firstAirDate) facts.appendChild(fact('First Air Date', fmtDate(t.firstAirDate)));
        if (t.nextEpisodeToAir && t.nextEpisodeToAir.airDate && t.nextEpisodeToAir.airDate !== t.firstAirDate) facts.appendChild(fact('Next Air Date', fmtDate(t.nextEpisodeToAir.airDate)));
        if ((t.episodeRunTime || []).length) facts.appendChild(fact('Episode Runtime', t.episodeRunTime[0] + ' minutes'));
      } else {
        var relRows = (function () {
          var seen = {}, list = [];
          rel.filter(function (r) { return r.type > 2 && r.type < 6; }).forEach(function (r) { if (!seen[r.type]) { seen[r.type] = 1; list.push(r); } });
          return list;
        })();
        var TYPES = { 3: 'Theatrical Release', 4: 'Digital Release', 5: 'Physical Release' }, ICON = { 3: 'stack', 4: 'down', 5: 'inbox' };
        if (relRows.length) facts.appendChild(fact(relRows.length === 1 ? 'Release Date' : 'Release Dates', relRows.map(function (r) { return h('div', { class: 'rl' }, h('span', { class: 'rt', title: TYPES[r.type] }, K.icon(ICON[r.type])), fmtDate(r.releaseDate)); })));
        else if (t.releaseDate) facts.appendChild(fact('Release Date', fmtDate(t.releaseDate)));
        if (t.revenue > 0) facts.appendChild(fact('Revenue', USD.format(t.revenue)));
        if (t.budget > 0) facts.appendChild(fact('Budget', USD.format(t.budget)));
      }
      if (t.originalLanguage) {
        var sl = (t.spokenLanguages || []).filter(function (l) { return (l.iso6391 || l.iso_639_1) === t.originalLanguage; })[0];
        facts.appendChild(fact('Original Language', link('#/discover/' + (isTv ? 'tv' : 'movies') + '/language/' + t.originalLanguage, langName(t.originalLanguage, sl && sl.name))));
      }
      var pcs = t.productionCountries || [];
      if (pcs.length) facts.appendChild(fact(pcs.length === 1 ? 'Production Country' : 'Production Countries', pcs.map(function (c) { var cc = c.iso31661 || c.iso_3166_1; return h('div', {}, /^[A-Z]{2}$/.test(cc || '') ? h('img', { class: 'fl', src: '/imageproxy/flags/16x12/' + cc.toLowerCase() + '.png', srcset: '/imageproxy/flags/32x24/' + cc.toLowerCase() + '.png 2x, /imageproxy/flags/48x36/' + cc.toLowerCase() + '.png 3x', width: 16, height: 12, alt: '' }) : null, countryName(cc, c.name)); })));
      if (isTv) {
        var nets = t.networks || [];
        if (nets.length) {
          var nv = h('span', {}); nets.forEach(function (n, i) { if (i) nv.appendChild(document.createTextNode(', ')); nv.appendChild(link('#/discover/tv/network/' + n.id, n.name)); });
          facts.appendChild(fact(nets.length === 1 ? 'Network' : 'Networks', nv));
        }
      } else {
        var cos = t.productionCompanies || [];
        if (cos.length) {
          var box = h('div', {}), expanded = false, btn = h('button', { type: 'button', class: 'mp-more' });
          var paint = function () {
            box.textContent = '';
            cos.slice(0, expanded || cos.length <= 4 ? cos.length : 3).forEach(function (s) { box.appendChild(h('div', {}, link('#/discover/movies/studio/' + s.id, s.name))); });
            if (cos.length > 4) { btn.textContent = expanded ? 'Show Less' : 'Show More'; box.appendChild(btn); }
          };
          btn.addEventListener('click', function () { expanded = !expanded; paint(); }); paint();
          facts.appendChild(fact(cos.length === 1 ? 'Studio' : 'Studios', box));
        }
      }
      var wp = (t.watchProviders || []).filter(function (p) { return (p.iso31661 || p.iso_3166_1) === STREAMING; })[0];
      if (wp && (wp.flatrate || []).length) {
        facts.appendChild(fact('Currently Streaming On', h('div', { class: 'mp-prov' }, wp.flatrate.map(function (p) { return h('img', { src: img('w300', p.logoPath), title: p.name, alt: p.name }); })), true));
      }
      var ex = t.externalIds || {};
      facts.appendChild(h('div', { class: 'mp-fact ext' }, extLinks({ type: mt, tmdb: t.id, tvdb: ex.tvdbId, imdb: ex.imdbId || t.imdbId, media: t.mediaInfo && t.mediaInfo.mediaUrl ? { url: t.mediaInfo.mediaUrl, label: t.mediaInfo.mediaServer === 'jellyfin' ? 'Jellyfin' : t.mediaInfo.mediaServer === 'emby' ? 'Emby' : 'Plex' } : null })));
      right.appendChild(facts);

      root.appendChild(h('div', { class: 'mp-ov-row' }, left, right));

      var cast = credits.cast || [];
      if (cast.length) root.appendChild(h('div', { class: 'mp-sec' }, peopleSlider('Cast', '#/' + mt + '/' + id + '/cast', cast.slice(0, 20), function (p) { return p.character; })));
      root.appendChild(relatedSlider(mt, id, 'recommendations', 'Recommendations'));
      root.appendChild(relatedSlider(mt, id, 'similar', isTv ? 'Similar Series' : 'Similar Titles'));
      container.textContent = ''; container.appendChild(root);
    }
  }

  function seasons(t) {
    var list = (t.seasons || []).filter(function (s) { return s.seasonNumber !== 0 && s.episodeCount !== 0; }).slice().reverse();
    var box = h('div', { class: 'mp-seasons' }, h('h2', { text: 'Seasons' }));
    list.forEach(function (s) {
      var body = h('div', { class: 'mp-sbody', hidden: true }), loaded = false;
      var chev = K.icon('down');
      var head = h('button', { type: 'button', class: 'mp-shead' },
        h('span', { class: 'l' }, h('span', { class: 'n', text: 'Season ' + s.seasonNumber }), h('span', { class: 'mp-count', text: s.episodeCount + (s.episodeCount === 1 ? ' Episode' : ' Episodes') })), chev);
      head.addEventListener('click', function () {
        var open = body.hidden; body.hidden = !open; head.classList.toggle('open', open);
        if (open && !loaded) {
          loaded = true; body.appendChild(K.spinner());
          get('/tv/' + t.id + '/season/' + s.seasonNumber).then(function (d) {
            body.textContent = '';
            var eps = (d.episodes || []).slice().reverse();
            if (!eps.length) { body.appendChild(h('p', { class: 'dc-sub', text: 'Episode list unavailable.' })); return; }
            eps.forEach(function (e) { body.appendChild(episode(e)); });
          }).catch(function () { body.textContent = ''; body.appendChild(h('p', { class: 'dc-sub', text: 'Something went wrong while retrieving season data.' })); });
        }
      });
      box.appendChild(h('div', { class: 'mp-season' }, head, body));
    });
    return list.length ? box : h('div', {});
  }

  function episode(e) {
    var badges = h('span', { class: 'mp-eb' });
    if (e.airDate) {
      badges.appendChild(h('span', { class: 'mp-count light', text: fmtDate(e.airDate) }));
      var t0 = new Date(); t0 = Date.UTC(t0.getUTCFullYear(), t0.getUTCMonth(), t0.getUTCDate());
      var diff = Math.round((Date.parse(e.airDate + 'T00:00:00Z') - t0) / 86400000);
      if (Math.abs(diff) <= 8) {
        var rt = new Intl.RelativeTimeFormat('en', { numeric: 'auto' }).format(diff, 'day');
        badges.appendChild(h('span', { class: 'mp-count light', text: (diff < 0 ? 'Aired ' : 'Airing ') + rt }));
      }
    }
    var still = e.stillPath ? h('img', { class: 'still', src: img('w300', String(e.stillPath).replace(/^https?:\/\/image\.tmdb\.org\/t\/p\/original\/+/, '/')), alt: '', loading: 'lazy' }) : null;
    return h('div', { class: 'mp-ep' }, h('div', { class: 't' }, h('h3', { text: e.episodeNumber + ' - ' + e.name }), badges, e.overview ? h('p', { text: e.overview }) : null), still);
  }

  // ---- full lists ----
  function listHeader(heading, parent, href) {
    return h('div', { class: 'dc-top-simple' }, h('h2', { class: 'dc-title' }, h('span', { class: 'g', text: heading })), h('div', { class: 'dc-sub' }, h('a', { href: href, text: parent })));
  }

  function fullList(container, mt, id, sub) {
    container.textContent = ''; container.appendChild(K.spinner());
    var isTv = mt === 'tv';
    var cfg = {
      cast: [isTv ? 'Full Series Cast' : 'Full Cast', function (p) { return p.character; }, 'cast'],
      crew: [isTv ? 'Full Series Crew' : 'Full Crew', function (p) { return p.job; }, 'crew']
    }[sub];
    if (cfg) {
      get('/' + mt + '/' + id).then(function (t) {
        var name = t.title || t.name; pageTitle([cfg[0], name]);
        var grid = h('ul', { class: 'dc-grid' });
        (t.credits[cfg[2]] || []).forEach(function (p) { grid.appendChild(h('li', {}, k.personCard({ id: p.id, name: p.name, profilePath: p.profilePath, sub: cfg[1](p) }, { expand: true }))); });
        container.textContent = '';
        container.appendChild(h('div', { class: 'dc-page' }, listHeader(cfg[0], name, '#/' + mt + '/' + id), grid));
      }).catch(function () { notFoundPage(container); });
      return;
    }
    var heading = sub === 'recommendations' ? 'Recommendations' : isTv ? 'Similar Series' : 'Similar Titles';
    get('/' + mt + '/' + id).then(function (t) {
      var name = t.title || t.name; pageTitle([heading, name]);
      var page = h('div', { class: 'dc-page' }, listHeader(heading, name, '#/' + mt + '/' + id)), box = h('div', {});
      page.appendChild(box); container.textContent = ''; container.appendChild(page);
      k.listView(box, { endpoint: '/' + mt + '/' + id + '/' + sub, query: function () { return ''; } });
    }).catch(function () { notFoundPage(container); });
  }

  // ---- person ----
  function person(container, id) {
    container.textContent = ''; container.appendChild(K.spinner());
    Promise.all([get('/person/' + id), get('/person/' + id + '/combined_credits').catch(function () { return { cast: [], crew: [] }; })]).then(function (rs) {
      var p = rs[0], cr = rs[1]; pageTitle(p.name);
      var filter = 'all', root = h('div', { class: 'pp' });
      var listBox = h('div', {});
      var bios = [].concat(cr.cast, cr.crew).filter(function (x) { return x.backdropPath; });
      var seenBd = {}, bds = []; bios.forEach(function (x) { if (!seenBd[x.backdropPath] && bds.length < 6) { seenBd[x.backdropPath] = 1; bds.push(x.backdropPath); } });
      var fader = h('div', { class: 'pp-bd' }, bds.map(function (b, i) { return h('img', { src: img('w1280', b), alt: '', class: i === 0 ? 'on' : '' }); }), h('div', { class: 'mp-fade' }));
      if (bds.length > 1) {
        var n = 0, tm = setInterval(function () {
          if (!fader.isConnected) { clearInterval(tm); return; }
          var im = fader.querySelectorAll('img'); im[n].classList.remove('on'); n = (n + 1) % im.length; im[n].classList.add('on');
        }, 6000);
      }
      var attr = [];
      if (p.birthday) attr.push(p.deathday ? fmtDate(p.birthday) + ' – ' + fmtDate(p.deathday) : 'Born ' + fmtDate(p.birthday));
      if (p.placeOfBirth) attr.push(p.placeOfBirth);
      var select = h('select', {}, [['all', 'All'], ['movie', 'Movies'], ['tv', 'Series']].map(function (o) { return h('option', { value: o[0], text: o[1] }); }));
      select.addEventListener('change', function () { filter = select.value; paint(); });
      var bio = p.biography ? h('p', { class: 'pp-bio clamp', text: p.biography, title: 'Click to expand' }) : null;
      if (bio) bio.addEventListener('click', function () { bio.classList.toggle('clamp'); });
      var head = h('div', { class: 'pp-head' },
        p.profilePath ? h('img', { class: 'pp-photo', src: img('w300', p.profilePath), alt: '' }) : null,
        h('div', { class: 'pp-info' },
          h('div', { class: 'pp-row' }, h('h1', { text: p.name }), h('div', { class: 'dc-group' }, h('span', { class: 'addon' }, K.icon('stack')), select)),
          extLinks({ type: 'person', tmdb: p.id, imdb: p.imdbId }),
          attr.length ? h('div', { class: 'pp-attr', text: attr.join(' | ') }) : null,
          (p.alsoKnownAs || []).length ? h('div', { class: 'pp-attr', text: 'Also Known As: ' + p.alsoKnownAs.join(', ') }) : null,
          bio));
      root.appendChild(fader); root.appendChild(head); root.appendChild(listBox);

      function merge(list, field, sep) {
        var by = {}, order = [];
        list.forEach(function (c) {
          if (filter !== 'all' && c.mediaType !== filter) return;
          var key = c.mediaType + c.id;
          if (!by[key]) { by[key] = { first: c, vals: [] }; order.push(key); }
          if (c[field]) by[key].vals.push(c[field]);
        });
        return order.map(function (key) { var e = by[key], o = Object.assign({}, e.first); o[field] = e.vals.join(sep); return o; })
          .sort(function (a, b) { return (b.voteCount || 0) - (a.voteCount || 0); });
      }
      function section(title, items, sub) {
        if (!items.length) return null;
        var grid = h('ul', { class: 'dc-grid' });
        items.forEach(function (it) { grid.appendChild(h('li', {}, k.cardFor(it, { expand: true }), sub(it) ? h('div', { class: 'pp-sub', text: sub(it) }) : null)); });
        return h('div', { class: 'pp-sec' }, h('div', { class: 'dc-shead' }, h('div', { class: 'dc-stitle' }, h('span', { text: title }))), grid);
      }
      function paint() {
        listBox.textContent = '';
        var appear = section('Appearances', merge(cr.cast, 'character', ', '), function (c) { return c.character ? 'as ' + c.character : ''; });
        var crew = section('Crew', merge(cr.crew, 'job', ', '), function (c) { return c.job; });
        (p.knownForDepartment === 'Acting' ? [appear, crew] : [crew, appear]).forEach(function (n) { if (n) listBox.appendChild(n); });
      }
      paint();
      container.textContent = ''; container.appendChild(root);
    }).catch(function () { notFoundPage(container, 'This person could not be found.'); });
  }

  // ---- collection ----
  function collection(container, id) {
    container.textContent = ''; container.appendChild(K.spinner());
    Promise.all([get('/collection/' + id), get('/genres/movie').catch(function () { return []; })]).then(function (rs) {
      var c = rs[0], genres = rs[1]; pageTitle(c.name);
      var root = h('div', { class: 'mp' });
      root.appendChild(h('div', { class: 'mp-bd' }, c.backdropPath ? h('img', { src: img('w1280', c.backdropPath), alt: '' }) : null, h('div', { class: 'mp-fade' })));
      var gids = []; (c.parts || []).forEach(function (p) { (p.genreIds || []).forEach(function (g) { if (gids.indexOf(g) < 0) gids.push(g); }); });
      var gl = h('span', {});
      var names = gids.map(function (g) { return genres.filter(function (x) { return x.id === g; })[0]; }).filter(Boolean);
      names.forEach(function (g, i) { if (i) gl.appendChild(document.createTextNode(', ')); gl.appendChild(link('#/discover/movies/genre/' + g.id, g.name)); });
      var n = (c.parts || []).length;
      root.appendChild(h('div', { class: 'mp-head' },
        h('div', { class: 'mp-poster' }, c.posterPath ? h('img', { src: img('w780', c.posterPath), alt: '' }) : h('div', { class: 'np' }, K.icon('inbox'))),
        h('div', { class: 'mp-title' }, h('h1', { text: c.name }), attrs([h('span', { text: n + (n === 1 ? ' Movie' : ' Movies') }), names.length ? gl : null]))));
      if (c.overview) root.appendChild(h('div', { class: 'mp-left solo' }, h('h2', { text: 'Overview' }), h('p', { class: 'mp-ov', text: c.overview })));
      var s = k.slider({ title: 'Movies' });
      if (n) s.fill(c.parts.map(function (p) { return k.cardFor(p); })); else s.empty();
      root.appendChild(h('div', { class: 'mp-sec' }, s));
      container.textContent = ''; container.appendChild(root);
    }).catch(function () { notFoundPage(container, 'This collection could not be found.'); });
  }

  window.Titles = {
    page: function (container, mt, id, sub) {
      if (mt === 'person') return person(container, id);
      if (mt === 'collection') return collection(container, id);
      if (sub) return fullList(container, mt, id, sub);
      return details(container, mt, id);
    }
  };
})();
