// The permission checkbox tree, with Seerr's rules (docs/design/users-pages-spec.md section 4).
// Used by the Permissions tab and by the bulk edit dialog.
(function () {
  'use strict';
  var h = K.h;

  var ADMIN = 2, MANAGE_REQUESTS = 16, REQUEST = 32;
  var AUTO_APPROVE = [128, 256, 512, 32768, 65536, 131072];
  var FOUR_K = [1024, 2048, 4096, 32768, 65536, 131072]; // Castrarium has no 4K support, so these never apply

  function t(bit, label, desc, extra) { var o = { bit: bit, label: label, desc: desc }; for (var k in extra) o[k] = extra[k]; return o; }

  function tree(server) {
    return [
      t(2, 'Admin', 'Full administrator access. Bypasses all other permission checks.'),
      t(8, 'Manage Users', 'Grant permission to manage users. Users with this permission cannot modify users with or grant the Admin privilege.'),
      t(16, 'Manage Requests', 'Grant permission to manage media requests. All requests made by a user with this permission will be automatically approved.', { children: [
        t(8192, 'Advanced Requests', 'Grant permission to modify advanced media request options.'),
        t(16384, 'View Requests', 'Grant permission to view media requests submitted by other users.'),
        t(67108864, 'View Recently Added', 'Grant permission to view the list of recently added media.'),
        t(134217728, 'View ' + server + ' Watchlists', "Grant permission to view other users' " + server + ' Watchlists.')] }),
      t(32, 'Request', 'Grant permission to submit requests for non-4K media.', { children: [
        t(262144, 'Request Movies', 'Grant permission to submit requests for non-4K movies.'),
        t(524288, 'Request Series', 'Grant permission to submit requests for non-4K series.')] }),
      t(128, 'Auto-Approve', 'Grant automatic approval for all non-4K media requests.', { requires: [[REQUEST], 'and'], children: [
        t(256, 'Auto-Approve Movies', 'Grant automatic approval for non-4K movie requests.', { requires: [[REQUEST, 262144], 'or'] }),
        t(512, 'Auto-Approve Series', 'Grant automatic approval for non-4K series requests.', { requires: [[REQUEST, 524288], 'or'] })] }),
      t(8388608, 'Auto-Request', 'Grant permission to automatically submit requests for non-4K media via Plex Watchlist.', { requires: [[REQUEST], 'and'], children: [
        t(16777216, 'Auto-Request Movies', 'Grant permission to automatically submit requests for non-4K movies via Plex Watchlist.', { requires: [[REQUEST, 262144], 'or'] }),
        t(33554432, 'Auto-Request Series', 'Grant permission to automatically submit requests for non-4K series via Plex Watchlist.', { requires: [[REQUEST, 524288], 'or'] })] }),
      t(1024, 'Request 4K', 'Grant permission to submit requests for 4K media.', { children: [
        t(2048, 'Request 4K Movies', 'Grant permission to submit requests for 4K movies.'),
        t(4096, 'Request 4K Series', 'Grant permission to submit requests for 4K series.')] }),
      t(32768, 'Auto-Approve 4K', 'Grant automatic approval for all 4K media requests.', { requires: [[1024], 'and'], children: [
        t(65536, 'Auto-Approve 4K Movies', 'Grant automatic approval for 4K movie requests.', { requires: [[1024, 2048], 'or'] }),
        t(131072, 'Auto-Approve 4K Series', 'Grant automatic approval for 4K series requests.', { requires: [[1024, 4096], 'or'] })] }),
      t(1048576, 'Manage Issues', 'Grant permission to manage media issues.', { children: [
        t(4194304, 'Report Issues', 'Grant permission to report media issues.'),
        t(2097152, 'View Issues', 'Grant permission to view media issues reported by other users.')] }),
      t(536870912, 'Manage Downloads', 'Grant permission to set up the downloaders (VPN and qBittorrent) and to see and manage downloads.'),
      t(268435456, 'Manage Blocklist', 'Grant permission to manage blocklisted media.', { children: [
        t(1073741824, 'View blocklisted media.', 'Grant permission to view blocklisted media.')] })
    ];
  }

  function has(bit, value) { return !!(value & ADMIN) || !!(value & bit); }

  function satisfied(req, value) {
    if (!req) return true;
    if (value & ADMIN) return true;
    var bits = req[0];
    return req[1] === 'or' ? bits.some(function (b) { return !!(value & b); }) : bits.every(function (b) { return !!(value & b); });
  }

  // opts: {value, acting (the signed-in user), target (the user being edited, or null), serverName, onChange(value)}
  function render(opts) {
    var value = opts.value | 0, root = h('div', { class: 'u-perm' });
    var server = opts.serverName || 'Plex';

    function paint() {
      root.textContent = '';
      var nodes = tree(server);
      (function walk(list, parent) {
        list.forEach(function (n) {
          var checked = has(n.bit, value), disabled = false;
          if ((opts.target && opts.target.id === 1) ||
              (n.bit !== ADMIN && (value & ADMIN)) ||
              (AUTO_APPROVE.indexOf(n.bit) >= 0 && (value & MANAGE_REQUESTS)) ||
              (parent && has(parent.bit, value))) { disabled = true; checked = true; }
          if (n.bit === ADMIN && opts.acting.id !== 1) disabled = true;
          if (!satisfied(n.requires, value) || FOUR_K.indexOf(n.bit) >= 0 || n.bit === 1024) { disabled = true; checked = false; }
          var cb = h('input', { type: 'checkbox', class: 'k-check', checked: checked, disabled: disabled });
          cb.addEventListener('change', function () {
            value = (value & n.bit) ? (value & ~n.bit) : (value | n.bit);
            if (opts.onChange) opts.onChange(value);
            paint();
          });
          root.appendChild(h('label', { class: (parent ? 'child' : '') + (disabled ? ' dis' : '') }, cb,
            h('span', {}, h('div', { class: 't', text: n.label }), h('div', { class: 'd', text: n.desc }))));
          if (n.children) walk(n.children, n);
        });
      })(nodes, null);
    }
    paint();
    return { el: root, get: function () { return value; } };
  }

  window.PermEdit = { render: render, REQUEST: REQUEST };
})();
