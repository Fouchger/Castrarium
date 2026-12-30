// Rotating backdrop for the pre-login screens (setup, login, reset password).
// Fetches trending backdrop paths from /api/v1/backdrops and cross-fades through them,
// loading images through our own /imageproxy. With no images the plain background stays.
(function () {
  'use strict';
  var ROTATE_MS = 6000;
  var MAX_IMAGES = 20;
  var SIZE = 'w1280';

  function start(root) {
    if (!root) return;
    var reduceMotion = window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches;

    fetch('/api/v1/backdrops', { headers: { Accept: 'application/json' } })
      .then(function (r) { return r.ok ? r.json() : []; })
      .catch(function () { return []; })
      .then(function (paths) {
        if (!Array.isArray(paths) || !paths.length) return;
        var layers = paths.slice(0, MAX_IMAGES).map(function (p) {
          var layer = document.createElement('div');
          layer.className = 'fader-layer';
          layer.dataset.src = '/imageproxy/tmdb/t/p/' + SIZE + p;
          root.appendChild(layer);
          return layer;
        });

        var active = -1;

        function load(layer, done) {
          if (layer.dataset.loaded) return done(true);
          var img = new Image();
          img.alt = '';
          img.decoding = 'async';
          img.onload = function () {
            layer.dataset.loaded = '1';
            layer.appendChild(img);
            done(true);
          };
          img.onerror = function () { layer.remove(); done(false); };
          img.src = layer.dataset.src;
        }

        function show(i) {
          var layer = layers[i];
          if (!layer || !layer.isConnected) return;
          load(layer, function (ok) {
            if (!ok) return;
            if (layers[active]) layers[active].classList.remove('active');
            layer.classList.add('active');
            active = i;
          });
        }

        layers = layers.filter(Boolean);
        show(0);
        if (reduceMotion || layers.length < 2) return;
        setInterval(function () {
          if (document.hidden) return;
          layers = layers.filter(function (l) { return l.isConnected; });
          if (layers.length < 2) return;
          show((active + 1) % layers.length);
        }, ROTATE_MS);
      });
  }

  window.CastrariumBackdrop = { start: start };
  document.addEventListener('DOMContentLoaded', function () {
    start(document.querySelector('.fader'));
  });
})();
