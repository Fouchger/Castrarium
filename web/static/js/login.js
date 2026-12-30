(function () {
  'use strict';
  var A = window.CastrariumAPI;
  var $ = function (id) { return document.getElementById(id); };

  function show(el, on) { el.hidden = !on; }
  function msg(text, kind) {
    var m = $('msg');
    m.textContent = text;
    m.className = 'alert ' + (kind || 'danger') + ' auth-msg';
    show(m, !!text);
  }
  function busy(form, on) {
    form.querySelectorAll('button, input').forEach(function (e) { e.disabled = on; });
  }

  A.state().then(function (s) {
    if (!s.pub.initialized) { location.replace('/setup'); return; }
    if (s.me) { location.replace('/'); return; }
    if (s.pub.applicationTitle) document.title = 'Sign in · ' + s.pub.applicationTitle;
    show($('local'), s.pub.localLogin);
    show($('toggle-forgot'), s.pub.localLogin && s.pub.emailConfigured);
    if (!s.pub.localLogin && !s.pub.mediaServerLogin) msg('Sign-in is disabled. Ask an administrator.');
    if (s.pub.localLogin) $('email').focus();
  }).catch(function () { msg('Could not reach the server. Try again in a moment.'); });

  $('local').addEventListener('submit', function (ev) {
    ev.preventDefault();
    msg('');
    var f = ev.target;
    if (!$('email').value || !$('password').value) { msg('Enter your email address and password.'); return; }
    busy(f, true);
    A.call('POST', '/auth/local', { email: $('email').value, password: $('password').value }).then(function (r) {
      if (r.ok) { location.replace('/'); return; }
      busy(f, false);
      if (r.status === 429) msg('Too many attempts. Try again in ' + Math.ceil((r.retryAfter || 900) / 60) + ' minutes.');
      else msg(r.data && r.data.error ? r.data.error : 'Sign-in failed.');
      $('password').value = '';
      $('password').focus();
    }).catch(function () { busy(f, false); msg('Could not reach the server.'); });
  });

  $('toggle-forgot').addEventListener('click', function () {
    var open = $('forgot').hidden;
    show($('forgot'), open);
    show($('local'), !open);
    this.textContent = open ? 'Back to sign in' : 'Forgot your password?';
    msg('');
  });

  $('forgot').addEventListener('submit', function (ev) {
    ev.preventDefault();
    var f = ev.target;
    busy(f, true);
    A.call('POST', '/auth/reset-password', { email: $('forgot-email').value }).then(function (r) {
      busy(f, false);
      if (r.status === 429) msg('Too many requests. Try again later.');
      else msg('If that address belongs to an account, a reset link is on its way.', 'info');
    }).catch(function () { busy(f, false); msg('Could not reach the server.'); });
  });
})();
