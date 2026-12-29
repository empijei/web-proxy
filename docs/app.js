(() => {
  const THEME_KEY = 'wapty-docs-theme';

  // 1. Theme toggle (persisted, defaults to dark to match Wapty's primary showcase)
  const root = document.documentElement;
  const themeBtn = document.getElementById('theme-toggle');
  const themeLabel = document.getElementById('theme-label');

  function applyTheme(theme) {
    root.setAttribute('data-theme', theme);
    if (themeBtn) {
      themeBtn.setAttribute('aria-pressed', String(theme === 'light'));
    }
    if (themeLabel) {
      themeLabel.textContent = theme === 'light' ? 'Dark' : 'Light';
    }
  }

  const savedTheme = (() => {
    try {
      return localStorage.getItem(THEME_KEY);
    } catch {
      return null;
    }
  })();

  if (savedTheme === 'light' || savedTheme === 'dark') {
    applyTheme(savedTheme);
  } else {
    applyTheme('dark');
  }

  if (themeBtn) {
    themeBtn.addEventListener('click', () => {
      const next = root.getAttribute('data-theme') === 'light' ? 'dark' : 'light';
      applyTheme(next);
      try {
        localStorage.setItem(THEME_KEY, next);
      } catch {
        // Ignore storage errors in restricted environments
      }
    });
  }

  // 2. Mobile navigation drawer
  const menuToggle = document.getElementById('menu-toggle');
  const navLinks = document.getElementById('primary-nav');
  if (menuToggle && navLinks) {
    menuToggle.addEventListener('click', () => {
      const open = navLinks.classList.toggle('open');
      menuToggle.setAttribute('aria-expanded', String(open));
    });
    navLinks.querySelectorAll('a').forEach((link) => {
      link.addEventListener('click', () => {
        navLinks.classList.remove('open');
        menuToggle.setAttribute('aria-expanded', 'false');
      });
    });
  }

  // 3. Hero interactive Wapty mockup tabs & AI kill switch
  const mockupTabs = document.querySelectorAll('.mockup-tab');
  const mockupPanels = document.querySelectorAll('.mockup-panel');
  mockupTabs.forEach((tab) => {
    tab.addEventListener('click', () => {
      const target = tab.getAttribute('data-mockup-tab');
      mockupTabs.forEach((t) => {
        const active = t === tab;
        t.classList.toggle('active', active);
        t.setAttribute('aria-selected', String(active));
      });
      mockupPanels.forEach((panel) => {
        panel.classList.toggle('active', panel.getAttribute('data-mockup-panel') === target);
      });
    });
  });

  const aiToggle = document.getElementById('mockup-ai-toggle');
  const aiStatusText = document.getElementById('mockup-ai-status');
  if (aiToggle) {
    aiToggle.addEventListener('click', () => {
      const readonly = aiToggle.classList.toggle('readonly');
      aiToggle.textContent = readonly ? 'AI: Read-Only' : 'AI: Active';
      aiToggle.setAttribute('aria-pressed', String(!readonly));
      if (aiStatusText) {
        aiStatusText.textContent = readonly
          ? 'Read-Only freeze active — replay_request, fuzz_request, and add_rewrite_rule are blocked; History and Findings remain readable.'
          : 'Active requests allowed within Target Scope (60 req/min max); mutating requests held in Intercept.';
      }
    });
  }

  // 4. Generic tabbed code blocks (MCP setup, etc.)
  document.querySelectorAll('[data-tab-group]').forEach((group) => {
    const buttons = group.querySelectorAll('[data-tab-target]');
    const panes = group.querySelectorAll('[data-tab-pane]');
    buttons.forEach((btn) => {
      btn.addEventListener('click', () => {
        const target = btn.getAttribute('data-tab-target');
        buttons.forEach((b) => {
          const active = b === btn;
          b.classList.toggle('active', active);
          b.setAttribute('aria-selected', String(active));
        });
        panes.forEach((p) => {
          p.classList.toggle('active', p.getAttribute('data-tab-pane') === target);
        });
      });
    });
  });

  // 5. MCP Tools category filter
  const filterButtons = document.querySelectorAll('[data-tool-filter]');
  const toolRows = document.querySelectorAll('[data-tool-category]');
  filterButtons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const filter = btn.getAttribute('data-tool-filter');
      filterButtons.forEach((b) => {
        const active = b === btn;
        b.classList.toggle('active', active);
        b.setAttribute('aria-pressed', String(active));
      });
      toolRows.forEach((row) => {
        const cat = row.getAttribute('data-tool-category');
        const show = filter === 'all' || cat === filter;
        row.classList.toggle('hidden-row', !show);
      });
    });
  });

  // 6. Copy-to-clipboard buttons
  document.querySelectorAll('.copy-btn').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const block = btn.closest('.code-block');
      const code = block ? block.querySelector('pre code') : null;
      if (!code) return;
      const text = code.textContent || '';
      try {
        await navigator.clipboard.writeText(text);
        const orig = btn.textContent;
        btn.textContent = 'Copied!';
        btn.classList.add('copied');
        setTimeout(() => {
          btn.textContent = orig;
          btn.classList.remove('copied');
        }, 1600);
      } catch {
        // Fallback selection if clipboard API is unavailable
        const range = document.createRange();
        range.selectNodeContents(code);
        const sel = window.getSelection();
        if (sel) {
          sel.removeAllRanges();
          sel.addRange(range);
        }
      }
    });
  });
})();
