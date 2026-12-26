// Loaded before the page is drawn, so a saved theme does not flash.
(() => {
  try {
    const theme = localStorage.getItem('yeongsa.theme');
    if (theme === 'light' || theme === 'dark') document.documentElement.dataset.theme = theme;
  } catch {
    // Storage is unavailable: follow the device setting.
  }
})();
