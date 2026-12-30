(function () {
  'use strict';
  // The wizard is only meant for an uninitialised system.
  window.CastrariumAPI.state().then(function (s) {
    if (s.pub.initialized) location.replace(s.me ? '/' : '/login');
  }).catch(function () {});
})();
