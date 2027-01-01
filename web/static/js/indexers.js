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
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'Add a Torznab (torrents) or Newznab (usenet) address, including the ones Prowlarr and Jackett show for their indexers. Test it, then search across all of them below.' }));

    var listBox = h('div', {});
    var testAll = h('button', { class: 'k-btn', type: 'button', onclick: runAll }, 'Test all');
    var addBtn = h('button', { class: 'k-btn primary', type: 'button', onclick: function () { edit(null); } }, K.icon('plus'), 'Add indexer');
    wrap.appendChild(h('div', { class: 'ix-bar' }, addBtn, testAll));
    wrap.appendChild(listBox);

    var q = h('input', { type: 'text', class: 'ix-q', placeholder: 'Search for a release', maxlength: 200, spellcheck: 'false' });
    var type = select(TYPES, 'search');
    var go = h('button', { class: 'k-btn primary', type: 'button', onclick: search }, K.icon('search'), 'Search');
    var resultBox = h('div', {});
    q.addEventListener('keydown', function (e) { if (e.key === 'Enter') search(); });
    wrap.appendChild(h('h2', { class: 'ix-h2', text: 'Search' }));
    wrap.appendChild(h('div', { class: 'ix-search' }, q, type, go));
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
            h('td', { text: x.protocol === 'newznab' ? 'Usenet' : 'Torrent' }),
            h('td', { class: 'lb-path', text: x.baseUrl }),
            h('td', { text: String(x.priority) }),
            h('td', { text: offers }),
            h('td', {}, statusBadge(x), x.lastError && x.status !== 'ok' ? h('div', { class: 'dc-sub ix-err', text: x.lastError }) : null),
            h('td', { class: 'fd-acts' }, testBtn, h('button', { class: 'k-btn', type: 'button', onclick: function () { edit(x); } }, 'Edit'),
              K.confirmButton({ icon: 'trash', text: 'Delete', onConfirm: function () { remove(x); } }))));
        });
        t.appendChild(tb); listBox.appendChild(h('div', { class: 'lb-table-wrap' }, t));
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

    // add or edit one indexer
    function edit(x) {
      var name = h('input', { type: 'text', maxlength: 64, value: x ? x.name : '', placeholder: 'My indexer' });
      var proto = select([['torznab', 'Torznab (torrents)'], ['newznab', 'Newznab (usenet)']], x ? x.protocol : 'torznab');
      var url = h('input', { type: 'text', value: x ? x.baseUrl : '', placeholder: 'http://prowlarr:9696/1/api', spellcheck: 'false' });
      var key = h('input', { type: 'password', autocomplete: 'off', placeholder: x && x.hasApiKey ? 'Unchanged' : '' });
      var clear = h('input', { type: 'checkbox', class: 'k-check' });
      var prio = h('input', { type: 'number', min: 1, max: 50, value: x ? x.priority : 25 });
      var on = h('input', { type: 'checkbox', class: 'k-check' }); on.checked = x ? x.enabled : true;
      var err = h('div', { class: 'k-error', hidden: true });
      var body = h('div', { class: 'lb-form fd-form' },
        K.row('Name', name), K.row('Type', proto),
        K.row('Address', h('div', {}, url, h('div', { class: 'dc-sub', text: 'The Torznab or Newznab API address of the indexer, as it is shown by Prowlarr, Jackett or the indexer itself.' }))),
        K.row('API key', h('div', {}, key, x && x.hasApiKey ? h('label', { class: 'ix-inline' }, clear, ' Remove the stored key') : null)),
        K.row('Priority', h('div', {}, prio, h('div', { class: 'dc-sub', text: '1 to 50. When two indexers offer the same release, the lower number is kept.' }))),
        K.row('Enabled', on), err);
      var mo = K.modal({
        title: x ? 'Edit ' + x.name : 'Add an indexer', okText: x ? 'Save' : 'Add', body: body,
        onOk: function () {
          var payload = { name: name.value.trim(), protocol: proto.value, baseUrl: url.value.trim(), priority: parseInt(prio.value, 10) || 25, enabled: on.checked };
          if (key.value.trim()) payload.apiKey = key.value.trim(); else if (clear.checked) payload.apiKey = '';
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
