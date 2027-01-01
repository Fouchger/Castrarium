// User notification settings: one sub-tab per agent, laid out like Seerr's user Notifications tab
// (src/components/UserProfile/UserSettings/UserNotificationSettings/*, MIT; see THIRD_PARTY_LICENSES/seerr/NOTICE.md).
// Details are stored per user; nothing is delivered yet because the notifications module does not exist (see TODO.md).
// Seerr shows only the agents the server owner has switched on (Email, Web Push, Telegram with a bot): Castrarium has no
// server-wide agents yet, so only the three that need nothing from the server are listed, Discord, Pushbullet and Pushover.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;

  var ADMIN = 2, MANAGE_REQUESTS = 16, REQUEST = 32, AUTO_APPROVE = 128, AUTO_APPROVE_MOVIE = 256, AUTO_APPROVE_TV = 512,
    REQUEST_MOVIE = 262144, REQUEST_TV = 524288, MANAGE_ISSUES = 1048576, CREATE_ISSUES = 4194304;
  var ANY_REQUEST = [REQUEST, 1024, 2048, 4096, REQUEST_MOVIE, REQUEST_TV]; // Seerr's list: the 4K permissions count as "can request"

  var AGENTS = [['discord', 'Discord'], ['pushbullet', 'Pushbullet'], ['pushover', 'Pushover']];
  var SOUNDS = ['bike', 'bugle', 'cashregister', 'classical', 'cosmic', 'falling', 'gamelan', 'incoming', 'intermission', 'magic', 'mechanical',
    'pianobar', 'siren', 'spacealarm', 'tugboat', 'alien', 'climb', 'persistent', 'echo', 'updown', 'vibrate', 'none'];
  var SNOWFLAKE = /^\d{17,20}$/, PUSHOVER_KEY = /^([a-z\d]{30}|\*{16})$/i;

  // The notification types one person can choose, by their permissions (Seerr's NotificationTypeSelector, for a user).
  // Castrarium has no 4K and no Plex watchlist requests, so those conditions are the same as in Seerr with them switched off.
  function typesFor(perms) {
    var has = function (bits, all) { if (perms & ADMIN) return true; return bits.length ? bits[all ? 'every' : 'some'](function (b) { return !!(perms & b); }) : true; };
    var canMovie = has([REQUEST, REQUEST_MOVIE]), canTv = has([REQUEST, REQUEST_TV]);
    var allAuto = has([MANAGE_REQUESTS]) || !has(ANY_REQUEST) ||
      ((!canMovie || has([AUTO_APPROVE, AUTO_APPROVE_MOVIE])) && (!canTv || has([AUTO_APPROVE, AUTO_APPROVE_TV])));
    var manageReq = has([MANAGE_REQUESTS]), manageIssues = has([MANAGE_ISSUES]), anyIssues = has([MANAGE_ISSUES, CREATE_ISSUES]);
    var list = [];
    function add(show, bit, name, desc) { if (show) list.push([bit, name, desc]); }
    add(manageReq, 32, 'Request Pending Approval', 'Get notified when other users submit new media requests which require approval.');
    add(manageReq, 64, 'Request Automatically Approved', 'Get notified when other users submit new media requests which are automatically approved.');
    add(!allAuto, 2, 'Request Approved', 'Get notified when your media requests are approved.');
    add(!allAuto, 8, 'Request Declined', 'Get notified when your media requests are declined.');
    add(true, 4, 'Request Available', 'Get notified when your requested media becomes available.');
    add(manageReq, 16, 'Request Processing Failed', 'Get notified when media requests fail to be added to Radarr or Sonarr.');
    add(manageIssues, 128, 'Issue Reported', 'Get notified when other users report issues.');
    add(anyIssues, 256, 'Issue Comment', manageIssues ? 'Get notified when other users comment on issues.' : 'Get notified when issues you reported receive new comments.');
    add(anyIssues, 512, 'Issue Resolved', manageIssues ? 'Get notified when issues are resolved by other users.' : 'Get notified when issues you reported are resolved.');
    add(anyIssues, 1024, 'Issue Reopened', manageIssues ? 'Get notified when issues are reopened by other users.' : 'Get notified when issues you reported are reopened.');
    return list;
  }

  function link(href, text) { return h('a', { href: href, target: '_blank', rel: 'noreferrer', text: text }); }
  function input(id, name, value, ph) { return h('input', { class: 'k-input', id: id, name: name, type: 'text', value: value || '', placeholder: ph || '', autocomplete: 'off' }); }

  function render(body, c, sub) {
    var t = c.t, agent = AGENTS.some(function (a) { return a[0] === sub; }) ? sub : 'discord';
    body.appendChild(h('h2', { class: 'u-h2', text: 'Notification Settings' }));
    body.appendChild(K.alert('info', 'Notification delivery is not available yet. Details saved here are stored for when it is.'));
    var tabs = h('div', { class: 'u-sub' });
    AGENTS.forEach(function (a) { tabs.appendChild(h('a', { class: a[0] === agent ? 'on' : '', href: c.prefix + '/settings/notifications/' + a[0], text: a[1] })); });
    body.appendChild(tabs);
    var box = h('div', {}); body.appendChild(box); box.appendChild(K.spinner());
    var name = AGENTS.filter(function (a) { return a[0] === agent; })[0][1];

    A.call('GET', '/user/' + t.id + '/settings/notifications').then(function (r) {
      box.textContent = '';
      if (!r.ok) { box.appendChild(K.alert('error', 'Something went wrong.')); return; }
      var s = r.data, shown = typesFor(t.permissions | 0), allowed = shown.reduce(function (a, x) { return a | x[0]; }, 0);
      var types = (s.notificationTypes[agent] | 0) & allowed;
      var rows = [], check;
      if (agent === 'discord') {
        var ids = (s.discordIds && s.discordIds.length ? s.discordIds : ['']).slice(), idBox = h('div', { class: 'n-ids' }), idErr = h('div', { class: 'k-error', hidden: true });
        var paint = function (errs) {
          idBox.textContent = '';
          ids.forEach(function (v, i) {
            var f = h('input', { class: 'k-input', type: 'text', name: 'discordIds.' + i, value: v, placeholder: 'Discord User ID', autocomplete: 'off', 'aria-label': 'Discord User ID' });
            f.addEventListener('input', function () { ids[i] = f.value; });
            var e = h('div', { class: 'k-error', hidden: !(errs && errs[i]), text: (errs && errs[i]) || '' });
            idBox.appendChild(h('div', { class: 'n-idrow' }, h('div', { class: 'n-idf' }, f, e),
              ids.length > 1 ? h('button', { class: 'k-btn danger sm', type: 'button', title: 'Remove', 'aria-label': 'Remove', onclick: function () { ids.splice(i, 1); paint(); } }, K.icon('trash')) : null));
          });
          idBox.appendChild(h('button', { class: 'k-btn sm', type: 'button', onclick: function () { ids.push(''); paint(); } }, K.icon('plus'), h('span', { text: 'Add User ID' })));
        };
        paint();
        rows.push(K.row('User IDs', h('div', {}, idBox, idErr), { required: true, tip: c.own ? h('span', {}, 'The ', link('https://support.discord.com/hc/en-us/articles/206346498-Where-can-I-find-my-User-Server-Message-ID-', 'multi-digit ID number'), ' associated with your user account. For multiple household accounts you can add more than one Discord user ID.') : null }));
        check = function () {
          var errs = [], bad = false, msg = 'Each ID must be a valid Discord user ID';
          ids.forEach(function (v, i) { errs[i] = v.trim() && !SNOWFLAKE.test(v.trim()) ? msg : ''; if (errs[i]) bad = true; });
          var any = ids.some(function (v) { return v.trim(); }), top = types && !any && !bad ? msg : '';
          paint(errs); idErr.hidden = !top; idErr.textContent = top;
          return !bad && !top;
        };
        rows.save = function () { return { discordIds: ids.map(function (v) { return v.trim(); }).filter(Boolean) }; };
      } else if (agent === 'pushbullet') {
        var tok = input('n-token', 'pushbulletAccessToken', s.pushbulletAccessToken), rTok = K.row('Access Token', tok, { for: 'n-token', required: true,
          tip: h('span', {}, 'Create a token from your ', link('https://www.pushbullet.com/#settings/account', 'Account Settings')) });
        rows.push(rTok);
        check = function () { var bad = types && !tok.value.trim(); rTok.setError(bad ? 'You must provide an access token' : ''); return !bad; };
        rows.save = function () { return { pushbulletAccessToken: tok.value }; };
      } else {
        var app = input('n-app', 'pushoverApplicationToken', s.pushoverApplicationToken), key = input('n-key', 'pushoverUserKey', s.pushoverUserKey);
        var sound = h('select', { class: 'k-select', id: 'n-sound', name: 'pushoverSound' }, h('option', { value: '', text: 'Device Default', selected: !s.pushoverSound }),
          SOUNDS.map(function (x) { return h('option', { value: x, text: x, selected: s.pushoverSound === x }); }));
        var rApp = K.row('Application API Token', app, { for: 'n-app', required: true, tip: h('span', {}, link('https://pushover.net/apps/build', 'Register an application'), ' for use with ' + c.pub.applicationTitle) });
        var rKey = K.row('User or Group Key', key, { for: 'n-key', tip: h('span', {}, 'Your 30-character ', link('https://pushover.net/api#identifiers', 'user or group identifier')) });
        rows.push(rApp, rKey, K.row('Notification Sound', sound, { for: 'n-sound' }));
        check = function () {
          var a = app.value.trim(), k = key.value.trim();
          var badA = (types && !a) || (a && !PUSHOVER_KEY.test(a)), badK = (types && !k) || (k && !PUSHOVER_KEY.test(k));
          rApp.setError(badA ? 'You must provide a valid application token' : ''); rKey.setError(badK ? 'You must provide a valid user or group key' : '');
          return !badA && !badK;
        };
        rows.save = function () { return { pushoverApplicationToken: app.value, pushoverUserKey: key.value, pushoverSound: sound.value }; };
      }
      var form = h('form', { class: 'k-form', novalidate: true }, rows);
      form.appendChild(h('h3', { class: 'u-h3', text: 'Notification Types' }));
      shown.forEach(function (x) {
        var cb = h('input', { class: 'k-check', type: 'checkbox', id: 'nt-' + x[0], name: 'types.' + x[0], checked: (types & x[0]) === x[0] });
        cb.addEventListener('change', function () { types = cb.checked ? types | x[0] : types & ~x[0]; });
        form.appendChild(K.row(x[1], cb, { for: 'nt-' + x[0], tip: x[2] }));
      });
      var btn = Profile.saveBtn(); form.appendChild(Profile.saveBar(btn));
      form.addEventListener('submit', function (e) {
        e.preventDefault();
        if (!check()) return; // nothing is sent while a field is wrong, as in Seerr
        btn.disabled = true; btn.lastChild.textContent = 'Saving…';
        var nt = {}; nt[agent] = types;
        var payload = rows.save(); payload.notificationTypes = nt;
        A.call('POST', '/user/' + t.id + '/settings/notifications', payload).then(function (res) {
          btn.disabled = false; btn.lastChild.textContent = 'Save Changes';
          UI.toast(res.ok ? name + ' notification settings saved successfully!' : name + ' notification settings failed to save.', res.ok ? 'success' : 'error');
        });
      });
      box.appendChild(form);
    });
  }

  window.UserNotify = { render: render };
})();
