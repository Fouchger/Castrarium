// Castrarium Settings sweep (G-, F-, N-, M-, Y- checks). Paste into the browser pane tab of a SIGNED-IN OWNER on an
// initialised Castrarium, AFTER recorder.js. Returns { passed, failed, failures, results }. Needs hash routing.
// READ ONLY: it opens pages, opens every pulldown, picks each option and RESTORES the original value, and switches
// the Naming tabs. It never presses Save / Reset / Generate a Key / Remove / Sync / Start Scan / Add Folder, and it
// fails if any POST/PUT/DELETE is sent (Z-01). "Retrieve Servers from Plex" and "Check now" are read-only requests.
// Reference run: Seerr 3.3.0 (production) settings walked by Fouchger on 2027-01-02.
// Checks named *-DIFF-* encode Seerr behaviour Castrarium 0.0.4 lacks: they FAIL until the issue is fixed (#412).
// Takes about 35 seconds (over the tool's 45 s limit if slow: use the pane's `wait`, result in window.__settingsResult).
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const main = () => document.querySelector('main') || document.body;
  const text = () => main().innerText.replace(/\s+/g, ' ');
  const btn = t => [...main().querySelectorAll('button')].find(b => b.innerText.trim() === t || b.innerText.trim().startsWith(t));
  const nav = async h => { location.hash = h; await sleep(2500); };
  const setSel = (s, v) => { Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value').set.call(s, v); s.dispatchEvent(new Event('change', { bubbles: true })); };
  const selects = () => [...main().querySelectorAll('select')];
  // open every option of a select, confirm it is accepted, then restore; returns the option texts
  const exercise = async s => {
    const orig = s.value, opts = [...s.options].map(o => o.text); let ok = true;
    for (const o of [...s.options]) { setSel(s, o.value); await sleep(150); ok = ok && s.options[s.selectedIndex].text === o.text; }
    setSel(s, orig); await sleep(150);
    return { opts, ok: ok && s.value === orig };
  };
  const start = window.__rec.log.length;
  try {
    // ---- left menu
    const links = [...document.querySelectorAll('nav a')].map(a => a.innerText.trim() + '|' + a.getAttribute('href'));
    check('Y-00 menu has Settings, Media Server, Folders, Naming, System', ['Settings|#/settings', 'Media Server|#/settings/mediaserver', 'Folders|#/settings/folders', 'Naming|#/settings/naming', 'System|#/system'].every(x => links.some(l => l === x || l.startsWith(x))), links.filter(l => /settings|system/.test(l)).join());
    // ---- General (admin)
    await nav('#/settings');
    const t = text();
    check('G-01 General page and Application Title', /General/.test(document.title) && /Application Title/.test(t), document.title);
    check('G-01b sign-in switches and Default Permissions sections', /Enable Local Sign-In/.test(t) && /Enable Plex Sign-In/.test(t) && /Enable New Plex Sign-In/.test(t) && /Default Permissions/.test(t), t.slice(0, 160));
    check('G-01c Save Changes and Generate a Key buttons exist (not pressed)', btn('Save Changes') && btn('Generate a Key'), 'buttons');
    check('G-01d at least 30 switches (sign-in + permissions)', main().querySelectorAll('input[type=checkbox]').length >= 30, main().querySelectorAll('input[type=checkbox]').length);
    check('G-DIFF-1 Display Language is a pulldown list with 30+ languages (#412)', selects().some(s => s.options.length >= 30), 'text box: ' + [...main().querySelectorAll('input[type=text]')].map(i => i.placeholder).join(' | '));
    check('G-DIFF-2 Discover Region and Streaming Region are pulldown lists of 200+ countries (#412)', selects().filter(s => s.options.length >= 200).length >= 2, 'selects with 200+ options: ' + selects().filter(s => s.options.length >= 200).length);
    check('G-DIFF-3 label is "Discover Language" (#412)', /Discover Language/.test(t), 'label is Original Language');
    // ---- Media Server
    await nav('#/settings/mediaserver');
    let s0 = selects()[0];
    check('M-01 server select starts with "Manual configuration"', s0 && s0.options[0].text === 'Manual configuration', s0 && s0.options[0].text);
    check('M-01b Plex fields: Hostname, Port, Use SSL, Web App URL', /Hostname or IP address/i.test(text()) && /Use SSL/.test(text()), text().slice(0, 160));
    check('M-01c Sync Libraries, Start Scan, Save Changes exist', btn('Sync Libraries') && btn('Start Scan') && btn('Save Changes'), 'buttons');
    check('M-01d Tautulli section present', /Tautulli/.test(text()), 'no Tautulli');
    const before = s0.options.length; const r0 = btn('Retrieve Servers from Plex');
    if (r0) { r0.click(); for (let i = 0; i < 40 && s0.options.length === before; i++) await sleep(500); }
    check('M-02 Retrieve Servers from Plex fills the list (needs a signed-in Plex owner)', s0.options.length > before, 'still ' + s0.options.length + ' option(s) after 20 s');
    const ex = await exercise(s0);
    check('M-02b every server option can be chosen and restored', ex.ok, JSON.stringify(ex.opts));
    // ---- Folders
    await nav('#/settings/folders');
    const fs = selects()[0]; const fe = fs ? await exercise(fs) : { opts: [], ok: false };
    check('F-01 folder Type pulldown Movies, TV Series, Music, Other', fe.opts.join() === 'Movies,TV Series,Music,Other' && fe.ok, fe.opts.join());
    check('F-01b Browse and Add Folder buttons exist (not pressed)', btn('Browse') && btn('Add Folder'), 'buttons');
    // ---- Naming
    await nav('#/settings/naming');
    const tabs = [...main().querySelectorAll('[role=tab],a,button')].filter(x => /^(TV Series|Movies|Music)$/.test(x.innerText.trim()));
    check('N-01 three tabs TV Series, Movies, Music', tabs.map(x => x.innerText.trim()).join() === 'TV Series,Movies,Music', tabs.map(x => x.innerText.trim()).join());
    const counts = [];
    for (const tb of tabs) { tb.click(); await sleep(700); counts.push(main().querySelectorAll('input[type=text]').length + '/' + selects().length); }
    check('N-01b text fields / selects per tab: 6/2, 2/1, 3/1', counts.join() === '6/2,2/1,3/1', counts.join());
    tabs[0].click(); await sleep(700);
    const [colon, multi] = selects();
    const ce = colon ? await exercise(colon) : { opts: [], ok: false }, me = multi ? await exercise(multi) : { opts: [], ok: false };
    check('N-02 Colon Replacement options', ce.opts.join() === 'Delete,Replace with Dash,Replace with Space Dash,Replace with Space Dash Space,Smart Replace' && ce.ok, ce.opts.join());
    check('N-02b Multi-episode style options', me.opts.join() === 'Extend,Duplicate,Repeat,Scene,Range,Prefixed Range' && me.ok, me.opts.join());
    check('N-03 Save and Reset to Defaults exist (not pressed)', btn('Save') && btn('Reset to Defaults'), 'buttons');
    // ---- System
    await nav('#/system');
    let st = text();
    check('Y-01 Health shows postgres ok and redis ok', /postgres ok/.test(st) && /redis ok/.test(st), st.slice(0, 160));
    check('Y-01b Modules and About sections', /Modules/.test(st) && /About/.test(st) && /Version \d+\.\d+\.\d+/.test(st), st.slice(0, 260));
    const cn = btn('Check now'); if (cn) { cn.click(); await sleep(4000); st = text(); }
    check('Y-02 Check now reports a newest version', /Newest version \S+/.test(st), st.slice(-200));
    const sb = [...document.querySelectorAll('nav a')].pop();
    check('Y-DIFF-4 sidebar ends with a version badge linking to System, showing the version (#363; Seerr: gray when up to date, yellow + upgrade icon when an update exists)', sb && /\d+\.\d+\.\d+/.test(sb.innerText) && /system/.test(sb.getAttribute('href') || ''), 'last sidebar link: ' + (sb && sb.innerText.trim()));
    check('Y-DIFF-3 System has Logs, Jobs and Cache sections (#360-#362)', /Logs/.test(st) && /Jobs/.test(st) && /Cache/.test(st), 'sections: Health, Modules, About only');
  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  }
  // the Naming page POSTs to /settings/naming/*/example to render its live preview: read-only, so allowed
  const writes = window.__rec.log.slice(start).filter(e => e.type === 'req' && /POST|PUT|DELETE|PATCH/.test(e.m) && !/\/settings\/naming\/[^/]+\/example/.test(e.u)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  check('Z-01 the sweep sent no write request', writes.length === 0, writes.join());
  const failures = results.filter(r => !r.ok);
  const out = { passed: results.length - failures.length, failed: failures.length, failures, results };
  window.__settingsResult = out;
  return JSON.stringify({ passed: out.passed, failed: out.failed, failures });
})();
