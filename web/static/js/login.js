// Sign-in page, a port of Seerr's: one form at a time (the media server's or the local one) and
// buttons for the other ways in, separated by "Or sign in with".
(function () {
  'use strict';
  var A = window.CastrariumAPI, UI = window.UI;
  var $ = function (id) { return document.getElementById(id); };
  var cfg = null, mediaFirst = true, busyNow = false;

  function show(el, on) { el.hidden = !on; }
  function err(text) { $('err-t').textContent = text || ''; show($('err'), !!text); }
  function name() { return cfg.mediaServerType === 3 ? 'Emby' : cfg.mediaServerType === 2 ? 'Jellyfin' : 'Media Server'; }

  function render() {
    var s = cfg, t = s.mediaServerType;
    var jf = s.mediaServerLogin && (t === 2 || t === 3);
    var plex = s.mediaServerLogin && t === 1;
    var useMedia = jf && (mediaFirst || !s.localLogin);
    var useLocal = s.localLogin && !useMedia;
    var forgot = !$('forgot').hidden && useLocal;
    var formVisible = (jf && useMedia) || useLocal || (jf && s.localLogin);
    show($('media'), useMedia);
    show($('local'), useLocal && !forgot);
    show($('forgot'), forgot);
    show($('toggle-forgot'), useLocal && s.emailConfigured);
    $('media-h').textContent = 'Login with ' + name();
    $('local-h').textContent = 'Login with ' + (s.applicationTitle || 'Castrarium');
    show($('qc-wrap'), useMedia && t === 2);
    var hint = $('local-hint');
    hint.hidden = !(useLocal && jf);
    hint.textContent = "If you haven't set an email address in your profile, use your " + name() + ' username instead.';

    // the other ways in
    show($('plex-login'), plex);
    var alt = $('alt-login');
    alt.textContent = '';
    var altOn = jf && s.localLogin;
    if (altOn) {
      var img = document.createElement('img'), label = document.createElement('span');
      img.alt = '';
      if (useMedia) { img.src = '/img/castrarium-icon.svg'; label.textContent = s.applicationTitle || 'Castrarium'; }
      else { img.src = t === 3 ? '/img/emby-icon-only.svg' : '/img/jellyfin-icon.svg'; label.textContent = name(); }
      alt.appendChild(img); alt.appendChild(label);
    }
    show(alt, altOn);
    var opts = (plex ? 1 : 0) + (altOn ? 1 : 0);
    var formUp = useMedia || useLocal;
    show($('or'), opts > 0 && formUp);
    show($('signin-header'), opts > 0 && !formUp);
    $('options').className = 'login-options' + (formUp ? '' : ' col');
    show($('options'), opts > 0);
    var big = plex && !formUp;
    $('plex-login').classList.toggle('large', big);
    $('plex-text').textContent = big ? 'Login with' : '';
  }
  function focusFirst() {
    var el = document.querySelector('#media:not([hidden]) input, #local:not([hidden]) input');
    if (el) el.focus();
  }

  // password show / hide, as Seerr's SensitiveInput
  document.querySelectorAll('.eye').forEach(function (b) {
    function paint(hidden) { b.textContent = ''; b.appendChild(UI.icon(hidden ? 'eye' : 'eyeoff')); b.setAttribute('aria-label', hidden ? 'Show password' : 'Hide password'); }
    paint(true);
    b.addEventListener('click', function () {
      var i = $(b.dataset.for), hide = i.type === 'text';
      i.type = hide ? 'password' : 'text'; paint(hide); i.focus();
    });
  });

  A.state({ probe: true }).then(function (s) {
    if (!s.pub.initialized) { location.replace('/setup'); return; }
    if (s.me) { location.replace('/'); return; }
    if (s.pub.applicationTitle) document.title = 'Sign In - ' + s.pub.applicationTitle;
    cfg = s.pub;
    UI.hydrate();
    // the media server's own Forgot Password page, when an outside address is known (as Seerr shows it)
    if (s.pub.mediaServerLogin && (s.pub.mediaServerType === 2 || s.pub.mediaServerType === 3)) {
      A.call('GET', '/auth/jellyfin/links').then(function (r) { if (r.ok && r.data.forgotPasswordUrl) { var a = $('jf-forgot'); a.href = r.data.forgotPasswordUrl; a.hidden = false; } });
    }
    render();
    if (!s.pub.localLogin && !s.pub.mediaServerLogin) err('Sign-in is disabled. Ask an administrator.');
    focusFirst();
  }).catch(function () { err('Could not reach the server. Try again in a moment.'); });

  $('alt-login').addEventListener('click', function () { mediaFirst = !mediaFirst; err(''); render(); focusFirst(); });

  function submitState(btn, textEl, on, idle) { btn.disabled = on; textEl.textContent = on ? 'Signing In…' : idle; }

  // ---- local ----
  $('local').addEventListener('submit', function (ev) {
    ev.preventDefault();
    err('');
    var e = $('email').value, p = $('password').value, bad = false;
    $('e-email').hidden = !!e.trim() || !(bad = true); $('e-email').textContent = 'You must provide a valid email address';
    if (!e.trim()) { $('e-email').hidden = false; } else { $('e-email').hidden = true; }
    if (!p) { $('e-password').hidden = false; $('e-password').textContent = 'You must provide a password'; bad = true; } else { $('e-password').hidden = true; }
    if (!e.trim()) bad = true;
    if (bad) return;
    submitState($('local-submit'), $('local-submit-t'), true);
    A.call('POST', '/auth/local', { email: e.trim(), password: p }).then(function (r) {
      if (r.ok) { location.replace('/'); return; }
      submitState($('local-submit'), $('local-submit-t'), false, 'Sign In');
      if (r.status === 429) err('Too many attempts. Try again in ' + Math.ceil((r.retryAfter || 900) / 60) + ' minutes.');
      else err(r.status === 403 || r.status === 401 ? 'The email address or password is incorrect.' : 'Something went wrong while trying to sign in.');
    }).catch(function () { submitState($('local-submit'), $('local-submit-t'), false, 'Sign In'); err('Something went wrong while trying to sign in.'); });
  });

  // ---- forgot password ----
  $('toggle-forgot').addEventListener('click', function () { show($('forgot'), true); err(''); render(); $('forgot-email').focus(); });
  $('back-signin').addEventListener('click', function () { show($('forgot'), false); err(''); render(); focusFirst(); });
  $('forgot').addEventListener('submit', function (ev) {
    ev.preventDefault();
    var b = $('forgot-submit');
    b.disabled = true;
    A.call('POST', '/auth/reset-password', { email: $('forgot-email').value.trim() }).then(function (r) {
      b.disabled = false;
      if (r.status === 429) UI.toast('Too many requests. Try again later.', 'error');
      else UI.toast('If that address belongs to an account, a reset link is on its way.', 'success');
    }).catch(function () { b.disabled = false; UI.toast('Something went wrong.', 'error'); });
  });

  // ---- Jellyfin / Emby ----
  var JF = {
    INVALID_URL: function () { return 'Unable to connect to ' + name() + ' server.'; },
    CONNECTION_ERROR: function () { return 'Unable to connect to ' + name() + ' server.'; },
    INVALID_CREDENTIALS: function () { return 'The username or password is incorrect.'; },
    NOT_ADMIN: function () { return 'You must use an admin account to sign in.'; },
    NO_ADMIN_USER: function () { return 'No admin user found on the server.'; }
  };
  function jfFail(r) {
    var c = r.data && r.data.error;
    if (r.status === 429) return err('Too many attempts. Try again later.');
    err(JF[c] ? JF[c]() : c === 'ACCESS_DENIED' ? 'This account has not been given access. Ask an administrator.' : 'Something went wrong while trying to sign in.');
  }
  $('media').addEventListener('submit', function (ev) {
    ev.preventDefault();
    err('');
    var u = $('jf-username').value.trim(), p = $('jf-password').value;
    if (!u) { err('Username required'); return; }
    submitState($('media-submit'), $('media-submit-t'), true);
    var body = { username: u, password: p };
    if (/^[^\s@]+@[^\s@]+$/.test(u)) body.email = u; // Seerr sends the username as the email; only an address is valid here
    A.call('POST', '/auth/jellyfin', body).then(function (r) {
      if (r.ok) { location.replace('/'); return; }
      submitState($('media-submit'), $('media-submit-t'), false, 'Sign In');
      jfFail(r);
    }).catch(function () { submitState($('media-submit'), $('media-submit-t'), false, 'Sign In'); err('Something went wrong while trying to sign in.'); });
  });

  // Quick Connect: a modal with the code, polled until the user enters it in their Jellyfin app
  $('qc-start').addEventListener('click', function () {
    err('');
    var timer = null, closed = false;
    var bg = document.createElement('div'); bg.className = 'modal-bg';
    var m = document.createElement('div'); m.className = 'modal';
    m.innerHTML = '<div class="mh"><div class="mt"></div><div class="ms"></div></div><div class="mb"><div class="mi"></div><div class="code">…</div></div><div class="mf"><button class="btn" type="button">Cancel</button></div>';
    m.querySelector('.mt').textContent = 'Quick Connect';
    m.querySelector('.ms').textContent = 'Sign in with Quick Connect';
    m.querySelector('.mi').textContent = 'Enter this code in your ' + name() + ' app';
    bg.appendChild(m); $('qc-modal').appendChild(bg);
    function close() { closed = true; if (timer) clearInterval(timer); if (bg.parentNode) bg.parentNode.removeChild(bg); }
    m.querySelector('.btn').addEventListener('click', close);
    A.call('POST', '/auth/jellyfin/quickconnect/initiate').then(function (r) {
      if (closed) return;
      if (!r.ok) { close(); UI.toast('Quick Connect failed. Please try again.', 'error'); return; }
      m.querySelector('.code').textContent = r.data.code;
      var secret = r.data.secret, tries = 0;
      timer = setInterval(function () {
        if (++tries > 90) { close(); return; } // about three minutes
        A.call('GET', '/auth/jellyfin/quickconnect/check?secret=' + encodeURIComponent(secret)).then(function (c) {
          if (closed || !c.ok || !c.data.authenticated) return;
          clearInterval(timer); timer = null;
          A.call('POST', '/auth/jellyfin/quickconnect/authenticate', { secret: secret }).then(function (a) {
            if (a.ok) location.replace('/'); else { close(); UI.toast('Quick Connect failed. Please try again.', 'error'); }
          });
        });
      }, 2000);
    });
  });

  // ---- Plex: the popup opens inside the click ----
  var PLEX = {
    POPUP_BLOCKED: 'Unable to open the Plex login window. Please allow popups for this site and try again.',
    PIN_EXPIRED: 'Plex PIN expired before login completed.',
    INVALID_TOKEN: 'Plex did not accept the sign-in. Try again.',
    CONNECTION_ERROR: 'Unable to connect to Plex.',
    ACCESS_DENIED: 'This Plex account does not have access to the server.',
    EMAIL_IN_USE: 'That email address is already in use.',
    MEDIA_SERVER_LOGIN_DISABLED: 'Plex sign-in is turned off.'
  };
  $('plex-login').addEventListener('click', function () {
    var b = $('plex-login');
    err('');
    var run = A.plexLogin();
    b.disabled = true; $('plex-spin').hidden = false;
    run.promise.then(function (r) {
      if (r.ok) { location.replace('/'); return; }
      b.disabled = false; $('plex-spin').hidden = true;
      if (r.data && r.data.error === 'CANCELLED') return;
      err(r.status === 429 ? 'Too many attempts. Try again later.' : (r.data && PLEX[r.data.error]) || 'Something went wrong while trying to sign in.');
    });
  });
})();
