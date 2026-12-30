// Apply the saved theme before first paint to avoid a flash (kept external for the CSP).
(function () {
  if (localStorage.getItem('castrarium.theme') === 'dark') document.documentElement.dataset.theme = 'dark';
})();
