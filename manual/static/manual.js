(function () {
  var relRoot = document.body.getAttribute('data-rel-root') || '';

  // Wrap wide tables for mobile horizontal scrolling
  document.querySelectorAll('.prose table').forEach(function (table) {
    if (table.parentElement && table.parentElement.classList.contains('table-wrap')) return;
    var wrap = document.createElement('div');
    wrap.className = 'table-wrap';
    if (table.parentNode) {
      table.parentNode.insertBefore(wrap, table);
      wrap.appendChild(table);
    }
  });

  // Copy buttons
  document.querySelectorAll('.copy-btn').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var text = btn.getAttribute('data-copy-text') || '';
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).catch(function () {});
      }
      var label = btn.querySelector('.copy-label');
      if (label) {
        if (!btn.dataset.copyOrig) {
          btn.dataset.copyOrig = label.textContent;
        }
        clearTimeout(btn._copyTimer);
        label.textContent = 'COPIED';
        btn.classList.add('is-copied');
        btn._copyTimer = setTimeout(function () {
          label.textContent = btn.dataset.copyOrig;
          btn.classList.remove('is-copied');
        }, 1200);
      }
    });
  });

  // Mobile drawer + section accordion
  var navToggle = document.getElementById('nav-toggle');
  var sidebar = document.getElementById('sidebar-nav');
  var backdrop = document.getElementById('sidebar-backdrop');
  var closeBtn = document.getElementById('sidebar-close');

  function setDrawer(open) {
    if (!sidebar || !navToggle || !backdrop) return;
    sidebar.classList.toggle('is-open', open);
    document.body.classList.toggle('nav-drawer-open', open);
    navToggle.setAttribute('aria-expanded', open ? 'true' : 'false');
    backdrop.hidden = !open;
    if (open && closeBtn) {
      closeBtn.focus();
    } else if (!open && sidebar.contains(document.activeElement)) {
      navToggle.focus();
    }
  }

  if (navToggle) navToggle.addEventListener('click', function () { setDrawer(!sidebar.classList.contains('is-open')); });
  if (closeBtn) closeBtn.addEventListener('click', function () { setDrawer(false); });
  if (backdrop) backdrop.addEventListener('click', function () { setDrawer(false); });

  var storageKey = 'diffm-open-sections';
  var saved = {};
  try { saved = JSON.parse(sessionStorage.getItem(storageKey) || '{}'); } catch (e) {}
  document.querySelectorAll('.nav-group').forEach(function (grp) {
    var sec = grp.getAttribute('data-section') || '';
    var toggle = grp.querySelector('.nav-group-toggle');
    if (saved[sec] === true) {
      grp.classList.add('is-open');
      if (toggle) toggle.setAttribute('aria-expanded', 'true');
    }
    if (toggle) {
      toggle.addEventListener('click', function () {
        var open = grp.classList.toggle('is-open');
        toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
        saved[sec] = open;
        try { sessionStorage.setItem(storageKey, JSON.stringify(saved)); } catch (e) {}
      });
    }
  });

  // Client-side search
  var modal = document.getElementById('search-modal');
  var searchInput = document.getElementById('search-input');
  var resultsEl = document.getElementById('search-results');
  var openBtn = document.getElementById('search-open');
  var closeSearchBtn = document.getElementById('search-close');
  var searchBackdrop = document.getElementById('search-backdrop');
  var activeIdx = -1;

  function escapeHTML(s) {
    return s.replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function highlight(text, q) {
    if (!q) return escapeHTML(text);
    var idx = text.toLowerCase().indexOf(q);
    if (idx < 0) return escapeHTML(text);
    return escapeHTML(text.slice(0, idx)) + '<mark>' + escapeHTML(text.slice(idx, idx + q.length)) + '</mark>' + escapeHTML(text.slice(idx + q.length));
  }

  function runSearch(raw) {
    var q = raw.trim().toLowerCase();
    var index = window.__DIFFM_SEARCH_INDEX__ || [];
    if (!q) {
      var defaults = index.slice(0, 8);
      resultsEl.innerHTML = defaults.map(function (entry, i) {
        return '<a id="search-opt-' + i + '" role="option" aria-selected="' + (i === 0 ? 'true' : 'false') + '" class="search-item' + (i === 0 ? ' is-selected' : '') + '" href="' + relRoot + entry.href + '">' +
          '<span class="search-item-section">' + escapeHTML(entry.section) + '</span>' +
          '<span class="search-item-title">' + escapeHTML(entry.title) + '</span>' +
          (entry.description ? '<span class="search-item-snippet">' + escapeHTML(entry.description) + '</span>' : '') +
          '</a>';
      }).join('');
      activeIdx = defaults.length ? 0 : -1;
      if (defaults.length) {
        searchInput.setAttribute('aria-activedescendant', 'search-opt-0');
      } else {
        searchInput.removeAttribute('aria-activedescendant');
      }
      return;
    }

    var hits = [];
    index.forEach(function (entry) {
      var tIdx = entry.title.toLowerCase().indexOf(q);
      if (tIdx >= 0) {
        hits.push({ score: 100 - tIdx, section: entry.section, title: entry.title, snippet: entry.description || '', href: entry.href });
      }
      (entry.headings || []).forEach(function (h) {
        var hIdx = h.title.toLowerCase().indexOf(q);
        if (hIdx >= 0) {
          hits.push({ score: 70 - hIdx, section: entry.title, title: h.title, snippet: entry.section, href: entry.href + '#' + h.id });
        }
      });
      var body = entry.text || '';
      var bIdx = body.toLowerCase().indexOf(q);
      if (bIdx >= 0 && tIdx < 0) {
        var start = Math.max(0, bIdx - 40);
        var end = Math.min(body.length, bIdx + q.length + 70);
        var snip = (start > 0 ? '...' : '') + body.slice(start, end) + (end < body.length ? '...' : '');
        hits.push({ score: 30, section: entry.section, title: entry.title, snippet: snip, href: entry.href });
      }
    });

    hits.sort(function (a, b) { return b.score - a.score; });
    var top = hits.slice(0, 12);
    if (!top.length) {
      resultsEl.innerHTML = '<div class="search-empty">No matching sections for "' + escapeHTML(raw.trim()) + '".</div>';
      activeIdx = -1;
      searchInput.removeAttribute('aria-activedescendant');
      return;
    }
    resultsEl.innerHTML = top.map(function (h, i) {
      return '<a id="search-opt-' + i + '" role="option" aria-selected="' + (i === 0 ? 'true' : 'false') + '" class="search-item' + (i === 0 ? ' is-selected' : '') + '" href="' + relRoot + h.href + '">' +
        '<span class="search-item-section">' + escapeHTML(h.section) + '</span>' +
        '<span class="search-item-title">' + highlight(h.title, q) + '</span>' +
        (h.snippet ? '<span class="search-item-snippet">' + highlight(h.snippet, q) + '</span>' : '') +
        '</a>';
    }).join('');
    activeIdx = 0;
    searchInput.setAttribute('aria-activedescendant', 'search-opt-0');
  }

  var lastFocusedEl = null;

  function openSearch() {
    if (!modal) return;
    lastFocusedEl = document.activeElement;
    setDrawer(false);
    modal.hidden = false;
    document.body.classList.add('search-open');
    searchInput.setAttribute('aria-expanded', 'true');
    searchInput.value = '';
    runSearch('');
    searchInput.focus();
  }

  function closeSearch() {
    if (!modal) return;
    modal.hidden = true;
    document.body.classList.remove('search-open');
    searchInput.setAttribute('aria-expanded', 'false');
    if (lastFocusedEl && typeof lastFocusedEl.focus === 'function') {
      lastFocusedEl.focus();
    } else if (openBtn) {
      openBtn.focus();
    }
    lastFocusedEl = null;
  }

  if (openBtn) openBtn.addEventListener('click', openSearch);
  if (closeSearchBtn) closeSearchBtn.addEventListener('click', closeSearch);
  if (searchBackdrop) searchBackdrop.addEventListener('click', closeSearch);
  if (searchInput) {
    searchInput.addEventListener('input', function () { runSearch(searchInput.value); });
    searchInput.addEventListener('keydown', function (e) {
      var items = resultsEl.querySelectorAll('.search-item');
      if (!items.length) return;
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        activeIdx = (activeIdx + 1) % items.length;
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        activeIdx = (activeIdx - 1 + items.length) % items.length;
      } else if (e.key === 'Enter' && activeIdx >= 0 && items[activeIdx]) {
        e.preventDefault();
        window.location.href = items[activeIdx].getAttribute('href');
        return;
      } else {
        return;
      }
      items.forEach(function (el, idx) {
        var sel = idx === activeIdx;
        el.classList.toggle('is-selected', sel);
        el.setAttribute('aria-selected', sel ? 'true' : 'false');
      });
      if (activeIdx >= 0 && items[activeIdx]) {
        searchInput.setAttribute('aria-activedescendant', items[activeIdx].id);
        items[activeIdx].scrollIntoView({ block: 'nearest' });
      }
    });
  }

  if (modal) {
    modal.addEventListener('keydown', function (e) {
      if (e.key !== 'Tab' || modal.hidden) return;
      var focusables = Array.prototype.slice.call(modal.querySelectorAll('input, button, a[href]')).filter(function (el) {
        return !el.disabled && el.offsetParent !== null;
      });
      if (!focusables.length) return;
      var first = focusables[0];
      var last = focusables[focusables.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    });
  }

  document.addEventListener('keydown', function (e) {
    var tag = (e.target && e.target.tagName) || '';
    var typing = tag === 'INPUT' || tag === 'TEXTAREA' || (e.target && e.target.isContentEditable);
    if ((e.key === '/' && !typing && !e.metaKey && !e.ctrlKey) || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k')) {
      e.preventDefault();
      openSearch();
    } else if (e.key === 'Escape') {
      if (modal && !modal.hidden) closeSearch();
      else setDrawer(false);
    }
  });

  // Load Mermaid only when diagrams are present
  if (document.querySelector('.mermaid')) {
    import('https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs')
      .then(function (mod) {
        var mermaid = mod.default;
        mermaid.initialize({
          startOnLoad: false,
          theme: 'base',
          themeVariables: {
            darkMode: true,
            background: '#000000',
            primaryColor: '#0A0A0A',
            primaryBorderColor: '#F05032',
            primaryTextColor: '#EDEDED',
            secondaryColor: '#0A0A0A',
            secondaryBorderColor: '#333333',
            secondaryTextColor: '#EDEDED',
            tertiaryColor: '#0A0A0A',
            tertiaryBorderColor: '#333333',
            lineColor: '#F05032',
            edgeLabelBackground: '#000000',
            textColor: '#EDEDED',
            fontFamily: '"JetBrains Mono", "SF Mono", ui-monospace, Menlo, Consolas, monospace',
            fontSize: '13px'
          }
        });
        return mermaid.run({ querySelector: '.mermaid' });
      })
      .catch(function () {});
  }
})();
