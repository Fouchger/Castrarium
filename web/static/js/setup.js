// First-run wizard, a port of Seerr's setup: 1 Choose Server Type, 2 Sign In, 3 Configure Media
// Server (Finish Setup is on this step). The server decides how far setup got, so a reload resumes at the
// right step. Text, order and behaviour follow Seerr. The one deliberate difference: there is no
// "Configure Services" step (Castrarium never connects to Radarr, Sonarr or Seerr; it replaces them).
// Note: Finish Setup ends the wizard.
(function () {
  'use strict';
  var A = window.CastrariumAPI, UI = window.UI;
  var $ = function (id) { return document.getElementById(id); };
  var serverType = 0, plexRun = null, libs = [], servers = null, presets = [];
  var NAMES = { 1: 'Plex', 2: 'Jellyfin', 3: 'Emby' };
  function name() { return NAMES[serverType] || 'Media Server'; }

  // ---- steps bar ----
  var PANES = { 1: 'step1', '2plex': 'step2plex', '2jf': 'step2jf', 3: 'step3' };
  function show(n, pane) {
    Object.keys(PANES).forEach(function (k) { $(PANES[k]).hidden = k !== pane; });
    for (var i = 1; i <= 3; i++) {
      var li = $('sn' + i), num = li.querySelector('.n');
      li.className = i < n ? 'done' : i === n ? 'on' : '';
      num.textContent = '';
      if (i < n) num.appendChild(UI.icon('check')); else num.textContent = String(i);
    }
  }
  function toStart() { serverType = 0; show(1, '1'); }

  // ---- resume ----
  A.state({ probe: true }).then(function (s) {
    if (s.pub.initialized) { location.replace(s.me ? '/' : '/login'); return; }
    if (s.me && s.pub.mediaServerType !== 4) { serverType = s.pub.mediaServerType; configure(); }
  }).catch(function () { UI.toast('Could not reach the server.', 'error'); });

  document.querySelectorAll('#step1 [data-type]').forEach(function (b) {
    b.addEventListener('click', function () {
      serverType = parseInt(b.dataset.type, 10);
      if (serverType === 1) { show(2, '2plex'); return; }
      $('jf-sub').textContent = 'Enter your ' + name() + ' details';
      $('hostname-l').textContent = name() + ' URL';
      $('hostname').placeholder = name() + ' URL';
      $('tip-email').textContent = 'Address does not need to be associated with your ' + name() + ' instance.';
      $('tip-urlbase').textContent =
        'If you set a Base URL in ' + name() + ' (Dashboard > Networking), enter it here (e.g. /' + name().toLowerCase() + '). Leave blank otherwise.';
      hideTips();
      show(2, '2jf');
    });
  });
  // The hints next to a field label: a button that shows or hides the text (keyboard, touch and mouse alike; Escape closes).
  function hideTips() {
    document.querySelectorAll('.tip-btn').forEach(function (b) { b.setAttribute('aria-expanded', 'false'); $(b.getAttribute('aria-controls')).hidden = true; });
  }
  document.querySelectorAll('.tip-btn').forEach(function (b) {
    b.addEventListener('click', function () {
      var t = $(b.getAttribute('aria-controls')), open = t.hidden;
      t.hidden = !open; b.setAttribute('aria-expanded', open ? 'true' : 'false');
    });
    b.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { $(b.getAttribute('aria-controls')).hidden = true; b.setAttribute('aria-expanded', 'false'); }
    });
  });
  $('back-plex').addEventListener('click', toStart);
  $('back-jf').addEventListener('click', toStart);

  // ---- 2: Plex. The popup opens inside the click; see api.js ----
  $('plex-login').addEventListener('click', function () {
    var b = $('plex-login');
    plexRun = A.plexLogin();
    b.disabled = true;
    $('plex-spin').hidden = false;
    plexRun.promise.then(function (r) {
      plexRun = null; b.disabled = false; $('plex-spin').hidden = true;
      if (r.ok) { configure(); return; }
      // Seerr fails silently here and lets the user try again.
      if (r.data && r.data.error === 'POPUP_BLOCKED') UI.toast('Unable to open the Plex login window. Please allow popups for this site and try again.', 'error');
    });
  });

  // ---- 2: Jellyfin / Emby ----
  var touched = {};
  function jfValues() {
    return { hostname: $('hostname').value.trim(), port: $('port').value.trim(), useSsl: $('useSsl').checked, urlBase: $('urlBase').value.trim(),
      email: $('email').value.trim(), username: $('username').value.trim(), password: $('password').value };
  }
  function jfErrors(v) {
    var e = {};
    if (!v.hostname) e.hostname = name() + ' URL required';
    if (!/^\d+$/.test(v.port) || +v.port < 1 || +v.port > 65535) e.port = 'You must provide a valid port number';
    if (v.urlBase && v.urlBase.charAt(0) !== '/') e.urlBase = 'URL base must have a leading slash';
    else if (v.urlBase && v.urlBase.slice(-1) === '/') e.urlBase = 'URL base must not end in a trailing slash';
    if (!v.email) e.email = 'You must provide a valid email address';
    else if (!/^[^\s@]+@[^\s@]+$/.test(v.email)) e.email = 'Valid email required';
    if (!v.username) e.username = 'Username required';
    return e;
  }
  function jfRender() {
    var v = jfValues(), errs = jfErrors(v), any = false;
    ['hostname', 'port', 'urlBase', 'email', 'username'].forEach(function (k) {
      var box = $('e-' + k), on = touched[k] && errs[k];
      box.hidden = !on; box.textContent = on ? errs[k] : '';
    });
    Object.keys(touched).forEach(function (k) { if (errs[k]) any = true; });
    $('jf-submit').disabled = any;
    $('proto').textContent = v.useSsl ? 'https://' : 'http://';
    return errs;
  }
  ['hostname', 'port', 'urlBase', 'email', 'username', 'password'].forEach(function (k) {
    $(k).addEventListener('input', function () { touched[k] = true; jfRender(); });
    $(k).addEventListener('blur', function () { touched[k] = true; jfRender(); });
  });
  // The SSL switch moves the port between the two defaults (8096 and 443) but never overwrites a port the person typed.
  $('useSsl').addEventListener('change', function () {
    var on = $('useSsl').checked, cur = $('port').value.trim();
    if (cur === '' || cur === String(on ? 8096 : 443)) { $('port').value = on ? 443 : 8096; touched.port = true; }
    jfRender();
  });

  $('jf-form').addEventListener('submit', function (ev) {
    ev.preventDefault();
    ['hostname', 'port', 'urlBase', 'email', 'username'].forEach(function (k) { touched[k] = true; });
    var v = jfValues();
    if (Object.keys(jfRender()).length) return;
    var b = $('jf-submit');
    b.disabled = true; b.textContent = 'Signing In…';
    A.call('POST', '/auth/jellyfin', { username: v.username, password: v.password, hostname: v.hostname, port: +v.port, useSsl: v.useSsl,
      urlBase: v.urlBase, email: v.email, serverType: serverType }).then(function (r) {
      b.textContent = 'Sign In'; jfRender();
      if (r.ok) { $('password').value = ''; configure(); return; }
      var code = r.data && r.data.error, msg = 'Something went wrong while trying to sign in.';
      if (code === 'INVALID_URL' || code === 'CONNECTION_ERROR') msg = 'Unable to connect to ' + name() + ' server.';
      else if (code === 'INVALID_CREDENTIALS') msg = 'The username or password is incorrect.';
      else if (code === 'NOT_ADMIN') msg = 'You must use an admin account to sign in.';
      else if (code === 'NO_ADMIN_USER') msg = 'No admin user found on the server.';
      UI.toast(msg, 'error');
    }).catch(function () { b.textContent = 'Sign In'; jfRender(); UI.toast('Something went wrong while trying to sign in.', 'error'); });
  });

  // ---- 3: Configure Media Server ----
  function base() { return serverType === 1 ? "/settings/plex" : "/settings/jellyfin"; }
  function configure() {
    show(3, '3');
    var plex = serverType === 1;
    $('s3plex').hidden = !plex;
    $('s3jf').hidden = plex;
    $('s3jf-settings').hidden = plex;
    $('plex-libs-head').hidden = !plex;
    $('libs-block').hidden = false;
    $('finish').disabled = true;
    $('scan-d').textContent = plex
      ? "Normally, this will only be run once every 24 hours. Castrarium will check your Plex server's recently added more aggressively. If this is your first time configuring Plex, a one-time full manual library scan is recommended!"
      : "Normally, this will only be run once every 24 hours. Castrarium will check your " + name() + " server's recently added more aggressively. If this is your first time configuring Castrarium, a one-time full manual library scan is recommended!";
    if (!plex) {
      $('jf-libs-h').textContent = name() + ' Libraries';
      $('jf-libs-d').textContent = 'The libraries ' + name() + ' scans for titles. Click the button below if no libraries are listed.';
      $('jfs-h').textContent = name() + ' Settings';
      $('jfs-d').textContent = 'Optionally change the address of your ' + name() + ' server.';
    }
    A.call("GET", base() + "/sync").then(function (s) { if (s.ok && paintScan(s.data)) pollScan(); });
    A.call('GET', plex ? '/settings/plex' : '/settings/jellyfin').then(function (r) {
      if (!r.ok) return;
      if (plex) {
        $('p-host').value = r.data.ip || ''; $('p-port').value = r.data.port || 32400; $('p-ssl').checked = !!r.data.useSsl; $('p-web').value = r.data.webAppUrl || '';
        $('p-proto').textContent = r.data.useSsl ? 'https://' : 'http://';
      } else {
        $('j-host').value = r.data.hostname || ''; $('j-port').value = r.data.port || 8096; $('j-ssl').checked = !!r.data.useSsl; $('j-base').value = r.data.urlBase || '';
        $('j-proto').textContent = r.data.useSsl ? 'https://' : 'http://';
      }
      libs = r.data.libraries || [];
      renderLibs();
      if (!plex && !libs.length) syncLibraries();
      $('sync').disabled = plex && !r.data.ip;
    });
  }

  // focusAt: the index of the switch to give the focus back to, because the list is rebuilt on every change.
  function renderLibs(focusAt) {
    var ul = $('libs');
    ul.textContent = '';
    libs.forEach(function (l) {
      var li = document.createElement('li'); li.className = 'lib-item';
      var inn = document.createElement('div'); inn.className = 'in';
      var nm = document.createElement('div'); nm.className = 'name'; nm.textContent = l.name;
      var wrap = document.createElement('div'); wrap.className = 'sw-wrap';
      var sw = document.createElement('span'); sw.className = 'sw'; sw.tabIndex = 0; sw.setAttribute('role', 'checkbox'); sw.setAttribute('aria-checked', l.enabled ? 'true' : 'false');
      sw.setAttribute('aria-label', l.name); // the switch is named after its library
      var k = document.createElement('span'); k.className = 'k';
      var x = UI.icon('x', 'x'), c = UI.icon('check', 'c'); k.appendChild(x); k.appendChild(c); sw.appendChild(k);
      function toggle() { toggleLib(l); }
      sw.addEventListener('click', toggle);
      // A checkbox toggles with Space (and, here, Enter); Space must not scroll the page.
      sw.addEventListener('keydown', function (e) {
        if (e.key === ' ' || e.key === 'Spacebar' || e.key === 'Enter') { e.preventDefault(); if (!e.repeat) toggle(); }
      });
      wrap.appendChild(sw); inn.appendChild(nm); inn.appendChild(wrap); li.appendChild(inn); ul.appendChild(li);
    });
    $('finish').disabled = !libs.some(function (l) { return l.enabled; });
    if (focusAt >= 0 && ul.children[focusAt]) ul.children[focusAt].querySelector('.sw').focus();
  }
  function toggleLib(l) {
    l.enabled = !l.enabled;
    renderLibs(libs.indexOf(l));
    A.call("PUT", base() + "/library/" + encodeURIComponent(l.id), { enabled: l.enabled }).then(function (r) {
      if (!r.ok) { l.enabled = !l.enabled; renderLibs(libs.indexOf(l)); UI.toast('Failed to update library.', 'error'); }
    });
  }
  function syncLibraries() {
    var b = $('sync');
    b.disabled = true; b.classList.add('on'); $('sync-t').textContent = 'Syncing…';
    return A.call("POST", base() + "/library/sync").then(function (r) {
      b.disabled = false; b.classList.remove('on'); $('sync-t').textContent = 'Sync Libraries';
      if (r.ok) { libs = r.data; renderLibs(); return; }
      var e = r.data && r.data.error;
      UI.toast(e === 'CONNECTION_ERROR' ? 'Unable to connect to ' + name() + ' server.' : serverType === 1 ? 'Failed to sync Plex libraries.' : 'Something went wrong while syncing libraries', 'error');
    });
  }
  $("sync").addEventListener("click", syncLibraries);

  // ---- manual library scan: progress polled once a second, as Seerr does ----
  var scanTimer = null;
  function badge(text, cls) { var s = document.createElement("span"); s.className = "badge " + cls; s.textContent = text; return s; }
  // A library can finish between two polls, so the bar would jump to the next one (or to "Not running")
  // without ever reaching 100%. Show the finished library full for a moment first.
  var lastLib = null, hold = false;
  function paintScan(s) {
    var cur = s.running && s.currentLibrary ? s.currentLibrary.id : null;
    if (!hold && lastLib && lastLib.id !== cur && lastLib.total > 0) {
      hold = true;
      $("scan-t").textContent = lastLib.total + " of " + lastLib.total;
      $("scan-fill").style.width = "100%";
      $("scan").hidden = true; $("scan-cancel").hidden = false;
      lastLib = null;
      setTimeout(function () { hold = false; paintScan(s); }, 900);
      return true;
    }
    if (hold) return true;
    lastLib = cur ? { id: cur, total: s.total } : null;
    var running = !!s.running;
    $("scan-t").textContent = running ? s.progress + " of " + s.total : "Not running";
    $("scan-fill").style.width = running && s.total ? Math.round(s.progress / s.total * 100) + "%" : "0";
    var box = $("scan-badges");
    box.textContent = "";
    if (running) {
      if (s.currentLibrary) box.appendChild(badge("Current Library: " + s.currentLibrary.name, "cur"));
      var at = (s.libraries || []).findIndex(function (l) { return s.currentLibrary && l.id === s.currentLibrary.id; });
      box.appendChild(badge("Libraries Remaining: " + (s.currentLibrary ? (s.libraries || []).slice(at + 1).length : 0), "warn"));
    }
    $("scan").hidden = running;
    $("scan-cancel").hidden = !running;
    return running;
  }
  function pollScan() {
    if (scanTimer) return;
    scanTimer = setInterval(function () {
      A.call("GET", base() + "/sync").then(function (r) { if (r.ok && !paintScan(r.data)) { clearInterval(scanTimer); scanTimer = null; } });
    }, 1000);
  }
  $("scan").addEventListener("click", function () {
    A.call("POST", base() + "/sync", { start: true }).then(function (r) { if (r.ok) { paintScan(r.data); pollScan(); } else UI.toast("Something went wrong.", "error"); });
  });
  $("scan-cancel").addEventListener("click", function () {
    lastLib = null; // a cancelled library did not finish, so do not show it as full
    A.call("POST", base() + "/sync", { cancel: true }).then(function (r) { if (r.ok) paintScan(r.data); });
  });

  // A host name or IP address only: a scheme, path, port or space in it is a typo, and the message says so.
  function hostError(v) {
    if (!v) return 'You must provide a valid hostname or IP address';
    if (/:\/\/|\//.test(v)) return 'Enter the host name or IP address only, without http:// or a path';
    if (/\s/.test(v)) return 'The hostname must not contain spaces';
    if (/^[0-9a-fA-F:.]*:[0-9a-fA-F:.]*$/.test(v) || /^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$/.test(v)) return '';
    return 'You must provide a valid hostname or IP address';
  }
  // What went wrong saving the Plex server, by the code the server gives: a typo, an unreachable server and a server
  // the signed-in account does not own are different problems.
  function plexSaveError(code) {
    if (code === 'INVALID_URL' || code === 'INVALID_PORT') return 'The server address is not valid. Check the hostname and the port.';
    if (code === 'CONNECTION_ERROR') return 'Could not reach a Plex server at that address. Check the hostname, the port and the SSL setting.';
    if (code === 'NOT_OWNED') return 'That server is not owned by the Plex account you signed in with.';
    return 'Failed to connect to Plex.';
  }

  // Plex settings form
  var pLoading = false;
  function pErrors() {
    var e = {};
    var phe = hostError($('p-host').value.trim()); if (phe) e.phost = phe;
    if (!/^\d+$/.test($('p-port').value.trim()) || +$('p-port').value < 1 || +$('p-port').value > 65535) e.pport = 'You must provide a valid port number';
    var w = $('p-web').value.trim();
    if (w && !/^https?:\/\/[^\s/]+/.test(w)) e.pweb = 'You must provide a valid URL';
    else if (w && /\/$/.test(w) && false) e.pweb = 'URL must not end in a trailing slash';
    return e;
  }
  var pTouched = {};
  function pRender() {
    var e = pErrors();
    ["phost", "pport", "pweb"].forEach(function (k) { var on = pTouched[k] && e[k]; $("e-" + k).hidden = !on; $("e-" + k).textContent = on ? e[k] : ""; });
    $('p-proto').textContent = $('p-ssl').checked ? 'https://' : 'http://';
    $('p-save').disabled = pLoading || Object.keys(e).length > 0;
  }
  [["p-host", "phost"], ["p-port", "pport"], ["p-web", "pweb"]].forEach(function (x) {
    $(x[0]).addEventListener("input", function () { pTouched[x[1]] = true; pRender(); });
    $(x[0]).addEventListener("blur", function () { pTouched[x[1]] = true; pRender(); });
  });
  $('p-ssl').addEventListener('change', pRender);

  $('refresh').appendChild(UI.icon('refresh'));
  $('refresh').addEventListener('click', function () {
    var btn = $('refresh');
    btn.classList.add('on'); btn.disabled = true;
    var sel = $('preset');
    sel.disabled = true; sel.options[0].textContent = 'Retrieving servers…';
    var close = UI.toast('Retrieving server list from Plex…', 'info', false);
    A.call('GET', '/settings/plex/devices/servers').then(function (r) {
      close(); btn.classList.remove('on'); btn.disabled = false;
      if (!r.ok) { sel.options[0].textContent = 'Press the button to load available servers'; UI.toast('Failed to retrieve Plex server list.', 'error'); return; }
      servers = r.data;
      presets = [];
      servers.forEach(function (dev) {
        (dev.connection || []).forEach(function (c) {
          presets.push({ name: dev.name, ssl: c.protocol === 'https', address: c.address, port: c.port, local: !!c.local, status: c.status === 200, message: c.message || '' });
        });
      });
      // as Seerr: working connections first, secure before plain
      presets = presets.map(function (p, i) { p.i = i; return p; }).sort(function (a, b) { return (b.status - a.status) || (b.ssl - a.ssl) || (a.i - b.i); });
      sel.textContent = '';
      var m = document.createElement('option'); m.value = 'manual'; m.textContent = 'Manual configuration'; sel.appendChild(m);
      presets.forEach(function (p, i) {
        var o = document.createElement('option'); o.value = String(i); o.disabled = !p.status;
        o.textContent = p.name + ' (' + p.address + ') [' + (p.local ? 'local' : 'remote') + ']' + (p.ssl ? ' [secure]' : '') + (p.status ? '' : ' (' + p.message + ')');
        sel.appendChild(o);
      });
      sel.disabled = false;
      UI.toast('Plex server list retrieved successfully!', 'success');
    }).catch(function () { close(); btn.classList.remove('on'); btn.disabled = false; UI.toast('Failed to retrieve Plex server list.', 'error'); });
  });
  $('preset').addEventListener('change', function () {
    var p = presets[Number(this.value)];
    if (!p) return; // "Manual configuration" leaves the fields as they are
    $('p-host').value = p.address; $('p-port').value = p.port; $('p-ssl').checked = p.ssl;
    pRender();
  });

  $('plex-form').addEventListener('submit', function (ev) {
    ev.preventDefault();
    if (Object.keys(pErrors()).length) return;
    pLoading = true; pRender();
    $('p-save-t').textContent = 'Saving…';
    var close = UI.toast('Attempting to connect to Plex…', 'info', false);
    A.call('POST', '/settings/plex', { ip: $('p-host').value.trim(), port: +$('p-port').value, useSsl: $('p-ssl').checked, webAppUrl: $('p-web').value.trim() }).then(function (r) {
      pLoading = false; $('p-save-t').textContent = 'Save Changes'; pRender(); close();
      if (!r.ok) { UI.toast(plexSaveError(r.data && r.data.error), 'error'); return; }
      $('sync').disabled = false;
      syncLibraries();
      UI.toast('Plex connection established successfully!', 'success');
    }).catch(function () { pLoading = false; $('p-save-t').textContent = 'Save Changes'; pRender(); close(); UI.toast('Failed to connect to Plex.', 'error'); });
  });

  // Jellyfin / Emby settings form
  function jsErrors() {
    var e = {}, base = $('j-base').value.trim();
    var jhe = hostError($('j-host').value.trim()); if (jhe) e.jhost = jhe;
    if (!/^\d+$/.test($('j-port').value.trim()) || +$('j-port').value < 1 || +$('j-port').value > 65535) e.jport = 'You must provide a valid port number';
    if (base && base.charAt(0) !== '/') e.jbase = 'URL base must have a leading slash';
    else if (base && base.slice(-1) === '/') e.jbase = 'URL base must not end in a trailing slash';
    return e;
  }
  var jTouched = {};
  function jsRender() {
    var e = jsErrors();
    ["jhost", "jport", "jbase"].forEach(function (k) { var on = jTouched[k] && e[k]; $("e-" + k).hidden = !on; $("e-" + k).textContent = on ? e[k] : ""; });
    $('j-proto').textContent = $('j-ssl').checked ? 'https://' : 'http://';
    $('j-save').disabled = Object.keys(e).length > 0;
  }
  [["j-host", "jhost"], ["j-port", "jport"], ["j-base", "jbase"]].forEach(function (x) {
    $(x[0]).addEventListener("input", function () { jTouched[x[1]] = true; jsRender(); });
    $(x[0]).addEventListener("blur", function () { jTouched[x[1]] = true; jsRender(); });
  });
  $('j-ssl').addEventListener('change', jsRender);
  $('jfs-form').addEventListener('submit', function (ev) {
    ev.preventDefault();
    if (Object.keys(jsErrors()).length) return;
    $('j-save').disabled = true; $('j-save-t').textContent = 'Saving…';
    A.call('POST', '/settings/jellyfin', { hostname: $('j-host').value.trim(), port: +$('j-port').value, useSsl: $('j-ssl').checked, urlBase: $('j-base').value.trim(), serverType: serverType }).then(function (r) {
      $('j-save-t').textContent = 'Save Changes'; jsRender();
      if (r.ok) { UI.toast(name() + ' settings saved successfully!', 'success'); syncLibraries(); }
      else UI.toast(r.data && r.data.error === 'INVALID_PORT' ? 'The port must be a number from 1 to 65535.' : r.data && (r.data.error === 'INVALID_URL' || r.data.error === 'CONNECTION_ERROR') ? 'Unable to connect to ' + name() + ' server.' : 'Something went wrong while saving ' + name() + ' settings.', 'error');
    });
  });

  // ---- Finish: the last step of the wizard (Finish Setup sits under the libraries) ----
  $('finish').addEventListener('click', function () {
    var b = $('finish');
    b.disabled = true; b.textContent = 'Finishing…';
    A.call('POST', '/settings/initialize').then(function (r) {
      if (r.ok) location.replace('/'); else { b.disabled = false; b.textContent = 'Finish Setup'; UI.toast(r.data && r.data.error === 'SETUP_INCOMPLETE' ? 'Save a media server and enable at least one library before finishing setup.' : 'Something went wrong.', 'error'); }
    });
  });
  jfRender(); pRender(); jsRender();
  document.querySelectorAll('#refresh svg, #sync svg').forEach(function () {});
})();
