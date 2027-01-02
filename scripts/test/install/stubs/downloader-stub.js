// Copied from Developer 1's end-to-end stub (2027-01-02), kept here so the download checks can be repeated. Read it before you run it: it only
// serves local HTTP on port 9000 and writes a 2 KB dummy .mkv under /data/downloads when a fake download 'finishes'. DISPOSABLE test stack only.
// One container, port 9000: a Torznab indexer (/api) AND a qBittorrent Web API v2 stand-in, plus a .torrent file.
// Run: docker run -d --name stub --network <net> --network-alias stub -v <this file>:/stub.js:ro -v <host downloads dir>:/data/downloads node:22-alpine node /stub.js
// The app container must mount the SAME host dir at /data/downloads (the stub writes the "finished" files there).
const http=require('http'),fs=require('fs'),crypto=require('crypto'),url=require('url');
const caps=`<caps><server title="Stub"/><searching><search available="yes" supportedParams="q"/><movie-search available="yes" supportedParams="q,imdbid,tmdbid"/><tv-search available="yes" supportedParams="q,season,ep"/></searching><categories><category id="2000" name="Movies"/><category id="5000" name="TV"/></categories></caps>`;
const H1='c12fe1c06bba254a9dc9f519b335aa7c1367a88a';
const feed=()=>`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
<item><title>The.Matrix.1999.1080p.BluRay.x264-GRP</title><guid>m1</guid><link>magnet:?xt=urn:btih:${H1}&amp;dn=The.Matrix.1999.1080p.BluRay.x264-GRP</link><enclosure url="magnet:?xt=urn:btih:${H1}&amp;dn=The.Matrix.1999.1080p.BluRay.x264-GRP" length="1000"/><torznab:attr name="seeders" value="20"/><torznab:attr name="infohash" value="${H1}"/><torznab:attr name="category" value="2000"/></item>
<item><title>Breaking.Bad.S01E01.720p.HDTV.x264-GRP</title><guid>t1</guid><link>http://stub:9000/dl/bb.torrent?apikey=SECRETKEY</link><enclosure url="http://stub:9000/dl/bb.torrent?apikey=SECRETKEY" length="1000"/><torznab:attr name="seeders" value="9"/><torznab:attr name="category" value="5000"/></item>
</channel></rss>`;
const info='d6:lengthi5e4:name38:Breaking.Bad.S01E01.720p.HDTV.x264-GRP12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaae';
const torrent='d8:announce10:http://t/a4:info'+info+'e';
const sha=crypto.createHash('sha1').update(info).digest('hex');
const torrents=[], cats={};
const body=req=>new Promise(r=>{const c=[];req.on('data',d=>c.push(d));req.on('end',()=>r(Buffer.concat(c)))});
// --- Stub private tracker (for a DEFINITION-based indexer, stubs/stubtracker.yml). Needs the cookie "sess=ok". Its result link is a DETAIL page;
// the torrent is behind a link on that page. GET /__hits lists what was requested, with whether the cookie came along. ---
const infoR='d6:lengthi5e4:name46:The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP12:piece lengthi16384e6:pieces20:bbbbbbbbbbbbbbbbbbbbe';
const torrentR='d8:announce10:http://t/a4:info'+infoR+'e';
const shaR=crypto.createHash('sha1').update(infoR).digest('hex');
const hits=[]; const authed=req=>/(^|;\s*)sess=ok(;|$)/.test(req.headers.cookie||'');
const login='<html><body><form action="login.php"><input name="u"></form>Please log in</body></html>';
http.createServer(async(req,res)=>{
 const u=url.parse(req.url,true),p=u.pathname;
 if(p==='/api'){ if(u.query.apikey!=='SECRETKEY'){res.end('<error code="100" description="bad key"/>');return} res.end(u.query.t==='caps'?caps:feed());return}
 if(p==='/dl/bb.torrent'){ if(u.query.apikey!=='SECRETKEY'){res.statusCode=403;res.end();return} res.end(torrent);return}
 if(['/index.php','/browse.php','/details.php','/download.php'].includes(p)){ const ok=authed(req); hits.push({path:p+(u.search||''),cookie:ok}); res.setHeader('Content-Type',p==='/download.php'&&ok?'application/x-bittorrent':'text/html');
   if(!ok){res.end(login);return}
   if(p==='/index.php'){res.end('<html><body><a href="logout.php">Log out</a></body></html>');return}
   if(p==='/browse.php'){res.end('<html><body><table><tr class="row"><td class="cat">1</td><td><a class="t" href="details.php?id=7">The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP</a></td><td class="s">15</td><td class="z">1 GB</td></tr></table></body></html>');return}
   if(p==='/details.php'){res.end('<html><body><h1>Details</h1><a class="dl" href="download.php?id=7">Download</a></body></html>');return}
   res.end(torrentR);return}
 if(p==='/__hits'){res.end(JSON.stringify(hits));return}
 if(p==='/api/v2/auth/login'){res.setHeader('Set-Cookie','SID=x; Path=/');res.statusCode=204;res.end();return}
 if(p==='/api/v2/torrents/categories'){const o={};for(const k in cats)o[k]={name:k,savePath:cats[k]};res.end(JSON.stringify(o));return}
 if(p==='/api/v2/torrents/createCategory'||p==='/api/v2/torrents/editCategory'){const b=new URLSearchParams((await body(req)).toString());cats[b.get('category')]=b.get('savePath');res.end();return}
 if(p==='/api/v2/torrents/add'){const b=(await body(req)).toString('latin1');
   const f=n=>{const m=b.match(new RegExp('name="'+n+'"\\r\\n\\r\\n([^\\r]*)'));return m&&m[1]};
   const cat=f('category'),tags=f('tags'),urls=f('urls');let hash,name;
   if(urls&&!/^magnet:/i.test(urls)){res.end('Ok.');return}
   if(b.includes('<html')||b.includes('<!DOCTYPE')){res.statusCode=415;res.end('Fails.');return}
   if(urls){hash=(urls.match(/btih:([0-9a-f]{40})/i)||[])[1];name=decodeURIComponent((urls.match(/dn=([^&]*)/)||[,''])[1])}
   else if(b.includes(infoR)){hash=shaR;name='The.Matrix.Reloaded.2003.1080p.BluRay.x264-GRP'}
   else{hash=sha;name='Breaking.Bad.S01E01.720p.HDTV.x264-GRP'}
   torrents.push({hash,name,cat,tags,t:Date.now()});res.end('Ok.');return}
 if(p==='/api/v2/torrents/info'){ // progress 0->1 over 6 s; at 100% the stub writes the video into /data/downloads/<app>/download/<name>/
   const out=torrents.map(t=>{const pr=Math.min(1,(Date.now()-t.t)/6000),app=t.cat.startsWith('radarr')?'radarr':'sonarr';
     if(pr>=1&&!t.done){t.done=true;const dir=`/data/downloads/${app}/download/${t.name}`;fs.mkdirSync(dir,{recursive:true});fs.writeFileSync(dir+'/'+t.name+'.mkv',Buffer.alloc(2000,1))}
     return {hash:t.hash,name:t.name,state:pr>=1?'stalledUP':'downloading',progress:pr,size:2000,save_path:`/data/downloads/${app}/download`,tags:t.tags,category:t.cat}});
   const tag=u.query.tag;res.end(JSON.stringify(tag?out.filter(o=>o.tags.split(',').map(s=>s.trim()).includes(tag)):out));return}
 res.statusCode=404;res.end();
}).listen(9000);
