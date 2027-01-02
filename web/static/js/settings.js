// Settings > General and Settings > Media Server. Setup is forward-only (no Back button), so every choice made
// there can be changed here: the application's own settings, and the media server's address, sign-in, libraries and
// scan. The pages follow Seerr's (MIT, https://github.com/seerr-team/seerr) Settings > General, Plex, Jellyfin and
// Tautulli pages (and Settings > Users, SettingsUsers) in src/components/Settings: their fields, texts and messages, not their code. See
// THIRD_PARTY_LICENSES/seerr/NOTICE.md. Keys and tokens are only written here; the server never sends them back.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  var NAMES = { 1: 'Plex', 2: 'Jellyfin', 3: 'Emby' };
  function toast(kind, text) { UI.toast(text, kind); }
  function code(r) { return (r && r.data && (r.data.error || r.data.message)) || ''; }
  function pageShell(container, title, intro) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: title }));
    if (intro) wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: intro }));
    return wrap;
  }
  function section(wrap, title, desc) {
    wrap.appendChild(h('h2', { class: 'st-h2', text: title }));
    if (desc) wrap.appendChild(h('p', { class: 'dc-sub', text: desc }));
    var box = h('div', { class: 'fd-form' });
    wrap.appendChild(box);
    return box;
  }
  function field(type, value, extra) {
    var o = { type: type, value: value == null ? '' : String(value), spellcheck: 'false', class: 'k-input' };
    for (var k in extra) o[k] = extra[k];
    return h('input', o);
  }
  function actions(box) { var d = h('div', { class: 'fd-formacts' }); box.appendChild(d); return d; }
  function btn(text, cls, fn) { return h('button', { class: 'k-btn' + (cls ? ' ' + cls : ''), type: 'button', text: text, onclick: fn }); }
  function errBox(box) { var e = h('div', { class: 'k-error', hidden: true }); box.appendChild(e); return function (m) { e.hidden = !m; e.textContent = m || ''; }; }

  // ---------------------------------------------------------------- General
  // The lists Seerr offers: 37 display languages, TMDB's countries (with a search box) and TMDB's languages.
  function lists() {
    return Promise.all([A.call('GET', '/watchproviders/regions'), A.call('GET', '/languages'), A.call('GET', '/regions')]).catch(function () { return [{}, {}, {}]; }).then(function (x) {
      return { regions: x[0] && x[0].ok ? x[0].data : [], langs: x[1] && x[1].ok ? x[1].data : [], countries: x[2] && x[2].ok ? x[2].data : [] };
    });
  }
  // A drop-down list; a search box above it narrows the options when searchable. A saved value the list lacks is kept.
  function pickList(items, value, noneText, searchable) {
    var sel = h('select', { class: 'k-select', id: null }), box = h('div', { class: 'st-pick' });
    var seen = {}, cur = value || '';
    items.forEach(function (x) { seen[x[0]] = 1; });
    if (value && !seen[value]) items = items.concat([[value, value]]);
    function fill(q) {
      sel.textContent = '';
      if (noneText !== null) sel.appendChild(h('option', { value: '', text: noneText }));
      items.forEach(function (x) {
        if (q && x[1].toLowerCase().indexOf(q) < 0 && x[0] !== cur) return;
        sel.appendChild(h('option', { value: x[0], text: x[1] }));
      });
      sel.value = cur;
    }
    fill('');
    sel.addEventListener('change', function () { cur = sel.value; });
    if (searchable) {
      var q = h('input', { class: 'k-input', type: 'search', placeholder: 'Search', 'aria-label': 'Search the list' });
      q.addEventListener('input', function () { fill(q.value.trim().toLowerCase()); });
      box.appendChild(q);
    }
    box.appendChild(sel);
    box.select = sel;
    return box;
  }
  function general(container) {
    var wrap = pageShell(container, 'General', 'The settings of the application itself.');
    wrap.appendChild(h('div', { class: 'dc-sub' }, K.spinner()));
    Promise.all([A.call('GET', '/settings/main'), lists(), A.call('GET', '/system/update'), A.call('GET', '/system/imdb-ratings')]).then(function (both) {
      var r = both[0], L = both[1], up = both[2] && both[2].ok ? both[2].data : null, imdb = both[3] && both[3].ok ? both[3].data : null;
      wrap.removeChild(wrap.lastChild);
      if (!r.ok) { wrap.appendChild(K.alert('error', 'Could not read the settings.')); return; }
      var m = r.data, server = NAMES[m.mediaServerType] || 'Media Server';
      var box = section(wrap, 'Application');
      var title = field('text', m.applicationTitle, { maxlength: 60 });
      var url = field('text', m.applicationUrl, { placeholder: 'https://castrarium.example.com' });
      var regionItems = L.regions.map(function (x) { return [x.iso_3166_1, x.english_name]; });
      var locale = pickList(window.Profile.LOCALES, m.locale || 'en', null, false);
      var region = pickList(L.countries.map(function (x) { return [x.iso_3166_1, x.english_name]; }), m.discoverRegion, 'Default (US)', true);
      var stream = pickList(regionItems, m.streamingRegion, 'Default (US)', true);
      var lang = pickList(L.langs.map(function (x) { return [x.iso_639_1, x.english_name]; }), m.originalLanguage === 'all' ? '' : m.originalLanguage, 'Default (All Languages)', false);
      box.appendChild(K.row('Application Title', title));
      box.appendChild(K.row('Application URL', h('div', {}, url, h('div', { class: 'dc-sub', text: 'Set this if Castrarium is reached through a reverse proxy; it is used in links in emails.' }))));
      box.appendChild(K.row('Display Language', h('div', {}, locale, h('div', { class: 'dc-sub', text: 'TMDB language for users who have not chosen their own.' }))));
      box.appendChild(K.row('Discover Region', h('div', {}, region, h('div', { class: 'dc-sub', text: 'Filter content by regional availability' }))));
      box.appendChild(K.row('Streaming Region', h('div', {}, stream, h('div', { class: 'dc-sub', text: 'Where streaming services are shown' }))));
      box.appendChild(K.row('Discover Language', h('div', {}, lang, h('div', { class: 'dc-sub', text: 'Filter content by original language' }))));
      var gdq = m.defaultQuotas || { movie: { limit: 0, days: 7 }, tv: { limit: 0, days: 7 } };
      var gmq = K.quotaSelector('movie', gdq.movie.limit, gdq.movie.days), gtq = K.quotaSelector('tv', gdq.tv.limit, gdq.tv.days);
      box.appendChild(K.row('Global Movie Request Limit', gmq.el));
      box.appendChild(K.row('Global Series Request Limit', gtq.el));
      var btags = []; var btagsBox = h('div', {});
      var blimit = field('number', String(m.blocklistedTagsLimit || 50), {});
      box.appendChild(K.row('Blocklisted Tags', h('div', {}, btagsBox, h('div', { class: 'dc-sub', text: 'Movies and series filed under these keywords are blocklisted, and new ones are added while the job runs. Titles you blocklisted by hand are not touched.' }))));
      box.appendChild(K.row('Limit Content Blocklisted per Tag', h('div', {}, blimit, h('div', { class: 'dc-sub', text: 'How many pages of each TMDB listing are read per tag. Higher blocklists more but takes longer.' }))));
      (function () {
        var D = window.Discover && window.Discover.kit; if (!D) return;
        D.resolveNames('keyword', m.blocklistedTags).then(function (sel) {
          btags = sel;
          btagsBox.appendChild(D.tagSelect({ placeholder: 'Search keywords…', multi: true, needsText: true, selected: sel,
            load: function (t) { return t ? D.get('/search/keyword?query=' + D.enc(t)) : Promise.resolve([]); },
            onChange: function (l) { btags = l; } }));
        });
      })();
      var hideA = h('input', { type: 'checkbox', checked: !!m.hideAvailable }), hideB = h('input', { type: 'checkbox', checked: !!m.hideBlocklisted }), hideR = h('input', { type: 'checkbox', checked: !!m.hideRequested });
      box.appendChild(K.row('Hide Available Media', h('div', {}, hideA, h('div', { class: 'dc-sub', text: 'Titles already in the library are left out of the Discover lists.' }))));
      box.appendChild(K.row('Hide Blocklisted Items', h('div', {}, hideB, h('div', { class: 'dc-sub', text: 'Blocklisted titles are left out of the Discover lists (for users who manage the blocklist).' }))));
      box.appendChild(K.row('Hide Requested Media', h('div', {}, hideR, h('div', { class: 'dc-sub', text: 'Titles with a pending or approved request are left out of the Discover lists.' }))));
      var cacheImg = h('input', { type: 'checkbox', checked: !!m.cacheImages });
      box.appendChild(K.row('Enable Image Caching', h('div', {}, cacheImg, h('div', { class: 'dc-sub', text: 'Cache and serve images from Castrarium\u2019s own disk (up to 1 GB, kept a week). Images always come through Castrarium, never straight from TMDB.' }))));
      var partial = h('input', { type: 'checkbox', checked: m.partialRequestsEnabled !== false });
      var special = h('input', { type: 'checkbox', checked: !!m.enableSpecialEpisodes });
      var yt = field('text', m.youtubeUrl, { placeholder: 'https://www.youtube.com/watch?v=' });
      var ytRow = K.row('YouTube URL', h('div', {}, yt, h('div', { class: 'dc-sub', text: 'Base URL for YouTube videos if a self-hosted YouTube instance is used.' })));
      box.appendChild(K.row('Allow Partial Series Requests', h('div', {}, partial, h('div', { class: 'dc-sub', text: 'When off, a series can only be requested as a whole.' }))));
      box.appendChild(K.row('Allow Special Episodes Requests', h('div', {}, special, h('div', { class: 'dc-sub', text: 'Lets season 0 (specials) be requested.' }))));
      box.appendChild(ytRow);
      var imdbCb = null;
      if (imdb) {
        imdbCb = h('input', { type: 'checkbox', checked: !!imdb.setting, disabled: !!imdb.forcedOff });
        var when = imdb.importedAt ? 'Last updated ' + window.UIFormat.dateTime(imdb.importedAt) + ' (' + new Intl.NumberFormat('en').format(imdb.rows) + ' titles).' : 'Not downloaded yet.';
        box.appendChild(K.row('IMDb Ratings', h('div', {}, imdbCb, h('div', { class: 'dc-sub', text: 'Download IMDb\u2019s public ratings file once a day (about 7 MB) and show the IMDb rating on movies from it. ' + (imdb.forcedOff ? 'Turned off with CASTRARIUM_IMDB_RATINGS=off, which wins over this switch. ' : '') + when + (imdb.error ? ' Last error: ' + imdb.error : '') }), h('div', { class: 'dc-sub', text: imdb.attribution }))));
      }
      var verCb = null;
      if (up) {
        verCb = h('input', { type: 'checkbox', checked: !!up.setting, disabled: !!up.forcedOff });
        box.appendChild(K.row('Version Check', h('div', {}, verCb, h('div', { class: 'dc-sub', text: up.forcedOff ? 'Automatically check for new versions on GitHub. Turned off with CASTRARIUM_UPDATE_CHECK=false, which wins over this switch.' : 'Automatically check for new versions on GitHub.' }))));
      }
      var err = errBox(box), acts = actions(box);
      var save = btn('Save Changes', 'primary', function () {
        save.disabled = true; err('');
        A.call('POST', '/settings/main', {
          applicationTitle: title.value, applicationUrl: url.value.trim(),
          locale: locale.select.value, discoverRegion: region.select.value, streamingRegion: stream.select.value,
          originalLanguage: lang.select.value, defaultQuotas: { movie: { limit: gmq.get().limit, days: gmq.get().days }, tv: { limit: gtq.get().limit, days: gtq.get().days } }, blocklistedTags: btags.map(function (k) { return k.id; }).join(','), blocklistedTagsLimit: parseInt(blimit.value, 10) || 50, cacheImages: cacheImg.checked, hideAvailable: hideA.checked, hideBlocklisted: hideB.checked, hideRequested: hideR.checked, partialRequestsEnabled: partial.checked, enableSpecialEpisodes: special.checked, youtubeUrl: yt.value.trim()
        }).then(function (r) {
          save.disabled = false;
          if (!r.ok) { err(code(r) === 'INVALID_URL' ? 'You must provide a valid URL' : (code(r) || 'Could not save.')); return; }
          var pub = window.App.pub; pub.hideAvailable = hideA.checked; pub.hideBlocklisted = hideB.checked; pub.hideRequested = hideR.checked; pub.partialRequestsEnabled = partial.checked; pub.enableSpecialEpisodes = special.checked; pub.youtubeUrl = r.data.youtubeUrl || '';
          if (imdbCb && !imdb.forcedOff && imdbCb.checked !== !!imdb.setting) A.call('PUT', '/system/imdb-ratings', { enabled: imdbCb.checked }).then(function (x) { if (x.ok) imdb.setting = imdbCb.checked; });
          if (verCb && !up.forcedOff && verCb.checked !== !!up.setting) A.call('PUT', '/system/update', { enabled: verCb.checked }).then(function (x) { if (x.ok) up.setting = verCb.checked; });
          window.App.pub.applicationTitle = title.value.trim() || 'Castrarium'; K.setTitle(); // the tab follows the new name at once
          toast('success', 'General settings saved successfully!');
        });
      });
      acts.appendChild(save);

      var kb = section(wrap, 'API Key', 'Other programs use this key to talk to Castrarium. It is shown once, when it is created.');
      var status = h('div', { class: 'dc-sub', text: m.apiKeySet ? 'An API key is set.' : 'There is no API key.' });
      var shown = h('div', { class: 'st-key', hidden: true });
      var kerr = errBox(kb), armed = false;
      var regen = btn(m.apiKeySet ? 'Generate a New Key' : 'Generate a Key', 'warning', function () {
        if (m.apiKeySet && !armed) {
          armed = true; regen.textContent = 'Click again: the current key stops working';
          setTimeout(function () { armed = false; regen.textContent = 'Generate a New Key'; }, 5000);
          return;
        }
        armed = false; regen.disabled = true; kerr('');
        A.call('POST', '/settings/main/regenerate').then(function (r2) {
          regen.disabled = false;
          if (!r2.ok) { kerr(code(r2) || 'Could not create a key.'); return; }
          m.apiKeySet = true; regen.textContent = 'Generate a New Key';
          status.textContent = 'An API key is set. This is the only time it is shown:';
          shown.hidden = false; shown.textContent = '';
          var c = h('code', { text: r2.data.apiKey });
          shown.appendChild(c);
          shown.appendChild(btn('Copy', '', function () { if (navigator.clipboard) navigator.clipboard.writeText(r2.data.apiKey).then(function () { toast('success', 'Copied.'); }); }));
        });
      });
      kb.appendChild(K.row('API Key', h('div', {}, status, shown)));
      kb.appendChild(regen);
    });
  }

  // ---------------------------------------------------------------- Users
  // Seerr's Settings > Users: who can sign in, what new users may do, and the global request limits.
  function users(container) {
    var wrap = pageShell(container, 'Users', 'Who can sign in, what new users may do, and how many requests they may make.');
    wrap.appendChild(h('div', { class: 'dc-sub' }, K.spinner()));
    A.call('GET', '/settings/main').then(function (r) {
      wrap.removeChild(wrap.lastChild);
      if (!r.ok) { wrap.appendChild(K.alert('error', 'Could not read the settings.')); return; }
      var m = r.data, server = NAMES[m.mediaServerType] || 'Media Server', box = section(wrap, 'Users');
      var local = h('input', { type: 'checkbox', checked: !!m.localLogin });
      var ms = h('input', { type: 'checkbox', checked: !!m.mediaServerLogin });
      var newms = h('input', { type: 'checkbox', checked: !!m.newMediaServerLogin });
      box.appendChild(K.row('Enable Local Sign-In', h('div', {}, local, h('div', { class: 'dc-sub', text: 'Allow users to sign in with an email address and password.' }))));
      if (m.mediaServerType !== 4) {
        box.appendChild(K.row('Enable ' + server + ' Sign-In', h('div', {}, ms, h('div', { class: 'dc-sub', text: 'Allow users to sign in with their ' + server + ' account.' }))));
        box.appendChild(K.row('Enable New ' + server + ' Sign-In', h('div', {}, newms, h('div', { class: 'dc-sub', text: 'Allow ' + server + ' users who have not been imported to sign in.' }))));
      }
      var dq = m.defaultQuotas || { movie: { limit: 0, days: 7 }, tv: { limit: 0, days: 7 } };
      var mq = K.quotaSelector('movie', dq.movie.limit, dq.movie.days), tq = K.quotaSelector('tv', dq.tv.limit, dq.tv.days);
      box.appendChild(K.row('Global Movie Request Limit', mq.el));
      box.appendChild(K.row('Global Series Request Limit', tq.el));
      var perms = PermEdit.render({ value: m.defaultPermissions, acting: window.App.me, target: null, serverName: server });
      box.appendChild(K.row('Default Permissions', h('div', {}, h('div', { class: 'dc-sub', text: 'What users created by an import or a first sign-in may do. New users are never administrators.' }), perms.el)));
      var err = errBox(box), acts = actions(box);
      var save = btn('Save Changes', 'primary', function () {
        save.disabled = true; err('');
        A.call('POST', '/settings/main', {
          localLogin: local.checked, mediaServerLogin: ms.checked, newMediaServerLogin: newms.checked, defaultPermissions: perms.get(),
          defaultQuotas: { movie: { limit: mq.get().limit, days: mq.get().days }, tv: { limit: tq.get().limit, days: tq.get().days } }
        }).then(function (r2) {
          save.disabled = false;
          if (!r2.ok) { err(code(r2) || 'Could not save.'); return; }
          toast('success', 'User settings saved successfully!');
        });
      });
      acts.appendChild(save);
    });
  }

  // ---------------------------------------------------------------- Media Server
  function mediaServer(container) {
    var wrap = pageShell(container, 'Media Server', 'Where Castrarium finds your libraries and who may sign in. What you chose in setup can be changed here.');
    wrap.appendChild(h('div', { class: 'dc-sub' }, K.spinner()));
    A.call('GET', '/settings/main').then(function (r) {
      wrap.removeChild(wrap.lastChild);
      if (!r.ok) { wrap.appendChild(K.alert('error', 'Could not read the settings.')); return; }
      var type = r.data.mediaServerType;
      if (!NAMES[type]) { wrap.appendChild(K.alert('info', 'No media server is configured.')); return; }
      var head = h('div', { class: 'dc-sub' }, 'Media server type: ', h('strong', { text: NAMES[type] }));
      wrap.appendChild(head);
      if (type === 1) plexSettings(wrap); else jellyfinSettings(wrap, type);
    });
  }

  function portOK(v) { return /^\d+$/.test(v) && +v >= 1 && +v <= 65535; }
  function baseErr(v) { return v && v.charAt(0) !== '/' ? 'URL base must have a leading slash' : v && v.slice(-1) === '/' ? 'URL base must not end in a trailing slash' : ''; }
  function urlErr(v) { return v && !/^https?:\/\/[^\s/]+/.test(v) ? 'You must provide a valid URL' : ''; }

  // Libraries, Sync Libraries and the manual scan: the same calls setup step 3 makes.
  function libraries(wrap, base, name, libs) {
    var box = section(wrap, name + ' Libraries', 'Turn on the libraries Castrarium should use. Press Sync Libraries if a library you added on the server is not listed.');
    var list = h('div', { class: 'st-libs' });
    box.appendChild(list);
    function paint() {
      list.textContent = '';
      if (!libs.length) list.appendChild(h('div', { class: 'dc-sub', text: 'There are no libraries. Press Sync Libraries.' }));
      libs.forEach(function (l) {
        var cb = h('input', { type: 'checkbox', checked: !!l.enabled });
        cb.addEventListener('change', function () {
          cb.disabled = true;
          A.call('PUT', base + '/library/' + encodeURIComponent(l.id), { enabled: cb.checked }).then(function (r) {
            cb.disabled = false;
            if (!r.ok) { cb.checked = !cb.checked; toast('error', 'Failed to update library.'); return; }
            l.enabled = cb.checked;
          });
        });
        list.appendChild(h('label', { class: 'st-lib' }, cb, h('span', { text: l.name }), h('span', { class: 'dc-sub', text: l.type === 'movie' ? 'Movies' : 'Series' })));
      });
    }
    paint();
    var acts = actions(box);
    var sync = btn('Sync Libraries', '', function () { doSync(); });
    acts.appendChild(sync);
    function doSync() {
      sync.disabled = true; sync.textContent = 'Syncing…';
      return A.call('POST', base + '/library/sync').then(function (r) {
        sync.disabled = false; sync.textContent = 'Sync Libraries';
        if (r.ok) { libs = r.data; paint(); return; }
        toast('error', code(r) === 'CONNECTION_ERROR' ? 'Unable to connect to ' + name + ' server.' : 'Something went wrong while syncing libraries.');
      });
    }

    var sb = section(wrap, 'Manual Library Scan', 'Normally this runs by itself. Start it when you want new titles found now.');
    var line = h('div', { class: 'dc-sub', text: 'Not running' });
    var bar = h('div', { class: 'st-bar' }, h('div', {}));
    var badges = h('div', { class: 'st-badges' });
    sb.appendChild(line); sb.appendChild(bar); sb.appendChild(badges);
    var sacts = actions(sb), start = btn('Start Scan', 'primary', function () { control({ start: true }); }), stop = btn('Cancel Scan', 'danger', function () { control({ cancel: true }); });
    sacts.appendChild(start); sacts.appendChild(stop); stop.hidden = true;
    var timer = null;
    function paintScan(s) {
      var running = !!s.running;
      line.textContent = running ? s.progress + ' of ' + s.total : 'Not running';
      bar.firstChild.style.width = running && s.total ? Math.round(s.progress / s.total * 100) + '%' : '0';
      badges.textContent = '';
      if (running && s.currentLibrary) badges.appendChild(h('span', { class: 'k-badge default', text: 'Current Library: ' + s.currentLibrary.name }));
      start.hidden = running; stop.hidden = !running;
      return running;
    }
    function poll() {
      if (timer) return;
      timer = setInterval(function () {
        if (!document.body.contains(line)) { clearInterval(timer); timer = null; return; }
        A.call('GET', base + '/sync').then(function (r) { if (r.ok && !paintScan(r.data)) { clearInterval(timer); timer = null; } });
      }, 1000);
    }
    function control(body) {
      A.call('POST', base + '/sync', body).then(function (r) { if (r.ok) { if (paintScan(r.data)) poll(); } else toast('error', 'Something went wrong.'); });
    }
    A.call('GET', base + '/sync').then(function (r) { if (r.ok && paintScan(r.data)) poll(); });
    return { sync: doSync };
  }

  function plexSettings(wrap) {
    A.call('GET', '/settings/plex').then(function (r) {
      if (!r.ok) { wrap.appendChild(K.alert('error', 'Could not read the Plex settings.')); return; }
      var p = r.data;
      var box = section(wrap, 'Plex Settings', 'The address Castrarium uses to reach your Plex server.');
      var host = field('text', p.ip, { placeholder: 'Hostname or IP address' });
      var port = field('text', p.port || 32400, { class: 'k-input st-port' });
      var ssl = h('input', { type: 'checkbox', checked: !!p.useSsl });
      var web = field('text', p.webAppUrl, { placeholder: 'https://app.plex.tv/desktop' });
      var preset = h('select', { class: 'k-input' }, h('option', { value: 'manual', text: 'Manual configuration' }));
      var presets = [];
      var load = btn('Retrieve Servers from Plex', '', function () {
        load.disabled = true;
        A.call('GET', '/settings/plex/devices/servers').then(function (r2) {
          load.disabled = false;
          if (!r2.ok) { toast('error', 'Failed to retrieve Plex server list.'); return; }
          presets = [];
          (r2.data || []).forEach(function (dev) { (dev.connection || []).forEach(function (c) { if (c.status === 200) presets.push({ name: dev.name, ssl: c.protocol === 'https', address: c.address, port: c.port, local: !!c.local }); }); });
          presets.sort(function (a, b) { return (b.ssl - a.ssl); });
          preset.textContent = '';
          preset.appendChild(h('option', { value: 'manual', text: 'Manual configuration' }));
          presets.forEach(function (x, i) { preset.appendChild(h('option', { value: String(i), text: x.name + ' (' + x.address + ') [' + (x.local ? 'local' : 'remote') + ']' + (x.ssl ? ' [secure]' : '') })); });
          toast('success', 'Plex server list retrieved successfully!');
        });
      });
      preset.addEventListener('change', function () {
        var x = presets[Number(preset.value)];
        if (x) { host.value = x.address; port.value = x.port; ssl.checked = x.ssl; }
      });
      box.appendChild(K.row('Server', h('div', {}, preset, load)));
      var hostRow = K.row('Hostname or IP Address', host), portRow = K.row('Port', port), webRow = K.row('Web App URL', h('div', {}, web, h('div', { class: 'dc-sub', text: 'Optional. Where "Play on Plex" links open. Leave empty for Plex’s own web app.' })));
      box.appendChild(hostRow); box.appendChild(portRow);
      box.appendChild(K.row('Use SSL', ssl)); box.appendChild(webRow);
      var err = errBox(box), acts = actions(box), libsApi = null;
      var save = btn('Save Changes', 'primary', function () {
        hostRow.setError(host.value.trim() ? '' : 'You must provide a valid hostname or IP address');
        portRow.setError(portOK(port.value.trim()) ? '' : 'You must provide a valid port number');
        webRow.setError(urlErr(web.value.trim()));
        if (!host.value.trim() || !portOK(port.value.trim()) || urlErr(web.value.trim())) return;
        save.disabled = true; err('');
        A.call('POST', '/settings/plex', { ip: host.value.trim(), port: +port.value, useSsl: ssl.checked, webAppUrl: web.value.trim() }).then(function (r2) {
          save.disabled = false;
          if (!r2.ok) {
            var c = code(r2);
            err(c === 'NOT_OWNED' ? 'Your Plex account does not own this server.' : c === 'INVALID_URL' ? 'You must provide a valid address.' : c === 'the owner has no Plex account linked' ? 'Sign in with Plex again first (below).' : 'Failed to connect to Plex.');
            return;
          }
          toast('success', 'Plex connection established successfully!');
          if (libsApi) libsApi.sync();
        });
      });
      acts.appendChild(save);

      var sb = section(wrap, 'Plex Sign-In', 'Castrarium uses the Plex account of the owner to read the server. If that sign-in has expired or the account changed, sign in again with the owner’s Plex account.');
      var sacts = actions(sb);
      var again = btn('Sign In with Plex Again', '', function () {
        again.disabled = true;
        var run = A.plexLogin();
        run.promise.then(function (r2) {
          again.disabled = false;
          if (r2.ok) { toast('success', 'Plex sign-in renewed.'); setTimeout(function () { location.reload(); }, 800); return; }
          if (r2.data && r2.data.error === 'POPUP_BLOCKED') toast('error', 'Unable to open the Plex login window. Please allow popups for this site and try again.');
          else if (!r2.data || r2.data.error !== 'CANCELLED') toast('error', 'Plex sign-in failed.');
        });
      });
      sacts.appendChild(again);
      libsApi = libraries(wrap, '/settings/plex', 'Plex', p.libraries || []);
      tautulli(wrap);
    });
  }

  function tautulli(wrap) {
    A.call('GET', '/settings/tautulli').then(function (r) {
      if (!r.ok) return;
      var t = r.data;
      var box = section(wrap, 'Tautulli', 'Optional. Tautulli gives Castrarium Plex watch statistics.');
      var host = field('text', t.hostname, { placeholder: 'Hostname or IP address' });
      var port = field('text', t.port || 8181, { class: 'k-input st-port' });
      var ssl = h('input', { type: 'checkbox', checked: !!t.useSsl });
      var base = field('text', t.urlBase, { placeholder: '/tautulli' });
      var ext = field('text', t.externalUrl, { placeholder: 'https://tautulli.example.com' });
      var key = K.secret({ name: 'tautulli-key' });
      key.input.placeholder = t.apiKeySet ? 'Leave empty to keep the current key' : 'API key';
      var rows = { host: K.row('Hostname or IP Address', host), port: K.row('Port', port), base: K.row('URL Base', base), ext: K.row('External URL', ext), key: K.row('API Key', key.el) };
      box.appendChild(rows.host); box.appendChild(rows.port); box.appendChild(K.row('Use SSL', ssl));
      box.appendChild(rows.base); box.appendChild(rows.ext); box.appendChild(rows.key);
      var err = errBox(box), acts = actions(box);
      var save = btn('Save Changes', 'primary', function () {
        var bad = false;
        function chk(row, m) { row.setError(m); if (m) bad = true; }
        chk(rows.host, host.value.trim() ? '' : 'You must provide a valid hostname or IP address');
        chk(rows.port, portOK(port.value.trim()) ? '' : 'You must provide a valid port number');
        chk(rows.base, baseErr(base.value.trim()));
        chk(rows.ext, urlErr(ext.value.trim()));
        chk(rows.key, !t.apiKeySet && !key.input.value.trim() ? 'You must provide an API key' : '');
        if (bad) return;
        save.disabled = true; err('');
        A.call('POST', '/settings/tautulli', { hostname: host.value.trim(), port: +port.value, useSsl: ssl.checked, urlBase: base.value.trim(), externalUrl: ext.value.trim(), apiKey: key.input.value.trim() }).then(function (r2) {
          save.disabled = false;
          if (!r2.ok) { var c = code(r2); err(c === 'INVALID_AUTH_TOKEN' ? 'The API key was not accepted by Tautulli.' : c === 'CONNECTION_ERROR' ? 'Unable to connect to Tautulli.' : 'Could not save the Tautulli settings.'); return; }
          t.apiKeySet = true; key.input.value = ''; key.input.placeholder = 'Leave empty to keep the current key';
          toast('success', 'Tautulli settings saved successfully!');
        });
      });
      acts.appendChild(save);
      acts.appendChild(btn('Remove', '', function () {
        A.call('DELETE', '/settings/tautulli').then(function (r2) {
          if (!r2.ok) { toast('error', 'Could not remove the Tautulli settings.'); return; }
          t.apiKeySet = false; host.value = ''; base.value = ''; ext.value = ''; port.value = 8181; ssl.checked = false; key.input.value = ''; key.input.placeholder = 'API key';
          toast('success', 'Tautulli settings removed.');
        });
      }));
    });
  }

  function jellyfinSettings(wrap, type) {
    var name = NAMES[type];
    A.call('GET', '/settings/jellyfin').then(function (r) {
      if (!r.ok) { wrap.appendChild(K.alert('error', 'Could not read the ' + name + ' settings.')); return; }
      var j = r.data;
      var box = section(wrap, name + ' Settings', 'The address Castrarium uses to reach your ' + name + ' server.');
      var host = field('text', j.hostname, { placeholder: name + ' URL' });
      var port = field('text', j.port || 8096, { class: 'k-input st-port' });
      var ssl = h('input', { type: 'checkbox', checked: !!j.useSsl });
      var base = field('text', j.urlBase, { placeholder: '/' + name.toLowerCase() });
      var ext = field('text', j.externalUrl, { placeholder: 'https://' + name.toLowerCase() + '.example.com' });
      var forgot = field('text', j.forgotPasswordUrl, { placeholder: 'https://' + name.toLowerCase() + '.example.com/web/#/forgotpassword' });
      var key = K.secret({ name: 'jellyfin-key' });
      key.input.placeholder = j.apiKeySet ? 'Leave empty to keep the current key' : 'API key';
      var rows = { host: K.row(name + ' URL', host), port: K.row('Port', port), base: K.row('URL Base', h('div', {}, base, h('div', { class: 'dc-sub', text: 'If you set a Base URL in ' + name + ' (Dashboard > Networking), enter it here. Leave empty otherwise.' }))),
        ext: K.row('External URL', h('div', {}, ext, h('div', { class: 'dc-sub', text: 'The address people use from outside your network, for links to ' + name + '.' }))),
        forgot: K.row('Forgot Password URL', h('div', {}, forgot, h('div', { class: 'dc-sub', text: 'Where the sign-in page sends someone who forgot their ' + name + ' password.' }))),
        key: K.row('API Key', h('div', {}, key.el, h('div', { class: 'dc-sub', text: 'Replaces the key Castrarium uses. It is checked against the server before it is kept, and never shown again.' }))) };
      ['host', 'port'].forEach(function (k) { box.appendChild(rows[k]); });
      box.appendChild(K.row('Use SSL', ssl));
      ['base', 'ext', 'forgot', 'key'].forEach(function (k) { box.appendChild(rows[k]); });
      var err = errBox(box), acts = actions(box), libsApi = null;
      var save = btn('Save Changes', 'primary', function () {
        var bad = false;
        function chk(row, m) { row.setError(m); if (m) bad = true; }
        chk(rows.host, host.value.trim() ? '' : name + ' URL required');
        chk(rows.port, portOK(port.value.trim()) ? '' : 'You must provide a valid port number');
        chk(rows.base, baseErr(base.value.trim()));
        chk(rows.ext, urlErr(ext.value.trim()));
        chk(rows.forgot, urlErr(forgot.value.trim()));
        if (bad) return;
        save.disabled = true; err('');
        A.call('POST', '/settings/jellyfin', { hostname: host.value.trim(), port: +port.value, useSsl: ssl.checked, urlBase: base.value.trim(), serverType: type,
          externalUrl: ext.value.trim(), forgotPasswordUrl: forgot.value.trim(), apiKey: key.input.value.trim() }).then(function (r2) {
          save.disabled = false;
          if (!r2.ok) {
            var c = code(r2);
            err(c === 'SERVER_MISMATCH' ? 'That address answers as a different ' + name + ' server than the one Castrarium was set up with.' :
              c === 'INVALID_AUTH_TOKEN' || c === 'INVALID_AUTH_TOKEN ' ? 'The API key was not accepted by ' + name + '.' :
              c === 'INVALID_URL' && !host.value.trim() ? name + ' URL required' : c === 'INVALID_URL' || c === 'CONNECTION_ERROR' ? 'Unable to connect to ' + name + ' server.' :
              'Something went wrong while saving ' + name + ' settings.');
            return;
          }
          key.input.value = ''; key.input.placeholder = 'Leave empty to keep the current key';
          toast('success', name + ' settings saved successfully!');
          if (libsApi) libsApi.sync();
        });
      });
      acts.appendChild(save);

      var sb = section(wrap, name + ' Sign-In', 'Castrarium reads your server with an API key that it created when you signed in during setup. If that key no longer works, sign in again as a ' + name + ' administrator and a new key is created.');
      var user = field('text', '', { placeholder: 'Administrator username', autocomplete: 'off' });
      var pass = K.secret({ name: 'jellyfin-admin-pass', autocomplete: 'off' });
      var urow = K.row('Username', user), prow = K.row('Password', pass.el);
      sb.appendChild(urow); sb.appendChild(prow);
      var serr = errBox(sb), sacts = actions(sb);
      var again = btn('Sign In Again', '', function () {
        urow.setError(user.value.trim() ? '' : 'Username required');
        if (!user.value.trim()) return;
        again.disabled = true; serr('');
        A.call('POST', '/settings/jellyfin/signin', { username: user.value.trim(), password: pass.input.value }).then(function (r2) {
          again.disabled = false; pass.input.value = '';
          if (!r2.ok) {
            var c = code(r2);
            serr(c === 'INVALID_CREDENTIALS' ? 'The username or password is incorrect.' : c === 'NOT_ADMIN' ? 'You must use an admin account to sign in.' : c === 'SERVER_MISMATCH' ? 'That is a different server than the one Castrarium was set up with.' :
              c === 'CONNECTION_ERROR' || c === 'INVALID_URL' ? 'Unable to connect to ' + name + ' server.' : 'Something went wrong while trying to sign in.');
            return;
          }
          j.apiKeySet = true; toast('success', name + ' sign-in renewed.');
          if (libsApi) libsApi.sync();
        });
      });
      sacts.appendChild(again);
      libsApi = libraries(wrap, '/settings/jellyfin', name, j.libraries || []);
    });
  }


  // ---------------------------------------------------------------- Email
  // Seerr's Settings > Notifications > Email: the mail server and the sender. The password is only written, never shown.
  function email(container) {
    var wrap = pageShell(container, 'Email', 'The mail server Castrarium sends its e-mails through: password resets and new accounts.');
    wrap.appendChild(h('div', { class: 'dc-sub' }, K.spinner()));
    A.call('GET', '/settings/notifications/email').then(function (r) {
      wrap.removeChild(wrap.lastChild);
      if (!r.ok) { wrap.appendChild(K.alert('error', 'Could not read the e-mail settings.')); return; }
      var c = r.data, box = section(wrap, 'Email');
      var on = h('input', { type: 'checkbox', checked: !!c.enabled });
      var fromName = field('text', c.fromName, { placeholder: 'Castrarium' });
      var from = field('text', c.fromAddress, { placeholder: 'castrarium@example.com' });
      var host = field('text', c.host, { placeholder: 'smtp.example.com' });
      var port = field('text', c.port || 587, { class: 'k-input st-port' });
      var enc = h('select', { class: 'k-select' }, [['starttls', 'Use STARTTLS (usually port 587)'], ['tls', 'Use TLS from the start (usually port 465)'], ['none', 'No encryption (port 25; no sign-in allowed)']].map(function (o) { return h('option', { value: o[0], text: o[1] }); }));
      enc.value = c.encryption || 'starttls';
      var self = h('input', { type: 'checkbox', checked: !!c.allowSelfSigned });
      var user = field('text', c.user, { autocomplete: 'off' });
      var pass = K.secret({ name: 'smtp-password' });
      pass.input.placeholder = c.passwordSet ? 'Leave empty to keep the current password' : '';
      var rows = { from: K.row('Sender Address', from, { required: true }), host: K.row('SMTP Host', host, { required: true }), port: K.row('SMTP Port', port, { required: true }) };
      box.appendChild(K.row('Enable Notifications', h('div', {}, on, h('div', { class: 'dc-sub', text: 'Switch on to send e-mails. Until then the Forgot Password page stays hidden.' }))));
      box.appendChild(K.row('Sender Name', fromName)); box.appendChild(rows.from); box.appendChild(rows.host); box.appendChild(rows.port);
      box.appendChild(K.row('Encryption Method', enc));
      box.appendChild(K.row('Allow Self-Signed Certificates', h('div', {}, self, h('div', { class: 'dc-sub', text: 'Only for a mail server with its own certificate.' }))));
      box.appendChild(K.row('SMTP Username', user)); box.appendChild(K.row('SMTP Password', pass.el));
      var err = errBox(box), acts = actions(box);
      function save(done) {
        var bad = false;
        function chk(row, m) { row.setError(m); if (m) bad = true; }
        chk(rows.from, on.checked && !from.value.trim() ? 'You must provide a valid sender address' : (from.value.trim() && !/^[^\s@]+@[^\s@]+$/.test(from.value.trim()) ? 'You must provide a valid sender address' : ''));
        chk(rows.host, on.checked && !host.value.trim() ? 'You must provide a valid hostname or IP address' : '');
        chk(rows.port, portOK(port.value.trim()) ? '' : 'You must provide a valid port number');
        if (bad) return;
        err('');
        A.call('POST', '/settings/notifications/email', { enabled: on.checked, fromName: fromName.value.trim(), fromAddress: from.value.trim(), host: host.value.trim(), port: +port.value,
          encryption: enc.value, allowSelfSigned: self.checked, user: user.value.trim(), password: pass.input.value }).then(function (r2) {
          if (!r2.ok) {
            var e = code(r2);
            err(e === 'INVALID_EMAIL' ? 'The sender address is not valid.' : e === 'INVALID_HOST' ? 'The host is not valid.' : e === 'MISSING_FIELDS' ? 'A host and a sender address are needed to switch e-mail on.' : 'Could not save the e-mail settings.');
            return;
          }
          c.passwordSet = !!r2.data.passwordSet; pass.input.value = '';
          pass.input.placeholder = c.passwordSet ? 'Leave empty to keep the current password' : '';
          done();
        });
      }
      var saveBtn = btn('Save Changes', 'primary', function () {
        saveBtn.disabled = true;
        save(function () { saveBtn.disabled = false; toast('success', 'Email notification settings saved successfully!'); });
        setTimeout(function () { saveBtn.disabled = false; }, 4000);
      });
      var test = btn('Send Test Notification', '', function () {
        test.disabled = true;
        save(function () {
          A.call('POST', '/settings/notifications/email/test').then(function (r3) {
            test.disabled = false;
            if (r3.ok) toast('success', 'Test notification sent to your address.');
            else err((r3.data && r3.data.error) || 'The test e-mail could not be sent.');
          });
        });
        setTimeout(function () { test.disabled = false; }, 35000);
      });
      acts.appendChild(test); acts.appendChild(saveBtn);
    });
  }
  // ---------------------------------------------------------------- Network
  // Seerr's Settings > Network: proxy support, CSRF protection, IPv4 first, DNS cache, API request timeout and the outgoing proxy.
  function network(container) {
    var wrap = pageShell(container, 'Network', 'Configure network settings for your Castrarium instance.');
    wrap.appendChild(h('div', { class: 'dc-sub', text: 'Network parameters from your container/system should be used instead of these settings. Changes apply as soon as they are saved.' }));
    wrap.appendChild(h('div', { class: 'dc-sub' }, K.spinner()));
    A.call('GET', '/settings/network').then(function (r) {
      wrap.removeChild(wrap.lastChild);
      if (!r.ok) { wrap.appendChild(K.alert('error', 'Could not read the network settings.')); return; }
      var c = r.data, px = c.proxy || {}, dns = c.dnsCache || {}, box = section(wrap, 'Network Settings');
      function cb(v, dis) { return h('input', { type: 'checkbox', checked: !!v, disabled: !!dis }); }
      var trust = cb(c.trustProxy, c.trustProxyFromEnv), csrf = cb(c.csrfProtection), ip4 = cb(c.forceIpv4First), dnsOn = cb(dns.enabled);
      box.appendChild(K.row('Enable Proxy Support', h('div', {}, trust, h('div', { class: 'dc-sub', text: c.trustProxyFromEnv ? 'Allow Castrarium to correctly register client IP addresses behind a proxy. Turned on by CASTRARIUM_TRUST_PROXY, which wins over this switch.' : 'Allow Castrarium to correctly register client IP addresses behind a proxy. CASTRARIUM_TRUST_PROXY=true also turns it on, and then wins over this switch.' }))));
      box.appendChild(K.row('Enable CSRF Protection', h('div', {}, csrf, h('div', { class: 'dc-sub', text: 'Set external API access to read-only (requires HTTPS). Do NOT enable this setting unless you understand what you are doing!' }))));
      box.appendChild(K.row('Force IPv4 Resolution First', h('div', {}, ip4, h('div', { class: 'dc-sub', text: 'Force Castrarium to resolve IPv4 addresses first instead of IPv6' }))));
      box.appendChild(K.row('DNS Cache', h('div', {}, dnsOn, h('div', { class: 'dc-sub', text: 'Enable caching of DNS lookups to optimize performance and avoid making unnecessary API calls. Do NOT enable this if you are experiencing issues with DNS lookups.' }))));
      var minT = field('text', dns.forceMinTtl == null ? 0 : dns.forceMinTtl, { class: 'k-input st-port', inputmode: 'numeric' });
      var maxT = field('text', dns.forceMaxTtl == null ? -1 : dns.forceMaxTtl, { class: 'k-input st-port', inputmode: 'numeric' });
      var rMin = K.row('DNS Cache Minimum TTL', h('div', {}, minT, h('div', { class: 'dc-sub', text: 'In milliseconds. Addresses are kept this long (60 seconds when 0).' })));
      var rMax = K.row('DNS Cache Maximum TTL', h('div', {}, maxT, h('div', { class: 'dc-sub', text: 'In milliseconds. Addresses are never kept longer than this; -1 means no limit.' })));
      box.appendChild(rMin); box.appendChild(rMax);
      var tmo = field('text', Math.round((c.apiRequestTimeout == null ? 10000 : c.apiRequestTimeout) / 1000), { class: 'k-input st-port', inputmode: 'numeric' });
      var rTmo = K.row('API Request Timeout', h('div', {}, tmo, h('div', { class: 'dc-sub', text: 'Maximum time (in seconds) to wait for responses from external services such as TMDB and your media server. Set to 0 for no timeout.' })));
      box.appendChild(rTmo);
      var pxOn = cb(px.enabled), pxSsl = cb(px.useSsl), pxLocal = cb(px.bypassLocalAddresses !== false);
      var host = field('text', px.hostname, { placeholder: 'proxy.example.com' }), port = field('text', px.port || 8080, { class: 'k-input st-port', inputmode: 'numeric' });
      var user = field('text', px.user, { autocomplete: 'off' }), pass = K.secret({ name: 'proxy-password' });
      pass.input.placeholder = px.passwordSet ? 'Leave empty to keep the current password' : '';
      var bypass = field('text', px.bypassFilter, {});
      box.appendChild(K.row('HTTP(S) Proxy', h('div', {}, pxOn, h('div', { class: 'dc-sub', text: 'Send ALL outgoing HTTP/HTTPS requests through a proxy server (host/port). Does NOT enable HTTPS, SSL, or certificate configuration.' }))));
      var pxRows = [], rHost = K.row('Proxy Hostname', host), rPort = K.row('Proxy Port', port);
      pxRows.push(rHost, rPort, K.row('Use SSL For Proxy', pxSsl), K.row('Proxy Username', user), K.row('Proxy Password', pass.el),
        K.row('Proxy Ignored Addresses', h('div', {}, bypass, h('div', { class: 'dc-sub', text: "Use ',' as a separator, and '*.' as a wildcard for subdomains" }))), K.row('Bypass Proxy for Local Addresses', pxLocal));
      pxRows.forEach(function (x) { box.appendChild(x); });
      function paint() {
        [rMin, rMax].forEach(function (x) { x.hidden = !dnsOn.checked; });
        pxRows.forEach(function (x) { x.hidden = !pxOn.checked; });
      }
      dnsOn.addEventListener('change', paint); pxOn.addEventListener('change', paint); paint();
      var err = errBox(box), acts = actions(box);
      var saveBtn = btn('Save Changes', 'primary', function () {
        var bad = false;
        function chk(row, m) { row.setError(m); if (m) bad = true; }
        var mn = Number(minT.value), mx = Number(maxT.value), pt = Number(port.value), to = Number(tmo.value);
        chk(rMin, dnsOn.checked && (!/^\d+$/.test(minT.value.trim())) ? 'You must provide a valid minimum TTL' : '');
        chk(rMax, dnsOn.checked && (!/^-?\d+$/.test(maxT.value.trim()) || mx < -1) ? 'You must provide a valid maximum TTL' : '');
        chk(rPort, pxOn.checked && (!/^\d+$/.test(port.value.trim()) || pt < 1 || pt > 65535) ? 'You must provide a valid port' : '');
        chk(rHost, pxOn.checked && !host.value.trim() ? 'You must provide a valid hostname or IP address' : '');
        chk(rTmo, !/^\d+$/.test(tmo.value.trim()) ? 'You must provide a valid timeout value' : '');
        if (bad) return;
        err(''); saveBtn.disabled = true;
        A.call('POST', '/settings/network', {
          trustProxy: trust.checked, csrfProtection: csrf.checked, forceIpv4First: ip4.checked,
          dnsCache: { enabled: dnsOn.checked, forceMinTtl: mn || 0, forceMaxTtl: isNaN(mx) ? -1 : mx },
          apiRequestTimeout: to * 1000,
          proxy: { enabled: pxOn.checked, hostname: host.value.trim(), port: pt || 8080, useSsl: pxSsl.checked, user: user.value.trim(), password: pass.input.value,
            bypassFilter: bypass.value.trim(), bypassLocalAddresses: pxLocal.checked }
        }).then(function (r2) {
          saveBtn.disabled = false;
          if (!r2.ok) { err('Something went wrong while saving settings.'); return; }
          px.passwordSet = !!(r2.data.proxy && r2.data.proxy.passwordSet); pass.input.value = '';
          pass.input.placeholder = px.passwordSet ? 'Leave empty to keep the current password' : '';
          toast('success', 'Settings saved successfully!');
        });
      });
      acts.appendChild(saveBtn);
    });
  }
  window.Settings = { general: general, users: users, mediaServer: mediaServer, email: email, network: network };
})();
