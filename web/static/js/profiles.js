// Settings > Quality Profiles: Castrarium's own profiles, the choices a request can name. Seerr takes
// them from a Radarr or Sonarr server (AdvancedRequester's Quality Profile); Castrarium has none of those,
// so the profiles are kept here. What a profile asks of a download comes with the downloader.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }

  function kindSection(wrap, kind, title, list, reload) {
    wrap.appendChild(h('h2', { class: 'st-h2', text: title }));
    var box = h('div', { class: 'fd-form' });
    wrap.appendChild(box);
    var mine = list.filter(function (p) { return p.mediaType === kind; });
    if (!mine.length) box.appendChild(h('p', { class: 'dc-sub', text: 'No quality profiles yet. Requests for this kind have no profile until one is added; the first one you add is the default.' }));
    mine.forEach(function (p) {
      var name = h('input', { type: 'text', class: 'k-input', value: p.name, maxlength: 100, 'aria-label': 'Profile name' });
      var save = h('button', { type: 'button', class: 'k-btn', text: 'Save' }), def = h('button', { type: 'button', class: 'k-btn', text: 'Make Default' });
      save.addEventListener('click', function () {
        A.call('PUT', '/qualityprofile/' + p.id, { name: name.value }).then(function (r) { if (r.ok) { toast('success', 'Quality profile saved.'); reload(); } else toast('error', msg(r, 'The profile could not be saved.')); });
      });
      def.addEventListener('click', function () {
        A.call('POST', '/qualityprofile/' + p.id + '/default').then(function (r) { if (r.ok) { toast('success', p.name + ' is now the default.'); reload(); } else toast('error', msg(r, 'That did not work.')); });
      });
      var del = K.confirmButton({ text: 'Delete', icon: 'trash', onConfirm: function () {
        A.call('DELETE', '/qualityprofile/' + p.id).then(function (r) { if (r.ok) { toast('success', 'Quality profile deleted.'); reload(); } else toast('error', msg(r, 'The profile could not be deleted.')); });
      } });
      box.appendChild(h('div', { class: 'fd-formacts', style: 'margin-bottom:8px' }, name, p.isDefault ? h('span', { class: 'mp-count', text: 'Default' }) : def, save, del));
    });
    var add = h('input', { type: 'text', class: 'k-input', placeholder: 'New profile name', maxlength: 100, 'aria-label': 'New profile name' });
    var addBtn = h('button', { type: 'button', class: 'k-btn primary', text: 'Add Profile' });
    addBtn.addEventListener('click', function () {
      if (!add.value.trim()) { toast('error', 'Give the profile a name.'); return; }
      addBtn.disabled = true;
      A.call('POST', '/qualityprofile', { mediaType: kind, name: add.value }).then(function (r) {
        if (r.ok) { toast('success', 'Quality profile added.'); reload(); } else { addBtn.disabled = false; toast('error', msg(r, 'The profile could not be added.')); }
      });
    });
    box.appendChild(h('div', { class: 'fd-formacts' }, add, addBtn));
  }

  function page(container) {
    K.setTitle('Quality Profiles - Settings');
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    function load() {
      wrap.textContent = '';
      wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Quality Profiles' }));
      wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'The profiles a request can ask for. A request gets its kind\'s default unless someone with advanced request rights picks another. What a profile asks of a download applies once downloads are set up.' }));
      var sp = h('div', { class: 'dc-sub' }, K.spinner()); wrap.appendChild(sp);
      A.call('GET', '/qualityprofile').then(function (r) {
        sp.remove();
        if (!r.ok) { wrap.appendChild(K.alert('error', msg(r, 'Could not read the quality profiles.'))); return; }
        kindSection(wrap, 'movie', 'Movies', r.data, load);
        kindSection(wrap, 'tv', 'Series', r.data, load);
      });
    }
    load();
  }

  window.Profiles = { page: page };
})();
