// Library pages: the Movies list, a movie's page and Library Import. Layout follows Radarr (movies) with the Sonarr toolbar look.
// Series and Music reuse these pieces. Nothing here talks to Radarr; the library is Castrarium's own.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;


  // The two kinds of Library Import share their pages; the words, the endpoints and the options of a folder differ.
  var MONITOR_MODES = [['all', 'All Episodes'], ['future', 'Future Episodes'], ['missing', 'Missing Episodes'], ['existing', 'Existing Episodes'], ['recent', 'Recent Episodes'],
    ['pilot', 'Pilot Episode'], ['firstSeason', 'First Season'], ['lastSeason', 'Last Season'], ['monitorSpecials', 'Monitor Specials'], ['unmonitorSpecials', 'Unmonitor Specials'], ['none', 'None']];
  var SERIES_TYPES = [['standard', 'Standard'], ['daily', 'Daily'], ['anime', 'Anime']];
  // Radarr's choices for a movie (MonitorTypes): the movie, the movie and its collection, or nothing.
  var MOVIE_MODES = [['movieOnly', 'Movie Only'], ['movieAndCollection', 'Movie and Collection'], ['none', 'None']];
  // Radarr's Minimum Availability: when a movie counts as available (the default is Announced).
  var MIN_AVAIL = [['announced', 'Announced'], ['inCinemas', 'In Cinemas'], ['released', 'Released']];
  function availName(v) { var r = MIN_AVAIL.filter(function (a) { return a[0] === v; })[0]; return r ? r[1] : ''; }
  function tagsOf(text) { return text.split(',').map(function (t) { return t.trim(); }).filter(Boolean); }
  // The language of a TMDB code ("en" is English); the code itself when the browser does not know it.
  function langName(code) {
    try { return new Intl.DisplayNames(['en'], { type: 'language' }).of(code) || code; } catch (e) { return code; }
  }
  var IMPORT_MOVIE = {
    tv: false, mediaType: 'movie', modes: MOVIE_MODES, one: 'Movie', many: 'Movies', lower: 'movie', lowerMany: 'movies', base: '#/movies', importBase: '#/movies/import', tmdb: 'movie', find: 'Find Movie', chunk: 100,
    folders: '/libraryimport/folders?mediaType=movie', search: '/libraryimport/lookup', post: '/libraryimport/movies',
    list: function (id) { return '/libraryimport/folders/' + id + '/movies?lookup=false'; }, lookup: function (id) { return '/libraryimport/folders/' + id + '/lookup'; }
  };
  var IMPORT_TV = {
    tv: true, mediaType: 'tv', one: 'Series', many: 'Series', lower: 'series', lowerMany: 'series', base: '#/series', importBase: '#/series/import', tmdb: 'tv', find: 'Find Series', chunk: 25,
    folders: '/libraryimport/series/folders', search: '/libraryimport/series/lookup', post: '/libraryimport/series',
    list: function (id) { return '/libraryimport/series/folders/' + id + '/series'; }, lookup: function (id) { return '/libraryimport/series/folders/' + id + '/lookup'; }
  };
  var MUSIC_MODES = [['all', 'All Albums'], ['future', 'Future Albums'], ['missing', 'Missing Albums'], ['existing', 'Existing Albums'], ['latest', 'Latest Album'], ['first', 'First Album'], ['none', 'None']];
  // MusicBrainz artists, made to look like the TMDB candidates the rows are written for.
  function normMusic(c) {
    return { tmdbId: c.mbid, mbid: c.mbid, title: c.name + (c.disambiguation ? ' (' + c.disambiguation + ')' : ''), year: c.beginYear || '', coverUrl: c.cover, inLibrary: c.inLibrary, fromTags: !!c.fromTags };
  }
  var IMPORT_MUSIC = {
    tv: false, music: true, mediaType: 'music', one: 'Artist', many: 'Artists', lower: 'artist', lowerMany: 'artists', base: '#/music', importBase: '#/music/import', find: 'Find Artist', chunk: 10,
    crumb: 'Music', word: 'music', eg: 'artist/album/01 track.flac', rootEg: '/music', oneEg: '/music/artist name', modes: MUSIC_MODES, norm: normMusic,
    folders: '/libraryimport/music/folders', search: '/libraryimport/music/lookup', post: '/libraryimport/music',
    list: function (id) { return '/libraryimport/music/folders/' + id + '/artists'; }, lookup: function (id) { return '/libraryimport/music/folders/' + id + '/lookup'; }
  };
  function fieldLabel(text, ctl) { return h('label', {}, h('span', { text: text }), ctl); }
  function selectOf(options, value, on) {
    var sel = h('select', { class: 'lb-sel' });
    options.forEach(function (o) { sel.appendChild(h('option', { value: o[0], text: o[1] })); });
    sel.value = value; sel.addEventListener('change', function () { on(sel.value); });
    return sel;
  }

  // The quality profiles of a kind ('tv' or 'movie'); an empty list when there are none or they cannot be read.
  function profileList(kind) {
    return A.call('GET', '/qualityprofile?mediaType=' + kind).then(function (r) { return r.ok && Array.isArray(r.data) ? r.data : []; });
  }
  // A drop-down of the profiles; with noneText the first choice is "no profile" (value 0).
  function profileSelect(list, current, on, noneText) {
    var sel = h('select', { class: 'lb-sel' });
    if (noneText) sel.appendChild(h('option', { value: '0', text: noneText }));
    list.forEach(function (p) { sel.appendChild(h('option', { value: String(p.id), text: p.name + (p.isDefault ? ' (Default)' : '') })); });
    sel.value = String(current || 0); if (sel.value !== String(current || 0)) sel.value = noneText ? '0' : String((list[0] || {}).id || 0);
    sel.addEventListener('change', function () { on(+sel.value); });
    return sel;
  }

  // Organize Selected Series / Movies (Sonarr's and Radarr's bulk Rename Files): the one-item rename previews are read for
  // every selected item, a summary is shown, and Organize applies them one after the other.
  // o: {noun, base ('/library/series'), ids, titleOf(id), folders (movies: rename the folder too), done()}
  function organizeSelected(o) {
    var body = h('div', { class: 'lb-form' }, K.spinner()), plans = [];
    var mo = K.modal({ title: 'Organize Selected ' + o.noun, okText: 'Organize', body: body, okDisabled: true, onOk: function () {
      var todo = plans.filter(function (p) { return p.files.length || p.folder; }), fails = 0, renamed = 0;
      mo.busy(true);
      todo.reduce(function (pr, p) {
        return pr.then(function () {
          var req = { fileIds: p.files }; if (o.folders) req.renameFolder = p.folder;
          if (!p.files.length && !o.folders) return null;
          return A.call('POST', o.base + '/' + p.id + '/rename', req).then(function (r) { if (r.ok) renamed += r.data.renamed || 0; else fails++; });
        });
      }, Promise.resolve()).then(function () {
        mo.busy(false); mo.close();
        toast(fails ? 'error' : 'success', fails ? fails + ' of ' + todo.length + ' could not be organized.' : renamed + (renamed === 1 ? ' file' : ' files') + ' renamed.');
        if (o.done) o.done();
      });
    } });
    o.ids.reduce(function (pr, id) {
      return pr.then(function () {
        return A.call('GET', o.base + '/' + id + '/rename').then(function (r) {
          var items = r.ok ? (r.data.items || []).filter(function (it) { return it.status === 'rename'; }) : [];
          plans.push({ id: id, title: o.titleOf(id), files: items.map(function (it) { return it.fileId; }), folder: !!(r.ok && r.data.folder && r.data.folder.status === 'rename') });
        });
      });
    }, Promise.resolve()).then(function () {
      body.textContent = '';
      var todo = plans.filter(function (p) { return p.files.length || p.folder; });
      if (!todo.length) { body.appendChild(h('p', { text: 'Nothing to rename: every file already has the name Castrarium would give it.' })); return; }
      body.appendChild(h('p', { class: 'dc-sub', text: 'Preview Rename shows the new names of one ' + (o.folders ? 'movie' : 'series') + ' before renaming. This renames the files of all the selected ' + o.noun.toLowerCase() + ' that do not have their new name yet; nothing is overwritten.' }));
      body.appendChild(h('ul', { class: 'sr-del-list' }, todo.slice(0, 30).map(function (p) {
        return h('li', { text: p.title + ': ' + p.files.length + (p.files.length === 1 ? ' file' : ' files') + (p.folder ? ' and the folder' : '') });
      }), todo.length > 30 ? h('li', { text: '… and ' + (todo.length - 30) + ' more' }) : null));
      mo.disable(false);
    });
    return mo;
  }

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

  // ---- shared pieces ----
  function tbtn(iconName, text, onclick, o) {
    var b = h('button', { class: 'btn lb-btn' + (o && o.primary ? ' primary' : ''), type: 'button', onclick: onclick }, K.icon(iconName), h('span', { text: text }));
    if (o && o.title) b.title = o.title;
    return b;
  }
  function sep() { return h('span', { class: 'sep' }); }

  // The Update All button: starts the refresh and then asks /refresh/status until it ends, showing "Updating 12 of 40".
  // A new button (the toolbar is repainted) resumes a refresh that is already running; one that has left the page stops asking.
  function updateAll(base, reload) {
    var span = h('span', { text: 'Update All' });
    var b = h('button', { class: 'btn lb-btn', type: 'button', onclick: start }, K.icon('arrowcircle'), span);
    var watching = false, polling = false;
    function label(s) {
      span.textContent = s.running ? (s.total ? 'Updating ' + s.done + ' of ' + s.total : 'Updating') : 'Update All';
      b.disabled = !!s.running;
    }
    function poll() {
      if (polling || !document.body.contains(b)) return;
      polling = true;
      A.call('GET', base + '/refresh/status').then(function (r) {
        polling = false;
        if (!document.body.contains(b)) return;
        if (!r.ok) { watching = false; label({}); toast('error', msg(r, 'Could not read the update progress.')); return; }
        label(r.data);
        if (r.data.running) { setTimeout(poll, 2000); return; }
        if (!watching) return;
        watching = false;
        var e = r.data.errors || 0;
        toast(e ? 'error' : 'success', e ? 'Updated ' + (r.data.done - e) + ' of ' + r.data.total + '; ' + e + ' failed.' : 'Library updated (' + r.data.total + ').');
        if (reload) reload();
      });
    }
    function start() {
      A.call('POST', base + '/refresh').then(function (r) {
        if (!r.ok) { toast('error', msg(r, 'Could not start the update.')); return; }
        watching = true; label(r.data); poll();
      });
    }
    // Resume watching a refresh that is already running (started earlier, or by someone else).
    setTimeout(function () { if (document.body.contains(b)) poll(); }, 0);
    return b;
  }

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
        } }, h('span', { class: 'tick' }, on ? K.icon(o && o.tickIcon ? o.tickIcon() : 'check') : null), it[1]));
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
        bar.appendChild(tbtn('folder', 'Preview Rename', function () { renameModal(m, reload); }, { title: 'Show the new names of the movie files and folder before renaming them' }));
        bar.appendChild(tbtn('pencil', 'Edit', function () { editModal(m, reload); }));
        if (window.ISearch) bar.appendChild(tbtn('search', 'Interactive Search', function () { window.ISearch.open({ kind: 'movie', title: m.title, year: m.year, tmdbId: m.tmdbId, imdbId: m.imdbId }); }, { title: 'Look for releases of this movie and choose one' }));
        if (m.files && m.files.length) bar.appendChild(tbtn('folder', 'Manage Files', function () { manageFiles(m, reload); }, { title: 'Choose files of this movie to delete' }));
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
              fact('Status', m.hasFile ? 'Downloaded' : s.text, s.cls),
              m.hasFile && m.quality ? fact('Quality', m.quality) : null,
              m.rating ? fact('TMDb', m.rating.toFixed(1) + ' / 10') : null,
              fact('Size', m.sizeOnDisk ? size(m.sizeOnDisk) : '—'),
              m.qualityProfileName ? fact('Quality Profile', m.qualityProfileName) : null,
              m.collection && m.collection.name ? fact('Collection', m.collection.name) : null,
              m.originalLanguage ? fact('Original Language', langName(m.originalLanguage)) : null,
              m.minimumAvailability ? fact('Minimum Availability', availName(m.minimumAvailability)) : null,
              (m.tags && m.tags.length) ? fact('Tags', m.tags.join(', ')) : null,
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
      movieHistory(container, m);
      castAndCrew(container, m);
    });
  }

  // Radarr's History tab: what was grabbed, completed, failed or imported for this movie (needs Manage Downloads).
  function movieHistory(container, m) {
    if (!can()) return;
    A.call('GET', '/activity/history?type=movie&tmdbId=' + m.tmdbId + '&pageSize=50').then(function (r) {
      if (!r.ok || !r.data.items || !r.data.items.length) return;
      var NAMES = { grabbed: 'Grabbed', completed: 'Download Completed', failed: 'Download Failed', removed: 'Removed', imported: 'Imported', blocklisted: 'Blocklisted' };
      var sec = h('div', { class: 'lb-sections' }, h('h2', { text: 'History' }));
      var rows = r.data.items.map(function (x) {
        return h('tr', {}, h('td', { text: NAMES[x.event] || x.event }), h('td', { class: 'lb-path', text: x.sourceTitle }), h('td', { text: x.quality || '' }), h('td', { text: x.indexer || '' }),
          h('td', { text: x.date ? new Date(x.date).toLocaleString() : '' }), h('td', { class: 'dc-sub', text: x.details || '' }));
      });
      sec.appendChild(h('div', { class: 'lb-table-wrap' }, h('table', { class: 'lb-table' },
        h('thead', {}, h('tr', {}, h('th', { text: 'Event' }), h('th', { text: 'Source Title' }), h('th', { text: 'Quality' }), h('th', { text: 'Indexer' }), h('th', { text: 'Date' }), h('th', { text: 'Details' }))),
        h('tbody', {}, rows))));
      var first = container.querySelector('.lb-sections');
      container.insertBefore(sec, first && first.nextSibling);
    });
  }

  // Radarr's Metadata section: the cast and the main crew of the movie, from TMDB (the same people as the Discover page).
  function castAndCrew(container, m) {
    var D = window.Discover && window.Discover.kit;
    if (!D || !D.slider || !D.personCard) return;
    A.call('GET', '/movie/' + m.tmdbId).then(function (r) {
      var cr = r.ok && r.data && r.data.credits;
      if (!cr) return;
      var sec = h('div', { class: 'lb-sections' });
      function slider(title, people, sub) {
        if (!people.length) return;
        var s = D.slider({ title: title, placeholder: function () { return h('div', { class: 'pc' }, h('div', { class: 'pc-in' })); } });
        s.fill(people.map(function (p) { return D.personCard({ id: p.id, name: p.name, profilePath: p.profilePath, sub: sub(p) }); }));
        sec.appendChild(s);
      }
      slider('Cast', (cr.cast || []).slice(0, 20), function (p) { return p.character || ''; });
      var jobs = { Director: 1, Writer: 2, Screenplay: 2, Producer: 3, 'Executive Producer': 3, 'Original Music Composer': 4, 'Director of Photography': 4 };
      var crew = (cr.crew || []).filter(function (p) { return jobs[p.job]; }).sort(function (a, b) { return jobs[a.job] - jobs[b.job]; }).slice(0, 20);
      slider('Crew', crew, function (p) { return p.job || ''; });
      if (sec.childNodes.length) { sec.insertBefore(h('h2', { text: 'Metadata' }), sec.firstChild); container.appendChild(sec); }
    });
  }

  // Radarr's Manage Files: the files of the movie with their quality, languages and release group; the chosen ones are deleted.
  function manageFiles(m, done) {
    var picked = {}, files = m.files || [];
    var all = h('input', { type: 'checkbox', 'aria-label': 'Select all' });
    var boxes = files.map(function (f) {
      return h('input', { type: 'checkbox', 'aria-label': 'Select ' + f.relativePath, onchange: function () { picked[f.id] = this.checked; paint(); } });
    });
    var count = h('span', { class: 'dc-sub' });
    function paint() {
      var n = files.filter(function (f) { return picked[f.id]; }).length;
      count.textContent = n + (n === 1 ? ' file selected' : ' files selected');
      all.checked = n === files.length;
      if (mo) mo.disable(n === 0);
    }
    all.addEventListener('change', function () { files.forEach(function (f, i) { picked[f.id] = all.checked; boxes[i].checked = all.checked; }); paint(); });
    var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {}, h('th', {}, all), h('th', { text: 'Relative Path' }), h('th', { text: 'Release Group' }), h('th', { text: 'Quality' }), h('th', { text: 'Languages' }), h('th', { text: 'Size' }))),
      h('tbody', {}, files.map(function (f, i) {
        return h('tr', {}, h('td', {}, boxes[i]), h('td', { class: 'lb-path', text: f.relativePath }), h('td', { text: f.releaseGroup || '' }),
          h('td', {}, f.quality ? h('span', { class: 'lb-pill ok', text: f.quality }) : null), h('td', { text: (f.languages || []).join(', ') }), h('td', { text: size(f.size) }));
      })));
    var mo = K.modal({ title: 'Manage Files', okText: 'Delete', okClass: 'danger',
      body: h('div', { class: 'lb-form' }, h('div', { class: 'lb-table-wrap' }, t), count, h('p', { class: 'dc-sub', text: 'The chosen files are removed from the movie folder and from the library.' })),
      onOk: function () {
        var ids = files.filter(function (f) { return picked[f.id]; }).map(function (f) { return f.id; });
        if (!ids.length) return;
        mo.busy(true);
        A.call('POST', '/library/movies/' + m.id + '/files/delete', { fileIds: ids }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not delete the files.')); return; }
          toast(r.data.failed ? 'error' : 'success', r.data.failed ? r.data.removed + ' deleted, ' + r.data.failed + ' could not be deleted.' : (r.data.removed === 1 ? 'File deleted.' : r.data.removed + ' files deleted.'));
          mo.close(); done();
        });
      } });
    paint();
  }
  function fact(label, value, cls) {
    return h('div', { class: 'lb-fact' }, h('div', { class: 'k', text: label }), h('div', { class: 'v' }, cls ? h('span', { class: 'lb-pill ' + cls, text: value }) : value));
  }

  function editModal(m, done) {
    var monitored = h('input', { type: 'checkbox' }); monitored.checked = !!m.monitored;
    var root = h('select', {}, h('option', { value: '', text: '—' }));
    var path = h('input', { type: 'text', value: m.path || '' });
    var move = h('input', { type: 'checkbox' });
    var avail = selectOf(MIN_AVAIL, m.minimumAvailability || 'announced', function () {});
    var tags = h('input', { type: 'text', value: (m.tags || []).join(', '), placeholder: 'Comma separated tags' });
    var profile = h('select', { class: 'lb-sel' }), profileRow = K.row('Quality Profile', profile, { tip: 'The quality profile of this movie (Settings > Quality Profiles)' });
    profileRow.hidden = true;
    profileList('movie').then(function (list) {
      if (!list.length) return;
      profile.parentNode.replaceChild(profileSelect(list, m.qualityProfileId, function () {}, 'None'), profile);
      profile = profileRow.querySelector('select'); profileRow.hidden = false;
    });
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
        K.row('Monitored', monitored), K.row('Minimum Availability', avail, { tip: 'When the movie counts as available: when it is announced, when it is in cinemas or when it is released' }), profileRow, K.row('Tags', tags), K.row('Root Folder', root), K.row('Path', path), K.row('Move Files', move, { tip: 'Move the folder (and the files in it) to the new root folder or path. Without it only the saved location of the folder changes. Files are moved within one drive.' })),
      onOk: function () {
        mo.busy(true);
        var body = { monitored: monitored.checked, rootFolderId: root.value ? +root.value : null, path: path.value.trim() || null, minimumAvailability: avail.value, tags: tagsOf(tags.value) };
        if (!profileRow.hidden && +profile.value !== (m.qualityProfileId || 0)) body.qualityProfileId = +profile.value;
        // Move Files with only the root changed: the folder keeps its name in the new root, so the old path is not sent
        if (move.checked && root.value && +root.value !== m.rootFolderId) {
          body.moveFiles = true;
          if (path.value.trim() === (m.path || '')) delete body.path;
        } else if (move.checked && path.value.trim() !== (m.path || '')) body.moveFiles = true;
        A.call('PUT', '/library/movies/' + m.id, body).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
          mo.close(); done();
        });
      }
    });
  }

  // Radarr's "Preview Rename": the files (and the folder) whose name would change, and the ones to rename.
  // Nothing is renamed until the person presses Rename; the server works the names out again and never overwrites.
  function renameModal(m, done) {
    var body = h('div', { class: 'lb-form' }, K.spinner());
    var ticks = [], folderTick = null;
    var mo = K.modal({
      title: 'Preview Rename - ' + m.title, okText: 'Rename',
      body: body,
      onOk: function () {
        var ids = ticks.filter(function (t) { return t.cb.checked; }).map(function (t) { return t.id; });
        var rf = !!(folderTick && folderTick.checked);
        if (!ids.length && !rf) { mo.close(); return; }
        mo.busy(true);
        A.call('POST', '/library/movies/' + m.id + '/rename', { fileIds: ids, renameFolder: rf }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not rename.')); return; }
          var bad = r.data.results.filter(function (x) { return x.status !== 'renamed'; }).length + (rf && r.data.folder !== 'renamed' ? 1 : 0);
          var kept = r.data.extrasNotRenamed || 0;
          toast(bad || kept ? 'warning' : 'success', 'Renamed' + (bad ? ', ' + bad + ' skipped' : '') + (kept ? (bad ? '; ' : ', ') + kept + (kept === 1 ? ' subtitle file' : ' subtitle files') + ' could not be renamed with the video and still ' + (kept === 1 ? 'has' : 'have') + ' the old name' : '') + '.');
          mo.close(); if (done) done();
        });
      }
    });
    A.call('GET', '/library/movies/' + m.id + '/rename').then(function (r) {
      body.textContent = '';
      if (!r.ok) { body.appendChild(K.alert('error', msg(r, 'Could not read the files.'))); return; }
      var items = r.data.items, f = r.data.folder;
      if (!items.length && !f) { body.appendChild(h('p', { text: 'Nothing to rename: the files and the folder already have the names Castrarium would give them.' })); return; }
      var why = { exists: 'Something with the new name is already there', conflict: 'Two files would get the same name', missing: 'The file is not on disk' };
      function row(cb, from, to, ok, status) {
        return h('label', { class: 'rn-row' + (ok ? '' : ' bad') }, cb,
          h('span', {}, h('div', { class: 'rn-from', text: from }), h('div', { class: 'rn-to', text: '→ ' + to }), ok ? null : h('div', { class: 'lb-rowerr', text: why[status] || status })));
      }
      if (f) {
        folderTick = h('input', { type: 'checkbox', checked: f.status === 'rename', disabled: f.status !== 'rename' });
        body.appendChild(h('div', { class: 'dc-sub', text: 'Folder' }));
        body.appendChild(row(folderTick, f.from, f.to, f.status === 'rename', f.status));
      }
      if (items.length) body.appendChild(h('div', { class: 'dc-sub', text: 'Files' }));
      items.forEach(function (it) {
        var ok = it.status === 'rename';
        var cb = h('input', { type: 'checkbox', checked: ok, disabled: !ok });
        ticks.push({ id: it.fileId, cb: cb });
        var rw = row(cb, it.from, it.to, ok, it.status);
        (it.extras || []).map(function (x) { return h('div', { class: 'rn-extra', text: '+ ' + x.from + ' → ' + x.to + (x.status === 'rename' ? '' : ' (a file with the new name is already there, so this one keeps its name)') }); }).forEach(function (x) { rw.lastChild.appendChild(x); });
        body.appendChild(rw);
      });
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
  // ---- Library Import: the layout and behaviour of Sonarr's and Radarr's import pages, for movies ----
  // Start page: tips, the folders that can be imported (path, free space, unmapped folders) and Import All Folders. Folders are added and removed in Settings > Folders.
  // Scan page: every folder of the chosen root on one page; Find Movie looks one up, Search N Folders looks them all up,
  // a bar at the bottom holds the defaults, the counters, Compact rows, Metadata Settings and Import N Movies.
  // The languages TMDB can answer in (the same 53 as Sonarr's Metadata Language), ISO 639-1 codes.
  var LANGS = [['en', 'English'], ['ar', 'Arabic'], ['bg', 'Bulgarian'], ['ca', 'Catalan'], ['zh', 'Chinese'], ['hr', 'Croatian'], ['cs', 'Czech'], ['da', 'Danish'],
    ['nl', 'Dutch'], ['et', 'Estonian'], ['fi', 'Finnish'], ['fr', 'French'], ['de', 'German'], ['el', 'Greek'], ['he', 'Hebrew'], ['hi', 'Hindi'], ['hu', 'Hungarian'],
    ['is', 'Icelandic'], ['id', 'Indonesian'], ['it', 'Italian'], ['ja', 'Japanese'], ['ko', 'Korean'], ['lv', 'Latvian'], ['lt', 'Lithuanian'], ['ms', 'Malay'],
    ['no', 'Norwegian'], ['fa', 'Persian'], ['pl', 'Polish'], ['pt', 'Portuguese'], ['ro', 'Romanian'], ['ru', 'Russian'], ['sr', 'Serbian'], ['sk', 'Slovak'],
    ['sl', 'Slovenian'], ['es', 'Spanish'], ['sv', 'Swedish'], ['ta', 'Tamil'], ['te', 'Telugu'], ['th', 'Thai'], ['tr', 'Turkish'], ['uk', 'Ukrainian'],
    ['vi', 'Vietnamese'], ['af', 'Afrikaans'], ['sq', 'Albanian'], ['az', 'Azerbaijani'], ['bn', 'Bengali'], ['bs', 'Bosnian'], ['ka', 'Georgian'], ['kn', 'Kannada'],
    ['ml', 'Malayalam'], ['mr', 'Marathi'], ['ur', 'Urdu'], ['eu', 'Basque']];
  function store(key, val) {
    try { if (val === undefined) return localStorage.getItem('castrarium.' + key); localStorage.setItem('castrarium.' + key, val); } catch (e) { /* private mode */ }
    return null;
  }
  function langSelect(value, onchange) {
    var s = h('select', { class: 'lb-sel' });
    LANGS.forEach(function (l) { var o = h('option', { value: l[0], text: l[1] }); if (l[0] === value) o.selected = true; s.appendChild(o); });
    s.addEventListener('change', function () { onchange(s.value); });
    return s;
  }

  function importFolders(container, cfg) {
    cfg = cfg || IMPORT_MOVIE;
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page lb-imp' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Import ' + cfg.many }));
    wrap.appendChild(h('p', { class: 'dc-sub lb-lead', text: 'Import an existing organized library to add ' + cfg.lowerMany + ' to Castrarium' }));
    wrap.appendChild(h('div', { class: 'lb-tips' },
      h('div', { class: 'lb-tips-h', text: 'Some tips to ensure the import goes smoothly:' }),
      h('ul', {},
        h('li', {}, 'Make sure that your files include the quality in their filenames. e.g. ', h('code', { text: cfg.music ? cfg.eg : (cfg.tv ? 'episode.s02e15.bluray.mkv' : 'movie.2008.bluray.mkv') })),
        h('li', {}, 'Point Castrarium to the folder containing all of your ' + (cfg.music ? 'music' : (cfg.tv ? 'TV shows' : 'movies')) + ', not a specific one. e.g. ', h('code', { text: cfg.music ? cfg.rootEg : (cfg.tv ? '/tv' : '/movies') }), ' and not ',
          h('code', { text: cfg.music ? cfg.oneEg : (cfg.tv ? '/tv/show name' : '/movies/the matrix') }), '. Additionally, each ' + cfg.lower + ' must be in its own folder within the root/library folder.'),
        h('li', {}, 'Do not use for importing downloads from your download client, this is only for existing organized libraries, not unsorted files.'),
        h('li', {}, 'Importing adds the ' + cfg.lowerMany + ' to Castrarium and reads your files; it does not change them. Use Preview Rename afterwards if you want them renamed, which shows the new names first and changes nothing until you confirm.'))));
    wrap.appendChild(h('h2', { class: 'lb-h2', text: 'Folders' }));
    var box = h('div', {}, K.spinner());
    wrap.appendChild(box);
    // Folders are added and removed in Settings > Folders. This does what clicking a path does, for every folder listed.
    var allBtn = h('button', { class: 'k-btn primary lb-choose', type: 'button', hidden: true, onclick: function () { location.hash = cfg.importBase + '/all'; } }, K.icon('folder'), 'Import All Folders');
    wrap.appendChild(allBtn);

    function load() {
      A.call('GET', cfg.folders).then(function (r) {
        box.textContent = '';
        var rows = r.ok ? (r.data || []) : [];
        allBtn.hidden = !rows.length; allBtn.style.display = rows.length ? '' : 'none'; // .k-btn would show a hidden button
        if (!rows.length) { box.appendChild(h('div', { class: 'lb-empty' }, K.icon('folder'), h('p', {}, 'No folder is set for your ' + (cfg.music ? 'music' : (cfg.tv ? 'TV shows' : 'movies')) + ' yet. Add the folder that holds them in ', h('a', { href: '#/settings/folders', text: 'Settings > Folders' }), ', then come back to import.'))); return; }
        var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {}, h('th', { text: 'Path' }), h('th', { text: 'Free Space' }), h('th', { text: 'Unmapped Folders' }))));
        var tb = h('tbody');
        rows.forEach(function (f) {
          tb.appendChild(h('tr', {},
            h('td', { class: 'lb-path' }, h('a', { href: cfg.importBase + '/' + f.id, text: f.path })),
            h('td', { text: f.accessible === false ? 'Not accessible' : (f.freeSpace > 0 ? size(f.freeSpace) : '—') }),
            h('td', { text: f.unmappedFolders ? String(f.unmappedFolders) : '-' })));
        });
        t.appendChild(tb); box.appendChild(h('div', { class: 'lb-table-wrap' }, t));
      });
    }
    load();
  }

  function importScan(container, rootId, cfg) {
    cfg = cfg || IMPORT_MOVIE;
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page lb-imp lb-scan' });
    container.appendChild(wrap);
    wrap.appendChild(h('div', { class: 'lb-crumb' }, h('a', { href: cfg.base, text: cfg.crumb || (cfg.tv ? 'Series' : 'Movies') }), ' · ', h('a', { href: cfg.importBase, text: 'Import ' + cfg.many })));
    var sub = h('p', { class: 'dc-sub', text: 'Reading the folder…' });
    var listEl = h('div', { class: 'lb-imp-list' });
    wrap.appendChild(sub); wrap.appendChild(listEl);

    var items = [], lang = store('importLang') || 'en', defMonitor = cfg.music ? 'all' : (cfg.tv ? 'all' : 'movieOnly'), defType = 'standard', defFolder = true, compact = store('importCompact') === '1';
    // Quality profiles (series and movies): the default is chosen at first; every row starts with it
    var profiles = [], defProfile = 0, profKind = cfg.tv ? 'tv' : 'movie';
    var searching = false, stopFlag = false, importing = false;
    if (compact) listEl.classList.add('compact');
    var dismiss = null;

    // ---- the bar at the bottom ----
    var selAll = h('input', { type: 'checkbox', 'aria-label': 'Select all', onchange: function () {
      items.forEach(function (it) { if (it.selected) it.picked = selAll.checked; }); items.forEach(paintRow); bar(); } });
    var selTxt = h('span', { class: 'lb-b-sel' });
    var readyTxt = h('span', { class: 'lb-b-dot ok' }), pendTxt = h('span', { class: 'lb-b-dot warn' });
    var compactCb = h('input', { type: 'checkbox', checked: compact, onchange: function () {
      compact = compactCb.checked; store('importCompact', compact ? '1' : '0'); listEl.classList.toggle('compact', compact); } });
    function monSelect(val, on) {
      return selectOf(cfg.modes || MONITOR_MODES, val, on);
    }
    var monSel = monSelect(defMonitor, function (v) { defMonitor = v; });
    var typeSel = selectOf(SERIES_TYPES, defType, function (v) { defType = v; });
    var folderSel = selectOf([['1', 'Yes'], ['0', 'No']], '1', function (v) { defFolder = v === '1'; });
    var langSel = langSelect(lang, setLang);
    var defAvail = 'announced';
    var availSel = selectOf(MIN_AVAIL, defAvail, function (v) { defAvail = v; });
    var movieImport = !cfg.tv && !cfg.music;
    var profSel = h('select', { class: 'lb-sel' }), profLabel = fieldLabel('Quality Profile', profSel);
    profLabel.hidden = true;
    if (!cfg.music) profileList(profKind).then(function (list) {
      if (!list.length) return;
      profiles = list; var d = list.filter(function (p) { return p.isDefault; })[0] || list[0]; defProfile = d.id;
      profSel.parentNode.replaceChild(profileSelect(list, defProfile, function (v) { defProfile = v; }), profSel);
      profSel = profLabel.querySelector('select'); profLabel.hidden = false; items.forEach(paintRow);
    });
    var applyBtn = h('button', { class: 'k-btn', type: 'button', text: 'Apply to Selected', onclick: function () {
      items.forEach(function (it) { if (it.picked && it.selected) { it.monitored = defMonitor; if (profiles.length) it.profile = defProfile; if (movieImport) it.avail = defAvail; if (cfg.tv) { it.seriesType = defType; it.seasonFolder = defFolder; it.language = lang; } paintRow(it); } }); } });
    var metaBtn = h('button', { class: 'k-btn', type: 'button', text: 'Metadata Settings', onclick: metadataSettings });
    var importBtn = h('button', { class: 'k-btn', type: 'button', onclick: doImport });
    var laterBtn = h('button', { class: 'k-btn', type: 'button', title: 'Queue the folders that are not matched yet. Castrarium finds their artists in the background, slowly, and retries when MusicBrainz is busy.', onclick: function () { queueLater(laterItems()); } });
    var searchBtn = h('button', { class: 'k-btn primary', type: 'button', onclick: function () { if (searching) stopFlag = true; else searchAll(); } });
    var barEl = h('div', { class: 'lb-imp-bar' },
      h('div', { class: 'lb-imp-defaults' }, h('span', { class: 'lb-b-h', text: 'Defaults' }),
        h('label', {}, h('span', { text: 'Monitor' }), monSel), movieImport ? fieldLabel('Minimum Availability', availSel) : null, profLabel, cfg.music ? null : h('label', {}, h('span', { text: 'Metadata Language' }), langSel), applyBtn),
      h('div', { class: 'lb-imp-bottom' },
        h('label', { class: 'lb-b-chk' }, selAll, selTxt), readyTxt, pendTxt,
        h('label', { class: 'lb-b-chk' }, compactCb, h('span', { text: 'Compact rows' })),
        h('span', { class: 'lb-b-fill' }), metaBtn, cfg.music ? laterBtn : null, importBtn, searchBtn));
    wrap.appendChild(barEl);
    if (cfg.tv && !cfg.music) {
      var defs = barEl.querySelector('.lb-imp-defaults');
      defs.insertBefore(fieldLabel('Series Type', typeSel), applyBtn);
      defs.insertBefore(fieldLabel('Season Folder', folderSel), applyBtn);
    }

    function setLang(v) { lang = v; store('importLang', v); langSel.value = v; }
    function counts() {
      var c = { total: items.length, selected: 0, ready: 0, pending: 0 };
      items.forEach(function (it) { if (it.selected) c.ready++; if (it.picked && it.selected) c.selected++; if (it.state === 'pending') c.pending++; });
      return c;
    }
    function bar() {
      var c = counts();
      selTxt.textContent = c.selected + ' of ' + c.total + ' selected';
      selAll.checked = c.ready > 0 && c.selected === c.ready; selAll.disabled = !c.ready || importing;
      readyTxt.textContent = c.ready + ' ready'; pendTxt.textContent = c.pending + ' pending';
      importBtn.textContent = 'Import ' + c.selected + (c.selected === 1 ? ' ' + cfg.one : ' ' + cfg.many); importBtn.disabled = !c.selected || importing || searching;
      searchBtn.textContent = searching ? 'Stop' : 'Search ' + c.pending + (c.pending === 1 ? ' Folder' : ' Folders');
      searchBtn.disabled = importing || (!searching && !c.pending);
      metaBtn.disabled = searching || importing; applyBtn.disabled = !c.selected;
      if (cfg.music) { var n = laterItems().length; laterBtn.textContent = 'Match ' + n + (n === 1 ? ' folder later' : ' folders later'); laterBtn.disabled = !n || importing || searching; }
    }
    function metadataSettings() {
      var s = langSelect(lang, function () {});
      var mo = K.modal({ title: 'Metadata Settings', okText: 'Save',
        body: h('div', {}, K.row('Metadata Source', h('span', { text: cfg.music ? 'MusicBrainz' : 'TMDB' })),
          cfg.music ? null : K.row('Metadata Language', s, { tip: 'The language of the titles and overviews TMDB returns when a folder is looked up.' })),
        onOk: function () { setLang(s.value); mo.close(); } });
    }

    // ---- one row ----
    function tmdbLink(c) {
      var name = cfg.music ? 'MusicBrainz' : 'TMDB', url = cfg.music ? 'https://musicbrainz.org/artist/' + c.mbid : 'https://www.themoviedb.org/' + cfg.tmdb + '/' + c.tmdbId;
      return h('a', { class: 'lb-ic', href: url, target: '_blank', rel: 'noopener noreferrer', title: 'Open on ' + name, 'aria-label': 'Open on ' + name }, K.icon('external'));
    }
    // One row, laid out like Sonarr's import card: tick box, poster (a dashed "?" until matched), the name and folder,
    // and on the right either the settings of the match (each with its label above) or "Pending" and the lookup button.
    function paintRow(it) {
      var matched = !!it.selected && !it.editing && it.state !== 'nomatch';
      var row = h('div', { class: 'lb-imp-row' + (matched ? ' matched' : ' attn') + (it.editing ? ' searching' : '') + (it.state === 'loading' ? ' loading' : '') });
      var cb = h('input', { type: 'checkbox', 'aria-label': 'Select row', checked: !!(it.picked && it.selected), disabled: !it.selected || importing,
        onchange: function () { it.picked = cb.checked; bar(); } });
      row.appendChild(h('label', { class: 'lb-imp-sel' }, cb));
      var c = it.selected;
      var pic = c && c.posterPath ? h('img', { src: poster(c.posterPath, 'w300'), alt: '' })
        : (c && c.coverUrl ? (function () {
          // The server finds the cover when the image is asked for; an artist with none leaves the "?" box.
          var im = h('img', { class: 'mu-sqimg', src: c.coverUrl, alt: '' });
          im.addEventListener('error', function () { var p = im.parentNode; if (p) { p.classList.add('ph'); p.textContent = '?'; } });
          return im;
        })() : null);
      row.appendChild(h('div', { class: 'lb-imp-poster' + (pic ? '' : ' ph') }, pic || '?'));
      var main = h('div', { class: 'lb-imp-main' }), side = h('div', { class: 'lb-imp-side' });
      if (it.state === 'queued') {
        main.appendChild(h('div', { class: 't' }, h('b', { text: it.name })));
        main.appendChild(h('div', { class: 'p', text: it.path }));
        side.appendChild(h('span', { class: 'lb-label warn', text: waitLabel(it.queue) }));
      } else if (it.state === 'skip') {
        main.appendChild(h('div', { class: 't' }, h('b', { text: it.name })));
        main.appendChild(h('div', { class: 'p', text: it.path }));
        side.appendChild(h('span', { class: 'lb-label warn', text: 'Not an artist' }));
      } else if (it.editing || it.state === 'nomatch') {
        main.appendChild(searchBox(it));
        if (it.state === 'nomatch' && !it.editing) main.appendChild(h('div', { class: 'lb-rowerr', text: it.error || 'No match found. Search for the ' + cfg.lower + '.' }));
        main.appendChild(h('div', { class: 'p', text: it.path }));
      } else if (c) {
        main.appendChild(h('div', { class: 't' },
          h('b', { text: c.title }), c.year ? h('span', { class: 'y', text: ' (' + c.year + ')' }) : null,
          h('button', { class: 'lb-ic', type: 'button', title: 'Search for another match', 'aria-label': 'Search for another match', onclick: function () { it.editing = true; paintRow(it); } }, K.icon('search')),
          tmdbLink(c), c.inLibrary ? h('span', { class: 'lb-pill', text: cfg.music ? 'in library' : 'requested or in library' }) : null,
          it.dupSame ? h('span', { class: 'lb-pill', text: 'same artist as ' + it.dupSame }) : null));
        var facts = [];
        if (c.network) facts.push(c.network);
        if (c.fromTags) facts.push('from the file tags');
        if (it.scanned) facts.push(it.quality, (it.size ? size(it.size) : '0 B') + ' · ' + it.fileCount + (it.fileCount === 1 ? ' file' : ' files') + (cfg.tv && it.seasonCount ? ' · ' + it.seasonCount + (it.seasonCount === 1 ? ' season' : ' seasons') : '') + (cfg.music && it.albumCount ? ' · ' + it.albumCount + (it.albumCount === 1 ? ' album' : ' albums') : ''));
        main.appendChild(h('div', { class: 'lb-imp-links' },
          h('button', { class: 'k-btn', type: 'button', text: 'Change match', disabled: importing, onclick: function () { it.editing = true; paintRow(it); } }),
          h('a', { class: 'lb-imp-view', href: cfg.music ? 'https://musicbrainz.org/artist/' + c.mbid : 'https://www.themoviedb.org/' + cfg.tmdb + '/' + c.tmdbId, target: '_blank', rel: 'noopener noreferrer', text: 'View on ' + (cfg.music ? 'MusicBrainz' : 'TMDB') })));
        main.appendChild(h('div', { class: 'p' }, h('span', { text: it.name }), facts.filter(Boolean).length ? h('span', { class: 'lb-imp-facts', text: ' · ' + facts.filter(Boolean).join(' · ') }) : null));
        var opts = h('div', { class: 'lb-imp-opts' }, fieldLabel('Monitor', monSelect(it.monitored, function (v) { it.monitored = v; })));
        if (profiles.length) opts.appendChild(fieldLabel('Quality Profile', profileSelect(profiles, it.profile || defProfile, function (v) { it.profile = v; })));
        if (movieImport) opts.appendChild(fieldLabel('Minimum Availability', selectOf(MIN_AVAIL, it.avail || defAvail, function (v) { it.avail = v; })));
        if (cfg.tv) {
          opts.appendChild(fieldLabel('Series Type', selectOf(SERIES_TYPES, it.seriesType, function (v) { it.seriesType = v; })));
          opts.appendChild(fieldLabel('Episode Order', selectOf([['aired', 'Aired Order']], 'aired', function () {})));
          opts.appendChild(fieldLabel('Metadata Language', selectOf(LANGS, it.language || lang, function (v) { it.language = v; })));
          opts.appendChild(fieldLabel('Season Folder', selectOf([['1', 'Yes'], ['0', 'No']], it.seasonFolder ? '1' : '0', function (v) { it.seasonFolder = v === '1'; })));
        }
        side.appendChild(opts);
      } else {
        main.appendChild(h('div', { class: 't' }, h('b', { text: it.name })));
        main.appendChild(h('div', { class: 'p', text: it.path }));
        if (it.state === 'loading') main.appendChild(h('div', { class: 'p' }, K.spinner(), ' Looking up…'));
        side.appendChild(h('span', { class: 'lb-label warn', text: 'Pending' }));
        if (it.state === 'pending') side.appendChild(h('button', { class: 'k-btn', type: 'button', text: cfg.find, disabled: importing, onclick: function () { findOne(it); } }));
      }
      if (it.error && it.state !== 'nomatch') main.appendChild(h('div', { class: 'lb-rowerr', text: it.error }));
      if (it.duplicateOf && !it.selected && it.state !== 'skip') main.appendChild(h('div', { class: 'lb-rowerr', text: 'Probably the same artist as the folder "' + it.duplicateOf + '". It is not ticked; look it up to check.' }));
      if (it.problem && it.state !== 'loading') main.appendChild(h('button', { class: 'k-btn', type: 'button', text: 'Try again', disabled: importing, onclick: function () { findOne(it); } }));
      if (cfg.music && it.problem && !it.selected && it.state !== 'loading') main.appendChild(h('button', { class: 'k-btn', type: 'button', text: 'Match later', title: 'Queue this folder; Castrarium finds the artist in the background, slowly, and retries when MusicBrainz is busy.', disabled: importing, onclick: function () { queueLater([it]); } }));
      row.appendChild(main); row.appendChild(side);
      if (it.el && it.el.parentNode) it.el.parentNode.replaceChild(row, it.el); else listEl.appendChild(row);
      it.el = row;
    }
    // Search-as-you-type for a row, like Sonarr's: results in a list below the box; picking one makes it the match.
    function searchBox(it) {
      var input = h('input', { type: 'search', class: 'lb-lookup', placeholder: 'Search for ' + cfg.lowerMany + '…', value: it.searchText || it.name, 'aria-label': 'Search for ' + cfg.lowerMany });
      var drop = h('div', { class: 'lb-drop', hidden: true });
      var seq = 0;
      function show(list) {
        drop.textContent = ''; drop.hidden = false;
        if (!list.length) { drop.appendChild(h('div', { class: 'lb-drop-none', text: 'No results.' })); return; }
        list.forEach(function (c) {
          drop.appendChild(h('div', { class: 'lb-drop-item' },
            h('button', { type: 'button', class: 'lb-drop-pick', onclick: function () { choose(c); } },
              h('span', { text: c.title }), c.year ? h('span', { class: 'y', text: ' (' + c.year + ')' }) : null,
              c.inLibrary ? h('span', { class: 'lb-pill', text: 'in library' }) : null), tmdbLink(c)));
        });
      }
      function choose(c) { it.selected = c; it.picked = true; it.editing = false; it.state = 'ready'; it.error = ''; paintRow(it); bar(); }
      function run() {
        var q = input.value.trim(); if (q.length < 2) { drop.hidden = true; return; }
        it.searchText = q; var mine = ++seq;
        A.call('GET', cfg.search + '?term=' + encodeURIComponent(q) + (cfg.music ? '' : '&language=' + encodeURIComponent(lang))).then(function (r) {
          if (mine !== seq) return;
          if (!r.ok) { toast('error', msg(r, 'The search failed.')); return; }
          it.candidates = (r.data || []).map(cfg.norm || function (x) { return x; }); show(it.candidates);
        });
      }
      var deb = K.debounce(run, 400);
      input.addEventListener('input', deb);
      input.addEventListener('keydown', function (e) {
        if (e.key === 'Enter') { e.preventDefault(); run(); }
        if (e.key === 'Escape') { drop.hidden = true; if (it.selected) { it.editing = false; paintRow(it); } }
      });
      var box = h('div', { class: 'lb-sbox' }, K.icon('search'), input, it.selected ? null : K.icon('warn', 'lb-warn'), drop);
      if (it.candidates && it.candidates.length && it.editing) setTimeout(function () { show(it.candidates); }, 0);
      setTimeout(function () { if (it.editing) input.focus(); }, 0);
      return box;
    }

    // ---- looking up ----
    function findOne(it) {
      it.state = 'loading'; it.error = ''; paintRow(it); bar();
      return A.call('GET', cfg.lookup(it.rootId) + '?name=' + encodeURIComponent(it.name) + (cfg.music ? '' : '&language=' + encodeURIComponent(lang))).then(function (r) {
        if (!r.ok) { it.state = 'pending'; it.error = msg(r, 'The lookup failed.'); paintRow(it); bar(); return; }
        var d = r.data;
        if (d.kind && d.kind !== 'artist') { it.state = 'skip'; it.selected = null; it.picked = false; it.candidates = []; it.problem = null; it.scanned = true; it.error = d.message || 'This folder is not an artist.'; paintRow(it); bar(); return; }
        it.problem = d.problem || null; it.tagged = d.tagged || null;
        var nm = cfg.norm || function (x) { return x; };
        it.candidates = (d.candidates || []).map(nm); it.quality = d.quality; it.albumCount = d.albumCount || 0; it.size = d.size; it.fileCount = d.fileCount; it.seasonCount = d.seasonCount || 0; it.scanned = true;
        it.selected = d.selected ? nm(d.selected) : null; it.picked = !!it.selected; it.state = it.selected ? 'ready' : 'nomatch';
        it.editing = false; it.error = it.problem ? it.problem.message : it.selected ? '' : (it.candidates.length ? 'No exact match. Pick one or search.' : 'No match found. Search for the ' + cfg.lower + '.');
        paintRow(it); bar();
      });
    }
    function searchAll() {
      var queue = items.filter(function (it) { return it.state === 'pending'; });
      if (!queue.length) return;
      searching = true; stopFlag = false; bar();
      var total = queue.length, next = 0, active = 0, done = 0;
      function pump() {
        while (active < 4 && next < queue.length && !stopFlag) {
          var it = queue[next++]; active++;
          findOne(it).then(function () { active--; done++; pump(); });
        }
        if (active === 0 && (next >= queue.length || stopFlag)) {
          searching = false; bar();
          toast('info', (stopFlag ? 'Stopped after ' : 'Searched ') + done + ' of ' + total + (total === 1 ? ' folder.' : ' folders.'));
        }
      }
      pump();
    }

    // ---- match later (music): queued folders and artists waiting for MusicBrainz ----
    function clock(t) { if (!t) return ''; var d = new Date(t); return isNaN(d) ? '' : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }); }
    function waitLabel(q) {
      if (!q) return 'Waiting';
      var at = clock(q.nextTryAt);
      return { matching: 'Matching…', busy: 'MusicBrainz is busy' + (at ? ', retrying at ' + at : ''), blocked: 'Blocked by MusicBrainz' + (at ? ', retrying at ' + at : ''),
        timeout: 'No answer from MusicBrainz' + (at ? ', retrying at ' + at : ''), nomatch: 'No match', notfound: 'Unknown to MusicBrainz' }[q.state] || q.state;
    }
    function laterItems() {
      return items.filter(function (it) { return it.state === 'pending' || (it.state === 'nomatch' && it.problem && !it.selected); });
    }
    function queueLater(list) {
      if (!list.length) return;
      var body = list.map(function (it) { return { path: it.path, monitor: it.monitored }; });
      A.call('POST', '/libraryimport/music/queue', body).then(function (r) {
        if (!r.ok) { toast('error', msg(r, 'Could not queue the folders.')); return; }
        var skipped = {}; (r.data.skipped || []).forEach(function (s) { skipped[s.path] = s.reason; });
        list.forEach(function (it) { if (!skipped[it.path]) { it.state = 'queued'; it.picked = false; it.error = ''; it.queue = { state: 'matching' }; } else { it.error = skipped[it.path]; } paintRow(it); });
        toast('success', r.data.queued + (r.data.queued === 1 ? ' folder' : ' folders') + ' will be matched in the background.');
        bar(); pollQueue();
      });
    }
    var waitEl = h('div', { class: 'lb-wait' });
    wrap.insertBefore(waitEl, barEl);
    var pollTimer = null;
    function paintWait(rows, busy) {
      waitEl.textContent = '';
      if (!rows.length) return;
      waitEl.appendChild(h('h2', { class: 'lb-h2', text: 'Waiting for MusicBrainz' }));
      waitEl.appendChild(h('p', { class: 'dc-sub', text: busy ? 'MusicBrainz is failing right now; Castrarium is leaving it alone for a minute.' : 'Castrarium asks MusicBrainz slowly, one request a second, and tries again when it is busy.' }));
      rows.forEach(function (m) {
        var retry = h('button', { class: 'k-btn', type: 'button', text: 'Retry', onclick: function () {
          A.call('POST', m.kind === 'folder' ? '/libraryimport/music/queue/' + m.id + '/retry' : '/library/artists/' + m.id + '/match/retry').then(function () { pollQueue(); }); } });
        var del = m.kind === 'folder' ? h('button', { class: 'k-btn', type: 'button', text: 'Remove', onclick: function () {
          A.call('DELETE', '/libraryimport/music/queue/' + m.id).then(function () { items.forEach(function (it) { if (it.path === m.path && it.state === 'queued') { it.state = 'pending'; it.queue = null; paintRow(it); } }); bar(); pollQueue(); }); } }) : null;
        waitEl.appendChild(h('div', { class: 'lb-imp-row attn' },
          h('div', { class: 'lb-imp-main' }, h('div', { class: 't' }, h('b', { text: m.name }), h('span', { class: 'y', text: m.kind === 'artist' ? ' (imported from its tags, details to come)' : '' })),
            h('div', { class: 'p', text: m.path }), m.reason ? h('div', { class: 'lb-rowerr', text: m.reason }) : null),
          h('div', { class: 'lb-imp-side' }, h('span', { class: 'lb-label warn', text: waitLabel(m) }), m.state === 'matching' ? null : retry, del)));
      });
    }
    function pollQueue() {
      if (!cfg.music) return;
      if (!wrap.isConnected) { if (pollTimer) clearInterval(pollTimer); pollTimer = null; return; }
      A.call('GET', '/libraryimport/music/queue').then(function (r) {
        if (!r.ok) return;
        var rows = r.data.results || [], byPath = {};
        rows.forEach(function (m) { byPath[m.path] = m; });
        var changed = false;
        items = items.filter(function (it) {
          if (it.state !== 'queued') return true;
          var m = byPath[it.path];
          if (!m) { changed = true; if (it.el && it.el.parentNode) it.el.parentNode.removeChild(it.el); return false; } // imported by the worker
          if (!it.queue || it.queue.state !== m.state || it.queue.nextTryAt !== m.nextTryAt) { it.queue = m; paintRow(it); }
          return true;
        });
        paintWait(rows, r.data.mbBusy); bar();
        if (changed) empty();
        var active = rows.some(function (m) { return m.state !== 'nomatch' && m.state !== 'notfound'; });
        if (active && !pollTimer) pollTimer = setInterval(pollQueue, 5000);
        if (!active && pollTimer) { clearInterval(pollTimer); pollTimer = null; }
      });
    }

    // ---- importing ----
    function doImport() {
      var sel = items.filter(function (it) { return it.picked && it.selected; });
      if (!sel.length) return;
      importing = true; bar(); items.forEach(paintRow);
      var okN = 0, failed = 0, i = 0;
      function finish() {
        importing = false;
        if (okN) toast('success', 'Imported ' + okN + (okN === 1 ? ' ' + cfg.lower + '.' : ' ' + cfg.lowerMany + '.'));
        if (failed) toast('error', failed + (failed === 1 ? ' folder was not imported; the reason is shown under it.' : ' folders were not imported; the reasons are shown under them.'));
        items.forEach(paintRow); bar(); empty(); pollQueue();
      }
      function chunk() {
        if (i >= sel.length) { finish(); return; }
        var part = sel.slice(i, i + cfg.chunk); i += cfg.chunk;
        A.call('POST', cfg.post, part.map(function (it) {
          return cfg.music ? { path: it.path, mbid: it.selected.mbid, monitor: it.monitored }
            : cfg.tv ? { path: it.path, tmdbId: it.selected.tmdbId, monitor: it.monitored, seriesType: it.seriesType, seasonFolder: it.seasonFolder, language: it.language || lang, qualityProfileId: profiles.length ? (it.profile || defProfile) : undefined }
            : { path: it.path, tmdbId: it.selected.tmdbId, monitor: it.monitored, qualityProfileId: profiles.length ? (it.profile || defProfile) : undefined, minimumAvailability: it.avail || defAvail };
        })).then(function (r) {
          if (!r.ok) { part.forEach(function (it) { it.error = msg(r, 'Import failed.'); it.picked = false; failed++; }); chunk(); return; }
          var res = Array.isArray(r.data) ? r.data : (r.data.results || []);
          part.forEach(function (it, k) {
            var x = res[k] || {};
            if (x.status === 201) { okN++; it.gone = true; if (it.el && it.el.parentNode) it.el.parentNode.removeChild(it.el); }
            else { failed++; it.error = x.error || 'Could not be imported.'; it.picked = false; }
          });
          items = items.filter(function (it) { return !it.gone; });
          chunk();
        });
      }
      chunk();
    }
    function empty() {
      if (items.length) return;
      listEl.appendChild(h('div', { class: 'lb-empty' }, K.icon('folder'), h('p', {}, rootId === 'all' ? 'Nothing left to import in these folders. ' : 'Nothing left to import in this folder. '), h('a', { href: cfg.base, text: 'Go to ' + (cfg.crumb || (cfg.tv ? 'Series' : 'Movies')) })));
      sub.textContent = '';
    }

    // One folder, or "all": every folder of this kind, listed together (each item remembers the folder it is in).
    var roots = rootId === 'all'
      ? A.call('GET', cfg.folders).then(function (r) { return r.ok ? (r.data || []).map(function (f) { return f.id; }) : null; })
      : Promise.resolve([rootId]);
    roots.then(function (ids) {
      if (!ids) return [{ ok: false, data: { error: 'Could not read the folders.' } }];
      return Promise.all(ids.map(function (id) { return A.call('GET', cfg.list(id)).then(function (r) { r.rootId = id; return r; }); }));
    }).then(function (rs) {
      var bad = rs.filter(function (r) { return !r.ok; })[0];
      if (bad) { sub.textContent = msg(bad, 'Could not read this folder.'); barEl.hidden = true; return; }
      items = [];
      rs.forEach(function (r) {
        (r.data.results || []).forEach(function (x) {
          items.push({ rootId: r.rootId, duplicateOf: x.duplicateOf || '', queue: x.queue || null, name: x.folderName, path: x.path, parsed: x.parsed, state: x.queue ? 'queued' : 'pending', candidates: [], selected: null, picked: false, monitored: cfg.music || cfg.tv ? 'all' : 'movieOnly', seriesType: 'standard', seasonFolder: true });
        });
      });
      sub.textContent = items.length ? 'Find the ' + cfg.lower + ' for each folder, tick the ones to import, then press Import. Files are only read, never changed.' : '';
      rs.forEach(function (r) { if (cfg.music && r.data.looseFiles) { sub.textContent += (sub.textContent ? ' ' : '') + r.data.looseFiles + (r.data.looseFiles === 1 ? ' audio file sits' : ' audio files sit') + ' loose in the library folder itself; they belong to no artist and are left out.'; } });
      items.forEach(paintRow); bar(); empty(); pollQueue();
    });
  }

  window.Library = {
    movie: movie, editModal: editModal, importFolders: importFolders, importScan: importScan, IMPORT_TV: IMPORT_TV, IMPORT_MUSIC: IMPORT_MUSIC,
    // pieces the Series pages use
    kit: { updateAll: updateAll, tbtn: tbtn, sep: sep, menuButton: menuButton, poster: poster, size: size, toast: toast, msg: msg, can: can, store: store, fieldLabel: fieldLabel, selectOf: selectOf, profileList: profileList, profileSelect: profileSelect, organizeSelected: organizeSelected, LANGS: LANGS, MIN_AVAIL: MIN_AVAIL, tagsOf: tagsOf, MONITOR_MODES: MONITOR_MODES, SERIES_TYPES: SERIES_TYPES }
  };
})();
