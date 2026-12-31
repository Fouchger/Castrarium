// Settings > Folders: the folders the library lives in (any number per kind) and External Folders, which map a
// folder of the host into the app container at /data/<name>. Modelled on Castrarium V1's Folders pages.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  var TYPES = [['movie', 'Movies'], ['tv', 'Series'], ['music', 'Music'], ['other', 'Other']];

  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function typeName(t) { return (TYPES.filter(function (x) { return x[0] === t; })[0] || [t, t])[1]; }
  function size(n) {
    if (!n || n < 0) return '—';
    var u = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return n.toFixed(i > 1 ? 1 : 0) + ' ' + u[i];
  }
  function typeSelect(value) {
    var s = h('select', {});
    TYPES.forEach(function (t) { var o = h('option', { value: t[0], text: t[1] }); if (t[0] === value) o.selected = true; s.appendChild(o); });
    return s;
  }
  function dirs(d) {
    var list = d && (d.directories || d.dirs || d.results || d) || [];
    return list.map(function (x) { return typeof x === 'string' ? x : (x.name || x.path || ''); }).filter(Boolean);
  }

  // A folder picker: lists the sub-folders of `path` from `endpoint`; clicking one goes in, the box can also be typed in.
  function picker(endpoint, start, onChange) {
    var input = h('input', { type: 'text', class: 'fd-path', value: start || '', spellcheck: 'false' });
    var list = h('div', { class: 'fd-list' });
    var err = h('div', { class: 'k-error', hidden: true });
    function join(base, name) { return (base === '/' ? '' : base.replace(/\/+$/, '')) + '/' + name; }
    function go(path) {
      A.call('GET', endpoint + '?path=' + encodeURIComponent(path || '/')).then(function (r) {
        list.textContent = '';
        if (!r.ok) { err.hidden = false; err.textContent = msg(r, 'Could not list that folder.'); return; }
        err.hidden = true;
        var cur = (r.data && r.data.path) || path || '/';
        input.value = cur; onChange(cur);
        if (cur !== '/' && cur.lastIndexOf('/') >= 0) {
          list.appendChild(h('button', { type: 'button', class: 'fd-item', onclick: function () { go(cur.slice(0, cur.lastIndexOf('/')) || '/'); } }, K.icon('left'), '..'));
        }
        var names = dirs(r.data);
        if (!names.length) list.appendChild(h('div', { class: 'dc-sub fd-none', text: 'No sub-folders.' }));
        names.forEach(function (n) {
          list.appendChild(h('button', { type: 'button', class: 'fd-item', onclick: function () { go(join(cur, n)); } }, K.icon('folder'), n));
        });
      });
    }
    input.addEventListener('change', function () { onChange(input.value.trim()); go(input.value.trim()); });
    go(start || '/');
    return { el: h('div', {}, input, err, list), value: function () { return input.value.trim(); } };
  }

  function addRootFolder(done) {
    var type = typeSelect('movie'), label = h('input', { type: 'text', placeholder: 'Optional, e.g. NAS 2' });
    var pk = picker('/filesystem', '/data', function () { /* value read on save */ });
    var mo = K.modal({
      title: 'Add Root Folder', okText: 'Add',
      body: h('div', { class: 'lb-form' }, K.row('Folder', pk.el), K.row('Holds', type), K.row('Label', label)),
      onOk: function () {
        mo.busy(true);
        A.call('POST', '/rootfolder', { path: pk.value(), mediaType: type.value, label: label.value.trim() }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not add this folder.')); return; }
          mo.close(); toast('success', 'Folder added.'); done();
        });
      }
    });
  }

  function editRootFolder(f, done) {
    var type = typeSelect(f.mediaType), label = h('input', { type: 'text', value: f.label || '' });
    var mo = K.modal({
      title: 'Edit ' + f.path, okText: 'Save',
      body: h('div', { class: 'lb-form' }, K.row('Holds', type), K.row('Label', label)),
      onOk: function () {
        mo.busy(true);
        A.call('PUT', '/rootfolder/' + f.id, { mediaType: type.value, label: label.value.trim() }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
          mo.close(); done();
        });
      }
    });
  }

  function rootFolders(box) {
    box.textContent = '';
    box.appendChild(K.spinner());
    A.call('GET', '/rootfolder').then(function (r) {
      box.textContent = '';
      var rows = r.ok ? (r.data || []) : [];
      var top = h('div', { class: 'fd-top' },
        h('p', { class: 'dc-sub', text: 'Folders the app can see. Add as many as you need for each kind; the library is imported from them. To make a new host folder visible first, use External Folders.' }),
        h('button', { class: 'k-btn primary', type: 'button', onclick: function () { addRootFolder(function () { rootFolders(box); }); } }, K.icon('plus'), 'Add Root Folder'));
      box.appendChild(top);
      if (!r.ok) { box.appendChild(K.alert('error', msg(r, 'Could not load the folders.'))); return; }
      if (!rows.length) { box.appendChild(K.alert('info', 'No root folders yet.')); return; }
      var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {}, h('th', { text: 'Path' }), h('th', { text: 'Holds' }), h('th', { text: 'Label' }), h('th', { text: 'Free space' }), h('th', {}))));
      var tb = h('tbody');
      rows.forEach(function (f) {
        tb.appendChild(h('tr', {},
          h('td', { class: 'lb-path' }, f.path, f.accessible === false ? h('span', { class: 'lb-pill bad', text: 'Not found' }) : null),
          h('td', { text: typeName(f.mediaType) }), h('td', { text: f.label || '' }),
          h('td', { text: f.accessible === false || !(f.freeSpace >= 0) ? '—' : size(f.freeSpace) + (f.totalSpace ? ' of ' + size(f.totalSpace) : '') }),
          h('td', { class: 'fd-acts' },
            h('button', { class: 'k-btn', type: 'button', onclick: function () { editRootFolder(f, function () { rootFolders(box); }); } }, K.icon('pencil')),
            K.confirmButton({ icon: 'trash', text: '', onConfirm: function () {
              A.call('DELETE', '/rootfolder/' + f.id).then(function (x) { if (x.ok) rootFolders(box); else toast('error', msg(x, 'Could not remove this folder.')); });
            } }))));
      });
      t.appendChild(tb); box.appendChild(h('div', { class: 'lb-table-wrap' }, t));
    });
  }

  function addMount(done) {
    var name = h('input', { type: 'text', placeholder: 'movies2', maxlength: 63 });
    var type = typeSelect('movie');
    var hostPath = '';
    var pk = picker('/settings/externalmounts/browse', '/', function (p) { hostPath = p; });
    var preview = h('div', { class: 'dc-sub' });
    name.addEventListener('input', function () { preview.textContent = name.value ? 'Appears in the app as /data/' + name.value.trim() : ''; });
    var mo = K.modal({
      title: 'Add External Folder', okText: 'Add and apply',
      body: h('div', { class: 'lb-form' }, K.row('Name', h('div', {}, name, preview)), K.row('Host folder', pk.el), K.row('Holds', type),
        h('p', { class: 'dc-sub', text: 'Applying restarts the app for a few seconds so Docker can mount the folder.' })),
      onOk: function () {
        mo.busy(true);
        A.call('POST', '/settings/externalmounts', { name: name.value.trim(), hostPath: pk.value() || hostPath, mediaType: type.value }).then(function (r) {
          mo.busy(false);
          if (!r.ok) { toast('error', msg(r, 'Could not add this mapping.')); return; }
          mo.close(); toast('success', msg(r, 'Mapping saved. The app is restarting to apply it.')); done(name.value.trim());
        });
      }
    });
  }

  // Names of mappings that were just added or removed and are not yet confirmed live (the app restarts to apply them).
  var pending = {}, polling = false;

  function pill(cls, text) { return h('span', { class: 'lb-pill ' + cls, text: text }); }

  function externalFolders(box, roots) {
    box.textContent = '';
    box.appendChild(K.spinner());
    Promise.all([A.call('GET', '/settings/externalmounts/status'), A.call('GET', '/settings/externalmounts')]).then(function (res) {
      box.textContent = '';
      var st = res[0].ok ? res[0].data : { available: false, reason: msg(res[0], 'Could not read the status.') };
      var rows = res[1].ok ? (res[1].data || []) : [];
      var busy = Object.keys(pending).length > 0;
      box.appendChild(h('p', { class: 'dc-sub', text: 'Map a folder of the host (for example a NAS share mounted under /mnt) into the app at /data/<name>. The folder is then registered as a root folder of the kind you pick.' }));
      if (!st.available) box.appendChild(K.alert('warning', 'External Folders cannot change mounts here: ' + (st.reason || 'the Docker socket proxy is not reachable.')));
      if (busy) box.appendChild(K.alert('info', 'Applying changes: the app restarts for a few seconds so Docker can mount the folders. This page updates when they are live.'));
      var add = h('button', { class: 'k-btn primary', type: 'button', disabled: !st.available || busy, onclick: function () {
        addMount(function (name) { pending[name] = true; externalFolders(box, roots); watch(box, roots); });
      } }, K.icon('plus'), 'Add External Folder');
      box.appendChild(h('div', { class: 'fd-top' }, h('span', {}), add));
      if (!rows.length) { box.appendChild(K.alert('info', 'No external folders yet.')); return; }
      var t = h('table', { class: 'lb-table' }, h('thead', {}, h('tr', {}, h('th', { text: 'Name' }), h('th', { text: 'Host folder' }), h('th', { text: 'In the app' }), h('th', { text: 'Holds' }), h('th', { text: 'Status' }), h('th', {}))));
      var tb = h('tbody');
      rows.forEach(function (m) {
        var status = pending[m.name] ? pill('warn', 'Applying…') : m.accessible === false ? pill('bad', 'Not mounted') : pill('ok', 'Live');
        tb.appendChild(h('tr', {}, h('td', { text: m.name }), h('td', { class: 'lb-path', text: m.hostPath }), h('td', { class: 'lb-path', text: '/data/' + m.name }), h('td', { text: typeName(m.mediaType) }),
          h('td', {}, status),
          h('td', { class: 'fd-acts' }, K.confirmButton({ icon: 'trash', text: '', onConfirm: function () {
            A.call('DELETE', '/settings/externalmounts/' + m.id).then(function (x) {
              if (!x.ok) { toast('error', msg(x, 'Could not remove this mapping.')); return; }
              toast('success', msg(x, 'Mapping removed. The app is restarting.'));
              pending[m.name] = 'removed'; externalFolders(box, roots); watch(box, roots);
            });
          } }))));
      });
      t.appendChild(tb); box.appendChild(h('div', { class: 'lb-table-wrap' }, t));
    });
  }

  // Polls until every pending mapping is live (or gone, for a removal). The API is unreachable while the app restarts.
  function watch(box, roots) {
    if (polling) return;
    polling = true;
    var started = Date.now();
    function done(ok) {
      polling = false;
      Object.keys(pending).forEach(function (n) { delete pending[n]; });
      if (!ok) toast('error', 'The folder did not come up. Check the mapping and the host path.');
      externalFolders(box, roots); rootFolders(roots);
    }
    function tick() {
      if (Date.now() - started > 90000) { done(false); return; }
      A.call('GET', '/settings/externalmounts').then(function (r) {
        if (!r.ok) { setTimeout(tick, 2000); return; }
        var list = r.data || [], waiting = Object.keys(pending).filter(function (n) {
          var m = list.filter(function (x) { return x.name === n; })[0];
          return pending[n] === 'removed' ? !!m : !m || m.accessible === false;
        });
        if (waiting.length) { setTimeout(tick, 2000); return; }
        var names = Object.keys(pending).filter(function (n) { return pending[n] !== 'removed'; });
        if (names.length) toast('success', names.join(', ') + (names.length === 1 ? ' is live.' : ' are live.'));
        done(true);
      }).catch(function () { setTimeout(tick, 2000); });
    }
    setTimeout(tick, 3000);
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Folders' }));
    var ext = h('div', { class: 'fd-section' }), roots = h('div', { class: 'fd-section' });
    wrap.appendChild(h('h2', { class: 'fd-h2', text: 'External Folders' }));
    wrap.appendChild(ext);
    wrap.appendChild(h('h2', { class: 'fd-h2', text: 'Root Folders' }));
    wrap.appendChild(roots);
    externalFolders(ext, roots);
    rootFolders(roots);
    if (Object.keys(pending).length) watch(ext, roots);
  }

  window.Folders = { page: page };
})();
