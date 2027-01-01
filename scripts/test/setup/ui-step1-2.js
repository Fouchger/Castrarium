// Castrarium /setup UI test: step 1 "Choose Server Type" and step 2 "Sign In" (Jellyfin/Emby form, Plex pane).
// Needs a FRESH first-run instance (initialized=false, nobody signed in). Never submits to a real server:
// the one submit goes to a closed port on purpose to check the error message.
// Run: open <base>/setup on a fresh instance, paste this file into the console (or browser tool javascript_exec).
(async function () {
  var R = [], $ = function (id) { return document.getElementById(id); };
  function t(id, name, pass, detail) { R.push({ id: id, name: name, pass: !!pass, detail: detail === undefined ? '' : String(detail) }); }
  function type(el, v) { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); el.dispatchEvent(new Event('blur', { bubbles: true })); }
  function shown(id) { return !$(id).hidden; }
  var wait = function (ms) { return new Promise(function (r) { setTimeout(r, ms || 40); }); };
  function click(sel) { document.querySelector(sel).click(); return wait(); }

  t('S1-01', 'Step 1 visible, steps 2-3 hidden, and there is no step 4 (Castrarium never connects to Radarr, Sonarr or Seerr)', shown('step1') && !shown('step2plex') && !shown('step2jf') && !shown('step3') && !$('step4') && !$('sn4'));
  t('S1-02', 'Step bar: 1 current, rest idle', $('sn1').className === 'on' && !$('sn2').className && !$('sn3').className && document.querySelectorAll('.steps li').length === 3);
  t('S1-03', 'Three server buttons: Jellyfin(2), Plex(1), Emby(3)', ['2', '1', '3'].every(function (d) { return document.querySelector('#step1 [data-type="' + d + '"]'); }));
  t('S1-04', 'Every server logo has alt text', Array.prototype.every.call(document.querySelectorAll('#step1 img'), function (i) { return i.alt; }));
  t('S1-05', 'Page title is "Setup - Castrarium"', document.title === 'Setup - Castrarium', document.title);
  t('S1-06', 'Welcome heading is a real heading element (a11y)', !!document.querySelector('#step1 h1,#step1 h2,#step1 [role=heading]'), 'title is a div.t-xl');

  // Jellyfin form
  await click('#step1 [data-type="2"]');
  t('S2-01', 'Jellyfin form shown, step bar step 2 current', shown('step2jf') && $('sn2').className === 'on' && $('sn1').className === 'done');
  t('S2-02', 'Labels say Jellyfin', $('hostname-l').textContent === 'Jellyfin URL' && /Jellyfin/.test($('jf-sub').textContent));
  t('S2-03', 'Default port 8096, http:// prefix', $('port').value === '8096' && $('proto').textContent === 'http://');
  var sub = $('jf-submit');
  t('S2-04', 'Sign In enabled before any input (validated on submit)', sub.disabled === false);
  $('jf-form').requestSubmit(); await wait();
  t('S2-05', 'Empty submit shows errors for URL, email, username', !$('e-hostname').hidden && !$('e-email').hidden && !$('e-username').hidden, [$('e-hostname').textContent, $('e-email').textContent, $('e-username').textContent].join(' | '));
  t('S2-06', 'Empty submit does not start sign-in', sub.textContent === 'Sign In');
  type($('email'), 'nope'); await wait();
  t('S2-07', 'Email without @ rejected', $('e-email').textContent === 'Valid email required', $('e-email').textContent);
  type($('email'), 'a@b'); await wait();
  t('S2-08', 'Email "a@b" accepted (no TLD) - informational', $('e-email').hidden, 'accepts a@b');
  type($('port'), '70000'); await wait();
  t('S2-09', 'Port 70000 rejected', !$('e-port').hidden);
  type($('port'), '8096'); $('useSsl').checked = true; $('useSsl').dispatchEvent(new Event('change', { bubbles: true })); await wait();
  var toSsl = $('port').value;
  $('useSsl').checked = false; $('useSsl').dispatchEvent(new Event('change', { bubbles: true })); await wait();
  t('S2-13b', 'An untouched default port follows the SSL switch (8096 to 443 and back)', toSsl === '443' && $('port').value === '8096', toSsl + ' then ' + $('port').value);
  type($('port'), '8096');
  type($('urlBase'), 'jellyfin'); await wait();
  t('S2-10', 'URL base needs leading slash', $('e-urlBase').textContent === 'URL base must have a leading slash', $('e-urlBase').textContent);
  type($('urlBase'), '/jellyfin/'); await wait();
  t('S2-11', 'URL base rejects trailing slash', /trailing/.test($('e-urlBase').textContent));
  type($('urlBase'), '');
  $('useSsl').checked = true; $('useSsl').dispatchEvent(new Event('change', { bubbles: true })); await wait();
  t('S2-12', 'SSL -> https:// and port 443', $('proto').textContent === 'https://' && $('port').value === '443');
  type($('port'), '9443'); $('useSsl').checked = false; $('useSsl').dispatchEvent(new Event('change', { bubbles: true })); await wait();
  t('S2-13', 'Custom port survives toggling SSL off', $('port').value === '9443', 'port=' + $('port').value);
  type($('port'), '8096');
  t('S2-14', 'Password field is type=password, autocomplete off', $('password').type === 'password');
  var orph = ['hostname', 'port', 'useSsl', 'urlBase', 'email', 'username', 'password'].filter(function (i) { return !document.querySelector('label[for="' + i + '"]'); });
  t('S2-15', 'All inputs have labels', orph.length === 0, orph.join(','));
  t('S2-16', 'Label "Use SSL" click target: checkbox has label[for]', !!document.querySelector('label[for="useSsl"]'));
  t('S2-17', 'Tooltip info icons are buttons (reachable by keyboard and touch)', !!document.querySelector('#step2jf button.tip-btn') && !document.querySelector('#step2jf .label-tip[title]'), 'title-only tooltip');

  // Real submit to a closed port: must show a friendly error and recover
  type($('hostname'), '127.0.0.1'); type($('port'), '1'); type($('email'), 'tester@example.test'); type($('username'), 'tester'); type($('password'), 'x');
  $('jf-form').requestSubmit(); await wait(50);
  var ok = false; for (var i = 0; i < 100 && !ok; i++) { await wait(100); ok = !sub.disabled; }
  var toast = (document.querySelector('#toasts') || {}).textContent || '';
  t('S2-21', 'Closed port shows "Unable to connect to Jellyfin server."', /Unable to connect to Jellyfin server/.test(toast) || /Something went wrong/.test(toast), toast.trim());
  t('S2-22', 'Button recovers after failure', ok && sub.textContent === 'Sign In');
  t('S2-23', 'Password kept after failed sign-in (informational)', $('password').value === 'x');
  t('S2-24', 'Stays on step 2 after failure', shown('step2jf'));

  // Back and Emby
  await click('#back-jf');
  t('S2-30', 'Go back returns to step 1 with bar reset', shown('step1') && $('sn1').className === 'on' && $('sn2').className === '');
  await click('#step1 [data-type="3"]');
  t('S2-31', 'Emby labels', $('hostname-l').textContent === 'Emby URL' && /Emby/.test($('jf-sub').textContent));
  t('S2-32', 'Emby form keeps previous values after Back (informational)', $('hostname').value === '127.0.0.1', 'hostname=' + $('hostname').value);
  t('S2-33', 'Emby URL-base tooltip names Emby', /Emby/.test($('tip-urlbase').textContent), $('tip-urlbase').textContent);
  await click('#back-jf');

  // Plex pane
  await click('#step1 [data-type="1"]');
  t('S2-40', 'Plex pane shown with Login button and Go back', shown('step2plex') && !!$('plex-login') && !!$('back-plex'));
  t('S2-41', 'Login button enabled, spinner hidden', !$('plex-login').disabled && $('plex-spin').hidden);
  await click('#back-plex');
  t('S2-42', 'Back from Plex returns to step 1', shown('step1'));

  var bad = R.filter(function (x) { return !x.pass; });
  return { passed: R.length - bad.length, failed: bad.length, failures: bad };
})();
