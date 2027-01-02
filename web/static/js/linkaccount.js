// Link Account (Profile > Linked Accounts), as in Seerr: a Plex account through the plex.tv window, a Jellyfin or Emby
// account by the name and password the person uses there. The server checks them; nothing is kept in the browser.
(function () {
  'use strict';
  var K = window.K, h = K.h, A = window.CastrariumAPI;
  var MSG = {
    ALREADY_LINKED: 'That account is already linked to a user.',
    INVALID_TOKEN: 'Plex did not accept the sign-in. Try again.',
    CONNECTION_ERROR: 'Unable to connect to the media server.',
    INVALID_CREDENTIALS: 'The username or password is not right.',
    POPUP_BLOCKED: 'The sign-in window was blocked. Allow pop-ups for this site and try again.',
    PIN_EXPIRED: 'The sign-in took too long. Try again.',
    NOT_CONFIGURED: 'No media server of this kind is set up.'
  };
  function say(r, fallback) {
    if (r.status === 429) return 'Too many attempts. Try again later.';
    var code = r.data && r.data.error;
    return MSG[code] || (code && code.indexOf(' ') > 0 ? code : fallback);
  }

  function plex(base, done) {
    var run = A.plexLogin(base + '/plex/pin');
    run.promise.then(function (r) {
      if (r.ok) { UI.toast('Plex account linked.', 'success'); done(); return; }
      if (r.data && r.data.error === 'CANCELLED') return;
      UI.toast(say(r, 'Unable to link the account.'), 'error');
    });
  }

  function password(base, label, done) {
    var user = h('input', { class: 'k-input', type: 'text', autocomplete: 'username', maxlength: 100 });
    var pass = h('input', { class: 'k-input', type: 'password', autocomplete: 'current-password', maxlength: 512 });
    var err = h('div', {});
    var mo = K.modal({
      title: 'Link ' + label + ' Account', okText: 'Link',
      subTitle: 'Enter the username and password you use on ' + label + '. Castrarium only checks them; it does not keep the password.',
      body: h('div', { class: 'lb-form' }, err, K.row('Username', user), K.row('Password', pass)),
      onOk: function () {
        err.textContent = '';
        if (!user.value.trim()) { err.appendChild(K.alert('error', 'Enter your ' + label + ' username.')); return; }
        mo.busy(true, { busy: 'Linking…', idle: 'Link' });
        A.call('POST', base + '/jellyfin', { username: user.value.trim(), password: pass.value }).then(function (r) {
          mo.busy(false, { busy: 'Linking…', idle: 'Link' });
          if (r.ok) { mo.close(); UI.toast(label + ' account linked.', 'success'); done(); return; }
          err.appendChild(K.alert('error', say(r, 'Unable to link the account.')));
        });
      }
    });
  }

  // c is the profile page context: c.t is the person, c.pub the public settings (mediaServerType 1 Plex, 2 Jellyfin, 3 Emby).
  window.LinkAccount = {
    start: function (c, done) {
      var base = '/user/' + c.t.id + '/settings/linked-accounts', type = c.pub.mediaServerType;
      if (type === 1) plex(base, done || function () {});
      else if (type === 2 || type === 3) password(base, type === 3 ? 'Emby' : 'Jellyfin', done || function () {});
      else UI.toast('No media server is set up to link to.', 'info');
    }
  };
})();
