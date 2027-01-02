// System > Logs (issue #360): the application log as a live table, laid out as Seerr's Settings > Logs: Timestamp, Severity,
// Label and Message, a severity filter, a search box, Pause / Resume of the live view, and View Details with Additional Data
// and Copy to Clipboard. Admin only. Entries are the last ones kept in memory; secrets were removed on the server.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  var LEVELS = [['all', 'Show All'], ['debug', 'Debug'], ['info', 'Info'], ['warn', 'Warning'], ['error', 'Error']];
  var LEVEL_CLS = { debug: '', info: 'info', warn: 'warn', error: 'bad' };
  var LEVEL_NAME = { debug: 'Debug', info: 'Info', warn: 'Warning', error: 'Error' };

  function stamp(iso) { var d = new Date(iso); return d.toLocaleString(undefined, { hour12: false }) + '.' + String(d.getMilliseconds()).padStart(3, '0'); }

  function details(e) {
    var json = JSON.stringify(e.data || {}, null, 2);
    var rows = [['Timestamp', stamp(e.timestamp)], ['Severity', LEVEL_NAME[e.level] || e.level], ['Label', e.label], ['Message', e.message]];
    var copy = h('button', { type: 'button', class: 'k-btn', text: 'Copy to Clipboard' });
    var body = h('div', {},
      h('table', { class: 'table' }, h('tbody', {}, rows.map(function (r) { return h('tr', {}, h('th', { text: r[0] }), h('td', { text: r[1] })); }))),
      h('h4', { text: 'Additional Data' }), h('pre', { class: 'sl-data', text: json }), copy);
    K.modal({ title: 'Log Details', okText: 'Close', hideCancel: true, body: body });
    copy.addEventListener('click', function () {
      var ok = function () { if (window.UI && UI.toast) UI.toast('Copied to clipboard.', 'success'); };
      if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(json).then(ok, function () { window.prompt('Copy:', json); });
      else window.prompt('Copy:', json);
    });
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page sl-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Logs' }));
    wrap.appendChild(h('p', { class: 'dc-sub', text: 'The most recent entries of the application log (the last 5000 since the last start). Everything is also written to the container log.' }));
    var level = 'all', search = '', size = 25, skip = 0, paused = false, timer = null;
    var bar = h('div', { class: 'ac-bar' }), body = h('div', {});
    wrap.appendChild(bar); wrap.appendChild(body);

    var sev = h('select', { class: 'k-select', title: 'Severity', 'aria-label': 'Severity' }, LEVELS.map(function (l) { return h('option', { value: l[0], text: l[1] }); }));
    sev.value = level;
    sev.addEventListener('change', function () { level = sev.value; skip = 0; load(); });
    var box = h('input', { type: 'search', class: 'k-input', placeholder: 'Search', 'aria-label': 'Search the logs' });
    box.addEventListener('input', K.debounce(function () { search = box.value; skip = 0; load(); }, 300));
    var pause = h('button', { type: 'button', class: 'k-btn', text: 'Pause' });
    pause.addEventListener('click', function () { paused = !paused; pause.textContent = paused ? 'Resume' : 'Pause'; if (!paused) load(); });
    var count = h('select', { class: 'k-select', title: 'Rows per page', 'aria-label': 'Rows per page' }, [5, 10, 25, 50, 100].map(function (n) { return h('option', { value: n, text: String(n) }); }));
    count.value = String(size);
    count.addEventListener('change', function () { size = +count.value; skip = 0; load(); });
    bar.appendChild(sev); bar.appendChild(box); bar.appendChild(pause); bar.appendChild(h('span', { class: 'dc-sub', text: 'Rows' })); bar.appendChild(count);

    function draw(data) {
      body.textContent = '';
      var rows = data.results || [], pi = data.pageInfo || { results: 0 };
      var tb = h('tbody', {});
      if (!rows.length) tb.appendChild(h('tr', {}, h('td', { colspan: 5, class: 'ac-empty', text: 'No logs to show.' })));
      rows.forEach(function (e) {
        tb.appendChild(h('tr', {}, h('td', { text: stamp(e.timestamp) }),
          h('td', {}, h('span', { class: 'mp-badge ' + (LEVEL_CLS[e.level] || ''), text: LEVEL_NAME[e.level] || e.level })),
          h('td', { text: e.label }), h('td', { class: 'sl-msg', text: e.message }),
          h('td', {}, (function () { var b = h('button', { type: 'button', class: 'k-btn', text: 'View Details' }); b.addEventListener('click', function () { details(e); }); return b; })())));
      });
      body.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, h('tr', {}, ['Timestamp', 'Severity', 'Label', 'Message', ''].map(function (t) { return h('th', { text: t }); }))), tb));
      var from = pi.results ? skip + 1 : 0, to = Math.min(skip + size, pi.results);
      var prev = h('button', { type: 'button', class: 'k-btn', text: 'Previous' }), next = h('button', { type: 'button', class: 'k-btn', text: 'Next' });
      prev.disabled = skip <= 0; next.disabled = skip + size >= pi.results;
      prev.addEventListener('click', function () { skip = Math.max(0, skip - size); load(); });
      next.addEventListener('click', function () { skip += size; load(); });
      body.appendChild(h('div', { class: 'ac-pager' }, prev, h('span', { text: ' Showing ' + from + ' to ' + to + ' of ' + pi.results + ' results ' }), next));
    }
    function load() {
      clearTimeout(timer);
      A.call('GET', '/system/logs?take=' + size + '&skip=' + skip + '&filter=' + level + '&search=' + encodeURIComponent(search)).then(function (r) {
        if (!document.body.contains(wrap)) return;
        if (!r.ok) { body.textContent = ''; body.appendChild(K.alert('error', (r.data && r.data.error) || 'Could not read the logs.')); return; }
        draw(r.data);
        if (!paused) timer = setTimeout(load, 5000);
      });
    }
    load();
  }

  window.SysLogs = { page: page };
})();
