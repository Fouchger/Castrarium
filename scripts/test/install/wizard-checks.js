// Castrarium first-run wizard checks (W- checks), read-only. Paste into the browser pane tab at
// http://<host>:6969/setup on a FIRST-RUN (uninitialised) install, AFTER recorder.js, BEFORE any sign-in.
// Returns { passed, failed, failures, results }. It only reads the page and clicks "Configure <server>" then
// "Go back"; it types nothing, signs in to nothing and never presses Finish Setup.
// For the parts that need a media server (sign-in, libraries, Finish) use the manual steps in README.md.
// Expected values encode the reference run against Seerr 3.5.2 (take 2, 2027-01-02) and the decisions in NOTES.md:
//  - Step 4 "Configure Services" is deliberately NOT built (Castrarium has its own movies and series).
//  - The non-admin Jellyfin refusal is intended ("You must use an admin account to sign in.").
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const text = () => main().innerText.replace(/\s+/g, ' ');
  const btn = t => [...document.querySelectorAll('button')].find(b => b.innerText.trim() === t);
  const labels = () => [...document.querySelectorAll('form label')].map(l => l.innerText.trim().replace(/\s+/g, ' '));
  const start = window.__rec.log.length;
  try {
    check('W-01a tab title is Setup', /^Setup/.test(document.title), document.title);
    // ---- step 1
    const steps = [...document.querySelectorAll('nav li')].map(l => l.innerText.trim().replace(/\s+/g, ' '));
    check('W-01b three steps, no Configure Services', steps.length === 3 && !/Configure Services/.test(steps.join()), steps.join('|'));
    check('W-01c welcome text', /Welcome to Castrarium/.test(text()) && /Get started by choosing your media server/.test(text()), text().slice(0, 100));
    check('W-01d Jellyfin, Plex and Emby buttons', ['Configure Jellyfin', 'Configure Plex', 'Configure Emby'].every(btn), 'buttons');
    check('W-01e TMDB notice and trademark line', /TMDB and the TMDB APIs/.test(document.body.innerText) && /belong to their owners, who are not affiliated with Castrarium/.test(document.body.innerText), 'footer');
    // ---- step 2 Plex
    btn('Configure Plex').click(); await sleep(900);
    check('W-02a Plex sign-in screen', /Enter your Plex details/.test(text()) && btn('Go back'), text().slice(0, 120));
    check('W-02b Login with Plex button present', [...document.querySelectorAll('button')].some(b => /Login with/.test(b.innerText)), 'no Login with');
    btn('Go back').click(); await sleep(700);
    // ---- step 2 Jellyfin and Emby forms
    const formFields = ['URL', 'Port', 'Use SSL', 'URL Base', 'Email Address', 'Username', 'Password'];
    for (const kind of ['Jellyfin', 'Emby']) {
      btn('Configure ' + kind).click(); await sleep(900);
      check('W-03 ' + kind + ' sign-in screen text', new RegExp('Enter your ' + kind + ' details').test(text()), text().slice(0, 100));
      const ls = labels();
      check('W-03 ' + kind + ' form fields', formFields.every((f, i) => f === 'URL' ? ls[i] === kind + ' URL' : ls[i] === f), ls.join('|'));
      check('W-03 ' + kind + ' has Sign In and Go back', btn('Sign In') && btn('Go back'), 'buttons');
      // validation: empty submit must not send a request
      const f = window.__rec.log.length;
      btn('Sign In').click(); await sleep(1200);
      const sent = window.__rec.log.slice(f).filter(e => e.type === 'req' && e.m === 'POST').map(e => e.m + ' ' + e.u);
      check('W-04 ' + kind + ' empty Sign In sends no sign-in request', sent.length === 0, sent.join());
      btn('Go back').click(); await sleep(700);
    }
    check('W-05 back at step 1', /Get started by choosing your media server/.test(text()), text().slice(0, 100));
    check('W-06 public settings say uninitialised (initialized:false)', await (async () => { try { return (await (await fetch('/api/v1/settings/public')).json()).initialized === false; } catch (e) { return false; } })(), 'initialized is not false');
  } catch (err) {
    check('WIZARD-ERROR', false, String(err && err.message || err));
  }
  const writes = window.__rec.log.slice(start).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  check('Z-01 only blocked/refused writes (no settings were saved)', writes.every(w => /\s(4\d\d)$/.test(w)), writes.join());
  const failures = results.filter(r => !r.ok);
  const out = { passed: results.length - failures.length, failed: failures.length, failures, results };
  window.__wizardResult = out;
  return JSON.stringify({ passed: out.passed, failed: out.failed, failures });
})();
