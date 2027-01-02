// Settings > Tags and Auto Tagging (issue #451): one shared list of tags with how many movies, series and artists use each (no
// type on a tag), and Auto Tagging rules, which have a type (movies or series). Written for Castrarium after the Tags and Auto
// Tagging settings of Radarr and Sonarr.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  var USAGE = [['movies', 'movie', 'movies'], ['series', 'series', 'series'], ['artists', 'artist', 'artists']];
  function usageText(t) {
    var parts = USAGE.filter(function (u) { return t.usage[u[0]]; }).map(function (u) { var n = t.usage[u[0]]; return n + ' ' + (n === 1 ? u[1] : u[2]); });
    return parts.length ? parts.join(', ') : 'Not used';
  }
  var COND = { genre: 'Genre', network: 'Network', year: 'Year' };
  var OPS = { is: 'is', isNot: 'is not', eq: '=', gte: '≥', lte: '≤' };
  function condText(c) { return COND[c.type] + ' ' + OPS[c.op] + ' ' + c.value; }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Tags' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'One list of tags for movies, series and artists. Deleting a tag takes it off everything that uses it.' }));
    var tagBox = h('div', {}), ruleBox = h('div', {});
    wrap.appendChild(tagBox); wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Auto Tagging' })); wrap.appendChild(ruleBox);
    function alive() { return document.body.contains(wrap); }

    function loadTags() {
      A.call('GET', '/tags').then(function (r) {
        if (!alive()) return;
        tagBox.textContent = '';
        if (!r.ok) { tagBox.appendChild(K.alert('error', msg(r, 'Could not read the tags.'))); return; }
        var input = h('input', { type: 'text', class: 'k-input', placeholder: 'New tag', maxlength: 50 });
        var add = h('button', { type: 'button', class: 'k-btn primary', text: 'Add Tag' });
        add.addEventListener('click', function () {
          if (!input.value.trim()) return;
          A.call('POST', '/tags', { label: input.value }).then(function (x) { if (!x.ok) toast('error', msg(x, 'Could not add the tag.')); else loadTags(); });
        });
        tagBox.appendChild(h('div', { class: 'ac-bar' }, input, add));
        var tb = h('tbody', {});
        if (!r.data.tags.length) tb.appendChild(h('tr', {}, h('td', { colspan: 3, class: 'ac-empty', text: 'No tags.' })));
        r.data.tags.forEach(function (t) {
          var edit = h('button', { type: 'button', class: 'k-btn', text: 'Rename' }), del = h('button', { type: 'button', class: 'k-btn', text: 'Delete' });
          edit.addEventListener('click', function () { renameDialog(t); });
          del.addEventListener('click', function () { deleteDialog(t); });
          tb.appendChild(h('tr', {}, h('td', { text: t.label }), h('td', { text: usageText(t) }), h('td', {}, edit, ' ', del)));
        });
        tagBox.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, h('tr', {}, h('th', { text: 'Label' }), h('th', { text: 'Used by' }), h('th', { text: '' }))), tb));
      });
    }
    function renameDialog(t) {
      var inp = h('input', { type: 'text', class: 'k-input', value: t.label, maxlength: 50 });
      var m = K.modal({ title: 'Rename Tag', okText: 'Save', body: h('div', {}, K.row('Label', inp), h('div', { class: 'dc-sub', text: 'Renaming to a tag that exists merges the two.' })) });
      m.onOk = function () {
        A.call('PUT', '/tags/' + encodeURIComponent(t.label), { label: inp.value }).then(function (r) {
          if (!r.ok) { toast('error', msg(r, 'Could not rename the tag.')); return; }
          m.close(); loadTags(); loadRules();
        });
      };
    }
    function deleteDialog(t) {
      var m = K.modal({ title: 'Delete Tag', okText: 'Delete', danger: true, body: h('div', { text: 'Delete "' + t.label + '"? It is taken off ' + (t.total ? t.total + ' item' + (t.total === 1 ? '' : 's') : 'nothing') + '.' }) });
      m.onOk = function () {
        A.call('DELETE', '/tags/' + encodeURIComponent(t.label)).then(function (r) {
          if (!r.ok) { toast('error', msg(r, 'Could not delete the tag.')); return; }
          m.close(); loadTags(); loadRules();
        });
      };
    }

    function loadRules() {
      A.call('GET', '/autotagging').then(function (r) {
        if (!alive()) return;
        ruleBox.textContent = '';
        if (!r.ok) { ruleBox.appendChild(K.alert('error', msg(r, 'Could not read the rules.'))); return; }
        var add = h('button', { type: 'button', class: 'k-btn primary', text: 'Add Rule' }), run = h('button', { type: 'button', class: 'k-btn', text: 'Run Rules Now' });
        add.addEventListener('click', function () { ruleDialog(null); });
        run.addEventListener('click', function () {
          run.disabled = true;
          A.call('POST', '/autotagging/apply', {}).then(function (x) { run.disabled = false; if (x.ok) { toast('success', x.data.changed + ' item' + (x.data.changed === 1 ? '' : 's') + ' tagged or untagged.'); loadTags(); } else toast('error', msg(x, 'Could not run the rules.')); });
        });
        ruleBox.appendChild(h('p', { class: 'dc-sub', text: 'A rule gives its tags to every movie or series that meets all of its conditions. Saving a rule and Run Rules Now apply the rules to the library.' }));
        ruleBox.appendChild(h('div', { class: 'ac-bar' }, add, run));
        var tb = h('tbody', {});
        if (!r.data.rules.length) tb.appendChild(h('tr', {}, h('td', { colspan: 5, class: 'ac-empty', text: 'No rules.' })));
        r.data.rules.forEach(function (ru) {
          var edit = h('button', { type: 'button', class: 'k-btn', text: 'Edit' }), del = h('button', { type: 'button', class: 'k-btn', text: 'Delete' });
          edit.addEventListener('click', function () { ruleDialog(ru); });
          del.addEventListener('click', function () {
            A.call('DELETE', '/autotagging/' + ru.id).then(function (x) { if (x.ok) loadRules(); else toast('error', msg(x, 'Could not delete the rule.')); });
          });
          tb.appendChild(h('tr', {}, h('td', { text: ru.name }), h('td', { text: ru.mediaType === 'movie' ? 'Movies' : 'Series' }),
            h('td', { text: ru.conditions.map(condText).join('; ') }), h('td', { text: ru.tags.join(', ') }), h('td', {}, edit, ' ', del)));
        });
        ruleBox.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, h('tr', {}, ['Name', 'Applies to', 'Conditions', 'Tags', ''].map(function (x) { return h('th', { text: x }); }))), tb));
      });
    }
    function ruleDialog(ru) {
      var name = h('input', { type: 'text', class: 'k-input', value: ru ? ru.name : '' });
      var type = h('select', { class: 'k-select' }, [['movie', 'Movies'], ['tv', 'Series']].map(function (o) { return h('option', { value: o[0], text: o[1] }); }));
      type.value = ru ? ru.mediaType : 'movie'; type.disabled = !!ru;
      var tags = h('input', { type: 'text', class: 'k-input', value: ru ? ru.tags.join(', ') : '', placeholder: 'Comma separated tags' });
      var remove = h('input', { type: 'checkbox', class: 'k-check' }); remove.checked = !!(ru && ru.removeTagsAutomatically);
      var conds = ru ? ru.conditions.map(function (c) { return { type: c.type, op: c.op, value: c.value }; }) : [{ type: 'genre', op: 'is', value: '' }];
      var list = h('div', {});
      function opsFor(t) { return t === 'year' ? ['eq', 'gte', 'lte'] : ['is', 'isNot']; }
      function paint() {
        list.textContent = '';
        conds.forEach(function (c, i) {
          var t = h('select', { class: 'k-select' }, ['genre', 'network', 'year'].filter(function (x) { return x !== 'network' || type.value === 'tv'; }).map(function (x) { return h('option', { value: x, text: COND[x] }); }));
          t.value = c.type;
          var o = h('select', { class: 'k-select' }, opsFor(c.type).map(function (x) { return h('option', { value: x, text: OPS[x] }); })); o.value = c.op;
          var v = h('input', { type: 'text', class: 'k-input', value: c.value, placeholder: c.type === 'year' ? '2014' : c.type === 'genre' ? 'Comedy' : 'HBO' });
          var rm = h('button', { type: 'button', class: 'k-btn', text: 'Remove' });
          t.addEventListener('change', function () { c.type = t.value; c.op = opsFor(c.type)[0]; paint(); });
          o.addEventListener('change', function () { c.op = o.value; });
          v.addEventListener('input', function () { c.value = v.value; });
          rm.addEventListener('click', function () { conds.splice(i, 1); paint(); });
          list.appendChild(h('div', { class: 'ac-bar' }, t, o, v, rm));
        });
        var more = h('button', { type: 'button', class: 'k-btn', text: 'Add Condition' });
        more.addEventListener('click', function () { conds.push({ type: 'genre', op: 'is', value: '' }); paint(); });
        list.appendChild(more);
      }
      type.addEventListener('change', function () { conds = conds.filter(function (c) { return c.type !== 'network' || type.value === 'tv'; }); paint(); });
      paint();
      var m = K.modal({ title: ru ? 'Edit Rule' : 'Add Rule', okText: 'Save', body: h('div', {}, K.row('Name', name), K.row('Applies to', type), K.row('Conditions', list),
        K.row('Tags', tags), K.row('Remove Tags Automatically', remove, { tip: 'Take the tags off movies or series that stop meeting the conditions' })) });
      m.onOk = function () {
        var body = { name: name.value, mediaType: type.value, removeTagsAutomatically: remove.checked, conditions: conds, tags: tags.value.split(',') };
        A.call(ru ? 'PUT' : 'POST', '/autotagging' + (ru ? '/' + ru.id : ''), body).then(function (r) {
          if (!r.ok) { toast('error', msg(r, 'Could not save the rule.')); return; }
          m.close(); loadRules(); loadTags();
        });
      };
    }
    loadTags(); loadRules();
  }
  window.Tags = { page: page };
})();
