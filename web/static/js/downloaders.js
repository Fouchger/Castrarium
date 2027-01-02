// Settings > Downloaders: the setup of the download pipeline, before anything is downloaded. The VPN details are entered
// here, before the containers exist; gluetun (the VPN) and qBittorrent behind it are then started, stopped, restarted and
// pulled from this page. Secrets are written only: the server never sends them back.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function input(value, o) { return h('input', Object.assign({ type: 'text', class: 'k-input', value: value == null ? '' : String(value), autocomplete: 'off', spellcheck: false }, o || {})); }
  function select(opts, value) {
    var s = h('select', { class: 'k-select' }, opts.map(function (o) { return h('option', { value: o[0], text: o[1] }); }));
    s.value = value; return s;
  }
  function secretRow(label, set, tip) {
    var s = K.secret({ name: label });
    s.input.placeholder = set ? 'Saved. Leave empty to keep it.' : '';
    return { row: K.row(label, s.el, { tip: tip }), input: s.input };
  }

  function page(container) {
    K.setTitle('Downloaders - Settings');
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Downloaders' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'qBittorrent downloads through a VPN. Enter the VPN details here, save, then press Start: Castrarium creates the VPN container (gluetun) and qBittorrent, which has no network of its own, so without the VPN it has no route at all. Castrarium reaches qBittorrent at the address below and is not routed through the VPN itself.' }));
    wrap.appendChild(K.alert('warning', 'gluetun needs the NET_ADMIN capability and the /dev/net/tun device to build the VPN tunnel. Only start it on a machine where you accept that. The VPN passwords and keys are stored encrypted, are never shown again, and are given to Docker only when a container is started; they are not written to .env or to any file.'));
    var body = h('div', {}, h('div', { class: 'dc-sub' }, K.spinner()));
    wrap.appendChild(body);
    A.call('GET', '/settings/downloaders').then(function (r) {
      body.textContent = '';
      if (!r.ok) { body.appendChild(K.alert('error', msg(r, 'Could not read the downloader settings.'))); return; }
      build(body, r.data);
    });
  }

  function build(body, d) {
    var v = d.vpn, q = d.qbittorrent;
    if (d.available && !d.available.ok) body.appendChild(K.alert('warning', d.available.reason));

    // ---- control and status ----
    body.appendChild(h('h2', { class: 'st-h2', text: 'Containers' }));
    var statusBox = h('div', { class: 'fd-form' });
    var stLine = h('div', { class: 'dc-sub', text: 'Checking…' });
    var out = h('pre', { class: 'dc-sub', style: 'white-space:pre-wrap;max-height:10em;overflow:auto', hidden: true });
    var testOut = h('div', {});
    var btns = {};
    function ctl(action, label, cls, confirm) {
      var b = h('button', { type: 'button', class: 'k-btn ' + (cls || ''), text: label });
      b.addEventListener('click', function () {
        if (confirm && !window.confirm(confirm)) return;
        b.disabled = true;
        A.call('POST', '/settings/downloaders/' + action).then(function (r) {
          b.disabled = false;
          if (!r.ok) { toast('error', msg(r, 'That did not work.')); return; }
          toast('success', label + ' started. This can take a minute.');
          poll();
        });
      });
      btns[action] = b; return b;
    }
    var test = h('button', { type: 'button', class: 'k-btn', text: 'Test' });
    test.addEventListener('click', function () {
      test.disabled = true; testOut.textContent = '';
      A.call('POST', '/settings/downloaders/test').then(function (r) {
        test.disabled = false;
        if (!r.ok) { testOut.appendChild(K.alert('error', msg(r, 'The test could not run.'))); return; }
        var t = r.data, lines = [t.message];
        if (t.ok) lines.push('Default save path: ' + (t.savePath || '—') + '. Web API ' + (t.apiVersion || '—') + '.');
        testOut.appendChild(K.alert(t.ok ? 'success' : 'error', lines.join(' ')));
      });
    });
    statusBox.appendChild(h('div', { class: 'fd-formacts' }, ctl('start', 'Start', 'primary'), ctl('stop', 'Stop'), ctl('restart', 'Restart', '', 'Restart the VPN and qBittorrent? Running downloads pause while they restart.'), ctl('pull', 'Pull Images'), test));
    statusBox.appendChild(stLine); statusBox.appendChild(testOut); statusBox.appendChild(out);
    body.appendChild(statusBox);
    var timer = null;
    function poll() {
      clearTimeout(timer);
      A.call('GET', '/settings/downloaders/status').then(function (r) {
        if (!document.body.contains(statusBox)) return; // the page was left
        if (!r.ok) { stLine.textContent = msg(r, 'Could not read the status.'); return; }
        var s = r.data, parts = [];
        if (s.containersError) parts.push(s.containersError);
        (s.containers || []).forEach(function (c) {
          parts.push((c.name.replace('castrarium-', '') === 'qbittorrent' ? 'qBittorrent' : 'gluetun (VPN)') + ': ' + (!c.exists ? 'not created' : c.status + (c.health ? ', ' + c.health : '')));
        });
        stLine.textContent = parts.join('   ·   ');
        var j = s.job, running = j && j.state === 'running';
        Object.keys(btns).forEach(function (k) { btns[k].disabled = !!running; });
        out.hidden = !j;
        if (j) out.textContent = (running ? j.action + ' is running…' : j.action + (j.state === 'done' ? ' finished.' : ' failed: ' + (j.error || ''))) + (j.output ? '\n' + j.output : '');
        timer = setTimeout(poll, running ? 2000 : 8000);
      });
    }
    poll();

    // ---- the VPN ----
    body.appendChild(h('h2', { class: 'st-h2', text: 'VPN (gluetun)' }));
    var form = h('div', { class: 'fd-form' });
    body.appendChild(form);
    var provider = input(v.provider, { placeholder: 'mullvad, private internet access, custom …', maxlength: 64 });
    var type = select([['wireguard', 'WireGuard'], ['openvpn', 'OpenVPN']], v.type);
    var ovUser = input(v.openvpnUser, { maxlength: 254 }), ovPass = secretRow('OpenVPN Password', v.openvpnPasswordSet);
    var wgKey = secretRow('WireGuard Private Key', v.wgPrivateKeySet), wgAddr = input(v.wgAddresses, { placeholder: '10.64.222.21/32' });
    var wgPsk = secretRow('WireGuard Preshared Key', v.wgPresharedKeySet, 'Only if your provider gives you one.');
    var wgPub = input(v.wgPublicKey, { maxlength: 128 }), epIp = input(v.endpointIp, { placeholder: 'only for a custom provider' }), epPort = input(v.endpointPort || '', { placeholder: '51820' });
    var countries = input((v.countries || []).join(', '), { placeholder: 'Sweden, Norway' });
    var fw = h('input', { type: 'checkbox', checked: !!v.firewall });
    var tz = input(v.timezone, { placeholder: 'Pacific/Auckland' });
    var level = select([['debug', 'Debug'], ['info', 'Info'], ['warning', 'Warning'], ['error', 'Error']], v.logLevel);
    var rOv = [K.row('OpenVPN User Name', ovUser), ovPass.row], rWg = [wgKey.row, K.row('WireGuard Addresses', wgAddr, { tip: 'The address your provider gives this device, with its mask; several are comma separated.' }), wgPsk.row,
      K.row('Server Public Key', wgPub, { tip: 'Only for a custom provider.' })];
    form.appendChild(K.row('Provider', provider, { required: true, tip: 'gluetun\'s VPN_SERVICE_PROVIDER: the provider\'s name as gluetun knows it, or custom.' }));
    form.appendChild(K.row('VPN Type', type));
    rOv.concat(rWg).forEach(function (r) { form.appendChild(r); });
    form.appendChild(K.row('Server Address', epIp)); form.appendChild(K.row('Server Port', epPort));
    form.appendChild(K.row('Server Countries', countries, { tip: 'Comma separated. Empty lets gluetun choose.' }));
    form.appendChild(K.row('Firewall', h('div', {}, fw, h('span', { class: 'dc-sub', text: ' On (recommended): gluetun blocks everything outside the tunnel.' }))));
    form.appendChild(K.row('Time Zone', tz)); form.appendChild(K.row('Log Level', level));
    function showType() { rOv.forEach(function (r) { r.hidden = type.value !== 'openvpn'; }); rWg.forEach(function (r) { r.hidden = type.value !== 'wireguard'; }); }
    type.addEventListener('change', showType); showType();

    // ---- qBittorrent ----
    body.appendChild(h('h2', { class: 'st-h2', text: 'qBittorrent' }));
    var qf = h('div', { class: 'fd-form' });
    body.appendChild(qf);
    var url = input(q.url), user = input(q.user, { maxlength: 64 }), pass = secretRow('Web UI Password', q.passwordSet, 'At least 8 characters. Written to qBittorrent as a salted hash, never as text.');
    var save = input(q.savePath), temp = input(q.tempPath), port = input(q.port);
    qf.appendChild(K.row('Address', url, { tip: 'How Castrarium reaches the Web UI. qBittorrent shares gluetun\'s network, so this is gluetun\'s name.' }));
    qf.appendChild(K.row('User Name', user, { required: true })); qf.appendChild(pass.row);
    qf.appendChild(K.row('Default Save Path', save, { tip: 'Inside /data/downloads, which qBittorrent and Castrarium both see.' }));
    qf.appendChild(K.row('Incomplete Downloads', temp)); qf.appendChild(K.row('Torrent Port', port));

    // ---- categories ----
    body.appendChild(h('h2', { class: 'st-h2', text: 'Categories' }));
    body.appendChild(h('p', { class: 'dc-sub', text: 'Castrarium touches only these categories in qBittorrent. "Apply to qBittorrent" creates the ones that are missing and corrects their save paths.' }));
    var catBox = h('div', { class: 'fd-form' });
    body.appendChild(catBox);
    var cats = (d.categories || []).map(function (c) { return { name: c.name, savePath: c.savePath }; });
    function paintCats() {
      catBox.textContent = '';
      cats.forEach(function (c, i) {
        var n = input(c.name, { maxlength: 63, 'aria-label': 'Category name' }), p = input(c.savePath, { 'aria-label': 'Save path' });
        n.addEventListener('input', function () { c.name = n.value; }); p.addEventListener('input', function () { c.savePath = p.value; });
        var rm = h('button', { type: 'button', class: 'k-btn', text: 'Remove' });
        rm.addEventListener('click', function () { cats.splice(i, 1); paintCats(); });
        catBox.appendChild(h('div', { class: 'fd-formacts', style: 'margin-bottom:8px' }, n, p, rm));
      });
      var add = h('button', { type: 'button', class: 'k-btn', text: 'Add Category' });
      add.addEventListener('click', function () { cats.push({ name: '', savePath: '/data/downloads/' }); paintCats(); });
      var apply = h('button', { type: 'button', class: 'k-btn', text: 'Apply to qBittorrent' });
      apply.addEventListener('click', function () {
        apply.disabled = true;
        A.call('POST', '/settings/downloaders/categories').then(function (r) {
          apply.disabled = false;
          if (r.ok) toast('success', r.data.created + ' created, ' + r.data.changed + ' changed in qBittorrent.'); else toast('error', msg(r, 'Could not set the categories.'));
        });
      });
      catBox.appendChild(h('div', { class: 'fd-formacts' }, add, apply));
    }
    paintCats();

    // ---- save ----
    var errBox = h('div', {});
    var saveBtn = h('button', { type: 'button', class: 'k-btn primary', text: 'Save Changes' });
    saveBtn.addEventListener('click', function () {
      errBox.textContent = ''; saveBtn.disabled = true;
      A.call('PUT', '/settings/downloaders', {
        vpn: { provider: provider.value.trim(), type: type.value, openvpnUser: ovUser.value, openvpnPassword: ovPass.input.value, wgPrivateKey: wgKey.input.value, wgAddresses: wgAddr.value,
          wgPresharedKey: wgPsk.input.value, wgPublicKey: wgPub.value, endpointIp: epIp.value, endpointPort: +epPort.value || 0,
          countries: countries.value.split(',').map(function (s) { return s.trim(); }).filter(Boolean), firewall: fw.checked, timezone: tz.value, logLevel: level.value },
        qbittorrent: { url: url.value, user: user.value, password: pass.input.value, savePath: save.value, tempPath: temp.value, port: +port.value || 0 },
        categories: cats
      }).then(function (r) {
        saveBtn.disabled = false;
        if (!r.ok) { errBox.appendChild(K.alert('error', msg(r, 'Could not save.'))); return; }
        [ovPass, wgKey, wgPsk, pass].forEach(function (s) { s.input.value = ''; });
        ovPass.input.placeholder = r.data.vpn.openvpnPasswordSet ? 'Saved. Leave empty to keep it.' : '';
        wgKey.input.placeholder = r.data.vpn.wgPrivateKeySet ? 'Saved. Leave empty to keep it.' : '';
        wgPsk.input.placeholder = r.data.vpn.wgPresharedKeySet ? 'Saved. Leave empty to keep it.' : '';
        pass.input.placeholder = r.data.qbittorrent.passwordSet ? 'Saved. Leave empty to keep it.' : '';
        toast('success', 'Downloader settings saved. Restart the containers to apply them.');
      });
    });
    body.appendChild(errBox);
    body.appendChild(h('div', { class: 'fd-formacts', style: 'margin-top:16px' }, saveBtn));
  }

  window.Downloaders = { page: page };
})();
