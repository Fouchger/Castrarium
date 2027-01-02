// Settings > Import Lists (issue #448): one page for movies and series. A list reads titles from a source on a schedule and
// requests them for the person who made the list; Exclusions keep titles out of every list.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  var MEDIA = { movie: 'Movies', tv: 'Series' };
  var LEVELS = [['disabled', 'Disabled'], ['logOnly', 'Log Only'], ['keepAndUnmonitor', 'Keep and Unmonitor'], ['removeAndKeepFiles', 'Remove and Keep Files'], ['removeAndDeleteFiles', 'Remove and Delete Files']];
  var PRESET = { popular: 'Popular', top_rated: 'Top Rated', upcoming: 'Upcoming', now_playing: 'Now Playing', on_the_air: 'On the Air', airing_today: 'Airing Today', trending_week: 'Trending This Week' };
  function ago(t) { return t ? new Date(t).toLocaleString() : 'Never'; }

  function editor(sources, draft, onSaved) {
    var d = JSON.parse(JSON.stringify(draft)), fieldsBox = h('div', {});
    var name = h('input', { type: 'text', value: d.name || '', maxlength: '100' });
    var en = h('input', { type: 'checkbox', checked: d.enabled !== false });
    var src = h('select', {}), media = h('select', {});
    sources.forEach(function (s) { var o = h('option', { value: s.id, text: s.name }); if (s.id === d.source) o.selected = true; src.appendChild(o); });
    if (!d.source) d.source = sources[0].id;
    [['movie', 'Movies'], ['tv', 'Series']].forEach(function (m) { var o = h('option', { value: m[0], text: m[1] }); if (m[0] === d.mediaType) o.selected = true; media.appendChild(o); });
    var every = h('input', { type: 'number', min: '5', value: String(d.intervalMinutes || 360), class: 'cf-num' });
    d.config = d.config || {};
    function current() { return sources.filter(function (s) { return s.id === src.value; })[0]; }
    function paintFields() {
      fieldsBox.textContent = '';
      var s = current();
      // a source that serves one kind only fixes the target
      Array.prototype.forEach.call(media.options, function (o) { o.disabled = s.mediaTypes.indexOf(o.value) < 0; });
      if (s.mediaTypes.indexOf(media.value) < 0) media.value = s.mediaTypes[0];
      s.fields.forEach(function (f) {
        var inp;
        if (f.kind === 'select') {
          inp = h('select', {});
          (f.options || []).forEach(function (o) { var e = h('option', { value: o, text: PRESET[o] || o }); if (o === d.config[f.key]) e.selected = true; inp.appendChild(e); });
          if (!d.config[f.key]) d.config[f.key] = (f.options || [])[0];
        } else inp = h('input', { type: f.kind === 'number' ? 'number' : 'text', value: d.config[f.key] == null ? '' : String(d.config[f.key]), spellcheck: 'false' });
        var set = function () { d.config[f.key] = inp.value; };
        inp.addEventListener('input', set); inp.addEventListener('change', set);
        fieldsBox.appendChild(h('div', { class: 'k-row' }, h('label', { text: f.label }), inp, f.hint ? h('p', { class: 'dc-sub', text: f.hint }) : null));
      });
      if (s.id === 'plexWatchlist') fieldsBox.appendChild(h('p', { class: 'dc-sub', text: 'Uses the Plex account linked to your own profile (the person who makes the list).' }));
    }
    src.addEventListener('change', function () { d.config = {}; paintFields(); });
    paintFields();
    var body = h('div', { class: 'qp-edit' },
      h('div', { class: 'k-row' }, h('label', { text: 'Name' }), name),
      h('div', { class: 'k-row' }, h('label', { class: 'qp-check' }, en, h('span', { text: 'Enabled' }))),
      h('div', { class: 'k-row' }, h('label', { text: 'Source' }), src),
      h('div', { class: 'k-row' }, h('label', { text: 'Add to' }), media, h('p', { class: 'dc-sub', text: 'Each title is requested for you, so the usual request rules apply: a title that is already requested, available or blocklisted is skipped, and an approved request goes into the library.' })),
      fieldsBox,
      h('div', { class: 'k-row' }, h('label', { text: 'Refresh every (minutes)' }), every));
    var m = K.modal({ title: d.id ? 'Edit Import List' : 'Add Import List', body: body, okText: 'Save', onOk: function (mm) {
      mm.busy(true, { busy: 'Saving…', idle: 'Save' });
      var payload = { name: name.value, source: src.value, mediaType: media.value, enabled: en.checked, config: d.config, intervalMinutes: parseInt(every.value || '0', 10) };
      A.call(d.id ? 'PUT' : 'POST', d.id ? '/importlist/' + d.id : '/importlist', payload).then(function (r) {
        if (r.ok) { toast('success', 'Import list saved.'); mm.close(); onSaved(); }
        else { mm.busy(false, { busy: 'Saving…', idle: 'Save' }); toast('error', msg(r, 'The list could not be saved.')); }
      });
    } });
    m.el.classList.add('qp-wide');
  }

  function exclusions(wrap) {
    var box = h('div', {});
    wrap.appendChild(h('h2', { class: 'st-h2', text: 'Import List Exclusions' }));
    wrap.appendChild(h('p', { class: 'dc-sub', text: 'A title here is never requested by an import list. Movies and series are told apart, so the same number can be excluded for one and not the other.' }));
    var kind = h('select', {}, h('option', { value: 'movie', text: 'Movie' }), h('option', { value: 'tv', text: 'Series' }));
    var tm = h('input', { type: 'number', min: '1', placeholder: 'TMDb id', class: 'cf-num' });
    var tv = h('input', { type: 'number', min: '1', placeholder: 'TVDB id', class: 'cf-num' });
    var title = h('input', { type: 'text', placeholder: 'Title (to recognise it)' });
    var year = h('input', { type: 'number', min: '0', placeholder: 'Year', class: 'cf-num' });
    wrap.appendChild(h('div', { class: 'cf-line' }, kind, tm, tv, title, year, h('button', { type: 'button', class: 'k-btn primary', text: 'Add Exclusion', onclick: function () {
      A.call('POST', '/importlist/exclusion', { mediaType: kind.value, tmdbId: parseInt(tm.value || '0', 10), tvdbId: parseInt(tv.value || '0', 10), title: title.value, year: parseInt(year.value || '0', 10) }).then(function (r) {
        if (!r.ok) { toast('error', msg(r, 'The exclusion could not be added.')); return; }
        tm.value = tv.value = title.value = year.value = ''; load();
      });
    } })));
    wrap.appendChild(box);
    function load() {
      A.call('GET', '/importlist/exclusion').then(function (r) {
        box.textContent = '';
        if (!r.ok) { box.appendChild(K.alert('error', msg(r, 'Could not read the exclusions.'))); return; }
        if (!r.data.length) { box.appendChild(h('p', { class: 'dc-sub', text: 'There are no exclusions.' })); return; }
        var tb = h('tbody', {});
        r.data.forEach(function (x) {
          tb.appendChild(h('tr', {}, h('td', { text: x.title || '' }), h('td', { text: x.year || '' }), h('td', { text: MEDIA[x.mediaType === 'tv' ? 'tv' : 'movie'] }),
            h('td', { text: x.tmdbId || '' }), h('td', { text: x.tvdbId || '' }),
            h('td', {}, h('button', { type: 'button', class: 'k-btn', text: 'Remove', onclick: function () {
              A.call('DELETE', '/importlist/exclusion/' + x.id).then(function (d) { if (d.ok) load(); else toast('error', msg(d, 'It could not be removed.')); });
            } }))));
        });
        box.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, h('tr', {}, ['Title', 'Year', 'For', 'TMDb', 'TVDB', ''].map(function (t) { return h('th', { text: t }); }))), tb));
      });
    }
    load();
  }

  var load;
  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Import Lists' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'Lists of titles, for movies or series, that Castrarium reads on a schedule and requests for you. Each title is requested once per list.' }));
    var body = h('div', {});
    wrap.appendChild(body);
    exclusions(wrap);
    load = function () {
      A.call('GET', '/importlist').then(function (r) {
        body.textContent = '';
        if (!r.ok) { body.appendChild(K.alert('error', msg(r, 'Could not read the import lists.'))); return; }
        var sources = r.data.sources, byId = {};
        sources.forEach(function (s) { byId[s.id] = s; });
        body.appendChild(h('div', { class: 'fd-formacts' }, h('button', { type: 'button', class: 'k-btn primary', text: 'Add Import List', onclick: function () { editor(sources, { enabled: true, intervalMinutes: 360, mediaType: 'movie', config: {} }, load); } })));
        if (!r.data.lists.length) body.appendChild(h('p', { class: 'dc-sub', text: 'There are no import lists.' }));
        var grid = h('div', { class: 'qp-grid' });
        r.data.lists.forEach(function (l) {
          var run = h('button', { type: 'button', class: 'k-btn', text: 'Sync Now', onclick: function () {
            run.disabled = true;
            A.call('POST', '/importlist/' + l.id + '/sync').then(function (x) {
              run.disabled = false;
              if (!x.ok) { toast('error', msg(x, 'The sync did not work.')); return; }
              if (x.data.error) toast('error', x.data.error); else toast('success', l.name + ': ' + x.data.found + ' found, ' + x.data.requested + ' requested, ' + x.data.excluded + ' excluded.');
              load();
            });
          } });
          var del = K.confirmButton({ text: 'Delete', icon: 'trash', onConfirm: function () {
            A.call('DELETE', '/importlist/' + l.id).then(function (x) { if (x.ok) { toast('success', 'Import list deleted.'); load(); } else toast('error', msg(x, 'It could not be deleted.')); });
          } });
          grid.appendChild(h('div', { class: 'qp-card' },
            h('div', { class: 'qp-title' }, h('strong', { text: l.name }), h('span', { class: 'mp-count', text: MEDIA[l.mediaType] }), l.enabled ? null : h('span', { class: 'mp-count light', text: 'Disabled' })),
            h('div', { class: 'dc-sub', text: (byId[l.source] ? byId[l.source].name : l.source) + ' · every ' + l.intervalMinutes + ' min' }),
            h('div', { class: 'dc-sub', text: 'Last run: ' + ago(l.lastRun) + (l.lastRun ? ' (' + l.lastFound + ' found)' : '') }),
            l.lastError ? h('div', { class: 'k-error', text: l.lastError }) : null,
            h('div', { class: 'fd-formacts' }, h('button', { type: 'button', class: 'k-btn primary', text: 'Edit', onclick: function () { editor(sources, l, load); } }), run, del)));
        });
        body.appendChild(grid);
        var lvl = h('select', {});
        LEVELS.forEach(function (o) { var e = h('option', { value: o[0], text: o[1] }); if (o[0] === r.data.options.cleanLibraryLevel) e.selected = true; lvl.appendChild(e); });
        lvl.addEventListener('change', function () {
          A.call('PUT', '/importlist/options', { cleanLibraryLevel: lvl.value }).then(function (x) { if (x.ok) toast('success', 'Saved.'); else toast('error', msg(x, 'It could not be saved.')); });
        });
        body.appendChild(h('h2', { class: 'st-h2', text: 'Options' }));
        body.appendChild(K.row('Clean Library Level', h('div', {}, lvl, h('div', { class: 'dc-sub', text: 'Saved. Castrarium does not clean the library yet; every level behaves as Disabled.' }))));
      });
    };
    load();
  }

  window.ImportLists = { page: page };
})();
