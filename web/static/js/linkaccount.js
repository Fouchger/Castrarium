// Linking a media-server account to a local user. Plex (popup) and Jellyfin/Emby (password) linking
// are listed in TODO.md; until then the button says so instead of failing silently.
(function () {
  'use strict';
  window.LinkAccount = {
    start: function () {
      UI.toast('Linking a media server account is not available yet.', 'info');
    }
  };
})();
