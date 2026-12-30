(function () {
  'use strict';
  var A = window.CastrariumAPI;
  var $ = function (id) { return document.getElementById(id); };
  var token = decodeURIComponent(location.pathname.split('/').filter(Boolean)[1] || '');

  function msg(text, kind) {
    var m = $('msg');
    m.textContent = text;
    m.className = 'alert ' + (kind || 'danger') + ' auth-msg';
    m.hidden = !text;
  }

  $('reset').addEventListener('submit', function (ev) {
    ev.preventDefault();
    msg('');
    var pw = $('password').value;
    if (pw.length < 8 || pw.length > 128) { msg('The password must be 8 to 128 characters.'); return; }
    if (pw !== $('confirm').value) { msg('The two passwords do not match.'); return; }
    var f = ev.target;
    f.querySelectorAll('button, input').forEach(function (e) { e.disabled = true; });
    A.call('POST', '/auth/reset-password/' + encodeURIComponent(token), { password: pw }).then(function (r) {
      if (r.ok) {
        f.hidden = true;
        msg('Your password has been changed. Redirecting to sign in…', 'info');
        setTimeout(function () { location.replace('/login'); }, 1500);
        return;
      }
      f.querySelectorAll('button, input').forEach(function (e) { e.disabled = false; });
      msg(r.status === 429 ? 'Too many attempts. Try again later.' : (r.data && r.data.error) || 'Unable to reset the password.');
    }).catch(function () {
      f.querySelectorAll('button, input').forEach(function (e) { e.disabled = false; });
      msg('Could not reach the server.');
    });
  });
})();
