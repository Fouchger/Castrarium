// Settings > Folders: one page with an Add Folder form on top and a single table of every folder the library can use.
// A folder mapped from the host (External Folder) appears in the app at /data/<name>; folders that already sit under /data
// are listed as Built-in. Layout follows Castrarium V1's Settings > Folders.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  var TYPES = [['movie', 'Movies'], ['tv', 'TV Series'], ['music', 'Music'], ['other', 'Other']];

  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function size(n) {
    if (!(n > 0)) return '—';
    var u = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'], i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return n.toFixed(1) + ' ' + u[i];
  }
  function typeSelect(value, onchange) {
    var s = h('select', {});
    TYPES.forEach(function (t) { var o = h('option', { value: t[0], text: t[1] }); if (t[0] === value) o.selected = true; s.appendChild(o); });
    if (onchange) s.addEventListener('change', function () { onchange(s.value); });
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
    var err = h('div', { class: 'dc-sub', hidden: true });
    function join(base, name) { return (base === '/' ? '' : base.replace(/\/+$/, '')) + '/' + name; }
    function go(path) {
      A.call('GET', endpoint + '?path=' + encodeURIComponent(path || '/')).then(function (r) {
        list.textContent = '';
        if (!r.ok) { err.hidden = false; err.textContent = msg(r, 'Could not list that folder.'); return; }
        err.hidden = true;
        var cur = (r.data && r.data.path) || path || '/';
        input.value = cur; if (onChange) onChange(cur);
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
    input.addEventListener('change', function () { if (onChange) onChange(input.value.trim()); go(input.value.trim()); });
    go(start || '/');
    return { el: h('div', {}, input, err, list), value: function () { return input.value.trim(); } };
  }

  // Names of mappings just added or removed that are not yet confirmed live (the app restarts to apply them).
  var pending = {}, polling = false;

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Folders' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'Map a folder on the Docker host (for example a separate drive such as /mnt/TB10a/movies) into the app at /data/<name>, and say what it holds so Library Import uses the right one. Adding or removing a mapping briefly restarts the app, because Docker cannot add a mount to a running container. You can add as many folders of each type as you need.' }));
    var form = h('div', { class: 'fd-form' }), alerts = h('div', {}), tableBox = h('div', {});
    wrap.appendChild(alerts); wrap.appendChild(form); wrap.appendChild(tableBox);

    var name = h('input', { type: 'text', placeholder: 'movies', maxlength: 63 });
    var hostPath = h('input', { type: 'text', class: 'fd-flex', placeholder: '/mnt/TB10a/movies', spellcheck: 'false' });
    var type = typeSelect('movie');
    var err = h('div', { class: 'k-error', hidden: true });
    var addBtn = h('button', { class: 'k-btn primary', type: 'button', onclick: add }, K.icon('plus'), 'Add Folder');
    var browse = h('button', { class: 'k-btn', type: 'button', 'aria-label': 'Browse host folders', onclick: browseHost }, K.icon('folder'), 'Browse');
    var preview = h('div', { class: 'dc-sub' });
    name.addEventListener('input', function () { preview.textContent = name.value.trim() ? 'Appears in the app at /data/' + name.value.trim() + '.' : ''; });
    form.appendChild(K.row('Name', h('div', {}, name, preview)));
    form.appendChild(K.row('Host Path', h('div', {}, h('div', { class: 'fd-inline' }, hostPath, browse),
      h('div', { class: 'dc-sub', text: 'The real path on the machine running Docker. Folders under /mnt and /srv can be browsed; type any other path.' }))));
    form.appendChild(K.row('Type', type));
    form.appendChild(h('div', { class: 'fd-formacts' }, addBtn, h('button', { class: 'k-btn', type: 'button', onclick: addBuiltin }, K.icon('folder'), 'Register a folder already under /data'), err));

    function showErr(t) { err.hidden = !t; err.textContent = t || ''; }

    function browseHost() {
      var chosen = hostPath.value.trim();
      var pk = picker('/settings/externalmounts/browse', chosen || '/', function (p) { chosen = p; });
      var mo = K.modal({ title: 'Browse host folders', okText: 'Select', body: pk.el, onOk: function () { hostPath.value = pk.value() || chosen; mo.close(); } });
    }

    function addBuiltin() {
      var t = typeSelect('movie'), label = h('input', { type: 'text', placeholder: 'Optional label' });
      var pk = picker('/filesystem', '/data', null);
      var mo = K.modal({
        title: 'Register a folder under /data', okText: 'Add',
        body: h('div', { class: 'lb-form' }, K.row('Folder', pk.el), K.row('Type', t), K.row('Label', label)),
        onOk: function () {
          mo.busy(true);
          A.call('POST', '/rootfolder', { path: pk.value(), mediaType: t.value, label: label.value.trim() }).then(function (r) {
            mo.busy(false);
            if (!r.ok) { toast('error', msg(r, 'Could not add this folder.')); return; }
            mo.close(); toast('success', 'Folder added.'); refresh();
          });
        }
      });
    }

    function add() {
      showErr('');
      if (!name.value.trim() || !hostPath.value.trim()) { showErr('Enter a name and a host path.'); return; }
      var n = name.value.trim();
      addBtn.disabled = true;
      A.call('POST', '/settings/externalmounts', { name: n, hostPath: hostPath.value.trim(), mediaType: type.value }).then(function (r) {
        addBtn.disabled = false;
        if (!r.ok) { showErr('Unable to add this folder: ' + msg(r, 'unknown error')); return; }
        name.value = ''; hostPath.value = ''; preview.textContent = '';
        toast('success', msg(r, 'Folder saved. The app is restarting to apply it.'));
        if (r.data && r.data.applied === false) { toast('error', msg(r, 'Saved, but the app did not restart.')); refresh(); return; }
        pending[n] = { kind: 'add', boot: r.data && r.data.bootId }; refresh(); watch();
      });
    }

    function retag(row, value) {
      var req = row.mount ? A.call('PATCH', '/settings/externalmounts/' + row.mount.id, { mediaType: value }) : A.call('PUT', '/rootfolder/' + row.root.id, { mediaType: value, label: row.root.label || '' });
      req.then(function (r) { if (!r.ok) toast('error', 'Unable to update this folder: ' + msg(r, 'unknown error')); refresh(); });
    }

    function remove(row) {
      var req = row.mount ? A.call('DELETE', '/settings/externalmounts/' + row.mount.id) : A.call('DELETE', '/rootfolder/' + row.root.id);
      req.then(function (r) {
        if (!r.ok) { toast('error', 'Unable to remove this folder: ' + msg(r, 'unknown error')); return; }
        if (row.mount) {
          if (r.data && r.data.applied === false) { toast('error', msg(r, 'Removed, but the app did not restart.')); refresh(); return; }
          toast('success', msg(r, 'Folder removed. The app is restarting.')); pending[row.mount.name] = { kind: 'remove', boot: r.data && r.data.bootId }; refresh(); watch();
        } else refresh();
      });
    }

    function refresh() {
      Promise.all([A.call('GET', '/settings/externalmounts/status'), A.call('GET', '/settings/externalmounts'), A.call('GET', '/rootfolder')]).then(function (res) {
        var st = res[0].ok ? res[0].data : { available: false, reason: msg(res[0], 'The status could not be read.') };
        var mounts = res[1].ok ? (res[1].data || []) : [], roots = res[2].ok ? (res[2].data || []) : [];
        alerts.textContent = '';
        if (!st.available) alerts.appendChild(K.alert('warning', 'External Folders cannot change mounts here: ' + (st.reason || 'the Docker socket proxy is not reachable.') + ' Folders already under /data can still be registered.'));
        if (Object.keys(pending).length) alerts.appendChild(K.alert('info', 'Applying changes: the app restarts for a few seconds so Docker can mount the folders. This page updates when they are live.'));
        addBtn.disabled = !st.available || Object.keys(pending).length > 0;

        var rows = mounts.map(function (m) {
          var root = roots.filter(function (r) { return r.id === m.rootFolderId || r.path === '/data/' + m.name; })[0];
          return { mount: m, root: root, path: '/data/' + m.name, host: m.hostPath, type: m.mediaType || (root && root.mediaType) || 'other',
            accessible: m.accessible !== false, empty: !!m.empty, free: m.freeSpace >= 0 ? m.freeSpace : (root && root.freeSpace), name: m.name };
        });
        roots.forEach(function (r) {
          if (rows.some(function (x) { return x.root && x.root.id === r.id; })) return;
          rows.push({ root: r, path: r.path, host: null, type: r.mediaType, accessible: r.accessible !== false, empty: !!r.empty, free: r.freeSpace });
        });

        tableBox.textContent = '';
        if (!rows.length) {
          tableBox.appendChild(h('div', { class: 'lb-empty' }, K.icon('folder'), h('p', { text: 'No folders mapped yet.' })));
          return;
        }
        var t = h('table', { class: 'lb-table fd-table' }, h('thead', {}, h('tr', {},
          h('th', { text: 'Path' }), h('th', { text: 'Host Path' }), h('th', { text: 'Type' }), h('th', { text: 'Free Space' }), h('th', { text: 'Status' }), h('th', {}))));
        var tb = h('tbody');
        rows.forEach(function (row) {
          var p = row.name && pending[row.name];
          var status = p && p.kind === 'add' ? 'Applying…' : !row.accessible ? 'Not Accessible' : row.empty ? 'Accessible, but empty' : 'Accessible';
          tb.appendChild(h('tr', {},
            h('td', { class: 'lb-path', text: row.path }),
            h('td', { class: 'lb-path' }, row.host ? row.host : h('em', { class: 'dc-sub', text: 'Built-in' })),
            h('td', {}, typeSelect(row.type, function (v) { retag(row, v); })),
            h('td', { text: row.accessible ? size(row.free) : '—' }),
            h('td', {}, h('span', { class: 'fd-status ' + (p && p.kind === 'add' || (row.accessible && row.empty) ? 'warn' : row.accessible ? 'ok' : 'bad'), text: status, title: row.accessible && row.empty ? 'Nothing is in this folder. If it should hold files, Docker may not be able to see the host path (a mapped network drive is not visible to Docker Desktop).' : '' })),
            h('td', { class: 'fd-acts' }, K.confirmButton({ icon: 'trash', text: 'Delete', onConfirm: function () { remove(row); } }))));
        });
        t.appendChild(tb); tableBox.appendChild(h('div', { class: 'lb-table-wrap' }, t));
      });
    }

    // Polls until every pending mapping is live (or gone, for a removal). The API is unreachable while the app restarts.
    function watch() {
      if (polling) return;
      polling = true;
      var started = Date.now();
      function done(ok) {
        polling = false;
        Object.keys(pending).forEach(function (n) { delete pending[n]; });
        if (!ok) toast('error', 'The folder did not come up. Check the mapping and the host path.');
        refresh();
      }
      function tick() {
        if (Date.now() - started > 90000) { done(false); return; }
        // The answer only counts once the app has restarted (a new bootId): until then the old process answers, and a folder
        // whose mount point was left behind by an earlier mapping already looks Accessible there.
        A.call('GET', '/settings/externalmounts/status').then(function (r) {
          if (!r.ok || !r.data) { setTimeout(tick, 2000); return; }
          var list = r.data.mounts || [], waiting = Object.keys(pending).filter(function (n) {
            if (!r.data.bootId || r.data.bootId === pending[n].boot) return true;
            var m = list.filter(function (x) { return x.name === n; })[0];
            return pending[n].kind === 'remove' ? !!m : !m || m.accessible === false;
          });
          if (waiting.length) { setTimeout(tick, 2000); return; }
          var names = Object.keys(pending).filter(function (n) { return pending[n].kind === 'add'; });
          if (names.length) toast('success', names.join(', ') + (names.length === 1 ? ' is live.' : ' are live.'));
          done(true);
        }).catch(function () { setTimeout(tick, 2000); });
      }
      setTimeout(tick, 3000);
    }

    refresh();
    if (Object.keys(pending).length) watch();
  }

  window.Folders = { page: page };
})();
