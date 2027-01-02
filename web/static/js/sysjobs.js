// System > Jobs (issue #361), laid out as Seerr's Settings > Jobs: a table of the scheduled jobs (name, type, schedule, next
// execution), Run now, Cancel for a running job, and Edit schedule in a dialog. Admin only.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  var UNITS = [['seconds', 1], ['minutes', 60], ['hours', 3600], ['days', 86400]];

  function every(sec) {
    for (var i = UNITS.length - 1; i >= 0; i--) {
      if (sec % UNITS[i][1] === 0) { var n = sec / UNITS[i][1]; return 'Every ' + (n === 1 ? UNITS[i][0].replace(/s$/, '') : n + ' ' + UNITS[i][0]); }
    }
    return 'Every ' + sec + ' seconds';
  }
  function when(iso) { return iso ? new Date(iso).toLocaleString() : '—'; }

  function edit(j, done) {
    var best = UNITS.filter(function (u) { return j.interval % u[1] === 0; }).pop() || UNITS[0];
    var num = h('input', { type: 'number', min: 1, class: 'k-input', value: String(j.interval / best[1]) });
    var unit = h('select', { class: 'k-select' }, UNITS.map(function (u) { return h('option', { value: u[1], text: u[0] }); }));
    unit.value = String(best[1]);
    var m = K.modal({ title: 'Edit Job', subTitle: j.name, okText: 'Save', body: h('div', {}, K.row('Run every', h('div', { class: 'ac-bar' }, num, unit)),
      h('p', { class: 'dc-sub', text: 'Built in: ' + every(j.defaultInterval).toLowerCase() + '.' })) });
    m.onOk = function () {
      var sec = Math.round(+num.value * +unit.value);
      if (!(sec >= 1)) { toast('error', 'Enter a number of 1 or more.'); return; }
      m.busy(true, { busy: 'Saving…', idle: 'Save' });
      A.call('PUT', '/system/jobs/' + j.id + '/schedule', { interval: sec }).then(function (r) {
        m.busy(false, { busy: 'Saving…', idle: 'Save' });
        if (!r.ok) { toast('error', msg(r, 'The schedule could not be saved.')); return; }
        m.close(); toast('success', 'Job edited successfully!'); done();
      });
    };
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page sl-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Jobs' }));
    wrap.appendChild(h('p', { class: 'dc-sub', text: 'Castrarium runs these jobs in the background on a schedule. You can run one now, stop one that is running, or change how often it runs.' }));
    var body = h('div', {});
    wrap.appendChild(body);
    var timer = null;
    function call(j, action, ok) {
      A.call('POST', '/system/jobs/' + j.id + '/' + action).then(function (r) {
        if (!r.ok) toast('error', msg(r, 'That did not work.')); else toast('success', ok);
        load();
      });
    }
    function draw(list) {
      body.textContent = '';
      var tb = h('tbody', {});
      list.forEach(function (j) {
        var act = j.running ? K.h('button', { type: 'button', class: 'k-btn danger', text: 'Cancel', onclick: function () { call(j, 'cancel', j.name + ' is being cancelled.'); } })
          : h('button', { type: 'button', class: 'k-btn', text: 'Run Now', onclick: function () { call(j, 'run', j.name + ' started.'); } });
        tb.appendChild(h('tr', {}, h('td', { text: j.name }), h('td', { text: j.type === 'command' ? 'Command' : 'Process' }), h('td', { text: every(j.interval) }),
          h('td', { text: j.running ? 'Running…' : when(j.nextExecutionTime) }), h('td', { text: when(j.lastExecutionTime) }),
          h('td', {}, h('div', { class: 'ac-bar' }, act, h('button', { type: 'button', class: 'k-btn', text: 'Edit', onclick: function () { edit(j, load); } })))));
      });
      body.appendChild(h('table', { class: 'table ac-table' }, h('thead', {}, h('tr', {}, ['Job Name', 'Type', 'Schedule', 'Next Execution', 'Last Execution', ''].map(function (t) { return h('th', { text: t }); }))), tb));
    }
    function load() {
      clearTimeout(timer);
      A.call('GET', '/system/jobs').then(function (r) {
        if (!document.body.contains(wrap)) return;
        if (!r.ok) { body.textContent = ''; body.appendChild(K.alert('error', msg(r, 'Could not read the jobs.'))); return; }
        draw(r.data);
        timer = setTimeout(load, 5000);
      });
    }
    load();
  }

  window.SysJobs = { page: page };
})();
