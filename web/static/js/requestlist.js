// Requests page (/requests and /users/:id/requests). Layout and behaviour follow Seerr's RequestList.
// Requests are kept in Castrarium's own database; nothing is sent to Radarr or Sonarr.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  var KEY = 'rl-filter-settings';
  var FILTERS = [['all', 'All'], ['pending', 'Pending'], ['approved', 'Approved'], ['completed', 'Completed'], ['processing', 'Processing'], ['failed', 'Failed'], ['available', 'Available'], ['unavailable', 'Unavailable'], ['deleted', 'Deleted']];
  var SORTS = [['added', 'Most Recent'], ['modified', 'Last Modified']];
  var SIZES = [5, 10, 25, 50, 100];
  var P = { MANAGE_REQUESTS: 16, REQUEST_ADVANCED: 8192, REQUEST_VIEW: 16384 };

  function hasAny(bits) { var me = window.App && window.App.me; return !!me && window.Users.hasAny(me, bits); }
  function img(size, p) { return p ? '/imageproxy/tmdb/t/p/' + size + p : ''; }
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }

  function stored() {
    var s = {}; try { s = JSON.parse(localStorage.getItem(KEY) || '{}'); } catch (e) { /* ignore */ }
    return {
      filter: FILTERS.some(function (f) { return f[0] === s.currentFilter; }) ? s.currentFilter : 'pending',
      sort: s.currentSort === 'modified' ? 'modified' : 'added',
      dir: s.currentSortDirection === 'asc' ? 'asc' : 'desc',
      size: SIZES.indexOf(s.currentPageSize) >= 0 ? s.currentPageSize : 10
    };
  }
  function save(st) { localStorage.setItem(KEY, JSON.stringify({ currentFilter: st.filter, currentMediaType: st.mediaType, currentSort: st.sort, currentSortDirection: st.dir, currentPageSize: st.size })); }

  var RTF = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });
  function ago(s) {
    var d = (new Date(s).getTime() - Date.now()) / 1000, a = Math.abs(d);
    if (a < 60) return RTF.format(Math.round(d), 'second');
    if (a < 3600) return RTF.format(Math.round(d / 60), 'minute');
    if (a < 86400) return RTF.format(Math.round(d / 3600), 'hour');
    if (a < 2592000) return RTF.format(Math.round(d / 86400), 'day');
    if (a < 31536000) return RTF.format(Math.round(d / 2592000), 'month');
    return RTF.format(Math.round(d / 31536000), 'year');
  }

  function userLink(u) {
    var name = (u && (u.displayName || u.username)) || 'Unknown';
    if (!u) return h('span', { text: name });
    return h('a', { class: 'rl-user', href: '#/users/' + u.id }, K.avatar(u, 20), h('span', { text: name }));
  }
  function field(label, value) { return h('div', { class: 'rl-field' }, h('span', { class: 'l', text: label }), h('span', { class: 'v' }, value)); }

  // The status badge, in Seerr's order of checks (RequestItem and StatusBadge): declined, failed, a pending request whose
  // title was deleted, then the title's own status. Failed and "Pending (deleted)" link to the title's Manage panel for
  // everyone; the other badges link there for people who manage requests.
  // What is downloading for the request's title (media.downloadStatus, from the downloads table): the progress over all of
  // them, a tooltip line each, and for a series an S1E3 chip each (S1 for a season pack), as Seerr's StatusBadge shows them.
  function downloads(r) {
    var list = r.media && r.media.downloadStatus || [];
    if (!list.length) return null;
    var size = 0, left = 0, chips = [], tip = [];
    list.forEach(function (d) {
      size += d.size || 0; left += d.sizeLeft || 0;
      tip.push(d.title + ' (' + d.status + ', ' + Math.round((d.progress || 0) * 100) + '%)');
      if (d.episode) chips.push('S' + d.episode.seasonNumber + (d.episode.episodeNumber ? 'E' + d.episode.episodeNumber : ''));
    });
    var shown = chips.slice(0, 5);
    if (chips.length > 5) shown.push('+' + (chips.length - 5));
    return { pct: size > 0 ? Math.round((size - left) * 100 / size) : null, tip: tip.join('\n'), chips: shown };
  }

  function statusBadge(r) {
    var ms = r.media ? r.media.status : 1, text, cls, link = false;
    if (r.status === 3) { text = 'Declined'; cls = 'bad'; }
    else if (r.status === 4) { text = 'Failed'; cls = 'bad'; link = true; }
    else if (r.status === 1 && ms === 7) { text = 'Pending'; cls = 'warn'; link = true; }
    else {
      var m = { 7: ['Deleted', 'bad'], 5: ['Available', 'ok'], 4: ['Partially Available', 'ok'], 3: ['Requested', 'info'], 2: ['Pending', 'warn'], 6: ['Blocklisted', 'bad'] }[ms];
      if (!m) return h('span', {});
      text = m[0]; cls = m[1]; link = hasAny([P.MANAGE_REQUESTS]);
    }
    var dl = r.status === 2 ? downloads(r) : null;
    if (dl) { text = 'Processing' + (dl.pct !== null ? ' ' + dl.pct + '%' : ''); cls = 'info'; }
    var b = h('span', { class: 'mp-badge ' + cls, text: text, title: dl ? dl.tip : '' });
    if (dl && dl.chips.length) b = h('span', { class: 'rl-dl' }, b, h('span', { class: 'chips' }, dl.chips.map(function (c) { return h('span', { class: 'mp-count', text: c }); })));
    if (link) return h('a', { href: '#/' + r.type + '/' + r.media.tmdbId + '?manage=1', title: 'Manage ' + (r.type === 'tv' ? 'Series' : 'Movie') }, b);
    return b;
  }

  function item(r, ctx, eager) {
    var me = window.App.me, M = hasAny([P.MANAGE_REQUESTS]), owner = r.requestedBy && r.requestedBy.id === me.id;
    var tmdb = r.media.tmdbId, kind = r.type;
    var card = h('div', { class: 'rl-item ph' });
    function fetchTitle() { A.call('GET', '/' + kind + '/' + tmdb).then(function (x) { paint(x.ok ? x.data : null); }); }
    var obs = new IntersectionObserver(function (es) {
      if (!es[0].isIntersecting) return; obs.disconnect(); fetchTitle();
    }, { rootMargin: '200px' });
    if (eager) fetchTitle(); else setTimeout(function () { obs.observe(card); }, 0); // later rows load as they scroll into view

    function refresh() { ctx.reload(); window.dispatchEvent(new Event('requests:changed')); }
    function act(btn, method, path, fail) {
      btn.disabled = true;
      return A.call(method, path).then(function (x) { if (x.ok) refresh(); else { btn.disabled = false; toast('error', msg(x, fail)); } });
    }

    function paint(t) {
      card.classList.remove('ph');
      card.textContent = '';
      var name = t ? (t.title || t.name) : 'Unknown Title';
      var year = t ? (t.releaseDate || t.firstAirDate || '').slice(0, 4) : '';
      if (t && t.backdropPath) card.appendChild(h('div', { class: 'rl-bd', style: 'background-image:url(' + img('w1280', t.backdropPath) + ')' }));
      var poster = t && t.posterPath ? h('img', { src: img('w300', t.posterPath), alt: '' }) : h('div', { class: 'np' }, K.icon('inbox'));
      var seasons = kind === 'tv' && (r.seasons || []).length ? h('div', { class: 'rl-seasons' }, h('span', { class: 'l', text: r.seasons.length === 1 ? 'Season' : 'Seasons' }),
        h('span', { class: 'chips' }, r.seasons.map(function (s) { return h('span', { class: 'mp-count', text: s.seasonNumber === 0 ? 'Specials' : String(s.seasonNumber) }); }))) : null;
      var colA = h('div', { class: 'rl-a' }, h('a', { class: 'rl-poster', href: '#/' + kind + '/' + tmdb }, poster),
        h('div', { class: 'rl-title' }, year ? h('div', { class: 'y', text: year }) : null, h('a', { href: '#/' + kind + '/' + tmdb, text: name }), seasons));

      var fields = h('div', { class: 'rl-b' }, field('Status', statusBadge(r)));
      if (M || hasAny([P.REQUEST_VIEW])) fields.appendChild(field('Requested', [ago(r.createdAt) + ' by ', userLink(r.requestedBy)]));
      else fields.appendChild(field('Requested', ago(r.createdAt)));
      if (r.modifiedBy) fields.appendChild(field('Modified', [ago(r.updatedAt) + ' by ', userLink(r.modifiedBy)]));
      if (r.profileName) fields.appendChild(field('Profile', r.profileName));

      var acts = h('div', { class: 'rl-c' });
      if (r.status === 4 && M) {
        var retry = h('button', { type: 'button', class: 'rl-btn primary' }, K.icon('clock'), 'Retry');
        retry.addEventListener('click', function () { retry.lastChild.textContent = 'Retrying…'; act(retry, 'POST', '/request/' + r.id + '/retry', 'Something went wrong while retrying the request.'); });
        acts.appendChild(retry);
      }
      if (r.status !== 1 && M) {
        var del = K.confirmButton({ text: 'Delete Request', icon: 'trash', onConfirm: function () { act(del, 'DELETE', '/request/' + r.id, 'The request could not be deleted.'); } });
        del.classList.add('rl-btn'); acts.appendChild(del);
      }
      if (r.status === 1 && M) {
        var row = h('div', { class: 'rl-pair' });
        var ap = h('button', { type: 'button', class: 'rl-btn ok' }, K.icon('check'), 'Approve'), de = h('button', { type: 'button', class: 'rl-btn bad' }, K.icon('x'), 'Decline');
        [[ap, 'approve'], [de, 'decline']].forEach(function (p) {
          p[0].addEventListener('click', function () { ap.disabled = de.disabled = true; A.call('POST', '/request/' + r.id + '/' + p[1]).then(function (x) { if (x.ok) refresh(); else { ap.disabled = de.disabled = false; toast('error', msg(x, 'Something went wrong while modifying the request.')); } }); });
        });
        row.appendChild(ap); row.appendChild(de); acts.appendChild(row);
      }
      if (r.status === 1 && (M || (owner && (kind === 'tv' || hasAny([P.REQUEST_ADVANCED]))))) {
        var ed = h('button', { type: 'button', class: 'rl-btn primary' }, K.icon('pencil'), 'Edit Request');
        ed.addEventListener('click', function () { editModal(r, t, refresh); });
        acts.appendChild(ed);
      }
      if (r.status === 1 && !M && owner) {
        var cancel = K.confirmButton({ text: 'Cancel Request', icon: 'x', onConfirm: function () { act(cancel, 'DELETE', '/request/' + r.id, 'The request could not be canceled.'); } });
        cancel.classList.add('rl-btn'); acts.appendChild(cancel);
      }
      card.appendChild(h('div', { class: 'rl-row' }, colA, fields, acts));
    }
    return card;
  }

  // ---- edit modal: no server fields, as without Radarr/Sonarr in Seerr ----
  function editModal(r, t, done) {
    var M = hasAny([P.MANAGE_REQUESTS]), me = window.App.me, owner = r.requestedBy && r.requestedBy.id === me.id;
    var kind = r.type, name = t ? (t.title || t.name) : 'Unknown Title';
    var body = h('div', {}), boxes = [];
    body.appendChild(h('p', { text: owner ? 'Your request is pending approval.' : ((r.requestedBy && r.requestedBy.displayName) || 'This user') + "'s request is pending approval." }));
    if (kind === 'tv' && t) {
      var have = {}; (r.seasons || []).forEach(function (s) { have[s.seasonNumber] = 1; });
      var list = (t.seasons || []).filter(function (s) { return s.seasonNumber !== 0 && s.episodeCount !== 0; });
      var all = h('input', { type: 'checkbox' });
      body.appendChild(h('label', { class: 'rq-row head' }, all, h('span', { text: 'Season' }), h('span', { class: 'rq-ep', text: '# of Episodes' })));
      list.forEach(function (s) {
        var cb = h('input', { type: 'checkbox', checked: !!have[s.seasonNumber] }); boxes.push({ n: s.seasonNumber, cb: cb });
        cb.addEventListener('change', function () { all.checked = boxes.every(function (x) { return x.cb.checked; }); });
        body.appendChild(h('label', { class: 'rq-row' }, cb, h('span', { text: s.seasonNumber === 0 ? 'Specials' : 'Season ' + s.seasonNumber }), h('span', { class: 'rq-ep', text: String(s.episodeCount) })));
      });
      all.checked = boxes.length > 0 && boxes.every(function (x) { return x.cb.checked; });
      all.addEventListener('change', function () { boxes.forEach(function (x) { x.cb.checked = all.checked; }); });
    }
    var picker = window.Requests && window.Requests.profilePicker(kind, r.profileId || 0); if (picker) body.appendChild(picker.el);
    var m;
    function selected() { return boxes.filter(function (x) { return x.cb.checked; }).map(function (x) { return x.n; }).sort(function (a, b) { return a - b; }); }
    function cancelReq(mm) {
      A.call('DELETE', '/request/' + r.id).then(function (x) { if (x.ok) { toast('success', 'Request for ' + name + ' canceled.'); mm.close(); done(); } else { mm.busy(false); toast('error', msg(x, 'The request could not be canceled.')); } });
    }
    var tvEmpty = function () { return kind === 'tv' && boxes.length && !selected().length; };
    var label = function () { return tvEmpty() ? 'Cancel Request' : M ? 'Approve Request' : hasAny([P.REQUEST_ADVANCED]) || kind === 'tv' ? 'Edit Request' : 'Cancel Request'; };
    m = K.modal({ title: kind === 'tv' ? 'Pending Request' : 'Pending Movie Request', subTitle: name, body: body, okText: label(), cancelText: 'Close',
      okClass: label() === 'Approve Request' ? 'primary' : label() === 'Cancel Request' ? 'danger' : 'primary',
      onOk: function (mm) {
        var l = label(); mm.busy(true);
        if (l === 'Cancel Request') return cancelReq(mm);
        var payload = { mediaType: kind }; if (kind === 'tv') payload.seasons = selected();
        if (picker && picker.value() && picker.value() !== (r.profileId || 0)) payload.profileId = picker.value();
        A.call('PUT', '/request/' + r.id, payload).then(function (x) {
          if (x.status === 202) { mm.busy(false); toast('info', 'All of the selected seasons are already requested or available.'); return; }
          if (!x.ok) { mm.busy(false); toast('error', msg(x, 'Something went wrong while editing the request.')); return; }
          if (l !== 'Approve Request') { toast('success', 'Request for ' + name + ' edited successfully!'); mm.close(); done(); return; }
          A.call('POST', '/request/' + r.id + '/approve').then(function (y) {
            if (y.ok) { toast('success', 'Request for ' + name + ' approved!'); mm.close(); done(); } else { mm.busy(false); toast('error', msg(y, 'Something went wrong while editing the request.')); }
          });
        });
      } });
    body.addEventListener('change', function () { m.okBtn.textContent = label(); m.okBtn.className = 'k-btn ' + (label() === 'Cancel Request' ? 'danger' : 'primary'); });
    // Seerr's movie dialog has a second, red Cancel Request button for the requester who may edit; the series dialog has none
    if (kind === 'movie' && owner && (M || hasAny([P.REQUEST_ADVANCED]))) {
      var c = h('button', { class: 'k-btn danger', type: 'button', text: 'Cancel Request' });
      c.addEventListener('click', function () { m.busy(true); cancelReq(m); });
      m.cancelBtn.parentNode.insertBefore(c, m.cancelBtn);
    }
  }

  // opts: {userId, userName}
  // The buttons of Seerr's RequestCard (the Discover "Recent Requests" row), who sees which: Retry (failed, manage),
  // Approve and Decline (pending, manage), Edit (pending, the owner without manage, series or advanced request) and
  // Cancel (pending, the owner without manage). Same calls and the same edit window as the Requests page.
  // done(removed) is called after a change; removed is true when the request is gone.
  function cardActions(r, t, done) {
    var me = window.App.me, M = hasAny([P.MANAGE_REQUESTS]), owner = r.requestedBy && r.requestedBy.id === me.id;
    var box = h('div', { class: 'rc-acts' });
    function changed(removed) { window.dispatchEvent(new Event('requests:changed')); done(removed); }
    function call(btns, method, path, fail, removed) {
      btns.forEach(function (b) { b.disabled = true; });
      return A.call(method, path).then(function (x) {
        if (x.ok) changed(removed); else { btns.forEach(function (b) { b.disabled = false; }); toast('error', msg(x, fail)); }
      });
    }
    function btn(cls, icon, text, tip) {
      var b = h('button', { type: 'button', class: 'rc-btn ' + cls, title: tip || text }, K.icon(icon), h('span', { text: text }));
      return b;
    }
    if (r.status === 4 && M) {
      var retry = btn('primary', 'clock', 'Retry');
      retry.addEventListener('click', function () { retry.lastChild.textContent = 'Retrying…'; call([retry], 'POST', '/request/' + r.id + '/retry', 'Something went wrong while retrying the request.', false); });
      box.appendChild(retry);
    }
    if (r.status === 1 && M) {
      var ap = btn('ok', 'check', 'Approve', 'Approve Request'), de = btn('bad', 'x', 'Decline', 'Decline Request');
      ap.addEventListener('click', function () { call([ap, de], 'POST', '/request/' + r.id + '/approve', 'Something went wrong while modifying the request.', false); });
      de.addEventListener('click', function () { call([ap, de], 'POST', '/request/' + r.id + '/decline', 'Something went wrong while modifying the request.', false); });
      box.appendChild(ap); box.appendChild(de);
    }
    if (r.status === 1 && !M && owner && (r.type === 'tv' || hasAny([P.REQUEST_ADVANCED]))) {
      var ed = btn('primary', 'pencil', 'Edit', 'Edit Request');
      ed.addEventListener('click', function () { editModal(r, t, function () { changed(false); }); });
      box.appendChild(ed);
    }
    if (r.status === 1 && !M && owner) {
      var cn = btn('bad', 'x', 'Cancel', 'Cancel Request');
      cn.addEventListener('click', function () { call([cn], 'DELETE', '/request/' + r.id, 'The request could not be canceled.', true); });
      box.appendChild(cn);
    }
    return box;
  }

  // Seerr's card for a request whose title could not be read ("Movie Not Found"): managers may delete it.
  function deleteAction(r, done) {
    if (!hasAny([P.MANAGE_REQUESTS]) || !r.media || !r.media.id) return null;
    var b = h('button', { type: 'button', class: 'rc-btn bad', title: 'Delete Request' }, K.icon('trash'), h('span', { text: 'Delete' }));
    b.addEventListener('click', function () {
      b.disabled = true;
      A.call('DELETE', '/request/' + r.id).then(function (x) {
        if (x.ok) { window.dispatchEvent(new Event('requests:changed')); done(true); } else { b.disabled = false; toast('error', msg(x, 'The request could not be deleted.')); }
      });
    });
    return b;
  }

  function page(container, opts) {
    opts = opts || {};
    var st = stored(); st.mediaType = 'all';
    var q = (location.hash.split('?')[1] || '').split('&').reduce(function (o, p) { if (p) { var kv = p.split('='); o[kv[0]] = decodeURIComponent(kv[1] || ''); } return o; }, {});
    if (FILTERS.some(function (f) { return f[0] === q.filter; })) st.filter = q.filter;
    var pageNo = Math.max(1, parseInt(q.page, 10) || 1);
    K.setTitle(opts.userName ? 'Requests - ' + opts.userName : 'Requests');

    function sel(icon, id, options, val, onChange) {
      var s = h('select', { id: id }, options.map(function (o) { return h('option', { value: o[0], text: o[1], selected: String(o[0]) === String(val) }); }));
      s.addEventListener('change', function () { onChange(s.value); });
      return { box: h('div', { class: 'dc-group' }, h('span', { class: 'addon' }, K.icon(icon)), s), sel: s };
    }
    var dirBtn = h('button', { type: 'button', class: 'dc-dir', title: 'Toggle Sort Direction' }, K.icon(st.dir === 'asc' ? 'up' : 'down'));
    function resetPage() { pageNo = 1; var u = location.hash.split('?')[0]; history.replaceState(null, '', u + (q.filter ? '' : '')); save(st); load(); }
    var mt = sel('stack', 'mediaType', [['all', 'All'], ['movie', 'Movies'], ['tv', 'Series']], st.mediaType, function (v) { st.mediaType = v; resetPage(); });
    var fl = sel('funnel', 'filter', FILTERS, st.filter, function (v) { st.filter = v; resetPage(); });
    var so = sel('stack', 'sort', SORTS, st.sort, function (v) { st.sort = v; resetPage(); });
    dirBtn.addEventListener('click', function () { st.dir = st.dir === 'asc' ? 'desc' : 'asc'; dirBtn.textContent = ''; dirBtn.appendChild(K.icon(st.dir === 'asc' ? 'up' : 'down')); resetPage(); });
    var sortGroup = h('div', { class: 'dc-group sortg' }, h('span', { class: 'addon' }, K.icon('sortup')), so.sel, dirBtn);

    var head = h('div', { class: 'dc-top' }, h('h2', { class: 'dc-title' }, h('span', { class: 'g', text: 'Requests' }), opts.userName ? h('div', { class: 'dc-sub' }, h('a', { href: '#/users/' + opts.userId, text: opts.userName })) : null),
      h('div', { class: 'dc-controls' }, mt.box, fl.box, sortGroup));
    var list = h('div', { class: 'rl-list' }), foot = h('nav', { class: 'rl-foot', 'aria-label': 'Pagination' });
    var root = h('div', { class: 'dc-page' }, head, list, foot);
    container.textContent = ''; container.appendChild(root);
    var gen = 0;

    function load() {
      var g = ++gen; list.textContent = ''; foot.textContent = ''; list.appendChild(K.spinner());
      var url = '/request?' + ['take=' + st.size, 'skip=' + (pageNo - 1) * st.size, 'filter=' + st.filter, 'mediaType=' + st.mediaType, 'sort=' + st.sort, 'sortDirection=' + st.dir]
        .concat(opts.userId ? ['requestedBy=' + opts.userId] : []).join('&');
      A.call('GET', url).then(function (r) {
        if (g !== gen) return;
        list.textContent = '';
        if (!r.ok) { list.appendChild(h('div', { class: 'dc-none', text: msg(r, 'Something went wrong while loading requests.') })); return; }
        var res = r.data.results || [], info = r.data.pageInfo || {};
        if (!res.length) {
          var none = h('div', { class: 'rl-none' }, h('div', { class: 'dc-none', style: 'margin-top:64px', text: 'No results.' }));
          if (st.filter !== 'all' || st.mediaType !== 'all') {
            var b = h('button', { type: 'button', class: 'dc-btn primary', text: 'Show All Requests' });
            b.addEventListener('click', function () { st.filter = 'all'; st.mediaType = 'all'; fl.sel.value = 'all'; mt.sel.value = 'all'; resetPage(); });
            none.appendChild(h('div', { style: 'text-align:center;margin-top:16px' }, b));
          }
          list.appendChild(none);
        } else res.forEach(function (x, i) { list.appendChild(item(x, { reload: load }, i < 10)); });
        paintFoot(res.length, info);
      });
    }
    function go(n) { pageNo = n; var u = location.hash.split('?')[0]; history.replaceState(null, '', u + (n > 1 ? '?page=' + n : '')); window.scrollTo(0, 0); load(); }
    function paintFoot(n, info) {
      foot.textContent = '';
      var from = (pageNo - 1) * st.size + 1, to = n < st.size ? (pageNo - 1) * st.size + n : pageNo * st.size;
      var left = h('div', { class: 'rl-showing' }, n > 0 ? h('span', {}, 'Showing ', h('strong', { text: String(from) }), ' to ', h('strong', { text: String(to) }), ' of ', h('strong', { text: String(info.results || 0) }), ' results') : null);
      var size = h('select', {}, SIZES.map(function (s) { return h('option', { value: s, text: String(s), selected: s === st.size }); }));
      size.addEventListener('change', function () { st.size = +size.value; pageNo = 1; save(st); history.replaceState(null, '', location.hash.split('?')[0]); window.scrollTo(0, 0); load(); });
      var mid = h('div', { class: 'rl-size' }, 'Display ', size, ' results per page');
      var prev = h('button', { type: 'button', class: 'dc-btn', disabled: pageNo <= 1 }, K.icon('left'), 'Previous'), next = h('button', { type: 'button', class: 'dc-btn', disabled: (info.pages || 1) <= pageNo }, 'Next', K.icon('right'));
      prev.addEventListener('click', function () { go(pageNo - 1); }); next.addEventListener('click', function () { go(pageNo + 1); });
      foot.appendChild(left); foot.appendChild(mid); foot.appendChild(h('div', { class: 'rl-pn' }, prev, next));
    }
    load();
  }

  window.RequestList = { page: page, statusBadge: statusBadge, userLink: userLink, cardActions: cardActions, deleteAction: deleteAction };
})();
