// Custom Filters of the Series and Movies pages (Sonarr's and Radarr's): a name and conditions on the items, all of which
// must hold. The pages give the properties a filter can test; the operators, the matching and the dialogs are here.
// Saved filters are kept in the browser with the page's other settings.
(function () {
  'use strict';
  var h = K.h;
  var TEXT = [['contains', 'Contains'], ['notContains', 'Does not contain'], ['is', 'Is'], ['isNot', 'Is not'], ['startsWith', 'Starts with'], ['endsWith', 'Ends with']];
  var NUM = [['eq', 'Equal'], ['ne', 'Not equal'], ['gt', 'Greater than'], ['lt', 'Less than']];
  var LIST = [['contains', 'Contains'], ['notContains', 'Does not contain']];
  var IS = [['is', 'Is'], ['isNot', 'Is not']];
  function propOf(props, k) { return props.filter(function (p) { return p.k === k; })[0]; }
  function match(s, c, props) {
    var p = propOf(props, c.key); if (!p) return true;
    var v = p.get(s), want = c.value;
    if (p.t === 'num') {
      var n = Number(want); if (want === '' || isNaN(n) || v == null) return false;
      return c.op === 'eq' ? Math.abs(v - n) < 0.005 : c.op === 'ne' ? Math.abs(v - n) >= 0.005 : c.op === 'gt' ? v > n : v < n;
    }
    if (p.t === 'list') {
      var has = (v || []).some(function (x) { return String(x).toLowerCase().indexOf(String(want).toLowerCase()) >= 0; });
      return c.op === 'contains' ? has : !has;
    }
    var a = String(v == null ? '' : v).toLowerCase(), b = String(want || '').toLowerCase();
    switch (c.op) {
      case 'contains': return a.indexOf(b) >= 0; case 'notContains': return a.indexOf(b) < 0;
      case 'is': return a === b; case 'isNot': return a !== b;
      case 'startsWith': return a.indexOf(b) === 0; case 'endsWith': return b === '' || a.slice(-b.length) === b;
    }
    return true;
  }
  function byId(st, key) { var id = String(key).slice(2); return (st.custom || []).filter(function (f) { return f.id === id; })[0]; }
  // o: { st, props, noun, selectOf(options, value, on), toast(kind, text), changed() }; returns { list() } which opens the dialog
  function dialogs(o) {
    var st = o.st;
    function changed() { if (/^c:/.test(st.filter) && !byId(st, st.filter)) st.filter = 'all'; o.changed(); }
    function list() {
      var listBox = h('div', { class: 'cf-list' });
      var mo = K.modal({ title: 'Custom Filters', okText: 'Close', hideCancel: true, okClass: '', onOk: function () { mo.close(); },
        body: h('div', {}, listBox, h('p', {}, h('button', { class: 'k-btn primary', type: 'button', text: 'Add Custom Filter', onclick: function () { edit(null, paintList); } }))) });
      function paintList() {
        listBox.textContent = '';
        if (!st.custom.length) listBox.appendChild(h('p', { class: 'cf-none', text: 'No custom filters yet.' }));
        st.custom.forEach(function (f) {
          listBox.appendChild(h('div', { class: 'cf-item' }, h('span', { class: 'cf-name', text: f.label }),
            h('button', { class: 'k-btn', type: 'button', text: 'Edit', onclick: function () { edit(f, paintList); } }),
            K.confirmButton({ text: 'Delete', onConfirm: function () { st.custom = st.custom.filter(function (x) { return x !== f; }); changed(); paintList(); } })));
        });
      }
      paintList();
    }
    function edit(f, done) {
      var label = h('input', { type: 'text', class: 'lb-sel', value: f ? f.label : '', placeholder: 'Label' });
      var rows = h('div', { class: 'cf-rows' }), conds = f ? f.conditions.map(function (c) { return { key: c.key, op: c.op, value: c.value }; }) : [{ key: 'monitored', op: 'is', value: 'true' }];
      function paintRows() {
        rows.textContent = '';
        conds.forEach(function (c, i) {
          var p = propOf(o.props, c.key) || o.props[0];
          var prop = o.selectOf(o.props.map(function (x) { return [x.k, x.l]; }), c.key, function (v) { var np = propOf(o.props, v); c.key = v; c.op = np.ops[0][0]; c.value = np.opts ? np.opts[0][0] : ''; paintRows(); });
          var op = o.selectOf(p.ops, c.op, function (v) { c.op = v; });
          var val = p.opts ? o.selectOf(p.opts, c.value, function (v) { c.value = v; })
            : h('input', { type: p.t === 'num' ? 'number' : 'text', class: 'lb-sel', value: c.value, 'aria-label': 'Value', oninput: function () { c.value = this.value; } });
          rows.appendChild(h('div', { class: 'cf-row' }, prop, op, val,
            h('button', { class: 'lb-ic', type: 'button', title: 'Remove condition', 'aria-label': 'Remove condition', disabled: conds.length < 2, onclick: function () { conds.splice(i, 1); paintRows(); } }, K.icon('x'))));
        });
      }
      paintRows();
      var mo = K.modal({ title: f ? 'Edit Custom Filter' : 'Add Custom Filter', okText: 'Save',
        body: h('div', {}, h('label', { class: 'cf-l', text: 'Label' }), label, h('label', { class: 'cf-l', text: o.noun + ' that match all of these' }), rows,
          h('p', {}, h('button', { class: 'k-btn', type: 'button', text: 'Add Condition', onclick: function () { conds.push({ key: 'title', op: 'contains', value: '' }); paintRows(); } }))),
        onOk: function () {
          var name = label.value.trim();
          if (!name) { o.toast('error', 'Give the filter a label.'); return; }
          if (conds.some(function (c) { return c.value === '' || c.value == null; })) { o.toast('error', 'Every condition needs a value.'); return; }
          var rec = { id: f ? f.id : String(Date.now()), label: name, conditions: conds };
          if (f) st.custom = st.custom.map(function (x) { return x === f ? rec : x; }); else st.custom.push(rec);
          changed(); mo.close(); if (done) done();
        } });
    }
    return { list: list };
  }
  window.CustomFilters = { TEXT: TEXT, NUM: NUM, LIST: LIST, IS: IS, match: match, byId: byId, dialogs: dialogs };
})();
