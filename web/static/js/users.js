// Users page: the list, and its dialogs (create, delete, bulk edit, import). Behaviour follows Seerr's
// User List; see docs/design/users-pages-spec.md section 2.1.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;

  var SORTS = [['displayname', 'Username'], ['requests', 'Requests'], ['usertype', 'Type'], ['role', 'Role'], ['created', 'Joined']];
  var SIZES = [5, 10, 25, 50, 100];
  var KEY = 'ul-filter-settings';

  function brand(pub) { return { 1: 'Plex', 2: 'Jellyfin', 3: 'Emby' }[pub.mediaServerType] || 'Jellyfin'; }
  function defaultDir(sort) { return sort === 'requests' || sort === 'updated' ? 'desc' : 'asc'; }
  function hasAny(me, bits) { return !!(me.permissions & 2) || bits.some(function (b) { return !!(me.permissions & b); }); }
  function toast(m, k) { UI.toast(m, k); }

  function prefs() {
    var p = {};
    try { p = JSON.parse(localStorage.getItem(KEY) || '{}'); } catch (e) { /* ignore */ }
    var sort = SORTS.some(function (s) { return s[0] === p.currentSort; }) ? p.currentSort : 'created';
    return { sort: sort, dir: p.sortDirection === 'desc' ? 'desc' : p.sortDirection === 'asc' ? 'asc' : defaultDir(sort),
      size: SIZES.indexOf(p.currentPageSize) >= 0 ? p.currentPageSize : 10 };
  }

  function list(container, query) {
    var me = App.me, pub = App.pub, st = prefs();
    st.q = ''; st.page = Math.max(1, parseInt(query.page, 10) || 1);
    var selected = [], known = {}, data = null;

    function save() { localStorage.setItem(KEY, JSON.stringify({ currentSort: st.sort, currentPageSize: st.size, sortDirection: st.dir })); }

    // ---- toolbar ----
    var search = h('input', { type: 'text', placeholder: 'Search…', 'aria-label': 'Search…' });
    search.addEventListener('input', K.debounce(function () { st.q = search.value; if (st.page > 1) { st.page = 1; go(1); return; } load(); }, 300));
    var dirBtn = h('button', { class: 'k-btn', type: 'button', 'aria-label': 'Toggle sort direction' });
    var sortSel = h('select', { class: 'k-select', id: 'sort' }, SORTS.map(function (s) { return h('option', { value: s[0], text: s[1], selected: s[0] === st.sort }); }));
    function paintDir() { dirBtn.textContent = ''; dirBtn.appendChild(K.icon(st.dir === 'asc' ? 'sortup' : 'sortdown')); dirBtn.title = st.dir === 'asc' ? 'descending' : 'ascending'; }
    paintDir();
    dirBtn.addEventListener('click', function () { st.dir = st.dir === 'asc' ? 'desc' : 'asc'; st.page = 1; save(); paintDir(); go(1); });
    sortSel.addEventListener('change', function () { chooseSort(sortSel.value); });

    var head = h('div', { class: 'u-head' }, h('h1', { text: 'User List' }),
      h('div', { class: 'u-tools' },
        h('button', { class: 'k-btn primary', type: 'button', onclick: openCreate }, K.icon('userplus'), 'Create Local User'),
        h('button', { class: 'k-btn primary', type: 'button', onclick: function () { (pub.mediaServerType === 1 ? plexImport : jellyfinImport)(); } }, K.icon('inbox'), 'Import ' + brand(pub) + ' Users'),
        h('div', { class: 'u-search' }, K.icon('search'), search),
        h('div', { class: 'u-sort' }, dirBtn, sortSel)));
    var box = h('div', {});
    container.textContent = '';
    container.appendChild(h('div', { class: 'u-page' }, head, box));

    function chooseSort(s) {
      if (s === st.sort) st.dir = st.dir === 'asc' ? 'desc' : 'asc'; else { st.sort = s; st.dir = defaultDir(s); }
      sortSel.value = st.sort; st.page = 1; save(); paintDir(); go(1);
    }
    function go(p) { st.page = p; var hash = '#/users' + (p > 1 ? '?page=' + p : ''); if (location.hash !== hash) location.hash = hash; else load(); }

    // ---- data ----
    function load() {
      box.textContent = ''; box.appendChild(K.spinner());
      var qs = 'take=' + st.size + '&skip=' + (st.page - 1) * st.size + '&sort=' + st.sort + '&sortDirection=' + st.dir + (st.q ? '&q=' + encodeURIComponent(st.q) : '');
      A.call('GET', '/user?' + qs).then(function (r) {
        if (!r.ok) { box.textContent = ''; box.appendChild(K.alert('error', 'Something went wrong while loading the users.')); return; }
        data = r.data; data.results.forEach(function (u) { known[u.id] = u; });
        paint();
      });
    }

    function th(label, sort) {
      var c = h('th', { class: 'sortable', title: st.sort === sort ? 'Click again to sort ' + (st.dir === 'asc' ? 'descending' : 'ascending') : 'Sort by ' + {
        displayname: 'username', requests: 'number of requests', usertype: 'account type', role: 'user role', created: 'join date' }[sort] }, label);
      if (st.sort === sort) c.appendChild(K.icon(st.dir === 'asc' ? 'up' : 'down'));
      c.addEventListener('click', function () { chooseSort(sort); });
      return c;
    }

    function paint() {
      var rows = data.results, pi = data.pageInfo, multi = rows.length > 1;
      var editable = rows.filter(function (u) { return u.id !== me.id; });
      var all = h('input', { type: 'checkbox', class: 'k-check', 'aria-label': 'Select all',
        checked: selected.length > 0 && selected.length === editable.length });
      all.addEventListener('change', function () { selected = selected.length < editable.length - 1 ? editable.filter(function (u) { return u.id !== 1; }).map(function (u) { return u.id; }) : []; paint(); });
      var bulk = h('button', { class: 'k-btn warning', type: 'button', disabled: selected.length === 0, onclick: bulkModal }, K.icon('pencil'), 'Bulk Edit');

      var table = h('table', { class: 'u-table' },
        h('thead', {}, h('tr', {}, h('th', { style: 'width:40px' }, multi ? all : null),
          th('User', 'displayname'), th('Requests', 'requests'), th('Type', 'usertype'), th('Role', 'role'), th('Joined', 'created'),
          h('th', { style: 'text-align:right' }, multi ? bulk : null))),
        h('tbody', {}, rows.length ? rows.map(row) : h('tr', {}, h('td', { colspan: 7, class: 'u-empty', text: 'No results.' }))));

      var from = rows.length ? (st.page - 1) * st.size + 1 : 0, to = (st.page - 1) * st.size + rows.length;
      var sizeSel = h('select', { class: 'k-select' }, SIZES.map(function (n) { return h('option', { value: n, text: n, selected: n === st.size }); }));
      sizeSel.addEventListener('change', function () { st.size = parseInt(sizeSel.value, 10); st.page = 1; save(); go(1); });
      var foot = h('div', { class: 'u-foot' },
        h('span', {}, rows.length ? ['Showing ', h('b', { text: from }), ' to ', h('b', { text: to }), ' of ', h('b', { text: pi.results }), ' results'] : ''),
        h('span', {}, 'Display ', sizeSel, ' results per page'),
        h('span', { class: 'pg' },
          h('button', { class: 'k-btn', type: 'button', disabled: st.page <= 1, onclick: function () { go(st.page - 1); } }, K.icon('left'), 'Previous'),
          h('button', { class: 'k-btn', type: 'button', disabled: pi.pages <= st.page, onclick: function () { go(st.page + 1); } }, 'Next', K.icon('right'))));
      box.textContent = ''; box.appendChild(table); box.appendChild(foot);
    }

    function row(u) {
      // Seerr's list rule: username, then Jellyfin, then Plex name, then the email; the email goes underneath unless it is the name.
      var given = u.username || u.jellyfinUsername || u.plexUsername || '';
      var name = given || u.email || u.displayName, showEmail = u.email && given.toLowerCase() !== u.email.toLowerCase();
      var cb = (u.id !== 1 && u.id !== me.id) ? h('input', { type: 'checkbox', class: 'k-check', checked: selected.indexOf(u.id) >= 0, 'aria-label': 'Select ' + name }) : null;
      if (cb) cb.addEventListener('change', function () { var i = selected.indexOf(u.id); if (i >= 0) selected.splice(i, 1); else selected.push(u.id); paint(); });
      var canView = u.id === me.id || hasAny(me, [16, 16384]);
      var editOff = u.id === 1 && me.id !== 1;
      var delOff = u.id === 1 || (me.id !== 1 && (u.permissions & 2));
      return h('tr', {},
        h('td', {}, cb),
        h('td', {}, h('div', { class: 'u-user' }, h('a', { href: '#/users/' + u.id }, K.avatar(u, 40)),
          h('div', {}, h('a', { class: 'n', href: '#/users/' + u.id, text: name }), showEmail ? h('div', { class: 'e', text: u.email }) : null))),
        h('td', {}, canView ? h('a', { href: '#/users/' + u.id + '/requests', text: u.requestCount }) : String(u.requestCount)),
        h('td', {}, K.typeBadge(u)),
        h('td', { text: K.roleName(u) }),
        h('td', { text: K.when(u.createdAt) }),
        h('td', {}, h('div', { class: 'acts' },
          h('button', { class: 'k-btn warning', type: 'button', disabled: editOff, onclick: function () { location.hash = '#/users/' + u.id + '/settings'; } }, 'Edit'),
          h('button', { class: 'k-btn danger', type: 'button', disabled: !!delOff, onclick: function () { deleteModal(u); } }, 'Delete'))));
    }

    // ---- dialogs ----
    function deleteModal(u) {
      var m = K.modal({ title: 'Delete User', subTitle: u.username || u.displayName, okText: 'Delete', okClass: 'danger',
        body: h('p', { text: 'Are you sure you want to delete this user? All of their request data will be permanently removed.' }),
        onOk: function (m) {
          m.busy(true, { busy: 'Deleting…', idle: 'Delete' });
          A.call('DELETE', '/user/' + u.id).then(function (r) {
            m.busy(false, { busy: 'Deleting…', idle: 'Delete' });
            if (r.ok) { toast('User deleted successfully!', 'success'); m.close(); selected = selected.filter(function (i) { return i !== u.id; }); } else toast('Something went wrong while deleting the user.', 'error');
            load();
          });
        } });
      return m;
    }

    // The e-mail settings may have changed since the page opened (another tab, another admin): ask again each time the dialog
    // opens, so Automatically Generate Password is enabled when it should be. If the server cannot be asked, the last answer is used.
    function openCreate() {
      A.call('GET', '/settings/public').then(function (r) {
        if (r.ok && r.data) { pub = r.data; if (window.App) App.pub = r.data; }
        createModal();
      });
    }

    function createModal() {
      var gen = false;
      var canGen = !!(pub.emailConfigured && pub.applicationUrl);
      var username = h('input', { class: 'k-input', id: 'cu-username', name: 'username', type: 'text', autocomplete: 'off' });
      var email = h('input', { class: 'k-input', id: 'cu-email', name: 'email', type: 'text', inputmode: 'email', autocomplete: 'off' });
      var genBox = h('input', { class: 'k-check', type: 'checkbox', id: 'cu-gen', name: 'genpassword', disabled: !canGen });
      var pw = K.secret({ id: 'cu-password', name: 'password', autocomplete: 'new-password' });
      var rUser = K.row('Username', username, { required: true, for: 'cu-username' });
      var rMail = K.row('Email Address', email, { required: true, for: 'cu-email' });
      var rGen = K.row('Automatically Generate Password', genBox, { for: 'cu-gen', tip: 'Email a server-generated password to the user' });
      var rPw = K.row('Password', pw.el, { required: true, for: 'cu-password' });
      if (!canGen) rGen.style.opacity = '.5';
      genBox.addEventListener('change', function () { gen = genBox.checked; pw.input.value = ''; pw.input.disabled = gen; });
      var body = h('div', {},
        pub.localLogin === false ? K.alert('warning', ['The ', h('b', { text: 'Enable Local Sign-In' }), ' setting is currently disabled.']) : null,
        !canGen && (me.permissions & 2) ? K.alert('info', 'Configure an application URL and enable email notifications to allow automatic password generation.') : null,
        rUser, rMail, rGen, rPw);
      function valid() {
        var ok = true;
        rUser.setError(username.value.trim() ? '' : 'You must provide an username'); if (!username.value.trim()) ok = false;
        var e = email.value.trim(), msg = !e ? 'email is a required field' : !/^[^\s@]+@[^\s@]+$/.test(e) ? 'Email required' : '';
        rMail.setError(msg); if (msg) ok = false;
        var p = pw.input.value, pm = p && p.length < 8 ? 'Password is too short; should be a minimum of 8 characters' : '';
        rPw.setError(pm); if (pm) ok = false;
        return ok;
      }
      K.modal({ title: 'Create Local User', okText: 'Create', body: body, noBackdropClose: true,
        onOk: function (m) {
          if (!valid()) return;
          m.busy(true, { busy: 'Creating…', idle: 'Create' });
          A.call('POST', '/user', { username: username.value.trim(), email: email.value.trim(), password: gen ? '' : pw.input.value, generate: gen }).then(function (r) {
            m.busy(false, { busy: 'Creating…', idle: 'Create' });
            if (r.ok) { toast('User created successfully!', 'success'); m.close(); load(); }
            else if (r.status === 409) toast('The provided email address is already in use by another user.', 'error');
            else if (r.status === 502) toast('The e-mail with the password could not be sent, so the user was not created.', 'error');
            else toast('Something went wrong while creating the user.', 'error');
          });
        } });
    }

    function bulkModal() {
      var users = selected.map(function (id) { return known[id]; }).filter(Boolean), val = null, mixed = false;
      users.forEach(function (u) {
        if (val === null) { val = u.permissions; return; }
        if ((u.permissions & 2) && val !== null) return;
        if (u.permissions !== val) mixed = true;
      });
      var ed = PermEdit.render({ value: mixed ? 0 : (val || 0), acting: me, target: null, serverName: brand(pub) });
      K.modal({ title: 'Edit User Permissions', okText: 'Save Changes', body: ed.el,
        onOk: function (m) {
          m.busy(true, { busy: 'Save Changes', idle: 'Save Changes' });
          A.call('PUT', '/user', { ids: selected.slice(), permissions: ed.get() }).then(function (r) {
            m.busy(false, { busy: 'Save Changes', idle: 'Save Changes' });
            if (r.ok) { toast('User permissions saved successfully!', 'success'); m.close(); selected = []; load(); } else toast('Something went wrong while saving user permissions.', 'error');
          });
        } });
    }

    function pickModal(o) { // shared by both import dialogs: a select-all switch and one switch per person
      var picked = {};
      var all = h('input', { type: 'checkbox', class: 'k-switch', 'aria-label': 'Select all' });
      var rowsEl = o.users.map(function (u) {
        var sw = h('input', { type: 'checkbox', class: 'k-switch', 'aria-label': 'Select ' + u.username });
        sw.addEventListener('change', function () { picked[u.id] = sw.checked; if (!sw.checked) all.checked = false; update(); });
        return { sw: sw, u: u, el: h('tr', {}, h('td', { style: 'width:50px' }, sw),
          h('td', {}, h('div', { class: 'u-user' }, K.avatar({ displayName: u.username, avatar: u.thumb }, 40),
            h('div', {}, h('b', { text: u.username }), o.showEmail && u.email && u.email !== u.username ? h('div', { class: 'e', text: u.email }) : null)))) };
      });
      all.addEventListener('change', function () { rowsEl.forEach(function (r) { r.sw.checked = all.checked; picked[r.u.id] = all.checked; }); update(); });
      var count = function () { return Object.keys(picked).filter(function (k) { return picked[k]; }); };
      var modalRef;
      function update() { if (modalRef) modalRef.disable(count().length === 0); }
      var table = h('table', { class: 'u-table' }, h('thead', {}, h('tr', {}, h('th', {}, all), h('th', { text: 'User' }))), h('tbody', {}, rowsEl.map(function (r) { return r.el; })));
      return { table: table, ids: count, bind: function (m) { modalRef = m; update(); } };
    }

    function done(m, text) { m.close(); selected = []; load(); }

    function plexImport() {
      var m = K.modal({ title: 'Import Plex Users', okText: 'Import', okDisabled: true, body: K.spinner(), noBackdropClose: true });
      A.call('GET', '/settings/plex/users').then(function (r) {
        if (!r.ok) { m.setBody(K.alert('error', 'Something went wrong while importing Plex users.')); return; }
        var users = r.data || [], syncOnly = !users.length; // with nobody to import the button is Sync, which only refreshes the existing Plex users
        if (syncOnly) {
          m.setBody(K.alert('info', [h('b', { text: 'There are no Plex users to import.' }), h('div', { text: 'You can still click Sync to refresh existing Plex users, such as updated email or username details.' })]));
          m.okBtn.textContent = 'Sync'; m.disable(false);
        } else {
          var p = pickModal({ users: users, showEmail: true });
          m.setBody([pub.newMediaServerLogin ? K.alert('info', ['The ', h('b', { text: 'Enable New Plex Sign-In' }), ' setting is currently enabled. Plex users with library access do not need to be imported in order to sign in.']) : null, p.table]);
          p.bind(m); m.pick = p;
        }
        m.onOk = function () {
          var ids = syncOnly ? [] : m.pick.ids();
          m.busy(true, { busy: syncOnly ? 'Syncing…' : 'Importing…', idle: syncOnly ? 'Sync' : 'Import' });
          A.call('POST', '/user/import-from-plex', { plexIds: ids }).then(function (res) {
            if (!res.ok) { m.busy(false, { busy: '', idle: syncOnly ? 'Sync' : 'Import' }); toast('Something went wrong while importing Plex users.', 'error'); return; }
            // The answer is {createdUsers, refreshedUsers}, as in Seerr.
            var created = res.data && Array.isArray(res.data.createdUsers) ? res.data.createdUsers.length : 0, refreshed = res.data && res.data.refreshedUsers | 0;
            var synced = function () { toast('Plex users synced successfully. Existing users were refreshed.', 'success'); },
              nothing = function () { toast('Plex import completed. No users were created or refreshed.', 'info'); };
            if (syncOnly) { if (refreshed > 0) synced(); else nothing(); }
            else if (created > 0) {
              toast(created + ' Plex ' + (created === 1 ? 'user' : 'users') + ' imported successfully!', 'success');
              toast('Imported users do not have a ' + pub.applicationTitle + ' password set. If you disable Plex sign-in, they will need to set a password from their profile or via a password reset link.', 'warning', false);
            } else if (refreshed > 0) synced();
            else nothing();
            done(m);
          });
        };
      });
    }

    function jellyfinImport() {
      var name = brand(pub);
      var m = K.modal({ title: 'Import ' + name + ' Users', okText: 'Import', okDisabled: true, body: K.spinner(), noBackdropClose: true });
      A.call('GET', '/settings/jellyfin/users').then(function (r) {
        if (!r.ok) { m.setBody(K.alert('error', 'Something went wrong while importing ' + name + ' users.')); return; }
        var users = (r.data || []).filter(function (u) { return !Object.keys(known).some(function (k) { return known[k].jellyfinUserId === u.id; }); });
        if (!users.length) { m.setBody(K.alert('info', 'There are no ' + name + ' users to import.')); return; }
        var p = pickModal({ users: users, showEmail: false });
        m.setBody([pub.newMediaServerLogin ? K.alert('info', ['The ', h('b', { text: 'Enable New ' + name + ' Sign-In' }), ' setting is currently enabled. ' + name + ' users with library access do not need to be imported in order to sign in.']) : null, p.table]);
        p.bind(m);
        m.onOk = function () {
          m.busy(true, { busy: "Importing…", idle: "Import" });
          A.call("POST", "/user/import-from-jellyfin", { jellyfinUserIds: p.ids() }).then(function (res) {
            if (!res.ok || !Array.isArray(res.data) || !res.data.length) { m.busy(false, { busy: '', idle: 'Import' }); toast('Something went wrong while importing ' + name + ' users.', 'error'); return; }
            toast(res.data.length + ' ' + name + ' user(s) imported successfully!', 'success');
            toast('Imported users do not have a ' + pub.applicationTitle + ' password set. If you disable ' + name + ' sign-in, they will need to set a password from their profile or via a password reset link.', 'info', false);
            done(m);
          });
        };
      });
    }

    load();
  }

  window.Users = { list: list, brand: brand, hasAny: hasAny };
})();
