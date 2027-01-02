// User profile and user settings pages (General, Password, Linked Accounts, Notifications, Permissions).
// Behaviour follows Seerr; see docs/design/users-pages-spec.md sections 2.2 to 2.4.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;

  var LOCALES = [['bg', 'Bulgarian'], ['ca', 'Català'], ['cs', 'Čeština'], ['da', 'Dansk'], ['de', 'Deutsch'], ['en', 'English'], ['es', 'Español'],
    ['es-MX', 'Español (Latinoamérica)'], ['et', 'Eesti'], ['fi', 'Finnish'], ['fr', 'Français'], ['he', 'Hebrew'], ['hi', 'Hindi'], ['hr', 'Hrvatski'],
    ['it', 'Italiano'], ['lb', 'Lëtzebuergesch'], ['lt', 'Lietuvių'], ['hu', 'Magyar'], ['nl', 'Nederlands'], ['nb-NO', 'Norsk Bokmål'], ['pl', 'Polski'],
    ['pt-BR', 'Português (Brasil)'], ['pt-PT', 'Português (Portugal)'], ['sq', 'Shqip'], ['sv', 'Svenska'], ['el', 'Ελληνικά'], ['ro', 'Romanian'],
    ['ru', 'pусский'], ['sr', 'српски језик'], ['tr', 'Türkçe'], ['ar', 'العربية'], ['ja', '日本語'], ['ko', '한국어'], ['uk', 'українська мова'],
    ['vi', 'Tiếng Việt'], ['zh-TW', '繁體中文'], ['zh-CN', '简体中文']];

  function toast(m, k) { UI.toast(m, k); }
  function isAdmin(u) { return !!(u.permissions & 2); }
  function can(u, bit) { return !!(u.permissions & 2) || !!(u.permissions & bit); }
  function brand() { return Users.brand(App.pub); }

  // ---- header (profile and settings pages) ----
  function header(t, settingsMode) {
    var me = App.me, own = me.id === t.id, base = own ? '#/profile' : '#/users/' + t.id;
    var showEmail = t.email && t.displayName.toLowerCase() !== t.email.toLowerCase();
    var meta = ['Joined ' + K.when(t.createdAt)];
    if (can(me, 16)) meta.push('User ID: ' + t.id);
    var btn = null;
    if (!settingsMode && (own || (t.id !== 1 && can(me, 8)))) btn = h('a', { class: 'k-btn', href: own ? '#/profile/settings' : '#/users/' + t.id + '/settings' }, K.icon('cog'), 'Edit Settings');
    if (settingsMode) btn = h('a', { class: 'k-btn', href: base }, K.icon('user'), 'View Profile');
    return h('div', { class: 'u-profile-head' }, K.avatar(t, 96),
      h('div', { class: 'who' },
        h('h1', {}, h('a', { href: base, text: t.displayName }), showEmail ? h('span', { class: 'em', text: ' (' + t.email + ')' }) : null),
        h('div', { class: 'meta', text: meta.join(' | ') })),
      btn);
  }

  function errorPage(container, title, text) {
    container.textContent = '';
    container.appendChild(h('div', { class: 'u-page' }, h('div', { class: 'empty' }, h('h3', { text: title }), h('p', { text: text }))));
  }

  function fetchUser(id) { return A.call('GET', '/user/' + (id == null ? App.me.id : id)); }

  // ---- profile ----
  function profile(container, id) {
    var me = App.me;
    container.textContent = ''; container.appendChild(K.spinner());
    fetchUser(id).then(function (r) {
      if (!r.ok) { errorPage(container, '404', 'This user could not be found.'); return; }
      var t = r.data, own = t.id === me.id, base = own ? '#/profile' : '#/users/' + t.id;
      var page = h('div', { class: 'u-page' }, header(t, false));
      var seeStats = own || (can(me, 8) && can(me, 16));
      if (seeStats) {
        var reqLink = can(me, 16 | 16384) ? '#/users/' + t.id + '/requests?filter=all' : '#/requests';
        // Seerr's cards: "Movie Requests (past 7 days)  N of N remaining", or Unlimited; red when nothing is left.
        var stats = h('div', { class: 'u-stats' }, h('div', { class: 'u-stat' }, h('div', { class: 't', text: 'Total Requests' }), h('a', { class: 'v', href: reqLink, text: String(t.requestCount) })));
        page.appendChild(stats);
        // Seerr's Recent Requests row: this person's latest ten requests, shown only when there are some.
        var DK = window.Discover && window.Discover.kit;
        if (DK && t.requestCount > 0) {
          var reqs = DK.slider({ title: 'Recent Requests', href: reqLink, placeholder: DK.requestPlaceholder }); page.appendChild(reqs);
          DK.get('/request?requestedBy=' + t.id + '&take=10&skip=0&filter=all&sort=added&sortDirection=desc').then(function (rr) {
            var rows = (rr.results || []).filter(function (x) { return x.media && x.media.tmdbId; });
            return Promise.all(rows.map(function (x) { return DK.liveRequestCard(x).catch(function () { return null; }); }));
          }).then(function (cards) { cards = (cards || []).filter(Boolean); if (cards.length) reqs.fill(cards); else reqs.remove(); }).catch(function () { reqs.remove(); });
        }
        A.call('GET', '/user/' + t.id + '/quota').then(function (qr) {
          if (!qr.ok) return;
          function card(title, q) {
            var left = q.remaining == null ? 0 : q.remaining;
            return h('div', { class: 'u-stat' + (q.restricted ? ' over' : '') },
              h('div', { class: 't', text: q.limit ? title + ' (past ' + q.days + ' days)' : title }),
              q.limit ? h('div', { class: 'u-quota' }, K.ring(Math.round(left / q.limit * 100), 32), h('div', {}, h('span', { class: 'v', text: left + ' of ' + q.limit }), ' remaining'))
                : h('div', { class: 'v', text: 'Unlimited' }));
          }
          stats.appendChild(card('Movie Requests', qr.data.movie)); stats.appendChild(card('Series Requests', qr.data.tv));
        });
      }
      // The watchlist row appears only when there is something to show.
      if (own) {
        A.call('GET', '/user/' + t.id + '/settings/main').then(function (s) {
          if (!s.ok || !(s.data.watchlistSyncMovies || s.data.watchlistSyncTv)) return;
          var title = t.userType === 1 ? 'Plex Watchlist' : t.displayName + "'s Watchlist";
          page.appendChild(h('div', { class: 'u-section' }, h('h2', {}, h('a', { href: '#/profile/watchlist', text: title })),
            h('div', { class: 'empty' }, h('p', { text: 'Media added to your Plex Watchlist will appear here.' }))));
        });
      }
      container.textContent = ''; container.appendChild(page);
    });
  }

  // A page that exists in Seerr and is not built yet: an honest empty state (the watchlist is built, so this is now only a fallback).
  function stub(container, id, what) {
    container.textContent = ''; container.appendChild(K.spinner());
    fetchUser(id).then(function (r) {
      var t = r.ok ? r.data : null, base = t && t.id === App.me.id ? '#/profile' : '#/users/' + id;
      if (what === 'watchlist' && t) {
        // Seerr's watchlist page of a person: "Plex Watchlist" for a Plex user, else "<name>'s Watchlist", 20 cards to a page.
        window.Discover.userWatchlist(container, t.userType === 1 ? 'Plex Watchlist' : t.displayName + "'s Watchlist", t.id);
        return;
      }
      container.textContent = '';
      container.appendChild(h('div', { class: 'u-page' },
        h('div', { class: 'u-head' }, h('h1', { text: what === 'watchlist' ? 'Your Watchlist' : 'Requests' }), t ? h('a', { href: base, text: t.displayName }) : null),
        h('div', { class: 'empty' }, h('h3', { text: what === 'watchlist' ? 'No watchlist yet' : 'No results.' }),
          h('p', { text: what === 'watchlist' ? 'The watchlist arrives with the requests module.' : 'Requests arrive in a later milestone.' }))));
    });
  }

  // ---- settings ----
  function settings(container, id, tab, sub) {
    var me = App.me, pub = App.pub;
    container.textContent = ''; container.appendChild(K.spinner());
    fetchUser(id).then(function (r) {
      if (!r.ok) { errorPage(container, '500', 'Something went wrong.'); return; }
      var t = r.data, own = t.id === me.id, prefix = id == null ? '#/profile' : '#/users/' + t.id;
      var page = h('div', { class: 'u-page' }, header(t, true));
      container.textContent = ''; container.appendChild(page);
      if (me.id !== 1 && t.id === 1) { page.appendChild(K.alert('error', "You do not have permission to modify this user's settings.")); return; }

      var tabs = [['main', 'General'], ['password', 'Password'], ['linked-accounts', 'Linked Accounts'], ['notifications/discord', 'Notifications'], ['permissions', 'Permissions']];
      var hidePw = (pub.localLogin === false && !isAdmin(me)) || (me.id !== 1 && me.id !== t.id && isAdmin(t));
      var hidePerm = !can(me, 8) || (me.id !== 1 && me.id === t.id);
      var bar = h('div', { class: 'u-tabs' });
      tabs.forEach(function (x) {
        var key = x[0].split('/')[0];
        if ((key === 'password' && hidePw) || (key === 'permissions' && hidePerm)) return;
        bar.appendChild(h('a', { class: key === tab ? 'on' : '', href: prefix + '/settings/' + x[0], text: x[1] }));
      });
      page.appendChild(bar);
      var body = h('div', {}); page.appendChild(body);
      var ctx = { t: t, own: own, me: me, pub: pub, prefix: prefix };
      ({ main: general, password: password, 'linked-accounts': linked, notifications: function (b, c) { UserNotify.render(b, c, sub); }, permissions: permissions }[tab] || general)(body, ctx);
    });
  }

  function formHead(title, sub) { return [h('h2', { class: 'u-h2', text: title }), sub ? h('p', { class: 'u-p', text: sub }) : null]; }
  function saveBar(btn) { return h('div', { class: 'k-actions' }, btn); }
  function saveBtn(text) { return h('button', { class: 'k-btn primary', type: 'submit' }, K.icon('save'), text || 'Save Changes'); }

  // ---- General ----
  function general(body, c) {
    var t = c.t;
    body.appendChild(h('h2', { class: 'u-h2', text: 'General Settings' }));
    body.appendChild(K.spinner());
    // TMDB's region and language lists; if TMDB cannot be reached the selects still offer the saved value.
    var lists = Promise.all([A.call('GET', '/watchproviders/regions'), A.call('GET', '/languages'), A.call('GET', '/regions')]).catch(function () { return [{}, {}, {}]; });
    Promise.all([A.call('GET', '/user/' + t.id + '/settings/main'), lists]).then(function (both) {
      var r = both[0], regionList = both[1][0] && both[1][0].ok ? both[1][0].data : [], langList = both[1][1] && both[1][1].ok ? both[1][1].data : [], countryList = both[1][2] && both[1][2].ok ? both[1][2].data : [];
      body.textContent = ''; body.appendChild(h('h2', { class: 'u-h2', text: 'General Settings' }));
      if (!r.ok) { body.appendChild(K.alert('error', 'Something went wrong.')); return; }
      var s = r.data, placeholder = t.jellyfinUsername || t.plexUsername || t.email;
      var username = h('input', { class: 'k-input', id: 'g-name', type: 'text', placeholder: placeholder, value: t.username && t.username.toLowerCase() !== t.email.toLowerCase() ? t.username : '' });
      var email = h('input', { class: 'k-input', id: 'g-email', type: 'text', placeholder: 'example@domain.com', value: t.email.indexOf('@') >= 0 ? t.email : '', disabled: !!t.plexUsername });
      var lang = h('select', { class: 'k-select', id: 'g-lang' }, h('option', { value: '', text: 'Default (English)' }),
        LOCALES.map(function (l) { return h('option', { value: l[0], text: l[1], selected: s.locale === l[0] }); }));
      function pick(id, items, value, none) {
        var seen = {}, opts = [h('option', { value: '', text: none })];
        items.forEach(function (x) { seen[x[0]] = 1; opts.push(h('option', { value: x[0], text: x[1], selected: value === x[0] })); });
        if (value && !seen[value]) opts.push(h('option', { value: value, text: value, selected: true }));
        return h('select', { class: 'k-select', id: id }, opts);
      }
      var discover = pick('g-dr', countryList.map(function (x) { return [x.iso_3166_1, x.english_name]; }), s.discoverRegion || '', 'Default');
      var stream = pick('g-sr', regionList.map(function (x) { return [x.iso_3166_1, x.english_name]; }), s.streamingRegion || '', 'Default');
      var orig = pick('g-ol', langList.map(function (x) { return [x.iso_639_1, x.english_name]; }), s.originalLanguage || '', 'Default (All Languages)');
      var autoM = h('input', { class: 'k-check', type: 'checkbox', id: 'g-am', checked: !!s.watchlistSyncMovies });
      var autoT = h('input', { class: 'k-check', type: 'checkbox', id: 'g-at', checked: !!s.watchlistSyncTv });
      var rEmail = K.row('Email', email, { for: 'g-email' });
      // Seerr: someone who manages users can give a user their own request limits (not users who are exempt from limits).
      var quotaRows = [], showQuota = can(c.me, 8) && !can(t, 8) && c.me.id !== t.id;
      function quotaRow(label, kind, ownLimit, ownDays, gLimit, gDays) {
        var on = ownLimit != null && ownDays != null, sw = h('input', { class: 'k-check', type: 'checkbox', id: 'g-' + kind + '-ov', checked: on });
        var qs = K.quotaSelector(kind, on ? ownLimit : gLimit, on ? ownDays : gDays);
        function sync() { if (!sw.checked) qs.set(gLimit, gDays); qs.disable(!sw.checked); }
        sw.addEventListener('change', sync); sync();
        var rw = K.row(label, h('div', {}, h('label', { class: 'k-q-ov' }, sw, ' Override Global Limit'), qs.el));
        quotaRows.push({ on: function () { return sw.checked; }, qs: qs, kind: kind });
        return rw;
      }
      var form = h('form', { class: 'k-form', novalidate: true },
        K.row('Account Type', K.typeBadge(t)),
        K.row('Role', h('div', { class: 'k-static', text: K.roleName(t) })),
        K.row('Display Name', username, { for: 'g-name' }), rEmail,
        K.row('Display Language', lang, { for: 'g-lang' }),
        K.row('Discover Region', discover, { for: 'g-dr', tip: 'Filter content by regional availability' }),
        K.row('Streaming Region', stream, { for: 'g-sr', tip: 'Where streaming services are shown' }),
        showQuota ? quotaRow('Movie Request Limit', 'movie', s.movieQuotaLimit, s.movieQuotaDays, s.globalMovieQuotaLimit, s.globalMovieQuotaDays) : null,
        showQuota ? quotaRow('Series Request Limit', 'tv', s.tvQuotaLimit, s.tvQuotaDays, s.globalTvQuotaLimit, s.globalTvQuotaDays) : null,
        K.row('Discover Language', orig, { for: 'g-ol', tip: 'Filter content by original language' }),
        t.userType === 1 && (t.permissions & (8388608 | 16777216 | 2)) ? K.row('Auto-Request Movies', autoM, { for: 'g-am', tip: 'Automatically request movies on your Plex Watchlist' }) : null,
        t.userType === 1 && (t.permissions & (8388608 | 33554432 | 2)) ? K.row('Auto-Request Series', autoT, { for: 'g-at', tip: 'Automatically request series on your Plex Watchlist' }) : null);
      var btn = saveBtn(); form.appendChild(saveBar(btn));
      form.addEventListener('submit', function (e) {
        e.preventDefault();
        var em = email.value.trim(), optional = t.id !== 1 && (t.userType === 3 || t.userType === 4);
        var msg = em && !/^[^\s@]+@[^\s@]+$/.test(em) ? 'Valid email required' : (!em && !optional && !t.plexUsername ? 'Email required' : '');
        rEmail.setError(msg); if (msg) return;
        btn.disabled = true; btn.lastChild.textContent = 'Saving…';
        var ql = {};
        quotaRows.forEach(function (q) { var v = q.on() ? q.qs.get() : { limit: null, days: null }; ql[q.kind === 'movie' ? 'movieQuotaLimit' : 'tvQuotaLimit'] = v.limit; ql[q.kind === 'movie' ? 'movieQuotaDays' : 'tvQuotaDays'] = v.days; });
        A.call('POST', '/user/' + t.id + '/settings/main', Object.assign(ql, {
          username: username.value.trim(), email: em || t.jellyfinUsername || t.plexUsername || '', locale: lang.value,
          discoverRegion: discover.value, streamingRegion: stream.value, originalLanguage: orig.value,
          watchlistSyncMovies: autoM.checked, watchlistSyncTv: autoT.checked
        })).then(function (res) {
          btn.disabled = false; btn.lastChild.textContent = 'Save Changes';
          if (res.ok) { toast('Settings saved successfully!', 'success'); if (c.own) fetchUser(t.id).then(function (u) { if (u.ok) { App.me = u.data; App.refreshMenu(); } }); }
          else if (res.data && res.data.error === 'INVALID_EMAIL') toast(em ? 'This email is already taken!' : 'Another user already has this username. You must set an email', 'error');
          else toast('Something went wrong while saving settings.', 'error');
          if (res.ok) settings(body.parentNode.parentNode, c.own && c.prefix === '#/profile' ? null : t.id, 'main');
        });
      });
      body.appendChild(form);
    });
  }

  // ---- Password ----
  function password(body, c) {
    var t = c.t, pub = c.pub;
    body.appendChild(h('h2', { class: 'u-h2', text: 'Password' }));
    body.appendChild(h('p', { class: 'u-p', text: 'This password is used for signing in with the ' + pub.applicationTitle + ' local login form. It is separate from your media server password.' }));
    if (c.me.id !== t.id && isAdmin(t) && c.me.id !== 1) { body.appendChild(K.alert('error', "You do not have permission to modify this user's password.")); return; }
    A.call('GET', '/user/' + t.id + '/settings/password').then(function (r) {
      var has = r.ok && r.data.hasPassword;
      var cur = K.secret({ id: 'p-cur', autocomplete: 'current-password' }), nw = K.secret({ id: 'p-new' }), cf = K.secret({ id: 'p-conf' });
      var rCur = K.row('Current Password', cur.el, { required: true, for: 'p-cur' }), rNew = K.row('New Password', nw.el, { required: true, for: 'p-new', tip: 'At least 8 characters.' }), rCf = K.row('Confirm Password', cf.el, { required: true, for: 'p-conf' });
      var needCur = has && c.own;
      var form = h('form', { class: 'k-form', novalidate: true },
        !has ? K.alert('warning', c.own ? 'Your account currently does not have a password set. Configure a password below to enable sign-in as a "local user" using your email address.' : 'This user account currently does not have a password set. Configure a password below to enable this account to sign in as a "local user."') : null,
        needCur ? rCur : null, rNew, rCf);
      var btn = saveBtn(); form.appendChild(saveBar(btn));
      // As in Seerr (Formik): every field is checked on each change, a message shows under a field once it has been left,
      // and Save is disabled while anything is wrong. Pressing Save on an untouched form shows every message.
      var touched = {}, dirty = false;
      function check() {
        return {
          cur: needCur && !cur.input.value ? 'You must provide your current password' : '',
          nw: !nw.input.value ? 'You must provide a new password' : nw.input.value.length < 8 ? 'Password is too short; should be a minimum of 8 characters' : '',
          cf: !cf.input.value ? 'You must confirm the new password' : cf.input.value !== nw.input.value ? 'Passwords must match' : ''
        };
      }
      function paint() {
        var m = check();
        rCur.setError(touched.cur ? m.cur : ''); rNew.setError(touched.nw ? m.nw : ''); rCf.setError(touched.cf ? m.cf : '');
        btn.disabled = dirty && !!(m.cur || m.nw || m.cf);
      }
      [[cur.input, 'cur'], [nw.input, 'nw'], [cf.input, 'cf']].forEach(function (p) {
        p[0].addEventListener('input', function () { dirty = true; paint(); });
        p[0].addEventListener('blur', function () { touched[p[1]] = true; paint(); });
      });
      form.addEventListener('submit', function (e) {
        e.preventDefault();
        touched = { cur: true, nw: true, cf: true }; dirty = true; paint();
        var mm = check(); if (mm.cur || mm.nw || mm.cf) return;
        btn.disabled = true; btn.lastChild.textContent = 'Saving…';
        A.call('POST', '/user/' + t.id + '/settings/password', { currentPassword: cur.input.value, newPassword: nw.input.value, confirmPassword: cf.input.value }).then(function (res) {
          btn.disabled = false; btn.lastChild.textContent = 'Save Changes';
          if (res.ok) toast('Password saved successfully!', 'success');
          else toast(needCur ? 'Something went wrong while saving the password. Was your current password entered correctly?' : 'Something went wrong while saving the password.', 'error');
          body.textContent = ''; password(body, c);
        });
      });
      body.appendChild(form);
    });
  }

  // ---- Linked Accounts ----
  function linked(body, c) {
    var t = c.t;
    body.appendChild(h('h2', { class: 'u-h2', text: 'Linked Accounts' }));
    if (c.me.id !== t.id && isAdmin(t) && c.me.id !== 1) { body.appendChild(K.alert('error', "You do not have permission to modify this user's linked accounts.")); return; }
    body.appendChild(h('p', { class: 'u-p', text: 'These external accounts are linked to your ' + c.pub.applicationTitle + ' account.' }));
    var err = h('div', {}), listEl = h('div', {});
    var accounts = [];
    if (t.userType === 1 && t.plexUsername) accounts.push({ provider: 'plex', name: 'Plex', user: t.plexUsername });
    if ((t.userType === 3 || t.userType === 4) && t.jellyfinUsername) accounts.push({ provider: 'jellyfin', name: t.userType === 4 ? 'Emby' : 'Jellyfin', user: t.jellyfinUsername });
    var server = c.pub.mediaServerType, linkable = c.own && !accounts.length && (server === 1 || server === 2 || server === 3);

    if (linkable) {
      var menu = h('div', { class: 'um-menu', hidden: true, style: 'min-width:160px' }, h('button', { type: 'button', text: brand(), onclick: function () { menu.hidden = true; LinkAccount.start(c, function () { settings(body.parentNode.parentNode, c.prefix === '#/profile' ? null : t.id, 'linked-accounts'); }); } }));
      var dd = h('div', { class: 'um', style: 'display:flex;justify-content:flex-end;margin-bottom:12px' },
        h('button', { class: 'k-btn', type: 'button', onclick: function (e) { e.stopPropagation(); menu.hidden = !menu.hidden; } }, 'Link Account', K.icon('down')), menu);
      document.addEventListener('click', function () { menu.hidden = true; });
      body.appendChild(dd);
    }
    body.appendChild(err); body.appendChild(listEl);
    if (!accounts.length) listEl.appendChild(h('p', { class: 'u-empty', text: 'You do not have any external accounts linked to your account.' }));
    accounts.forEach(function (a) {
      var card = h('div', { class: 'u-linked' }, h('div', { style: 'flex:1' }, h('div', { class: 'prov', text: a.name }), h('div', { class: 'nm', text: a.user })));
      if (t.id !== 1 && t.hasPassword) card.appendChild(K.confirmButton({ icon: 'trash', text: 'Delete', onConfirm: function () {
        A.call('DELETE', '/user/' + t.id + '/settings/linked-accounts/' + a.provider).then(function (r) {
          if (r.ok) settings(body.parentNode.parentNode, c.prefix === '#/profile' ? null : t.id, 'linked-accounts');
          else { err.textContent = ''; err.appendChild(K.alert('error', 'Unable to delete linked account.')); }
        });
      } }));
      listEl.appendChild(card);
    });
  }

  // ---- Permissions ----
  function permissions(body, c) {
    var t = c.t;
    body.appendChild(h('h2', { class: 'u-h2', text: 'Permissions' }));
    if (c.me.id !== 1 && c.me.id === t.id) { body.appendChild(K.alert('error', 'You cannot modify your own permissions.')); return; }
    A.call('GET', '/user/' + t.id + '/settings/permissions').then(function (r) {
      if (!r.ok) { body.appendChild(K.alert('error', 'Something went wrong while saving settings.')); return; }
      var ed = PermEdit.render({ value: r.data.permissions, acting: c.me, target: t, serverName: brand() });
      var btn = saveBtn(); var form = h('form', {}, ed.el, saveBar(btn));
      form.addEventListener('submit', function (e) {
        e.preventDefault(); btn.disabled = true; btn.lastChild.textContent = 'Saving…';
        A.call('POST', '/user/' + t.id + '/settings/permissions', { permissions: ed.get() }).then(function (res) {
          btn.disabled = false; btn.lastChild.textContent = 'Save Changes';
          toast(res.ok ? 'Permissions saved successfully!' : 'Something went wrong while saving settings.', res.ok ? 'success' : 'error');
        });
      });
      body.appendChild(form);
    });
  }

  window.Profile = { LOCALES: LOCALES, profile: profile, settings: settings, stub: stub, header: header, formHead: formHead, saveBar: saveBar, saveBtn: saveBtn };
})();
