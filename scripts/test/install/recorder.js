// Passive recorder. Paste into the browser pane (javascript_exec) on the tab under test.
// Logs clicks, changed fields (names only, never values), screen text changes, request
// method/path/status/time and JS errors. Read it with: JSON.stringify(window.__rec.log)
// A full page load removes it (log stays in sessionStorage.__rec_log); paste it again.
(() => {
  if (window.__rec) return 'already running';
  sessionStorage.removeItem('__rec_log');
  const KEY = '__rec_log', log = [];
  const add = (type, data) => {
    log.push({ t: new Date().toISOString().slice(11, 23), type, ...data });
    try { sessionStorage.setItem(KEY, JSON.stringify(log.slice(-2000))); } catch (e) {}
  };
  const label = el => {
    if (!el) return '';
    const b = el.closest('button,a,input,select,textarea,[role=switch],[role=button],label') || el;
    return (b.tagName || '').toLowerCase() + (b.type ? '[' + b.type + ']' : '') + ' ' +
      ((b.getAttribute && (b.getAttribute('aria-label') || b.name || b.id)) || '') +
      ' "' + ((b.innerText || '').trim().slice(0, 50)) + '"';
  };
  add('start', { url: location.href, title: document.title });
  document.addEventListener('click', e => add('click', { el: label(e.target) }), true);
  document.addEventListener('change', e => {
    const x = e.target;
    add('change', { el: label(x), kind: x.type, checked: x.type === 'checkbox' ? x.checked : undefined });
  }, true);
  let lastUrl = location.href, lastTitle = document.title, lastSnap = '';
  const snap = () => (document.querySelector('main') || document.body).innerText.replace(/\s+/g, ' ').trim().slice(0, 1500);
  const check = () => {
    if (location.href !== lastUrl || document.title !== lastTitle) {
      lastUrl = location.href; lastTitle = document.title; add('nav', { url: lastUrl, title: lastTitle });
    }
    const s = snap();
    if (s !== lastSnap) { lastSnap = s; add('screen', { text: s }); }
  };
  let timer;
  new MutationObserver(() => { clearTimeout(timer); timer = setTimeout(check, 400); })
    .observe(document.documentElement, { subtree: true, childList: true, characterData: true });
  window.addEventListener('hashchange', check);
  window.addEventListener('popstate', check);
  const of = window.fetch;
  window.fetch = async function (input, init) {
    const u = typeof input === 'string' ? input : input.url;
    const m = (init && init.method) || input.method || 'GET';
    const s = performance.now();
    try {
      const r = await of.apply(this, arguments);
      add('req', { m, u: u.replace(location.origin, ''), status: r.status, ms: Math.round(performance.now() - s) });
      return r;
    } catch (err) { add('req', { m, u, error: String(err.message || err) }); throw err; }
  };
  const ox = XMLHttpRequest.prototype.open, os = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function (m, u) { this.__m = m; this.__u = u; return ox.apply(this, arguments); };
  XMLHttpRequest.prototype.send = function () {
    const s = performance.now();
    this.addEventListener('loadend', () => add('req', { m: this.__m, u: String(this.__u).replace(location.origin, ''), status: this.status, ms: Math.round(performance.now() - s) }));
    return os.apply(this, arguments);
  };
  window.addEventListener('error', e => add('jserror', { msg: e.message }));
  window.addEventListener('unhandledrejection', e => add('jserror', { msg: 'promise: ' + String(e.reason) }));
  window.__rec = { log };
  check();
  return 'recording at ' + location.href;
})();
