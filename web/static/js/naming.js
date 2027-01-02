// Settings > Naming: the formats Preview Rename uses for series, movies and music, the same settings Sonarr, Radarr
// and Lidarr have under Media Management. Castrarium renames only when a person asks (Preview Rename).
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }

  var APPS = [['series', 'TV Series'], ['movie', 'Movies'], ['music', 'Music']];
  var COLON = [['delete', 'Delete'], ['dash', 'Replace with Dash'], ['spaceDash', 'Replace with Space Dash'], ['spaceDashSpace', 'Replace with Space Dash Space'], ['smart', 'Smart Replace']];
  var STYLE = [['extend', 'Extend'], ['duplicate', 'Duplicate'], ['repeat', 'Repeat'], ['scene', 'Scene'], ['range', 'Range'], ['prefixedRange', 'Prefixed Range']];
  var STYLE_TIP = { extend: 'S01E01-02-03', duplicate: 'S01E01.S01E02.S01E03', repeat: 'S01E01E02E03', scene: 'S01E01-E02-E03', range: 'S01E01-03', prefixedRange: 'S01E01-E03' };
  // per app: [field, label, hint]
  var FIELDS = {
    series: [
      ['standardEpisodeFormat', 'Standard Episode Format', 'Needs {season} and {episode}'],
      ['dailyEpisodeFormat', 'Daily Episode Format', 'Needs {Air-Date}'],
      ['animeEpisodeFormat', 'Anime Episode Format', 'Needs {season} and {episode}'],
      ['seasonFolderFormat', 'Season Folder Format', 'Needs {season}; used when the series has Season Folders on'],
      ['specialsFolderFormat', 'Specials Folder Format', 'Season 0'],
      ['seriesFolderFormat', 'Series Folder Format', 'Stored for when Castrarium creates series folders; Preview Rename does not rename the series folder']
    ],
    movie: [
      ['standardMovieFormat', 'Standard Movie Format', 'Needs {Movie Title}'],
      ['movieFolderFormat', 'Movie Folder Format', 'Used when Preview Rename renames the folder; {ImdbId} is left out for a movie without one']
    ],
    music: [
      ['standardTrackFormat', 'Standard Track Format', 'Needs {track:00}. A "/" starts a folder.'],
      ['multiDiscTrackFormat', 'Multi Disc Track Format', 'Needs {track:00} and {medium:00}'],
      ['artistFolderFormat', 'Artist Folder Format', 'Stored for when Castrarium creates artist folders; Preview Rename does not rename the artist folder']
    ]
  };
  var TOKENS = {
    series: '{Series Title} {Series CleanTitle} {Series TitleYear} {season} {season:00} {episode} {episode:00} {Episode Title} {Air-Date} {Quality Full} {Quality Title}',
    movie: '{Movie Title} {Movie CleanTitle} {Release Year} {ImdbId} {TmdbId} {Quality Full} {Quality Title}',
    music: '{Artist Name} {Artist CleanName} {Album Title} {Album CleanTitle} {Release Year} {Track Title} {Track CleanTitle} {track} {track:00} {medium} {medium:00} {Medium Format}'
  };
  var RENAME_LABEL = { series: 'Rename Episodes', movie: 'Rename Movies', music: 'Rename Tracks' };

  function select(options, value) {
    var s = h('select', {});
    options.forEach(function (o) { var e = h('option', { value: o[0], text: o[1] }); if (o[0] === value) e.selected = true; s.appendChild(e); });
    return s;
  }

  function form(media, cur, def, box) {
    box.textContent = '';
    var c = JSON.parse(JSON.stringify(cur));
    var rename = h('input', { type: 'checkbox', checked: c.rename });
    var illegal = h('input', { type: 'checkbox', checked: c.replaceIllegalCharacters });
    var colon = select(COLON, c.colonReplacement);
    var style = select(STYLE, c.multiEpisodeStyle || 'prefixedRange');
    var styleTip = h('div', { class: 'dc-sub' });
    var inputs = {};
    var err = h('div', { class: 'k-error', hidden: true });
    var examples = h('div', { class: 'nm-examples' });

    function values() {
      var v = { rename: rename.checked, replaceIllegalCharacters: illegal.checked, colonReplacement: colon.value };
      if (media === 'series') v.multiEpisodeStyle = style.value;
      FIELDS[media].forEach(function (f) { v[f[0]] = inputs[f[0]].value; });
      return v;
    }
    var refresh = K.debounce(function () {
      A.call('POST', '/settings/naming/' + media + '/example', values()).then(function (r) {
        examples.textContent = '';
        if (!r.ok) return;
        if (r.data.error) { err.hidden = false; err.textContent = r.data.error; return; }
        err.hidden = true;
        (r.data.examples || []).forEach(function (x) {
          examples.appendChild(h('div', { class: 'nm-ex' }, h('span', { class: 'nm-exl', text: x.label }), h('code', { text: x.name })));
        });
      });
    }, 250);

    box.appendChild(K.row(RENAME_LABEL[media], h('div', {}, rename, h('div', { class: 'dc-sub', text: 'For files Castrarium imports. Preview Rename always works, and only on files you tick.' }))));
    box.appendChild(K.row('Replace Illegal Characters', h('div', {}, illegal, h('div', { class: 'dc-sub', text: 'Off: characters a file name cannot hold are dropped, and so are colons.' }))));
    box.appendChild(K.row('Colon Replacement', colon));
    if (media === 'series') {
      box.appendChild(K.row('Multi-Episode Style', h('div', {}, style, styleTip)));
      var setTip = function () { styleTip.textContent = 'Example: ' + STYLE_TIP[style.value]; };
      style.addEventListener('change', setTip); setTip();
    }
    FIELDS[media].forEach(function (f) {
      var inp = h('input', { type: 'text', class: 'nm-format', value: c[f[0]] || '', spellcheck: 'false' });
      inputs[f[0]] = inp;
      inp.addEventListener('input', refresh);
      box.appendChild(K.row(f[1], h('div', {}, inp, h('div', { class: 'dc-sub', text: f[2] }))));
    });
    box.appendChild(K.row('Tokens', h('div', { class: 'dc-sub nm-tokens', text: TOKENS[media] })));
    [rename, illegal, colon, style].forEach(function (e) { e.addEventListener('change', refresh); });
    box.appendChild(K.row('Examples', examples));
    box.appendChild(err);
    var save = h('button', { class: 'k-btn primary', type: 'button', text: 'Save', onclick: function () {
      save.disabled = true;
      A.call('PUT', '/settings/naming/' + media, values()).then(function (r) {
        save.disabled = false;
        if (!r.ok) { err.hidden = false; err.textContent = msg(r, 'Could not save.'); return; }
        err.hidden = true; toast('success', 'Naming settings saved.');
      });
    } });
    var reset = h('button', { class: 'k-btn', type: 'button', text: 'Reset to Defaults', onclick: function () { form(media, def, def, box); refresh(); } });
    box.appendChild(h('div', { class: 'fd-formacts' }, save, reset));
    refresh();
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Naming' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'How Preview Rename names files, as in Sonarr (series), Radarr (movies) and Lidarr (music). Nothing is renamed until you open Preview Rename on a series, movie or artist and tick the files.' }));
    var tabs = h('div', { class: 'u-tabs' }), box = h('div', { class: 'fd-form' });
    wrap.appendChild(tabs); wrap.appendChild(box);
    wrap.appendChild(h('div', { class: 'dc-sub' }, K.spinner()));
    A.call('GET', '/settings/naming').then(function (r) {
      wrap.removeChild(wrap.lastChild);
      if (!r.ok) { wrap.appendChild(K.alert('error', msg(r, 'Could not read the naming settings.'))); return; }
      var cur = r.data.settings, def = r.data.defaults, buttons = {};
      function open(m) {
        Object.keys(buttons).forEach(function (k) { buttons[k].classList.toggle('on', k === m); });
        form(m, cur[m], def[m], box);
      }
      APPS.forEach(function (a) {
        buttons[a[0]] = h('a', { href: '#/settings/naming', text: a[1], onclick: function (e) { e.preventDefault(); open(a[0]); } });
        tabs.appendChild(buttons[a[0]]);
      });
      open('series');
    });
  }

  window.Naming = { page: page };
})();
