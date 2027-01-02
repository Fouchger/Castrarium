// System > Cache (issue #362), as Seerr's Settings > Jobs & Cache (cache part): every cache with Hits, Misses, Keys, Key Size and
// Value Size and a Flush Cache button each; the image cache on disk is listed when Enable Image Caching is on. Admin only.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function bytes(n) {
    var u = ['B', 'KB', 'MB', 'GB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i ? n.toFixed(1) : String(n)) + ' ' + u[i];
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page sl-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Cache' }));
    wrap.appendChild(h('p', { class: 'dc-sub', text: 'Castrarium keeps answers from TMDB and the images it serves for a while, so pages load quickly. Flushing a cache only makes the next request fetch the data again. Hits and misses count from the last start.' }));
    var body = h('div', {});
    wrap.appendChild(body);
    function flush(id, name) {
      A.call('POST', '/system/cache/' + id + '/flush').then(function (r) {
        if (!r.ok) toast('error', msg(r, 'The cache could not be flushed.')); else toast('success', name + ' cache flushed.');
        load();
      });
    }
    function flushBtn(id, name) { return h('button', { type: 'button', class: 'k-btn', text: 'Flush Cache', onclick: function () { flush(id, name); } }); }
    function draw(d) {
      body.textContent = '';
      var tb = h('tbody', {});
      (d.caches || []).forEach(function (c) {
        tb.appendChild(h('tr', {}, h('td', { text: c.name }), h('td', { text: String(c.hits) }), h('td', { text: String(c.misses) }), h('td', { text: String(c.keys) }),
          h('td', { text: bytes(c.keySize) }), h('td', { text: bytes(c.valueSize) }), h('td', {}, flushBtn(c.id, c.name))));
      });
      if (!(d.caches || []).length) tb.appendChild(h('tr', {}, h('td', { colspan: 7, class: 'ac-empty', text: 'There are no caches.' })));
      body.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, h('tr', {}, ['Name', 'Hits', 'Misses', 'Keys', 'Key Size', 'Value Size', ''].map(function (t) { return h('th', { text: t }); }))), tb));
      var ic = d.imageCache;
      if (ic && ic.enabled) {
        body.appendChild(h('h2', { class: 'st-h2', text: 'Image Cache' }));
        body.appendChild(h('p', { class: 'dc-sub', text: 'Images kept on disk (Settings > General > Enable Image Caching): ' + ic.files + ' image' + (ic.files === 1 ? '' : 's') + ', ' + bytes(ic.bytes) + '.' }));
        body.appendChild(flushBtn(ic.id, 'Image'));
      }
    }
    function load() {
      A.call('GET', '/system/cache').then(function (r) {
        if (!document.body.contains(wrap)) return;
        if (!r.ok) { body.textContent = ''; body.appendChild(K.alert('error', msg(r, 'Could not read the caches.'))); return; }
        draw(r.data);
      });
    }
    load();
  }

  window.SysCache = { page: page };
})();
