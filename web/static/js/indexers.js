// The Indexers page: the Torznab and Newznab indexers Castrarium searches, and a search box that asks all of them.
// Written for Castrarium. An indexer is any Torznab or Newznab address, including the ones Prowlarr and Jackett show.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  var TYPES = [['search', 'Everything'], ['movie', 'Movies'], ['tv', 'TV'], ['music', 'Music'], ['book', 'Books']];
  var MODE_NAMES = { search: 'Text search', tvsearch: 'TV', movie: 'Movies', music: 'Music', book: 'Books' };
  var STATUS = { ok: ['success', 'Working'], untested: ['default', 'Not tested'], failing: ['warning', 'Failing'], paused: ['danger', 'Paused'], off: ['default', 'Off'] };

  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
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
  function select(options, value) {
    var s = h('select', {});
    options.forEach(function (o) { var e = h('option', { value: o[0], text: o[1] }); if (o[0] === value) e.selected = true; s.appendChild(e); });
    return s;
  }
  function statusBadge(x) {
    var s = STATUS[x.status] || STATUS.untested;
    var b = K.badge(s[0], s[1]);
    if (x.lastError && x.status !== 'ok') b.title = x.lastError;
    return b;
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page ix-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Indexers' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'Add a Torznab (torrents) or Newznab (usenet) address, including the ones Prowlarr and Jackett show for their indexers, or a site from the definitions list. Test it, then search across all of them below.' }));

    var listBox = h('div', {});
    var testAll = h('button', { class: 'k-btn', type: 'button', onclick: runAll }, 'Test all');
    var addBtn = h('button', { class: 'k-btn primary', type: 'button', onclick: function () { edit(null); } }, K.icon('plus'), 'Add indexer');
    wrap.appendChild(h('div', { class: 'ix-bar' }, addBtn, testAll));
    wrap.appendChild(listBox);

    var q = h('input', { type: 'text', class: 'ix-q', placeholder: 'Search for a release', maxlength: 200, spellcheck: 'false' });
    var type = select(TYPES, 'search');
    var catSel = h('select', { 'aria-label': 'Category' }, h('option', { value: '', text: 'All categories' }));
    A.call('GET', '/indexers/categories').then(function (r) { if (r.ok) r.data.forEach(function (c) { catSel.appendChild(h('option', { value: String(c.id), text: (c.id % 1000 ? '\u00a0\u00a0' : '') + c.name })); }); });
    var go = h('button', { class: 'k-btn primary', type: 'button', onclick: search }, K.icon('search'), 'Search');
    var resultBox = h('div', {});
    q.addEventListener('keydown', function (e) { if (e.key === 'Enter') search(); });
    wrap.appendChild(h('h2', { class: 'ix-h2', text: 'Search' }));
    wrap.appendChild(h('div', { class: 'ix-search' }, q, type, catSel, go));
    wrap.appendChild(resultBox);

    var rows = [];

    function refresh() {
      return A.call('GET', '/indexers').then(function (r) {
        listBox.textContent = '';
        if (!r.ok) { listBox.appendChild(K.alert('error', msg(r, 'The indexers could not be read.'))); return; }
        rows = r.data || [];
        testAll.disabled = go.disabled = !rows.length;
        if (!rows.length) {
          listBox.appendChild(h('div', { class: 'lb-empty' }, K.icon('search'), h('p', { text: 'No indexers yet. Add one to start searching.' })));
          return;
        }
        var t = h('table', { class: 'lb-table ix-table' }, h('thead', {}, h('tr', {},
          h('th', { text: 'Name' }), h('th', { text: 'Type' }), h('th', { text: 'Address' }), h('th', { text: 'Priority' }), h('th', { text: 'Offers' }), h('th', { text: 'Status' }), h('th', {}))));
        var tb = h('tbody');
        rows.forEach(function (x) {
          var offers = x.caps ? x.caps.modes.map(function (m) { return MODE_NAMES[m] || m; }).join(', ') : '—';
          var testBtn = h('button', { class: 'k-btn', type: 'button', onclick: function () { testOne(x, testBtn); } }, 'Test');
          tb.appendChild(h('tr', {},
            h('td', { text: x.name }),
            h('td', { text: x.protocol === 'newznab' ? 'Usenet' : x.protocol === 'cardigann' ? 'Site' : 'Torrent' }),
            h('td', { class: 'lb-path', text: x.baseUrl || (x.protocol === 'cardigann' ? x.definitionId : '') }),
            h('td', { text: String(x.priority) }),
            h('td', { text: offers }),
            h('td', {}, statusBadge(x), x.lastError && x.status !== 'ok' ? h('div', { class: 'dc-sub ix-err', text: x.lastError }) : null, x.browserSession ? h('div', { class: 'dc-sub', text: 'Browser session saved' + (x.browserSession.indexOf('0001') === 0 ? '' : ' ' + new Date(x.browserSession).toLocaleDateString()) }) : null),
            h('td', { class: 'fd-acts' }, testBtn, x.protocol === 'cardigann' ? h('button', { class: 'k-btn', type: 'button', title: 'Open a real browser on this site to solve a check or sign in by hand', onclick: function () { solveInBrowser(x); } }, 'Solve in browser') : null, h('button', { class: 'k-btn', type: 'button', onclick: function () { edit(x); } }, 'Edit'),
              K.confirmButton({ icon: 'trash', text: 'Delete', onConfirm: function () { remove(x); } }))));
        });
        t.appendChild(tb); listBox.appendChild(h('div', { class: 'lb-table-wrap' }, t));
      });
    }

    // Solve in browser: a live picture of a real browser (Locksmith) on the site, driven by the mouse and keyboard here.
    // Done keeps the cookies it earned with the indexer; Cancel throws the session away.
    function solveInBrowser(x) {
      var sess = null, done = false, alive = true, queue = [], sending = false, lastMove = 0, down = false;
      var status = h('div', { class: 'dc-sub', text: 'Starting the browser…' });
      var img = h('img', { class: 'ix-live', alt: 'The browser', tabindex: '0', draggable: 'false' });
      img.style.cssText = 'width:100%;max-width:1280px;border:1px solid var(--border,#888);background:#111;cursor:default;outline:none;display:block';
      var box = h('div', {}, h('p', { class: 'dc-sub', text: 'This is a real browser running next to Castrarium, opened on ' + x.name + '\'s own site. Solve the check (or sign in) in the picture as you would in any browser, then press Done. The cookies it earns are kept with this indexer, sealed like a password.' }), img, status);
      var mo = K.modal({ title: 'Solve in browser: ' + x.name, okText: 'Done', cancelText: 'Cancel', body: box, noBackdropClose: true, okDisabled: true,
        onOk: function () {
          mo.busy(true);
          done = true;
          A.call('POST', base() + '/finish').then(function (r) {
            mo.busy(false);
            if (!r.ok) { done = false; status.textContent = msg(r, 'Could not finish the session.'); return; }
            mo.close();
            toast(r.data.saved ? 'success' : 'warning', r.data.saved ? 'Browser session saved (' + r.data.cookies + ' cookies). Testing ' + x.name + '…' : (r.data.message || 'Nothing was saved.'));
            refresh().then(function () { return r.data.saved ? testOne(x) : null; }).then(refresh);
          });
        },
        onClose: function () {
          alive = false;
          if (sess && !done) A.call('DELETE', base());
        } });
      function base() { return '/indexers/' + x.id + '/interactive/' + sess; }
      function flush() {
        if (sending || !queue.length || !sess) return;
        sending = true;
        var batch = queue.splice(0, 40);
        A.call('POST', base() + '/input', { events: batch }).then(function (r) {
          sending = false;
          if (!r.ok && r.status === 404) { over('The session is over (it timed out). Close this and start again.'); return; }
          flush();
        });
      }
      function send(ev) { queue.push(ev); flush(); }
      function over(text) { alive = false; status.textContent = text; mo.disable(true); }
      function pos(e) {
        var r = img.getBoundingClientRect();
        return { x: Math.round((e.clientX - r.left) / r.width * sess_w), y: Math.round((e.clientY - r.top) / r.height * sess_h) };
      }
      var sess_w = 1280, sess_h = 800;
      img.addEventListener('mousedown', function (e) { e.preventDefault(); img.focus(); down = true; var p = pos(e); send({ type: 'mouse_down', x: p.x, y: p.y, button: e.button === 2 ? 'right' : e.button === 1 ? 'middle' : 'left' }); });
      img.addEventListener('mouseup', function (e) { e.preventDefault(); down = false; send({ type: 'mouse_up', button: e.button === 2 ? 'right' : e.button === 1 ? 'middle' : 'left' }); });
      img.addEventListener('mousemove', function (e) { var n = Date.now(); if (n - lastMove < 60) return; lastMove = n; var p = pos(e); send({ type: 'mouse_move', x: p.x, y: p.y }); });
      img.addEventListener('contextmenu', function (e) { e.preventDefault(); });
      img.addEventListener('wheel', function (e) { e.preventDefault(); send({ type: 'wheel', deltaX: e.deltaX, deltaY: e.deltaY }); }, { passive: false });
      img.addEventListener('keydown', function (e) { if (e.ctrlKey || e.metaKey) return; e.preventDefault(); send({ type: 'key_down', key: e.key }); });
      img.addEventListener('keyup', function (e) { if (e.ctrlKey || e.metaKey) return; e.preventDefault(); send({ type: 'key_up', key: e.key }); });
      img.addEventListener('paste', function (e) { e.preventDefault(); var t = (e.clipboardData || window.clipboardData).getData('text'); if (t) send({ type: 'type', text: t }); });
      var tick = 0, fails = 0;
      function frames() {
        if (!alive) return;
        // The page's security policy allows images from this address but not from blob: URLs, so the picture is loaded
        // from the frame address itself (a new query each time, so it is never cached).
        img.onload = function () { fails = 0; setTimeout(frames, 200); };
        img.onerror = function () {
          if (!alive) return;
          fetch('/api/v1' + base() + '/frame?n=' + (++tick), { credentials: 'same-origin', cache: 'no-store' }).then(function (r) {
            if (r.status === 404) { over('The session is over (it timed out, or it was finished).'); return; }
            if (++fails > 20) { over('The browser stopped answering.'); return; }
            setTimeout(frames, 1000);
          }).catch(function () { setTimeout(frames, 1000); });
        };
        img.src = '/api/v1' + base() + '/frame?n=' + (++tick);
      }
      A.call('POST', '/indexers/' + x.id + '/interactive').then(function (r) {
        if (!r.ok) { over(msg(r, 'The browser could not be started.')); return; }
        sess = r.data.session; sess_w = r.data.width; sess_h = r.data.height;
        status.textContent = 'Click in the picture to use it. The session ends after ' + Math.round(r.data.idleSeconds / 60) + ' minutes without activity, or ' + Math.round(r.data.maxSeconds / 60) + ' minutes in all.';
        mo.disable(false);
        if (!alive) { A.call('DELETE', base()); return; }
        frames();
      });
    }

    function testOne(x, btn) {
      if (btn) btn.disabled = true;
      return A.call('POST', '/indexers/' + x.id + '/test').then(function (r) {
        if (btn) btn.disabled = false;
        if (!r.ok) { toast('error', msg(r, 'The test could not be run.')); return false; }
        if (r.data.ok) toast('success', x.name + ' works.'); else toast('error', x.name + ': ' + (r.data.error || 'the test failed.'));
        return r.data.ok;
      });
    }
    function runAll() {
      testAll.disabled = true;
      var chain = Promise.resolve(), good = 0;
      rows.filter(function (x) { return x.enabled; }).forEach(function (x) { chain = chain.then(function () { return testOne(x).then(function (ok) { if (ok) good++; }); }); });
      chain.then(refresh).then(function () { testAll.disabled = !rows.length; });
    }
    function remove(x) {
      A.call('DELETE', '/indexers/' + x.id).then(function (r) {
        if (!r.ok) { toast('error', msg(r, 'Could not delete this indexer.')); return; }
        toast('success', x.name + ' deleted.'); refresh();
      });
    }

    // add or edit one indexer: a Torznab/Newznab address, or a site definition with its own settings
    function edit(x) {
      var name = h('input', { type: 'text', maxlength: 64, value: x ? x.name : '', placeholder: 'My indexer' });
      var proto = select([['torznab', 'Torznab (torrents)'], ['newznab', 'Newznab (usenet)'], ['cardigann', 'Site definition']], x ? x.protocol : 'torznab');
      var url = h('input', { type: 'text', value: x ? x.baseUrl : '', placeholder: 'http://prowlarr:9696/1/api', spellcheck: 'false' });
      var key = h('input', { type: 'password', autocomplete: 'off', placeholder: x && x.hasApiKey ? 'Unchanged' : '' });
      var clear = h('input', { type: 'checkbox', class: 'k-check' });
      var prio = h('input', { type: 'number', min: 1, max: 50, value: x ? x.priority : 25 });
      var qlim = h('input', { type: 'number', min: 0, max: 100000, value: x ? (x.queryLimit || 0) : 0 });
      var on = h('input', { type: 'checkbox', class: 'k-check' }); on.checked = x ? x.enabled : true;
      var err = h('div', { class: 'k-error', hidden: true });
      var defSel = h('select', {});
      var defInfo = h('div', { class: 'dc-sub' });
      var defFields = h('div', {});
      var siteUrl = h('input', { type: 'text', value: x && x.protocol === 'cardigann' ? x.baseUrl : '', placeholder: 'Leave empty to use the first address that works', spellcheck: 'false' });
      var defs = [], inputs = {};
      var rowTorz = [K.row('Address', h('div', {}, url, h('div', { class: 'dc-sub', text: 'The Torznab or Newznab API address of the indexer, as it is shown by Prowlarr, Jackett or the indexer itself.' }))),
        K.row('API key', h('div', {}, key, x && x.hasApiKey ? h('label', { class: 'ix-inline' }, clear, ' Remove the stored key') : null))];
      var rowDef = [K.row('Definition', h('div', {}, defSel, defInfo)), K.row('Site address', siteUrl)];
      var fieldsRow = K.row('Settings', defFields);
      var formBox = h('div', { class: 'lb-form fd-form' });

      function current() { return defs.filter(function (d) { return d.id === defSel.value; })[0]; }
      function drawFields() {
        defFields.textContent = ''; inputs = {};
        var d = current(); if (!d) return;
        defInfo.textContent = [d.type, d.language, d.description].filter(Boolean).join(' · ') + (d.type === 'private' ? ' — needs an account on the site.' : '') + (d.unverified ? ' — Unverified: this definition has not been checked against the live site, so it may not work.' : '');
        var had = (x && x.definitionId === d.id) ? x : null;
        d.settings.forEach(function (s) {
          var el;
          if (s.type === 'info') { defFields.appendChild(h('div', { class: 'dc-sub', text: s.label })); return; }
          if (s.type === 'select') {
            el = select(Object.keys(s.options || {}).map(function (k) { return [k, s.options[k]]; }), (had && had.settings && had.settings[s.name]) || s.default);
          } else if (s.type === 'checkbox') {
            el = h('input', { type: 'checkbox', class: 'k-check' }); el.checked = had && had.settings && had.settings[s.name] != null ? had.settings[s.name] === 'true' : s.default === 'true';
          } else {
            var secret = s.type === 'password' || /cookie|apikey/i.test(s.name);
            var isSet = had && had.secretsSet && had.secretsSet.indexOf(s.name) >= 0;
            el = h('input', { type: secret ? 'password' : 'text', autocomplete: 'off', spellcheck: 'false', value: secret ? '' : ((had && had.settings && had.settings[s.name]) || s.default || ''), placeholder: isSet ? 'Unchanged' : '' });
          }
          inputs[s.name] = { el: el, type: s.type };
          defFields.appendChild(K.row(s.label, el));
        });
        if (!d.settings.length) defFields.appendChild(h('div', { class: 'dc-sub', text: 'This site needs no account.' }));
      }
      function layout() {
        formBox.textContent = '';
        var cg = proto.value === 'cardigann';
        var rows = [K.row('Name', name), K.row('Type', proto)].concat(cg ? rowDef.concat([fieldsRow]) : rowTorz);
        rows.push(K.row('Priority', h('div', {}, prio, h('div', { class: 'dc-sub', text: '1 to 50. When two indexers offer the same release, the lower number is kept.' }))), K.row('Query Limit', h('div', {}, qlim, h('div', { class: 'dc-sub', text: 'The most searches this indexer is asked per hour, so searches from the title pages cannot use up its allowance. 0 means no limit.' }))), K.row('Enabled', on), err);
        rows.forEach(function (r) { formBox.appendChild(r); });
        if (cg && !defs.length) defInfo.textContent = 'Loading the definitions…';
      }
      proto.addEventListener('change', layout);
      defSel.addEventListener('change', drawFields);
      layout();
      A.call('GET', '/indexers/definitions').then(function (r) {
        if (!r.ok) { err.hidden = false; err.textContent = msg(r, 'The definitions could not be read.'); return; }
        defs = (r.data && r.data.definitions) || [];
        defSel.textContent = '';
        defs.forEach(function (d) { var o = h('option', { value: d.id, text: d.name + (d.unverified ? ' (unverified)' : '') }); if (x && x.definitionId === d.id) o.selected = true; defSel.appendChild(o); });
        if (!defs.length) defInfo.textContent = 'No definitions are installed yet. Put definition files (.yml) in the definitions folder of the config directory and restart.';
        else drawFields();
        var bad = (r.data && r.data.problems) || [];
        if (bad.length) defInfo.appendChild(h('div', { class: 'dc-sub ix-err', text: bad.length + ' definition file(s) could not be read: ' + bad[0] }));
      });
      var mo = K.modal({
        title: x ? 'Edit ' + x.name : 'Add an indexer', okText: x ? 'Save' : 'Add', body: formBox,
        onOk: function () {
          var payload = { name: name.value.trim(), protocol: proto.value, baseUrl: (proto.value === 'cardigann' ? siteUrl : url).value.trim(), priority: parseInt(prio.value, 10) || 25, queryLimit: Math.max(0, parseInt(qlim.value, 10) || 0), enabled: on.checked };
          if (proto.value === 'cardigann') {
            payload.definitionId = defSel.value; payload.settings = {};
            Object.keys(inputs).forEach(function (k) {
              var i = inputs[k];
              if (i.type === 'checkbox') payload.settings[k] = i.el.checked ? 'true' : 'false';
              else if (i.el.value.trim() !== '') payload.settings[k] = i.el.value.trim();
            });
          } else {
            if (key.value.trim()) payload.apiKey = key.value.trim(); else if (clear.checked) payload.apiKey = '';
          }
          err.hidden = true; mo.busy(true);
          A.call(x ? 'PUT' : 'POST', '/indexers' + (x ? '/' + x.id : ''), payload).then(function (r) {
            mo.busy(false);
            if (!r.ok) { err.hidden = false; err.textContent = msg(r, 'Could not save this indexer.'); return; }
            mo.close(); toast('success', 'Indexer saved.');
            // test it right away, so the page says whether the address and key work
            refresh().then(function () { return testOne(r.data); }).then(refresh);
          });
        }
      });
    }

    // search all enabled indexers
    function search() {
      var params = ['type=' + encodeURIComponent(type.value)];
      if (q.value.trim()) params.push('q=' + encodeURIComponent(q.value.trim()));
      if (catSel.value) params.push('cat=' + catSel.value);
      resultBox.textContent = ''; resultBox.appendChild(K.spinner()); go.disabled = true;
      A.call('GET', '/indexers/search?' + params.join('&')).then(function (r) {
        go.disabled = !rows.length;
        resultBox.textContent = '';
        if (!r.ok) { resultBox.appendChild(K.alert('error', msg(r, 'The search failed.'))); return; }
        var outs = r.data.indexers || [], res = r.data.results || [];
        var bad = outs.filter(function (o) { return o.error; });
        resultBox.appendChild(h('p', { class: 'dc-sub', text: res.length + (res.length === 1 ? ' result' : ' results') + ' from ' + (outs.length - bad.length) + ' of ' + outs.length + (outs.length === 1 ? ' indexer.' : ' indexers.') }));
        bad.forEach(function (o) { resultBox.appendChild(K.alert('warning', o.name + ': ' + o.error)); });
        if (!res.length) { if (!bad.length) resultBox.appendChild(h('div', { class: 'lb-empty' }, h('p', { text: 'Nothing found.' }))); return; }
        var t = h('table', { class: 'lb-table ix-table' }, h('thead', {}, h('tr', {},
          h('th', { text: 'Title' }), h('th', { text: 'Indexer' }), h('th', { text: 'Size' }), h('th', { text: 'Age' }), h('th', { text: 'Seeders' }), h('th', { text: 'Peers' }))));
        var tb = h('tbody');
        res.forEach(function (x) {
          var title = x.infoUrl && /^https?:/i.test(x.infoUrl) ? h('a', { href: x.infoUrl, target: '_blank', rel: 'noreferrer noopener', text: x.title }) : h('span', { text: x.title });
          tb.appendChild(h('tr', {},
            h('td', { class: 'ix-title' }, title, x.freeleech ? h('span', { class: 'k-badge success ix-free', text: 'Freeleech' }) : null),
            h('td', { text: x.indexer }), h('td', { text: size(x.size) }), h('td', { text: age(x.publishDate), title: x.publishDate }),
            h('td', { text: x.protocol === 'torznab' ? String(x.seeders) : '—' }), h('td', { text: x.protocol === 'torznab' ? String(x.peers) : '—' })));
        });
        t.appendChild(tb); resultBox.appendChild(h('div', { class: 'lb-table-wrap' }, t));
      });
    }

    refresh();
  }

  window.Indexers = { page: page };
})();
