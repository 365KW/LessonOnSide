import LOS_I18N from '../../locales/i18n';

(function () {
  const params = new URLSearchParams(window.location.search);
  const server = params.get('server') || '';
  const computerName = params.get('computerName') || '';
  const fingerprint = params.get('fingerprint') || '';
  const I18N = LOS_I18N;
  const I18N_EN = (I18N.messages && I18N.messages.en) || {};
  const I18N_REVERSE = {};
  Object.keys(I18N_EN).forEach((key) => {
    if (I18N_EN[key]) I18N_REVERSE[I18N_EN[key]] = key;
  });

  function currentLang() {
    try { return params.get('lang') || window.localStorage.getItem('los-lang') || I18N.default || 'zh-CN'; } catch (_) { return params.get('lang') || I18N.default || 'zh-CN'; }
  }

  function tr(text) {
    if (currentLang() === 'en') return text;
    const dict = (I18N.messages && I18N.messages[currentLang()]) || I18N_EN;
    if (dict[text]) return dict[text];
    if (I18N_EN[text]) return I18N_EN[text];
    const reverse = I18N_REVERSE[text];
    if (reverse) {
      const hit = (I18N.messages && I18N.messages[currentLang()] && I18N.messages[currentLang()][reverse]) || I18N_EN[reverse];
      if (hit) return hit;
    }
    return text;
  }

  function applyTranslations() {
    document.documentElement.lang = currentLang();
    document.title = tr('Software information');
    document.querySelectorAll('[data-i18n]').forEach((el) => {
      const key = el.getAttribute('data-i18n');
      if (key) el.textContent = tr(key);
    });
  }

  function set(id, value) {
    const el = document.getElementById(id);
    if (el) el.textContent = value || '—';
  }

  async function render() {
    applyTranslations();
    let version = '0.1.0';
    try {
      const tauri = window.__TAURI__;
      if (tauri && tauri.app && typeof tauri.app.getVersion === 'function') {
        version = String(await tauri.app.getVersion());
      }
    } catch (_) {}
    set('software-version', version);
    set('software-server', server ? server.replace(/^https?:\/\//, '') : '');
    set('software-computer', computerName);
    set('software-fingerprint', fingerprint);
    let build = '';
    try {
      const res = await fetch(server + '/api/health', { cache: 'no-store' });
      const data = await res.json();
      build = data.version || '';
    } catch (_) {}
    set('software-build', build);
  }

  render();
})();
