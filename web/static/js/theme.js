// Apply the saved theme before first paint to avoid a flash (kept external for the CSP). Without a saved light/dark choice the
// theme follows the system (Settings > UI: Theme Auto).
(function () {
  var saved = localStorage.getItem('castrarium.theme');
  if (saved === 'dark' || (!saved && window.matchMedia && matchMedia('(prefers-color-scheme: dark)').matches)) document.documentElement.dataset.theme = 'dark';
})();
