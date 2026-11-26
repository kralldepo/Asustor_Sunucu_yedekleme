'use strict';
(function () {
  // ---------------------------------------------------------------------------
  // Basics
  // ---------------------------------------------------------------------------
  const $ = (s, r = document) => r.querySelector(s);
  const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));
  const app = $('#app');
  const modalRoot = $('#modal-root');
  const toastRoot = $('#toasts');
  const S = { status: null, page: '', timer: null, gen: 0, now: null, nowAt: 0, defaults: null, dash: null };

  function esc(v) {
    return String(v === undefined || v === null ? '' : v).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  const ICONS = {
    grid: '<rect x="3" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="3" width="7.5" height="7.5" rx="1.6"/><rect x="3" y="13.5" width="7.5" height="7.5" rx="1.6"/><rect x="13.5" y="13.5" width="7.5" height="7.5" rx="1.6"/>',
    terminal: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M7.5 9.5l3 2.5-3 2.5M13 15h4"/>',
    server: '<rect x="3" y="3.5" width="18" height="7" rx="1.8"/><rect x="3" y="13.5" width="18" height="7" rx="1.8"/><path d="M7 7h.01M7 17h.01M11 7h6M11 17h6"/>',
    history: '<path d="M3.5 12a8.5 8.5 0 1 0 2.6-6.1"/><path d="M3.5 4.5v4h4"/><path d="M12 7.5V12l3 2"/>',
    sliders: '<path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/>',
    play: '<path d="M8 5.5v13l10-6.5z" fill="currentColor"/>',
    stop: '<rect x="6.5" y="6.5" width="11" height="11" rx="1.5" fill="currentColor"/>',
    edit: '<path d="M4 20h4L19.5 8.5a2.1 2.1 0 0 0-3-3L5 17v3z"/><path d="M14.5 7.5l2 2"/>',
    copy: '<rect x="8.5" y="8.5" width="12" height="12" rx="2"/><path d="M15.5 8.5V5.5a2 2 0 0 0-2-2h-8a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h3"/>',
    trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    refresh: '<path d="M20 11.5a8 8 0 0 0-14.6-4.4M4.5 3.5v4h4"/><path d="M4 12.5a8 8 0 0 0 14.6 4.4M19.5 20.5v-4h-4"/>',
    folder: '<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H9l2 2.2h7.5A2.5 2.5 0 0 1 21 9.7v7.8a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.5z"/>',
    key: '<circle cx="8" cy="15" r="4"/><path d="M11 12l8.5-8.5M16.5 6.5l3 3M14.5 8.5l2 2"/>',
    file: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5M9 13h6M9 17h4"/>',
    download: '<path d="M12 4v11M7.5 10.5L12 15l4.5-4.5M5 20h14"/>',
    logout: '<path d="M14 4h4.5A1.5 1.5 0 0 1 20 5.5v13a1.5 1.5 0 0 1-1.5 1.5H14M10 16.5L5.5 12 10 7.5M5.5 12H15"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    x: '<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>',
    alert: '<path d="M12 4l9 16H3z"/><path d="M12 10v4.5M12 17.2h.01"/>',
    info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5M12 7.8h.01"/>',
    drive: '<rect x="3" y="13" width="18" height="7" rx="2"/><path d="M5 13l2.5-8h9L19 13M7 16.5h.01M11 16.5h6"/>',
    bell: '<path d="M6 9a6 6 0 0 1 12 0c0 6.5 2.5 8 2.5 8h-17S6 15.5 6 9"/><path d="M10 20.5a2 2 0 0 0 4 0"/>',
    shield: '<path d="M12 3l8 3v6c0 5-3.4 8.2-8 9-4.6-.8-8-4-8-9V6z"/><path d="M9 12l2 2 4-4"/>',
    up: '<path d="M12 19V5M6 11l6-6 6 6"/>',
    chev: '<path d="M9 6l6 6-6 6"/>',
    mail: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3.5 6.5l8.5 6.5 8.5-6.5"/>',
    send: '<path d="M21 3L10 14M21 3l-7 18-4-7-7-4z"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    search: '<circle cx="11" cy="11" r="7"/><path d="M20 20l-4-4"/>',
    globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.6 3.8 9s-1.3 6.4-3.8 9M12 3c-2.5 2.6-3.8 5.6-3.8 9s1.3 6.4 3.8 9"/>',
  };
  function icon(n, cls) {
    return '<svg class="ic' + (cls ? ' ' + cls : '') + '" viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">' + (ICONS[n] || '') + '</svg>';
  }

  async function api(method, url, body) {
    const opt = { method, headers: { 'X-Requested-With': 'remoterunner' }, credentials: 'same-origin' };
    if (body !== undefined) {
      opt.headers['Content-Type'] = 'application/json';
      opt.body = JSON.stringify(body);
    }
    let r;
    try {
      r = await fetch(url, opt);
    } catch (e) {
      throw new Error('Uygulamaya ulaşılamadı. Ağ bağlantısını kontrol edin.');
    }
    let data = null;
    if ((r.headers.get('Content-Type') || '').includes('application/json')) {
      try { data = await r.json(); } catch (e) { data = null; }
    }
    if (r.status === 401 && url !== '/api/login' && url !== '/api/status') {
      stopTimer();
      closeAllModals();
      renderLogin('Oturum süresi doldu, lütfen tekrar giriş yapın.');
      throw new Error('Oturum gerekli');
    }
    if (!r.ok) throw new Error((data && data.error) || 'Hata (HTTP ' + r.status + ')');
    return data;
  }

  function toast(msg, kind) {
    kind = kind || 'ok';
    const el = document.createElement('div');
    el.className = 'toast t-' + kind;
    el.innerHTML = icon(kind === 'ok' ? 'check' : kind === 'warn' ? 'alert' : 'x') + '<span>' + esc(msg) + '</span>';
    toastRoot.appendChild(el);
    setTimeout(() => {
      el.classList.add('out');
      setTimeout(() => el.remove(), 300);
    }, kind === 'err' ? 7000 : 3500);
  }

  async function busy(btn, fn) {
    if (btn) { btn.classList.add('busy'); btn.disabled = true; }
    try { return await fn(); } finally { if (btn) { btn.classList.remove('busy'); btn.disabled = false; } }
  }

  async function copyText(t) {
    try {
      await navigator.clipboard.writeText(t);
      toast('Panoya kopyalandı');
    } catch (e) {
      const ta = document.createElement('textarea');
      ta.value = t;
      document.body.appendChild(ta);
      ta.select();
      let ok = false;
      try { ok = document.execCommand('copy'); } catch (e2) { ok = false; }
      ta.remove();
      toast(ok ? 'Panoya kopyalandı' : 'Kopyalanamadı, metni elle seçin', ok ? 'ok' : 'err');
    }
  }

  // Sizes come from data-* attributes and are applied through the CSSOM
  // (the CSP forbids inline style attributes).
  function applyWidths(root) {
    const c = (v) => Math.max(0, Math.min(100, Number(v) || 0)) + '%';
    $$('[data-w]', root).forEach((el) => { el.style.width = c(el.dataset.w); });
    $$('[data-h]', root).forEach((el) => { el.style.height = c(el.dataset.h); });
    $$('[data-b]', root).forEach((el) => { el.style.bottom = c(el.dataset.b); });
  }
  const pct = (a, b) => (b > 0 ? Math.round((a / b) * 1000) / 10 : 0);

  // ---------------------------------------------------------------------------
  // Formatting (server sends times already in the NAS time zone, with offset)
  // ---------------------------------------------------------------------------
  const isoRe = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})/;
  function fmtDT(iso, withSec) {
    const m = isoRe.exec(iso || '');
    if (!m) return '—';
    return m[3] + '.' + m[2] + '.' + m[1] + ' ' + m[4] + ':' + m[5] + (withSec ? ':' + m[6] : '');
  }
  function setNow(iso) {
    if (iso) { S.now = iso; S.nowAt = Date.now(); }
  }
  function nasToday() {
    const m = isoRe.exec(S.now || '');
    if (!m) return null;
    const ms = Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]) + (Date.now() - S.nowAt);
    const d = new Date(ms);
    return Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate());
  }
  function dayLabel(iso) {
    const m = isoRe.exec(iso || '');
    if (!m) return '—';
    const hm = m[4] + ':' + m[5];
    const today = nasToday();
    if (today !== null) {
      const diff = Math.round((Date.UTC(+m[1], +m[2] - 1, +m[3]) - today) / 86400000);
      if (diff === 0) return 'Bugün ' + hm;
      if (diff === 1) return 'Yarın ' + hm;
      if (diff === -1) return 'Dün ' + hm;
    }
    return fmtDT(iso);
  }
  function relTime(iso) {
    const t = Date.parse(iso);
    if (isNaN(t)) return '';
    let d = Math.round((Date.now() - t) / 1000);
    const fut = d < 0;
    d = Math.abs(d);
    if (d < 45) return fut ? 'birazdan' : 'az önce';
    let s;
    if (d < 3600) s = Math.round(d / 60) + ' dk';
    else if (d < 86400) s = Math.round(d / 3600) + ' sa';
    else s = Math.round(d / 86400) + ' gün';
    return fut ? s + ' sonra' : s + ' önce';
  }
  function durSec(a, b) {
    const end = b ? Date.parse(b) : Date.now();
    return Math.max(0, Math.round((end - Date.parse(a)) / 1000));
  }
  function fmtDur(s) {
    if (s < 60) return s + ' sn';
    const m = Math.floor(s / 60);
    const h = Math.floor(m / 60);
    if (h) return h + ' sa ' + (m % 60) + ' dk';
    return m + ' dk ' + (s % 60) + ' sn';
  }
  function fmtBytes(n) {
    n = Number(n) || 0;
    const u = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return n.toLocaleString('tr-TR', { maximumFractionDigits: i && n < 100 ? 1 : 0 }) + ' ' + u[i];
  }

  const ST = {
    success: ['Başarılı', 'ok'], failed: ['Başarısız', 'fail'], timeout: ['Zaman aşımı', 'warn'],
    cancelled: ['Durduruldu', 'muted'], skipped: ['Atlandı', 'muted'], running: ['Çalışıyor', 'run'], queued: ['Sırada', 'muted'],
  };
  function badge(st) {
    const d = ST[st] || [st, 'muted'];
    return '<span class="badge b-' + d[1] + '">' + (st === 'running' ? '<i class="spin"></i>' : '') + esc(d[0]) + '</span>';
  }
  const PHASE = {
    queued: 'Sırada bekliyor', connecting: 'Sunucuya bağlanıyor', running: 'Script çalışıyor', collecting: 'Dosyalar listeleniyor',
    downloading: 'NAS\'a indiriliyor', database: 'Veritabanı yedekleniyor', cleanup: 'Temizleniyor', done: 'Bitti',
  };
  const AUTH = { appkey: 'Uygulama anahtarı', password: 'Parola', key: 'Özel anahtar' };

  // ---------------------------------------------------------------------------
  // Modals
  // ---------------------------------------------------------------------------
  const modals = [];
  function openModal(o) {
    const wrap = document.createElement('div');
    wrap.className = 'modal-wrap';
    wrap.innerHTML = '<div class="modal ' + (o.size || '') + '" role="dialog" aria-modal="true"><div class="modal-h"><h2>' + esc(o.title) +
      '</h2><button class="icon-btn" data-close title="Kapat" type="button">' + icon('x') + '</button></div><div class="modal-b">' + o.body + '</div>' +
      (o.footer ? '<div class="modal-f">' + o.footer + '</div>' : '') + '</div>';
    modalRoot.appendChild(wrap);
    document.body.classList.add('noscroll');
    const m = { el: wrap.querySelector('.modal'), wrap: wrap, sticky: !!o.sticky };
    let closing = false;
    m.close = async function (force) {
      if (closing || !wrap.isConnected) return;
      if (!force && o.beforeClose) {
        closing = true;
        const ok = await o.beforeClose();
        closing = false;
        if (!ok) return;
      }
      wrap.remove();
      const i = modals.indexOf(m);
      if (i >= 0) modals.splice(i, 1);
      if (!modals.length) document.body.classList.remove('noscroll');
      if (o.onClose) o.onClose();
    };
    wrap.addEventListener('mousedown', (e) => { wrap.dataset.down = e.target === wrap ? '1' : ''; });
    wrap.addEventListener('click', (e) => {
      if (e.target === wrap && wrap.dataset.down === '1' && !m.sticky) m.close();
      if (e.target.closest('[data-close]')) m.close();
    });
    modals.push(m);
    const first = m.el.querySelector('[autofocus]');
    if (first) setTimeout(() => first.focus(), 30);
    return m;
  }
  function closeAllModals() {
    modals.slice().forEach((m) => m.close(true));
  }
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && modals.length) {
      const top = modals[modals.length - 1];
      if (!top.sticky) top.close();
    }
  });
  function confirmBox(html, opts) {
    opts = opts || {};
    return new Promise((resolve) => {
      let done = false;
      const m = openModal({
        title: opts.title || 'Onay', size: 'sm', body: '<p class="confirm-text">' + html + '</p>',
        footer: '<button class="btn" data-close type="button">Vazgeç</button><button class="btn ' + (opts.danger ? 'btn-danger' : 'btn-primary') + '" data-ok type="button">' + esc(opts.ok || 'Evet') + '</button>',
        onClose: () => { if (!done) resolve(false); },
      });
      m.el.querySelector('[data-ok]').addEventListener('click', () => { done = true; resolve(true); m.close(true); });
      setTimeout(() => m.el.querySelector('[data-ok]').focus(), 30);
    });
  }

  // ---------------------------------------------------------------------------
  // Auth screens
  // ---------------------------------------------------------------------------
  function authCard(inner) {
    closeAllModals();
    app.innerHTML = '<div class="auth"><div class="auth-card"><div class="auth-brand"><img src="/ui/icon.png" alt=""><div><h1>Remote Runner</h1><p>' +
      esc((S.status && S.status.hostname) || 'ASUSTOR NAS') + '</p></div></div>' + inner + '</div></div>';
  }
  function renderSetup() {
    authCard('<h2>İlk kurulum</h2><p class="muted">Bu uygulama için bir yönetici parolası belirleyin. ADM parolanızdan bağımsızdır ve en az 8 karakter olmalıdır.</p>' +
      '<form id="authf"><label class="field"><span>Parola</span><input type="password" name="p1" autocomplete="new-password" required minlength="8" autofocus></label>' +
      '<label class="field"><span>Parola (tekrar)</span><input type="password" name="p2" autocomplete="new-password" required minlength="8"></label>' +
      '<div class="form-err" hidden></div><button class="btn btn-primary btn-block" type="submit">Parolayı kaydet ve başla</button></form>');
    const f = $('#authf');
    f.elements.p1.focus();
    f.addEventListener('submit', async (e) => {
      e.preventDefault();
      const err = $('.form-err', f);
      err.hidden = true;
      if (f.elements.p1.value !== f.elements.p2.value) {
        err.textContent = 'Parolalar aynı değil';
        err.hidden = false;
        return;
      }
      try {
        await busy(f.querySelector('button'), () => api('POST', '/api/setup', { password: f.elements.p1.value }));
        S.status = await api('GET', '/api/status');
        startApp();
      } catch (ex) {
        err.textContent = ex.message;
        err.hidden = false;
      }
    });
  }
  function renderLogin(msg) {
    stopTimer();
    authCard('<h2>Giriş</h2>' + (msg ? '<div class="note warn">' + icon('alert') + '<div>' + esc(msg) + '</div></div>' : '') +
      '<form id="authf"><label class="field"><span>Parola</span><input type="password" name="p" autocomplete="current-password" required autofocus></label>' +
      '<div class="form-err" hidden></div><button class="btn btn-primary btn-block" type="submit">Giriş yap</button></form>');
    const f = $('#authf');
    f.elements.p.focus();
    f.addEventListener('submit', async (e) => {
      e.preventDefault();
      const err = $('.form-err', f);
      err.hidden = true;
      try {
        await busy(f.querySelector('button'), () => api('POST', '/api/login', { password: f.elements.p.value }));
        S.status = await api('GET', '/api/status');
        startApp();
      } catch (ex) {
        err.textContent = ex.message;
        err.hidden = false;
        f.elements.p.select();
      }
    });
  }

  // ---------------------------------------------------------------------------
  // Shell & routing
  // ---------------------------------------------------------------------------
  const NAV = [['panel', 'Panel', 'grid'], ['gorevler', 'Görevler', 'terminal'], ['sunucular', 'Sunucular', 'server'], ['hostingler', 'Hostingler', 'globe'], ['gecmis', 'Geçmiş', 'history'], ['ayarlar', 'Ayarlar', 'sliders']];
  const TITLES = { panel: 'Panel', gorevler: 'Görevler', sunucular: 'Sunucular', hostingler: 'Hostingler', gecmis: 'Çalıştırma geçmişi', ayarlar: 'Ayarlar' };
  let routerBound = false;

  function startApp() {
    setNow(S.status && S.status.now);
    app.innerHTML = '<div class="layout"><aside class="side"><div class="brand"><img src="/ui/icon.png" alt=""><div><b>Remote Runner</b><small>' + esc(S.status.hostname || '') +
      '</small></div></div><nav class="nav">' + NAV.map((n) => '<a href="#/' + n[0] + '" data-nav="' + n[0] + '">' + icon(n[2]) + '<span>' + n[1] + '</span></a>').join('') +
      '</nav><div class="side-foot"><span>v' + esc(S.status.version) + '</span><button class="link" id="logout" type="button">' + icon('logout') + 'Çıkış</button></div></aside>' +
      '<main class="main"><header class="top"><h1 id="ptitle"></h1><div class="top-actions" id="pactions"></div></header><div id="page" class="page"></div></main></div>';
    $('#logout').addEventListener('click', async () => {
      try { await api('POST', '/api/logout'); } catch (e) { /* ignore */ }
      renderLogin();
    });
    if (!routerBound) {
      window.addEventListener('hashchange', route);
      routerBound = true;
    }
    route();
  }

  const ROUTES = {};
  function route() {
    const page = $('#page');
    if (!page) return;
    const parts = location.hash.replace(/^#\/?/, '').split('?');
    let key = parts[0];
    if (!ROUTES[key]) key = 'panel';
    S.page = key;
    const gen = ++S.gen;
    stopTimer();
    $$('[data-nav]').forEach((a) => a.classList.toggle('active', a.dataset.nav === key));
    $('#ptitle').textContent = TITLES[key];
    const actions = $('#pactions');
    actions.innerHTML = '';
    actions.onclick = null;
    page.onclick = null;
    page.onchange = null;
    page.oninput = null;
    page.innerHTML = '<div class="loading">Yükleniyor…</div>';
    document.title = TITLES[key] + ' · Remote Runner';
    ROUTES[key](page, new URLSearchParams(parts[1] || ''), gen).catch((e) => {
      if (alive(gen)) page.innerHTML = '<div class="card err-card">' + icon('alert') + '<span>' + esc(e.message) + '</span></div>';
    });
  }
  function alive(gen) { return gen === S.gen && !!$('#page'); }
  function stopTimer() { clearTimeout(S.timer); S.timer = null; }
  function every(fn, msFn, gen) {
    stopTimer();
    const tick = async () => {
      if (!alive(gen)) return;
      if (!document.hidden && !modals.length) {
        try { await fn(); } catch (e) { /* shown elsewhere */ }
      }
      if (alive(gen)) S.timer = setTimeout(tick, msFn());
    };
    S.timer = setTimeout(tick, msFn());
  }

  async function getDefaults() {
    if (!S.defaults) S.defaults = await api('GET', '/api/defaults');
    return S.defaults;
  }

  // ---------------------------------------------------------------------------
  // Dashboard
  // ---------------------------------------------------------------------------
  ROUTES.panel = async function (page, q, gen) {
    $('#pactions').innerHTML = '<button class="btn" data-act="refresh" type="button">' + icon('refresh') + 'Yenile</button><a class="btn btn-primary" href="#/gorevler?yeni=1">' + icon('plus') + 'Yeni görev</a>';
    const load = async () => {
      const d = await api('GET', '/api/dashboard');
      if (!alive(gen)) return;
      S.dash = d;
      setNow(d.now);
      renderDashboard(page, d);
    };
    $('#pactions').onclick = (e) => { if (e.target.closest('[data-act=refresh]')) load().catch((ex) => toast(ex.message, 'err')); };
    page.onclick = async (e) => {
      if (await handleCommonActions(e, load)) return;
      if (e.target.closest('[data-act=vtable]') && S.dash) {
        S.vTable = !S.vTable;
        renderDashboard(page, S.dash);
      }
    };
    initTip();
    await load();
    every(load, () => (S.dash && S.dash.active.length ? 2000 : 10000), gen);
  };

  function renderDashboard(page, d) {
    hideTip();
    const days = d.days || [];
    let html = heroHTML(d) + kpisHTML(d, days);
    if (d.active.length) {
      html += '<div class="card"><div class="card-h"><h3>' + icon('play') + 'Çalışan görevler</h3></div><div class="runs-live">' + d.active.map(liveRunHTML).join('') + '</div></div>';
    }
    html += jobsOverviewHTML(d, days) + '<div class="ov-row">' + volumeCardHTML(days);

    html += '<div class="card"><div class="card-h"><h3>Son çalıştırmalar</h3><a href="#/gecmis" class="btn btn-sm">Geçmiş</a></div>';
    if (!d.recent.length) {
      html += '<p class="muted">Henüz çalıştırma yok.</p>';
    } else {
      html += '<div class="list">' + d.recent.slice(0, 6).map((r) => '<div class="li click" data-act="detail" data-id="' + esc(r.id) + '"><div class="grow"><div class="li-title">' + esc(r.jobName) +
        '</div><div class="li-meta">' + dayLabel(r.start) + (r.end ? ' · ' + fmtDur(durSec(r.start, r.end)) : '') + (r.bytes ? ' · ' + fmtBytes(r.bytes) : '') + '</div></div>' + badge(r.status) + '</div>').join('') + '</div>';
    }
    html += '</div>';

    html += '<div class="card"><div class="card-h"><h3>Sunucular</h3><a href="#/sunucular" class="btn btn-sm">Yönet</a></div>';
    if (!d.servers.length) {
      html += '<p class="muted">Henüz sunucu eklenmedi.</p>';
    } else {
      html += '<div class="list">' + d.servers.map((s) => '<div class="li"><span class="dot ' + esc(s.health.state) + '"></span><div class="grow"><div class="li-title">' + esc(s.name) +
        '</div><div class="li-meta" title="' + esc(healthText(s.health)) + '">' + esc(healthText(s.health)) + '</div></div><button class="icon-btn" title="Şimdi kontrol et" data-act="check" data-id="' + esc(s.id) + '" type="button">' + icon('refresh') + '</button></div>').join('') + '</div>';
    }
    html += '</div></div>';
    page.innerHTML = html;
    applyWidths(page);
  }

  // Overall state: what needs attention now, and what runs next.
  function heroHTML(d) {
    const failing = d.jobs.filter((j) => !j.runningId && j.lastRun && (j.lastRun.status === 'failed' || j.lastRun.status === 'timeout'));
    const down = d.servers.filter((s) => s.health && s.health.state === 'down');
    const low = (d.volumes || []).filter((v) => v.total > 0 && v.free / v.total < 0.1);
    const issues = [];
    if (failing.length) {
      issues.push('<li><a href="#/gecmis?durum=failed">' + (failing.length === 1 ? '<b>' + esc(failing[0].name) + '</b> görevinin son çalıştırması başarısız'
        : '<b>' + failing.length + ' görevin</b> son çalıştırması başarısız') + '</a></li>');
    }
    if (down.length) {
      issues.push('<li><a href="#/sunucular">' + (down.length === 1 ? '<b>' + esc(down[0].name) + '</b> sunucusuna ulaşılamıyor'
        : '<b>' + down.length + ' sunucuya</b> ulaşılamıyor') + '</a></li>');
    }
    low.forEach((v) => issues.push('<li class="w">NAS\'ta yer azaldı: <b>' + esc(v.path) + '</b> içinde %' + Math.round((v.free / v.total) * 100) + ' boş</li>'));

    let state;
    let title;
    let body;
    if (!d.jobs.length) {
      state = 'idle';
      title = 'Kuruluma hazır';
      body = '<p>' + (d.servers.length ? 'Sunucuda script çalıştırıp dosyaları NAS\'a indiren ilk görevi oluşturun.' : 'Başlamak için görevlerin çalışacağı bir sunucu ekleyin.') + '</p>';
    } else if (issues.length) {
      state = failing.length || down.length ? 'fail' : 'warn';
      title = 'Dikkat gerekiyor';
      body = '<ul class="ov-issues">' + issues.join('') + '</ul>';
    } else if (!d.jobs.some((j) => j.lastRun)) {
      state = 'idle';
      title = 'Görevler hazır';
      body = '<p>Henüz çalıştırma yok. Görevler zamanı gelince çalışır; denemek için ▶ ile hemen başlatabilirsiniz.</p>';
    } else {
      state = 'ok';
      title = 'Her şey yolunda';
      body = '<p>Görevlerin son çalıştırmaları başarılı' + (d.servers.length ? ', tüm sunuculara erişilebiliyor.' : '.') + '</p>';
    }
    if (d.active.length) body += '<p class="ov-running"><i class="spin"></i>Şu an ' + d.active.length + ' görev çalışıyor</p>';
    const ic = state === 'ok' ? 'check' : state === 'idle' ? 'info' : 'alert';

    const next = d.jobs.filter((j) => j.enabled && j.nextRun).sort((a, b) => Date.parse(a.nextRun) - Date.parse(b.nextRun))[0];
    const nextHTML = '<div class="ov-next"><span class="ov-k">' + icon('clock') + 'Sıradaki çalıştırma</span>' +
      (next ? '<b title="' + esc(next.name) + '">' + esc(next.name) + '</b><span class="muted">' + esc(dayLabel(next.nextRun)) + ' · ' + esc(relTime(next.nextRun)) + '</span>'
        : '<span class="muted">Zamanlanmış görev yok</span>') + '</div>';

    let action = '';
    if (!d.servers.length) action = '<a class="btn btn-primary" href="#/sunucular?yeni=1">' + icon('plus') + 'Sunucu ekle</a>';
    else if (!d.jobs.length) action = '<a class="btn btn-primary" href="#/gorevler?yeni=1">' + icon('plus') + 'Görev oluştur</a>';

    return '<section class="ov-hero ov-' + state + '"><div class="ov-state"><span class="ov-badge">' + icon(ic) + '</span><div class="grow"><h2>' + esc(title) + '</h2>' + body +
      (action ? '<div class="ov-cta">' + action + '</div>' : '') + '</div></div>' + nextHTML + '</section>';
  }

  function kpisHTML(d, days) {
    const last7 = days.slice(-7);
    const sum = (k) => last7.reduce((a, x) => a + (x[k] || 0), 0);
    const ok = sum('ok');
    const fail = sum('fail');
    const bytes = sum('bytes');
    const files = sum('files');
    // floor: 199 of 200 must not read as 100%
    const rate = ok + fail ? Math.floor((ok / (ok + fail)) * 100) : null;
    let html = '<div class="kpis">';
    html += kpi('check', 'Başarı oranı', rate === null ? '—' : '%' + rate,
      rate === null ? 'Son 7 günde çalıştırma yok' : ok + ' başarılı · ' + fail + ' başarısız · son 7 gün');
    html += kpi('download', 'İndirilen veri', bytes ? fmtBytes(bytes) : '0 B',
      'son 7 gün · ' + files.toLocaleString('tr-TR') + ' dosya');

    const sv = d.servers;
    const up = sv.filter((s) => s.health && s.health.state === 'ok');
    const downN = sv.filter((s) => s.health && s.health.state === 'down').length;
    const lat = up.length ? Math.round(up.reduce((a, s) => a + (s.health.latencyMs || 0), 0) / up.length) : 0;
    html += kpi('server', 'Sunucular', sv.length ? up.length + '<small>/ ' + sv.length + '</small>' : '—',
      !sv.length ? 'Henüz sunucu yok' : downN ? '<span class="dot down"></span>' + downN + ' sunucuya ulaşılamıyor'
        : up.length === sv.length ? '<span class="dot ok"></span>Hepsi erişilebilir · ort. ' + lat + ' ms' : 'Kontrol ediliyor…', true);

    const v = (d.volumes || [])[0];
    if (v && v.total > 0) {
      const used = pct(v.total - v.free, v.total);
      const freeR = v.free / v.total;
      html += kpi('drive', 'NAS boş alan', fmtBytes(v.free),
        '%' + Math.round(used) + ' dolu · toplam ' + fmtBytes(v.total) + '</div><div class="kpi-s" title="' + esc(v.path) + '">' + esc(v.path), true,
        '<div class="bar' + (freeR < 0.1 ? ' fail' : freeR < 0.2 ? ' warn' : '') + '" role="img" aria-label="Doluluk %' + Math.round(used) + '"><i data-w="' + used + '"></i></div>');
    } else {
      html += kpi('drive', 'NAS boş alan', '—', 'Hedef klasör bilgisi yok');
    }
    return html + '</div>';
  }
  function kpi(ic, label, value, sub, subIsHTML, extra) {
    return '<div class="kpi"><div class="kpi-l">' + icon(ic) + esc(label) + '</div><div class="kpi-v">' + value + '</div>' + (extra || '') +
      '<div class="kpi-s">' + (subIsHTML ? sub : esc(sub)) + '</div></div>';
  }

  const MONTHS = ['Oca', 'Şub', 'Mar', 'Nis', 'May', 'Haz', 'Tem', 'Ağu', 'Eyl', 'Eki', 'Kas', 'Ara'];
  function dayParts(date) {
    const p = String(date).split('-').map(Number);
    return { y: p[0], m: p[1], d: p[2], wd: new Date(Date.UTC(p[0], p[1] - 1, p[2])).getUTCDay() };
  }
  function dayText(date) {
    const p = dayParts(date);
    return p.d + ' ' + MONTHS[p.m - 1] + ' ' + DAY_NAMES[p.wd];
  }
  function runsText(x) {
    const parts = [];
    if (x.ok) parts.push(x.ok + ' başarılı');
    if (x.fail) parts.push(x.fail + ' başarısız');
    if (x.other) parts.push(x.other + ' durdurulan/atlanan');
    return parts.length ? parts.join(', ') : 'çalıştırma yok';
  }

  // Jobs with a 14-day outcome strip: one cell per day, worst outcome wins.
  function jobsOverviewHTML(d, days) {
    let html = '<div class="card card-flush"><div class="card-h"><h3>Görevler</h3><a href="#/gorevler" class="btn btn-sm">Tümü</a></div>';
    if (!d.jobs.length) {
      return html + (d.servers.length
        ? emptyHTML('terminal', 'Henüz görev yok', 'Sunucuda script çalıştırıp dosyaları NAS\'a indiren ilk görevi oluşturun.', '<a class="btn btn-primary" href="#/gorevler?yeni=1">' + icon('plus') + 'Görev oluştur</a>')
        : emptyHTML('server', 'Önce bir sunucu ekleyin', 'Görevler SSH ile bağlanılan sunucularda çalışır.', '<a class="btn btn-primary" href="#/sunucular?yeni=1">' + icon('plus') + 'Sunucu ekle</a>')) + '</div>';
    }
    const jobs = d.jobs.slice().sort((a, b) => (b.enabled ? 1 : 0) - (a.enabled ? 1 : 0));
    const shown = jobs.slice(0, 12);
    html += '<div class="jobs-ov"><div class="jr jr-head"><span>Görev</span><span>Son 14 gün</span><span>Son durum</span><span>Sonraki</span><span></span></div>';
    html += shown.map((j) => '<div class="jr' + (j.enabled ? '' : ' off') + (j.runningId ? ' is-running' : '') + '">' +
      '<div class="jr-name"><span class="cell-main" title="' + esc(j.name) + '">' + esc(j.name) + '</span><span class="cell-sub">' + esc(j.serverName || '?') + ' · ' +
      esc(j.scheduleText.join(', ') || 'Sadece elle') + '</span></div>' +
      '<div class="jr-strip">' + stripHTML(j, (d.jobDays || {})[j.id], days) + '</div>' +
      '<div class="jr-last">' + lastRunCell(j) + '</div><div class="jr-next">' + nextRunCell(j) + '</div>' +
      '<div class="jr-act"><button class="icon-btn play" title="Şimdi çalıştır" data-act="run" data-id="' + esc(j.id) + '" type="button"' + (j.runningId ? ' disabled' : '') + '>' + icon('play') + '</button></div></div>').join('');
    html += '</div>';
    if (jobs.length > shown.length) html += '<div class="ov-more"><a href="#/gorevler">' + (jobs.length - shown.length) + ' görev daha · Tümünü göster</a></div>';
    html += '<div class="strip-legend"><span><i class="c-ok"></i>Başarılı</span><span><i class="c-fail"></i>Başarısız / zaman aşımı</span><span><i class="c-other"></i>Durduruldu / atlandı</span><span><i class="c-none"></i>Çalışmadı</span></div></div>';
    return html;
  }
  function stripHTML(j, jd, days) {
    jd = jd || [];
    const n = { ok: 0, fail: 0, other: 0, none: 0 };
    const cells = days.map((day, i) => {
      const s = jd[i] || {};
      let cls;
      let label;
      if (s.fail) { cls = 'fail'; label = 'Başarısız'; } else if (s.ok) { cls = 'ok'; label = 'Başarılı'; } else if (s.other) { cls = 'other'; label = 'Durduruldu / atlandı'; } else { cls = 'none'; label = 'Çalışmadı'; }
      n[cls]++;
      if (i === days.length - 1 && j.runningId && cls === 'none') { cls = 'run'; label = 'Çalışıyor'; }
      return '<i class="c-' + cls + '" data-tip="' + esc(label + '\n' + dayText(day.date) + ' · ' + runsText(s)) + '"></i>';
    });
    const aria = 'Son 14 gün: ' + n.ok + ' gün başarılı, ' + n.fail + ' gün başarısız, ' + n.other + ' gün durduruldu, ' + n.none + ' gün çalışmadı';
    return '<div class="strip" role="img" aria-label="' + esc(aria) + '">' + cells.join('') + '</div>';
  }

  // Data downloaded per day: one series, so one hue and no legend box.
  function volumeCardHTML(days) {
    const total = days.reduce((a, x) => a + (x.bytes || 0), 0);
    let html = '<div class="card"><div class="card-h"><div><h3>İndirilen veri</h3><div class="card-sub">Son 14 gün · toplam ' + fmtBytes(total) + '</div></div>' +
      (days.length ? '<button class="btn btn-sm" data-act="vtable" type="button" aria-pressed="' + (S.vTable ? 'true' : 'false') + '">' + icon(S.vTable ? 'grid' : 'file') + (S.vTable ? 'Grafik' : 'Tablo') + '</button>' : '') + '</div>';
    if (!days.length) return html + '<p class="muted">Veri yok.</p></div>';
    if (S.vTable) {
      return html + '<div class="tbl-wrap vtable"><table class="tbl"><thead><tr><th>Gün</th><th class="right">Başarılı</th><th class="right">Başarısız</th><th class="right">Dosya</th><th class="right">Veri</th></tr></thead><tbody>' +
        days.slice().reverse().map((x) => '<tr><td>' + esc(dayText(x.date)) + '</td><td class="right">' + x.ok + '</td><td class="right">' + x.fail + '</td><td class="right">' + x.files.toLocaleString('tr-TR') +
          '</td><td class="right nowrap">' + (x.bytes ? fmtBytes(x.bytes) : '—') + '</td></tr>').join('') + '</tbody></table></div></div>';
    }
    const max = Math.max(0, ...days.map((x) => x.bytes || 0));
    if (!max) return html + '<div class="vchart-empty">' + icon('download') + '<span>Son 14 günde NAS\'a dosya indirilmedi.</span></div></div>';
    const sc = byteScale(max);
    const lastI = days.length - 1;
    html += '<div class="vchart"><div class="vplot">' + sc.ticks.map((t) => '<div class="vgrid' + (t.v ? '' : ' base') + '" data-b="' + pct(t.v, sc.top) + '"><span>' + esc(t.label) + '</span></div>').join('') +
      '<div class="vcols">' + days.map((x) => '<div class="vcol" tabindex="0" data-tip="' + esc((x.bytes ? fmtBytes(x.bytes) : '0 B') + '\n' + dayText(x.date) + ' · ' + runsText(x)) + '" aria-label="' +
        esc(dayText(x.date) + ': ' + (x.bytes ? fmtBytes(x.bytes) : 'veri yok')) + '"><i data-h="' + pct(x.bytes, sc.top) + '"></i></div>').join('') + '</div></div>' +
      '<div class="vx">' + days.map((x, i) => '<span>' + ((lastI - i) % 2 === 0 ? (i === lastI ? 'Bugün' : dayParts(x.date).d) : '') + '</span>').join('') + '</div></div></div>';
    return html;
  }
  // Clean axis steps (1-2-2.5-5 × 10^n) in the unit the largest value uses.
  function byteScale(max) {
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let k = 0;
    while (k < units.length - 1 && max >= 1000 * Math.pow(1024, k)) k++;
    const u = Math.pow(1024, k);
    const raw = max / u / 3;
    const p = Math.pow(10, Math.floor(Math.log10(raw)));
    const step = [1, 2, 2.5, 5, 10].map((m) => m * p).find((s) => s >= raw) || 10 * p;
    const topU = Math.ceil(max / u / step) * step;
    const ticks = [];
    for (let v = 0; v <= topU + step / 2; v += step) ticks.push({ v: v * u, label: v ? (Math.round(v * 100) / 100).toLocaleString('tr-TR') + ' ' + units[k] : '0' });
    return { ticks, top: topU * u };
  }

  // One shared tooltip for [data-tip] marks (hover and keyboard focus).
  // Text is set with textContent: job names come from user input.
  function hideTip() { if (S.tip) S.tip.hidden = true; }
  function initTip() {
    if (S.tip) return;
    const t = document.createElement('div');
    t.className = 'tip';
    t.hidden = true;
    t.setAttribute('role', 'tooltip');
    document.body.appendChild(t);
    S.tip = t;
    const show = (el) => {
      const lines = el.dataset.tip.split('\n');
      t.replaceChildren(...lines.map((l, i) => { const x = document.createElement(i ? 'div' : 'b'); x.textContent = l; return x; }));
      t.hidden = false;
      const r = el.getBoundingClientRect();
      const w = t.offsetWidth;
      const h = t.offsetHeight;
      let x = r.left + r.width / 2 - w / 2;
      x = Math.max(8, Math.min(x, window.innerWidth - w - 8));
      let y = r.top - h - 8;
      if (y < 8) y = r.bottom + 8;
      t.style.left = Math.round(x) + 'px';
      t.style.top = Math.round(y) + 'px';
    };
    document.addEventListener('pointerover', (e) => {
      const el = e.target.closest && e.target.closest('[data-tip]');
      if (el) show(el); else hideTip();
    });
    document.addEventListener('focusin', (e) => {
      const el = e.target.closest && e.target.closest('[data-tip]');
      if (el) show(el); else hideTip();
    });
    document.addEventListener('focusout', hideTip);
    window.addEventListener('scroll', hideTip, true);
  }

  function emptyHTML(ic, title, text, action) {
    return '<div class="empty">' + icon(ic) + '<h4>' + esc(title) + '</h4><p>' + esc(text) + '</p>' + (action || '') + '</div>';
  }
  function lastRunCell(j) {
    if (j.runningId) {
      const a = j.running || {};
      return '<span class="link-like" data-act="detail" data-id="' + esc(j.runningId) + '" title="Canlı log ve ilerleme">' + badge(a.status || 'running') + '</span><div class="cell-sub">' + esc(runningText(a)) + '</div>';
    }
    if (!j.lastRun) return '<span class="muted">Hiç çalışmadı</span>';
    return '<span class="link-like" data-act="detail" data-id="' + esc(j.lastRun.id) + '">' + badge(j.lastRun.status) + '</span><div class="cell-sub">' + esc(relTime(j.lastRun.start)) + '</div>';
  }
  // Listing progress of a hosting backup: " · 120 klasör, 3.400 dosya (1,2 GB) · /public_html/…"
  function collectingText(p) {
    if (!p || p.phase !== 'collecting' || !(p.fileCount || p.fileIndex)) return '';
    return ' · ' + esc((p.fileIndex || 0).toLocaleString('tr-TR') + ' klasör, ' + (p.fileCount || 0).toLocaleString('tr-TR') + ' dosya (' + fmtBytes(p.bytesTotal || 0) + ')') +
      (p.file ? ' · ' + esc(p.file) : '');
  }
  // "NAS'a indiriliyor · %45 · 3 dk 12 sn" for a running job in a table.
  function runningText(a) {
    const p = a.progress || {};
    const parts = [];
    if (PHASE[p.phase]) parts.push(PHASE[p.phase]);
    if (p.phase === 'downloading' && p.bytesTotal > 0) parts.push('%' + Math.floor(pct(p.bytesDone, p.bytesTotal)));
    if (p.phase === 'collecting' && p.fileCount) parts.push(p.fileCount.toLocaleString('tr-TR') + ' dosya');
    if (a.start) parts.push(fmtDur(durSec(a.start)));
    return parts.join(' · ');
  }
  function nextRunCell(j) {
    if (!j.enabled) return '<span class="badge b-muted">Kapalı</span>';
    if (!j.nextRun) return '<span class="muted">Elle</span>';
    return dayLabel(j.nextRun) + '<div class="cell-sub">' + esc(relTime(j.nextRun)) + '</div>';
  }
  function healthText(h) {
    if (!h || h.state === 'unknown') return 'Henüz kontrol edilmedi';
    if (h.state === 'down') return 'Erişilemiyor · ' + (h.error || '');
    let t = 'Erişilebilir · ' + h.latencyMs + ' ms';
    if (h.load) t += ' · yük ' + h.load.split(' ')[0];
    if (h.disk) t += ' · disk ' + h.disk;
    return t;
  }
  function liveRunHTML(a) {
    const r = a.run;
    const p = a.progress || {};
    let phase = esc(PHASE[p.phase] || p.phase || '') + collectingText(p);
    let bar;
    if (p.phase === 'downloading' && p.bytesTotal > 0) {
      phase += ' · ' + p.fileIndex + '/' + p.fileCount + ' · ' + esc(p.file || '');
      bar = '<div class="bar"><i data-w="' + pct(p.bytesDone, p.bytesTotal) + '"></i></div><div class="live-sub">' + fmtBytes(p.bytesDone) + ' / ' + fmtBytes(p.bytesTotal) +
        ' (%' + Math.floor(pct(p.bytesDone, p.bytesTotal)) + ')' + (p.speed > 0 ? ' · ' + fmtBytes(p.speed) + '/sn' : '') + '</div>';
    } else {
      bar = '<div class="bar indet"><i></i></div>';
    }
    return '<div class="live"><div class="live-top"><div><b>' + esc(r.jobName) + '</b><span class="muted"> · ' + esc(r.serverName) + '</span></div><div class="live-actions"><span class="muted">' +
      fmtDur(durSec(r.start)) + '</span><button class="btn btn-sm" data-act="detail" data-id="' + esc(r.id) + '" type="button">' + icon('file') + 'Log</button><button class="btn btn-sm btn-danger-soft" data-act="cancel" data-id="' +
      esc(r.id) + '" type="button">' + icon('stop') + 'Durdur</button></div></div><div class="live-phase">' + phase + '</div>' + bar + '</div>';
  }

  // Shared actions used by several pages.
  async function handleCommonActions(e, reload) {
    const el = e.target.closest('[data-act]');
    if (!el || el.disabled) return false;
    const id = el.dataset.id;
    switch (el.dataset.act) {
      case 'run':
        try {
          await busy(el, () => api('POST', '/api/jobs/' + encodeURIComponent(id) + '/run'));
          toast('Görev başlatıldı');
          if (reload) await reload();
        } catch (ex) { toast(ex.message, 'err'); }
        return true;
      case 'cancel':
        if (!(await confirmBox('Çalışan görev durdurulsun mu? Sunucudaki script de sonlandırılır.', { ok: 'Durdur', danger: true }))) return true;
        try {
          await api('POST', '/api/runs/' + encodeURIComponent(id) + '/cancel');
          toast('Durdurma isteği gönderildi', 'warn');
          if (reload) setTimeout(() => reload().catch(() => {}), 800);
        } catch (ex) { toast(ex.message, 'err'); }
        return true;
      case 'detail':
        openRunDetail(id, reload);
        return true;
      case 'check':
        try {
          const h = await busy(el, () => api('POST', '/api/servers/' + encodeURIComponent(id) + '/check'));
          toast(h.state === 'ok' ? 'Sunucu erişilebilir (' + h.latencyMs + ' ms)' : 'Sunucuya ulaşılamıyor: ' + (h.error || ''), h.state === 'ok' ? 'ok' : 'err');
          if (reload) await reload();
        } catch (ex) { toast(ex.message, 'err'); }
        return true;
    }
    return false;
  }

  // ---------------------------------------------------------------------------
  // Jobs
  // ---------------------------------------------------------------------------
  ROUTES.gorevler = async function (page, q, gen) {
    $('#pactions').innerHTML = '<button class="btn" data-act="new-hosting" type="button">' + icon('globe') + 'Hosting yedeği</button><button class="btn btn-primary" data-act="new" type="button">' + icon('plus') + 'Yeni görev</button>';
    let anyRunning = false;
    let jobsList = [];
    const load = async () => {
      const jobs = await api('GET', '/api/jobs');
      if (!alive(gen)) return;
      jobsList = jobs;
      anyRunning = jobs.some((j) => j.runningId);
      renderJobs(page, jobs);
    };
    $('#pactions').onclick = (e) => {
      if (e.target.closest('[data-act=new]')) openJobEditor(null, false, load);
      if (e.target.closest('[data-act=new-hosting]')) openHostingJobEditor(null, {}, load);
    };
    page.onclick = async (e) => {
      // The on/off switch sits inside a clickable (running) row; it is handled by onchange.
      if (e.target.closest('.switch')) return;
      if (await handleCommonActions(e, load)) return;
      const el = e.target.closest('[data-act]');
      if (!el) return;
      const id = el.dataset.id;
      const isHosting = (jobsList.find((x) => x.id === id) || {}).kind === 'hosting';
      if (el.dataset.act === 'edit') (isHosting ? openHostingJobEditor(id, {}, load) : openJobEditor(id, false, load));
      if (el.dataset.act === 'clone') (isHosting ? openHostingJobEditor(id, { copy: true }, load) : openJobEditor(id, true, load));
      if (el.dataset.act === 'new') openJobEditor(null, false, load);
      if (el.dataset.act === 'delete') {
        if (!(await confirmBox('<b>' + esc(el.dataset.name) + '</b> görevi silinsin mi? Geçmiş kayıtları ve NAS\'a indirilmiş dosyalar silinmez.', { ok: 'Sil', danger: true }))) return;
        try {
          await api('DELETE', '/api/jobs/' + encodeURIComponent(id));
          toast('Görev silindi');
          await load();
        } catch (ex) { toast(ex.message, 'err'); }
      }
    };
    page.onchange = async (e) => {
      const el = e.target.closest('[data-act=toggle]');
      if (!el) return;
      try {
        await api('POST', '/api/jobs/' + encodeURIComponent(el.dataset.id) + '/enabled', { enabled: el.checked });
        toast(el.checked ? 'Görev etkinleştirildi' : 'Görev durduruldu (zamanlama kapalı)', el.checked ? 'ok' : 'warn');
        await load();
      } catch (ex) {
        el.checked = !el.checked;
        toast(ex.message, 'err');
      }
    };
    await load();
    if (q.get('yeni')) {
      history.replaceState(null, '', '#/gorevler');
      openJobEditor(null, false, load);
    }
    every(load, () => (anyRunning ? 2000 : 6000), gen);
  };

  function renderJobs(page, jobs) {
    if (!jobs.length) {
      page.innerHTML = '<div class="card">' + emptyHTML('terminal', 'Henüz görev yok', 'Görev; bir sunucuda belirlediğiniz zamanlarda script çalıştırır ve oluşan dosyaları NAS\'a indirir.', '<button class="btn btn-primary" data-act="new" type="button">' + icon('plus') + 'İlk görevi oluştur</button>') + '</div>';
      return;
    }
    page.innerHTML = '<div class="card card-flush"><div class="tbl-wrap"><table class="tbl"><thead><tr><th>Görev</th><th>Zamanlama</th><th>Sonraki</th><th>Son durum</th><th>Etkin</th><th class="right">İşlemler</th></tr></thead><tbody>' +
      jobs.map((j) => (j.runningId ? '<tr class="click is-running" data-act="detail" data-id="' + esc(j.runningId) + '" title="Canlı log ve ilerleme">' : '<tr>') +
        '<td><div class="cell-main">' + esc(j.name) + '</div><div class="cell-sub">' + icon(j.kind === 'hosting' ? 'globe' : 'server') + ' ' + esc(j.serverName || '?') + '</div></td>' +
        '<td>' + (j.scheduleText.length ? j.scheduleText.map((t) => '<div>' + esc(t) + '</div>').join('') : '<span class="muted">Sadece elle</span>') + '</td>' +
        '<td class="nowrap">' + nextRunCell(j) + '</td><td>' + lastRunCell(j) + '</td>' +
        '<td><label class="switch" title="Zamanlamayı aç/kapat"><input type="checkbox" data-act="toggle" data-id="' + esc(j.id) + '"' + (j.enabled ? ' checked' : '') + '><span></span></label></td>' +
        '<td><div class="actions"><button class="icon-btn play" title="Şimdi çalıştır" data-act="run" data-id="' + esc(j.id) + '" type="button"' + (j.runningId ? ' disabled' : '') + '>' + icon('play') + '</button>' +
        '<button class="icon-btn" title="Düzenle" data-act="edit" data-id="' + esc(j.id) + '" type="button">' + icon('edit') + '</button>' +
        '<button class="icon-btn" title="Kopyala" data-act="clone" data-id="' + esc(j.id) + '" type="button">' + icon('copy') + '</button>' +
        '<button class="icon-btn danger" title="Sil" data-act="delete" data-id="' + esc(j.id) + '" data-name="' + esc(j.name) + '" type="button">' + icon('trash') + '</button></div></td></tr>').join('') +
      '</tbody></table></div></div>';
  }

  function slug(name) {
    return name.replace(/[\\/:*?"<>|]+/g, '-').replace(/\s+/g, ' ').trim().replace(/^\.+/, '');
  }

  function newJobTemplate(servers, defaults) {
    return {
      id: '', name: '', enabled: true, serverId: servers[0].id, scriptMode: 'command', command: '',
      scriptBody: '#!/bin/bash\nset -e\n\n# Bu script sunucuda çalışır.\n# $OUTPUT_DIR klasörüne yazılan her dosya otomatik olarak NAS\'a indirilir.\n\ntarih=$(date +%Y-%m-%d)\n# örnek: mysqldump -u root asterisk | gzip > "$OUTPUT_DIR/asterisk_$tarih.sql.gz"\n',
      interpreter: 'bash', args: '', workDir: '', remoteTmp: '', timeoutMin: 180,
      schedules: [{ type: 'daily', time: '03:00' }],
      collectOutputDir: true, patterns: [], fileFilter: 'run', filterHours: 24, skipDownloaded: false, useMarkers: true,
      deleteRemote: false, downloadOnFail: false,
      destDir: defaults.destBase || '', datedFolder: true, keepRuns: 30,
      notifyOnFail: true, notifyOnSuccess: false, retries: 2,
    };
  }

  function opt(v, t, cur) {
    return '<option value="' + esc(v) + '"' + (String(v) === String(cur) ? ' selected' : '') + '>' + esc(t) + '</option>';
  }
  function chk(name, on, label, extra) {
    return '<label class="field check' + (extra && extra.cls ? ' ' + extra.cls : '') + '"' + (extra && extra.when ? ' data-when="' + extra.when + '"' : '') + '><input type="checkbox" name="' + name + '"' + (on ? ' checked' : '') + '><span>' + label + '</span></label>';
  }

  function jobFormHTML(j, servers) {
    const modes = [['command', 'Sunucudaki komut / script'], ['inline', 'Script\'i burada yaz'], ['none', 'Script yok, sadece dosya indir']];
    return '<form class="jf" autocomplete="off" novalidate><div class="form-err" hidden></div>' +
      '<section class="fs"><h4>Genel</h4><div class="grid">' +
      '<label class="field"><span>Görev adı</span><input name="name" value="' + esc(j.name) + '" maxlength="80" placeholder="örn. VICIdial günlük yedek" autofocus></label>' +
      '<label class="field"><span>Sunucu</span><select name="serverId">' + servers.map((s) => opt(s.id, s.name + ' — ' + s.user + '@' + s.host, j.serverId)).join('') + '</select></label></div>' +
      chk('enabled', j.enabled, 'Görev etkin (zamanlamaya göre otomatik çalışır)') + '</section>' +

      '<section class="fs"><h4>Sunucuda ne çalışacak?</h4><div class="seg">' +
      modes.map((m) => '<label><input type="radio" name="scriptMode" value="' + m[0] + '"' + (j.scriptMode === m[0] ? ' checked' : '') + '><span>' + esc(m[1]) + '</span></label>').join('') + '</div>' +
      '<div data-when="scriptMode=command" class="field"><span>Komut</span><input name="command" class="mono" value="' + esc(j.command) + '" placeholder="/root/gunluk_yedekleme.sh">' +
      '<p class="hint">Sunucuda olduğu gibi çalıştırılır. Örnek: <code>/root/yedek.sh</code> · <code>bash /opt/scripts/yedek.sh --tam</code> · <code>perl /usr/share/astguiclient/gunluk_yedekleme.pl</code></p></div>' +
      '<div data-when="scriptMode=inline" class="field"><div class="row-between"><span class="lbl">Script içeriği</span><label class="btn btn-sm file-btn">' + icon('folder') + 'Dosyadan yükle<input type="file" name="scriptFile" accept=".sh,.bash,.pl,.py,.txt,text/plain" hidden></label></div>' +
      '<textarea name="scriptBody" class="code-edit" rows="14" spellcheck="false">' + esc(j.scriptBody) + '</textarea>' +
      '<div class="grid"><label class="field"><span>Yorumlayıcı</span><select name="interpreter">' +
      [['bash', 'bash'], ['sh', 'sh'], ['perl', 'perl'], ['python3', 'python3'], ['direct', 'Doğrudan (#! satırına göre)']].map((o) => opt(o[0], o[1], j.interpreter)).join('') + '</select></label>' +
      '<label class="field"><span>Argümanlar <small>(isteğe bağlı)</small></span><input name="args" class="mono" value="' + esc(j.args) + '"></label></div>' +
      '<p class="hint">Script NAS\'ta saklanır; her çalıştırmada sunucuya geçici olarak yüklenir, çalıştırılır ve ardından silinir.</p></div>' +
      '<div data-when="scriptMode!=none" class="grid"><label class="field"><span>Çalışma dizini</span><input name="workDir" class="mono" value="' + esc(j.workDir) + '" placeholder="boş = kullanıcının ev dizini"></label>' +
      '<label class="field"><span>Zaman aşımı (dakika)</span><input type="number" name="timeoutMin" min="0" max="10080" value="' + esc(j.timeoutMin) + '"><small>0 = sınırsız. Süre dolarsa script durdurulur.</small></label></div>' +
      '<div data-when="scriptMode!=none" class="note">' + icon('info') + '<div>Script\'e <code>$OUTPUT_DIR</code> değişkeni verilir: bu klasöre yazılan her dosya otomatik olarak NAS\'a indirilir. Çıktıya <code>NAS_FETCH:/tam/yol/dosya.zip</code> satırı yazdırılan dosyalar da indirilir. Diğer değişkenler: <code>$RR_JOB_NAME</code>, <code>$RR_RUN_ID</code>. Çıkış kodu 0 değilse görev başarısız sayılır ve bildirim gönderilir.</div></div>' +
      '</section>' +

      '<section class="fs"><h4>Zamanlama</h4><div class="scheds"></div><div><button type="button" class="btn btn-sm" data-act="add-sched">' + icon('plus') + 'Zaman ekle</button></div><div class="sched-preview hint"></div></section>' +

      '<section class="fs"><h4>NAS\'a indirilecek dosyalar</h4>' +
      chk('collectOutputDir', j.collectOutputDir, 'Script\'in <code>$OUTPUT_DIR</code> klasörüne yazdığı dosyaları indir', { when: 'scriptMode!=none' }) +
      chk('useMarkers', j.useMarkers, 'Çıktıdaki <code>NAS_FETCH:</code> satırlarında yazan dosyaları indir', { when: 'scriptMode!=none' }) +
      '<label class="field"><span>Sunucudaki dosya yolları / desenleri <small>(her satıra bir tane, isteğe bağlı)</small></span><textarea name="patterns" class="mono" rows="3" placeholder="/yedek/ses_kaydi/*.zip&#10;/yedek/dosya/*.zip">' + esc((j.patterns || []).join('\n')) + '</textarea>' +
      '<small><code>*</code> ve <code>?</code> joker karakterleri kullanılabilir. Bir klasör yazılırsa içindeki tüm dosyalar (alt klasörlerle) indirilir. Büyük klasörlerde (ör. ses kayıtları) joker yerine klasör yolunu yazın: sunucuda yalnızca yeni dosyalar taranır.</small></label>' +
      '<div class="grid"><label class="field"><span>Desenle eşleşen hangi dosyalar indirilsin?</span><select name="fileFilter">' +
      opt('run', 'Sadece bu çalıştırmada oluşan / değişen', j.fileFilter) + opt('hours', 'Son N saat içinde değişen', j.fileFilter) + opt('all', 'Eşleşen tüm dosyalar', j.fileFilter) + '</select></label>' +
      '<label class="field" data-when="fileFilter=hours"><span>Son kaç saat?</span><input type="number" name="filterHours" min="1" max="8760" value="' + esc(j.filterHours || 24) + '"></label></div>' +
      chk('skipDownloaded', j.skipDownloaded, 'Daha önce indirilmiş dosyaları tekrar indirme <small class="muted">(aynı yol, boyut ve tarih)</small>') +
      chk('downloadOnFail', j.downloadOnFail, 'Script hata verse de dosyaları indir', { when: 'scriptMode!=none' }) +
      chk('deleteRemote', j.deleteRemote, 'İndirme başarılı olunca dosyaları sunucudan sil <small>(sadece desen / NAS_FETCH ile alınanlar)</small>', { cls: 'danger' }) +
      '</section>' +

      '<section class="fs"><h4>NAS\'taki hedef klasör</h4><label class="field"><span>Klasör</span><div class="input-btn"><input name="destDir" class="mono" value="' + esc(j.destDir) + '"><button type="button" class="btn" data-act="pick">' + icon('folder') + 'Seç</button></div></label>' +
      chk('datedFolder', j.datedFolder, 'Her çalıştırma için tarihli alt klasör oluştur <small class="muted">(örn. 2026-11-18_03-00-00)</small>') +
      '<label class="field inline" data-when="datedFolder"><span>En fazla</span><input type="number" name="keepRuns" min="0" max="10000" value="' + esc(j.keepRuns) + '"><span>tarihli klasör sakla <small class="muted">(0 = hepsi; daha eskiler başarılı çalıştırmadan sonra silinir)</small></span></label>' +
      '</section>' +

      '<section class="fs"><h4>Bildirim ve gelişmiş</h4>' +
      chk('notifyOnFail', j.notifyOnFail, 'Başarısız olursa bildirim gönder') +
      chk('notifyOnSuccess', j.notifyOnSuccess, 'Başarılı olunca da bildirim gönder') +
      '<div class="grid"><label class="field"><span>Bağlantı hatasında tekrar dene</span><select name="retries">' +
      [0, 1, 2, 3, 5].map((n) => opt(n, n ? n + ' kez' : 'Deneme', j.retries)).join('') + '</select></label>' +
      '<label class="field" data-when="scriptMode!=none"><span>Sunucudaki geçici klasör konumu</span><input name="remoteTmp" class="mono" value="' + esc(j.remoteTmp) + '" placeholder="/tmp"><small>$OUTPUT_DIR büyük dosya alacaksa yeterli alanı olan bir disk seçin.</small></label></div>' +
      '<p class="hint">Bildirim kanalları (e-posta / Telegram) Ayarlar sayfasından yapılandırılır.</p></section></form>';
  }

  const SCHED_TYPES = [['daily', 'Her gün'], ['weekly', 'Haftanın günleri'], ['monthly', 'Her ay'], ['hourly', 'Saat aralığıyla'], ['minutes', 'Dakika aralığıyla'], ['cron', 'Gelişmiş (cron)']];
  const DAY_NAMES = ['Paz', 'Pzt', 'Sal', 'Çar', 'Per', 'Cum', 'Cmt'];
  function schedRowHTML(s, i) {
    const time = '<label class="mini"><span>Saat</span><input type="time" data-k="time" value="' + esc(s.time || '03:00') + '"></label>';
    let f = '';
    switch (s.type) {
      case 'daily': f = time; break;
      case 'weekly':
        f = '<div class="mini"><span>Günler</span><div class="chips">' + [1, 2, 3, 4, 5, 6, 0].map((d) => '<label class="chip"><input type="checkbox" data-day="' + d + '"' +
          ((s.days || []).indexOf(d) >= 0 ? ' checked' : '') + '><span>' + DAY_NAMES[d] + '</span></label>').join('') + '</div></div>' + time;
        break;
      case 'monthly': f = '<label class="mini"><span>Ayın günü</span><input type="number" data-k="day" min="1" max="31" value="' + esc(s.day || 1) + '"></label>' + time; break;
      case 'hourly':
        f = '<label class="mini"><span>Aralık</span><select data-k="every">' + withValue([1, 2, 3, 4, 6, 8, 12], s.every || 6).map((n) => opt(n, n === 1 ? 'Her saat' : n + ' saatte bir', s.every || 6)).join('') + '</select></label>' +
          '<label class="mini"><span>Dakika</span><input type="number" data-k="minute" min="0" max="59" value="' + esc(s.minute || 0) + '"></label>';
        break;
      case 'minutes': f = '<label class="mini"><span>Aralık</span><select data-k="every">' + withValue([5, 10, 15, 20, 30], s.every || 30).map((n) => opt(n, n + ' dakikada bir', s.every || 30)).join('') + '</select></label>'; break;
      case 'cron': f = '<label class="mini grow"><span>Cron ifadesi (dakika saat gün ay haftanın-günü)</span><input data-k="expr" class="mono" value="' + esc(s.expr || '0 3 * * *') + '"></label>'; break;
    }
    return '<div class="sched" data-i="' + i + '"><label class="mini"><span>Tür</span><select data-k="type">' + SCHED_TYPES.map((t) => opt(t[0], t[1], s.type)).join('') + '</select></label>' + f +
      '<button type="button" class="icon-btn" data-act="del-sched" title="Kaldır">' + icon('x') + '</button><div class="sched-err" hidden></div></div>';
  }
  // Keeps a value that isn't in the preset list (e.g. set via API) selectable.
  function withValue(list, v) {
    v = Number(v);
    return list.indexOf(v) >= 0 || !v ? list : list.concat([v]).sort((a, b) => a - b);
  }
  function readSched(row) {
    const g = (k) => { const el = row.querySelector('[data-k="' + k + '"]'); return el ? el.value : ''; };
    const s = { type: g('type') };
    if (['daily', 'weekly', 'monthly'].indexOf(s.type) >= 0) s.time = g('time');
    if (s.type === 'weekly') s.days = $$('[data-day]', row).filter((c) => c.checked).map((c) => +c.dataset.day);
    if (s.type === 'monthly') s.day = +g('day');
    if (s.type === 'hourly') { s.every = +g('every'); s.minute = +g('minute'); }
    if (s.type === 'minutes') s.every = +g('every');
    if (s.type === 'cron') s.expr = g('expr');
    return s;
  }

  function applyWhen(form) {
    const F = (n) => form.elements.namedItem(n);
    const val = (n) => {
      const el = F(n);
      if (!el) return '';
      if (el.type === 'checkbox') return el.checked ? '1' : '';
      return el.value;
    };
    const ff = F('fileFilter');
    if (ff) {
      const none = val('scriptMode') === 'none';
      const runOpt = ff.querySelector('option[value=run]');
      runOpt.disabled = none;
      runOpt.hidden = none;
      if (none && ff.value === 'run') ff.value = 'hours';
    }
    $$('[data-when]', form).forEach((el) => {
      const c = el.dataset.when;
      let m;
      let show;
      if ((m = /^(\w+)!=(.*)$/.exec(c))) show = val(m[1]) !== m[2];
      else if ((m = /^(\w+)=(.*)$/.exec(c))) show = val(m[1]) === m[2];
      else show = !!val(c);
      el.hidden = !show;
    });
  }

  function readJob(form, scheds) {
    const F = (n) => form.elements.namedItem(n);
    const num = (n) => parseInt(F(n).value, 10) || 0;
    return {
      name: F('name').value.trim(), enabled: F('enabled').checked, serverId: F('serverId').value,
      scriptMode: F('scriptMode').value, command: F('command').value.trim(), scriptBody: F('scriptBody').value,
      interpreter: F('interpreter').value, args: F('args').value.trim(), workDir: F('workDir').value.trim(), remoteTmp: F('remoteTmp').value.trim(),
      timeoutMin: num('timeoutMin'), schedules: scheds,
      collectOutputDir: F('collectOutputDir').checked,
      patterns: F('patterns').value.split('\n').map((s) => s.trim()).filter(Boolean),
      fileFilter: F('fileFilter').value, filterHours: num('filterHours'), skipDownloaded: F('skipDownloaded').checked,
      useMarkers: F('useMarkers').checked, deleteRemote: F('deleteRemote').checked, downloadOnFail: F('downloadOnFail').checked,
      destDir: F('destDir').value.trim(), datedFolder: F('datedFolder').checked, keepRuns: num('keepRuns'),
      notifyOnFail: F('notifyOnFail').checked, notifyOnSuccess: F('notifyOnSuccess').checked, retries: num('retries'),
    };
  }

  async function openJobEditor(id, copy, onSaved) {
    let servers, defaults, job;
    try {
      [servers, defaults] = await Promise.all([api('GET', '/api/servers'), getDefaults()]);
      if (!servers.length) {
        toast('Önce bir sunucu ekleyin', 'warn');
        location.hash = '#/sunucular?yeni=1';
        return;
      }
      if (id) {
        job = await api('GET', '/api/jobs/' + encodeURIComponent(id));
        if (copy) {
          job.id = '';
          job.name = job.name + ' (kopya)';
          job.enabled = false;
        }
      } else {
        job = newJobTemplate(servers, defaults);
      }
    } catch (ex) {
      toast(ex.message, 'err');
      return;
    }
    const editing = !!(id && !copy);
    let scheds = (job.schedules || []).map((s) => Object.assign({}, s));
    let destTouched = editing || copy;
    let initial = '';
    const m = openModal({
      title: editing ? 'Görevi düzenle' : copy ? 'Görevi kopyala' : 'Yeni görev', size: 'lg', sticky: true,
      body: jobFormHTML(job, servers),
      footer: (editing ? '<button class="btn" data-act="save-run" type="button">' + icon('play') + 'Kaydet ve çalıştır</button>' : '') +
        '<span class="spacer"></span><button class="btn" data-close type="button">Vazgeç</button><button class="btn btn-primary" data-act="save" type="button">' + icon('check') + 'Kaydet</button>',
      beforeClose: async () => {
        if (JSON.stringify(readJob(form, collect())) === initial) return true;
        return confirmBox('Kaydedilmemiş değişiklikler var. Pencere kapatılsın mı?', { ok: 'Kapat', danger: true });
      },
    });
    const form = $('form', m.el);
    const box = $('.scheds', form);
    const err = $('.form-err', form);

    const collect = () => $$('.sched', box).map(readSched);
    const renderScheds = () => {
      box.innerHTML = scheds.length ? scheds.map(schedRowHTML).join('') : '<p class="hint">Zamanlama yok: görev sadece elle çalıştırılır.</p>';
      preview();
    };
    let pvTimer = null;
    const preview = () => {
      clearTimeout(pvTimer);
      pvTimer = setTimeout(async () => {
        const list = collect();
        const pv = $('.sched-preview', form);
        if (!list.length) { pv.textContent = ''; return; }
        try {
          const r = await api('POST', '/api/schedule/preview', { schedules: list });
          $$('.sched', box).forEach((row, i) => {
            const it = r.items[i] || {};
            row.classList.toggle('invalid', !!it.error);
            const e = $('.sched-err', row);
            e.hidden = !it.error;
            e.textContent = it.error || '';
          });
          pv.innerHTML = r.next.length ? icon('clock') + ' Sonraki çalışmalar: ' + r.next.map((t) => esc(dayLabel(t))).join(' · ') + ' <span class="muted">(' + esc(r.timezone) + ')</span>' : '';
        } catch (ex) { pv.textContent = ''; }
      }, 300);
    };
    renderScheds();
    applyWhen(form);
    initial = JSON.stringify(readJob(form, collect()));

    form.addEventListener('change', (e) => {
      const t = e.target;
      if (t.dataset.k === 'type') {
        const row = t.closest('.sched');
        const i = +row.dataset.i;
        scheds = collect();
        const prev = scheds[i];
        const s = { type: t.value, time: prev.time || '03:00' };
        if (s.type === 'weekly') s.days = [1, 2, 3, 4, 5];
        if (s.type === 'monthly') s.day = 1;
        if (s.type === 'hourly') { s.every = 6; s.minute = 0; }
        if (s.type === 'minutes') s.every = 30;
        if (s.type === 'cron') s.expr = '0 3 * * *';
        scheds[i] = s;
        renderScheds();
        return;
      }
      if (t.closest('.sched')) { preview(); return; }
      if (t.name === 'scriptFile' && t.files && t.files[0]) {
        const file = t.files[0];
        if (file.size > 1024 * 1024) { toast('Dosya 1 MB\'tan büyük olamaz', 'err'); return; }
        const rd = new FileReader();
        rd.onload = () => {
          const txt = String(rd.result).replace(/\r\n/g, '\n');
          form.elements.namedItem('scriptBody').value = txt;
          const first = txt.split('\n')[0];
          const it = form.elements.namedItem('interpreter');
          if (/\.pl$/i.test(file.name) || /perl/.test(first)) it.value = 'perl';
          else if (/\.py$/i.test(file.name) || /python/.test(first)) it.value = 'python3';
          else it.value = 'bash';
          toast(file.name + ' yüklendi');
        };
        rd.readAsText(file);
        t.value = '';
        return;
      }
      if (t.name === 'destDir') destTouched = true;
      applyWhen(form);
    });
    form.addEventListener('input', (e) => {
      const t = e.target;
      if (t.closest('.sched')) { preview(); return; }
      if (t.name === 'destDir') destTouched = true;
      if (t.name === 'name' && !destTouched && defaults.destBase) {
        const s = slug(t.value);
        form.elements.namedItem('destDir').value = defaults.destBase + (s ? '/' + s : '');
      }
    });
    form.addEventListener('keydown', (e) => {
      if (e.key === 'Tab' && e.target.name === 'scriptBody' && !e.shiftKey) {
        e.preventDefault();
        e.target.setRangeText('\t', e.target.selectionStart, e.target.selectionEnd, 'end');
      }
      if (e.key === 'Enter' && e.target.tagName === 'INPUT') e.preventDefault();
    });
    form.addEventListener('submit', (e) => e.preventDefault());

    const save = async (btn, runAfter) => {
      err.hidden = true;
      const data = readJob(form, collect());
      if (data.deleteRemote && !job.deleteRemote) {
        if (!(await confirmBox('<b>Sunucudan silme</b> açık: indirme başarılı olduktan sonra desenle eşleşen dosyalar <b>sunucudan kalıcı olarak silinir</b>. Devam edilsin mi?', { ok: 'Evet, sil', danger: true }))) return;
      }
      try {
        const saved = await busy(btn, () => (editing ? api('PUT', '/api/jobs/' + encodeURIComponent(id), data) : api('POST', '/api/jobs', data)));
        job = saved;
        m.close(true);
        toast(editing ? 'Görev güncellendi' : 'Görev oluşturuldu');
        if (runAfter) {
          try {
            await api('POST', '/api/jobs/' + encodeURIComponent(saved.id) + '/run');
            toast('Görev başlatıldı');
          } catch (ex) { toast(ex.message, 'err'); }
        }
        if (onSaved) onSaved();
      } catch (ex) {
        err.innerHTML = icon('alert') + '<span>' + esc(ex.message) + '</span>';
        err.hidden = false;
        m.wrap.scrollTop = 0;
      }
    };
    m.el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      switch (b.dataset.act) {
        case 'add-sched':
          scheds = collect();
          scheds.push({ type: 'daily', time: '03:00' });
          renderScheds();
          break;
        case 'del-sched':
          scheds = collect();
          scheds.splice(+b.closest('.sched').dataset.i, 1);
          renderScheds();
          break;
        case 'pick': {
          const cur = form.elements.namedItem('destDir').value.trim();
          const p = await pickFolder(cur || defaults.destBase);
          if (p) {
            form.elements.namedItem('destDir').value = p;
            destTouched = true;
          }
          break;
        }
        case 'save': await save(b, false); break;
        case 'save-run': await save(b, true); break;
      }
    });
  }

  // ---------------------------------------------------------------------------
  // Folder picker
  // ---------------------------------------------------------------------------
  function pickFolder(start) {
    return new Promise((resolve) => {
      let current = '';
      let chosen = null;
      const m = openModal({
        title: 'NAS klasörü seç', size: 'sm',
        body: '<div class="picker-missing" hidden></div><div class="picker-path"></div><div class="picker-list"></div><div class="picker-new" hidden><input name="newdir" placeholder="Yeni klasör adı"><button class="btn" data-act="mk" type="button">Oluştur</button></div><div class="form-err" hidden></div>',
        footer: '<button class="btn" data-act="new" type="button">' + icon('plus') + 'Yeni klasör</button><span class="spacer"></span><button class="btn" data-close type="button">Vazgeç</button><button class="btn btn-primary" data-act="choose" type="button">Bu klasörü seç</button>',
        onClose: () => resolve(chosen),
      });
      const pathEl = $('.picker-path', m.el);
      const listEl = $('.picker-list', m.el);
      const errEl = $('.form-err', m.el);
      const missEl = $('.picker-missing', m.el);
      const load = async (p, first) => {
        errEl.hidden = true;
        try {
          const r = await api('GET', '/api/fs/dirs?path=' + encodeURIComponent(p || ''));
          current = r.path;
          const root = r.root || '';
          // The suggested folder doesn't exist yet: we are at the nearest existing
          // folder above it; offer to create it (the first run would do it anyway).
          missEl.hidden = !r.missing;
          if (r.missing) {
            missEl.innerHTML = '<div class="note">' + icon('info') + '<div><b class="mono">' + esc(r.missing) + '</b> henüz yok; ilk yedekte otomatik oluşturulur.' +
              '<div class="picker-missing-actions"><button class="btn btn-sm btn-primary" data-act="mk-missing" data-path="' + esc(r.missing) + '" type="button">' + icon('plus') + 'Oluştur ve seç</button>' +
              '<span class="muted">ya da aşağıdan başka bir klasör seçin</span></div></div></div>';
          }
          const crumbs = ['<button data-go="" type="button">Birimler</button>'];
          let depth = -1;
          if (current && root) {
            crumbs.push(icon('chev') + '<button data-go="' + esc(root) + '" type="button">' + esc(root.split('/').pop()) + '</button>');
            const segs = current === root ? [] : current.slice(root.length + 1).split('/').filter(Boolean);
            depth = segs.length;
            let acc = root;
            segs.forEach((s) => {
              acc += '/' + s;
              crumbs.push(icon('chev') + '<button data-go="' + esc(acc) + '" type="button">' + esc(s) + '</button>');
            });
          }
          pathEl.innerHTML = crumbs.join('');
          listEl.innerHTML = (r.parent || current ? '<button data-go="' + esc(r.parent) + '" type="button">' + icon('up') + '<span>..</span></button>' : '') +
            (r.dirs.length ? r.dirs.map((d) => '<button data-go="' + esc(d.path) + '" type="button">' + icon('folder') + '<span>' + esc(d.name) + '</span></button>').join('') : '<p class="muted empty">Alt klasör yok</p>');
          // A destination must be inside a shared folder (depth >= 1 below the volume).
          $('[data-act=choose]', m.el).disabled = depth < 1;
          $('[data-act=new]', m.el).disabled = depth < 1;
        } catch (ex) {
          if (first && p) {
            // Unusable start folder: still let the user browse from the volumes.
            await load('');
          }
          errEl.textContent = ex.message;
          errEl.hidden = false;
        }
      };
      m.el.addEventListener('click', async (e) => {
        const go = e.target.closest('[data-go]');
        if (go) { load(go.dataset.go); return; }
        const b = e.target.closest('[data-act]');
        if (!b) return;
        if (b.dataset.act === 'choose') { chosen = current; m.close(); }
        if (b.dataset.act === 'mk-missing') {
          try {
            const r = await busy(b, () => api('POST', '/api/fs/mkdir', { path: b.dataset.path }));
            chosen = r.path;
            m.close();
          } catch (ex) {
            errEl.textContent = ex.message;
            errEl.hidden = false;
          }
        }
        if (b.dataset.act === 'new') { $('.picker-new', m.el).hidden = false; $('[name=newdir]', m.el).focus(); }
        if (b.dataset.act === 'mk') {
          const name = $('[name=newdir]', m.el).value.trim();
          if (!name) return;
          try {
            const r = await api('POST', '/api/fs/mkdir', { parent: current, name: name });
            $('.picker-new', m.el).hidden = true;
            $('[name=newdir]', m.el).value = '';
            load(r.path);
          } catch (ex) {
            errEl.textContent = ex.message;
            errEl.hidden = false;
          }
        }
      });
      // The server opens the deepest existing folder of `start`.
      load(start || '', true);
    });
  }

  // ---------------------------------------------------------------------------
  // Servers
  // ---------------------------------------------------------------------------
  ROUTES.sunucular = async function (page, q, gen) {
    $('#pactions').innerHTML = '<button class="btn btn-primary" data-act="new" type="button">' + icon('plus') + 'Yeni sunucu</button>';
    let appKey = null;
    let servers = [];
    const load = async () => {
      const r = await Promise.all([api('GET', '/api/servers'), appKey ? Promise.resolve(appKey) : api('GET', '/api/appkey')]);
      if (!alive(gen)) return;
      servers = r[0];
      appKey = r[1];
      renderServers(page, servers, appKey);
    };
    $('#pactions').onclick = (e) => { if (e.target.closest('[data-act=new]')) openServerEditor(null, load); };
    page.onclick = async (e) => {
      if (await handleCommonActions(e, load)) return;
      const el = e.target.closest('[data-act],[data-copy]');
      if (!el) return;
      if (el.dataset.copy) { copyText(el.dataset.copy === 'pub' ? appKey.publicKey : appKey.installCommand); return; }
      const s = servers.find((x) => x.id === el.dataset.id);
      switch (el.dataset.act) {
        case 'new': openServerEditor(null, load); break;
        case 'edit': if (s) openServerEditor(s, load); break;
        case 'test': if (s) openServerEditor(s, load, true); break;
        case 'delete':
          if (!s) return;
          if (!(await confirmBox('<b>' + esc(s.name) + '</b> sunucusu silinsin mi?', { ok: 'Sil', danger: true }))) return;
          try {
            await api('DELETE', '/api/servers/' + encodeURIComponent(s.id));
            toast('Sunucu silindi');
            await load();
          } catch (ex) { toast(ex.message, 'err'); }
          break;
      }
    };
    await load();
    if (q.get('yeni')) {
      history.replaceState(null, '', '#/sunucular');
      openServerEditor(null, load);
    }
    every(load, () => 15000, gen);
  };

  function renderServers(page, servers, appKey) {
    let html = '';
    if (!servers.length) {
      html += '<div class="card">' + emptyHTML('server', 'Henüz sunucu yok', 'Script çalıştırılacak ve dosya indirilecek sunucuları buraya SSH bilgileriyle ekleyin.', '<button class="btn btn-primary" data-act="new" type="button">' + icon('plus') + 'Sunucu ekle</button>') + '</div>';
    } else {
      html += '<div class="card card-flush"><div class="tbl-wrap"><table class="tbl"><thead><tr><th>Sunucu</th><th>Bağlantı</th><th>Durum</th><th>Görev</th><th class="right">İşlemler</th></tr></thead><tbody>' +
        servers.map((s) => '<tr><td><div class="cell-main">' + esc(s.name) + '</div>' + (s.notes ? '<div class="cell-sub">' + esc(s.notes) + '</div>' : '') + '</td>' +
          '<td><div class="mono">' + esc(s.user) + '@' + esc(s.host) + (s.port !== 22 ? ':' + s.port : '') + '</div><div class="cell-sub">' + esc(AUTH[s.authType] || s.authType) +
          (s.hostKeyFingerprint ? ' · <span title="Sunucu anahtarı parmak izi">' + esc(s.hostKeyFingerprint.slice(0, 22)) + '…</span>' : '') + '</div></td>' +
          '<td><div class="row-between"><span><span class="dot ' + esc(s.health.state) + '"></span> ' + esc(s.health.state === 'ok' ? 'Erişilebilir' : s.health.state === 'down' ? 'Erişilemiyor' : 'Bilinmiyor') +
          '</span></div><div class="cell-sub">' + esc(s.health.state === 'unknown' ? '' : healthText(s.health) + ' · ' + relTime(s.health.checked)) + '</div></td>' +
          '<td>' + s.jobCount + '</td>' +
          '<td><div class="actions"><button class="icon-btn" title="Şimdi kontrol et" data-act="check" data-id="' + esc(s.id) + '" type="button">' + icon('refresh') + '</button>' +
          '<button class="icon-btn" title="Düzenle / test et" data-act="edit" data-id="' + esc(s.id) + '" type="button">' + icon('edit') + '</button>' +
          '<button class="icon-btn danger" title="Sil" data-act="delete" data-id="' + esc(s.id) + '" type="button">' + icon('trash') + '</button></div></td></tr>').join('') +
        '</tbody></table></div></div>';
    }
    html += '<div class="card"><div class="card-h"><h3>' + icon('key') + 'Uygulamanın SSH anahtarı</h3></div>' +
      '<p class="hint">"Uygulama anahtarı" ile bağlanılan sunucularda bu açık anahtar <code>~/.ssh/authorized_keys</code> dosyasında olmalıdır. Sunucu düzenleme penceresindeki <b>Anahtarı sunucuya yükle</b> düğmesi bunu otomatik yapar (parola bir kez kullanılır, saklanmaz). İsterseniz aşağıdaki komutu sunucuda kendiniz çalıştırabilirsiniz.</p>' +
      '<div class="copyrow"><code class="code">' + esc(appKey.publicKey) + '</code><button class="btn btn-sm" data-copy="pub" type="button">' + icon('copy') + 'Anahtar</button></div>' +
      '<div class="copyrow"><code class="code">' + esc(appKey.installCommand) + '</code><button class="btn btn-sm" data-copy="cmd" type="button">' + icon('copy') + 'Komut</button></div>' +
      '<div class="cell-sub">Parmak izi: <span class="mono">' + esc(appKey.fingerprint) + '</span></div></div>';
    page.innerHTML = html;
  }

  function serverFormHTML(s) {
    return '<form class="jf" autocomplete="off" novalidate><div class="form-err" hidden></div><section class="fs"><div class="grid">' +
      '<label class="field"><span>Ad</span><input name="name" value="' + esc(s.name) + '" placeholder="örn. VICIdial-1" autofocus></label>' +
      '<label class="field"><span>Adres (IP veya alan adı)</span><input name="host" class="mono" value="' + esc(s.host) + '" placeholder="192.168.1.50"></label>' +
      '<label class="field"><span>SSH portu</span><input type="number" name="port" min="1" max="65535" value="' + esc(s.port || 22) + '"></label>' +
      '<label class="field"><span>Kullanıcı</span><input name="user" class="mono" value="' + esc(s.user) + '" placeholder="root"></label></div></section>' +
      '<section class="fs"><h4>Kimlik doğrulama</h4><div class="seg">' +
      [['appkey', 'Uygulama anahtarı (önerilen)'], ['password', 'Parola'], ['key', 'Özel anahtar']].map((a) => '<label><input type="radio" name="authType" value="' + a[0] + '"' + (s.authType === a[0] ? ' checked' : '') + '><span>' + esc(a[1]) + '</span></label>').join('') + '</div>' +
      '<div data-when="authType=appkey" class="note">' + icon('key') + '<div><div>Uygulamanın kendi SSH anahtarı kullanılır; parola saklanmaz. Anahtar sunucuda yoksa sunucu parolasını bir kez girip yükleyin:</div>' +
      '<div class="input-btn"><input type="password" name="installPw" placeholder="Sunucu parolası (saklanmaz)" autocomplete="new-password"><button class="btn" data-act="install" type="button">' + icon('key') + 'Anahtarı sunucuya yükle</button></div></div></div>' +
      '<label data-when="authType=password" class="field"><span>Parola</span><input type="password" name="password" autocomplete="new-password" placeholder="' + (s.hasPassword ? 'Kayıtlı (değiştirmek için yazın)' : '') + '"><small>Parola NAS\'ta yalnızca bu uygulamanın okuyabileceği bir dosyada saklanır. Mümkünse uygulama anahtarını tercih edin.</small></label>' +
      '<div data-when="authType=key" class="grid"><label class="field span2"><span>Özel anahtar (OpenSSH / PEM)</span><textarea name="privateKey" class="mono" rows="5" placeholder="' + (s.hasPrivateKey ? 'Kayıtlı (değiştirmek için yapıştırın)' : '-----BEGIN OPENSSH PRIVATE KEY-----') + '"></textarea></label>' +
      '<label class="field"><span>Anahtar parolası <small>(varsa)</small></span><input type="password" name="passphrase" autocomplete="new-password" placeholder="' + (s.hasPassphrase ? 'Kayıtlı' : '') + '"></label></div></section>' +
      '<section class="fs"><h4>Bağlantı testi</h4><div><button class="btn" data-act="test" type="button">' + icon('refresh') + 'Bağlantıyı test et</button></div><div class="test-result"></div></section>' +
      '<section class="fs"><label class="field"><span>Notlar <small>(isteğe bağlı)</small></span><input name="notes" value="' + esc(s.notes || '') + '"></label></section></form>';
  }

  function readServer(form) {
    const F = (n) => form.elements.namedItem(n);
    return {
      name: F('name').value.trim(), host: F('host').value.trim(), port: parseInt(F('port').value, 10) || 22, user: F('user').value.trim(),
      authType: F('authType').value, password: F('password').value, privateKey: F('privateKey').value, passphrase: F('passphrase').value, notes: F('notes').value.trim(),
    };
  }

  function openServerEditor(srv, onSaved, autoTest) {
    let current = srv ? Object.assign({}, srv) : { name: '', host: '', port: 22, user: 'root', authType: 'appkey', notes: '' };
    const m = openModal({
      title: srv ? 'Sunucuyu düzenle' : 'Yeni sunucu', size: 'lg', sticky: true, body: serverFormHTML(current),
      footer: '<span class="spacer"></span><button class="btn" data-close type="button">Kapat</button><button class="btn btn-primary" data-act="save" type="button">' + icon('check') + 'Kaydet</button>',
      onClose: () => { if (onSaved) onSaved(); },
    });
    const form = $('form', m.el);
    const err = $('.form-err', form);
    const res = $('.test-result', form);
    applyWhen(form);
    form.addEventListener('change', () => applyWhen(form));
    form.addEventListener('submit', (e) => e.preventDefault());
    form.addEventListener('keydown', (e) => { if (e.key === 'Enter' && e.target.tagName === 'INPUT') e.preventDefault(); });

    const saveServer = async (btn) => {
      err.hidden = true;
      const data = readServer(form);
      const saved = await busy(btn, () => (current.id ? api('PUT', '/api/servers/' + encodeURIComponent(current.id), data) : api('POST', '/api/servers', data)));
      current = saved;
      m.el.querySelector('.modal-h h2').textContent = 'Sunucuyu düzenle';
      return saved;
    };
    const showErr = (ex) => {
      err.innerHTML = icon('alert') + '<span>' + esc(ex.message) + '</span>';
      err.hidden = false;
      m.wrap.scrollTop = 0;
    };
    const runTest = async (btn) => {
      res.innerHTML = '<p class="muted">Bağlanılıyor…</p>';
      const data = readServer(form);
      data.id = current.id || '';
      try {
        const r = await busy(btn, () => api('POST', '/api/servers/test', data));
        if (r.ok) {
          res.innerHTML = '<div class="form-ok"><b>' + icon('check') + ' Bağlantı başarılı.</b><div class="kv">' +
            kv('Sunucu adı', r.hostname) + kv('Sistem', r.system) + kv('Bağlanan kullanıcı', r.remoteUser) + kv('SSH', r.serverVersion) +
            kv('SFTP (dosya indirme)', r.sftp ? 'Kullanılabilir' : 'YOK — ' + (r.sftpError || '')) + kv('Sunucu anahtarı', r.fingerprint) + '</div>' +
            (r.newHostKey ? '<div class="hint">' + (r.hostKeySaved ? 'Sunucu anahtarı güvenilir olarak kaydedildi.' : 'Sunucu kaydedildiğinde bu anahtar güvenilir olarak işaretlenir; sonradan değişirse bağlantı reddedilir.') + '</div>' : '') + '</div>';
        } else {
          res.innerHTML = '<div class="form-err">' + icon('x') + '<div><b>Bağlantı başarısız.</b><div>' + esc(r.error) + '</div>' +
            (r.hostKeyMismatch && current.id ? '<div><button class="btn btn-sm btn-danger-soft" data-act="reset-hk" type="button">Kayıtlı sunucu anahtarını sıfırla</button></div>' : '') + '</div></div>';
        }
      } catch (ex) {
        res.innerHTML = '<div class="form-err">' + icon('x') + '<span>' + esc(ex.message) + '</span></div>';
      }
    };
    m.el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      switch (b.dataset.act) {
        case 'save':
          try {
            await saveServer(b);
            toast('Sunucu kaydedildi');
            m.close(true);
          } catch (ex) { showErr(ex); }
          break;
        case 'test': runTest(b); break;
        case 'install': {
          const pw = form.elements.namedItem('installPw').value;
          if (!pw) { toast('Sunucu parolasını girin', 'warn'); form.elements.namedItem('installPw').focus(); return; }
          try {
            // Persist the form first so the key is installed for the server as entered.
            await saveServer(null);
            const r = await busy(b, () => api('POST', '/api/servers/' + encodeURIComponent(current.id) + '/install-key', { password: pw }));
            form.elements.namedItem('installPw').value = '';
            if (r.verified) toast('Anahtar yüklendi ve anahtarla giriş doğrulandı');
            else toast(r.warning || 'Anahtar yüklendi', 'warn');
            runTest($('[data-act=test]', form));
          } catch (ex) { showErr(ex); }
          break;
        }
        case 'reset-hk':
          if (!(await confirmBox('Kayıtlı sunucu anahtarı silinsin mi? Sonraki bağlantıda sunucunun gönderdiği yeni anahtar güvenilir kabul edilir. Bunu yalnızca sunucunun yeniden kurulduğunu biliyorsanız yapın.', { ok: 'Sıfırla', danger: true }))) return;
          try {
            await api('POST', '/api/servers/' + encodeURIComponent(current.id) + '/reset-hostkey');
            toast('Sunucu anahtarı sıfırlandı');
            runTest($('[data-act=test]', form));
          } catch (ex) { toast(ex.message, 'err'); }
          break;
      }
    });
    if (autoTest) runTest($('[data-act=test]', form));
  }
  function kv(k, v) {
    return '<div><span>' + esc(k) + '</span><b>' + esc(v || '—') + '</b></div>';
  }

  // ---------------------------------------------------------------------------
  // Hostings (FTP/SFTP web hosting accounts, zipped on the NAS)
  // ---------------------------------------------------------------------------
  const PROTOCOLS = [['ftpes', 'FTP + TLS (önerilen)'], ['sftp', 'SFTP'], ['ftps', 'FTPS (port 990)'], ['ftp', 'FTP (şifresiz)']];
  const PROTO_PORT = { ftpes: 21, ftps: 990, ftp: 21, sftp: 22 };
  const PROTO_NAME = { ftpes: 'FTP + TLS', ftps: 'FTPS', ftp: 'FTP', sftp: 'SFTP' };
  const DB_METHODS = [['php', 'PHP yardımcısı (önerilen)'], ['remote', 'Uzak MySQL'], ['ssh', 'SSH (mysqldump)'], ['', 'Veritabanı yok']];
  const DB_METHOD_NAME = { php: 'PHP yardımcısı', remote: 'Uzak MySQL', ssh: 'SSH (mysqldump)', '': 'Yok' };
  const DEFAULT_EXCLUDES = ['error_log', '*.log', '/tmp', '/logs', '/access-logs', '/.trash', '/.cagefs', '/.cpanel', '/.cl.selector', '/.softaculous', 'wp-content/cache'];

  ROUTES.hostingler = async function (page, q, gen) {
    $('#pactions').innerHTML = '<button class="btn btn-primary" data-act="new" type="button">' + icon('plus') + 'Yeni hosting</button>';
    let list = [];
    const load = async () => {
      const r = await api('GET', '/api/hostings');
      if (!alive(gen)) return;
      list = r;
      renderHostings(page, list);
    };
    $('#pactions').onclick = (e) => { if (e.target.closest('[data-act=new]')) openHostingEditor(null, load); };
    page.onclick = async (e) => {
      if (await handleCommonActions(e, load)) return;
      const el = e.target.closest('[data-act]');
      if (!el) return;
      const h = list.find((x) => x.id === el.dataset.id);
      switch (el.dataset.act) {
        case 'new': openHostingEditor(null, load); break;
        case 'edit': if (h) openHostingEditor(h, load); break;
        case 'test': if (h) openHostingEditor(h, load, true); break;
        case 'job': if (h) openHostingJobEditor(h.jobIds[0] || null, { hostingId: h.id }, load); break;
        case 'backup':
          if (!h || !h.jobIds.length) return;
          try {
            const r = await busy(el, () => api('POST', '/api/jobs/' + encodeURIComponent(h.jobIds[0]) + '/run'));
            toast('Yedekleme başladı');
            openRunDetail(r.runId, load);
          } catch (ex) { toast(ex.message, 'err'); }
          break;
        case 'delete':
          if (!h) return;
          if (!(await confirmBox('<b>' + esc(h.name) + '</b> hostingi silinsin mi? NAS\'taki yedekler silinmez.', { ok: 'Sil', danger: true }))) return;
          try {
            await api('DELETE', '/api/hostings/' + encodeURIComponent(h.id));
            toast('Hosting silindi');
            await load();
          } catch (ex) { toast(ex.message, 'err'); }
          break;
      }
    };
    await load();
    if (q.get('yeni')) {
      history.replaceState(null, '', '#/hostingler');
      openHostingEditor(null, load);
    }
    every(load, () => (list.some((h) => h.lastRun && h.lastRun.status === 'running') ? 3000 : 15000), gen);
  };

  function renderHostings(page, list) {
    let html = '';
    if (!list.length) {
      html = '<div class="card">' + emptyHTML('globe', 'Henüz hosting yok', 'Web sitelerinizin dosyalarını ve veritabanlarını FTP üzerinden NAS\'a zip olarak yedekleyin. Hostingde yer kaplamaz.',
        '<button class="btn btn-primary" data-act="new" type="button">' + icon('plus') + 'Hosting ekle</button>') + '</div>';
    } else {
      html = '<div class="card card-flush"><div class="tbl-wrap"><table class="tbl"><thead><tr><th>Hosting</th><th>Bağlantı</th><th>Veritabanı</th><th>Son yedek</th><th class="right">İşlemler</th></tr></thead><tbody>' +
        list.map((h) => '<tr><td><div class="cell-main">' + esc(h.name) + '</div><div class="cell-sub">' + esc(h.siteUrl || h.notes || '') + '</div></td>' +
          '<td><div class="mono">' + esc(h.user) + '@' + esc(h.host) + '</div><div class="cell-sub">' + esc(PROTO_NAME[h.protocol] || h.protocol) +
          (h.port !== PROTO_PORT[h.protocol] ? ' · port ' + h.port : '') + (h.rootDir ? ' · ' + esc(h.rootDir) : '') + (h.siteUrl && !h.ftpOnlyFiles ? ' · hızlı mod' : '') + '</div></td>' +
          '<td>' + (h.dbMethod ? '<div>' + esc(h.databases.map((d) => d.name).join(', ')) + '</div><div class="cell-sub">' + esc(DB_METHOD_NAME[h.dbMethod]) + '</div>' : '<span class="muted">Yok</span>') + '</td>' +
          '<td>' + (h.lastRun ? '<span class="link-like" data-act="detail" data-id="' + esc(h.lastRun.id) + '">' + badge(h.lastRun.status) + '</span><div class="cell-sub">' +
            esc(relTime(h.lastRun.start)) + (h.lastRun.bytes ? ' · ' + fmtBytes(h.lastRun.bytes) : '') + '</div>'
            : h.jobIds.length ? '<span class="muted">Henüz çalışmadı</span>'
              : '<button class="btn btn-sm" data-act="job" data-id="' + esc(h.id) + '" type="button">' + icon('plus') + 'Yedek görevi oluştur</button>') + '</td>' +
          '<td><div class="actions">' + (h.jobIds.length ? '<button class="icon-btn play" title="Şimdi yedekle" data-act="backup" data-id="' + esc(h.id) + '" type="button">' + icon('play') + '</button>' +
            '<button class="icon-btn" title="Yedekleme görevi (zamanlama, klasörler)" data-act="job" data-id="' + esc(h.id) + '" type="button">' + icon('clock') + '</button>' : '') +
          '<button class="icon-btn" title="Düzenle / test et" data-act="edit" data-id="' + esc(h.id) + '" type="button">' + icon('edit') + '</button>' +
          '<button class="icon-btn danger" title="Sil" data-act="delete" data-id="' + esc(h.id) + '" type="button">' + icon('trash') + '</button></div></td></tr>').join('') +
        '</tbody></table></div></div>';
    }
    html += '<div class="card"><div class="card-h"><h3>' + icon('info') + 'Nasıl çalışır?</h3></div><ul class="how">' +
      '<li><b>Dosyalar</b> FTP/SFTP ile tek tek okunur, <b>zip arşivi NAS\'ta</b> oluşturulur. Hostingde geçici dosya veya arşiv oluşmaz, kotanız dolmaz.</li>' +
      '<li><b>Veritabanı – PHP yardımcısı:</b> yedek sırasında web köküne rastgele adlı küçük bir PHP dosyası yüklenir. Veritabanı hostingde dosya oluşturmadan sıkıştırılarak NAS\'a akıtılır ve dosya hemen silinir. SSH veya uzak MySQL izni gerekmez.</li>' +
      '<li><b>Uzak MySQL:</b> NAS doğrudan hostingin MySQL sunucusuna bağlanır (panelde NAS\'ın internet IP adresine izin verilmeli). <b>SSH:</b> hostingde SSH varsa mysqldump çıktısı diske yazılmadan aktarılır.</li>' +
      '<li>Her yedekte <code>&lt;hosting&gt;_dosyalar_&lt;tarih&gt;.zip</code> ve her veritabanı için <code>&lt;hosting&gt;_db_&lt;ad&gt;_&lt;tarih&gt;.zip</code> oluşur (içinde <code>&lt;ad&gt;.sql</code>).</li></ul></div>';
    page.innerHTML = html;
  }

  function dbRowHTML(d) {
    d = d || {};
    return '<div class="dbrow"><label class="mini grow"><span>Veritabanı adı</span><input data-k="name" class="mono" value="' + esc(d.name || '') + '" placeholder="kullanici_wp"></label>' +
      '<label class="mini grow"><span>Kullanıcı</span><input data-k="user" class="mono" value="' + esc(d.user || '') + '"></label>' +
      '<label class="mini grow"><span>Parola</span><input type="password" data-k="password" autocomplete="new-password" value="' + esc(d.password || '') + '" placeholder="' + (d.hasPassword ? 'Kayıtlı' : '') + '"></label>' +
      '<button type="button" class="icon-btn" data-act="del-db" title="Kaldır">' + icon('x') + '</button></div>';
  }

  function hostingFormHTML(h) {
    const dbs = h.databases && h.databases.length ? h.databases : [{}];
    return '<form class="jf" autocomplete="off" novalidate><div class="form-err" hidden></div>' +
      '<section class="fs"><h4>Bağlantı</h4><div class="grid">' +
      '<label class="field"><span>Ad</span><input name="name" value="' + esc(h.name) + '" maxlength="60" placeholder="örn. firma.com.tr" autofocus></label>' +
      '<label class="field"><span>Bağlantı türü</span><select name="protocol">' + PROTOCOLS.map((p) => opt(p[0], p[1], h.protocol)).join('') + '</select></label>' +
      '<label class="field"><span>Sunucu adresi</span><input name="host" class="mono" value="' + esc(h.host) + '" placeholder="ftp.firma.com.tr"></label>' +
      '<label class="field"><span>Port</span><input type="number" name="port" min="1" max="65535" value="' + esc(h.port || PROTO_PORT[h.protocol] || 21) + '"></label>' +
      '<label class="field"><span>Kullanıcı adı</span><input name="user" class="mono" value="' + esc(h.user) + '"></label>' +
      '<label class="field"><span>Parola</span><input type="password" name="password" autocomplete="new-password" placeholder="' + (h.hasPassword ? 'Kayıtlı (değiştirmek için yazın)' : '') + '"></label>' +
      '<label class="field span2"><span>Yedek kök klasörü <small>(boş = giriş yapılan klasör, önerilen)</small></span><input name="rootDir" class="mono" value="' + esc(h.rootDir || '') + '" placeholder="giriş klasörü" list="hs-folders"></label></div>' +
      '<div class="note warn" data-when="protocol=ftp">' + icon('alert') + '<div>Şifresiz FTP\'de parola ve dosyalar ağda açık gider. Hostinginiz destekliyorsa <b>FTP + TLS</b> seçin.</div></div></section>' +

      '<section class="fs"><h4>Site ve hızlı yedek</h4><div class="grid"><label class="field"><span>Site adresi <small>(önerilen)</small></span><input name="siteUrl" class="mono" value="' + esc(h.siteUrl || '') + '" placeholder="https://firma.com.tr"></label>' +
      '<label class="field"><span>Web kök klasörü <small>(sitenin FTP\'deki klasörü)</small></span><input name="webRoot" class="mono" value="' + esc(h.webRoot || '') + '" placeholder="public_html" list="hs-webroots"></label></div>' +
      chk('fastFiles', !h.ftpOnlyFiles, '<b>Hızlı mod:</b> dosyaları da PHP yardımcısıyla al <small class="muted">(çok daha hızlı; site adresi gerekir)</small>') +
      '<p class="hint">Site adresi girilince yedek sırasında web köküne rastgele adlı geçici bir PHP dosyası yüklenir: klasörleri hostingin kendi diskinde tarar ve dosyaları toplu gönderir (FTP\'de her klasör ve dosya için ayrı bağlantı açmak yerine). Hostingde dosya oluşmaz; yardımcı iş bitince silinir. PHP\'nin okuyamadığı dosyalar otomatik olarak FTP ile alınır.</p></section>' +

      '<section class="fs"><h4>Veritabanı</h4><label class="field"><span>Yedekleme yöntemi</span><select name="dbMethod">' + DB_METHODS.map((x) => opt(x[0], x[1], h.dbMethod || '')).join('') + '</select></label>' +
      '<div class="note" data-when="dbMethod=php">' + icon('info') + '<div>Yedek sırasında web köküne rastgele adlı geçici bir PHP dosyası yüklenir. Veritabanı hostingde dosya oluşturmadan sıkıştırılarak NAS\'a akıtılır ve dosya hemen silinir. Her PHP hostingde çalışır.</div></div>' +
      '<div class="note" data-when="dbMethod=remote">' + icon('info') + '<div>NAS, hostingin MySQL sunucusuna doğrudan bağlanır. Panelde (cPanel: <b>Uzak MySQL</b>, Plesk: veritabanı <b>uzak erişim</b>) NAS\'ın internet IP adresine izin verin.</div></div>' +
      '<div class="note" data-when="dbMethod=ssh">' + icon('info') + '<div>Hostingde SSH erişimi varsa mysqldump çalıştırılır. Çıktı diske yazılmadan SSH üzerinden aktarılır. Bağlantı türü SFTP olmalı.</div></div>' +
      '<p class="hint" data-when="dbMethod=php">Yukarıdaki site adresi ve web kök klasörü kullanılır.</p>' +
      '<div class="grid" data-when="dbMethod!="><label class="field"><span>MySQL sunucusu <small data-when="dbMethod!=remote">(hostingden bakınca; genelde localhost)</small></span><input name="dbHost" class="mono" value="' + esc(h.dbHost || '') + '" placeholder="localhost"></label>' +
      '<label class="field"><span>MySQL portu</span><input type="number" name="dbPort" min="1" max="65535" value="' + esc(h.dbPort || 3306) + '"></label></div>' +
      '<div data-when="dbMethod!="><div class="row-between"><span class="lbl">Veritabanları</span><button type="button" class="btn btn-sm" data-act="wp">' + icon('search') + 'WordPress\'ten bul</button></div>' +
      '<div class="dbrows">' + dbs.map(dbRowHTML).join('') + '</div><div><button type="button" class="btn btn-sm" data-act="add-db">' + icon('plus') + 'Veritabanı ekle</button></div></div></section>' +

      '<section class="fs"><h4>Bağlantı testi</h4><div><button class="btn" data-act="test" type="button">' + icon('refresh') + 'Bağlantıyı test et</button></div><div class="test-result"></div></section>' +
      '<section class="fs"><label class="field"><span>Notlar <small>(isteğe bağlı)</small></span><input name="notes" value="' + esc(h.notes || '') + '"></label></section>' +
      '<datalist id="hs-webroots"></datalist><datalist id="hs-folders"></datalist></form>';
  }

  function readHosting(form, trust) {
    const F = (n) => form.elements.namedItem(n);
    return {
      name: F('name').value.trim(), protocol: F('protocol').value, host: F('host').value.trim(), port: parseInt(F('port').value, 10) || 0,
      user: F('user').value.trim(), password: F('password').value, rootDir: F('rootDir').value.trim(),
      dbMethod: F('dbMethod').value, siteUrl: F('siteUrl').value.trim(), webRoot: F('webRoot').value.trim(), ftpOnlyFiles: !F('fastFiles').checked,
      dbHost: F('dbHost').value.trim(), dbPort: parseInt(F('dbPort').value, 10) || 3306,
      databases: $$('.dbrow', form).map((r) => ({ name: $('[data-k=name]', r).value.trim(), user: $('[data-k=user]', r).value.trim(), password: $('[data-k=password]', r).value }))
        .filter((d) => d.name || d.user || d.password),
      notes: F('notes').value.trim(),
      tlsPin: trust.tlsPin || '', sitePin: trust.sitePin || '', hostKey: trust.hostKey || '',
    };
  }

  function fpFormat(fp) {
    return String(fp || '').toUpperCase().replace(/(..)(?!$)/g, '$1:');
  }
  function certTrustHTML(c, act, label) {
    return '<div class="note warn">' + icon('alert') + '<div><b>' + esc(label) + ' doğrulanamadı:</b> ' + esc(c.reason || '') +
      '<div class="kv kv-tight">' + kv('Sertifika', c.subject) + kv('Veren', c.issuer) + kv('Geçerlilik sonu', fmtDT(c.notAfter)) + '</div>' +
      '<div class="cell-sub mono fp">SHA-256 ' + esc(fpFormat(c.fingerprint)) + '</div>' +
      '<p class="hint">Paylaşımlı hostinglerde FTP sertifikası çoğunlukla sunucunun kendi adına düzenlenir (ör. server12.hostingfirmasi.com). Sertifika hosting firmanıza aitse güvenebilirsiniz; değişirse uygulama tekrar uyarır.</p>' +
      '<button class="btn btn-sm" data-act="' + act + '" data-fp="' + esc(c.fingerprint) + '" type="button">' + icon('shield') + 'Bu sertifikaya güven ve tekrar dene</button></div></div>';
  }

  function openHostingEditor(h, onSaved, autoTest) {
    const cur = h ? Object.assign({}, h) : { name: '', protocol: 'ftpes', host: '', port: 21, user: '', rootDir: '', dbMethod: 'php', siteUrl: '', webRoot: '', dbHost: 'localhost', dbPort: 3306, databases: [] };
    const trust = {};
    const m = openModal({
      title: h ? 'Hostingi düzenle' : 'Yeni hosting', size: 'lg', sticky: true, body: hostingFormHTML(cur),
      footer: '<span class="spacer"></span><button class="btn" data-close type="button">Kapat</button><button class="btn btn-primary" data-act="save" type="button">' + icon('check') + 'Kaydet</button>',
      onClose: () => { if (onSaved) onSaved(); },
    });
    const form = $('form', m.el);
    const err = $('.form-err', form);
    const out = $('.test-result', form);
    const F = (n) => form.elements.namedItem(n);
    const data = () => Object.assign(readHosting(form, trust), { id: h ? h.id : '' });
    applyWhen(form);
    form.addEventListener('change', (e) => {
      const t = e.target;
      if (t.name === 'protocol') {
        const p = F('port');
        if (!p.value || Object.values(PROTO_PORT).indexOf(+p.value) >= 0) p.value = PROTO_PORT[t.value];
        if (t.value !== 'sftp' && F('dbMethod').value === 'ssh') F('dbMethod').value = 'php';
      }
      if (t.name === 'dbMethod') {
        if (t.value === 'remote' && F('dbHost').value === 'localhost') F('dbHost').value = '';
        if (t.value !== 'remote' && !F('dbHost').value) F('dbHost').value = 'localhost';
        if (t.value === 'ssh' && F('protocol').value !== 'sftp') toast('SSH yöntemi için bağlantı türünü SFTP yapın', 'warn');
      }
      applyWhen(form);
    });
    form.addEventListener('keydown', (e) => { if (e.key === 'Enter' && e.target.tagName === 'INPUT') e.preventDefault(); });
    form.addEventListener('submit', (e) => e.preventDefault());

    const renderTest = (r) => {
      let html = '';
      if (r.ok) html += '<div class="form-ok">' + icon('check') + ' Bağlantı başarılı' + (r.steps && r.steps.some((s) => /^Veritabanı /.test(s.name)) ? ', veritabanlarına erişilebiliyor' : '') + '</div>';
      if (r.error) html += '<div class="form-err">' + icon('alert') + '<span>' + esc(r.error) + '</span></div>';
      if (r.certUntrusted && r.cert) html += certTrustHTML(r.cert, 'trust-cert', 'FTP sunucusunun TLS sertifikası');
      if (r.siteCertUntrusted && r.siteCert) html += certTrustHTML(r.siteCert, 'trust-site', 'Sitenin HTTPS sertifikası');
      if (r.steps && r.steps.length) {
        html += '<ul class="steps-list">' + r.steps.map((s) => '<li class="' + (s.ok ? 'ok' : 'fail') + '">' + icon(s.ok ? 'check' : 'x') + '<div><b>' + esc(s.name) + '</b><div class="muted">' + esc(s.detail) + '</div></div></li>').join('') + '</ul>';
      }
      if (r.hostKey) {
        trust.hostKey = r.hostKey;
        html += '<p class="hint">SFTP sunucu anahtarı: <span class="mono">' + esc(r.hostKeyFingerprint) + '</span> ' + (r.hostKeySaved ? '(kaydedildi)' : '(kaydedince saklanır)') + '</p>';
      }
      if (r.noDatabases) html += '<div class="note">' + icon('info') + '<div>Veritabanı henüz eklenmedi. <b>WordPress\'ten bul</b> ile otomatik doldurabilir ya da elle ekleyebilirsiniz; sonra tekrar test edin.</div></div>';
      if (r.home) html += '<p class="hint">Giriş klasörü: <span class="mono">' + esc(r.home) + '</span>' + (r.root && r.root !== r.home ? ' · yedek kökü: <span class="mono">' + esc(r.root) + '</span>' : '') + '</p>';
      out.innerHTML = html;
      if (r.webRoots && r.webRoots.length) {
        $('#hs-webroots', form).innerHTML = r.webRoots.map((w) => '<option value="' + esc(w) + '">').join('');
        if (!F('webRoot').value) F('webRoot').value = r.webRoots[0];
        // a likely site address for the fast mode (the next test checks it)
        if (!F('siteUrl').value && /[a-z]/i.test(F('host').value) && F('host').value.indexOf('.') > 0) {
          F('siteUrl').value = 'https://' + F('host').value.trim().replace(/^(ftp|ftps|sftp)\./i, '');
          out.insertAdjacentHTML('beforeend', '<div class="note">' + icon('info') + '<div>Hızlı mod için site adresi <b>' + esc(F('siteUrl').value) + '</b> önerildi. Doğruysa <b>Bağlantıyı test et</b> ile tekrar deneyin.</div></div>');
        }
      }
      if (r.folders) $('#hs-folders', form).innerHTML = r.folders.map((f) => '<option value="' + esc(f) + '">').join('');
    };
    const runTest = async () => {
      const btn = $('[data-act=test]', form);
      err.hidden = true;
      out.innerHTML = '<p class="muted">Test ediliyor…' + (F('dbMethod').value === 'php' ? ' (veritabanı testi için yardımcı dosya yüklenip silinir)' : '') + '</p>';
      try {
        const r = await busy(btn, () => api('POST', '/api/hostings/test', Object.assign(data(), { trustCert: trust.tlsPin || '', trustSite: trust.sitePin || '' })));
        renderTest(r);
      } catch (ex) {
        out.innerHTML = '<div class="form-err">' + icon('alert') + '<span>' + esc(ex.message) + '</span></div>';
      }
    };
    const findWP = async (btn) => {
      try {
        const r = await busy(btn, () => api('POST', '/api/hostings/wpconfig', Object.assign(data(), { trustCert: trust.tlsPin || '' })));
        if (!r.found) { toast('wp-config.php bulunamadı. Web kök klasörünü kontrol edin.', 'warn'); return; }
        let row = $$('.dbrow', form).find((x) => $('[data-k=name]', x).value.trim() === r.name) || $$('.dbrow', form).find((x) => !$('[data-k=name]', x).value.trim());
        if (!row) {
          $('.dbrows', form).insertAdjacentHTML('beforeend', dbRowHTML({}));
          row = $$('.dbrow', form).pop();
        }
        $('[data-k=name]', row).value = r.name;
        $('[data-k=user]', row).value = r.user;
        $('[data-k=password]', row).value = r.password;
        if (F('dbMethod').value !== 'remote') {
          F('dbHost').value = r.host || 'localhost';
          if (r.port) F('dbPort').value = r.port;
        }
        if (!F('webRoot').value) F('webRoot').value = r.webRoot;
        toast('WordPress veritabanı bilgileri alındı: ' + r.path);
      } catch (ex) { toast(ex.message, 'err'); }
    };
    const save = async (btn) => {
      err.hidden = true;
      try {
        const body = data();
        const r = await busy(btn, () => (h ? api('PUT', '/api/hostings/' + encodeURIComponent(h.id), body) : api('POST', '/api/hostings', body)));
        toast(h ? 'Hosting güncellendi' : 'Hosting eklendi');
        m.close(true);
        if (!h && !r.jobIds.length && await confirmBox('<b>' + esc(r.name) + '</b> için zamanlanmış bir yedekleme görevi oluşturulsun mu?', { ok: 'Görev oluştur' })) {
          openHostingJobEditor(null, { hostingId: r.id }, onSaved);
        }
      } catch (ex) {
        err.innerHTML = icon('alert') + '<span>' + esc(ex.message) + '</span>';
        err.hidden = false;
        m.wrap.scrollTop = 0;
      }
    };
    m.el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      switch (b.dataset.act) {
        case 'test': await runTest(); break;
        case 'trust-cert': trust.tlsPin = b.dataset.fp; await runTest(); break;
        case 'trust-site': trust.sitePin = b.dataset.fp; await runTest(); break;
        case 'add-db': $('.dbrows', form).insertAdjacentHTML('beforeend', dbRowHTML({})); break;
        case 'del-db':
          b.closest('.dbrow').remove();
          if (!$('.dbrow', form)) $('.dbrows', form).insertAdjacentHTML('beforeend', dbRowHTML({}));
          break;
        case 'wp': await findWP(b); break;
        case 'save': await save(b); break;
      }
    });
    if (autoTest) runTest();
  }

  // Schedule rows (shared shape with the script job editor).
  function attachSchedEditor(form, initial) {
    let scheds = (initial || []).map((s) => Object.assign({}, s));
    const box = $('.scheds', form);
    const collect = () => $$('.sched', box).map(readSched);
    let pvTimer = null;
    const preview = () => {
      clearTimeout(pvTimer);
      pvTimer = setTimeout(async () => {
        const list = collect();
        const pv = $('.sched-preview', form);
        if (!list.length) { pv.textContent = ''; return; }
        try {
          const r = await api('POST', '/api/schedule/preview', { schedules: list });
          $$('.sched', box).forEach((row, i) => {
            const it = r.items[i] || {};
            row.classList.toggle('invalid', !!it.error);
            const e = $('.sched-err', row);
            e.hidden = !it.error;
            e.textContent = it.error || '';
          });
          pv.innerHTML = r.next.length ? icon('clock') + ' Sonraki çalışmalar: ' + r.next.map((t) => esc(dayLabel(t))).join(' · ') + ' <span class="muted">(' + esc(r.timezone) + ')</span>' : '';
        } catch (ex) { pv.textContent = ''; }
      }, 300);
    };
    const render = () => {
      box.innerHTML = scheds.length ? scheds.map(schedRowHTML).join('') : '<p class="hint">Zamanlama yok: görev sadece elle çalıştırılır.</p>';
      preview();
    };
    form.addEventListener('change', (e) => {
      const t = e.target;
      if (t.dataset.k === 'type') {
        const i = +t.closest('.sched').dataset.i;
        scheds = collect();
        const s = { type: t.value, time: scheds[i].time || '03:00' };
        if (s.type === 'weekly') s.days = [1, 2, 3, 4, 5];
        if (s.type === 'monthly') s.day = 1;
        if (s.type === 'hourly') { s.every = 6; s.minute = 0; }
        if (s.type === 'minutes') s.every = 30;
        if (s.type === 'cron') s.expr = '0 3 * * *';
        scheds[i] = s;
        render();
        return;
      }
      if (t.closest('.sched')) preview();
    });
    form.addEventListener('input', (e) => { if (e.target.closest('.sched')) preview(); });
    form.addEventListener('click', (e) => {
      const b = e.target.closest('[data-act=add-sched],[data-act=del-sched]');
      if (!b) return;
      scheds = collect();
      if (b.dataset.act === 'add-sched') scheds.push({ type: 'daily', time: '03:00' });
      else scheds.splice(+b.closest('.sched').dataset.i, 1);
      render();
    });
    render();
    return { collect };
  }

  function hostingJobFormHTML(j, hostings) {
    return '<form class="jf" autocomplete="off" novalidate><div class="form-err" hidden></div>' +
      '<section class="fs"><h4>Genel</h4><div class="grid">' +
      '<label class="field"><span>Görev adı</span><input name="name" value="' + esc(j.name) + '" maxlength="80"></label>' +
      '<label class="field"><span>Hosting</span><select name="hostingId">' + hostings.map((h) => opt(h.id, h.name + ' — ' + h.user + '@' + h.host, j.hostingId)).join('') + '</select></label></div>' +
      chk('enabled', j.enabled, 'Görev etkin (zamanlamaya göre otomatik çalışır)') + '</section>' +
      '<section class="fs"><h4>Ne yedeklenecek?</h4>' +
      chk('hostingFiles', j.hostingFiles, '<b>Dosyalar</b> — FTP/SFTP ile okunur, zip NAS\'ta oluşturulur') +
      '<div class="grid" data-when="hostingFiles"><label class="field"><span>Klasörler <small>(yedek köküne göre, her satıra bir tane; / = hepsi)</small></span><textarea name="hostingPaths" class="mono" rows="5">' +
      esc((j.hostingPaths && j.hostingPaths.length ? j.hostingPaths : ['/']).join('\n')) + '</textarea></label>' +
      '<label class="field"><span>Hariç tutulacaklar <small>(her satıra bir tane)</small></span><textarea name="hostingExclude" class="mono" rows="5">' + esc((j.hostingExclude || []).join('\n')) + '</textarea>' +
      '<small><code>error_log</code>, <code>*.log</code>: her yerde bu ad · <code>wp-content/cache</code>: bu klasör her yerde · <code>/tmp</code>: yalnızca kökteki</small></label></div>' +
      chk('reuse', !j.hostingNoReuse, 'Değişmeyen dosyaları önceki yedekten kopyala <small class="muted">(yalnızca yeni ve değişen dosyalar indirilir; arşiv yine tam olur)</small>', { when: 'hostingFiles' }) +
      '<div class="hj-dbs"></div>' +
      '<label class="field"><span>Sıkıştırma</span><select name="zipLevel">' + opt('fast', 'Hızlı (önerilen)', j.zipLevel) + opt('normal', 'Normal (biraz daha küçük, daha yavaş)', j.zipLevel) +
      opt('store', 'Sıkıştırmasız (en hızlı)', j.zipLevel) + '</select><small>Resim, video, zip gibi zaten sıkıştırılmış dosyalar her zaman olduğu gibi saklanır. Veritabanları her zaman sıkıştırılır.</small></label></section>' +
      '<section class="fs"><h4>Zamanlama</h4><div class="scheds"></div><div><button type="button" class="btn btn-sm" data-act="add-sched">' + icon('plus') + 'Zaman ekle</button></div><div class="sched-preview hint"></div></section>' +
      '<section class="fs"><h4>NAS\'taki hedef klasör</h4><label class="field"><span>Klasör</span><div class="input-btn"><input name="destDir" class="mono" value="' + esc(j.destDir) + '"><button type="button" class="btn" data-act="pick">' + icon('folder') + 'Seç</button></div></label>' +
      chk('datedFolder', j.datedFolder, 'Her yedek için tarihli alt klasör oluştur') +
      '<label class="field inline"><span>En fazla</span><input type="number" name="keepRuns" min="0" max="10000" value="' + esc(j.keepRuns) + '"><span>yedek sakla <small class="muted">(0 = hepsi; daha eskiler başarılı yedekten sonra silinir)</small></span></label></section>' +
      '<section class="fs"><h4>Bildirim ve gelişmiş</h4>' + chk('notifyOnFail', j.notifyOnFail, 'Başarısız olursa bildirim gönder') + chk('notifyOnSuccess', j.notifyOnSuccess, 'Başarılı olunca da bildirim gönder') +
      '<div class="grid"><label class="field"><span>Bağlantı hatasında tekrar dene</span><select name="retries">' + [0, 1, 2, 3, 5].map((n) => opt(n, n ? n + ' kez' : 'Deneme', j.retries)).join('') + '</select></label>' +
      '<label class="field"><span>Zaman aşımı (dakika)</span><input type="number" name="timeoutMin" min="0" max="10080" value="' + esc(j.timeoutMin) + '"><small>0 = sınırsız</small></label></div></section></form>';
  }

  function hjDBsHTML(h, sel) {
    if (!h || !h.dbMethod || !h.databases.length) {
      return '<p class="hint">' + icon('info') + ' Bu hostingde veritabanı tanımlı değil; hosting ayarlarından ekleyebilirsiniz.</p>';
    }
    const all = !sel || !sel.length ? false : sel[0] === '*';
    const on = (n) => all || (sel || []).some((x) => x.toLowerCase() === n.toLowerCase());
    return chk('dbsOn', all || (sel || []).length > 0, '<b>Veritabanları</b> — ' + esc(DB_METHOD_NAME[h.dbMethod]) + ' ile, her biri ayrı zip') +
      '<div class="chips db-chips" data-when="dbsOn">' + h.databases.map((d) => '<label class="chip"><input type="checkbox" data-db="' + esc(d.name) + '"' + (on(d.name) ? ' checked' : '') + '><span>' + esc(d.name) + '</span></label>').join('') + '</div>';
  }

  async function openHostingJobEditor(id, opts, onSaved) {
    opts = opts || {};
    let hostings;
    let defaults;
    let job;
    try {
      [hostings, defaults] = await Promise.all([api('GET', '/api/hostings'), getDefaults()]);
      if (!hostings.length) {
        toast('Önce bir hosting ekleyin', 'warn');
        location.hash = '#/hostingler?yeni=1';
        return;
      }
      if (id) {
        job = await api('GET', '/api/jobs/' + encodeURIComponent(id));
        if (opts.copy) {
          job.id = '';
          job.name += ' (kopya)';
          job.enabled = false;
        }
      } else {
        const h = hostings.find((x) => x.id === opts.hostingId) || hostings[0];
        job = {
          id: '', kind: 'hosting', name: h.name + ' yedeği', enabled: true, hostingId: h.id, hostingFiles: true, hostingPaths: ['/'], hostingExclude: DEFAULT_EXCLUDES.slice(),
          hostingDbs: h.dbMethod ? ['*'] : [], zipLevel: 'fast', schedules: [{ type: 'daily', time: '02:30' }],
          destDir: (defaults.destBase || '') + '/Hosting/' + slug(h.name), datedFolder: true, keepRuns: 14,
          notifyOnFail: true, notifyOnSuccess: false, retries: 2, timeoutMin: 360,
        };
      }
    } catch (ex) {
      toast(ex.message, 'err');
      return;
    }
    const editing = !!(id && !opts.copy);
    const m = openModal({
      title: editing ? 'Hosting yedeği görevi' : 'Yeni hosting yedeği', size: 'lg', sticky: true, body: hostingJobFormHTML(job, hostings),
      footer: (editing ? '<button class="btn" data-act="save-run" type="button">' + icon('play') + 'Kaydet ve yedekle</button>' : '') +
        '<span class="spacer"></span><button class="btn" data-close type="button">Vazgeç</button><button class="btn btn-primary" data-act="save" type="button">' + icon('check') + 'Kaydet</button>',
    });
    const form = $('form', m.el);
    const err = $('.form-err', form);
    const F = (n) => form.elements.namedItem(n);
    const sched = attachSchedEditor(form, job.schedules || []);
    const renderDBs = (sel) => {
      const h = hostings.find((x) => x.id === F('hostingId').value);
      $('.hj-dbs', form).innerHTML = hjDBsHTML(h, sel);
      applyWhen(form);
    };
    renderDBs(job.hostingDbs);
    applyWhen(form);
    form.addEventListener('change', (e) => {
      if (e.target.name === 'hostingId') renderDBs(['*']);
      applyWhen(form);
    });
    form.addEventListener('keydown', (e) => { if (e.key === 'Enter' && e.target.tagName === 'INPUT') e.preventDefault(); });
    form.addEventListener('submit', (e) => e.preventDefault());
    const read = () => {
      const lines = (n) => F(n).value.split('\n').map((s) => s.trim()).filter(Boolean);
      const boxes = $$('[data-db]', form);
      const picked = boxes.filter((c) => c.checked).map((c) => c.dataset.db);
      let dbs = [];
      if (F('dbsOn') && F('dbsOn').checked) dbs = picked.length === boxes.length ? ['*'] : picked;
      return {
        kind: 'hosting', name: F('name').value.trim(), enabled: F('enabled').checked, hostingId: F('hostingId').value,
        hostingFiles: F('hostingFiles').checked, hostingPaths: lines('hostingPaths'), hostingExclude: lines('hostingExclude'), hostingDbs: dbs, hostingNoReuse: !F('reuse').checked,
        zipLevel: F('zipLevel').value, schedules: sched.collect(), destDir: F('destDir').value.trim(), datedFolder: F('datedFolder').checked,
        keepRuns: parseInt(F('keepRuns').value, 10) || 0, notifyOnFail: F('notifyOnFail').checked, notifyOnSuccess: F('notifyOnSuccess').checked,
        retries: parseInt(F('retries').value, 10) || 0, timeoutMin: parseInt(F('timeoutMin').value, 10) || 0,
      };
    };
    const save = async (btn, runAfter) => {
      err.hidden = true;
      try {
        const data = read();
        const saved = await busy(btn, () => (editing ? api('PUT', '/api/jobs/' + encodeURIComponent(id), data) : api('POST', '/api/jobs', data)));
        m.close(true);
        toast(editing ? 'Görev güncellendi' : 'Hosting yedeği görevi oluşturuldu');
        if (runAfter) {
          try {
            const r = await api('POST', '/api/jobs/' + encodeURIComponent(saved.id) + '/run');
            openRunDetail(r.runId, onSaved);
          } catch (ex) { toast(ex.message, 'err'); }
        }
        if (onSaved) onSaved();
      } catch (ex) {
        err.innerHTML = icon('alert') + '<span>' + esc(ex.message) + '</span>';
        err.hidden = false;
        m.wrap.scrollTop = 0;
      }
    };
    m.el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      switch (b.dataset.act) {
        case 'pick': {
          const p = await pickFolder(F('destDir').value.trim() || defaults.destBase);
          if (p) F('destDir').value = p;
          break;
        }
        case 'save': await save(b, false); break;
        case 'save-run': await save(b, true); break;
      }
    });
  }

  // ---------------------------------------------------------------------------
  // History
  // ---------------------------------------------------------------------------
  ROUTES.gecmis = async function (page, q, gen) {
    const jobs = await api('GET', '/api/jobs');
    if (!alive(gen)) return;
    const filt = { job: q.get('gorev') || '', status: q.get('durum') || '' };
    let items = [];
    let active = [];
    let total = 0;
    page.innerHTML = '<div class="filters"><select data-f="job"><option value="">Tüm görevler</option>' + jobs.map((j) => opt(j.id, j.name, filt.job)).join('') + '</select>' +
      '<select data-f="status"><option value="">Tüm durumlar</option>' + ['success', 'failed', 'timeout', 'cancelled', 'skipped'].map((s) => opt(s, ST[s][0], filt.status)).join('') + '</select>' +
      '<button class="btn" data-act="reload" type="button">' + icon('refresh') + 'Yenile</button></div><div class="hist"></div>';
    const box = $('.hist', page);
    const fetchRuns = async (limit, offset) => api('GET', '/api/runs?limit=' + limit + '&offset=' + offset + '&job=' + encodeURIComponent(filt.job) + '&status=' + encodeURIComponent(filt.status));
    const render = () => {
      if (!items.length && !active.length) {
        box.innerHTML = '<div class="card">' + emptyHTML('history', 'Kayıt yok', 'Seçili filtreye uyan çalıştırma bulunamadı.') + '</div>';
        return;
      }
      let html = '<div class="card card-flush"><div class="tbl-wrap"><table class="tbl"><thead><tr><th>Başlangıç</th><th>Görev</th><th>Tetik</th><th>Süre</th><th>Durum</th><th>Dosyalar</th><th></th></tr></thead><tbody>';
      html += active.map((a) => '<tr class="click" data-act="detail" data-id="' + esc(a.run.id) + '"><td class="nowrap">' + esc(dayLabel(a.run.start)) + '</td><td><div class="cell-main">' + esc(a.run.jobName) +
        '</div><div class="cell-sub">' + esc(a.run.serverName) + '</div></td><td>' + (a.run.trigger === 'manual' ? 'Elle' : 'Zamanlanmış') + '</td><td>' + fmtDur(durSec(a.run.start)) + '</td><td>' + badge(a.run.status) +
        '<div class="cell-sub">' + esc(PHASE[a.progress.phase] || '') + '</div></td><td>' + (a.progress.bytesTotal ? fmtBytes(a.progress.bytesDone) + ' / ' + fmtBytes(a.progress.bytesTotal) : '') + '</td><td class="right">' + icon('chev') + '</td></tr>').join('');
      html += items.map((r) => '<tr class="click" data-act="detail" data-id="' + esc(r.id) + '"><td class="nowrap">' + esc(dayLabel(r.start)) + '<div class="cell-sub">' + esc(relTime(r.start)) + '</div></td><td><div class="cell-main">' + esc(r.jobName) +
        '</div><div class="cell-sub">' + esc(r.serverName) + '</div></td><td>' + (r.trigger === 'manual' ? 'Elle' : 'Zamanlanmış') + '</td><td class="nowrap">' + (r.end ? fmtDur(durSec(r.start, r.end)) : '—') + '</td><td>' + badge(r.status) +
        (r.error ? '<div class="cell-sub" title="' + esc(r.error) + '">' + esc(r.error.length > 70 ? r.error.slice(0, 70) + '…' : r.error) + '</div>' : '') + '</td><td class="nowrap">' + (r.bytes ? fmtBytes(r.bytes) : '—') +
        (r.skippedFiles ? '<div class="cell-sub">' + r.skippedFiles + ' atlandı</div>' : '') + '</td><td class="right">' + icon('chev') + '</td></tr>').join('');
      html += '</tbody></table></div>' + (items.length < total ? '<div class="more"><button class="btn" data-act="more" type="button">Daha fazla göster (' + (total - items.length) + ')</button></div>' : '') + '</div>';
      box.innerHTML = html;
    };
    const reload = async () => {
      const r = await fetchRuns(Math.max(50, items.length), 0);
      if (!alive(gen)) return;
      items = r.items;
      active = r.active;
      total = r.total;
      render();
    };
    page.onchange = (e) => {
      const f = e.target.dataset.f;
      if (!f) return;
      filt[f] = e.target.value;
      items = [];
      reload().catch((ex) => toast(ex.message, 'err'));
    };
    page.onclick = async (e) => {
      if (await handleCommonActions(e, reload)) return;
      const b = e.target.closest('[data-act]');
      if (!b) return;
      if (b.dataset.act === 'reload') reload().catch((ex) => toast(ex.message, 'err'));
      if (b.dataset.act === 'more') {
        try {
          const r = await busy(b, () => fetchRuns(50, items.length));
          items = items.concat(r.items);
          total = r.total;
          render();
        } catch (ex) { toast(ex.message, 'err'); }
      }
    };
    await reload();
    every(reload, () => (active.length ? 3000 : 15000), gen);
  };

  // ---------------------------------------------------------------------------
  // Run detail (live log)
  // ---------------------------------------------------------------------------
  function openRunDetail(id, onChange) {
    let alive2 = true;
    let offset = 0;
    let timer = null;
    let wasActive = false;
    const m = openModal({
      title: 'Çalıştırma ayrıntısı', size: 'lg',
      body: '<div class="rd-head"><p class="muted">Yükleniyor…</p></div><div class="rd-files"></div><div class="log-h"><h4>Log</h4><span class="muted rd-logstate"></span></div><pre class="logbox"></pre>',
      footer: '<a class="btn" href="/api/runs/' + encodeURIComponent(id) + '/log/download">' + icon('download') + 'Logu indir</a><button class="btn btn-danger-soft" data-act="cancel" data-id="' + esc(id) + '" hidden type="button">' + icon('stop') + 'Durdur</button><span class="spacer"></span><button class="btn btn-primary" data-close type="button">Kapat</button>',
      onClose: () => {
        alive2 = false;
        clearTimeout(timer);
        if (wasActive && onChange) onChange().catch(() => {});
      },
    });
    const head = $('.rd-head', m.el);
    const filesEl = $('.rd-files', m.el);
    const logEl = $('.logbox', m.el);
    const logState = $('.rd-logstate', m.el);
    m.el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act=cancel]');
      if (!b) return;
      if (!(await confirmBox('Çalışan görev durdurulsun mu?', { ok: 'Durdur', danger: true }))) return;
      try {
        await api('POST', '/api/runs/' + encodeURIComponent(id) + '/cancel');
        toast('Durdurma isteği gönderildi', 'warn');
      } catch (ex) { toast(ex.message, 'err'); }
    });
    const renderHead = (d) => {
      const r = d.run;
      const p = d.progress;
      let html = '<div class="row-between"><div><div class="cell-main">' + esc(r.jobName) + '</div><div class="cell-sub">' + esc(r.serverName) + ' · ' + esc(r.id) + '</div></div>' + badge(r.status) + '</div><div class="kv">' +
        kv('Başlangıç', fmtDT(r.start, true)) + kv('Bitiş', r.end ? fmtDT(r.end, true) : '—') + kv('Süre', fmtDur(durSec(r.start, r.end))) +
        kv('Tetikleyen', r.trigger === 'manual' ? 'Elle' : 'Zamanlama') + kv('Çıkış kodu', r.exitCode === undefined || r.exitCode === null ? '—' : String(r.exitCode)) +
        kv('İndirilen', (r.files ? r.files.length : 0) + ' dosya · ' + fmtBytes(r.bytes)) + (r.skippedFiles ? kv('Atlanan', r.skippedFiles + ' dosya (önceden indirilmiş)') : '') +
        (r.destPath ? '<div class="kv-wide"><span>Hedef klasör</span><b class="mono">' + esc(r.destPath) + '</b></div>' : '') + '</div>';
      if (r.error) html += '<div class="' + (r.status === 'success' ? 'note warn' : 'form-err') + '">' + icon('alert') + '<span>' + esc(r.error) + '</span></div>';
      if (d.active && p) {
        html += '<div class="live"><div class="live-phase">' + esc(PHASE[p.phase] || p.phase) + (p.phase === 'downloading' && p.file ? ' · ' + p.fileIndex + '/' + p.fileCount + ' · ' + esc(p.file) : '') + collectingText(p) + '</div>' +
          (p.phase === 'downloading' && p.bytesTotal ? '<div class="bar"><i data-w="' + pct(p.bytesDone, p.bytesTotal) + '"></i></div><div class="live-sub">' + fmtBytes(p.bytesDone) + ' / ' + fmtBytes(p.bytesTotal) +
            (p.speed > 0 ? ' · ' + fmtBytes(p.speed) + '/sn' : '') + '</div>' : '<div class="bar indet"><i></i></div>') + '</div>';
      }
      head.innerHTML = html;
      applyWidths(head);
      if (r.files && r.files.length) {
        filesEl.innerHTML = '<div class="log-h"><h4>İndirilen dosyalar</h4></div><div class="files"><table class="tbl"><tbody>' +
          r.files.map((f) => '<tr><td class="mono">' + esc(r.destPath && f.local.indexOf(r.destPath + '/') === 0 ? f.local.slice(r.destPath.length + 1) : f.local) +
            '<div class="cell-sub mono">' + icon('server') + ' ' + esc(f.remote) + '</div></td><td class="right nowrap">' + fmtBytes(f.size) + '</td></tr>').join('') + '</tbody></table></div>';
      } else {
        filesEl.innerHTML = '';
      }
      $('[data-act=cancel]', m.el).hidden = !d.active;
    };
    const poll = async () => {
      if (!alive2) return;
      try {
        const d = await api('GET', '/api/runs/' + encodeURIComponent(id));
        if (!alive2) return;
        if (d.active) wasActive = true;
        renderHead(d);
        const l = await api('GET', '/api/runs/' + encodeURIComponent(id) + '/log?offset=' + offset);
        if (!alive2) return;
        if (l.text) {
          const atBottom = logEl.scrollHeight - logEl.scrollTop - logEl.clientHeight < 40;
          if (offset === 0 && l.truncated) logEl.textContent = '… (log uzun, son kısmı gösteriliyor — tamamı için "Logu indir")\n';
          logEl.textContent += l.text;
          if (atBottom || offset === 0) logEl.scrollTop = logEl.scrollHeight;
        }
        offset = l.offset;
        logState.textContent = d.active ? 'canlı' : '';
        if (d.active) timer = setTimeout(poll, 1500);
        else if (!logEl.textContent) logEl.textContent = '(log yok)';
      } catch (ex) {
        head.innerHTML = '<div class="form-err">' + icon('alert') + '<span>' + esc(ex.message) + '</span></div>';
      }
    };
    poll();
  }

  // ---------------------------------------------------------------------------
  // Settings
  // ---------------------------------------------------------------------------
  const CHAT_TYPES = { private: 'Kişi', group: 'Grup', supergroup: 'Grup', channel: 'Kanal' };
  // Last notification attempt of a channel (kept in memory since app start).
  function deliveryHTML(d) {
    if (!d) return '';
    return '<div class="dl ' + (d.ok ? 'dl-ok' : 'dl-fail') + '">' + icon(d.ok ? 'check' : 'alert') + '<div><b>Son gönderim ' + esc(fmtDT(d.at, true)) + ': ' +
      (d.ok ? 'iletildi' : 'iletilemedi') + '</b><div class="muted">' + esc(d.subject) + '</div>' + (d.error ? '<div>' + esc(d.error) + '</div>' : '') + '</div></div>';
  }
  async function refreshDelivery(page) {
    try {
      const s = await api('GET', '/api/settings');
      $$('.delivery[data-ch]', page).forEach((el) => { el.innerHTML = deliveryHTML(s.lastDelivery && s.lastDelivery[el.dataset.ch]); });
    } catch (e) { /* not important */ }
  }

  const TZS = ['Europe/Istanbul', 'Europe/Berlin', 'Europe/Vienna', 'Europe/Zurich', 'Europe/Amsterdam', 'Europe/Brussels', 'Europe/Paris', 'Europe/London', 'Europe/Athens', 'Europe/Moscow', 'Asia/Dubai', 'Asia/Baku', 'America/New_York', 'UTC'];

  ROUTES.ayarlar = async function (page, q, gen) {
    const s = await api('GET', '/api/settings');
    if (!alive(gen)) return;
    const e = s.email || {};
    const t = s.telegram || {};
    page.innerHTML = '<form class="settings" id="sf" novalidate autocomplete="off">' +
      '<div class="card"><div class="card-h"><h3>' + icon('sliders') + 'Genel</h3></div><div class="grid">' +
      '<label class="field"><span>Saat dilimi</span><input name="timezone" list="tzlist" value="' + esc(s.timezone) + '" placeholder="NAS sistem saati"><small>Zamanlamalar bu saat dilimine göre çalışır. Şu an: ' + esc(s.timezoneName) + '</small></label>' +
      '<label class="field"><span>Aynı anda en fazla çalışan görev</span><input type="number" name="maxConcurrent" min="1" max="8" value="' + esc(s.maxConcurrent) + '"><small>Fazlası sırada bekler.</small></label>' +
      '<label class="field"><span>NAS\'ta boş bırakılacak alan (GB)</span><input type="number" step="0.5" min="0" name="minFreeGB" value="' + esc(s.minFreeGB) + '"><small>İndirme bu sınırın altına düşürecekse yapılmaz.</small></label>' +
      '<label class="field"><span>Geçmiş saklama süresi (gün)</span><input type="number" min="1" max="3650" name="historyDays" value="' + esc(s.historyDays) + '"></label>' +
      '<label class="field"><span>Sunucu erişim kontrolü (dakika)</span><input type="number" min="0" max="1440" name="healthIntervalMin" value="' + esc(s.healthIntervalMin) + '"><small>0 = kapalı</small></label>' +
      '<div class="field"><span>&nbsp;</span>' + chk('notifyHealth', s.notifyHealth, 'Sunucuya ulaşılamadığında ve tekrar ulaşıldığında bildir') + '</div></div></div>' +

      '<div class="card"><div class="card-h"><h3>' + icon('mail') + 'E-posta bildirimi</h3><button class="btn btn-sm" data-act="test-email" type="button">' + icon('send') + 'Test e-postası</button></div>' +
      chk('email.enabled', e.enabled, 'E-posta bildirimlerini etkinleştir') + '<div class="grid">' +
      '<label class="field"><span>SMTP sunucusu</span><input name="email.host" class="mono" value="' + esc(e.host) + '" placeholder="smtp.gmail.com"></label>' +
      '<div class="grid"><label class="field"><span>Port</span><input type="number" name="email.port" value="' + esc(e.port || 587) + '"></label>' +
      '<label class="field"><span>Güvenlik</span><select name="email.security">' + opt('starttls', 'STARTTLS (587)', e.security) + opt('tls', 'SSL/TLS (465)', e.security) + opt('none', 'Yok (25)', e.security) + '</select></label></div>' +
      '<label class="field"><span>Kullanıcı adı</span><input name="email.username" value="' + esc(e.username) + '" autocomplete="off"></label>' +
      '<label class="field"><span>Parola</span><input type="password" name="email.password" autocomplete="new-password" placeholder="' + (s.hasEmailPassword ? 'Kayıtlı (değiştirmek için yazın)' : '') + '"><small>Gmail / Microsoft 365 için "uygulama parolası" gerekebilir.</small></label>' +
      '<label class="field"><span>Gönderen adresi</span><input name="email.from" value="' + esc(e.from) + '" placeholder="boş = kullanıcı adı"></label>' +
      '<label class="field"><span>Alıcılar</span><input name="email.to" value="' + esc(e.to) + '" placeholder="ornek@firma.com, ikinci@firma.com"></label></div>' +
      '<div class="delivery" data-ch="email">' + deliveryHTML(s.lastDelivery && s.lastDelivery.email) + '</div></div>' +

      '<div class="card"><div class="card-h"><h3>' + icon('send') + 'Telegram bildirimi</h3><button class="btn btn-sm" data-act="test-telegram" type="button">' + icon('send') + 'Test mesajı</button></div>' +
      chk('telegram.enabled', t.enabled, 'Telegram bildirimlerini etkinleştir') + '<div class="grid">' +
      '<label class="field"><span>Bot token</span><input type="password" name="telegram.botToken" class="mono" autocomplete="new-password" placeholder="' + (s.hasBotToken ? 'Kayıtlı (değiştirmek için yazın)' : '123456789:AAH…') + '"></label>' +
      '<label class="field"><span>Chat ID <small>(bildirimin gideceği kişi veya grup)</small></span><div class="input-btn"><input name="telegram.chatId" class="mono" value="' + esc(t.chatId) + '" placeholder="örn. 123456789"><button type="button" class="btn" data-act="tg-chats">' + icon('search') + 'Chat ID\'yi bul</button></div></label></div>' +
      '<div class="tg-chats" hidden></div>' +
      '<ol class="steps hint"><li>Telegram\'da <b>@BotFather</b> ile bot oluşturun ve verdiği token\'ı yukarı yapıştırın.</li>' +
      '<li>Botunuzun sohbetini açıp <b>Başlat</b>\'a basın. Grup için botu gruba ekleyip grupta bir mesaj yazın.</li>' +
      '<li><b>Chat ID\'yi bul</b> ile listeden kendinizi veya grubu seçin, <b>Test mesajı</b> gönderin ve ayarları kaydedin.</li></ol>' +
      '<div class="delivery" data-ch="telegram">' + deliveryHTML(s.lastDelivery && s.lastDelivery.telegram) + '</div></div>' +
      '<div class="sticky-save"><button class="btn btn-primary" data-act="save" type="button">' + icon('check') + 'Ayarları kaydet</button></div></form>' +

      '<div class="card"><div class="card-h"><h3>' + icon('shield') + 'Uygulama parolası</h3></div><form id="pf" class="grid-3" novalidate autocomplete="off">' +
      '<label class="field"><span>Mevcut parola</span><input type="password" name="cur" autocomplete="current-password"></label>' +
      '<label class="field"><span>Yeni parola</span><input type="password" name="p1" autocomplete="new-password" minlength="8"></label>' +
      '<label class="field"><span>Yeni parola (tekrar)</span><input type="password" name="p2" autocomplete="new-password" minlength="8"></label></form>' +
      '<div><button class="btn" data-act="pw" type="button">Parolayı değiştir</button></div></div>' +

      '<div class="card"><div class="card-h"><h3>' + icon('info') + 'Hakkında</h3></div><div class="kv">' + kv('Sürüm', s.version) + kv('Veri klasörü', s.dataDir) + kv('Uygulama anahtarı', s.appKeyFingerprint) + kv('Saat dilimi', s.timezoneName) + '</div></div>' +
      '<datalist id="tzlist">' + TZS.map((z) => '<option value="' + z + '">').join('') + '</datalist>';

    const form = $('#sf', page);
    const F = (n) => form.elements.namedItem(n);
    const read = () => ({
      timezone: F('timezone').value.trim(), maxConcurrent: parseInt(F('maxConcurrent').value, 10) || 1, minFreeGB: parseFloat(F('minFreeGB').value) || 0,
      historyDays: parseInt(F('historyDays').value, 10) || 90, healthIntervalMin: parseInt(F('healthIntervalMin').value, 10) || 0, notifyHealth: F('notifyHealth').checked,
      email: {
        enabled: F('email.enabled').checked, host: F('email.host').value.trim(), port: parseInt(F('email.port').value, 10) || 587, security: F('email.security').value,
        username: F('email.username').value.trim(), password: F('email.password').value, from: F('email.from').value.trim(), to: F('email.to').value.trim(),
      },
      telegram: { enabled: F('telegram.enabled').checked, botToken: F('telegram.botToken').value.trim(), chatId: F('telegram.chatId').value.trim() },
    });
    page.onclick = async (ev) => {
      const b = ev.target.closest('[data-act]');
      if (!b) return;
      switch (b.dataset.act) {
        case 'save':
          try {
            await busy(b, () => api('PUT', '/api/settings', read()));
            S.defaults = null;
            toast('Ayarlar kaydedildi');
            route();
          } catch (ex) { toast(ex.message, 'err'); }
          break;
        case 'test-email':
        case 'test-telegram': {
          const ch = b.dataset.act === 'test-email' ? 'email' : 'telegram';
          try {
            await busy(b, () => api('POST', '/api/notify/test', { channel: ch, settings: read() }));
            toast(ch === 'email' ? 'Test e-postası gönderildi' : 'Telegram test mesajı gönderildi');
          } catch (ex) { toast(ex.message, 'err'); }
          refreshDelivery(page);
          break;
        }
        case 'tg-chats': {
          const box = $('.tg-chats', page);
          try {
            const bot = await busy(b, () => api('POST', '/api/notify/telegram/chats', { botToken: F('telegram.botToken').value.trim() }));
            const name = bot.username ? '@' + bot.username : bot.name;
            box.innerHTML = bot.chats.length
              ? '<div class="tg-pick"><p class="hint">Bot: <b>' + esc(name) + '</b> · bildirimin gideceği sohbeti seçin:</p>' +
                bot.chats.map((c) => '<button type="button" class="tg-chat" data-act="tg-pick" data-id="' + esc(c.id) + '"><b>' + esc(c.title || String(c.id)) +
                  '</b><span class="muted">' + esc(CHAT_TYPES[c.type] || c.type) + ' · <span class="mono">' + esc(c.id) + '</span></span></button>').join('') + '</div>'
              : '<div class="note">' + icon('info') + '<div>Bot: <b>' + esc(name) + '</b>. Bota henüz kimse yazmamış. Telegram\'da <b>' + esc(name) +
                '</b> sohbetini açıp <b>Başlat</b>\'a basın (grup için grupta bir mesaj yazın), sonra tekrar <b>Chat ID\'yi bul</b>\'a tıklayın.</div></div>';
            box.hidden = false;
          } catch (ex) {
            box.innerHTML = '<div class="form-err">' + icon('alert') + '<span>' + esc(ex.message) + '</span></div>';
            box.hidden = false;
          }
          break;
        }
        case 'tg-pick':
          F('telegram.chatId').value = b.dataset.id;
          $('.tg-chats', page).hidden = true;
          toast('Chat ID seçildi. Test mesajı gönderip ayarları kaydedin.');
          break;
        case 'pw': {
          const pf = $('#pf', page);
          if (pf.elements.p1.value !== pf.elements.p2.value) { toast('Yeni parolalar aynı değil', 'err'); return; }
          try {
            await busy(b, () => api('POST', '/api/password', { current: pf.elements.cur.value, password: pf.elements.p1.value }));
            pf.reset();
            toast('Parola değiştirildi');
          } catch (ex) { toast(ex.message, 'err'); }
          break;
        }
      }
    };
    page.onkeydown = (ev) => { if (ev.key === 'Enter' && ev.target.tagName === 'INPUT') ev.preventDefault(); };
  };

  // ---------------------------------------------------------------------------
  // Boot
  // ---------------------------------------------------------------------------
  async function boot() {
    try {
      S.status = await api('GET', '/api/status');
    } catch (e) {
      app.innerHTML = '<div class="auth"><div class="auth-card"><h2>Bağlantı hatası</h2><p class="muted">' + esc(e.message) + '</p><button class="btn btn-primary" id="retry" type="button">Tekrar dene</button></div></div>';
      $('#retry').addEventListener('click', boot);
      return;
    }
    if (S.status.setupRequired) return renderSetup();
    if (!S.status.authenticated) return renderLogin();
    startApp();
  }
  boot();
})();
