// The notices the logos and data sources we show require (issue #162), in one footer on every page that shows them.
// TMDB: its logo and the "not endorsed" line, because its data and images are on every page (and its images are the
// backdrops of the sign-in pages). Jellyfin: the icon is CC BY-SA 4.0, so it is credited. The IMDb line is shown with
// the IMDb score on the title page (title.js), and TheTVDB needs a notice only where its metadata is shown: today
// only a link to it is (its id comes from TMDB), so there is none.
(function () {
  function el(tag, attrs, kids) {
    var n = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) { if (k === 'text') n.textContent = attrs[k]; else n.setAttribute(k, attrs[k]); });
    (kids || []).forEach(function (c) { n.appendChild(typeof c === 'string' ? document.createTextNode(c) : c); });
    return n;
  }
  function link(href, text, kids) { return el('a', { href: href, target: '_blank', rel: 'noreferrer noopener' }, kids || [text]); }

  var tmdb = el('p', { class: 'credits-tmdb' }, [
    link('https://www.themoviedb.org', 'TMDB', [el('img', { src: '/img/ext/tmdb.svg', alt: 'TMDB', height: '11' })]),
    ' This product uses TMDB and the TMDB APIs but is not endorsed, certified, or otherwise approved by TMDB.'
  ]);
  var others = el('p', { class: 'credits-other' }, [
    'Plex, Jellyfin, Emby and the other names and logos shown belong to their owners, who are not affiliated with Castrarium. ',
    'The Jellyfin icon is \u00a9 the ', link('https://jellyfin.media', 'Jellyfin'), ' contributors, licensed under ',
    link('https://creativecommons.org/licenses/by-sa/4.0/', 'CC BY-SA 4.0'), '.'
  ]);
  var foot = el('footer', { class: 'credits', id: 'credits' }, [tmdb, others]);
  // The sign-in and setup pages are one dark screen: the notice goes inside it. The app puts it under the shell.
  var host = document.querySelector('.auth-screen');
  if (host) host.appendChild(foot); else document.body.appendChild(foot);
})();
