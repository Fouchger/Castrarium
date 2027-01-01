// Castrarium /setup UI test: step 3 "Configure Media Server" (Plex form). Non-mutating: it types into the
// form and checks validation; it never presses Save, Sync, Scan, Continue or Finish.
// Run: open http://localhost:6969/setup while signed in mid-wizard on Plex step 3, then paste this whole file
// into the browser console (or run it through the browser tool's javascript_exec). It returns a results array.
(async function () {
  var R = [], $ = function (id) { return document.getElementById(id); };
  function t(id, name, pass, detail) { R.push({ id: id, name: name, pass: !!pass, detail: detail === undefined ? '' : String(detail) }); }
  function type(el, v) { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); el.dispatchEvent(new Event('blur', { bubbles: true })); }
  function shown(id) { return !$(id).hidden; }
  var tick = function () { return new Promise(function (r) { setTimeout(r, 30); }); };

  t('S3-01', 'Step 3 pane visible, others hidden', shown('step3') && !shown('step1') && !shown('step2plex') && !shown('step2jf') && !shown('step4'));
  t('S3-02', 'Step bar: 1 and 2 done, 3 current', $('sn1').className === 'done' && $('sn2').className === 'done' && $('sn3').className === 'on' && $('sn4').className === '', [1, 2, 3, 4].map(function (i) { return $('sn' + i).className; }));
  t('S3-03', 'Plex form shown, Jellyfin form hidden', shown('s3plex') && !shown('s3jf-settings'));
  t('S3-04', 'Save disabled while hostname empty', $('p-save').disabled === true);
  t('S3-05', 'Default port is 32400', $('p-port').value === '32400');
  t('S3-06', 'Finish Setup disabled until a library is enabled', $('finish').disabled === true || document.querySelectorAll('#libs [aria-checked="true"]').length > 0);

  // hostname
  var h = $('p-host'), p = $('p-port'), w = $('p-web'), ssl = $('p-ssl');
  type(h, ''); await tick();
  t('S3-10', 'Empty hostname shows error after blur', !$('e-phost').hidden && /hostname/i.test($('e-phost').textContent), $('e-phost').textContent);
  type(h, '192.168.1.10'); await tick();
  t('S3-11', 'Valid hostname clears error and enables Save', $('e-phost').hidden && $('p-save').disabled === false);
  type(h, 'http://bad host'); await tick();
  t('S3-12', 'Hostname containing a scheme or space is rejected', !$('e-phost').hidden, 'error=' + $('e-phost').textContent + ' saveDisabled=' + $('p-save').disabled);
  type(h, '192.168.1.10');

  // port
  type(p, 'abc'); await tick();
  t('S3-20', 'Non-numeric port rejected', !$('e-pport').hidden);
  type(p, '0'); await tick();
  t('S3-21', 'Port 0 rejected', !$('e-pport').hidden, 'error=' + $('e-pport').textContent);
  type(p, '65536'); await tick();
  t('S3-22', 'Port 65536 rejected', !$('e-pport').hidden, 'error=' + $('e-pport').textContent);
  type(p, '99999999'); await tick();
  t('S3-23', 'Port 99999999 rejected', !$('e-pport').hidden, 'error=' + $('e-pport').textContent);
  type(p, '32400'); await tick();
  t('S3-24', 'Valid port clears error', $('e-pport').hidden);

  // web app url
  type(w, 'not a url'); await tick();
  t('S3-30', 'Invalid Web App URL rejected', !$('e-pweb').hidden);
  type(w, 'ftp://x.example'); await tick();
  t('S3-31', 'Non-http Web App URL rejected', !$('e-pweb').hidden);
  type(w, 'https://plex.example.com/web/index.html'); await tick();
  t('S3-32', 'Valid Web App URL accepted', $('e-pweb').hidden);
  type(w, '');

  // ssl toggle
  ssl.checked = true; ssl.dispatchEvent(new Event('change', { bubbles: true })); await tick();
  t('S3-40', 'Use SSL switches prefix to https://', $('p-proto').textContent === 'https://');
  ssl.checked = false; ssl.dispatchEvent(new Event('change', { bubbles: true })); await tick();
  t('S3-41', 'Clearing SSL switches prefix back to http://', $('p-proto').textContent === 'http://');

  // server dropdown / refresh
  t('S3-50', 'Server dropdown disabled until list is loaded', $('preset').disabled === true);
  t('S3-51', 'Refresh button has an accessible name and an icon', $('refresh').getAttribute('aria-label') && $('refresh').querySelector('svg'));

  // library switch accessibility
  var sw = document.querySelector('#libs .sw');
  if (sw) {
    t('S3-60', 'Library toggle has role=checkbox and is focusable', sw.getAttribute('role') === 'checkbox' && sw.tabIndex === 0);
    t('S3-61', 'Library toggle has an accessible name', !!(sw.getAttribute('aria-label') || sw.getAttribute('aria-labelledby')), 'aria-label=' + sw.getAttribute('aria-label'));
  } else t('S3-60', 'Library toggles (skipped: no libraries listed)', true, 'skipped');

  // labels
  var orphans = Array.prototype.filter.call(document.querySelectorAll('#step3 input:not([type=hidden]), #step3 select'), function (i) { return i.offsetParent && !document.querySelector('label[for="' + i.id + '"]'); }).map(function (i) { return i.id; });
  t('S3-70', 'Every visible step 3 input has a label', orphans.length === 0, orphans.join(','));
  t('S3-71', 'Page has a single h1 or main landmark', !!document.querySelector('main'), 'h1 count=' + document.querySelectorAll('h1').length);

  var bad = R.filter(function (x) { return !x.pass; });
  return { passed: R.length - bad.length, failed: bad.length, failures: bad, all: R };
})();
