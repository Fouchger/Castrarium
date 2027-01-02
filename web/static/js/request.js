// Title-page actions: request, report an issue, manage, watchlist and blocklist.
// Behaviour follows Seerr's RequestButton, RequestModal, CreateIssueModal and ManageSlideOver.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  var P = { MANAGE_REQUESTS: 16, REQUEST_ADVANCED: 8192, REQUEST: 32, REQUEST_MOVIE: 262144, REQUEST_TV: 524288, MANAGE_ISSUES: 1048576, CREATE_ISSUES: 4194304, MANAGE_BLOCKLIST: 268435456 };

  function can(bits, or) { var me = window.App && window.App.me; return !!me && window.Users.hasAny(me, bits, or ? 'or' : undefined); }
  function canAny(bits) { var me = window.App && window.App.me; return !!me && window.Users.hasAny(me, bits); }
  function msg(r, fallback) { return (r && r.data && (r.data.message || r.data.error)) || fallback; }
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); if (kind === 'success') window.dispatchEvent(new Event('requests:changed')); }

  function btn(cls, iconName, text, onClick, title) {
    var b = h('button', { type: 'button', class: 'dc-btn ' + (cls || ''), title: title || null }, iconName ? K.icon(iconName) : null, text ? h('span', { text: text }) : null);
    if (onClick) b.addEventListener('click', onClick);
    return b;
  }

  // Seerr's AdvancedRequester, as far as Castrarium has it: the quality profile. Null when the person may not
  // choose (or there are no profiles of this kind); value() is the chosen profile id, 0 when none.
  function profilePicker(kind, current) {
    if (!can([P.MANAGE_REQUESTS, P.REQUEST_ADVANCED], true)) return null;
    var sel = h('select', { class: 'k-select', id: 'rq-profile' });
    var box = h('div', { hidden: true }, h('label', { class: 'rq-lab', for: 'rq-profile', text: 'Quality Profile' }), sel);
    A.call('GET', '/qualityprofile?mediaType=' + kind).then(function (r) {
      if (!r.ok || !r.data.length) return;
      r.data.forEach(function (p) { sel.appendChild(h('option', { value: p.id, text: p.name + (p.isDefault ? ' (Default)' : ''), selected: current ? p.id === current : p.isDefault })); });
      box.hidden = false;
    });
    return { el: box, value: function () { return box.hidden ? 0 : +sel.value; } };
  }

  // ---- request modal ----
  function requestModal(t, mt, done) {
    var name = t.title || t.name, body = h('div', {}), chosen = {};
    var seasonBoxes = [];
    var okRefresh = function () {};
    if (mt === 'tv') {
      // As Seerr's TvRequestModal: what each season already is (requested by someone, in the library) decides its status
      // badge and whether it can be picked; a request that is declined or done does not count as "requested".
      var mi0 = t.mediaInfo || {}, reqOf = {}, inLib = {};
      (mi0.requests || []).filter(function (r) { return r.status !== 3 && r.status !== 5; }).forEach(function (r) { (r.seasons || []).forEach(function (s) { if (!reqOf[s.seasonNumber]) reqOf[s.seasonNumber] = r.status; }); });
      // status 2 is a waiting request: it is shown from the requests above, not as the library's
      (mi0.seasons || []).forEach(function (s) { if (s.status >= 3 && s.status !== 7) inLib[s.seasonNumber] = s.status; });
      var pub0 = (window.App && window.App.pub) || {}, partial = pub0.partialRequestsEnabled !== false;
      var list = (t.seasons || []).filter(function (s) { return (s.seasonNumber !== 0 || pub0.enableSpecialEpisodes) && s.episodeCount !== 0; });
      var taken = {}; list.forEach(function (s) { if (inLib[s.seasonNumber] || reqOf[s.seasonNumber]) taken[s.seasonNumber] = 1; });
      var all = h('input', { type: 'checkbox' });
      var head = h('label', { class: 'rq-row head' }, all, h('span', { text: 'Season' }), h('span', { class: 'rq-ep', text: '# of Episodes' }), h('span', { class: 'rq-st-h', text: 'Status' }));
      body.appendChild(head);
      function badge(n) {
        var lib = inLib[n], rq = reqOf[n];
        if (!rq && !lib) return h('span', { class: 'mp-count', text: 'Not Requested' });
        if (!lib && rq === 1) return h('span', { class: 'mp-badge warn', text: 'Pending' });
        if ((!lib && rq === 2) || lib === 3) return h('span', { class: 'mp-badge info', text: 'Requested' });
        if (lib === 4) return h('span', { class: 'mp-badge ok', text: 'Partially Available' });
        if (lib === 5) return h('span', { class: 'mp-badge ok', text: 'Available' });
        return null;
      }
      list.forEach(function (s) {
        var cb = h('input', { type: 'checkbox', checked: !!taken[s.seasonNumber] || !partial, disabled: !!taken[s.seasonNumber] || !partial });
        cb.addEventListener('change', function () { chosen[s.seasonNumber] = cb.checked; all.checked = seasonBoxes.every(function (x) { return x.cb.checked; }); okRefresh(); });
        seasonBoxes.push({ n: s.seasonNumber, cb: cb, open: !taken[s.seasonNumber] });
        body.appendChild(h('label', { class: 'rq-row' }, cb, h('span', { text: s.seasonNumber === 0 ? 'Specials' : 'Season ' + s.seasonNumber }), h('span', { class: 'rq-ep', text: String(s.episodeCount) }), h('span', { class: 'rq-st-c' }, badge(s.seasonNumber))));
      });
      all.checked = seasonBoxes.length > 0 && seasonBoxes.every(function (x) { return x.cb.checked; });
      if (!partial) { head.hidden = true; seasonBoxes.forEach(function (x) { if (x.open) chosen[x.n] = true; }); }
      all.addEventListener('change', function () { seasonBoxes.forEach(function (x) { if (x.open) { x.cb.checked = all.checked; chosen[x.n] = all.checked; } }); okRefresh(); });
    } else {
      body.appendChild(h('p', { text: 'Request ' + name + '?' }));
    }
    // Seerr's QuotaDisplay: how many requests are left; for a series, what the chosen seasons leave.
    var quotaBox = h('div', {}), quota = null, over = false, paintQuota = function () {};
    body.insertBefore(quotaBox, body.firstChild);
    var me = window.App && window.App.me;
    if (me) A.call('GET', '/user/' + me.id + '/quota').then(function (qr) {
      if (!qr.ok) return;
      var q = mt === 'tv' ? qr.data.tv : qr.data.movie; if (!q.limit) return;
      var open = false;
      paintQuota = function () {
        var picked = mt === 'tv' ? seasonBoxes.filter(function (x) { return x.open && x.cb.checked; }).length : 0;
        var left = Math.max(0, (q.remaining || 0) - picked), bad = q.restricted || (mt === 'tv' && picked > (q.remaining || 0));
        over = bad && (mt === 'tv' ? picked > (q.remaining || 0) : q.restricted);
        var kind = mt === 'tv' ? 'season' : 'movie', word = kind + (left === 1 ? '' : 's');
        var head = h('div', { class: 'rq-q-head' }, K.ring(Math.round(left / q.limit * 100), 32),
          h('div', { class: 'rq-q-t', text: over && mt === 'tv' && !q.restricted ? 'Not enough season requests remaining' : (left === 0 ? 'No' : String(left)) + ' ' + (mt === 'tv' ? 'season' : 'movie') + ' request' + (left === 1 ? '' : 's') + ' remaining' }));
        var box = h('div', { class: 'rq-quota' + (over || left <= 0 ? ' red' : ''), role: 'button', tabindex: '0' }, head);
        if (open) {
          if (over && mt === 'tv') box.appendChild(h('div', { class: 'rq-q-d', text: 'You need to have at least ' + picked + ' season request' + (picked === 1 ? '' : 's') + ' remaining in order to submit a request for this series.' }));
          box.appendChild(h('div', { class: 'rq-q-d', text: 'You are allowed to request ' + q.limit + ' ' + (mt === 'tv' ? (q.limit === 1 ? 'season' : 'seasons') : (q.limit === 1 ? 'movie' : 'movies')) + (q.days ? (q.days === 1 ? ' every day' : ' every ' + q.days + ' days') : '') + '.' }));
          box.appendChild(h('div', { class: 'rq-q-d' }, 'You can view a summary of your request limits on your ', h('a', { href: '#/profile', text: 'profile page', onclick: function () { if (mm0) mm0.close(); } }), '.'));
        }
        box.addEventListener('click', function (e) { if (e.target.tagName === 'A') return; open = !open; paintQuota(); });
        quotaBox.textContent = ''; quotaBox.appendChild(box);
        okRefresh();
      };
      paintQuota();
    });
    var picker = profilePicker(mt, 0); if (picker) body.appendChild(picker.el);
    seasonBoxes.forEach(function (x) { x.cb.addEventListener('change', function () { paintQuota(); }); });
    var mm0 = null;
    // Seerr's button: Select Season(s) while none is ticked, Request N Season(s) after, Already Requested when nothing is open
    function partial0() { return !((window.App && window.App.pub) && window.App.pub.partialRequestsEnabled === false); }
    function picked() { return seasonBoxes.filter(function (x) { return x.open && x.cb.checked; }).length; }
    function okLabel() {
      if (mt !== 'tv') return 'Request';
      if (!partial0()) return seasonBoxes.some(function (x) { return x.open; }) ? 'Request' : 'Already Requested';
      if (!seasonBoxes.some(function (x) { return x.open; })) return 'Already Requested';
      var n = picked();
      return n === 0 ? 'Select Season(s)' : 'Request ' + n + (n === 1 ? ' Season' : ' Seasons');
    }
    var m = K.modal({ title: 'Request ' + (mt === 'tv' ? 'Series' : 'Movie'), subTitle: name, body: body, okText: okLabel(), okDisabled: mt === 'tv' && partial0(), onOk: function (mm) {
      var seasons = mt === 'tv' ? seasonBoxes.filter(function (x) { return x.open && x.cb.checked; }).map(function (x) { return x.n; }) : undefined;
      if (mt === 'tv' && !seasons.length) return;
      if (mt === 'tv' && !partial0()) seasons = 'all';
      mm.busy(true, { busy: 'Requesting…', idle: okLabel() });
      var payload = { mediaType: mt, mediaId: t.id }; if (seasons) payload.seasons = seasons;
      if (picker && picker.value()) payload.profileId = picker.value();
      A.call('POST', '/request', payload).then(function (r) {
        if (r.ok) { toast('success', name + ' requested.'); mm.close(); done(); }
        else { mm.busy(false, { busy: 'Requesting…', idle: okLabel() }); toast('error', msg(r, 'The request could not be created.')); }
      });
    } });
    mm0 = m;
    okRefresh = function () { m.okBtn.textContent = okLabel(); m.disable(over || (mt === 'tv' && ((partial0() && picked() === 0) || !seasonBoxes.some(function (x) { return x.open; })))); };
    okRefresh();
    var allBox = body.querySelector('.rq-row.head input');
    if (allBox) allBox.addEventListener('change', function () { paintQuota(); });
    return m;
  }

  // ---- issue modal ----
  var ISSUE_TYPES = [[1, 'Video'], [2, 'Audio'], [3, 'Subtitles'], [4, 'Other']];
  function issueModal(t, mt, done) {
    var name = t.title || t.name;
    var type = h('select', { class: 'k-select' }, h('option', { value: '', text: 'Select an issue type' }), ISSUE_TYPES.map(function (o) { return h('option', { value: o[0], text: o[1] }); }));
    var text = h('textarea', { class: 'k-textarea', rows: 4, placeholder: 'Describe the problem' });
    var season = null, episode = null, extra = h('div', {});
    if (mt === 'tv') {
      season = h('select', { class: 'k-select' }, h('option', { value: '0', text: 'All Seasons' }), (t.seasons || []).filter(function (s) { return s.seasonNumber > 0; }).map(function (s) { return h('option', { value: s.seasonNumber, text: 'Season ' + s.seasonNumber }); }));
      episode = h('input', { class: 'k-input', type: 'number', min: 0, placeholder: 'All Episodes' });
      extra.appendChild(h('label', { class: 'rq-lab', text: 'Affected Season' })); extra.appendChild(season);
      extra.appendChild(h('label', { class: 'rq-lab', text: 'Affected Episode' })); extra.appendChild(episode);
    }
    var body = h('div', {}, extra, h('label', { class: 'rq-lab', text: 'Issue Type' }), type, h('label', { class: 'rq-lab', text: 'Problem Description' }), text);
    var m = K.modal({ title: 'Report an Issue', subTitle: name, body: body, okText: 'Submit Issue', okClass: 'warning', onOk: function (mm) {
      if (!type.value) { toast('error', 'You must select an issue type.'); return; }
      if (!text.value.trim()) { toast('error', 'You must provide a description.'); return; }
      mm.busy(true, { busy: 'Submitting…', idle: 'Submit Issue' });
      A.call('POST', '/issue', { issueType: +type.value, message: text.value.trim(), mediaId: t.id, mediaType: mt,
        problemSeason: season ? +season.value : 0, problemEpisode: episode && episode.value ? +episode.value : 0 }).then(function (r) {
        if (r.ok) { toast('success', 'Issue submitted.'); mm.close(); done(); }
        else { mm.busy(false, { busy: 'Submitting…', idle: 'Submit Issue' }); toast('error', msg(r, 'The issue could not be submitted.')); }
      });
    } });
    return m;
  }

  // ---- manage slide-over ----
  // A link with ?manage=1 (the request cards' badges) opens the panel, as in Seerr; closing it drops the mark again.
  function wantsManage() { return /[?&]manage=1(&|$)/.test(location.hash); }
  function unmark() { if (wantsManage()) history.replaceState(null, '', location.hash.replace(/([?&])manage=1&?/, '$1').replace(/[?&]$/, '')); }
  var REQ_STATUS = { 1: 'Pending', 2: 'Approved', 3: 'Declined', 4: 'Failed', 5: 'Completed' };
  function slideOver(t, mt, done) {
    var name = t.title || t.name, mi = t.mediaInfo || {};
    var box = h('div', { class: 'so-body' }), panel = h('aside', { class: 'so', role: 'dialog', 'aria-label': 'Manage ' + name }), overlay = h('div', { class: 'so-overlay' }, panel);
    function close() { document.removeEventListener('keydown', key); overlay.remove(); unmark(); }
    function key(e) { if (e.key === 'Escape') close(); }
    overlay.addEventListener('mousedown', function (e) { if (e.target === overlay) close(); });
    document.addEventListener('keydown', key);
    panel.appendChild(h('div', { class: 'so-head' }, h('div', {}, h('h3', { text: 'Manage ' + (mt === 'tv' ? 'Series' : 'Movie') }), h('div', { class: 'dc-sub', text: name })), btn('', 'x', '', close, 'Close')));
    panel.appendChild(box);
    function reload() { close(); done(); }
    function act(method, path, okText) { return A.call(method, path).then(function (r) { if (r.ok) { toast('success', okText); reload(); } else toast('error', msg(r, 'That did not work.')); }); }

    var reqs = mi.requests || [];
    if (can([P.MANAGE_REQUESTS])) {
      box.appendChild(h('h4', { text: 'Requests' }));
      if (!reqs.length) box.appendChild(h('p', { class: 'dc-sub', text: 'No requests for this title.' }));
      reqs.forEach(function (r) {
        var by = r.requestedBy ? (r.requestedBy.displayName || r.requestedBy.username || 'Unknown') : 'Unknown';
        var mod = r.modifiedBy ? (r.modifiedBy.displayName || r.modifiedBy.username) : '';
        function who(icon, name, user) { return h('div', { class: 'so-who' }, K.icon(icon), user ? K.avatar(user, 20) : null, h('span', { text: name })); }
        var del = h('button', { type: 'button', class: 'so-del', title: 'Delete request' }, K.icon('trash'));
        del.addEventListener('click', function () { act('DELETE', '/request/' + r.id, 'Request deleted.'); });
        var chips = (r.seasons || []).length ? h('div', { class: 'so-seasons' }, h('div', { text: 'Season' }), h('div', { class: 'chips' }, r.seasons.map(function (x) { return h('span', { class: 'chip', text: String(x.seasonNumber) }); }))) : null;
        var acts = h('div', { class: 'so-acts' });
        if (r.status === 1) {
          acts.appendChild(btn('primary', 'check', 'Approve', function () { act('POST', '/request/' + r.id + '/approve', 'Request approved.'); }));
          acts.appendChild(btn('danger', 'x', 'Decline', function () { act('POST', '/request/' + r.id + '/decline', 'Request declined.'); }));
        }
        box.appendChild(h('div', { class: 'so-item req' },
          h('div', { class: 'so-top' }, h('div', {}, who('user', by, r.requestedBy), mod ? who('eye', mod, r.modifiedBy) : null), del),
          h('div', { class: 'so-mid' }, h('span', { class: 'rq-st s' + r.status, text: REQ_STATUS[r.status] || '' }), r.createdAt ? h('span', { class: 'so-date' }, K.icon('clock'), new Date(r.createdAt).toLocaleDateString('en-US', { year: 'numeric', month: 'long', day: 'numeric' })) : null),
          chips, acts.children.length ? acts : null));
      });
    }
    var issuesBox = h('div', {});
    if (canAny([P.MANAGE_ISSUES])) {
      box.appendChild(h('h4', { text: 'Issues' })); box.appendChild(issuesBox);
      var issues = mi.issues || [];
      if (!issues.length) issuesBox.appendChild(h('p', { class: 'dc-sub', text: 'No issues for this title.' }));
      issues.forEach(function (i) {
        var kind = (ISSUE_TYPES.filter(function (o) { return o[0] === i.issueType; })[0] || [0, 'Issue'])[1];
        issuesBox.appendChild(h('div', { class: 'so-item' }, h('div', {}, h('strong', { text: kind + ' issue' }), h('span', { class: 'mp-count', text: i.status === 2 ? 'Resolved' : 'Open' })),
          i.message ? h('div', { class: 'so-msg', text: i.message }) : null,
          h('div', { class: 'dc-sub', text: [i.createdBy && i.createdBy.displayName ? 'Reported by ' + i.createdBy.displayName : '', i.createdAt ? new Date(i.createdAt).toLocaleDateString('en-US', { year: 'numeric', month: 'long', day: 'numeric' }) : '', i.problemSeason ? 'Season ' + i.problemSeason + (i.problemEpisode ? ', episode ' + i.problemEpisode : '') : ''].filter(Boolean).join(' · ') }),
          h('div', { class: 'so-acts' }, btn('', i.status === 2 ? 'clock' : 'check', i.status === 2 ? 'Reopen' : 'Resolve', function () { act('POST', '/issue/' + i.id + '/' + (i.status === 2 ? 'open' : 'resolved'), 'Issue updated.'); }))));
      });
    }
    if (can([P.MANAGE_BLOCKLIST])) {
      var blocked = mi.status === 6;
      box.appendChild(h('h4', { text: 'Blocklist' }));
      box.appendChild(h('div', { class: 'so-acts' }, btn(blocked ? '' : 'danger', 'eyeoff', blocked ? 'Remove from Blocklist' : 'Add to Blocklist', function () {
        (blocked ? A.call('DELETE', '/blocklist/' + t.id + '?mediaType=' + mt) : A.call('POST', '/blocklist', { tmdbId: t.id, mediaType: mt, title: name })).then(function (r) {
          if (r.ok) { toast('success', blocked ? 'Removed from the blocklist.' : 'Added to the blocklist.'); reload(); } else toast('error', msg(r, 'That did not work.'));
        });
      })));
    }
    if (can([P.MANAGE_REQUESTS])) {
      box.appendChild(h('h4', { text: 'Advanced' }));
      if (mi.status !== 5 || mt === 'tv') {
        box.appendChild(h('button', { type: 'button', class: 'so-wide good' }, K.icon('check'), mt === 'tv' ? 'Mark All Seasons as Available' : 'Mark as Available'));
        box.lastChild.addEventListener('click', function () { act('POST', '/media/' + t.id + '/available?mediaType=' + mt, 'Marked as available.'); });
      }
      var clear = h('button', { type: 'button', class: 'so-wide bad' }, K.icon('stack'), 'Clear Data');
      clear.addEventListener('click', function () {
        if (!clear.dataset.armed) { clear.dataset.armed = '1'; clear.lastChild.textContent = 'Are you sure?'; return; }
        act('DELETE', '/media/' + t.id + '?mediaType=' + mt, 'Data cleared.');
      });
      box.appendChild(clear);
      box.appendChild(h('p', { class: 'so-note', text: '* This will irreversibly remove all data for this ' + (mt === 'tv' ? 'series' : 'movie') + ', including any requests. If this item exists in your media library, the media information will be recreated during the next scan.' }));
    }
    document.body.appendChild(overlay);
  }

  // ---- the action row under the title ----
  // Returns an array of nodes; `refresh` re-renders the title page after a change.
  function actions(t, mt, refresh) {
    var out = [], mi = t.mediaInfo || null, status = mi ? mi.status : 0, name = t.title || t.name;
    var isTv = mt === 'tv';

    if (mi && mi.mediaUrl) {
      var srv = mi.mediaServer === 'jellyfin' ? 'Jellyfin' : mi.mediaServer === 'emby' ? 'Emby' : 'Plex';
      out.push(h('a', { class: 'dc-btn play', href: mi.mediaUrl, target: '_blank', rel: 'noreferrer noopener' }, K.icon('right'), h('span', { text: 'Play on ' + srv })));
    }

    // watchlist star
    if (can([P.REQUEST, P.REQUEST_MOVIE, P.REQUEST_TV], true) || window.App && window.App.me) {
      var on = !!t.onUserWatchlist;
      var star = btn(on ? 'primary' : '', 'star', '', function () {
        star.disabled = true;
        (on ? A.call('DELETE', '/watchlist/' + t.id + '?mediaType=' + mt) : A.call('POST', '/watchlist', { tmdbId: t.id, mediaType: mt, title: name })).then(function (r) {
          if (r.ok) { toast('success', on ? 'Removed from your watchlist.' : 'Added to your watchlist.'); t.onUserWatchlist = !on; refresh(); }
          else { star.disabled = false; toast('error', msg(r, 'The watchlist could not be updated.')); }
        });
      }, on ? 'Remove From Watchlist' : 'Add To Watchlist');
      out.push(star);
    }

    // request
    var wantMovie = !isTv && canAny([P.REQUEST, P.REQUEST_MOVIE]), wantTv = isTv && canAny([P.REQUEST, P.REQUEST_TV]);
    if ((wantMovie || wantTv) && status !== 6) {
      if (!mi || status === 1 || status === 7) out.push(btn('primary', 'plus', 'Request', function () { requestModal(t, mt, refresh); }));
      else if (isTv && status === 4) out.push(btn('primary', 'plus', 'Request More', function () { requestModal(t, mt, refresh); }));
    }

    // approve / decline for managers when a request is waiting
    if (mi && can([P.MANAGE_REQUESTS])) {
      (mi.requests || []).filter(function (r) { return r.status === 1; }).slice(0, 1).forEach(function (r) {
        out.push(btn('primary', 'check', 'Approve', function () { A.call('POST', '/request/' + r.id + '/approve').then(function (x) { if (x.ok) { toast('success', 'Request approved.'); refresh(); } else toast('error', msg(x, 'That did not work.')); }); }));
        out.push(btn('danger', 'x', 'Decline', function () { A.call('POST', '/request/' + r.id + '/decline').then(function (x) { if (x.ok) { toast('success', 'Request declined.'); refresh(); } else toast('error', msg(x, 'That did not work.')); }); }));
      });
    }

    // report an issue
    // As in Seerr, only a title that is in the library can be reported: Available, or a series that is partly available.
    if (mi && (status === 5 || (isTv && status === 4)) && canAny([P.CREATE_ISSUES, P.MANAGE_ISSUES])) out.push(btn('warning icon', 'warn', '', function () { issueModal(t, mt, refresh); }, 'Report an Issue'));

    // manage
    if (can([P.MANAGE_REQUESTS]) || canAny([P.MANAGE_ISSUES]) || can([P.MANAGE_BLOCKLIST])) out.push(btn('icon', 'cog', '', function () { slideOver(t, mt, refresh); }, 'Manage ' + (isTv ? 'Series' : 'Movie')));
    if (wantsManage() && (can([P.MANAGE_REQUESTS]) || canAny([P.MANAGE_ISSUES]) || can([P.MANAGE_BLOCKLIST]))) setTimeout(function () { if (wantsManage()) slideOver(t, mt, refresh); }, 0);
    return out;
  }

  // Request button for the tile hover overlay. The series modal needs the season list, so fetch the title first.
  function canRequest(mt) { return mt === 'tv' ? canAny([P.REQUEST, P.REQUEST_TV]) : canAny([P.REQUEST, P.REQUEST_MOVIE]); }
  function quick(it, mt, done) {
    var name = it.title || it.name;
    if (mt !== 'tv') { requestModal({ id: it.id, title: name }, mt, done); return; }
    A.call('GET', '/tv/' + it.id).then(function (r) { if (r.ok) requestModal(r.data, mt, done); else toast('error', 'This series could not be loaded.'); });
  }

  window.Requests = { profilePicker: profilePicker, actions: actions, canRequest: canRequest, quick: quick };
})();
