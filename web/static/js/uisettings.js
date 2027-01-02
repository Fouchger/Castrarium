// Settings > UI (issue #452): dates, times, the week, the theme and the language, one page for movies and series. The formats
// apply through UIFormat. Defaults are the ones Fouchger confirmed (Monday, 25 Mar 2014, 24-hour). Written for Castrarium after the UI
// settings pages of Sonarr and Radarr.
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }
  var SAMPLE = '2014-03-25';
  var LANGS = [['en', 'English']];

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'UI' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'How dates, times, the week, the theme and the language are shown, for movies and series alike.' }));
    var body = h('div', { class: 'fd-form' });
    wrap.appendChild(body);
    A.call('GET', '/settings/ui').then(function (r) {
      if (!document.body.contains(wrap)) return;
      if (!r.ok) { body.appendChild(K.alert('error', msg(r, 'Could not read the UI settings.'))); return; }
      form(body, r.data);
    });
  }

  function sel(options, value) {
    var s = h('select', { class: 'k-select' }, options.map(function (o) { return h('option', { value: o[0], text: o[1] }); }));
    s.value = String(value); return s;
  }
  function check(value) { var c = h('input', { type: 'checkbox', class: 'k-check' }); c.checked = !!value; return c; }

  function form(body, data) {
    var s = data.settings, F = window.UIFormat, ch = data.choices;
    var ex = function (fmt) { return F.tokens(fmt, { y: 2014, m: 3, d: 25, wd: 2 }); };
    var zones = [['', 'System default']];
    try { (Intl.supportedValuesOf ? Intl.supportedValuesOf('timeZone') : []).forEach(function (z) { zones.push([z, z]); }); } catch (e) { /* no list */ }
    var f = {
      firstDayOfWeek: sel([[0, 'Sunday'], [1, 'Monday'], [6, 'Saturday']], s.firstDayOfWeek),
      weekColumnHeader: sel(ch.weekColumnHeader.map(function (x) { return [x, ex(x)]; }), s.weekColumnHeader),
      shortDateFormat: sel(ch.shortDateFormat.map(function (x) { return [x, ex(x)]; }), s.shortDateFormat),
      longDateFormat: sel(ch.longDateFormat.map(function (x) { return [x, ex(x)]; }), s.longDateFormat),
      timeFormat: sel([['24h', '17:00/17:30'], ['12h', '5pm/5:30pm']], s.timeFormat),
      timeZone: sel(zones, s.timeZone || ''),
      showRelativeDates: check(s.showRelativeDates),
      theme: sel([['auto', 'Auto'], ['light', 'Light'], ['dark', 'Dark']], s.theme),
      headerColor: sel([['full', 'Full Color'], ['none', 'None']], s.headerColor),
      colorImpairedMode: check(s.colorImpairedMode),
      language: sel(LANGS, s.language),
      runtimeFormat: sel([['hm', '1h 15m'], ['minutes', '75 minutes']], s.runtimeFormat),
      movieInfoLanguage: sel(LANGS, s.movieInfoLanguage)
    };
    function group(title) { body.appendChild(h('h2', { class: 'st-h2', text: title })); }
    group('Calendar');
    body.appendChild(K.row('First Day of Week', f.firstDayOfWeek));
    body.appendChild(K.row('Week Column Header', f.weekColumnHeader, { tip: 'Shown above each day of the week' }));
    group('Dates');
    body.appendChild(K.row('Short Date Format', f.shortDateFormat));
    body.appendChild(K.row('Long Date Format', f.longDateFormat));
    body.appendChild(K.row('Time Format', f.timeFormat));
    body.appendChild(K.row('Time Zone', f.timeZone, { tip: 'System default is the zone of the browser' }));
    body.appendChild(K.row('Show Relative Dates', f.showRelativeDates, { tip: 'Today, Yesterday and Tomorrow instead of the date' }));
    body.appendChild(K.row('Runtime Format', f.runtimeFormat, { tip: 'Movies' }));
    group('Style');
    body.appendChild(K.row('Theme', f.theme));
    body.appendChild(K.row('Header Color', f.headerColor));
    body.appendChild(K.row('Color-Impaired Mode', f.colorImpairedMode, { tip: 'Adds a shape to colors that carry a meaning' }));
    group('Language');
    body.appendChild(K.row('UI Language', f.language, { tip: 'More languages come with the translations' }));
    body.appendChild(K.row('Movie Info Language', f.movieInfoLanguage, { tip: 'The language of movie titles and overviews' }));
    var preview = h('div', { class: 'dc-sub' });
    body.appendChild(preview);
    function value(k) { var e = f[k]; return e.type === 'checkbox' ? e.checked : k === 'firstDayOfWeek' ? +e.value : e.value; }
    function read() { var o = {}; Object.keys(f).forEach(function (k) { o[k] = value(k); }); return o; }
    function paint() {
      var keep = {}, cur = read(); Object.keys(F.settings()).forEach(function (k) { keep[k] = F.settings()[k]; });
      F.apply(cur);
      preview.textContent = 'Example: ' + F.date(SAMPLE, 'short') + ' · ' + F.date(SAMPLE, 'long') + ' · ' + F.time('2014-03-25T17:30:00Z') + ' · ' + F.runtime(75) + ' · Week of ' + F.weekHeader(SAMPLE);
      F.apply(keep);
    }
    Object.keys(f).forEach(function (k) { f[k].addEventListener('change', paint); });
    paint();
    var save = h('button', { type: 'button', class: 'k-btn primary', text: 'Save Changes' });
    save.addEventListener('click', function () {
      save.disabled = true;
      A.call('PUT', '/settings/ui', read()).then(function (r) {
        save.disabled = false;
        if (!r.ok) { toast('error', msg(r, 'Could not save.')); return; }
        F.apply(r.data); toast('success', 'UI settings saved.'); paint();
      });
    });
    body.appendChild(save);
  }
  window.UISettings = { page: page };
})();
