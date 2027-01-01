// Castrarium upgrade UI sweep (UP- checks). Paste into the browser pane tab of a SIGNED-IN OWNER on an initialised
// install, AFTER recorder.js. READ ONLY: it reads the update and upgrade API and the System > About block and opens
// nothing else. It NEVER presses Upgrade or Check now, and fails if any POST/PUT/DELETE is sent (Z-01).
// What it checks depends on the state: "up to date" (newest = running) or "upgrade available" (newest > running, only
// possible once a newer release is published, so the second half first runs on the release after 0.0.4).
// The Upgrade button itself is tested by hand (README, "In-app Upgrade").
// Reference: Castrarium's own spec (#241, #271, #276, #279); no reference app. About 8 s, result in window.__upgradeResult.
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const T = e => ((e && e.innerText) || '').replace(/\s+/g, ' ').trim();
  const start = window.__rec.log.length;
  const ver = v => String(v || '').split('.').map(n => parseInt(n, 10) || 0);
  const newer = (a, b) => { const x = ver(a), y = ver(b); for (let i = 0; i < 3; i++) { if ((x[i] || 0) !== (y[i] || 0)) return (x[i] || 0) > (y[i] || 0); } return false; };
  let state = 'unknown';
  try {
    const get = async u => { const r = await fetch(u); let j = null; try { j = await r.json(); } catch (e) {} return { status: r.status, j }; };
    const up = await get('/api/v1/system/update'), ug = await get('/api/v1/system/upgrade');
    check('UP-01 GET /system/update answers 200 with current, latest, enabled, checkedAt', up.status === 200 && up.j && ['current', 'latest', 'enabled', 'checkedAt'].every(k => k in up.j), JSON.stringify(up));
    check('UP-02 GET /system/upgrade answers 200 with current and supported', ug.status === 200 && ug.j && 'current' in ug.j && 'supported' in ug.j, JSON.stringify(ug));
    check('UP-03 both APIs agree on the running version', up.j && ug.j && up.j.current === ug.j.current, JSON.stringify([up.j && up.j.current, ug.j && ug.j.current]));
    check('UP-04 running version is x.y.z and not a dev build', up.j && /^\d+\.\d+\.\d+$/.test(up.j.current) && up.j.dev === false, JSON.stringify(up.j));
    const avail = up.j && up.j.latest && newer(up.j.latest, up.j.current);
    state = avail ? 'upgrade available' : 'up to date';
    // System > About
    location.hash = '#/system'; await sleep(3000);
    const t = T(main());
    check('UP-05 System > About shows Version, Newest version and Last checked', ['Version', 'Newest version', 'Last checked'].every(x => t.includes(x)), t.slice(0, 200));
    check('UP-06 About shows the running version ' + (up.j && up.j.current), up.j && t.includes(up.j.current), t.slice(0, 200));
    check('UP-07 the daily-check switch and its privacy text (one request, only the version number) are shown', /once a day/i.test(t) && /only this version number/i.test(t), t.slice(0, 300));
    check('UP-08 Check now button exists (not pressed)', !![...main().querySelectorAll('button')].find(b => T(b) === 'Check now'), [...main().querySelectorAll('button')].map(T).join());
    const upBtn = [...document.querySelectorAll('button')].find(b => /^Upgrade( now)?$/i.test(T(b)) && b.getBoundingClientRect().height > 0);
    if (avail) {
      check('UP-09 upgrade available: About says so and shows the newer version ' + up.j.latest, /upgrade available|newer version/i.test(t) && t.includes(up.j.latest), t.slice(0, 200));
      check('UP-10 upgrade available: an Upgrade button is shown (when the install supports it)', ug.j && ug.j.supported ? !!upBtn : true, 'no Upgrade button');
      const banner = [...document.querySelectorAll('[role=status],[class*=banner],[class*=notice]')].map(T).join(' ');
      check('UP-11 upgrade available: a notice shows on the page header or sidebar', /upgrade|update available|newer/i.test(banner + ' ' + T(document.querySelector('header')) + ' ' + T(document.querySelector('nav'))), 'no notice');
      check('UP-12 upgrade available: the sidebar badge is the update colour (yellow), not grey (#363)', (() => { const e = [...document.querySelectorAll('a,span,div')].find(x => /^v?\d+\.\d+\.\d+$/.test(T(x)) && x.getBoundingClientRect().height > 0); return !!e && /yellow|245, ?158|234, ?179/.test(e.className + ' ' + getComputedStyle(e).backgroundColor); })(), 'badge not yellow');
    } else {
      check('UP-09 up to date: About says "you are up to date"', /you are up to date/i.test(t), t.slice(0, 200));
      check('UP-10 up to date: no Upgrade button is shown', !upBtn, 'Upgrade button shown while up to date');
    }
    check('UP-13 an unsupported host says so instead of offering the button (supported=' + (ug.j && ug.j.supported) + ')', !ug.j || ug.j.supported || !upBtn, 'button offered although unsupported');
  } catch (err) { check('SWEEP-ERROR', false, String(err && err.message || err)); }
  const writes = window.__rec.log.slice(start).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  check('Z-01 the sweep sent no write request', writes.length === 0, writes.join());
  const failures = results.filter(r => !r.ok);
  window.__upgradeResult = { state, passed: results.length - failures.length, failed: failures.length, failures: failures.map(f => f.id + ': ' + String(f.detail).slice(0, 90)) };
  return JSON.stringify(window.__upgradeResult);
})();
