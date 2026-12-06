(() => {
  const root = document.documentElement;
  const themeToggle = document.querySelector('[data-theme-toggle]');
  const sidebarToggle = document.querySelector('[data-sidebar-toggle]');
  const sidebar = document.querySelector('#app-sidebar');
  const sidebarBackdrop = document.querySelector('[data-sidebar-backdrop]');

  // theme + sidebar are saved in localStorage
  const savePreference = (key, value) => {
    try {
      localStorage.setItem(key, value);
    } catch (error) {
      console.warn('cant save ' + key, error);
    }
  };

  const applyTheme = (theme) => {
    root.dataset.theme = theme;
    const label = theme === 'dark' ? 'Light mode' : 'Dark mode';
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
      savePreference('classtrail-sidebar-collapsed', String(collapsed));
    }
  };

  applyTheme(root.dataset.theme);
  setSidebarCollapsed(root.dataset.sidebarCollapsed === 'true', false);

  themeToggle.addEventListener('click', () => {
    const nextTheme = root.dataset.theme === 'dark' ? 'light' : 'dark';
    applyTheme(nextTheme);
    savePreference('classtrail-theme', nextTheme);
  });

  sidebarToggle.addEventListener('click', () => {
    setSidebarCollapsed(root.dataset.sidebarCollapsed !== 'true');
  });

  sidebarBackdrop.addEventListener('click', () => {
    setSidebarCollapsed(true);
    sidebarToggle.focus();
  });

  // on phone close the menu after clicking a link
  sidebar.querySelectorAll('a').forEach((link) => {
    link.addEventListener('click', () => {
      if (window.matchMedia('(max-width: 767px)').matches) {
        setSidebarCollapsed(true);
      }
    });
  });

  // data-autosubmit = send the form when the select changes
  document.querySelectorAll('[data-autosubmit]').forEach((el) => {
    el.addEventListener('change', () => el.form.requestSubmit());
  });

  // data-confirm = ask first (all delete buttons)
  document.querySelectorAll('form[data-confirm]').forEach((form) => {
    form.addEventListener('submit', (event) => {
      if (!window.confirm(form.dataset.confirm)) event.preventDefault();
    });
  });

  // disable the button after 1 click so slow net doesnt save twice
  document.querySelectorAll('form[method="POST"], form[method="post"]').forEach((form) => {
    form.addEventListener('submit', (event) => {
      if (event.defaultPrevented) return;
      const button = form.querySelector('button[type="submit"]');
      if (button) setTimeout(() => { button.disabled = true; }, 0);
    });
  });

  // timetable periods: only one edit box open, click outside or Esc closes it
  const cells = document.querySelectorAll('details.cell-edit');
  cells.forEach((cell) => {
    cell.addEventListener('toggle', () => {
      if (cell.open) cells.forEach((other) => { if (other !== cell) other.open = false; });
    });
  });
  document.addEventListener('click', (event) => {
    if (!event.target.closest('details.cell-edit')) cells.forEach((cell) => { cell.open = false; });
  });

  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') cells.forEach((cell) => { cell.open = false; });
    if (event.key === 'Escape' && root.dataset.sidebarCollapsed === 'false') {
      setSidebarCollapsed(true);
      sidebarToggle.focus();
    }
  });
})();
