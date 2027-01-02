// Settings > Profiles: the quality profiles of movies and of series. The fields and rules follow Radarr's and
// Sonarr's quality profile editor (GPL-3.0; frontend/src/Settings/Profiles/Quality): name, Upgrades Allowed,
// Upgrade Until, the qualities (highest first) with Edit Groups, and the checks on what may be saved. Written
// anew, see THIRD_PARTY_LICENSES/radarr/NOTICE.md and THIRD_PARTY_LICENSES/sonarr/NOTICE.md. Radarr and Sonarr
// choose what to grab from these; Castrarium's downloader (#281) will do the same. The profile a request can
// name and the Default mark are Castrarium's own (Seerr takes profiles from a Radarr or Sonarr server).
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function clone(x) { return JSON.parse(JSON.stringify(x)); }
  function itemId(it) { return it.quality ? it.quality.id : it.id; }
  function itemName(it) { return it.quality ? it.quality.name : it.name; }

  // the allowed items, highest quality first, as the card shows them
  function allowedNames(p) {
    return p.items.slice().reverse().filter(function (it) { return it.allowed; }).map(itemName);
  }

  // ---- the editor ----
  // draft: {id, name, upgradeAllowed, cutoff, items} with items in the server's order (lowest first); the list
  // on screen runs the other way, as in Radarr and Sonarr.
  function editor(kind, draft, onSaved, isNew) {
    var d = clone(draft), groupMode = false, picked = {};
    var name = h('input', { type: 'text', class: 'k-input', value: d.name, maxlength: 100, 'aria-label': 'Name', name: 'name' });
    var up = h('input', { type: 'checkbox', checked: !!d.upgradeAllowed, name: 'upgradeAllowed' });
    var cut = h('select', { class: 'k-select', 'aria-label': 'Upgrade Until', name: 'cutoff' });
    var list = h('div', { class: 'qp-list' }), groupBar = h('div', { class: 'qp-groupbar' });
    var cutRow = h('div', { class: 'k-row' }, h('label', { text: 'Upgrade Until' }), cut, h('p', { class: 'dc-sub', text: 'Once this quality is reached Castrarium will no longer download upgrades.' }));
    var toggle = h('button', { type: 'button', class: 'k-btn', text: 'Edit Groups' });

    function paintCutoff() {
      cutRow.hidden = !up.checked;
      cut.textContent = '';
      d.items.slice().reverse().filter(function (it) { return it.allowed; }).forEach(function (it) {
        cut.appendChild(h('option', { value: itemId(it), text: itemName(it), selected: itemId(it) === d.cutoff }));
      });
      if (cut.options.length && !Array.prototype.some.call(cut.options, function (o) { return +o.value === d.cutoff; })) d.cutoff = +cut.options[0].value;
      if (cut.options.length) cut.value = String(d.cutoff);
    }
    function move(arr, i, dir) { var j = i + dir; if (j < 0 || j >= arr.length) return; var t = arr[i]; arr[i] = arr[j]; arr[j] = t; paint(); }
    function nextGroupId() { var m = 999; d.items.forEach(function (it) { if (!it.quality && it.id > m) m = it.id; }); return m + 1; }
    function setAllowed(it, on) { it.allowed = on; (it.items || []).forEach(function (s) { s.allowed = on; }); paintCutoff(); }

    function row(it, arr, i, inGroup) {
      var id = itemId(it);
      var cb = h('input', { type: 'checkbox', checked: !!it.allowed, 'aria-label': 'Allow ' + itemName(it) });
      cb.addEventListener('change', function () {
        if (inGroup) { it.allowed = cb.checked; } else setAllowed(it, cb.checked);
        paintCutoff();
      });
      var left = h('label', { class: 'qp-name' }, inGroup ? null : cb, h('span', { text: itemName(it) }));
      if (inGroup) left = h('span', { class: 'qp-name sub' }, h('span', { text: itemName(it) }));
      var acts = h('span', { class: 'qp-acts' });
      // arrays are lowest first, the screen shows highest first, so "up" on screen is +1 in the array
      var upB = h('button', { type: 'button', class: 'k-btn sm', 'aria-label': 'Move ' + itemName(it) + ' up', title: 'Move up', text: '↑' }), dnB = h('button', { type: 'button', class: 'k-btn sm', 'aria-label': 'Move ' + itemName(it) + ' down', title: 'Move down', text: '↓' });
      upB.addEventListener('click', function () { move(arr, i, 1); }); dnB.addEventListener('click', function () { move(arr, i, -1); });
      acts.appendChild(upB); acts.appendChild(dnB);
      if (groupMode && !it.quality) {
        var un = h('button', { type: 'button', class: 'k-btn sm', text: 'Ungroup', title: 'Ungroup' });
        un.addEventListener('click', function () {
          var members = it.items.map(function (s) { s.allowed = it.allowed; return s; });
          if (d.cutoff === it.id) d.cutoff = members[0].quality.id;
          Array.prototype.splice.apply(arr, [i, 1].concat(members)); paint();
        });
        acts.appendChild(un);
      }
      if (groupMode && it.quality && !inGroup) {
        var pk = h('input', { type: 'checkbox', checked: !!picked[id], 'aria-label': 'Select ' + itemName(it) + ' for a group' });
        pk.addEventListener('change', function () { picked[id] = pk.checked; paintGroupBar(); });
        acts.insertBefore(pk, acts.firstChild);
      }
      var line = h('div', { class: 'qp-row' + (inGroup ? ' in' : '') }, left, acts);
      if (it.quality) return line;
      var box = h('div', { class: 'qp-group' }, line);
      // the members, highest first
      it.items.slice().reverse().forEach(function (s, k) { box.appendChild(row(s, it.items, it.items.length - 1 - k, true)); });
      return box;
    }
    function paint() {
      list.textContent = '';
      for (var i = d.items.length - 1; i >= 0; i--) list.appendChild(row(d.items[i], d.items, i, false));
      toggle.textContent = groupMode ? 'Done Editing Groups' : 'Edit Groups';
      paintGroupBar(); paintCutoff();
    }
    function paintGroupBar() {
      groupBar.textContent = ''; groupBar.hidden = !groupMode;
      if (!groupMode) return;
      var n = Object.keys(picked).filter(function (k) { return picked[k]; }).length;
      var gname = h('input', { type: 'text', class: 'k-input', placeholder: 'Group name', maxlength: 100, 'aria-label': 'Group name' });
      var mk = h('button', { type: 'button', class: 'k-btn primary', text: 'Create Group', disabled: n < 2 });
      mk.addEventListener('click', function () {
        var gn = gname.value.trim();
        if (!gn) { toast('error', 'A group needs a name.'); return; }
        if (d.items.some(function (it) { return !it.quality && it.name.toLowerCase() === gn.toLowerCase(); })) { toast('error', 'Group names must be different.'); return; }
        var chosen = d.items.filter(function (it) { return it.quality && picked[it.quality.id]; });
        var at = d.items.indexOf(chosen[chosen.length - 1]), on = chosen.some(function (c) { return c.allowed; });
        var g = { id: nextGroupId(), name: gn, allowed: on, items: chosen.map(function (c) { c.allowed = on; return c; }) };
        if (chosen.some(function (c) { return c.quality.id === d.cutoff; })) d.cutoff = g.id;
        d.items = d.items.filter(function (it) { return chosen.indexOf(it) < 0; });
        d.items.splice(Math.min(at - chosen.length + 1, d.items.length), 0, g);
        picked = {}; paint();
      });
      groupBar.appendChild(h('p', { class: 'dc-sub', text: 'Tick two or more qualities, name the group and create it. Qualities in a group count as one: a release of any of them is as good as another.' }));
      groupBar.appendChild(h('div', { class: 'fd-formacts' }, gname, mk));
    }
    up.addEventListener('change', paintCutoff);
    cut.addEventListener('change', function () { d.cutoff = +cut.value; });
    toggle.addEventListener('click', function () { groupMode = !groupMode; picked = {}; paint(); });

    var body = h('div', { class: 'qp-edit' },
      h('div', { class: 'k-row' }, h('label', { text: 'Name' }), name),
      h('div', { class: 'k-row' }, h('label', { class: 'qp-check' }, up, h('span', { text: 'Upgrades Allowed' })), h('p', { class: 'dc-sub', text: 'If disabled qualities will not be upgraded.' })),
      cutRow,
      h('div', { class: 'qp-qhead' }, h('strong', { text: 'Qualities' }), toggle),
      h('p', { class: 'dc-sub', text: 'Qualities higher in the list are preferred. Qualities within the same group are equal. Only checked qualities are wanted.' }),
      groupBar, list);
    // custom formats: a score each, the minimum a release needs and the score after which upgrades stop (Settings > Custom Formats)
    var fbox = h("div", { class: "qp-formats" }), scores = clone(d.formatScores || {}), fmtLoaded = false;
    var minS = h("input", { type: "number", step: "1", value: String(d.minFormatScore || 0), class: "cf-num" });
    var cutS = h("input", { type: "number", step: "1", value: String(d.cutoffFormatScore || 0), class: "cf-num" });
    body.appendChild(fbox);
    A.call("GET", "/customformat").then(function (r) {
      if (!r.ok || !r.data.formats.length) return;
      fmtLoaded = true;
      fbox.appendChild(h("div", { class: "qp-qhead" }, h("strong", { text: "Custom Formats" })));
      fbox.appendChild(h("p", { class: "dc-sub", text: "A release adds the score of every custom format it has. Scores apply to movies and series alike." }));
      r.data.formats.forEach(function (f) {
        var inp = h("input", { type: "number", step: "1", value: String(scores[f.id] || 0), class: "cf-num" });
        inp.addEventListener("input", function () { scores[f.id] = parseInt(inp.value || "0", 10) || 0; });
        fbox.appendChild(h("div", { class: "k-row" }, h("label", { text: f.name }), inp));
      });
      fbox.appendChild(h("div", { class: "k-row" }, h("label", { text: "Minimum Custom Format Score" }), minS, h("p", { class: "dc-sub", text: "A release scoring less than this is not wanted." })));
      fbox.appendChild(h("div", { class: "k-row" }, h("label", { text: "Upgrade Until Custom Format Score" }), cutS, h("p", { class: "dc-sub", text: "Once a release reaches this score Castrarium will no longer download upgrades." })));
    });
    paint();
    var m = K.modal({ title: isNew ? 'Add Quality Profile' : 'Edit Quality Profile', body: body, okText: 'Save', onOk: function (mm) {
      if (!name.value.trim()) { toast('error', 'Give the profile a name.'); return; }
      var payload = { mediaType: kind, name: name.value, upgradeAllowed: up.checked, cutoff: d.cutoff, items: d.items };
      if (fmtLoaded) { payload.formatScores = scores; payload.minFormatScore = parseInt(minS.value || "0", 10) || 0; payload.cutoffFormatScore = parseInt(cutS.value || "0", 10) || 0; }
      mm.busy(true, { busy: 'Saving…', idle: 'Save' });
      A.call(isNew ? 'POST' : 'PUT', isNew ? '/qualityprofile' : '/qualityprofile/' + d.id, payload).then(function (r) {
        if (r.ok) { toast('success', 'Quality profile saved.'); mm.close(); onSaved(); }
        else { mm.busy(false, { busy: 'Saving…', idle: 'Save' }); toast('error', msg(r, 'The profile could not be saved.')); }
      });
    } });
    m.el.classList.add('qp-wide');
    return m;
  }

  // ---- the list ----
  function qualitySection(wrap, kind, list, reload) {
    wrap.appendChild(h('h2', { class: 'st-h2', text: 'Quality Profiles' }));
    var grid = h('div', { class: 'qp-grid' });
    wrap.appendChild(grid);
    var mine = list.filter(function (p) { return p.mediaType === kind; });
    mine.forEach(function (p) {
      var names = allowedNames(p);
      var def = h('button', { type: 'button', class: 'k-btn', text: 'Make Default' });
      def.addEventListener('click', function () {
        A.call('POST', '/qualityprofile/' + p.id + '/default').then(function (r) { if (r.ok) { toast('success', p.name + ' is now the default.'); reload(); } else toast('error', msg(r, 'That did not work.')); });
      });
      var edit = h('button', { type: 'button', class: 'k-btn primary', text: 'Edit' });
      edit.addEventListener('click', function () { editor(kind, p, reload, false); });
      var cl = h('button', { type: 'button', class: 'k-btn', text: 'Clone' });
      cl.addEventListener('click', function () { var c = clone(p); c.id = 0; c.name = p.name + ' - Copy'; editor(kind, c, reload, true); });
      var del = K.confirmButton({ text: 'Delete', icon: 'trash', onConfirm: function () {
        A.call('DELETE', '/qualityprofile/' + p.id).then(function (r) { if (r.ok) { toast('success', 'Quality profile deleted.'); reload(); } else toast('error', msg(r, 'The profile could not be deleted.')); });
      } });
      grid.appendChild(h('div', { class: 'qp-card' },
        h('div', { class: 'qp-title' }, h('strong', { text: p.name }), p.isDefault ? h('span', { class: 'mp-count', text: 'Default' }) : null, p.upgradeAllowed ? h('span', { class: 'mp-count light', text: 'Upgrades' }) : null),
        h('div', { class: 'qp-chips' }, names.map(function (n) { return h('span', { class: 'mp-count light', text: n }); })),
        h('div', { class: 'fd-formacts' }, edit, cl, p.isDefault ? null : def, del)));
    });
    var add = h('button', { type: 'button', class: 'qp-card qp-add', 'aria-label': 'Add Quality Profile' }, K.icon('plus'), h('span', { text: 'Add Profile' }));
    add.addEventListener('click', function () {
      var a = window.Profiles.anyDraft(kind, list);
      editor(kind, a, reload, true);
    });
    grid.appendChild(add);
    if (!mine.length) wrap.appendChild(h('p', { class: 'dc-sub', text: 'No quality profiles yet. Requests for this kind have no profile until one is added; the first one you add is the default.' }));
  }

  // a new profile starts from the first profile there is, else every quality unchecked but the first group of SD
  function anyDraft(kind, list) {
    var first = list.filter(function (p) { return p.mediaType === kind; })[0];
    if (first) { var c = clone(first); c.id = 0; c.name = ''; c.upgradeAllowed = false; return c; }
    return { id: 0, name: '', upgradeAllowed: false, cutoff: 0, items: [] };
  }

  function page(container) {
    K.setTitle('Profiles - Settings');
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    var kind = /[?&]type=tv/.test(location.hash) ? 'tv' : 'movie';
    function load() {
      wrap.textContent = '';
      wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Profiles' }));
      var tabs = h('div', { class: 'qp-tabs', role: 'tablist' }, [['movie', 'Movies'], ['tv', 'Series']].map(function (t) {
        var b = h('button', { type: 'button', role: 'tab', class: 'k-btn' + (kind === t[0] ? ' primary' : ''), 'aria-selected': kind === t[0] ? 'true' : 'false', text: t[1] });
        b.addEventListener('click', function () { kind = t[0]; history.replaceState(null, '', '#/settings/profiles' + (kind === 'tv' ? '?type=tv' : '')); load(); });
        return b;
      }));
      wrap.appendChild(tabs);
      wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'What a download of ' + (kind === 'tv' ? 'a series' : 'a movie') + ' has to be. A request gets the default profile unless someone with advanced request rights picks another; library items name their profile too.' }));
      var sp = h('div', { class: 'dc-sub' }, K.spinner()); wrap.appendChild(sp);
      A.call('GET', '/qualityprofile?mediaType=' + kind).then(function (r) {
        sp.remove();
        if (!r.ok) { wrap.appendChild(K.alert('error', msg(r, 'Could not read the quality profiles.'))); return; }
        qualitySection(wrap, kind, r.data, load);
      });
    }
    load();
  }

  window.Profiles = { page: page, anyDraft: anyDraft };
})();
