(function () {
  var cmdText = document.getElementById('install-cmd-text');
  var copyBtn = document.getElementById('install-copy-btn');
  var copyStatus = document.getElementById('install-copy-status');
  var tabPanel = document.querySelector('.install-box[role="tabpanel"]');
  var installTabs = Array.prototype.slice.call(document.querySelectorAll('.install-tab'));

  function selectInstallTab(tab, focusTab) {
    var cmd = tab.getAttribute('data-install-cmd') || '';
    installTabs.forEach(function (t) {
      var active = t === tab;
      t.classList.toggle('is-active', active);
      t.setAttribute('aria-selected', active ? 'true' : 'false');
      t.setAttribute('tabindex', active ? '0' : '-1');
    });
    if (tabPanel && tab.id) {
      tabPanel.setAttribute('aria-labelledby', tab.id);
    }
    if (cmdText) cmdText.textContent = cmd;
    if (copyBtn) copyBtn.setAttribute('data-copy-text', cmd);
    if (focusTab) tab.focus();
  }

  installTabs.forEach(function (tab, idx) {
    tab.addEventListener('click', function () {
      selectInstallTab(tab, false);
    });
    tab.addEventListener('keydown', function (e) {
      if (e.key === 'ArrowRight') {
        e.preventDefault();
        selectInstallTab(installTabs[(idx + 1) % installTabs.length], true);
      } else if (e.key === 'ArrowLeft') {
        e.preventDefault();
        selectInstallTab(installTabs[(idx - 1 + installTabs.length) % installTabs.length], true);
      } else if (e.key === 'Home') {
        e.preventDefault();
        selectInstallTab(installTabs[0], true);
      } else if (e.key === 'End') {
        e.preventDefault();
        selectInstallTab(installTabs[installTabs.length - 1], true);
      }
    });
  });

  document.querySelectorAll('.install-copy-btn').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var text = btn.getAttribute('data-copy-text') || '';
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).catch(function () {});
      }
      clearTimeout(btn._copyTimer);
      btn.classList.add('is-copied');
      if (copyStatus) {
        copyStatus.textContent = 'Install command copied to clipboard';
      }
      btn._copyTimer = setTimeout(function () {
        btn.classList.remove('is-copied');
        if (copyStatus) copyStatus.textContent = '';
      }, 1200);
    });
  });
})();
