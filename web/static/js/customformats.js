// Settings > Custom Formats (issue #447): one shared list of named rules on release attributes. Quality profiles give each
// format a score (Settings > Profiles). Castrarium shows the formats a release name has in Queue, History and Blocklist.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function clone(x) { return JSON.parse(JSON.stringify(x)); }

  function summary(f) {
    return f.specifications.map(function (s) { return (s.negate ? 'not ' : '') + s.name + (s.required ? ' (required)' : ''); }).join(', ');
  }

  function editor(types, draft, onSaved, isNew) {
    var d = clone(draft), byType = {};
    types.forEach(function (t) { byType[t.type] = t; });
    var name = h('input', { type: 'text', value: d.name || '', maxlength: '100' });
    var ren = h('input', { type: 'checkbox', checked: !!d.includeWhenRenaming });
    var list = h('div', { class: 'cf-specs' });
    var test = h('input', { type: 'text', placeholder: 'Paste a release name to try this format' });
    var testOut = h('div', { class: 'dc-sub' });

    function valueInput(s) {
      var t = byType[s.type];
      if (t.value === 'size') {
        var mn = h('input', { type: 'number', min: '0', step: 'any', value: String(s.min || 0), class: 'cf-num' });
        var mx = h('input', { type: 'number', min: '0', step: 'any', value: String(s.max || 0), class: 'cf-num' });
        mn.addEventListener('input', function () { s.min = parseFloat(mn.value) || 0; });
        mx.addEventListener('input', function () { s.max = parseFloat(mx.value) || 0; });
        return h('span', {}, h('span', { text: 'min GB ' }), mn, h('span', { text: ' max GB (0 = none) ' }), mx);
      }
      if (t.value === 'select') {
        var sel = h('select', {});
        (t.options || []).forEach(function (o) { var e = h('option', { value: o, text: o }); if (o === s.value) e.selected = true; sel.appendChild(e); });
        if (!s.value && t.options && t.options.length) s.value = t.options[0];
        sel.addEventListener('change', function () { s.value = sel.value; });
        return sel;
      }
      var inp = h('input', { type: 'text', value: s.value || '', placeholder: 'Regular expression, case does not matter', spellcheck: 'false' });
      inp.addEventListener('input', function () { s.value = inp.value; });
      return inp;
    }
    function paint() {
      list.textContent = '';
      d.specifications.forEach(function (s, i) {
        var type = h('select', {});
        types.forEach(function (t) { var e = h('option', { value: t.type, text: t.name }); if (t.type === s.type) e.selected = true; type.appendChild(e); });
        type.addEventListener('change', function () { s.type = type.value; s.value = ''; s.min = s.max = 0; s.name = byType[s.type].name; paint(); });
        var sn = h('input', { type: 'text', value: s.name || '', placeholder: 'Name', class: 'cf-name' });
        sn.addEventListener('input', function () { s.name = sn.value; });
        var neg = h('input', { type: 'checkbox', checked: !!s.negate }), req = h('input', { type: 'checkbox', checked: !!s.required });
        neg.addEventListener('change', function () { s.negate = neg.checked; });
        req.addEventListener('change', function () { s.required = req.checked; });
        var rm = h('button', { type: 'button', class: 'k-btn', text: 'Remove', onclick: function () { d.specifications.splice(i, 1); paint(); } });
        list.appendChild(h('div', { class: 'cf-spec' },
          h('div', { class: 'cf-line' }, type, sn, rm),
          h('div', { class: 'cf-line' }, valueInput(s)),
          h('div', { class: 'cf-line' }, h('label', { class: 'qp-check' }, neg, h('span', { text: 'Negate' })), h('label', { class: 'qp-check' }, req, h('span', { text: 'Required' })))));
      });
    }
    if (!d.specifications || !d.specifications.length) d.specifications = [{ type: types[0].type, name: types[0].name, value: '', negate: false, required: false }];
    paint();
    var add = h('button', { type: 'button', class: 'k-btn', text: 'Add Specification', onclick: function () { d.specifications.push({ type: types[0].type, name: types[0].name, value: '' }); paint(); } });
    var run = K.debounce(function () {
      if (!test.value.trim()) { testOut.textContent = ''; return; }
      A.call('POST', '/customformat/test', { title: test.value, format: { name: name.value || 'x', specifications: d.specifications } }).then(function (r) {
        if (!r.ok) return;
        testOut.textContent = r.data.error ? r.data.error : (r.data.matches ? 'This format matches.' : 'This format does not match.');
      });
    }, 300);
    test.addEventListener('input', run);
    var body = h('div', { class: 'qp-edit' },
      h('div', { class: 'k-row' }, h('label', { text: 'Name' }), name),
      h('div', { class: 'k-row' }, h('label', { class: 'qp-check' }, ren, h('span', { text: 'Include Custom Format when Renaming' })), h('p', { class: 'dc-sub', text: 'Lets the {Custom Formats} naming token show this format. Saved; naming does not use it yet.' })),
      h('p', { class: 'dc-sub', text: 'A release has this format when every Required specification matches and, of the others, at least one does. Negate turns a specification around.' }),
      list, add,
      h('div', { class: 'k-row' }, h('label', { text: 'Try it' }), test, testOut));
    var m = K.modal({ title: isNew ? 'Add Custom Format' : 'Edit Custom Format', body: body, okText: 'Save', onOk: function (mm) {
      mm.busy(true, { busy: 'Saving…', idle: 'Save' });
      var payload = { name: name.value, includeWhenRenaming: ren.checked, specifications: d.specifications };
      A.call(d.id ? 'PUT' : 'POST', d.id ? '/customformat/' + d.id : '/customformat', payload).then(function (r) {
        if (r.ok) { toast('success', 'Custom format saved.'); mm.close(); onSaved(); }
        else { mm.busy(false, { busy: 'Saving…', idle: 'Save' }); toast('error', msg(r, 'The custom format could not be saved.')); }
      });
    } });
    m.el.classList.add('qp-wide');
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Custom Formats' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'Named rules on a release (its name, size, source, language and more) shared by movies and series. A quality profile gives each format a score under Settings > Profiles. Queue, History and Blocklist show the formats a release has.' }));
    var body = h('div', {});
    wrap.appendChild(body);
    function load() {
      A.call('GET', '/customformat').then(function (r) {
        body.textContent = '';
        if (!r.ok) { body.appendChild(K.alert('error', msg(r, 'Could not read the custom formats.'))); return; }
        var types = r.data.specificationTypes, list = r.data.formats;
        body.appendChild(h('div', { class: 'fd-formacts' }, h('button', { type: 'button', class: 'k-btn primary', text: 'Add Custom Format', onclick: function () { editor(types, { name: '', specifications: [] }, load, true); } })));
        if (!list.length) { body.appendChild(h('p', { class: 'dc-sub', text: 'There are no custom formats.' })); return; }
        var grid = h('div', { class: 'qp-grid' });
        list.forEach(function (f) {
          var del = K.confirmButton({ text: 'Delete', icon: 'trash', onConfirm: function () {
            A.call('DELETE', '/customformat/' + f.id).then(function (x) { if (x.ok) { toast('success', 'Custom format deleted.'); load(); } else toast('error', msg(x, 'It could not be deleted.')); });
          } });
          grid.appendChild(h('div', { class: 'qp-card' },
            h('div', { class: 'qp-name' }, h('strong', { text: f.name })),
            h('div', { class: 'dc-sub', text: summary(f) }),
            h('div', { class: 'fd-formacts' },
              h('button', { type: 'button', class: 'k-btn primary', text: 'Edit', onclick: function () { editor(types, f, load, false); } }),
              h('button', { type: 'button', class: 'k-btn', text: 'Clone', onclick: function () { var c = clone(f); c.id = 0; c.name = f.name + ' - Copy'; editor(types, c, load, true); } }), del)));
        });
        body.appendChild(grid);
      });
    }
    load();
  }

  window.CustomFormats = { page: page };
})();
