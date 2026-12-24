// Apply the saved palette before the stylesheet loads to avoid a light flash.
(() => {
  const key = 'kvgate.theme';
  const system = matchMedia('(prefers-color-scheme: dark)');
  const bar = document.querySelector('meta[name="theme-color"]');
  let preference = 'system';
  try {
    const saved = localStorage.getItem(key);
    if (saved === 'dark' || saved === 'light') preference = saved;
  } catch {
    // Storage can be unavailable in private browsing.
  }

  function apply() {
    const dark = preference === 'system' ? system.matches : preference === 'dark';
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    bar.content = dark ? '#0e1525' : '#1339ef';
  }
  apply();
  system.addEventListener('change', apply);

  document.addEventListener('DOMContentLoaded', () => {
    const buttons = document.querySelectorAll('.appearance button');
    function markSelection() {
      for (const button of buttons) button.setAttribute('aria-pressed', button.value === preference);
    }
    markSelection();
    for (const button of buttons) button.onclick = () => {
      preference = button.value;
      apply();
      markSelection();
      try {
        if (preference === 'system') localStorage.removeItem(key);
        else localStorage.setItem(key, preference);
      } catch {
        // Keep the selection for the current page.
      }
    };
  });
})();
