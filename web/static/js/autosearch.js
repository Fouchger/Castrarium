// Settings > Automatic Search (issue #136): how Castrarium finds releases for monitored items that are missing, as Radarr and
// Sonarr do. The RSS sync reads the newest releases of every indexer on an interval; the same rules serve the search made when
// a title is added and the searches of the Wanted page. Below the settings is the log: what was grabbed, and why releases were
// turned down. Written for Castrarium.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  function num(value, o) { return h('input', Object.assign({ type: 'number', class: 'k-input', value: String(value) }, o || {})); }

  function page(container) {
    K.setTitle('Automatic Search - Settings');
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Automatic Search' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'Every few minutes Castrarium reads the newest releases of each indexer (an RSS sync) and grabs the best release for each monitored movie or episode that is missing. The same rules apply when a title is added and when you press Search Selected or Search All on the Wanted page. The best release is the highest quality your quality profile allows, then the one with most seeders. A whole season pack is taken when the whole season is missing.' }));
    var form = h('div', { class: 'fd-form' }), log = h('div', {});
    wrap.appendChild(form); wrap.appendChild(h('h2', { class: 'st-h2', text: 'Log' })); wrap.appendChild(log);
    A.call('GET', '/settings/autosearch').then(function (r) {
      if (!r.ok) { form.appendChild(K.alert('error', msg(r, 'Could not read the settings.'))); return; }
      build(form, r.data);
    });
    loadLog(log);
  }

  function build(form, d) {
    var mode = h('select', { class: 'k-select' }, [['auto', 'On once a downloader is set up'], ['on', 'On'], ['off', 'Off']].map(function (o) { return h('option', { value: o[0], text: o[1] }); }));
    mode.value = d.enabled === true ? 'on' : d.enabled === false ? 'off' : 'auto';
    var every = num(d.intervalMinutes, { min: 5, max: 1440 }), seeders = num(d.minSeeders, { min: 0, max: 1000 }), grabs = num(d.grabsPerRun, { min: 1, max: 100 });
    var add = h('input', { type: 'checkbox' }); add.checked = !!d.searchOnAdd;
    var status = h('div', { class: 'dc-sub', text: d.active ? 'Automatic search is running.' : 'Automatic search is not running (off, or the downloader is not set up yet).' });
    var save = h('button', { type: 'button', class: 'k-btn primary', text: 'Save' });
    form.appendChild(status);
    form.appendChild(K.row('Automatic search', mode, { tip: 'Until you choose, it is on as soon as a downloader is set up.' }));
    form.appendChild(K.row('RSS sync every (minutes)', every, { tip: '5 to 1440. 15 is what Radarr and Sonarr use.' }));
    form.appendChild(K.row('Minimum seeders', seeders, { tip: 'A release with fewer seeders is not taken.' }));
    form.appendChild(K.row('Most grabs per sync', grabs, { tip: 'A limit on how many releases one sync may start.' }));
    form.appendChild(K.row('Search when a title is added', h('label', { class: 'ac-opt' }, add, ' Search at once for a requested title that was just added'), {}));
    form.appendChild(save);
    save.addEventListener('click', function () {
      save.disabled = true;
      var body = { enabled: mode.value === 'auto' ? null : mode.value === 'on', intervalMinutes: +every.value, minSeeders: +seeders.value, grabsPerRun: +grabs.value, searchOnAdd: add.checked };
      A.call('PUT', '/settings/autosearch', body).then(function (r) {
        save.disabled = false;
        if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
        status.textContent = r.data.active ? 'Automatic search is running.' : 'Automatic search is not running (off, or the downloader is not set up yet).';
        toast('success', 'Saved.');
      });
    });
  }

  function loadLog(box) {
    box.appendChild(K.spinner());
    A.call('GET', '/autosearch/log?limit=100').then(function (r) {
      box.textContent = '';
      if (!r.ok) { box.appendChild(K.alert('error', msg(r, 'Could not read the log.'))); return; }
      var items = r.data.items || [];
      if (!items.length) { box.appendChild(h('div', { class: 'dc-sub', text: 'Nothing yet. A line appears when a release matched something that is missing.' })); return; }
      var tb = h('tbody', {});
      items.forEach(function (i) {
        var rej = (i.rejected || []).map(function (x) { return x.title + ' — ' + x.reason; });
        tb.appendChild(h('tr', {},
          h('td', { text: new Date(i.time).toLocaleString() }),
          h('td', { text: i.trigger }),
          h('td', { text: i.item }),
          h('td', {}, h('span', { class: 'lb-pill ' + (i.outcome === 'grabbed' ? 'ok' : i.outcome === 'failed' ? 'bad' : 'off'), text: i.outcome })),
          h('td', { text: i.chosen ? i.chosen + ' (' + i.reason + ')' : i.reason }),
          h('td', { title: rej.join('\n'), text: rej.length ? rej.length + ' turned down' : '' })));
      });
      box.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, h('tr', {}, ['Time', 'Trigger', 'Item', 'Result', 'Why', 'Others'].map(function (t) { return h('th', { text: t }); }))), tb));
    });
  }

  window.AutoSearch = { page: page };
})();
