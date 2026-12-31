// User notification settings: one sub-tab per agent. Details are stored per user; nothing is delivered yet
// because the notifications module does not exist (see TODO.md).
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;

  var TYPES = [[2, 'Request Approved', 'Get notified when your media requests are approved.'],
    [4, 'Request Available', 'Get notified when your requested media becomes available.'],
    [8, 'Request Declined', 'Get notified when your media requests are declined.'],
    [16, 'Request Processing Failed', 'Get notified when requests fail to be added to Sonarr or Radarr.'],
    [32, 'Request Pending Approval', 'Get notified when new media requests are awaiting approval.'],
    [64, 'Request Automatically Approved', 'Get notified when new media requests are automatically approved.'],
    [128, 'Issue Reported', 'Get notified when a new issue is reported.'],
    [256, 'Issue Comment', 'Get notified when issues you reported or follow receive a comment.'],
    [512, 'Issue Resolved', 'Get notified when issues are resolved.'],
    [1024, 'Issue Reopened', 'Get notified when issues are reopened.']];
  var AGENTS = [['discord', 'Discord'], ['pushbullet', 'Pushbullet'], ['pushover', 'Pushover'], ['telegram', 'Telegram']];
  var SOUNDS = ['', 'bike', 'bugle', 'cashregister', 'classical', 'cosmic', 'falling', 'gamelan', 'incoming', 'intermission', 'magic', 'mechanical',
    'pianobar', 'siren', 'spacealarm', 'tugboat', 'alien', 'climb', 'persistent', 'echo', 'updown', 'vibrate', 'none'];

  function field(id, value, ph) { return h('input', { class: 'k-input', id: id, type: 'text', value: value || '', placeholder: ph || '', autocomplete: 'off' }); }

  function render(body, c, sub) {
    var t = c.t, agent = AGENTS.some(function (a) { return a[0] === sub; }) ? sub : 'pushbullet';
    body.appendChild(h('h2', { class: 'u-h2', text: 'Notification Settings' }));
    body.appendChild(K.alert('info', 'Notification delivery is not available yet. Details saved here are stored for when it is.'));
    var tabs = h('div', { class: 'u-sub' });
    AGENTS.forEach(function (a) { tabs.appendChild(h('a', { class: a[0] === agent ? 'on' : '', href: c.prefix + '/settings/notifications/' + a[0], text: a[1] })); });
    body.appendChild(tabs);
    var box = h('div', {}); body.appendChild(box); box.appendChild(K.spinner());

    A.call('GET', '/user/' + t.id + '/settings/notifications').then(function (r) {
      box.textContent = '';
      if (!r.ok) { box.appendChild(K.alert('error', 'Something went wrong.')); return; }
      var s = r.data, types = s.notificationTypes[agent] | 0;
      var f = agent === 'discord'
        ? { ids: field('n-ids', (s.discordIds || []).join(', '), '123456789012345678') }
        : agent === 'telegram'
        ? { chat: field('n-chat', s.telegramChatId), thread: field('n-thread', s.telegramMessageThreadId), silent: h('input', { class: 'k-check', type: 'checkbox', id: 'n-silent', checked: !!s.telegramSendSilently }) }
        : agent === 'pushbullet'
        ? { token: field('n-token', s.pushbulletAccessToken) }
        : { app: field('n-app', s.pushoverApplicationToken), key: field('n-key', s.pushoverUserKey),
            sound: h('select', { class: 'k-select', id: 'n-sound' }, SOUNDS.map(function (x) { return h('option', { value: x, text: x || 'Default', selected: s.pushoverSound === x }); })) };
      var rows = agent === 'discord'
        ? [K.row('Discord User ID', f.ids, { for: 'n-ids', tip: 'The multi-digit ID number associated with your Discord user account (several can be separated by commas)' })]
        : agent === 'telegram'
        ? [K.row('Chat ID', f.chat, { for: 'n-chat', tip: 'Start a chat with your bot, then ask @get_id_bot for the chat ID' }),
           K.row('Message Thread ID', f.thread, { for: 'n-thread', tip: 'Only for a chat with topics' }),
           K.row('Send Silently', f.silent, { for: 'n-silent', tip: 'Send notifications with no sound' })]
        : agent === 'pushbullet'
        ? [K.row('Access Token', f.token, { for: 'n-token', tip: 'Create a token from your Account Settings' })]
        : [K.row('Application API Token', f.app, { for: 'n-app', tip: 'Register an application for use with Castrarium' }),
           K.row('User or Group Key', f.key, { for: 'n-key', tip: 'Your 30-character user or group identifier' }),
           K.row('Notification Sound', f.sound, { for: 'n-sound' })];
      var form = h('form', { class: 'k-form', novalidate: true }, rows);
      var boxes = TYPES.map(function (x) {
        var cb = h('input', { class: 'k-check', type: 'checkbox', id: 'nt-' + x[0], checked: (types & x[0]) === x[0] });
        cb.addEventListener('change', function () { types = cb.checked ? types | x[0] : types & ~x[0]; });
        return K.row(x[1], cb, { for: 'nt-' + x[0], tip: x[2] });
      });
      form.appendChild(h('h3', { class: 'u-h3', text: 'Notification Types' }));
      boxes.forEach(function (b) { form.appendChild(b); });
      var btn = Profile.saveBtn(); form.appendChild(Profile.saveBar(btn));
      form.addEventListener('submit', function (e) {
        e.preventDefault(); btn.disabled = true; btn.lastChild.textContent = 'Saving…';
        var nt = {}; nt[agent] = types;
        var body2 = { notificationTypes: nt };
        if (agent === 'discord') body2.discordIds = f.ids.value.split(',').map(function (x) { return x.trim(); }).filter(Boolean);
        else if (agent === 'telegram') { body2.telegramChatId = f.chat.value; body2.telegramMessageThreadId = f.thread.value; body2.telegramSendSilently = f.silent.checked; }
        else if (agent === 'pushbullet') body2.pushbulletAccessToken = f.token.value;
        else { body2.pushoverApplicationToken = f.app.value; body2.pushoverUserKey = f.key.value; body2.pushoverSound = f.sound.value; }
        A.call('POST', '/user/' + t.id + '/settings/notifications', body2).then(function (res) {
          btn.disabled = false; btn.lastChild.textContent = 'Save Changes';
          UI.toast(res.ok ? 'Notification settings saved successfully!' : (res.data && res.data.error ? res.data.error : 'Something went wrong while saving notification settings.'), res.ok ? 'success' : 'error');
        });
      });
      box.appendChild(form);
    });
  }

  window.UserNotify = { render: render };
})();
