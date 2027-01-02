// A stub of qBittorrent's Web API v2, just enough for the downloader checks. It keeps its categories in memory and logs every
// call, so a test can see what Castrarium asked for. Nothing is downloaded. Read the log: GET /__log
//   docker run -d --name tl-qbt --network castrarium -p 127.0.0.1:6991:8080 -v "<this folder>:/w:ro" node:22-alpine node /w/qbt-stub.js
// Any user name and password sign in. It is for a DISPOSABLE test stack only.
const http = require('http');
const cats = {}, log = [];
http.createServer((req, res) => {
  let body = '';
  req.on('data', d => { body += d; if (body.length > 1e6) req.destroy(); });
  req.on('end', () => {
    const u = new URL(req.url, 'http://x'), form = new URLSearchParams(/x-www-form-urlencoded/.test(req.headers['content-type'] || '') ? body : '');
    const send = (code, text, type) => { res.writeHead(code, { 'Content-Type': type || 'text/plain' }); res.end(text); };
    if (u.pathname === '/__log') return send(200, JSON.stringify(log), 'application/json');
    log.push({ m: req.method, p: u.pathname, category: form.get('category') || undefined, savePath: form.get('savePath') || undefined });
    switch (u.pathname) {
      case '/api/v2/auth/login': res.setHeader('Set-Cookie', 'SID=stub; Path=/'); return send(200, 'Ok.');
      case '/api/v2/app/version': return send(200, 'v5.0.0');
      case '/api/v2/app/webapiVersion': return send(200, '2.11.2');
      case '/api/v2/app/preferences': return send(200, JSON.stringify({ save_path: '/data/downloads' }), 'application/json');
      case '/api/v2/torrents/categories': return send(200, JSON.stringify(cats), 'application/json');
      case '/api/v2/torrents/createCategory': case '/api/v2/torrents/editCategory': cats[form.get('category')] = { name: form.get('category'), savePath: form.get('savePath') || '' }; return send(200, '');
      case '/api/v2/torrents/info': return send(200, '[]', 'application/json');
      default: return send(404, 'not in the stub');
    }
  });
}).listen(8080);
