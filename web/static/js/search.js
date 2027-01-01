// Header search and the Search Results page, as in Seerr (MIT), https://github.com/seerr-team/seerr:
// src/components/Layout/SearchInput, src/hooks/useSearchInput.ts and src/components/Search. Re-written in plain
// JavaScript, not copied. See THIRD_PARTY_LICENSES/seerr/NOTICE.md.
// Typing goes to #/search?query=... after a pause of 300 ms (a new history entry the first time, a replaced one while
// already on the page); Enter only leaves the box; the clear button empties it and goes back to where the person was;
// leaving the box empty does the same.
(function () {
  'use strict';
  var input = document.querySelector('.header-search');
  if (!input) return;
  var h = K.h;

  var open = false, lastRoute = null, timer = null, wrap = h('div', { class: 'hs' });
  input.placeholder = 'Search Movies & Series';
  input.autocomplete = 'off';
  input.parentNode.insertBefore(wrap, input);
  var clearBtn = h('button', { class: 'hs-clear', type: 'button', 'aria-label': 'Clear', title: 'Clear', hidden: true }, UI.icon('xcircle'));
  wrap.appendChild(h('span', { class: 'hs-icon', 'aria-hidden': 'true' }, UI.icon('search')));
  wrap.appendChild(input); wrap.appendChild(clearBtn);

  function onSearchPage() { return location.hash.replace(/^#/, '').split('?')[0] === '/search'; }
  function queryNow() {
    var m = location.hash.match(/[?&]query=([^&]*)/);
    try { return m ? decodeURIComponent(m[1].replace(/\+/g, ' ')) : ''; } catch (e) { return ''; }
  }
  function sync() { wrap.classList.toggle('open', open); clearBtn.hidden = input.value.length === 0; }

  // the box closes: back to the page the person came from, or home when they came by a link
  function closed() {
    if (input.value === '' && onSearchPage() && !open) {
      if (lastRoute) location.hash = lastRoute; else location.replace('#/');
      window.scrollTo(0, 0);
    }
  }
  function go() {
    var v = input.value;
    if (v === '' || !open) return;
    var to = '#/search?query=' + encodeURIComponent(v);
    if (onSearchPage()) { if (queryNow() !== v) location.replace(to); }
    else { lastRoute = location.hash || '#/'; location.hash = to; window.scrollTo(0, 0); }
  }

  input.addEventListener('input', function () { sync(); clearTimeout(timer); timer = setTimeout(go, 300); });
  input.addEventListener('focus', function () { open = true; sync(); });
  input.addEventListener('blur', function () { if (input.value === '') { open = false; sync(); closed(); } });
  input.addEventListener('keyup', function (e) { if (e.key === 'Enter') { e.preventDefault(); input.blur(); } });
  clearBtn.addEventListener('click', function () { clearTimeout(timer); open = false; input.value = ''; sync(); closed(); });

  // the box shows what the address says: a link to a search fills it, leaving the page empties it (unless it is being typed in)
  function follow() {
    var q = queryNow();
    if (onSearchPage()) { open = true; if (document.activeElement !== input && input.value !== q) input.value = q; }
    else if (document.activeElement !== input) { input.value = ''; open = false; }
    sync();
  }
  window.addEventListener('hashchange', follow);
  follow();

  // ---- the page ----
  function page(container) {
    var q = queryNow();
    container.textContent = '';
    var box = h('div', {});
    container.appendChild(h('div', { class: 'dc-page' }, h('div', { class: 'dc-top' }, h('h2', { class: 'dc-title' }, h('span', { class: 'g', text: 'Search Results' }))), box));
    if (!input.value && q) input.value = q;
    sync();
    Discover.kit.listView(box, { endpoint: '/search', query: function () { return 'query=' + encodeURIComponent(q); } });
  }

  window.Search = { page: page };
})();
