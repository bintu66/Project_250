(() => {
  const root = document.documentElement;
  const themeToggle = document.querySelector('[data-theme-toggle]');
  const sidebarToggle = document.querySelector('[data-sidebar-toggle]');
  const sidebar = document.querySelector('#app-sidebar');
  const sidebarBackdrop = document.querySelector('[data-sidebar-backdrop]');

  const savePreference = (key, value) => {
    try {
      localStorage.setItem(key, value);
    } catch (error) {
      console.warn(`Unable to save ${key} preference.`, error);
    }
  };

  const applyTheme = (theme) => {
    root.dataset.theme = theme;
    const label = theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode';
    themeToggle.setAttribute('aria-label', label);
    themeToggle.title = label;
  };

  const setSidebarCollapsed = (collapsed, persist = true) => {
    root.dataset.sidebarCollapsed = String(collapsed);
    sidebarToggle.setAttribute('aria-expanded', String(!collapsed));
    sidebarToggle.setAttribute('aria-label', collapsed ? 'Show navigation' : 'Hide navigation');
    sidebar.setAttribute('aria-hidden', String(collapsed));
    sidebar.inert = collapsed;

    if (persist) {
      savePreference('schoolos-sidebar-collapsed', String(collapsed));
    }
  };

  applyTheme(root.dataset.theme);
  setSidebarCollapsed(root.dataset.sidebarCollapsed === 'true', false);

  themeToggle.addEventListener('click', () => {
    const nextTheme = root.dataset.theme === 'dark' ? 'light' : 'dark';
    applyTheme(nextTheme);
    savePreference('schoolos-theme', nextTheme);
  });

  sidebarToggle.addEventListener('click', () => {
    setSidebarCollapsed(root.dataset.sidebarCollapsed !== 'true');
  });

  sidebarBackdrop.addEventListener('click', () => {
    setSidebarCollapsed(true);
    sidebarToggle.focus();
  });

  sidebar.querySelectorAll('a').forEach((link) => {
    link.addEventListener('click', () => {
      if (window.matchMedia('(max-width: 767px)').matches) {
        setSidebarCollapsed(true);
      }
    });
  });

  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && root.dataset.sidebarCollapsed === 'false') {
      setSidebarCollapsed(true);
      sidebarToggle.focus();
    }
  });
})();
