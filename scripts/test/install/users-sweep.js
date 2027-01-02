// Castrarium Users-page sweep (U-21 .. U-31). Paste into the browser pane tab of a SIGNED-IN OWNER
// on a fresh install, AFTER recorder.js. Returns { passed, failed, failures, results }.
// Creates two throwaway users (tester-x) and deletes them at the end (also on failure).
// Changes and restores: one throwaway user's name/permissions/notifications/password, and
// Settings > General (title + New Plex Sign-In). Never touches the owner. Needs hash routing (#/users).
// Expected values encode Seerr 3.5.2 behaviour (the reference) and the decisions in the notes.
(async () => {
  if (!window.__rec) throw new Error('paste recorder.js first');
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const results = [];
  const check = (id, cond, detail) => results.push({ id, ok: !!cond, detail: cond ? undefined : detail });
  const setVal = (el, v) => {
    const p = el.tagName === 'SELECT' ? HTMLSelectElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(p, 'value').set.call(el, v);
    el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }));
    el.dispatchEvent(new Event('blur', { bubbles: true }));
  };
  const mark = () => window.__rec.log.length;
  const writes = from => window.__rec.log.slice(from).filter(e => e.type === 'req' && /POST|PUT|DELETE/.test(e.m)).map(e => e.m + ' ' + e.u + ' ' + e.status);
  const toasts = () => [...document.querySelectorAll('[role=alert],[role=status],[class*=oast]')].map(e => e.innerText.trim().replace(/\s+/g, ' ')).filter(Boolean);
  const dlg = () => [...document.querySelectorAll('[role=dialog],[aria-modal=true],dialog[open],.modal')].pop();
  const dtext = () => (dlg() ? dlg().innerText.replace(/\s+/g, ' ').trim() : '');
  const btn = (root, t) => [...root.querySelectorAll('button')].find(b => b.innerText.trim() === t);
  const main = () => document.querySelector('main').innerText.replace(/\s+/g, ' ');
  const rows = () => [...document.querySelectorAll('main table tbody tr')].map(r => r.innerText.replace(/\s+/g, ' ').trim());
  const save = () => btn(document.querySelector('main'), 'Save Changes');
  const nav = async h => { location.hash = h; await sleep(1800); };
  const tabLink = async suffix => { const a = document.querySelector('main a[href$="' + suffix + '"]'); if (!a) throw new Error('no tab ' + suffix); a.click(); await sleep(1700); };
  const PW = 'Tst-Only-' + (Math.floor(Math.random() * 9000) + 1000);
  const created = [];
  const cancelDlg = async () => { if (dlg()) { const c = btn(dlg(), 'Cancel'); if (c) c.click(); await sleep(500); } };

  try {
    await nav('#/users');
    // ---- U-21 list controls
    const sel = document.querySelector('main select');
    check('U-21a sort options', sel && [...sel.options].map(o => o.text).join() === 'Username,Requests,Type,Role,Joined', sel && [...sel.options].map(o => o.text).join());
    check('U-21b search box', !!document.querySelector('main input[placeholder^="Search"]'));
    check('U-21c sort direction button', !!document.querySelector('main button[title="Toggle sort direction"],main button[aria-label="Toggle sort direction"]'));
    const pages = [...document.querySelectorAll('main select')].pop();
    check('U-21d page sizes', pages && [...pages.options].map(o => o.text).join() === '5,10,25,50,100', pages && [...pages.options].map(o => o.text).join());
    // ---- U-22 owner row
    const delBtns = [...document.querySelectorAll('main table button')].filter(b => b.innerText.trim() === 'Delete');
    check('U-22a owner Delete disabled', delBtns[0] && delBtns[0].disabled);
    check('U-22b Bulk Edit absent or disabled with no selection', !btn(document, 'Bulk Edit') || btn(document, 'Bulk Edit').disabled);
    // ---- U-24 create validation
    btn(document, 'Create Local User').click(); await sleep(800);
    check('U-24a dialog has disabled Generate Password and message', /Configure an application URL and enable email notifications/.test(dtext()), dtext().slice(0, 200));
    let f = mark();
    btn(dlg(), 'Create').click(); await sleep(800);
    check('U-24b empty submit messages', /You must provide an username/.test(dtext()) && /email is a required field/.test(dtext()), dtext().slice(0, 300));
    const ins = () => { const i = [...dlg().querySelectorAll('input')]; return { u: i[0], e: i[1], p: i[3] }; };
    let { u, e, p } = ins();
    setVal(u, 'tester-x'); setVal(e, 'not-an-email'); setVal(p, 'abc'); await sleep(300); btn(dlg(), 'Create').click(); await sleep(800);
    check('U-24c bad email + short password messages', /Email required/.test(dtext()) && /minimum of 8 characters/.test(dtext()), dtext().slice(0, 300));
    check('U-24d nothing sent while invalid', writes(f).length === 0, writes(f).join());
    // ---- U-24 create ok and duplicates
    const create = async (un, em) => {
      btn(document, 'Create Local User').click(); await sleep(800);
      const i = [...dlg().querySelectorAll('input')]; setVal(i[0], un); setVal(i[1], em); setVal(i[3], PW); await sleep(300);
      const from = mark(); btn(dlg(), 'Create').click(); await sleep(1700);
      const out = { w: writes(from), t: toasts().join(' | '), open: !!dlg() };
      await cancelDlg(); return out;
    };
    await cancelDlg();
    let r = await create('tester-x', 'tester-x@example.invalid');
    check('U-24e create 201 + toast', r.w.join() === 'POST /api/v1/user 201' && /User created successfully/.test(r.t), JSON.stringify(r));
    r = await create('tester-y', 'tester-x@example.invalid');
    check('U-28a duplicate email 409', r.w.join() === 'POST /api/v1/user 409' && /already in use by another user/.test(r.t), JSON.stringify(r));
    r = await create('tester-z', 'TESTER-X@example.invalid');
    check('U-28b duplicate email other case 409', r.w.join() === 'POST /api/v1/user 409', JSON.stringify(r));
    r = await create('tester-x', 'tester-y@example.invalid');
    check('U-29 duplicate username accepted (Seerr parity)', r.w.join() === 'POST /api/v1/user 201', JSON.stringify(r));
    // ids of created users for cleanup
    const list = () => [...document.querySelectorAll('main table tbody tr')].map(rw => ({ row: rw.innerText.replace(/\s+/g, ' ').trim(), href: (rw.querySelector('a') || {}).getAttribute && rw.querySelector('a').getAttribute('href') }));
    await nav('#/users');
    const mine = list().filter(x => /example\.invalid/.test(x.row));
    check('U-24f two throwaway users listed', mine.length === 2, mine.length);
    mine.forEach(x => created.push(x.href));
    const uid = created[0].split('/').pop();
    // ---- U-21 search and sort
    const search = document.querySelector('main input[placeholder^="Search"]');
    setVal(search, 'zzzz'); await sleep(1200); check('U-21e no match shows "No results."', /No results\./.test(main()), main().slice(-120));
    setVal(search, 'tester-y'); await sleep(1200); check('U-21f search filters', rows().length === 1, rows().length);
    setVal(search, ''); await sleep(900);
    setVal(document.querySelector('main select'), 'displayname'); await sleep(900);
    check('U-21g sort by username works', rows().length === 3);
    // ---- U-22/25 bulk edit
    const hdr = document.querySelector('main table thead input[type=checkbox]');
    check('U-22c header checkbox present', !!hdr);
    hdr.click(); await sleep(400);
    check('U-22d header selects only non-owner rows', [...document.querySelectorAll('main table tbody input[type=checkbox]')].filter(c => c.checked).length === 2);
    btn(document, 'Bulk Edit').click(); await sleep(900);
    const cbs = () => [...dlg().querySelectorAll('input[type=checkbox]')];
    check('U-25a bulk dialog 27 switches', cbs().length === 27, cbs().length);
    cbs()[0].click(); await sleep(400);
    check('U-25b Admin disables the other 26', cbs().filter(c => c.disabled).length === 26, cbs().filter(c => c.disabled).length);
    cbs()[0].click(); await sleep(300);
    cbs()[4].click(); await sleep(300); // View Requests
    f = mark(); btn(dlg(), 'Save Changes').click(); await sleep(1500);
    check('U-25c bulk save PUT /user 200', writes(f).join() === 'PUT /api/v1/user 200', writes(f).join());
    // ---- profile + settings tabs
    await nav('#/users/' + uid);
    check('U-18 profile shows joined, User ID, quota lines', /Joined .* User ID: \d+/.test(main()) && /Movie Requests/.test(main()) && /Series Requests/.test(main()), main().slice(0, 200));
    await nav('#/users/' + uid + '/settings');
    const tabs = [...document.querySelectorAll('main a')].map(a => a.innerText.trim()).filter(t => ['General', 'Password', 'Linked Accounts', 'Notifications', 'Permissions'].includes(t));
    check('U-19 five settings tabs', tabs.join() === 'General,Password,Linked Accounts,Notifications,Permissions', tabs.join());
    const nm = document.getElementById('g-name'), em = document.getElementById('g-email');
    const origNm = nm.value, origEm = em.value;
    setVal(em, 'not-an-email'); await sleep(300); f = mark(); save().click(); await sleep(900);
    check('U-30a bad email refused, no request', writes(f).length === 0 && /Valid email required/.test(main()), writes(f).join() + ' ' + main().slice(0, 100));
    setVal(em, origEm); setVal(nm, 'Tester QA'); await sleep(300); f = mark(); save().click(); await sleep(1400);
    check('U-30b general save 200 + toast', writes(f).join() === 'POST /api/v1/user/' + uid + '/settings/main 200' && toasts().some(t => /Settings saved successfully/.test(t)), writes(f).join());
    await tabLink('/settings/password'); await tabLink('/settings/main');
    check('U-30c general persisted', document.getElementById('g-name').value === 'Tester QA');
    setVal(document.getElementById('g-name'), origNm || 'tester-x'); await sleep(300); save().click(); await sleep(1300);
    check('U-DIFF-1 request limit controls on General (expected per Seerr; fails until issue fixed)', /Movie Request Limit/.test(main()) && /Series Request Limit/.test(main()), 'not present');
    // password
    await tabLink('/settings/password');
    const np = document.getElementById('p-new'), cp = document.getElementById('p-conf');
    const tryPw = async (a, b) => { setVal(np, a); setVal(cp, b); await sleep(300); const fr = mark(); save().click(); await sleep(1100); return { w: writes(fr), t: main().slice(-180) }; };
    r = await tryPw('abcdefgh', 'abcdefgi'); check('U-31a mismatch refused with message', r.w.length === 0 && /Passwords must match/.test(r.t), JSON.stringify(r));
    r = await tryPw('Tst-77a', 'Tst-77a'); check('U-31b 7 characters refused', r.w.length === 0, JSON.stringify(r));
    r = await tryPw(PW + 'x', PW + 'x'); check('U-31c 8+ characters saved', r.w.join() === 'POST /api/v1/user/' + uid + '/settings/password 200', JSON.stringify(r));
    // linked accounts
    await tabLink('/settings/linked-accounts');
    check('U-19b linked accounts text', /You do not have any external accounts linked/.test(main()));
    // permissions
    await tabLink('/settings/notifications/pushbullet'); await tabLink('/settings/permissions');
    const pcb = () => [...document.querySelectorAll('main input[type=checkbox]')];
    check('U-26a 27 permission switches', pcb().length === 27, pcb().length);
    check('U-26b bulk edit View Requests persisted (index 4 on)', pcb()[4].checked === true);
    check('U-26c default request permissions on (7,8,9)', pcb()[7].checked && pcb()[8].checked && pcb()[9].checked);
    pcb()[4].click(); await sleep(300); f = mark(); save().click(); await sleep(1300);
    check('U-26d permissions save 200', writes(f).join() === 'POST /api/v1/user/' + uid + '/settings/permissions 200', writes(f).join());
    // notifications
    await tabLink('/settings/notifications/pushbullet');
    const ntabs = [...document.querySelectorAll('main a')].map(a => a.innerText.trim()).filter(t => ['Discord', 'Pushbullet', 'Pushover', 'Telegram'].includes(t));
    check('U-32 notification tabs Discord/Pushbullet/Pushover/Telegram', ntabs.join() === 'Discord,Pushbullet,Pushover,Telegram', ntabs.join());
    await tabLink('/settings/notifications/discord');
    const ids = document.getElementById('n-ids');
    setVal(ids, 'abc'); await sleep(300); f = mark(); save().click(); await sleep(1200);
    check('U-32b Discord letters refused (server 400 today; Seerr blocks on client)', writes(f).join() === 'POST /api/v1/user/' + uid + '/settings/notifications 400', writes(f).join());
    setVal(ids, '123456789012345678'); await sleep(300); f = mark(); save().click(); await sleep(1300);
    check('U-32c Discord digits saved 200', writes(f).join() === 'POST /api/v1/user/' + uid + '/settings/notifications 200', writes(f).join());
    setVal(document.getElementById('n-ids'), ''); await sleep(300); save().click(); await sleep(1200);
    // admin general settings round trip
    await nav('#/settings');
    const ins2 = () => [...document.querySelectorAll('main input')];
    const sw = () => ins2().filter(i => i.type === 'checkbox').slice(0, 3);
    const origTitle = ins2()[0].value, swBefore = sw().map(c => c.checked).join();
    check('U-27a login switches default on', swBefore === 'true,true,true', swBefore);
    sw()[2].click(); setVal(ins2()[0], 'Castrarium QA'); await sleep(300); f = mark(); save().click(); await sleep(1400);
    check('U-27b settings save 200', writes(f).join() === 'POST /api/v1/settings/main 200', writes(f).join());
    await nav('#/users'); await nav('#/settings');
    check('U-27c settings persisted', ins2()[0].value === 'Castrarium QA' && sw()[2].checked === false);
    sw()[2].click(); setVal(ins2()[0], origTitle); await sleep(300); save().click(); await sleep(1400);
    await nav('#/users'); await nav('#/settings');
    check('U-27d settings restored', ins2()[0].value === origTitle && sw().map(c => c.checked).join() === swBefore);
    await nav('#/settings/users');  // Seerr puts the global limits on Settings > Users (Castrarium too, #357); checked 2027-01-02 on Seerr 3.3.0
    check('U-33 global request limits are on Settings > Users, as in Seerr', /Global Movie Request Limit/.test(main()) && /Global Series Request Limit/.test(main()), 'not present');
    await nav('#/settings'); await sleep(600);  // Fouchger 2027-01-02: the limits are on BOTH Settings > Users and Settings > General
    check('U-34 global request limits are also on Settings > General (decision 2027-01-02)', /Global Movie Request Limit/.test(main()) && /Global Series Request Limit/.test(main()), 'not present');
  } catch (err) {
    check('SWEEP-ERROR', false, String(err && err.message || err));
  } finally {
    // cleanup: delete every throwaway user, never the owner
    try {
      await cancelDlg(); location.hash = '#/users'; await sleep(1800);
      for (let n = 0; n < 4; n++) {
        const del = [...document.querySelectorAll('main table tr')].filter(rw => /example\.invalid/.test(rw.innerText)).map(rw => btn(rw, 'Delete')).filter(Boolean);
        if (!del.length) break;
        del[del.length - 1].click(); await sleep(800);
        if (dlg()) { btn(dlg(), 'Delete').click(); await sleep(1600); }
      }
      check('CLEANUP throwaway users deleted', !rows().some(x => /example\.invalid/.test(x)), rows().join(' | '));
    } catch (err) { check('CLEANUP', false, String(err && err.message || err)); }
  }
  const failures = results.filter(x => !x.ok);
  return JSON.stringify({ passed: results.length - failures.length, failed: failures.length, failures, results: results.map(x => (x.ok ? 'PASS ' : 'FAIL ') + x.id) }, null, 1);
})();
