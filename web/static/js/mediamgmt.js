// Settings > Media Management (issue #445): Series and Movies sections with what Sonarr and Radarr keep under Media
// Management besides the naming (Settings > Naming) and the root folders (Settings > Folders).
(function () {
  'use strict';
  var h = K.h, A = CastrariumAPI;
  function toast(kind, text) { if (window.UI && UI.toast) UI.toast(text, kind); }
  function msg(r, fb) { return (r && r.data && (r.data.message || r.data.error)) || fb; }

  var APPS = [['series', 'Series'], ['movie', 'Movies']];
  var TITLE_REQ = [['always', 'Always'], ['bulkSeasonReleases', 'Only for Bulk Season Releases'], ['never', 'Never']];
  var PACKS = [['all', 'All'], ['none', 'None']];
  var PROPERS = [['preferAndUpgrade', 'Prefer and Upgrade'], ['doNotUpgrade', 'Do not Upgrade Automatically'], ['doNotPrefer', 'Do not Prefer']];
  var RESCAN = [['always', 'Always'], ['afterManual', 'After Manual Refresh'], ['never', 'Never']];
  var DATE = { series: [['none', 'None'], ['localAirDate', 'Local Air Date'], ['utcAirDate', 'UTC Air Date']],
               movie: [['none', 'None'], ['inCinemas', 'In Cinemas Date'], ['physicalRelease', 'Physical Release Date']] };

  // [section, [kind, field, label, hint, options/apps]]. kind: bool, num, text, select. apps: which sections show the field.
  var SECTIONS = [
    ['Folders', [
      ['bool', 'createEmptyFolders', 'Create Empty Series Folders', 'Not applied yet: folders are made when the first file is imported.', ['series']],
      ['bool', 'deleteEmptyFolders', 'Delete Empty Folders', 'When files are deleted from a movie, the folders they leave empty are removed too.', ['series', 'movie']]
    ]],
    ['Importing', [
      ['select', 'episodeTitleRequired', 'Episode Title Required', 'Saved; read when downloads are judged.', ['series'], TITLE_REQ],
      ['bool', 'skipFreeSpaceCheck', 'Skip Free Space Check', 'Turn on when free space cannot be read, such as some network shares.', ['series', 'movie']],
      ['num', 'minimumFreeSpaceMb', 'Minimum Free Space (MB)', 'An import is refused when it would leave less than this free.', ['series', 'movie']],
      ['bool', 'useHardlinks', 'Use Hardlinks instead of Copy', 'Off: the file is copied and the download keeps seeding. On: a hardlink uses no extra space; Castrarium still copies when the library is on another file system.', ['series', 'movie']],
      ['bool', 'importExtraFiles', 'Import Extra Files', 'Import subtitle files that go with a video.', ['series', 'movie']],
      ['text', 'extraFileExtensions', 'Import Extra Files: extensions', 'Separated by commas, such as srt,sub', ['series', 'movie']],
      ['text', 'rejectedExtensions', 'Additional Rejected Extensions', 'Files with these extensions are not imported. Separated by commas.', ['series', 'movie']],
      ['select', 'seasonPackUpgrades', 'Allow Season Pack Upgrades', 'Saved; read when downloads are judged.', ['series'], PACKS]
    ]],
    ['File Management', [
      ['bool', 'unmonitorDeleted', 'Unmonitor Deleted Items', 'Saved; read when the library is scanned.', ['series', 'movie']],
      ['select', 'propersAndRepacks', 'Propers and Repacks', 'Saved; read when downloads are judged.', ['series', 'movie'], PROPERS],
      ['bool', 'analyseVideo', 'Analyse video files', 'Saved.', ['series', 'movie']],
      ['select', 'rescanAfterRefresh', 'Rescan Folder after Refresh', 'Saved.', ['series', 'movie'], RESCAN],
      ['select', 'changeFileDate', 'Change File Date', 'Saved.', ['series', 'movie'], null],
      ['text', 'recycleBin', 'Recycling Bin', 'A full path. Deleted files and folders are moved here instead; leave empty to delete them at once.', ['series', 'movie']],
      ['num', 'recycleCleanupDays', 'Recycling Bin Cleanup (days)', 'Items older than this are removed from the bin. 0 keeps everything.', ['series', 'movie']]
    ]],
    ['Permissions', [
      ['bool', 'setPermissions', 'Set Permissions', 'Set the mode and group of imported files.', ['series', 'movie']],
      ['text', 'chmodFolder', 'chmod Folder', 'Octal, such as 755. Files get the same without the execute bits (644).', ['series', 'movie']],
      ['text', 'chownGroup', 'chown Group', 'A group name or number. Empty leaves the group as it is.', ['series', 'movie']]
    ]]
  ];

  function form(media, cur, def, box) {
    box.textContent = '';
    var inputs = {}, err = h('div', { class: 'k-error', hidden: true });
    SECTIONS.forEach(function (sec) {
      var rows = sec[1].filter(function (f) { return f[4].indexOf(media) >= 0; });
      if (!rows.length) return;
      box.appendChild(h('h2', { class: 'st-h2', text: sec[0] }));
      rows.forEach(function (f) {
        var kind = f[0], key = f[1], val = cur[key], inp;
        if (kind === 'bool') inp = h('input', { type: 'checkbox', checked: !!val });
        else if (kind === 'num') inp = h('input', { type: 'number', min: '0', value: String(val == null ? 0 : val) });
        else if (kind === 'text') inp = h('input', { type: 'text', value: val || '', spellcheck: 'false' });
        else {
          inp = h('select', {});
          (f[5] || DATE[media]).forEach(function (o) { var e = h('option', { value: o[0], text: o[1] }); if (o[0] === val) e.selected = true; inp.appendChild(e); });
        }
        inputs[key] = [kind, inp];
        box.appendChild(K.row(f[2], h('div', {}, inp, h('div', { class: 'dc-sub', text: f[3] }))));
      });
    });
    function values() {
      var v = JSON.parse(JSON.stringify(cur));
      Object.keys(inputs).forEach(function (k) {
        var i = inputs[k];
        v[k] = i[0] === 'bool' ? i[1].checked : i[0] === 'num' ? parseInt(i[1].value || '0', 10) : i[1].value;
      });
      return v;
    }
    box.appendChild(err);
    var save = h('button', { class: 'k-btn primary', type: 'button', text: 'Save', onclick: function () {
      save.disabled = true;
      A.call('PUT', '/settings/media-management/' + media, values()).then(function (r) {
        save.disabled = false;
        if (!r.ok) { err.hidden = false; err.textContent = msg(r, 'Could not save.'); return; }
        cur = r.data; err.hidden = true; toast('success', 'Media Management settings saved.');
      });
    } });
    var reset = h('button', { class: 'k-btn', type: 'button', text: 'Reset to Defaults', onclick: function () { form(media, def, def, box); } });
    box.appendChild(h('div', { class: 'fd-formacts' }, save, reset));
  }

  function page(container) {
    container.textContent = '';
    var wrap = h('div', { class: 'dc-page fd-page' });
    container.appendChild(wrap);
    wrap.appendChild(h('h1', { class: 'dc-h1', text: 'Media Management' }));
    wrap.appendChild(h('p', { class: 'dc-sub fd-intro', text: 'How Castrarium imports finished downloads and deletes files, as in Sonarr (Series) and Radarr (Movies). The file names are under Naming and the root folders under Folders.' }));
    var tabs = h('div', { class: 'u-tabs' }), box = h('div', { class: 'fd-form' });
    wrap.appendChild(tabs); wrap.appendChild(box);
    wrap.appendChild(h('div', { class: 'dc-sub' }, K.spinner()));
    A.call('GET', '/settings/media-management').then(function (r) {
      wrap.removeChild(wrap.lastChild);
      if (!r.ok) { wrap.appendChild(K.alert('error', msg(r, 'Could not read the settings.'))); return; }
      var cur = r.data.settings, def = r.data.defaults, buttons = {};
      function open(m) {
        Object.keys(buttons).forEach(function (k) { buttons[k].classList.toggle('on', k === m); });
        form(m, cur[m], def, box);
      }
      APPS.forEach(function (a) {
        buttons[a[0]] = h('a', { href: '#/settings/media-management', text: a[1], onclick: function (e) { e.preventDefault(); open(a[0]); } });
        tabs.appendChild(buttons[a[0]]);
      });
      open('series');
    });
  }

  window.MediaMgmt = { page: page };
})();
