'use strict';
/* Smile Booster UI. The gb* functions are provided by the Go side (WebView2 bindings)
   and return promises. The Go side pushes updates through window.gbEvent(name, data). */

const S = {
  settings: {}, state: {}, reading: null, procs: [], targets: [],
  sort: { key: 'mem_mb', dir: -1 }, admin: true, page: 'home', pawnio: '', startup: false,
  version: '', procTimer: null, ramTimer: null, scanned: false, cleaning: false,
  specsLoaded: false, updItems: [], updScanned: false, updAvailable: null, updRunning: false,
  netRunning: false,
  netBackup: {},
  netAnalysis: null,
  rec: null,
  toolBusy: false,
  guard: null,
  guardReport: null,
  optScan: null,
};

const $ = (id) => document.getElementById(id);

/* ------------------------------------------------------------ language
   The page is written in Arabic. In English the Go side sets <html lang="en" dir="ltr">
   and passes window.I18N (Arabic -> English). Fixed text is swapped below; text built
   in this file uses T(arabic, english). */
const EN = document.documentElement.lang === 'en';
const T = (ar, en) => (EN ? en : ar);
const I18N_INLINE = new Set(['B', 'I', 'STRONG', 'EM', 'CODE', 'BR', 'SPAN', 'A', 'KBD', 'SMALL', 'U']);
const hasArabic = (s) => /[\u0600-\u06FF]/.test(s || '');
const i18nKey = (s) => String(s).trim().replace(/\s+/g, ' ');
// i18nUnits lists the pieces of fixed Arabic text in the page: whole elements that hold
// only text and simple inline tags, single text nodes next to icons or inputs, and
// title/placeholder attributes. The same list is used to build en.json.
function i18nUnits(root) {
  const out = [];
  const simple = (el) => [...el.children].every((c) => I18N_INLINE.has(c.tagName) && !c.id && simple(c));
  const walk = (el) => {
    if (el.tagName === 'SCRIPT' || el.tagName === 'STYLE' || el.namespaceURI === 'http://www.w3.org/2000/svg' || el.getAttribute('translate') === 'no') return;
    for (const a of ['title', 'placeholder', 'aria-label']) {
      if (hasArabic(el.getAttribute(a))) out.push({ el, attr: a, key: i18nKey(el.getAttribute(a)) });
    }
    const textAr = [...el.childNodes].some((n) => n.nodeType === 3 && hasArabic(n.nodeValue));
    if (textAr && simple(el)) { out.push({ el, key: i18nKey(el.innerHTML) }); return; }
    if (textAr) {
      for (const n of el.childNodes) if (n.nodeType === 3 && hasArabic(n.nodeValue)) out.push({ node: n, key: i18nKey(n.nodeValue) });
    }
    for (const c of el.children) walk(c);
  };
  walk(root);
  return out;
}
window.__i18nMissing = [];
if (EN && window.I18N) {
  for (const u of i18nUnits(document.body)) {
    const en = window.I18N[u.key];
    if (en === undefined) { window.__i18nMissing.push(u.key); continue; }
    if (u.attr) u.el.setAttribute(u.attr, en);
    else if (u.node) { const m = u.node.nodeValue.match(/^(\s*)[\s\S]*?(\s*)$/); u.node.nodeValue = m[1] + en + m[2]; }
    else u.el.innerHTML = en;
  }
}
function switchLang() {
  const b = $('langBtn');
  if (b) b.disabled = true;
  call('gbSetLang', EN ? 'ar' : 'en').catch(() => { if (b) b.disabled = false; });
}
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const L = (s) => '\u2066' + s + '\u2069'; // keep numbers + units left-to-right inside Arabic text
const num = (v, d = 0) => (v === null || v === undefined || isNaN(v)) ? null : Number(v).toFixed(d);
const fmtMB = (mb) => L(mb >= 1024 ? (mb / 1024).toFixed(1) + ' GB' : Math.round(mb).toLocaleString('en-US') + ' MB');
function humanSize(b) {
  let s;
  if (b < 1024) s = b + ' B';
  else if (b < 1048576) s = (b / 1024).toFixed(0) + ' KB';
  else if (b < 1073741824) s = (b / 1048576).toFixed(1) + ' MB';
  else s = (b / 1073741824).toFixed(1) + ' GB';
  return L(s);
}
function call(name, ...args) {
  const fn = window[name];
  if (typeof fn !== 'function') return Promise.reject(T('غير متاح', 'Not available'));
  return fn(...args);
}

/* ------------------------------------------------------------ toasts & modal */
function toast(text, kind = '') {
  if (typeof noteAdd === 'function' && S.settings) noteAdd(text, kind);
  const el = document.createElement('div');
  el.className = 'toast ' + kind;
  el.textContent = text;
  $('toasts').appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .3s'; }, 4200);
  setTimeout(() => el.remove(), 4600);
}

// what went wrong in plain words, from the system's own message
function whyOf(e) {
  const s = String((e && e.message) || e || '');
  if (/[\u0600-\u06ff]/.test(s)) return s; // already a clear sentence
  const m = [
    [/access is denied|permission|privilege|0x80070005/i, 'ويندوز ما عطى البرنامج صلاحية. شغّله كمسؤول وجرّب.', "Windows didn't allow it. Run the program as administrator and try again."],
    [/not enough space|no space|disk full/i, 'ما في مساحة كافية بالقرص. فضّي شوية وجرّب.', 'The disk is full. Free some space and try again.'],
    [/being used by another process|sharing violation|locked/i, 'الملف مفتوح ببرنامج ثاني. سكّره وجرّب.', 'Another program has the file open. Close it and try again.'],
    [/cannot find|no such file|not found|does not exist/i, 'الملف مو موجود. يمكن انحذف أو انتقل.', 'The file is missing. It may have been moved or deleted.'],
    [/timeout|timed out|deadline|no such host|connection|network|dial/i, 'ما قدرنا نوصل للنت. تأكد من الاتصال وجرّب.', "The internet couldn't be reached. Check the connection and try again."],
  ].find((x) => x[0].test(s));
  return m ? T(m[1], m[2]) : T('صار شي غير متوقع. التفاصيل بصفحة «السجل».', 'Something unexpected happened. The details are on the Log page.');
}
// an error with its reason and a button that does the same thing again
function oops(what, e, again) {
  toast(what + ' ' + whyOf(e), 'err');
  try { if (e && window.gbLogLine) gbLogLine(what + ' ' + String((e && e.message) || e)); } catch (x) { /* only a note */ }
  const el = $('toasts').lastElementChild;
  if (!el) return;
  const rb = document.createElement('button');
  rb.className = 'btn small'; rb.textContent = T('بلّغ', 'Report'); rb.onclick = () => { el.remove(); repOpen('user', what); };
  el.appendChild(rb);
  if (!again) return;
  const b = document.createElement('button');
  b.className = 'btn small'; b.textContent = T('جرّب مرة ثانية', 'Try again');
  b.onclick = () => { el.remove(); again(); };
  el.appendChild(b);
}

function modal(title, html, okText = T('تمام', 'OK'), danger = false, hideCancel = false, cancelText = '') {
  return new Promise((resolve) => {
    $('mTitle').textContent = title;
    $('mBody').innerHTML = html;
    const ok = $('mOk'), cancel = $('mCancel');
    ok.textContent = okText;
    cancel.textContent = cancelText || T('إلغاء', 'Cancel');
    ok.className = 'btn ' + (danger ? 'danger' : 'primary');
    cancel.style.display = hideCancel ? 'none' : '';
    $('modal').classList.add('on');
    const done = (v) => { $('modal').classList.remove('on'); ok.onclick = cancel.onclick = null; resolve(v); };
    ok.onclick = () => done(true);
    cancel.onclick = () => done(false);
  });
}

/* ------------------------------------------------------------ navigation */
function go(page) {
  // the speed test and the line watch only run while their page is open
  if (S.page === 'network' && page !== 'network' && (S.netRunning || (S.line && S.line.on))) call('gbNetLeave').catch(() => {});
  S.page = page;
  document.querySelectorAll('.nav button[data-page]').forEach((b) => b.classList.toggle('on', b.dataset.page === page));
  navReveal(page);
  if (typeof glossify === 'function') setTimeout(() => glossify($('page-' + page)), 0);
  document.querySelectorAll('.page').forEach((p) => p.classList.toggle('on', p.id === 'page-' + page));
  $('main').scrollTop = 0;
  pageUsed(page);
  clearInterval(S.procTimer); clearInterval(S.ramTimer); clearInterval(S.usageTimer);
  if (page === 'settings') { loadUsage(); S.usageTimer = setInterval(loadUsage, 2000); }
  if (page === 'procs') { loadProcs(); S.procTimer = setInterval(loadProcs, 2500); }
  if (page === 'ram') { loadRam(); S.ramTimer = setInterval(loadRam, 2000); }
  if (page === 'clean' && !S.scanned) scanClean();
  if (page === 'network') { loadNet(); call('gbTTState').then(renderTT).catch(() => {}); }
  if (page === 'record') loadRec();
  if (page === 'library') loadLib();
  if (page === 'montage') loadMon();
  if (page === 'studio') loadProjects();
  if (page === 'settings') scaleShow();
  if ((page === 'record') !== !!S.metersOn) { S.metersOn = page === 'record'; call('gbRecMeters', S.metersOn).catch(() => {}); call('gbRecPreview', S.metersOn).catch(() => {}); prevStream(S.metersOn); }
  if (page === 'record') call('gbRecCameras').catch(() => {});
  if (page === 'optimizer') loadOpt();
  if (page === 'ready') { readyLoad(); loadPlay(); }
  if (page === 'reports') { loadReports(); call('gbAdvice').catch(() => {}); }
  if (page === 'changes') loadChanges();
  if (page === 'gtools') gtOpen();
  if (page === 'games') loadPlay();
  if (page === 'launcher') { renderLauncher(); loadLauncher(); }
  if (page === 'guard') loadGuard();
  if (page === 'about') renderAbout();
  if (page === 'appupdate') loadChangelog();
  if (page === 'maint') loadMaint();
  if (page === 'support') { const logo = document.querySelector('.brand-logo'); if (logo && !$('supportLogo').src) $('supportLogo').src = logo.src; }
  if (page === 'colors') loadColors();
  else if (S.col.dirty) { call('gbColorEndPreview', S.col.dev).catch(() => {}); S.col.dirty = false; }
  if (page === 'temps' && S.reading) onReading(S.reading);
  if (page === 'specs' && !S.specsLoaded) loadSpecs(false);
  if (page === 'specs' && !S.healthLoaded) loadHealth();
  if (page === 'updates') enterUpdates();
  if (page === 'log') { const v = $('logView'); v.scrollTop = v.scrollHeight; }
}

/* ------------------------------------------------------------ the home page shows what is used most */
let useTimer = null;
function pageUsed(id) {
  if (!S.settings || id === 'home') return;
  const u = S.settings.page_use = S.settings.page_use || {};
  u[id] = (u[id] || 0) + 1;
  if (Object.values(u).reduce((a, b) => a + b, 0) > 300) for (const k in u) { u[k] = Math.floor(u[k] / 2); if (!u[k]) delete u[k]; } // what you like now counts more
  clearTimeout(useTimer); useTimer = setTimeout(() => call('gbPageUse', u).catch(() => {}), 1500);
}
// the big buttons in the order of use; the last two places can be taken by
// pages opened often that have no button yet. Set once, when the program opens.
function homeOrder() {
  const box = $('homeBig'), u = (S.settings || {}).page_use || {};
  if (!box || Object.values(u).reduce((a, b) => a + b, 0) < 12) return;
  const own = [...box.children].map((el, i) => ({ el, i, n: u[el.dataset.use] || 0 }));
  const have = new Set(own.map((x) => x.el.dataset.use));
  const more = [...document.querySelectorAll('.nav button[data-page]')].filter((b) => !have.has(b.dataset.page) && b.dataset.page !== 'home' && (u[b.dataset.page] || 0) >= 8)
    .map((b) => ({ page: b.dataset.page, n: u[b.dataset.page], b })).sort((a, b) => b.n - a.n).slice(0, 2);
  own.sort((a, b) => b.n - a.n || a.i - b.i);
  for (const m of more) {
    const last = own[own.length - 1]; if (last.n >= m.n) break;
    const el = document.createElement('button');
    el.className = 'action'; el.dataset.use = m.page;
    el.innerHTML = `${m.b.querySelector('svg').outerHTML}<b>${esc([...m.b.childNodes].filter((c) => c.nodeType === 3).map((c) => c.textContent).join('').trim())}</b><span>${T('تفتحها واجد', 'You open it often')}</span>`;
    el.addEventListener('click', () => go(m.page));
    last.el.remove(); own.pop(); own.unshift({ el, i: -1, n: m.n });
  }
  own.sort((a, b) => b.n - a.n || a.i - b.i).forEach((x) => box.appendChild(x.el));
}

/* ------------------------------------------------------------ usage (Settings) */
async function loadUsage() {
  let u;
  try { u = await call('gbUsage'); } catch (e) { return; }
  if (!u) return;
  const mb = (v) => v >= 1024 ? (v / 1024).toFixed(1) + ' ' + T('جيجا', 'GB') : Math.round(v) + ' ' + T('ميغا', 'MB');
  $('usRam').textContent = mb((u.app_mb || 0) + (u.page_mb || 0));
  $('usCpu').textContent = (u.cpu || 0).toFixed(1) + '%';
  $('usParts').textContent = T('البرنامج نفسه: ', 'The program: ') + mb(u.app_mb || 0) + T(' · الواجهة: ', ' · The window: ') + mb(u.page_mb || 0);
}

/* ------------------------------------------------------------ settings binding */
let rangeTimer = null;
function readInput(el) {
  if (el.type === 'checkbox') return el.checked;
  if (el.type === 'number' || el.type === 'range') {
    let v = parseFloat(el.value);
    if (isNaN(v)) return undefined;
    if (el.dataset.scale) v = v / parseFloat(el.dataset.scale);
    return v;
  }
  return el.value;
}

async function setSetting(key, value, after) {
  try {
    S.settings = await call('gbSetSetting', key, value);
  } catch (e) { oops(T('ما انحفظ الإعداد.', "The setting wasn't saved."), e, () => setSetting(key, value, after)); }
  renderSettings();
  if (after === 'procs') loadProcs();
  if (after === 'overlay' || key.startsWith('overlay_') || key.startsWith('temp_')) call('gbOverlay', 'refresh').catch(() => {});
  if (key === 'auto_boost') renderState();
}

function bindSettings() {
  document.querySelectorAll('[data-key]').forEach((el) => {
    el.addEventListener('change', () => {
      const v = readInput(el);
      if (v !== undefined) setSetting(el.dataset.key, v, el.dataset.after);
    });
    if (el.type === 'range') {
      el.addEventListener('input', () => {
        updateRangeLabels(el);
        clearTimeout(rangeTimer);
        rangeTimer = setTimeout(() => setSetting(el.dataset.key, readInput(el), 'overlay'), 90);
      });
    }
  });
  document.querySelectorAll('[data-seg]').forEach((seg) => {
    seg.querySelectorAll('button').forEach((b) => b.addEventListener('click', () => setSetting(seg.dataset.seg, b.dataset.v, 'overlay')));
  });
  $('showConsole').addEventListener('change', (e) => call('gbShowLog', e.target.checked).then((s) => { S.settings = s; renderSettings(); }));
  $('startupToggle').addEventListener('change', (e) => {
    e.target.disabled = true;
    call('gbStartup', e.target.checked);
  });
}

function updateRangeLabels(el) {
  const op = document.querySelector('[data-key=overlay_opacity]');
  const sc = document.querySelector('[data-key=overlay_scale]');
  $('opVal').textContent = Math.round(op.value) + '%';
  $('scVal').textContent = Math.round(sc.value) + '%';
}

function renderSettings() {
  const s = S.settings;
  renderHotkeys();
  document.querySelectorAll('[data-key]').forEach((el) => {
    if (document.activeElement === el && el.type !== 'checkbox') return;
    const v = s[el.dataset.key];
    if (v === undefined) return;
    if (el.type === 'checkbox') el.checked = !!v;
    else if (el.dataset.scale) el.value = Math.round(v * parseFloat(el.dataset.scale));
    else el.value = v;
  });
  document.querySelectorAll('[data-seg]').forEach((seg) => {
    const v = s[seg.dataset.seg] ?? '';
    seg.querySelectorAll('button').forEach((b) => b.classList.toggle('on', b.dataset.v === v));
  });
  $('showConsole').checked = !!s.show_console;
  updateRangeLabels();
}

/* ------------------------------------------------------------ state */
function renderState() {
  const st = S.state || {};
  const active = !!st.active;
  const games = (st.games || []);
  $('hero').classList.toggle('live', active);
  document.querySelector('.nav button[data-page=home]').classList.toggle('live', active);
  $('toggleBtn').disabled = false;
  const sep = T('، ', ', ');
  if (active) {
    $('heroTitle').textContent = T('وضع اللعب شغّال', 'Game mode is on') + (games.length ? ' — ' + games.join(sep) : T(' (يدوي)', ' (manual)'));
    let sub = T(`${st.suspended || 0} عملية موقوفة مؤقتاً`, `${st.suspended || 0} processes paused`);
    if (st.freed_mb) sub += T(' • تحرر ', ' • freed ') + fmtMB(st.freed_mb) + T(' رام', ' of RAM');
    if ((st.failed || []).length) sub += T(' • تعذر إيقاف: ', " • couldn't pause: ") + st.failed.join(sep);
    $('heroSub').textContent = sub + T(' — ترجع لحالها لما تسكّر اللعبة', ' — they come back when you close the game');
    $('toggleText').textContent = T('اضغط الزر عشان توقفه وترجّع كل شي', 'Press the button to turn it off and bring everything back');
    $('suspendNowBtn').innerHTML = `<svg><use href="#i-play"/></svg><span>${T('رجّع الكل وطفّي وضع اللعب', 'Resume all and turn off game mode')}</span>`;
    $('gameNow').className = 'chip live';
    $('gameNow').textContent = T('اللعبة الشغالة الحين: ', 'Game running now: ') + (games.join(sep) || T('تشغيل يدوي', 'manual start'));
  } else {
    $('heroTitle').textContent = T('وضع اللعب: مطفي', 'Game mode is off');
    $('heroSub').textContent = S.settings.auto_boost
      ? T('أول ما تشغّل لعبة بيتفعّل تلقائياً', 'It turns on by itself as soon as you start a game')
      : T('التفعيل التلقائي مطفي — فعّله يدوي من الزر', 'Auto start is off — turn it on with the button');
    $('toggleText').textContent = T('اضغط الزر عشان تشغّله الحين', 'Press the button to turn it on now');
    $('suspendNowBtn').innerHTML = `<svg><use href="#i-pause"/></svg><span>${T('أوقف المحدد الحين', 'Pause the selected now')}</span>`;
    $('gameNow').className = 'chip off';
    $('gameNow').textContent = T('ما فيه لعبة شغالة الحين', 'No game running right now');
  }
  ring('hSusp', st.suspended || 0, 12, (st.suspended ? '' : 'c-muted'), String(st.suspended || 0));
}

// ring draws a neon gauge (270°) inside the element (or the element with this id).
function ring(id, value, max, cls, text, unit = '') {
  const el = typeof id === 'string' ? $(id) : id;
  if (!el) return;
  const r = 52, c = 2 * Math.PI * r, arc = c * 0.75;
  if (!el.firstChild) {
    el.innerHTML = `<svg viewBox="0 0 132 132"><circle class="r-track" cx="66" cy="66" r="${r}" stroke-dasharray="${arc} ${c}"/>` +
      `<circle class="r-glow" cx="66" cy="66" r="${r}" stroke-dasharray="0 ${c}"/><circle class="r-val" cx="66" cy="66" r="${r}" stroke-dasharray="0 ${c}"/></svg><div class="r-num"></div>`;
  }
  const frac = value === null || value === undefined ? 0 : Math.max(0, Math.min(1, value / max));
  const dash = `${(arc * frac).toFixed(1)} ${c}`;
  el.querySelector('.r-glow').setAttribute('stroke-dasharray', dash);
  el.querySelector('.r-val').setAttribute('stroke-dasharray', dash);
  el.querySelector('.r-num').innerHTML = esc(text) + (unit && text !== '--' ? `<small>${esc(unit)}</small>` : '');
  el.className = 'ring ' + (cls === 'c-ok' ? '' : cls);
}

function toggleMode() {
  $('toggleBtn').disabled = true;
  call('gbToggle').catch((e) => { oops(T('ما تغيّر وضع اللعب.', "Game mode didn't change."), e, toggleMode); $('toggleBtn').disabled = false; });
}

/* ------------------------------------------------------------ readings */
function tempClass(v, warn, hot) {
  if (v === null || v === undefined) return 'c-muted';
  if (v >= hot) return 'c-hot';
  if (v >= warn) return 'c-warn';
  return 'c-ok';
}
const classColor = { 'c-ok': 'var(--ok)', 'c-warn': 'var(--warn)', 'c-hot': 'var(--hot)', 'c-muted': 'var(--muted)' };

function setTile(id, text, cls, sub, pct) {
  const v = $(id);
  v.textContent = text;
  v.className = 't-value ' + cls;
  if (sub !== undefined) $(id + 'Sub').textContent = sub;
  const bar = $(id + 'Bar');
  if (bar && pct !== undefined) { bar.style.width = Math.max(0, Math.min(100, pct)) + '%'; bar.style.background = classColor[cls]; }
}

function gauge(el, value, cls, unit = '°C') {
  if (!el.querySelector('.ring')) el.innerHTML = '<div class="ring"></div>';
  ring(el.querySelector('.ring'), value, 105, cls, value === null || value === undefined ? '--' : String(Math.round(value)), unit);
}

function onReading(r) {
  S.reading = r;
  const s = S.settings;
  const cc = tempClass(r.cpu_temp, s.temp_warn_cpu, s.temp_hot_cpu);
  const gc = tempClass(r.gpu_temp, s.temp_warn_gpu, s.temp_hot_gpu);
  const n = (v) => v === null || v === undefined ? '--' : String(Math.round(v));
  const use = (v) => v != null ? T('استخدام ', 'Usage ') + L(Math.round(v) + '%') : '';
  ring('hCpu', r.cpu_temp, 105, cc, n(r.cpu_temp), '°C');
  $('hCpuSub').textContent = r.cpu_load != null ? use(r.cpu_load) : (r.cpu_temp == null ? T('تحتاج PawnIO', 'Needs PawnIO') : '');
  ring('hGpu', r.gpu_temp, 105, gc, n(r.gpu_temp), '°C');
  $('hGpuSub').textContent = use(r.gpu_load);
  const rc = tempClass(r.ram_percent, 80, 92);
  ring('hRam', r.ram_percent, 100, rc, n(r.ram_percent), '%');
  $('hRamSub').textContent = r.ram_used_gb != null ? L(r.ram_used_gb.toFixed(1) + ' GB') + (r.ram_total_gb ? T(' من ', ' of ') + L(Math.round(r.ram_total_gb) + ' GB') : '') : '';
  if (S.page === 'temps' || !S.gaugesDrawn) {
    S.gaugesDrawn = true;
    gauge($('gCpu'), r.cpu_temp, cc);
    gauge($('gGpu'), r.gpu_temp, gc);
    $('gCpuName').textContent = r.cpu_name || '';
    $('gGpuName').textContent = r.gpu_name || '';
    const chips = (items) => items.filter(Boolean).map((x) => `<span class="chip off">${esc(x)}</span>`).join('');
    $('gCpuMeta').innerHTML = chips([
      r.cpu_load != null ? T('استخدام ', 'Usage ') + Math.round(r.cpu_load) + '%' : '',
      r.cpu_cores != null ? T('أحرّ نواة ', 'Hottest core ') + Math.round(r.cpu_cores) + '°' : '',
      r.cpu_source ? T('الحساس: ', 'Sensor: ') + r.cpu_source : '']);
    $('gGpuMeta').innerHTML = chips([
      r.gpu_load != null ? T('استخدام ', 'Usage ') + Math.round(r.gpu_load) + '%' : '',
      r.gpu_source ? T('المصدر: ', 'Source: ') + r.gpu_source : '']);
    $('sensStatus').textContent = r.status || '';
  }
  $('pawnBox').style.display = (!S.pawnio && r.cpu_temp == null) ? '' : 'none';
  const fel = $('fpsLive');
  if (fel) {
    const fv = r.fps;
    if (fv != null) {
      fel.textContent = Math.round(fv);
      fel.className = 'fps-big ' + (fv >= 55 ? 'c-ok' : fv >= 30 ? 'c-warn' : 'c-hot');
      $('fpsHint').textContent = (S.state && S.state.games && S.state.games.length) ? S.state.games.join(T('، ', ', ')) : T('لعبة شغّالة', 'game running');
    } else {
      fel.textContent = '--';
      fel.className = 'fps-big c-muted';
      $('fpsHint').textContent = (S.state && S.state.active)
        ? T('ما قدرنا نقرأ الفريمات لهذي اللعبة (ممكن Vulkan/OpenGL)', "Couldn't read FPS for this game (it may use Vulkan/OpenGL)")
        : T('يطلع الرقم وقت ما تكون في لعبة شغّالة', 'The number shows up while a game is running');
    }
  }
}

/* ------------------------------------------------------------ device specs */
function loadSpecs(force) {
  const body = $('specsBody');
  if (!S.specsLoaded || force) body.innerHTML = T('<div class="empty">جاري قراءة مواصفات الجهاز... (ممكن تاخذ ثواني)</div>', '<div class="empty">Reading your PC specs... (this can take a few seconds)</div>');
  const btn = $('specsRefresh');
  if (btn) btn.disabled = true;
  call('gbSpecs', !!force).catch(() => {
    body.innerHTML = T('<div class="empty">تعذر قراءة المواصفات</div>', `<div class="empty">Couldn't read the specs</div>`);
    if (btn) btn.disabled = false;
  });
}

function renderSpecs(sp) {
  S.specsLoaded = true;
  const btn = $('specsRefresh');
  if (btn) btn.disabled = false;
  $('specsOS').textContent = sp.os || T('قطع الجهاز وأرقامها التسلسلية (السيريال).', 'Your PC parts and their serial numbers.');
  const body = $('specsBody');
  if (sp.error) { body.innerHTML = `<div class="empty">${esc(sp.error)}</div>`; return; }
  const groups = sp.groups || [];
  if (!groups.length) { body.innerHTML = T('<div class="empty">ما في بيانات</div>', '<div class="empty">No data</div>'); return; }
  body.innerHTML = groups.map((g) => {
    const has = g.items && g.items.length;
    const items = (g.items || []).map((it) => {
      const details = (it.details || []).map((d) => `<span class="chip off">${esc(d.label)}: <b>${esc(d.value)}</b></span>`).join('');
      const serial = it.serial ? T(`<span class="chip serial">السيريال <span class="mono">${esc(it.serial)}</span></span>`, `<span class="chip serial">Serial <span class="mono">${esc(it.serial)}</span></span>`) : '';
      return `<div class="spec-item"><div class="spec-name">${esc(it.value || '—')}</div><div class="spec-details">${details}${serial}</div></div>`;
    }).join('');
    const hnote = (has && g.note) ? `<span class="spec-hnote">${esc(g.note)}</span>` : '';
    const bnote = (!has && g.note) ? `<div class="spec-note">${esc(g.note)}</div>` : '';
    return `<div class="card spec-group"><div class="spec-head"><span class="ic"><svg><use href="#i-${esc(g.icon)}"/></svg></span><h2>${esc(g.title)}</h2>${hnote}</div>${items}${bnote}</div>`;
  }).join('');
}

/* ------------------------------------------------------------ software updates */
function enterUpdates() {
  if (S.updAvailable === null) call('gbUpdInit').catch(() => {});
  if (S.updAvailable && !S.updScanned && !S.updRunning) scanUpdates();
}

function onUpdReady(d) {
  S.updAvailable = !!d.available;
  $('updMissing').style.display = S.updAvailable ? 'none' : '';
  $('updScanBtn').disabled = !S.updAvailable || S.updRunning;
  if (!S.updAvailable) { $('updBody').innerHTML = ''; return; }
  if (S.page === 'updates' && !S.updScanned && !S.updRunning) scanUpdates();
}

function scanUpdates() {
  if (S.updRunning) return;
  $('updScanBtn').disabled = true;
  $('updBody').innerHTML = T('<div class="empty">جاري فحص التحديثات... (ممكن تاخذ شوي)</div>', '<div class="empty">Checking for updates... (this can take a bit)</div>');
  call('gbUpdScan').catch(() => { $('updBody').innerHTML = T('<div class="empty">تعذر الفحص</div>', `<div class="empty">Couldn't check</div>`); $('updScanBtn').disabled = false; });
}

function onUpdList(d) {
  S.updScanned = true;
  $('updScanBtn').disabled = false;
  if (d.error) { $('updBody').innerHTML = `<div class="empty">${esc(d.error)}</div>`; return; }
  S.updItems = d.items || [];
  renderUpdates();
}

function renderUpdates() {
  const body = $('updBody');
  if (!S.updItems.length) {
    body.innerHTML = T('<div class="empty"><svg style="width:20px;height:20px;vertical-align:-4px;stroke:var(--ok);fill:none;stroke-width:2"><use href="#i-check"/></svg> كل برامجك محدّثة — ما في تحديثات.</div>', '<div class="empty"><svg style="width:20px;height:20px;vertical-align:-4px;stroke:var(--ok);fill:none;stroke-width:2"><use href="#i-check"/></svg> All your apps are up to date — no updates.</div>');
    return;
  }
  const rows = S.updItems.map((u) => `<tr data-id="${esc(u.id)}">
    <td style="width:40px"><label class="switch"><input type="checkbox" class="upd-ck" ${S.updRunning ? 'disabled' : ''}><span class="knob"></span></label></td>
    <td><div class="app-name" title="${esc(u.id)}">${esc(u.name)}</div><div class="app-path">${esc(u.id)}</div></td>
    <td class="num"><span class="upd-ver">${esc(u.current)} → <b>${esc(u.available)}</b></span></td>
    <td><span class="chip off">${esc(u.source)}</span></td>
    <td class="upd-status"></td></tr>`).join('');
  body.innerHTML = T(`<div class="toolbar">
      <label class="switch"><input type="checkbox" id="updAll"><span class="knob"></span><span class="small">تحديد الكل</span></label>
      <span class="spacer"></span>
      <span class="muted small">${S.updItems.length} برنامج لها تحديث</span>
      <button class="btn" onclick="updateAll()"><svg><use href="#i-update"/></svg>حدّث الكل</button>
      <button class="btn primary" id="updRunBtn" onclick="runUpdates()" disabled><svg><use href="#i-update"/></svg>تحديث المحدد (صامت)</button>
    </div>
    <div class="table-wrap"><table><thead><tr><th></th><th>البرنامج</th><th>الإصدار</th><th>المصدر</th><th>الحالة</th></tr></thead>
      <tbody id="updTbody">${rows}</tbody></table></div>
    <div class="foot" id="updStatus"></div>`, `<div class="toolbar">
      <label class="switch"><input type="checkbox" id="updAll"><span class="knob"></span><span class="small">Select all</span></label>
      <span class="spacer"></span>
      <span class="muted small">${S.updItems.length} apps have an update</span>
      <button class="btn" onclick="updateAll()"><svg><use href="#i-update"/></svg>Update all</button>
      <button class="btn primary" id="updRunBtn" onclick="runUpdates()" disabled><svg><use href="#i-update"/></svg>Update selected (silent)</button>
    </div>
    <div class="table-wrap"><table><thead><tr><th></th><th>App</th><th>Version</th><th>Source</th><th>Status</th></tr></thead>
      <tbody id="updTbody">${rows}</tbody></table></div>
    <div class="foot" id="updStatus"></div>`);
  const all = $('updAll'), run = $('updRunBtn');
  const sync = () => { const n = [...document.querySelectorAll('.upd-ck')].filter((c) => c.checked).length; run.disabled = n === 0 || S.updRunning; };
  all.addEventListener('change', () => { document.querySelectorAll('.upd-ck').forEach((c) => { if (!c.disabled) c.checked = all.checked; }); sync(); });
  $('updTbody').addEventListener('change', (e) => { if (e.target.classList.contains('upd-ck')) sync(); });
  sync();
}

// update everything except apps that must keep running (Discord, OBS, streaming tools)
const UPD_KEEP = /discord|obsproject|obs ?studio|streamlabs|elgato|goxlr|tc-helicon/i;
function updateAll() {
  let skipped = 0;
  document.querySelectorAll('#updTbody tr').forEach((tr) => {
    const it = S.updItems.find((u) => u.id === tr.dataset.id) || {};
    const keep = UPD_KEEP.test(it.id || '') || UPD_KEEP.test(it.name || '');
    tr.querySelector('.upd-ck').checked = !keep;
    if (keep) { skipped++; setUpdStatus(it.id, 'wait', T('تركناه (يتحدّث من نفسه)', 'Left alone (updates itself)')); }
  });
  if (skipped) toast(T(`تركنا ${skipped} برنامج مثل الدسكورد و OBS عشان ما ينقفلون وانت تستخدمهم.`, `Left ${skipped} apps like Discord and OBS alone so they don't close while you use them.`));
  runUpdates();
}

function runUpdates() {
  const ids = [...document.querySelectorAll('#updTbody tr')].filter((tr) => tr.querySelector('.upd-ck')?.checked).map((tr) => tr.dataset.id);
  if (!ids.length) return;
  S.updRunning = true;
  $('updScanBtn').disabled = true;
  const run = $('updRunBtn'); if (run) run.disabled = true;
  document.querySelectorAll('.upd-ck, #updAll').forEach((c) => c.disabled = true);
  ids.forEach((id) => setUpdStatus(id, 'wait', T('بالانتظار', 'Waiting')));
  $('updStatus').textContent = T('جاري التحديث بشكل صامت... لا تسكّر البرنامج.', "Updating silently... don't close the program.");
  call('gbUpdRun', ids).catch(() => { S.updRunning = false; toast(T('تعذر بدء التحديث', "Couldn't start the update"), 'err'); });
}

function setUpdStatus(id, kind, text) {
  const tr = document.querySelector(`#updTbody tr[data-id="${CSS.escape(id)}"]`);
  if (!tr) return;
  const cls = { run: 'live', ok: 'live', fail: 'paused', wait: 'off' }[kind] || 'off';
  const mark = { ok: '✓ ', fail: '✗ ', run: '', wait: '' }[kind] || '';
  tr.querySelector('.upd-status').innerHTML = `<span class="chip ${cls}">${mark}${esc(text)}</span>`;
}

function onUpdItem(d) {
  if (d.status === 'run') setUpdStatus(d.id, 'run', T('جاري التحديث...', 'Updating...'));
  else if (d.status === 'ok') setUpdStatus(d.id, 'ok', T('تم', 'Done'));
  else if (d.status === 'fail') setUpdStatus(d.id, 'fail', T('فشل', 'Failed'));
}

function onUpdDone(d) {
  S.updRunning = false;
  S.updScanned = false; // force a fresh scan next time so the list reflects reality
  $('updScanBtn').disabled = !S.updAvailable;
  const ok = d.ok || [], failed = d.failed || [];
  $('updStatus').textContent = T(`تم تحديث ${ok.length} • فشل ${failed.length}`, `Updated ${ok.length} • failed ${failed.length}`);
  const okHtml = ok.length ? T(`<div class="res-h ok">تحدّثت (${ok.length})</div>`, `<div class="res-h ok">Updated (${ok.length})</div>`) + ok.map((n) => `<div class="res-row"><span class="dot-ok">✓</span> <span>${esc(L(n))}</span></div>`).join('') : '';
  const failHtml = failed.length ? T(`<div class="res-h fail">ما تحدّثت (${failed.length})</div>`, `<div class="res-h fail">Not updated (${failed.length})</div>`) + failed.map((f) => `<div class="res-row"><span class="dot-fail">✗</span> <div><div>${esc(L(f.name))}</div><div class="res-reason">${esc(f.reason)}</div></div></div>`).join('') : '';
  modal(T('نتيجة التحديث', 'Update result'), `<div class="upd-res">${okHtml}${failHtml || (ok.length ? '' : T('<div class="muted">ما تم تحديث أي برنامج.</div>', '<div class="muted">No app was updated.</div>'))}</div>`, T('تمام', 'OK'), false, true);
  if (ok.length && !failed.length) toast(T(`تم تحديث ${ok.length} برنامج ✓`, `Updated ${ok.length} apps ✓`));
  else if (failed.length) toast(T(`فشل تحديث ${failed.length} برنامج`, `${failed.length} apps failed to update`), 'warn');
}

/* ------------------------------------------------------------ network */
const NET_BUSY_MSG = {
  check: T('جاري فحص الشبكة... حوالي ٤ دقائق، وتقدر تستخدم الجهاز عادي.', 'Checking the network... about 4 minutes, and you can keep using the PC.'),
  setdns: T('جاري تغيير الـ DNS...', 'Changing DNS...'),
  autodns: T('جاري إرجاع الـ DNS تلقائي...', 'Setting DNS back to automatic...'),
  flush: T('جاري تفريغ كاش الـ DNS...', 'Clearing the DNS cache...'),
  nicoff: T('جاري إطفاء توفير الطاقة... الإنترنت يفصل ثواني.', 'Turning off power saving... the internet drops for a few seconds.'),
  resettcp: T('جاري إعادة ضبط الشبكة...', 'Resetting the network...'),
  restore: T('جاري إرجاع إعداداتك الأصلية... الإنترنت ممكن يفصل ثواني.', 'Restoring your original settings... the internet may drop for a few seconds.'),
};
const NF_ICON = { good: 'i-check', warn: 'i-warn', bad: 'i-x', info: 'i-info' };
const COLO = { KWI: T('الكويت', 'Kuwait'), BAH: T('البحرين', 'Bahrain'), DXB: T('دبي', 'Dubai'), FJR: T('الفجيرة', 'Fujairah'), RUH: T('الرياض', 'Riyadh'), JED: T('جدة', 'Jeddah'), DMM: T('الدمام', 'Dammam'), DOH: T('الدوحة', 'Doha'), MCT: T('مسقط', 'Muscat'), BGW: T('بغداد', 'Baghdad'), FRA: T('فرانكفورت', 'Frankfurt'), MRS: T('مرسيليا', 'Marseille'), AMS: T('أمستردام', 'Amsterdam'), LHR: T('لندن', 'London') };

function fixLabel(fix, a) {
  if (fix === 'setdns') return a && a.fastestDnsName ? T(`حوّل إلى ${a.fastestDnsName}`, `Switch to ${a.fastestDnsName}`) : T('غيّر الـ DNS', 'Change DNS');
  return { nicoff: T('أطفي توفير الطاقة', 'Turn off power saving'), resettcp: T('إعادة ضبط الشبكة', 'Reset network'), flush: T('فرّغ الكاش', 'Clear cache') }[fix] || T('طبّق', 'Apply');
}

function setNetBusy(on) {
  S.netRunning = on;
  document.querySelectorAll('#page-network .net-act, #netCheckBtn, #netSpeedBtn').forEach((b) => {
    b.disabled = on || b.classList.contains('done');
  });
  $('netRestoreBtn').disabled = on || !(S.netBackup && S.netBackup.has);
}

function loadNet() {
  call('gbNetLast').then((d) => {
    if (!d) return;
    const r = d.result || {};
    renderNetBackup(r.backup);
    if (r.ok && !S.netAnalysis) {
      renderNetAnalysis(r);
      $('netCheckStatus').textContent = r.when ? T(`آخر فحص: ${L(r.when)}`, `Last check: ${L(r.when)}`) : '';
    }
    renderSpeedHist(d.speeds);
    if (d.speeds && d.speeds.length && $('spDown').textContent === '--') showSpeed(d.speeds[0], true);
    if (d.busy && !S.netRunning) setNetBusy(true);
  }).catch(() => {});
}

function runNet(action) { // the read-only scan
  if (S.netRunning) return;
  setNetBusy(true);
  $('netCheckStatus').textContent = NET_BUSY_MSG.check;
  call('gbNetCheck').catch(() => onNetResult({ action: 'check', result: { message: T('تعذّر تشغيل أداة الفحص.', "Couldn't start the scan tool.") } }));
}

async function runNetFix(action, server = '') {
  if (S.netRunning) return;
  if (action === 'resettcp' && !await modal(T('إعادة ضبط الشبكة', 'Reset network'),
    T('يرجّع إعدادات الشبكة بالويندوز للأصل، وبعدها <b>لازم تعيد تشغيل الجهاز</b>.<br><br>هذي الأداة ما لها «رجوع» لأنها أصلاً ترجّع إعدادات ويندوز الافتراضية، وهي آمنة. ولو عندك IP ثابت، البرنامج ما يمسحه.', 'Puts Windows network settings back to default, and afterwards <b>you must restart the PC</b>.<br><br>This tool has no "undo" because it already puts Windows defaults back, and it is safe. If you have a fixed IP, the program keeps it.'),
    T('إعادة ضبط', 'Reset'), true)) return;
  if (action === 'restore' && !await modal(T('رجوع للإعدادات الأصلية', 'Back to original settings'),
    T('يرجّع الـ DNS وإعدادات كرت الشبكة مثل ما كانت قبل أول تعديل سواه البرنامج.', 'Puts DNS and network card settings back to how they were before the first change the program made.'), T('رجّع', 'Restore'))) return;
  setNetBusy(true);
  $('netActStatus').textContent = NET_BUSY_MSG[action] || T('جاري التنفيذ...', 'Working...');
  call('gbNetFix', action, server).catch(() => onNetResult({ action, result: { message: T('تعذّر تشغيل الأداة.', "Couldn't start the tool.") } }));
}

function applyFinding(fix) {
  runNetFix(fix, fix === 'setdns' ? ((S.netAnalysis && S.netAnalysis.fastestDns) || $('netDnsSel').value) : '');
}

function onNetResult(d) {
  const r = d.result || {};
  if (r.backup) S.netBackup = r.backup;
  setNetBusy(false);
  renderNetBackup(S.netBackup);
  if (d.action === 'check') {
    $('netCheckStatus').textContent = r.ok ? T(`آخر فحص: ${L(r.when || '')}`, `Last check: ${L(r.when || '')}`) : (r.message || T('ما قدرنا نكمّل الفحص.', "Couldn't finish the scan."));
    if (r.ok) renderNetAnalysis(r);
    return;
  }
  $('netActStatus').textContent = r.message || '';
  toast(r.message || T('انتهى', 'Finished'), r.ok ? '' : 'warn');
  if (r.text) { $('netLogWrap').style.display = ''; $('netLog').textContent = r.text; }
  if (r.ok) {
    document.querySelectorAll(`.nf-btn[data-fix="${d.action}"]`).forEach((b) => { b.textContent = T('تم ✓', 'Done ✓'); b.classList.add('done'); b.disabled = true; });
    if (d.action === 'restore') document.querySelectorAll('.nf-btn.done').forEach((b) => { b.classList.remove('done'); b.disabled = false; b.textContent = fixLabel(b.dataset.fix, S.netAnalysis); });
    if (r.reboot) modal(T('لازم إعادة تشغيل', 'Restart needed'), T('عشان تتفعّل إعادة ضبط الشبكة، أعد تشغيل الجهاز لما تكون جاهز.', 'For the network reset to take effect, restart the PC when you are ready.'), T('تمام', 'OK'), false, true);
  }
}

function renderNetAnalysis(r) {
  const a = r.analysis || {};
  S.netAnalysis = a;
  $('netAnalysis').style.display = '';
  const lvl = a.level || 'good';
  $('netSummary').className = 'net-summary ' + lvl;
  $('netSummary').innerHTML = `<svg><use href="#${NF_ICON[lvl] || 'i-info'}"/></svg><b>${esc(a.summary || '')}</b>`;
  $('netFindings').innerHTML = (a.findings || []).map((f) => `
    <div class="nf ${esc(f.level)}">
      <span class="nf-ic"><svg><use href="#${NF_ICON[f.level] || 'i-info'}"/></svg></span>
      <div class="nf-text"><div class="nf-title">${esc(f.title)}</div><div class="nf-detail">${esc(f.detail)}</div></div>
      ${f.fix ? `<button class="btn net-act nf-btn" data-fix="${esc(f.fix)}" onclick="applyFinding('${esc(f.fix)}')"${S.netRunning ? ' disabled' : ''}>${esc(fixLabel(f.fix, a))}</button>` : ''}
    </div>`).join('');
  $('netOut').textContent = r.text || '';
  if (a.fastestDns) $('netDnsSel').value = a.fastestDns;
}

function renderNetBackup(b) {
  S.netBackup = b || {};
  const parts = [];
  if (S.netBackup.dns) parts.push(T(`الـ DNS يرجع: ${esc(S.netBackup.dns)}`, `DNS goes back to: ${esc(S.netBackup.dns)}`));
  if (S.netBackup.nic) parts.push(T('إعدادات كرت الشبكة', 'network card settings'));
  $('netBackupInfo').innerHTML = S.netBackup.has
    ? T(`الأصلي محفوظ من ${L(esc(S.netBackup.created || ''))}: ${parts.join(' · ')}`, `Original saved on ${L(esc(S.netBackup.created || ''))}: ${parts.join(' · ')}`)
    : T('ما فيه تعديلات محفوظة. أول ما تطبّق أي أداة، البرنامج يحفظ إعداداتك الأصلية هني.', 'No saved changes. As soon as you apply any tool, the program saves your original settings here.');
  $('netRestoreBtn').disabled = S.netRunning || !S.netBackup.has;
}

/* ---- speed test */
const fmtMbps = (v) => (v >= 100 ? v.toFixed(0) : v.toFixed(1));

function runSpeed() {
  if (S.netRunning) return;
  setNetBusy(true);
  ['spDown', 'spUp', 'spPing', 'spJit'].forEach((id) => { $(id).textContent = '--'; });
  $('spStatus').textContent = T('جاري قياس البنج...', 'Measuring ping...');
  call('gbNetSpeed').catch(() => onSpeed({ result: { err: T('تعذّر تشغيل الاختبار.', "Couldn't start the test.") } }));
}

// the speed dial: 0..1000 Mbps on a log-like scale
const SG_MARKS = [0, 5, 10, 25, 50, 100, 250, 500, 1000];
function sgPos(v) {
  v = Math.max(0, v); let i = 0;
  while (i < SG_MARKS.length - 2 && v > SG_MARKS[i + 1]) i++;
  const a = SG_MARKS[i], b = SG_MARKS[i + 1];
  return Math.min(1, (i + Math.min(1, (v - a) / (b - a))) / (SG_MARKS.length - 1));
}
function sgSet(v, stage, unit) {
  const p = stage === 'ping' ? 0 : sgPos(v);
  const ang = -90 + p * 180;
  $('sgNeedle').style.transform = `rotate(${ang}deg)`;
  const len = 314.16;
  $('sgFill').style.strokeDasharray = `${p * len} ${len}`;
  $('sgNum').textContent = stage === 'ping' ? v.toFixed(0) : fmtMbps(v);
  $('sgUnit').textContent = unit || 'Mbps';
  $('sgStage').textContent = { ping: T('البنج', 'Ping'), down: T('التحميل', 'Download'), up: T('الرفع', 'Upload') }[stage] || '';
}
function sgTicks() {
  const g = $('sgTicks'); if (!g || g.childElementCount) return;
  g.innerHTML = SG_MARKS.map((m, i) => {
    const a = Math.PI * (1 - i / (SG_MARKS.length - 1)), x = 120 + Math.cos(a) * 82, y = 120 - Math.sin(a) * 82;
    return `<text x="${x.toFixed(1)}" y="${(y + 4).toFixed(1)}" text-anchor="middle">${m}</text>`;
  }).join('');
}
function onSpeedProgress(d) {
  const v = Number(d.value) || 0;
  sgTicks(); sgSet(v, d.stage, d.stage === 'ping' ? 'ms' : 'Mbps');
  if (d.stage === 'ping') { $('spPing').textContent = v.toFixed(0); $('spStatus').textContent = T('جاري قياس البنج...', 'Measuring ping...'); }
  if (d.stage === 'down') { $('spDown').textContent = fmtMbps(v); $('spStatus').textContent = T('جاري قياس التحميل...', 'Measuring download...'); }
  if (d.stage === 'up') { $('spUp').textContent = fmtMbps(v); $('spStatus').textContent = T('جاري قياس الرفع...', 'Measuring upload...'); }
}

function showSpeed(r, old) {
  sgTicks(); sgSet(r.down || 0, 'down');
  $('spDown').textContent = fmtMbps(r.down || 0);
  $('spUp').textContent = fmtMbps(r.up || 0);
  $('spPing').textContent = (r.ping || 0).toFixed(0);
  $('spJit').textContent = (r.jitter || 0).toFixed(1);
  const where = r.colo ? T(` · السيرفر: ${COLO[r.colo] || ''} ${L(r.colo)}`, ` · Server: ${COLO[r.colo] || ''} ${L(r.colo)}`) : '';
  const up = r.up || 0;
  const verdict = up >= 20 ? T('الرفع ممتاز للبث، حتى بجودة عالية.', 'Upload is excellent for streaming, even at high quality.')
    : up >= 9 ? T(`الرفع يكفي للبث بجودة ${L('1080p60')} على تويتش.`, `Upload is enough to stream ${L('1080p60')} on Twitch.`)
      : T(`الرفع ضعيف للبث بجودة عالية، خفّض جودة البث (مثلاً ${L('720p')}).`, `Upload is weak for high-quality streaming, lower your stream quality (for example ${L('720p')}).`);
  $('spStatus').textContent = (old ? T(`آخر اختبار: ${L(r.when || '')}`, `Last test: ${L(r.when || '')}`) : T('خلص الاختبار ✓', 'Test finished ✓')) + where + ' · ' + verdict;
}

function onSpeed(d) {
  setNetBusy(false);
  const r = d.result || {};
  if (!r.ok) { $('spStatus').textContent = r.err || T('ما قدرنا نكمّل الاختبار.', "Couldn't finish the test."); return; }
  showSpeed(r, false);
  renderSpeedHist(d.history);
}

function renderSpeedHist(h) {
  h = h || [];
  $('spHistWrap').style.display = h.length > 1 ? '' : 'none';
  $('spHist').innerHTML = h.map((r) => `<tr><td>${esc(r.when || '')}</td><td>${fmtMbps(r.down || 0)} Mbps</td><td>${fmtMbps(r.up || 0)} Mbps</td><td>${(r.ping || 0).toFixed(0)} ms</td></tr>`).join('');
}

/* ------------------------------------------------------------ recording */
const REC_KINDS = [
  ['allbut', T('كل صوت الجهاز ما عدا برنامج', 'All PC sound except one app')],
  ['app', T('برنامج معيّن', 'One app')],
  ['output', T('كل صوت جهاز (سماعة أو قناة GoXLR)', 'All sound of a device (headset or GoXLR channel)')],
  ['input', T('مايك', 'Mic')],
];
const APP_NAMES = { 'discord.exe': 'Discord', 'spotify.exe': 'Spotify', 'chrome.exe': 'Chrome', 'obs64.exe': 'OBS', 'msedge.exe': 'Edge', 'firefox.exe': 'Firefox' };
const appLabel = (exe) => APP_NAMES[exe] || exe;
const CODEC_HINT = {
  hevc: T('H.265: حجم تقريباً نص H.264 بنفس الوضوح، ويفتح ببرامج المونتاج.', 'H.265: about half the size of H.264 at the same clarity, and editing apps open it.'),
  h264: T('H.264: حجم أكبر، بس يفتح بأي مكان حتى الأجهزة القديمة.', 'H.264: bigger files, but opens anywhere, even on old devices.'),
  av1: T('AV1: أصغر حجم بنفس الوضوح. يحتاج كرت يدعمه (NVIDIA سلسلة 40 وطالع، أو AMD RX 7000، أو Intel Arc)، وإلا يشتغل على المعالج وهذا ثقيل.', 'AV1: the smallest files at the same clarity. It needs a card that supports it (NVIDIA RTX 40 or newer, AMD RX 7000 or Intel Arc); otherwise it runs on the processor, which is heavy.'),
};
const REC_HINT = {
  high: T('عالية جداً: أوضح شي، والحجم أكبر. مناسبة لو بتسوي مونتاج دقيق.', 'Very high: the clearest, with bigger files. Good if you do detailed editing.'),
  balanced: T('متوازنة (موصى بها): وضوح نفس اللعب تقريباً بحجم معقول.', 'Balanced (recommended): about as clear as the game, at a sensible size.'),
  small: T('حجم صغير: ينفع للمقاطع الطويلة، والوضوح يقل شوي بالحركة السريعة.', 'Small size: good for long clips, a bit less clear in fast motion.'),
};

function loadRec() {
  call('gbRecInfo').then((d) => {
    if (!d) return;
    S.rec = d;
    $('recEngineNote').style.display = d.engine ? 'none' : '';
    renderRecSettings();
    renderRecStatus(d.status || {});
    renderClips(d.clips);
    if (d.engine) call('gbRecEncoder').catch(() => {});
  }).catch(() => {});
  call('gbReplayInfo').then(renderReplay).catch(() => {});
}

function recCfg() { return (S.rec && S.rec.settings) || {}; }

function segSet(id, v) {
  document.querySelectorAll(`#${id} button`).forEach((b) => b.classList.toggle('on', b.dataset.v === String(v)));
}
function segGet(id) { const b = document.querySelector(`#${id} button.on`); return b ? b.dataset.v : ''; }

function renderRecSettings() {
  const c = recCfg(), d = S.rec || {};
  const mons = d.monitors || [];
  $('recMonitor').innerHTML = mons.map((m) => {
    const name = m.name || T(`شاشة ${m.number || ''}`, `Monitor ${m.number || ''}`);
    const tags = [m.primary ? T('الرئيسية', 'main') : '', m.capturable ? '' : T('على كرت ثاني: ما تنصوّر', "on another graphics card: can't be recorded")].filter(Boolean).join(T('، ', ', '));
    return `<option value="${esc(m.device)}"${m.capturable ? '' : ' disabled'}>${esc(name)} · ${m.w}×${m.h}${tags ? ' (' + tags + ')' : ''}</option>`;
  }).join('');
  const pick = mons.find((m) => m.capturable && m.device.toUpperCase() === (c.monitor || '').toUpperCase()) || mons.find((m) => m.capturable && m.primary) || mons.find((m) => m.capturable);
  if (pick) $('recMonitor').value = pick.device;
  $('recHeight').value = String(c.height || 0);
  segSet('recFps', c.fps || 60);
  segSet('recQuality', c.quality || 'balanced');
  segSet('recCodec', c.codec || 'hevc');
  segSet('recDuck', String(c.duck || 0));
  $('recCursor').checked = !!c.cursor;
  renderCam();
  $('recMix').checked = !!c.mix;
  $('recByGame').checked = !!c.by_game;
  mmRender();
  $('recQualityHint').textContent = REC_HINT[c.quality || 'balanced'] + ' ' + CODEC_HINT[c.codec || 'hevc'];
  $('recFolder').textContent = c.folder || T('ما اخترت مكان للحين. البرنامج بيسألك أول ما تبدأ أول تسجيل.', 'No folder chosen yet. The program asks you when you start your first recording.');
  $('recFolder').classList.toggle('empty-path', !c.folder);
  $('recOpenFolder').disabled = !c.folder;
  renderTracks();
}

function targetOptions(kind, target) {
  const d = S.rec || {};
  if (kind === 'app' || kind === 'allbut') {
    const apps = [...new Set([...(d.apps || []), target].filter(Boolean))].sort();
    return apps.map((a) => `<option value="${esc(a)}"${a === target ? ' selected' : ''}>${esc(appLabel(a))}</option>`).join('');
  }
  const input = kind === 'input';
  const devs = (d.devices || []).filter((x) => x.input === input);
  return T(`<option value=""${!target ? ' selected' : ''}>الجهاز الافتراضي</option>`, `<option value=""${!target ? ' selected' : ''}>Default device</option>`) +
    devs.map((x) => `<option value="${esc(x.id)}"${x.id === target ? ' selected' : ''}>${esc(x.name || x.id)}${x.default ? T(' (الافتراضي الحين)', ' (default now)') : ''}</option>`).join('');
}

function srcStatusText(v) {
  if (!v) return '';
  if (/not running/.test(v)) return T('البرنامج مب شغّال، ويبدأ يسجّل صوته أول ما تفتحه.', "The app isn't running; it starts recording its sound as soon as you open it.");
  if (/device removed|not found/.test(v)) return T('الجهاز مب موصول.', "The device isn't connected.");
  if (/Windows 10 2004/.test(v)) return T('تسجيل صوت برنامج معيّن يحتاج ويندوز أحدث.', "Recording one app's sound needs a newer Windows.");
  return T('ما يسجّل: ', "Not recording: ") + v;
}

function renderTracks() {
  const tracks = recCfg().tracks || [];
  const live = (S.rec && S.rec.status && S.rec.status.sources) || [];
  const busy = S.rec && S.rec.status && S.rec.status.state && S.rec.status.state !== 'idle';
  $('recTracks').innerHTML = tracks.map((t, i) => T(`
    <div class="rec-track" data-i="${i}">
      <div class="rt-num">${i + 1 + (recCfg().mix && tracks.length > 1 ? 1 : 0)}</div>
      <input type="text" class="rt-name" value="${esc(t.name)}" maxlength="24" placeholder="اسم التراك" onchange="recSave()" ${busy ? 'disabled' : ''}>
      <button class="btn ghost rt-del" title="حذف التراك" onclick="recDelTrack(${i})" ${busy ? 'disabled' : ''}><svg><use href="#i-x"/></svg></button>
      <select class="rt-kind" onchange="recKindChanged(${i})" ${busy ? 'disabled' : ''}>${REC_KINDS.map(([k, l]) => `<option value="${k}"${k === t.kind ? ' selected' : ''}>${l}</option>`).join('')}</select>
      <select class="rt-target" onchange="recSave()" ${busy ? 'disabled' : ''}>${targetOptions(t.kind, t.target)}</select>
      ${live[i] ? `<div class="rt-status">${esc(srcStatusText(live[i]))}</div>` : ''}
      ${volRow(t, i)}
    </div>`, `
    <div class="rec-track" data-i="${i}">
      <div class="rt-num">${i + 1 + (recCfg().mix && tracks.length > 1 ? 1 : 0)}</div>
      <input type="text" class="rt-name" value="${esc(t.name)}" maxlength="24" placeholder="Track name" onchange="recSave()" ${busy ? 'disabled' : ''}>
      <button class="btn ghost rt-del" title="Delete track" onclick="recDelTrack(${i})" ${busy ? 'disabled' : ''}><svg><use href="#i-x"/></svg></button>
      <select class="rt-kind" onchange="recKindChanged(${i})" ${busy ? 'disabled' : ''}>${REC_KINDS.map(([k, l]) => `<option value="${k}"${k === t.kind ? ' selected' : ''}>${l}</option>`).join('')}</select>
      <select class="rt-target" onchange="recSave()" ${busy ? 'disabled' : ''}>${targetOptions(t.kind, t.target)}</select>
      ${live[i] ? `<div class="rt-status">${esc(srcStatusText(live[i]))}</div>` : ''}
      ${volRow(t, i)}
    </div>`)).join('') || T('<div class="foot">ما فيه تراكات صوت. التصوير بيكون صورة بس.</div>', '<div class="foot">No audio tracks. The recording will be picture only.</div>');
  $('recAddTrack').disabled = busy || tracks.length >= 5;
}

// the level bar and the volume slider under each track
function volRow(t, i) {
  const v = t.volume == null ? 100 : t.volume;
  return `<div class="rt-vol">
    <div class="rt-meter" title="${T('مستوى الصوت اللي ينلقط الحين', 'The sound level being captured now')}"><i class="rt-fill"></i></div>
    <input type="range" class="rt-gain" min="0" max="200" step="1" value="${v}" data-unit="%" aria-label="${T('مستوى الصوت', 'Volume')}" oninput="recVolume(${i}, this)">
    <span class="rt-pct ltr readout">${v}%</span></div>`;
}
function recVolume(i, el) {
  const v = Number(el.value);
  el.parentElement.querySelector('.rt-pct').textContent = v + '%';
  el.classList.toggle('boost', v > 100);
  const t = (recCfg().tracks || [])[i];
  if (t) t.volume = v;
  clearTimeout(S.volTimer);
  S.volTimer = setTimeout(() => call('gbRecVolume', i, v).catch(() => {}), 120);
}
// peak (0..1) to a bar width: the last 60 dB, like a mixer
function onRecLevels(lv) {
  const rows = document.querySelectorAll('#recTracks .rec-track');
  rows.forEach((row, i) => {
    const p = (lv && lv[i]) || 0;
    const db = p > 0 ? 20 * Math.log10(p) : -90;
    const w = Math.max(0, Math.min(100, (db + 60) / 60 * 100));
    const fill = row.querySelector('.rt-fill');
    if (!fill) return;
    fill.style.width = w.toFixed(1) + '%';
    fill.classList.toggle('hot', p >= 0.98);
    fill.classList.toggle('loud', p >= 0.5 && p < 0.98);
  });
}

function readTracks() {
  return [...document.querySelectorAll('#recTracks .rec-track')].map((row) => ({
    name: row.querySelector('.rt-name').value.trim() || 'Track',
    kind: row.querySelector('.rt-kind').value,
    target: row.querySelector('.rt-target').value,
    volume: Number(row.querySelector('.rt-gain').value),
  }));
}

function recSave() {
  if (!S.rec) return;
  rpRefreshDisk();
  const c = {
    folder: recCfg().folder || '',
    monitor: $('recMonitor').value,
    fps: Number(segGet('recFps')) || 60,
    height: Number($('recHeight').value) || 0,
    quality: segGet('recQuality') || 'balanced',
    codec: segGet('recCodec') || 'hevc',
    duck: Number(segGet('recDuck')) || 0,
    cursor: $('recCursor').checked,
    mix: $('recMix').checked,
    by_game: $('recByGame').checked,
    tracks: readTracks(),
    cam: { device: $('recCamDev').value, pos: S.camPos || recCfg().cam?.pos || 'br', size: Number(segGet('recCamSize')) || 22 },
  };
  call('gbRecSave', c).then((saved) => {
    if (!saved) return;
    const codecChanged = recCfg().codec !== saved.codec;
    S.rec.settings = saved;
    renderRecSettings();
    if (codecChanged) call('gbRecEncoder').catch(() => {});
  }).catch(() => {});
}

function recKindChanged(i) {
  const row = document.querySelector(`#recTracks .rec-track[data-i="${i}"]`);
  const kind = row.querySelector('.rt-kind').value;
  const def = kind === 'app' || kind === 'allbut' ? 'discord.exe' : '';
  row.querySelector('.rt-target').innerHTML = targetOptions(kind, def);
  recSave();
}

function recAddTrack() {
  const t = recCfg().tracks || [];
  if (t.length >= 5) return;
  S.rec.settings.tracks = [...t, { name: 'Music', kind: 'app', target: 'spotify.exe' }];
  renderTracks();
  recSave();
}

function recDelTrack(i) {
  const t = [...(recCfg().tracks || [])];
  t.splice(i, 1);
  S.rec.settings.tracks = t;
  renderTracks();
  recSave();
}

async function recResetTracks() {
  if (!await modal(T('رجوع للصوت الافتراضي', 'Back to default audio'), T('بيرجع الصوت لثلاث تراكات: اللعبة (كل الصوت ما عدا الدسكورد)، المايك، والدسكورد، مع تراك الخلطة بالأول.', 'Audio goes back to three tracks: the game (all sound except Discord), the mic, and Discord, with the mix track first.'), T('رجّع', 'Restore'))) return;
  S.rec.settings.tracks = [
    { name: 'Game', kind: 'allbut', target: 'discord.exe' },
    { name: 'Mic', kind: 'input', target: '' },
    { name: 'Discord', kind: 'app', target: 'discord.exe' },
  ];
  S.rec.settings.mix = true;
  renderRecSettings();
  recSave();
}

function recToggle() { call('gbRecToggle').catch(() => toast(T('تعذّر تشغيل التصوير', "Couldn't start recording"), 'err')); }
function recPickFolder() { call('gbRecPickFolder').catch(() => {}); }

function renderRecStatus(st) {
  if (S.rec) S.rec.status = st;
  const state = st.state || 'idle';
  const on = state !== 'idle';
  $('recLight').className = 'rec-light ' + state;
  const btn = $('recBtn');
  btn.classList.toggle('danger', state === 'recording' || state === 'starting');
  btn.classList.toggle('primary', !on);
  btn.disabled = state === 'saving';
  btn.querySelector('span').textContent = state === 'saving' ? T('جاري الحفظ...', 'Saving...') : on ? T('أوقف واحفظ', 'Stop and save') : T('ابدأ التسجيل', 'Start recording');
  $('recMarkBtn').disabled = state !== 'recording';
  $('recTitle').textContent = { idle: T('جاهز للتصوير', 'Ready to record'), starting: T('يجهّز التصوير...', 'Getting ready...'), recording: T('يسجّل الحين', 'Recording now'), saving: T('يحفظ المقطع...', 'Saving the clip...') }[state];
  const kR = `<span class="kbd">${esc(hkCombo('rec'))}</span>`, kB = `<span class="kbd">${esc(hkCombo('marker'))}</span>`;
  $('recSub').innerHTML = state === 'recording'
    ? T(`${kB} يحط علامة على اللحظة الحلوة، و ${kR} يوقف ويحفظ.`, `${kB} marks a great moment, and ${kR} stops and saves.`)
    : state === 'saving' ? T('يجهّز ملف MP4، ثواني وبيخلص.', 'Preparing the MP4 file, a few seconds.')
      : T(`اضغط «ابدأ التسجيل» أو ${kR} من داخل اللعبة.`, `Press "Start recording" or ${kR} from inside the game.`) + (S.rec && S.rec.hotkeys === false ? T(' <b class="c-warn">(الاختصار مستخدم من برنامج ثاني، غيّره من تحت)</b>', ' <b class="c-warn">(the shortcut is used by another program, change it below)</b>') : '');
  $('recTime').textContent = recClockJS(st.elapsed || 0);
  $('recSize').textContent = st.size ? humanSize(st.size) : '--';
  $('recMarks').textContent = String(st.markers || 0);
  const foot = [];
  if (st.restarts) foot.push(T(`تكمّل التسجيل تلقائياً ${st.restarts} مرة بعد ما الشاشة تغيّرت (المقطع بيطلع ملف واحد).`, `Recording continued by itself ${st.restarts} times after the screen changed (it still comes out as one file).`));
  $('recFoot').textContent = foot.join(' ');
  document.querySelectorAll('.rec-dot').forEach((d) => d.classList.toggle('on', state === 'recording' || state === 'starting'));
  renderTracks();
}

// ---------------------------------------------------------------- recording shortcuts
const HK = { which: '' };
function hkCombo(which) {
  const s = S.settings || {};
  if (which === 'replay') return rpSettings().hotkey || 'Ctrl+Alt+S';
  if (which === 'shot') return (s.clips || {}).shot_hotkey || 'Ctrl+Alt+P';
  if (which === 'tr') return (s.screen_tr || {}).hotkey || 'Ctrl+Alt+T';
  return which === 'marker' ? (s.marker_hotkey || 'Ctrl+Alt+B') : (s.rec_hotkey || 'Ctrl+Alt+R');
}
function hkEl(which) { return $({ marker: 'hkMarker', replay: 'hkReplay', shot: 'hkShot', tr: 'hkTr' }[which] || 'hkRec'); }
function renderHotkeys() {
  const r = hkCombo('rec');
  if ($('homeRecKey')) $('homeRecKey').textContent = T(`أو اضغط ${r}`, `or press ${r}`);
  for (const w of ['rec', 'marker', 'shot', 'tr']) {
    const el = hkEl(w);
    if (el && HK.which !== w) { el.textContent = hkCombo(w); el.classList.remove('capturing'); }
  }
  if (S.rec && S.rec.status) renderRecStatus(S.rec.status);
}
function hkMsg(text, cls) { const m = $(HK.msg || 'hkMsg'); m.className = 'foot hk-msg' + (cls ? ' ' + cls : ''); m.textContent = text; }
function hkCapture(which) {
  if (HK.which && HK.which !== which) { const old = hkEl(HK.which); old.textContent = hkCombo(HK.which); old.classList.remove('capturing'); hkMsg(''); }
  HK.which = which;
  HK.msg = which === 'replay' ? 'rpMsg' : which === 'shot' ? 'mmMsg' : which === 'tr' ? 'trMsg' : 'hkMsg';
  renderHotkeys();
  const el = hkEl(which);
  el.textContent = T('اضغط الأزرار الحين...', 'Press the keys now...');
  el.classList.add('capturing');
  hkMsg(T('اضغط الأزرار مع بعض، مثلاً Ctrl + Alt + حرف. زر Esc يلغي.', 'Press the keys together, for example Ctrl + Alt + a letter. Esc cancels.'));
}
const HK_NAMED = { Space: 'Space', Insert: 'Insert', Delete: 'Delete', Home: 'Home', End: 'End', PageUp: 'PageUp', PageDown: 'PageDown', Pause: 'Pause', ScrollLock: 'ScrollLock', NumpadAdd: 'NumAdd', NumpadSubtract: 'NumSub', NumpadMultiply: 'NumMul', NumpadDivide: 'NumDiv' };
function hkKeyName(code) {
  let m;
  if ((m = /^Key([A-Z])$/.exec(code))) return m[1];
  if ((m = /^Digit([0-9])$/.exec(code))) return m[1];
  if ((m = /^Numpad([0-9])$/.exec(code))) return 'Num' + m[1];
  if (/^F([1-9]|1[0-9]|2[0-4])$/.test(code)) return code;
  return HK_NAMED[code] || '';
}
document.addEventListener('keydown', (e) => {
  if (!HK.which) return;
  e.preventDefault(); e.stopPropagation();
  const which = HK.which;
  if (e.code === 'Escape' && !e.ctrlKey && !e.altKey && !e.shiftKey && !e.metaKey) {
    HK.which = ''; renderHotkeys(); if (S.rp) renderReplay(S.rp); hkMsg('');
    return;
  }
  const key = hkKeyName(e.code);
  if (!key) return; // Ctrl/Alt/Shift on their own: wait for the main key
  const combo = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Win', key].filter(Boolean).join('+');
  HK.which = '';
  if (which === 'replay') { rpHotkey(combo); return; }
  call('gbSetHotkey', which, combo).then((r) => {
    r = r || {};
    if (r.ok) {
      S.settings = r.settings; mmRender(); if (which === 'tr') trRender();
      if (S.rec) S.rec.hotkeys = true;
      renderHotkeys();
      const now = hkCombo(which);
      if (r.active) hkMsg(T(`تم ✓ الاختصار الجديد ${now}`, `Done ✓ The new shortcut is ${now}`), 'c-ok');
      else hkMsg(T(`انحفظ ${now}، بس الاختصارات طافية من الإعدادات. شغّلها وسوّ إعادة تشغيل للبرنامج.`, `Saved ${now}, but shortcuts are turned off in Settings. Turn them on and restart the program.`), 'c-warn');
      return;
    }
    renderHotkeys();
    const other = (S.rp && rpSettings().use_hotkey && combo.toLowerCase() === (rpSettings().hotkey || '').toLowerCase()) ? T('الإعادة الفورية', 'instant replay')
      : ['rec', 'marker', 'shot', 'tr'].filter((w) => w !== which && hkCombo(w).toLowerCase() === combo.toLowerCase()).map((w) => ({ rec: T('التسجيل', 'recording'), marker: T('العلامة', 'the marker'), shot: T('صورة الشاشة', 'the screenshot'), tr: T('ترجمة الشاشة', 'screen translation') }[w]))[0] || '';
    hkMsg({
      invalid: T(`الأزرار ${combo} ما تنفع. حط Ctrl أو Alt مع الحرف أو الرقم، مثلاً Ctrl+Alt+R.`, `${combo} can't be used. Add Ctrl or Alt to the letter or number, for example Ctrl+Alt+R.`),
      same: T(`${combo} هو نفس اختصار ${other}. اختار أزرار ثانية.`, `${combo} is already the shortcut for ${other}. Pick other keys.`),
      taken: T(`الأزرار ${combo} ماخذها برنامج ثاني. جرّب غيرها، والاختصار القديم باقي شغّال.`, `${combo} is taken by another program. Try other keys; the old shortcut still works.`),
    }[r.reason] || T('ما قدرنا نغيّر الاختصار.', "Couldn't change the shortcut."), 'c-warn');
  }).catch(() => { renderHotkeys(); });
}, true);

function recClockJS(s) {
  const t = Math.floor(s);
  const p = (n) => String(n).padStart(2, '0');
  return t >= 3600 ? `${Math.floor(t / 3600)}:${p(Math.floor(t / 60) % 60)}:${p(t % 60)}` : `${p(Math.floor(t / 60))}:${p(t % 60)}`;
}

function renderClips(list) {
  list = list || [];
  if (S.rec) S.rec.clips = list;
  list = list.filter((c) => !c.edited);
  $('recClipCount').textContent = list.length ? T(`${list.length} مقطع`, `${list.length} clips`) : '';
  $('recClips').innerHTML = list.length ? list.slice(0, 5).map((c) => T(`
    <div class="clip">
      <div class="clip-ic"><svg><use href="#i-play"/></svg></div>
      <div class="clip-text">
        <div class="clip-title">${esc(c.title)}</div>
        <div class="clip-meta">${L(esc(c.date || ''))} · ${L(recClockJS(c.duration || 0))} · ${humanSize(c.size || 0)}${c.height ? ' · ' + L(c.height + 'p') : ''}${c.codec ? ' · ' + L(codecName(c.codec)) : ''}${(c.markers || []).length ? ` · ${c.markers.length} علامة` : ''}${(c.tracks || []).length ? ` · ${c.tracks.length} تراك صوت` : ''}</div>
        ${(c.markers || []).length ? `<div class="clip-marks">${c.markers.map((m) => `<span class="chip shield">✦ ${L(recClockJS(m))}</span>`).join('')}</div>` : ''}
      </div>
      <div class="clip-actions">
        <button class="btn" onclick="call('gbRecOpen', ${esc(JSON.stringify(c.file))})">تشغيل</button>
        <button class="btn ghost" onclick="call('gbRecReveal', ${esc(JSON.stringify(c.file))})"><svg><use href="#i-folder"/></svg></button>
        <button class="btn ghost" onclick='recDelete(${esc(JSON.stringify(c.file))})'><svg><use href="#i-x"/></svg></button>
      </div>
    </div>`, `
    <div class="clip">
      <div class="clip-ic"><svg><use href="#i-play"/></svg></div>
      <div class="clip-text">
        <div class="clip-title">${esc(c.title)}</div>
        <div class="clip-meta">${L(esc(c.date || ''))} · ${L(recClockJS(c.duration || 0))} · ${humanSize(c.size || 0)}${c.height ? ' · ' + L(c.height + 'p') : ''}${c.codec ? ' · ' + L(codecName(c.codec)) : ''}${(c.markers || []).length ? ` · ${c.markers.length} markers` : ''}${(c.tracks || []).length ? ` · ${c.tracks.length} audio tracks` : ''}</div>
        ${(c.markers || []).length ? `<div class="clip-marks">${c.markers.map((m) => `<span class="chip shield">✦ ${L(recClockJS(m))}</span>`).join('')}</div>` : ''}
      </div>
      <div class="clip-actions">
        <button class="btn" onclick="call('gbRecOpen', ${esc(JSON.stringify(c.file))})">Play</button>
        <button class="btn ghost" onclick="call('gbRecReveal', ${esc(JSON.stringify(c.file))})"><svg><use href="#i-folder"/></svg></button>
        <button class="btn ghost" onclick='recDelete(${esc(JSON.stringify(c.file))})'><svg><use href="#i-x"/></svg></button>
      </div>
    </div>`)).join('') : T('<div class="empty">ما فيه مقاطع للحين. أول ما تسجّل، تطلع هني.</div>', '<div class="empty">No clips yet. As soon as you record, they show up here.</div>');
}

async function recDelete(file) {
  const name = file.split(/[\\/]/).pop();
  if (!await modal(T('حذف المقطع', 'Delete clip'), T(`متأكد تبي تحذف <b>${esc(name)}</b>؟ الملف ينحذف من الجهاز.`, `Are you sure you want to delete <b>${esc(name)}</b>? The file is deleted from the PC.`), T('احذف', 'Delete'), true)) return;
  call('gbRecDelete', file).catch(() => {});
}

function onRecDone(d) {
  if (d.clip && d.clip.file && !d.error) toast(T('انحفظ المقطع ✓', 'Clip saved ✓'));
  else if (d.error) toast(d.error, d.code === 'too_short' ? 'warn' : 'err');
  if (d.code === 'no_engine') $('recEngineNote').style.display = '';
}

async function onRecNeedFolder() {
  go('record');
  if (await modal(T('وين نحفظ المقاطع؟', 'Where should clips be saved?'), T('قبل أول تسجيل، اختار المجلد اللي تبي تنحفظ فيه المقاطع. يفضّل على قرص فيه مساحة كبيرة.', 'Before your first recording, choose the folder to save clips in. A drive with lots of free space is best.'), T('اختار المجلد', 'Choose folder'))) {
    S.rec.startAfterFolder = true;
    recPickFolder();
  }
}

function onRecFolder(d) {
  if (!d.ok) { S.rec && (S.rec.startAfterFolder = false); return; }
  if (S.guide && S.guide.rec) { S.guide.rec.folder = d.folder; guideRender(); }
  if (S.rec) { S.rec.settings.folder = d.folder; renderRecSettings(); }
  toast(T('انحفظ مكان المقاطع ✓', 'Clip folder saved ✓'));
  if (S.rec && S.rec.startAfterFolder) { S.rec.startAfterFolder = false; recToggle(); }
}

function onRecEncoder(d) {
  const names = { hevc_nvenc: 'NVIDIA NVENC · H.265', h264_nvenc: 'NVIDIA NVENC · H.264', hevc_amf: 'AMD · H.265', h264_amf: 'AMD · H.264', hevc_qsv: 'Intel · H.265', h264_qsv: 'Intel · H.264', h264_mf: T('ويندوز · H.264', 'Windows · H.264'),
    av1_nvenc: 'NVIDIA NVENC · AV1', av1_amf: 'AMD · AV1', av1_qsv: 'Intel · AV1', libsvtav1: T('المعالج · AV1', 'Processor · AV1') };
  const el = $('recQualityHint');
  const base = REC_HINT[recCfg().quality || 'balanced'] + ' ' + CODEC_HINT[recCfg().codec || 'hevc'];
  const cpu = d.name === 'libsvtav1' ? T('<br><span class="c-warn">كرتك ما يدعم AV1، فالتصوير بيشتغل على المعالج وبيثقل على الألعاب. ننصحك ترجع لـ H.265.</span>', "<br><span class=\"c-warn\">Your card doesn't support AV1, so recording runs on the processor and will slow games down. We suggest going back to H.265.</span>") : '';
  el.innerHTML = esc(base) + (d.name ? T(`<br>يصوّر بـ: <b>${L(esc(names[d.name] || d.name))}</b>`, `<br>Records with: <b>${L(esc(names[d.name] || d.name))}</b>`) + cpu : d.error ? `<br><span class="c-warn">${esc(d.error)}</span>` : '');
}

document.addEventListener('click', (e) => {
  const pos = e.target.closest('#recCamPos button');
  if (pos) { S.camPos = pos.dataset.v; renderCam(); recSave(); return; }
  const lf = e.target.closest('#logFilter button');
  if (lf) { lf.parentElement.querySelectorAll('button').forEach((x) => x.classList.toggle('on', x === lf)); renderLog(); return; }
  const b = e.target.closest('#recFps button, #recQuality button, #recCodec button, #recDuck button, #recCamSize button, #rpSecs button, #rpSens button, #libFilter button');
  if (!b || b.parentElement.closest('[disabled]')) return;
  b.parentElement.querySelectorAll('button').forEach((x) => x.classList.toggle('on', x === b));
  if (b.closest('#libFilter')) renderLib(); else if (b.closest('#rpCard')) rpSet(); else recSave();
});

/* ------------------------------------------------------------ shared: long tool jobs */
function setToolBusy(on) {
  S.toolBusy = on;
  document.querySelectorAll('.tool-act').forEach((b) => { b.disabled = on || b.dataset.off === '1'; });
}

/* ------------------------------------------------------------ PC optimizer */
const OPT_KIND = { startup: T('بدء التشغيل', 'Startup'), store: T('تطبيق متجر', 'Store app'), service: T('خدمة', 'Service'), task: T('مهمة مجدولة', 'Scheduled task') };
const OPT_LEVEL = { recommended: T('موصى بإيقافها', 'Recommended to stop'), optional: T('اختيارية (حسب استخدامك)', 'Optional (depends on your use)'), keep: T('محمية، ما تنلمس', "Protected, won't be touched") };

function loadOpt() {
  call('gbOptLoad').then((d) => {
    if (!d) return;
    const i = d.info || {};
    if (i.scan) renderOptScan(i.scan);
    renderOptBackup(i.backup);
    renderPerf(i.perf, i.perfAt);
    if (d.busy) setToolBusy(true);
  }).catch(() => {});
}

function optScan() {
  if (S.toolBusy) return;
  setToolBusy(true);
  $('optStatus').textContent = T('جاري الفحص... حوالي ٣٠ ثانية.', 'Scanning... about 30 seconds.');
  call('gbOptScan').catch(() => { setToolBusy(false); });
}

function optRow(it) {
  const keep = it.level === 'keep';
  return `<label class="opt-row ${it.level}">
    <input type="checkbox" data-key="${esc(it.key)}"${it.selected ? ' checked' : ''}${keep ? ' disabled' : ''} onchange="updateOptCount()">
    <div class="or-main">
      <div class="or-name">${esc(it.name)} <span class="chip off">${OPT_KIND[it.kind] || it.kind}</span>${it.ramMb ? ` <span class="chip shield">${L(it.ramMb.toFixed(0) + ' MB')}</span>` : ''}</div>
      ${it.detail ? `<div class="or-detail">${esc(it.detail)}</div>` : ''}
      <div class="or-reason">${keep ? '🔒 ' : ''}${esc(it.reason)}</div>
    </div></label>`;
}

function renderOptScan(sc) {
  S.optScan = sc;
  if (!sc.ok) { $('optStatus').textContent = sc.message || T('ما قدرنا نكمّل الفحص.', "Couldn't finish the scan."); return; }
  $('optStatus').textContent = T(`آخر فحص: ${L(sc.when || '')}`, `Last scan: ${L(sc.when || '')}`);
  $('optStats').style.display = '';
  $('optRam').textContent = `${(sc.ramFree || 0).toFixed(1)} / ${(sc.ramTotal || 0).toFixed(0)} GB`;
  $('optProcs').textContent = String(sc.processes || 0);
  const items = sc.items || [];
  $('optRec').textContent = String(items.filter((x) => x.level === 'recommended').length);
  const groups = ['recommended', 'optional', 'keep'].map((lvl) => {
    const list = items.filter((x) => x.level === lvl);
    if (!list.length) return '';
    const body = list.map(optRow).join('');
    if (lvl === 'keep') return `<details class="opt-group keep"><summary>${OPT_LEVEL[lvl]} (${list.length})</summary>${body}</details>`;
    return `<div class="opt-group ${lvl}"><div class="og-h">${OPT_LEVEL[lvl]} <span class="foot" style="margin:0">(${list.length})</span></div>${body}</div>`;
  }).join('');
  $('optList').innerHTML = groups || T('<div class="empty">ما فيه شي يحتاج إيقاف. جهازك نظيف ✓</div>', '<div class="empty">Nothing needs stopping. Your PC is clean ✓</div>');
  $('optListCard').style.display = '';
  updateOptCount();
}

function optKeys() { return [...document.querySelectorAll('#optList input[type=checkbox]:checked:not(:disabled)')].map((c) => c.dataset.key); }
function updateOptCount() {
  const n = optKeys().length;
  $('optSelCount').textContent = n ? T(`محدد ${n}`, `${n} selected`) : T('ما حددت شي', 'Nothing selected');
  $('optApplyBtn').dataset.off = n ? '' : '1';
  $('optApplyBtn').disabled = S.toolBusy || !n;
}

async function optApply() {
  const keys = optKeys();
  if (!keys.length || S.toolBusy) return;
  if (!await modal(T('إيقاف المحدد', 'Stop selected'), T(`بيوقف ${keys.length} شي من التشغيل مع الويندوز. ما ينحذف أي برنامج، وقبل التعديل تنحفظ حالتها الأصلية عشان تقدر ترجّعها بزر «رجوع».`, `This stops ${keys.length} items from starting with Windows. No program is deleted, and their original state is saved first so you can bring them back with the "Restore" button.`), T('أوقف', 'Stop'))) return;
  setToolBusy(true);
  $('optResult').textContent = T('جاري التطبيق...', 'Applying...');
  call('gbOptApply', keys).catch(() => setToolBusy(false));
}

async function optUndo() {
  if (S.toolBusy) return;
  if (!await modal(T('رجوع لقبل التحسين', 'Back to before the optimization'), T('بيرجّع كل الخدمات والمهام والبرامج اللي وقفها البرنامج مثل ما كانت.', 'Brings back all the services, tasks and apps the program stopped, exactly as they were.'), T('رجّع', 'Restore'))) return;
  setToolBusy(true);
  $('optResult').textContent = T('جاري الرجوع...', 'Restoring...');
  call('gbOptUndo').catch(() => setToolBusy(false));
}

function renderOptBackup(b) {
  b = b || {};
  $('optBackupInfo').innerHTML = b.has
    ? T(`محفوظ ${b.count} شي بحالته الأصلية، من ${L(esc(b.created || ''))}.`, `${b.count} items saved in their original state, from ${L(esc(b.created || ''))}.`)
    : T('ما فيه تعديلات محفوظة. أول ما توقف شي، تنحفظ حالته الأصلية هني.', 'No saved changes. As soon as you stop something, its original state is saved here.');
  $('optUndoBtn').dataset.off = b.has ? '' : '1';
  $('optUndoBtn').disabled = S.toolBusy || !b.has;
}

function onOptResult(r, rescan) {
  setToolBusy(false);
  renderOptBackup(r.backup);
  const fails = (r.failed || []).map((f) => `<li>${esc(f)}</li>`).join('');
  $('optResult').innerHTML = esc(r.message || '') + (fails ? `<ul class="opt-fails">${fails}</ul>` : '');
  toast(r.message || T('انتهى', 'Finished'), r.ok ? '' : 'warn');
  if (rescan && r.ok) optScan();
}

function optPerf() {
  if (S.toolBusy) return;
  setToolBusy(true);
  $('optPerfAt').textContent = T('جاري فحص الأداء... حوالي ٢٠ ثانية.', 'Checking performance... about 20 seconds.');
  call('gbOptPerf').catch(() => setToolBusy(false));
}

function renderPerf(checks, at) {
  $('optPerfAt').textContent = at ? T(`آخر فحص: ${at}`, `Last check: ${at}`) : '';
  $('optPerf').innerHTML = (checks || []).map((c) => `
    <div class="nf ${esc(c.level)}">
      <span class="nf-ic"><svg><use href="#${NF_ICON[c.level] || 'i-info'}"/></svg></span>
      <div class="nf-text"><div class="nf-title">${esc(c.title)}</div><div class="nf-detail">${esc(c.detail)}</div></div>
      ${c.action === 'display' ? T(`<button class="btn" onclick="call('gbOpenSettings','display-advanced')">إعدادات العرض</button>`, `<button class="btn" onclick="call('gbOpenSettings','display-advanced')">Display settings</button>`) : ''}
      ${c.action === 'bios' ? T(`<button class="btn" onclick="optBios()">ادخل البيوس</button>`, `<button class="btn" onclick="optBios()">Enter BIOS</button>`) : ''}
    </div>`).join('');
}

async function optBios() {
  if (!await modal(T('الدخول للبيوس', 'Enter the BIOS'), T('بيعيد تشغيل الجهاز ويدخل البيوس على طول. <b>احفظ أي شغل مفتوح</b> قبل لا تكمل.', 'The PC restarts and goes straight into the BIOS. <b>Save any open work</b> before you continue.'), T('أعد التشغيل', 'Restart'), true)) return;
  call('gbOptBios').catch(() => {});
}

/* ------------------------------------------------------------ protection (PCGuard) */
const SEV = { critical: T('حرج', 'Critical'), high: T('عالي', 'High'), medium: T('متوسط', 'Medium'), low: T('منخفض', 'Low'), info: T('معلومة', 'Info') };

function loadGuard() {
  call('gbGuardLoad').then((d) => {
    if (!d) return;
    S.guard = d.info || {};
    renderGuardHistory();
    if (S.guard.latest) renderGuardReport(S.guard.latest);
    renderGuardRuns(S.guard.runs);
    if (d.busy) setToolBusy(true);
  }).catch(() => {});
}

async function guardScan() {
  if (S.toolBusy) return;
  if (S.guard && S.guard.antiCheat && !await modal(T('فيه لعبة عليها حماية شغّالة', 'A game with anti-cheat is running'),
    T('الفحص ما يلمس اللعبة، بس الأفضل تسكّر تركوف أو أي لعبة عليها حماية قبل الفحص. تبي تكمل الحين؟', "The scan doesn't touch the game, but it's better to close Tarkov or any game with anti-cheat before scanning. Continue now?"), T('كمّل', 'Continue'))) return;
  setToolBusy(true);
  $('guardProg').style.display = '';
  $('guardBar').style.width = '2%';
  $('guardProgText').textContent = T('يبدأ الفحص...', 'Starting the scan...');
  call('gbGuardScan', $('guardDefender').checked).catch(() => setToolBusy(false));
}

function onGuardProgress(d) {
  $('guardBar').style.width = Math.max(2, Math.min(100, d.pct || 0)) + '%';
  $('guardProgText').textContent = d.text || '';
}

function onGuardDone(r) {
  setToolBusy(false);
  $('guardProg').style.display = 'none';
  toast(r.message || T('انتهى', 'Finished'), r.ok ? '' : 'warn');
  S.guard = r.info || S.guard;
  renderGuardHistory();
  if (r.report) renderGuardReport(r.report);
  renderGuardRuns(S.guard.runs);
}

function countsText(c) {
  c = c || {};
  return ['critical', 'high', 'medium', 'low', 'info'].filter((k) => c[k]).map((k) => `${SEV[k]} ${c[k]}`).join(' · ') || T('ما فيه مشاكل', 'No problems');
}

function renderGuardHistory() {
  const scans = (S.guard && S.guard.scans) || [];
  const opts = scans.map((x, i) => `<option value="${esc(x.name)}">${esc(x.when)}${i === 0 ? T(' (الأحدث)', ' (latest)') : ''} · ${esc(countsText(x.counts))}</option>`).join('');
  $('guardPick').innerHTML = opts;
  $('guardOld').innerHTML = opts;
  $('guardNew').innerHTML = opts;
  if (scans.length > 1) $('guardOld').selectedIndex = 1;
  $('guardCompareCard').style.display = scans.length > 1 ? '' : 'none';
}

function guardShow(name) { call('gbGuardReport', name).then((r) => { if (r) renderGuardReport(r); }).catch(() => {}); }

function renderGuardReport(r) {
  S.guardReport = r;
  const scans = (S.guard && S.guard.scans) || [];
  const latest = scans.length && scans[0].name === r.name;
  $('guardReportCard').style.display = '';
  $('guardPick').value = r.name;
  $('guardWhen').innerHTML = T(`فحص ${L(esc(r.when || ''))}${r.minutes ? ` · المدة ${L(String(r.minutes))} دقيقة` : ''}${latest ? '' : ' · <span class="c-warn">الإصلاح من آخر فحص بس</span>'}`, `Scan ${L(esc(r.when || ''))}${r.minutes ? ` · took ${L(String(r.minutes))} min` : ''}${latest ? '' : ' · <span class="c-warn">fixing works from the latest scan only</span>'}`);
  const c = r.counts || {};
  $('guardCounts').innerHTML = ['critical', 'high', 'medium', 'low', 'info'].map((k) => `<span class="sev ${k}">${SEV[k]} <b>${c[k] || 0}</b></span>`).join('');
  const all = r.findings || [];
  const list = all.filter((f) => !f.ignored);
  $('guardFindings').innerHTML = list.length ? list.map((f) => {
    const can = f.fixable && latest;
    const manual = f.fixable ? (latest ? '' : T('شغّل فحص جديد عشان تصلحه', 'Run a new scan to fix it')) : (f.advice ? T('ما ينصلح تلقائياً: سوّ الخطوات اللي فوق', "Can't be fixed automatically: follow the steps above") : T('ما يحتاج شي', 'Nothing needed'));
    return `<label class="gf ${esc(f.severity)}">
      <input type="checkbox" data-id="${esc(f.id)}" data-sev="${esc(f.severity)}" data-cat="${esc(f.category)}"${can ? '' : ' disabled'}>
      <div class="gf-main">
        <div class="gf-top"><span class="sev ${esc(f.severity)}">${SEV[f.severity] || f.severity}</span><span class="gf-cat">${esc(f.categoryAr || f.category)}</span><span class="gf-res" data-res="${esc(f.id)}"></span></div>
        <div class="gf-title">${esc(f.title)}</div>
        ${f.why ? `<div class="gf-why">${esc(f.why)}</div>` : ''}
        ${f.advice ? `<div class="gf-adv">${esc(f.advice)}</div>` : ''}
        ${f.item ? `<pre class="gf-item">${esc(f.item)}</pre>` : ''}
        <div class="gf-foot"><div class="gf-fix">${can ? T('الإصلاح: ', 'Fix: ') + esc(f.fixAr || T('تلقائي مع نسخة احتياطية', 'automatic, with a backup')) : esc(manual)}</div>
          <button class="btn ghost small gf-ign" data-i="${all.indexOf(f)}" onclick="guardIgnore(event, this.dataset.i)" title="${T('أعرف هالشي، لا تطلّعه مرة ثانية', "I know this, don't show it again")}">${T('تجاهل', 'Ignore')}</button></div>
      </div></label>`;
  }).join('') : (r.ignored ? T('<div class="empty">ما فيه تنبيهات غير اللي تجاهلتها ✓</div>', '<div class="empty">Nothing besides what you ignored ✓</div>')
    : T('<div class="empty">ما لقى أي مشكلة ✓ جهازك نظيف.</div>', '<div class="empty">No problems found ✓ Your PC is clean.</div>'));
  renderGuardIgnored();
  const ch = r.changes || [];
  const added = ch.filter((x) => x.change === 'added');
  const updated = ch.filter((x) => x.change === 'updated');
  const removed = ch.length - added.length - updated.length;
  $('guardChangesWrap').style.display = ch.length ? '' : 'none';
  $('guardChangesSum').textContent = updated.length
    ? T(`شنو تغيّر من الفحص اللي قبله (${added.length} جديد، ${updated.length} تحدّث، ${removed} انشال)`, `What changed since the previous scan (${added.length} new, ${updated.length} updated, ${removed} removed)`)
    : T(`شنو تغيّر من الفحص اللي قبله (${added.length} جديد، ${removed} انشال)`, `What changed since the previous scan (${added.length} new, ${removed} removed)`);
  const chLabel = (c) => c === 'added' ? T('＋ انضاف', '＋ added') : c === 'updated' ? T('↻ تحدّث', '↻ updated') : T('－ انشال', '－ removed');
  $('guardChanges').innerHTML = ch.map((x) => `<div class="gc ${esc(x.change)}"><span>${chLabel(x.change)}</span><b>${esc(x.kindAr || x.kind)}</b><code>${esc(x.item)}</code>${x.old ? `<code class="gc-old">${T('قبل: ', 'before: ')}${esc(x.old)}</code>` : ''}</div>`).join('');
  updateGuardFixBtn();
}

// ---- ignore list: findings the owner knows. They stay out of the counts and the fix list.
function renderGuardIgnored() {
  const ign = (S.guard && S.guard.ignore) || [];
  $('guardIgnWrap').style.display = ign.length ? '' : 'none';
  $('guardIgnSum').textContent = T(`المتجاهلة (${ign.length})`, `Ignored (${ign.length})`);
  $('guardIgn').innerHTML = ign.map((e, i) => `<div class="gi"><div class="gi-main"><b>${esc(e.title || '')}</b><code>${esc((e.item || '').split('\n')[0])}</code></div>
    <button class="btn ghost small" data-i="${i}" onclick="guardUnignore(this.dataset.i)">${T('رجّعه', 'Bring back')}</button></div>`).join('');
}
function guardIgnoreDone(d, msg) {
  call('gbGuardLoad').then((x) => {
    S.guard = (x && x.info) || S.guard;
    S.guard.ignore = d.ignore || [];
    renderGuardHistory();
    if (d.report) renderGuardReport(d.report); else renderGuardIgnored();
    toast(msg);
  }).catch(() => {});
}
function guardIgnore(ev, i) {
  ev.preventDefault(); ev.stopPropagation();
  const f = S.guardReport && S.guardReport.findings[+i];
  if (!f) return;
  call('gbGuardIgnore', S.guardReport.name, f.key, f.title, f.item, true).then((d) => {
    if (d && d.ok) guardIgnoreDone(d, T('ما راح يطلع لك هالتنبيه مرة ثانية. ترجّعه من «المتجاهلة» تحت.', "You won't see this again. Bring it back from \"Ignored\" below."));
  }).catch(() => {});
}
function guardUnignore(i) {
  const e = ((S.guard && S.guard.ignore) || [])[+i];
  if (!e || !S.guardReport) return;
  call('gbGuardIgnore', S.guardReport.name, e.key, '', '', false).then((d) => {
    if (d && d.ok) guardIgnoreDone(d, T('رجع التنبيه للقائمة ✓', 'The warning is back in the list ✓'));
  }).catch(() => {});
}

function guardSelect(mode) {
  document.querySelectorAll('#guardFindings input[type=checkbox]:not(:disabled)').forEach((c) => {
    c.checked = mode === 'all' || (mode === 'danger' && (c.dataset.sev === 'critical' || c.dataset.sev === 'high'));
  });
  updateGuardFixBtn();
}

function guardSelected() { return [...document.querySelectorAll('#guardFindings input[type=checkbox]:checked:not(:disabled)')]; }
function updateGuardFixBtn() {
  const n = guardSelected().length;
  $('guardFixBtn').dataset.off = n ? '' : '1';
  $('guardFixBtn').disabled = S.toolBusy || !n;
}
document.addEventListener('change', (e) => { if (e.target.closest('#guardFindings')) updateGuardFixBtn(); });

async function guardFix() {
  const sel = guardSelected();
  if (!sel.length || S.toolBusy || !S.guardReport) return;
  if (!await modal(T('إصلاح المحدد', 'Fix selected'), T(`بيصلح ${sel.length} مشكلة. قبل كل تعديل تنحفظ نسخة احتياطية، وتقدر ترجّع كل شي من «سجل الإصلاحات».`, `This fixes ${sel.length} problems. A backup is saved before every change, and you can undo everything from "Fix history".`), T('صلّح', 'Fix'))) return;
  let closeBrowsers = false;
  if (sel.some((c) => c.dataset.cat === 'browser')) {
    closeBrowsers = await modal(T('تسكير المتصفح', 'Close the browser'), T('عشان تنحذف ملفات الإضافات، لازم يتسكّر المتصفح. احفظ أي شي مفتوح فيه.<br><br>لو اخترت «لا»، الإضافات تنمنع بس، وتنحذف لما تفتح المتصفح مرة ثانية.', 'To delete the extension files, the browser has to close. Save anything open in it.<br><br>If you choose "No", the extensions are only blocked, and they are deleted the next time you open the browser.'), T('سكّره', 'Close it'), false);
  }
  setToolBusy(true);
  toast(T('جاري الإصلاح...', 'Fixing...'));
  call('gbGuardFix', S.guardReport.name, sel.map((c) => c.dataset.id), closeBrowsers).catch(() => setToolBusy(false));
}

function onGuardFixed(r) {
  setToolBusy(false);
  toast(r.message || T('انتهى', 'Finished'), r.ok ? '' : 'warn');
  (r.items || []).forEach((it) => {
    const el = document.querySelector(`.gf-res[data-res="${CSS.escape(it.id)}"]`);
    if (el) { el.textContent = (it.ok ? '✓ ' : '✗ ') + (it.message || ''); el.className = 'gf-res ' + (it.ok ? 'ok' : 'bad'); }
    const cb = document.querySelector(`#guardFindings input[data-id="${CSS.escape(it.id)}"]`);
    if (cb && it.ok) { cb.checked = false; cb.disabled = true; }
  });
  if (r.info) { S.guard = r.info; renderGuardRuns(S.guard.runs); }
  updateGuardFixBtn();
  if (r.needRestart) modal(T('يحتاج إعادة تشغيل', 'Restart needed'), T('بعض الإصلاحات تتفعّل بعد إعادة تشغيل الجهاز. بعدها سوّ فحص جديد عشان تتأكد إن كل شي تمام.', 'Some fixes take effect after a restart. Then run a new scan to make sure everything is fine.'), T('تمام', 'OK'), false, true);
}

function renderGuardRuns(runs) {
  runs = runs || [];
  $('guardRuns').innerHTML = runs.length ? runs.map((r) => T(`
    <details class="grun">
      <summary><span class="grun-when">${L(esc(r.when))}</span> · صلّح ${r.ok} من ${(r.items || []).length}
        ${r.restored ? '<span class="chip off">انرجع</span>' : `<button class="btn ghost small tool-act" onclick="event.preventDefault();guardRestore('${esc(r.name)}')"><svg><use href="#i-undo"/></svg>رجوع</button>`}</summary>
      ${(r.items || []).map((it) => `<div class="grun-item ${it.ok ? 'ok' : 'bad'}">${it.ok ? '✓' : '✗'} ${esc(it.title)} <span>${esc(it.message)}</span></div>`).join('')}
    </details>`, `
    <details class="grun">
      <summary><span class="grun-when">${L(esc(r.when))}</span> · fixed ${r.ok} of ${(r.items || []).length}
        ${r.restored ? '<span class="chip off">undone</span>' : `<button class="btn ghost small tool-act" onclick="event.preventDefault();guardRestore('${esc(r.name)}')"><svg><use href="#i-undo"/></svg>Undo</button>`}</summary>
      ${(r.items || []).map((it) => `<div class="grun-item ${it.ok ? 'ok' : 'bad'}">${it.ok ? '✓' : '✗'} ${esc(it.title)} <span>${esc(it.message)}</span></div>`).join('')}
    </details>`)).join('') : T('<div class="foot">ما فيه إصلاحات للحين.</div>', '<div class="foot">No fixes yet.</div>');
  setToolBusy(!!S.toolBusy);
}

async function guardRestore(name) {
  if (S.toolBusy) return;
  if (!await modal(T('رجوع الإصلاح', 'Undo the fix'), T('بيرجّع كل شي غيّره هذا الإصلاح مثل ما كان (الريجستري، الملفات من الحجر، المهام، الشهادات).<br><br>إعدادات Windows Defender وجدار الحماية تضل شغّالة، لأن رجوعها يضعّف حماية الجهاز.', 'Brings back everything this fix changed (registry, files from quarantine, tasks, certificates).<br><br>Windows Defender and firewall settings stay on, because undoing them weakens the PC protection.'), T('رجّع', 'Undo'))) return;
  setToolBusy(true);
  call('gbGuardRestore', name).catch(() => setToolBusy(false));
}

function onGuardRestored(d) {
  setToolBusy(false);
  const r = d.result || {};
  if (d.info) { S.guard = d.info; renderGuardRuns(S.guard.runs); }
  let html = esc(r.message || '');
  if ((r.skipped || []).length) html += T(`<br><br>تضل شغّالة (للأمان): ${esc(r.skipped.join('، '))}`, `<br><br>Stays on (for safety): ${esc(r.skipped.join(', '))}`);
  if ((r.problems || []).length) html += T(`<br><br>ما رجع:<br>${r.problems.map(esc).join('<br>')}`, `<br><br>Not restored:<br>${r.problems.map(esc).join('<br>')}`);
  modal(T('الرجوع', 'Undo'), html, T('تمام', 'OK'), false, true);
}

function guardCompare() {
  const a = $('guardOld').value, b = $('guardNew').value;
  if (!a || !b || a === b) { toast(T('اختار فحصين مختلفين', 'Pick two different scans'), 'warn'); return; }
  const [older, newer] = a < b ? [a, b] : [b, a];
  call('gbGuardCompare', older, newer).then((d) => {
    if (!d) return;
    const li = (f) => `<div class="gd-item"><span class="sev ${esc(f.severity)}">${SEV[f.severity] || ''}</span> ${esc(f.title)} <code>${esc((f.item || '').split('\n')[0])}</code></div>`;
    $('guardDiff').innerHTML = T(`
      <div class="gd-sum"><span class="c-hot">جديد: ${(d.new || []).length}</span> · <span>انحل: ${(d.solved || []).length}</span> · <span class="c-muted">باقي مثل ما هو: ${d.still || 0}</span></div>
      ${(d.new || []).length ? `<div class="gd-h">ظهر جديد</div>${d.new.map(li).join('')}` : ''}
      ${(d.solved || []).length ? `<div class="gd-h">انحل أو انشال</div>${d.solved.map(li).join('')}` : ''}`, `
      <div class="gd-sum"><span class="c-hot">New: ${(d.new || []).length}</span> · <span>Solved: ${(d.solved || []).length}</span> · <span class="c-muted">Unchanged: ${d.still || 0}</span></div>
      ${(d.new || []).length ? `<div class="gd-h">Newly found</div>${d.new.map(li).join('')}` : ''}
      ${(d.solved || []).length ? `<div class="gd-h">Solved or removed</div>${d.solved.map(li).join('')}` : ''}`);
  }).catch(() => {});
}

/* ------------------------------------------------------------ app updates (GitHub) */
function renderUpdate(u) {
  if (!u) return;
  S.upd = u;
  const v = esc(u.version || ''), busy = u.state === 'downloading' || u.state === 'installing';
  const can = (u.state === 'available' || u.state === 'error') && u.installable;
  const status = {
    idle: T(`عندك النسخة ${esc(u.current)}.`, `You have version ${esc(u.current)}.`),
    checking: T('يشيّك على GitHub...', 'Checking GitHub...'),
    latest: T(`عندك آخر نسخة (${esc(u.current)}) ✓`, `You have the latest version (${esc(u.current)}) ✓`),
    available: T(`فيه نسخة جديدة: <b class="ltr">${v}</b> (عندك ${esc(u.current)}).`, `A new version is out: <b class="ltr">${v}</b> (you have ${esc(u.current)}).`),
    downloading: T(`ينزّل النسخة ${v}... ${u.pct || 0}%`, `Downloading version ${v}... ${u.pct || 0}%`),
    installing: T('يثبّت التحديث. البرنامج بيتسكّر شوي ويرجع يفتح لحاله.', 'Installing the update. The program will close for a moment and open again by itself.'),
    error: `<span class="c-warn">${esc(u.err || '')}</span>`,
  }[u.state] || '';
  const avail = u.state === 'available' && !u.installable ? T(' <span class="c-warn">هالنسخة ما تتثبت من داخل البرنامج، نزّلها من صفحة GitHub.</span>', ' <span class="c-warn">This version can\'t be installed from inside the app; download it from the GitHub page.</span>') : '';
  $('updStatus').innerHTML = status + avail + (u.checked && !busy && u.state !== 'checking' ? T(` <span class="c-muted">· آخر فحص ${L(esc(u.checked))}</span>`, ` <span class="c-muted">· last checked ${L(esc(u.checked))}</span>`) : '');
  $('updBtn').style.display = can ? '' : 'none';
  $('updCheckBtn').disabled = busy || u.state === 'checking';
  $('updProg').style.display = u.state === 'downloading' ? '' : 'none';
  $('updBar').style.width = (u.pct || 0) + '%';
  $('updAuto').checked = !!u.auto;
  if ($('updInstallAuto')) $('updInstallAuto').checked = !!u.install;
  $('updCur').textContent = u.current || '';
  $('updDot').hidden = $('updDot2').hidden = !(u.version && (u.state === 'available' || busy));
  const show = u.version && (u.state === 'available' || busy || (u.state === 'error' && u.version));
  $('updBanner').style.display = show ? '' : 'none';
  if (show) {
    $('updBannerTitle').textContent = busy ? (u.state === 'installing' ? T('يثبّت التحديث...', 'Installing the update...') : T(`ينزّل التحديث... ${u.pct || 0}%`, `Downloading the update... ${u.pct || 0}%`))
      : T(`فيه نسخة جديدة من Smile Booster: ${u.version}`, `A new version of Smile Booster is out: ${u.version}`);
    $('updBannerSub').textContent = u.state === 'error' ? (u.err || '') : T('التحديث ياخذ دقيقة، وإعداداتك تبقى مثل ما هي.', 'The update takes about a minute, and your settings stay as they are.');
  }
  document.querySelectorAll('.upd-go').forEach((b) => { b.disabled = busy || !u.installable; });
}
// ---- scheduled maintenance
const MT_DAYS = () => EN ? ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'] : ['الأحد', 'الإثنين', 'الثلاثاء', 'الأربعاء', 'الخميس', 'الجمعة', 'السبت'];
function loadMaint() { call('gbMaintLoad').then(renderMaint).catch(() => {}); }
function mtReportHTML(r) {
  const lines = (r.lines || []).map((l) => `<div class="mt-line"><span class="pre-ic ${l.ok ? 'ok' : 'warn'}" aria-hidden="true">${l.ok ? '✓' : '!'}</span>
    <div class="pre-main"><b>${esc(l.title)}</b><span>${esc(l.detail)}</span></div></div>`).join('');
  const how = r.manual ? T('شغّلتها بنفسك', 'started by you') : T('بالموعد', 'on schedule');
  return `<div class="mt-when">${L(esc(r.when))} · ${how}${r.minutes ? T(` · ${r.minutes} دقيقة`, ` · ${r.minutes} min`) : ''}</div>${lines}`;
}
function renderMaint(d) {
  if (!d) return;
  S.maint = d;
  const m = d.settings || {};
  $('mtOn').checked = !!m.on;
  const days = new Set(m.days || []);
  $('mtDays').innerHTML = MT_DAYS().map((n, i) => `<button class="mt-day ${days.has(i) ? 'on' : ''}" data-day="${i}" aria-pressed="${days.has(i)}" onclick="maintDay(this)">${n}</button>`).join('');
  $('mtTime').value = m.time || '04:00';
  const tasks = new Set(m.tasks || []);
  document.querySelectorAll('#page-maint [data-task]').forEach((c) => { c.checked = tasks.has(c.dataset.task); });
  $('mtNext').textContent = !m.on ? T('الصيانة طافية. شغّلها من فوق.', 'Maintenance is off. Turn it on above.')
    : !days.size ? T('اختار يوم واحد على الأقل.', 'Pick at least one day.')
      : d.next ? T(`الموعد الجاي: ${MT_DAYS()[d.nextDay]} الساعة ${d.next.slice(11)}`, `Next run: ${MT_DAYS()[d.nextDay]} at ${d.next.slice(11)}`) : '';
  $('mtRun').disabled = !!d.busy;
  if (!d.busy) $('mtProg').textContent = '';
  const reps = d.reports || [];
  $('mtReport').innerHTML = reps.length ? mtReportHTML(reps[0]) : `<div class="sub">${T('ما سوّت صيانة للحين. اضغط «شغّل الصيانة الحين» أو انتظر الموعد.', 'No maintenance yet. Press "Run maintenance now" or wait for the scheduled time.')}</div>`;
  $('mtOlderWrap').style.display = reps.length > 1 ? '' : 'none';
  $('mtOlder').innerHTML = reps.slice(1).map((r) => `<div style="margin-top:12px">${mtReportHTML(r)}</div>`).join('');
}
function maintDay(btn) {
  btn.classList.toggle('on');
  btn.setAttribute('aria-pressed', btn.classList.contains('on'));
  maintSave();
}
function maintSave() {
  const m = {
    on: $('mtOn').checked,
    days: [...document.querySelectorAll('#mtDays .mt-day.on')].map((b) => +b.dataset.day),
    time: $('mtTime').value || '04:00',
    tasks: [...document.querySelectorAll('#page-maint [data-task]')].filter((c) => c.checked).map((c) => c.dataset.task),
  };
  call('gbMaintSave', m).then(renderMaint).catch(() => {});
}
function maintRun() {
  $('mtRun').disabled = true;
  $('mtProg').textContent = T('بدت الصيانة...', 'Maintenance started...');
  call('gbMaintRun').catch(() => {});
}

// ---- pre-stream check
function preRun() {
  $('preCard').style.display = '';
  $('preSum').className = 'pre-sum';
  $('preSum').textContent = T('يفحص...', 'Checking...');
  $('preList').innerHTML = '';
  call('gbPreStream').catch(() => {});
  $('preCard').scrollIntoView({ behavior: 'smooth', block: 'nearest' });
}
function renderPre(d) {
  if (!d) return;
  $('preCard').style.display = '';
  const items = d.items || [];
  const icon = { ok: '✓', warn: '!', bad: '✕', wait: '' };
  const groups = [['net', ''], ['apps', T('البرامج', 'Apps')], ['pc', T('الجهاز', 'PC')]];
  $('preList').innerHTML = groups.map(([g, name]) => {
    const rows = items.filter((it) => it.group === g);
    if (!rows.length) return '';
    return (name ? `<div class="pre-grp">${name}</div>` : '') + rows.map((it) => `<div class="pre-row"><span class="pre-ic ${esc(it.state)}" aria-hidden="true">${icon[it.state] || ''}</span>
      <div class="pre-main"><b>${esc(it.title)}</b><span>${esc(it.detail)}</span></div>
      ${it.fix ? `<button class="btn small ${it.state === 'bad' ? 'primary' : ''}" data-fix="${esc(it.fix)}" onclick="preFix(this)">${esc(it.fixLabel || T('صلّح', 'Fix'))}</button>` : ''}</div>`).join('');
  }).join('');
  const need = items.filter((it) => it.state === 'warn' || it.state === 'bad').length;
  const sum = $('preSum');
  $('preAgain').disabled = !!d.running;
  if (d.running) { sum.className = 'pre-sum'; sum.textContent = T('يفحص... الإنترنت ياخذ كم ثانية.', 'Checking... the internet test takes a few seconds.'); return; }
  sum.className = 'pre-sum' + (need ? '' : ' good');
  sum.textContent = need ? T(`فيه ${need} أشياء تحتاج انتباهك قبل البث.`, `${need} things need your attention before you go live.`) : T('كل شي جاهز للبث ✓ بالتوفيق!', 'Everything is ready to go live ✓ Good luck!');
}
function preFix(btn) {
  const fix = btn.dataset.fix;
  if (fix === 'clean') { go('clean'); return; }
  btn.disabled = true;
  btn.textContent = T('لحظة...', 'One moment...');
  call('gbPreFix', fix).catch(() => {});
}

// ---- NVIDIA driver alert
function renderNv(n) {
  if (!n) return;
  S.nv = n;
  const vn = { nvidia: 'NVIDIA', amd: 'AMD', intel: 'Intel' }[n.vendor] || '';
  const iv = `<b class="ltr">${esc(n.installed || '')}</b>`, lv = `<b class="ltr">${esc(n.latest || '')}</b>`, age = L(String(n.age_days));
  let st;
  if (n.checking) st = vn ? T(`يشيّك على موقع ${vn}...`, `Checking ${vn}...`) : T('يشيّك على تعريف كرت الشاشة...', 'Checking the graphics driver...');
  else if (n.err) st = `<span class="c-warn">${esc(n.err)}</span>`;
  else if (!n.installed) st = T('ما لقينا كرت شاشة نقدر نشيّك على تعريفه، أو البرنامج ما شيّك للحين.', "No graphics card we can check was found, or it hasn't checked yet.");
  else if (n.latest && n.newer) st = T(`فيه تعريف ${vn} جديد: ${lv} (عندك ${iv}).`, `A new ${vn} driver is out: ${lv} (you have ${iv}).`);
  else if (n.latest) st = T(`تعريفك آخر نسخة (${iv}) ✓`, `Your driver is the latest (${iv}) ✓`);
  else if (n.old) st = T(`تعريف ${esc(n.gpu)} (${iv}) عمره ${age} يوم، وغالباً فيه أجدد على موقع ${vn} الرسمي.`, `The ${esc(n.gpu)} driver (${iv}) is ${n.age_days} days old; ${vn}'s official site likely has a newer one.`);
  else if (n.age_days >= 0) st = T(`تعريفك: ${iv} (عمره ${age} يوم) ✓`, `Your driver: ${iv} (${n.age_days} days old) ✓`);
  else st = T(`تعريفك: ${iv}`, `Your driver: ${iv}`);
  if (n.checked && !n.checking) st += T(` <span class="c-muted">· آخر فحص ${L(esc(n.checked))}</span>`, ` <span class="c-muted">· last checked ${L(esc(n.checked))}</span>`);
  $('nvStatus').innerHTML = st;
  $('nvCheckBtn').disabled = !!n.checking;
  $('nvOpenBtn').style.display = (n.latest && n.newer) || n.old ? '' : 'none';
  $('nvAuto').checked = !!n.auto;
  $('nvBanner').style.display = n.banner ? '' : 'none';
  if (n.banner && n.old && !n.latest) {
    $('nvBannerTitle').textContent = T(`تعريف كرت الشاشة عمره ${n.age_days} يوم`, `Your graphics driver is ${n.age_days} days old`);
    $('nvBannerSub').textContent = T(`عندك ${n.installed}. غالباً فيه أجدد على موقع ${vn} الرسمي.`, `You have ${n.installed}. ${vn}'s official site likely has a newer one.`);
  } else if (n.banner) {
    $('nvBannerTitle').textContent = T(`فيه تعريف ${vn} جديد: ${n.latest}`, `A new ${vn} driver is out: ${n.latest}`);
    $('nvBannerSub').textContent = T(`عندك ${n.installed}. التحميل من موقع ${vn} الرسمي.`, `You have ${n.installed}. Download it from ${vn}'s official site.`);
  }
}
function nvCheck() { call('gbNvCheck').catch(() => {}); }
function nvAuto(on) { call('gbNvAuto', on).then(renderNv).catch(() => {}); }
function nvDismiss() { call('gbNvDismiss').then(renderNv).catch(() => {}); }

function updCheck() { call('gbUpdateCheck').catch(() => {}); }
function updAuto(on) { call('gbUpdateAuto', on).then(renderUpdate).catch(() => {}); }
function updPage() { if (S.upd && S.upd.page) call('gbOpenURL', S.upd.page); }
const clLabel = (e) => (EN ? e.label_en : e.label_ar) || e.version;
const clItems = (e) => (e.items || []).map((it) => `<li>${esc(EN ? it.en : it.ar)}</li>`).join('');
function loadChangelog() {
  call('gbChangelog').then((d) => {
    const log = (d && d.log) || [];
    const cur = log.find((e) => e.version === d.current) || log[0];
    $('clCurrent').innerHTML = cur ? clItems(cur) : '';
    $('clOlder').innerHTML = log.filter((e) => e !== cur).map((e) => `<details class="cl-ver"><summary><span dir="auto">${esc(clLabel(e))}</span></summary><ul class="cl-list">${clItems(e)}</ul></details>`).join('');
  }).catch(() => {});
}
async function updInstall() {
  const u = S.upd || {};
  if (!u.installable) { updPage(); return; }
  const mb = u.size ? Math.round(u.size / 1048576) : 0;
  let news = '';
  try {
    const n = await call('gbUpdateNews');
    if (n && n.ok && (n.news || []).length) {
      news = `<div class="upd-news">${n.news.map((e) => `${n.news.length > 1 ? `<h3 class="ltr">${esc(clLabel(e))}</h3>` : ''}<ul class="cl-list">${clItems(e)}</ul>`).join('')}</div>`;
    }
  } catch (e) { /* no list: the dialog still works */ }
  const head = news ? T('<b>اللي بينضاف لو حدّثت:</b>', '<b>What you get by updating:</b>') + news : T('فيه نسخة جديدة جاهزة.', 'A new version is ready.');
  const foot = T(`<div class="foot" style="margin-top:14px">التحديث${mb ? ` (${mb} ميقا)` : ''} ينزل من GitHub، والبرنامج يتأكد إن الملف سليم، بعدين يتسكّر شوي ويرجع يفتح لحاله. لو تسجّل الحين، التسجيل ينحفظ أول. وإعداداتك تبقى مثل ما هي.</div>`,
    `<div class="foot" style="margin-top:14px">The update${mb ? ` (${mb} MB)` : ''} comes from GitHub and the program checks the file, then closes for a moment and opens again by itself. If you're recording, the recording is saved first. Your settings stay as they are.</div>`);
  if (!await modal(T(`تحديث إلى ${u.version}`, `Update to ${u.version}`), head + foot, T('حدّث الحين', 'Update now'))) return;
  call('gbUpdateInstall').catch(() => {});
}

/* ------------------------------------------------------------ about */
function renderAbout() {
  $('aboutVer').textContent = S.version || '';
  const logo = document.querySelector('.brand-logo');
  if (logo && !$('aboutLogo').src) $('aboutLogo').src = logo.src;
}

/* ------------------------------------------------------------ screen colours */
const COL_NEUTRAL = () => ({ brightness: [50, 50, 50], contrast: [50, 50, 50], gamma: [1, 1, 1], vibrance: 50 });
S.col = { info: null, dev: '', ch: 'all', adj: COL_NEUTRAL(), dirty: false, timer: 0, editing: '' };

function loadColors() {
  document.querySelectorAll('.col-strip i').forEach((el, i) => { const v = Math.round(i * 255 / 15); el.style.background = `rgb(${v},${v},${v})`; });
  call('gbColorLoad').then(renderColors).catch(() => {});
}

function colScreen() { return ((S.col.info && S.col.info.screens) || []).find((x) => x.device === S.col.dev) || {}; }
function colScreenLabel(dev) {
  const sc = ((S.col.info && S.col.info.screens) || []).find((x) => x.device === dev);
  if (!sc) return L(dev.replace('\\\\.\\', ''));
  return T('شاشة ', 'Monitor ') + sc.number + (sc.name ? ' · ' + sc.name : '');
}

function renderColors(d) {
  if (!d) return;
  S.col.info = d;
  const screens = d.screens || [];
  if (!screens.some((x) => x.device === S.col.dev)) S.col.dev = ((screens.find((x) => x.primary) || screens[0]) || {}).device || '';
  $('colScreens').innerHTML = screens.length ? screens.map((x) => `<button class="${x.device === S.col.dev ? 'on' : ''}" data-dev="${esc(x.device)}" onclick="colorPickScreen(this.dataset.dev)">${esc(colScreenLabel(x.device))}${x.primary ? T(' (الرئيسية)', ' (main)') : ''}</button>`).join('')
    : `<span class="muted" style="padding:6px 10px">${T('ما لقينا شاشات', 'No screens found')}</span>`;
  if (!S.col.dirty) S.col.adj = JSON.parse(JSON.stringify((d.current || {})[S.col.dev] || COL_NEUTRAL()));
  const vib = !!colScreen().vibrance;
  $('colVib').disabled = !vib; $('colVibNote').style.display = vib ? 'none' : '';
  colorSliders(); renderColorProfiles(); renderColorGames(); renderColorCM();
}

function renderColorCM() {
  const dev = S.col.dev;
  if (!dev) { $('colCM').innerHTML = ''; return; }
  call('gbColorCMList', dev).then((list) => {
    if (dev !== S.col.dev) return;
    list = (list || []).slice().sort((a, b) => (b.linked - a.linked) || a.name.localeCompare(b.name));
    const mine = (S.col.info && S.col.info.profiles) || [];
    const added = (f) => mine.some((p) => p.icc && p.icc.toLowerCase() === f.toLowerCase() && p.monitor === dev);
    $('colCM').innerHTML = list.length ? list.map((x) => `<div class="col-prof"><div class="cp-main"><div class="cp-name">${esc(x.name)}</div>
        <div class="cp-sub" dir="auto">${esc(x.file)}${x.linked ? ' · ' + T('مربوط بهالشاشة', 'linked to this screen') : ''}${x.hasCurve ? '' : ' · ' + T('يأثر على الصور والمتصفح بس، مب الألعاب', 'affects photos and browsers only, not games')}</div></div>
        ${added(x.file) ? `<span class="chip shield">${T('مضاف ✓', 'Added ✓')}</span>` : `<button class="btn small primary" data-f="${esc(x.file)}" onclick="colorImport(this.dataset.f)"><svg><use href="#i-plus"/></svg>${T('أضف', 'Add')}</button>`}</div>`).join('')
      : `<div class="foot" style="margin:0">${T('ما فيه بروفايلات شاشة في إدارة الألوان للحين. لو عندك ملف ICC من موقع الشاشة، اضغط «افتح إدارة الألوان» وأضفه هناك، بعدين ارجع واضغط «تحديث القائمة».', 'No display profiles in Color Management yet. If you have an ICC file from the monitor maker, press "Open Color Management" and add it there, then come back and press "Refresh list".')}</div>`;
  }).catch(() => {});
}
function colorImport(file) {
  call('gbColorImport', S.col.dev, file).then((d) => {
    renderColors(d);
    toast(T('انضاف لبروفايلاتك ✓ اضغط «شغّله» عشان تستخدمه', 'Added to your profiles ✓ Press "Use" to switch to it'));
  }).catch(() => {});
}
function colorOpenCM() {
  call('gbColorCMOpen').then((ok) => toast(ok ? T('فتحت لك إدارة الألوان. لما تخلص ارجع واضغط «تحديث القائمة»', 'Color Management is open. When you are done, come back and press "Refresh list"') : T('ما قدرنا نفتح إدارة الألوان', "Couldn't open Color Management"), ok ? '' : 'warn')).catch(() => {});
}

function colorPickScreen(dev) {
  if (S.col.dirty) call('gbColorEndPreview', S.col.dev).catch(() => {});
  S.col.dev = dev; S.col.dirty = false; S.col.editing = '';
  call('gbColorLoad').then(renderColors).catch(() => {});
}

function colorSliders() {
  const a = S.col.adj, c = S.col.ch === 'all' ? 0 : Number(S.col.ch);
  $('colBright').value = a.brightness[c]; $('colContrast').value = a.contrast[c];
  $('colGamma').value = Math.round(a.gamma[c] * 100); $('colVib').value = a.vibrance;
  colorLabels();
}
function colorLabels() {
  const a = S.col.adj, c = S.col.ch === 'all' ? 0 : Number(S.col.ch);
  const mixed = (arr) => S.col.ch === 'all' && !(arr[0] === arr[1] && arr[1] === arr[2]);
  $('colBrightV').textContent = mixed(a.brightness) ? '~' + a.brightness[0] + '%' : a.brightness[c] + '%';
  $('colContrastV').textContent = mixed(a.contrast) ? '~' + a.contrast[0] + '%' : a.contrast[c] + '%';
  $('colGammaV').textContent = (mixed(a.gamma) ? '~' : '') + Number(a.gamma[c]).toFixed(2);
  $('colVibV').textContent = a.vibrance + '%';
  $('colVibV').classList.toggle('off', $('colVib').disabled);
}

function colorInput() {
  const a = S.col.adj, chs = S.col.ch === 'all' ? [0, 1, 2] : [Number(S.col.ch)];
  for (const c of chs) {
    a.brightness[c] = Number($('colBright').value);
    a.contrast[c] = Number($('colContrast').value);
    a.gamma[c] = Number($('colGamma').value) / 100;
  }
  a.vibrance = Number($('colVib').value);
  S.col.dirty = true;
  colorLabels();
  clearTimeout(S.col.timer);
  S.col.timer = setTimeout(() => call('gbColorPreview', S.col.dev, a).catch(() => {}), 40);
}

function colorReset() {
  S.col.adj = COL_NEUTRAL(); S.col.dirty = true;
  colorSliders();
  call('gbColorPreview', S.col.dev, S.col.adj).catch(() => {});
}

async function colorSave() {
  if (!S.col.dev) return;
  const name0 = esc(S.col.editing || '');
  const ok = await modal(T('حفظ البروفايل', 'Save profile'),
    `${T('اكتب اسم للبروفايل، مثلاً «تركوف ليل». لو الاسم موجود، ينحفظ فوقه.', 'Type a name for the profile, for example "Tarkov night". If the name exists, it is replaced.')}<br><br><input type="text" id="colNameIn" maxlength="40" value="${name0}" style="width:100%">`,
    T('احفظ', 'Save'));
  if (!ok) return;
  const name = ($('colNameIn').value || '').replace(/"/g, '').trim();
  if (!name) { toast(T('اكتب اسم للبروفايل', 'Type a profile name'), 'warn'); return; }
  const d = await call('gbColorSave', name, S.col.dev, colScreen().name || '', S.col.adj).catch(() => null);
  S.col.dirty = false; S.col.editing = name;
  renderColors(d);
  toast(T(`انحفظ «${name}» وصار شغّال ✓`, `"${name}" saved and switched on ✓`));
}

function colorUse(name) { call('gbColorUse', name).then((d) => { S.col.dirty = false; renderColors(d); }).catch(() => {}); }
function colorNormal() { call('gbColorNormal', S.col.dev).then((d) => { S.col.dirty = false; S.col.editing = ''; renderColors(d); }).catch(() => {}); }
function colorEdit(name) {
  const p = (S.col.info.profiles || []).find((x) => x.name === name);
  if (!p) return;
  S.col.dev = p.monitor; S.col.editing = p.name; S.col.dirty = true;
  S.col.adj = JSON.parse(JSON.stringify(p.adjust));
  renderColors(S.col.info);
  call('gbColorPreview', S.col.dev, S.col.adj).catch(() => {});
  toast(T(`تعدّل على «${name}» الحين. اضغط «احفظ كبروفايل» بنفس الاسم.`, `Editing "${name}" now. Press "Save as profile" with the same name.`));
}
async function colorDelete(name) {
  if (!await modal(T('حذف البروفايل', 'Delete profile'), T(`متأكد تبي تحذف «${esc(name)}»؟`, `Delete "${esc(name)}"?`), T('احذف', 'Delete'), true)) return;
  call('gbColorDelete', name).then(renderColors).catch(() => {});
}

function renderColorProfiles() {
  const d = S.col.info || {}, active = d.active || {};
  const list = d.profiles || [];
  const normalOn = !active[S.col.dev];
  let html = `<div class="col-prof ${normalOn ? 'on' : ''}"><div class="cp-main"><div class="cp-name">${T('ألوان عادية', 'Normal colors')}</div><div class="cp-sub">${esc(colScreenLabel(S.col.dev))} · ${T('بدون أي تغيير', 'no change at all')}</div></div>
    ${normalOn ? `<span class="chip live">${T('شغّال', 'On')}</span>` : `<button class="btn small" onclick="colorNormal()">${T('رجّعها عادية', 'Set normal')}</button>`}</div>`;
  html += list.map((p) => {
    const on = active[p.monitor] && active[p.monitor].toLowerCase() === p.name.toLowerCase();
    const a = p.adjust;
    const sub = p.icc ? `${esc(colScreenLabel(p.monitor))} · <span class="cp-tag">${T('من إدارة الألوان', 'from Color Management')}</span>` : `${esc(colScreenLabel(p.monitor))} · ${T('سطوع', 'brightness')} ${a.brightness[0]}% · ${T('تباين', 'contrast')} ${a.contrast[0]}% · ${T('جاما', 'gamma')} ${Number(a.gamma[0]).toFixed(2)}${a.vibrance > 50 ? ' · ' + T('تشبع', 'vibrance') + ' ' + a.vibrance + '%' : ''}`;
    const n = esc(JSON.stringify(p.name));
    return `<div class="col-prof ${on ? 'on' : ''}"><div class="cp-main"><div class="cp-name">${esc(p.name)}</div><div class="cp-sub">${sub}</div></div>
      ${on ? `<span class="chip live">${T('شغّال', 'On')}</span>` : `<button class="btn small primary" onclick='colorUse(${n})'>${T('شغّله', 'Use')}</button>`}
      ${p.icc ? '' : `<button class="btn small" onclick='colorEdit(${n})'>${T('تعديل', 'Edit')}</button>`}
      <button class="btn small ghost" title="${T('انسخ أمر الستريم دك', 'Copy the Stream Deck command')}" onclick='colorCopyCmd(${n})'><svg><use href="#i-copy"/></svg></button>
      <button class="btn small ghost" title="${T('حذف', 'Delete')}" onclick='colorDelete(${n})'><svg><use href="#i-x"/></svg></button></div>`;
  }).join('');
  if (!list.length) html += `<div class="foot">${T('ما حفظت أي بروفايل للحين. عدّل الألوان واضغط «احفظ كبروفايل».', 'No profiles yet. Adjust the colors and press "Save as profile".')}</div>`;
  $('colProfiles').innerHTML = html;
}

function colorCopyCmd(name) {
  const exe = (S.col.info && S.col.info.exe) || 'SmileBooster.exe';
  call('gbCopyText', `"${exe}" --color "${name}"`).then((ok) => toast(ok ? T('انتسخ الأمر ✓', 'Command copied ✓') : T('ما قدرنا ننسخ', "Couldn't copy"), ok ? '' : 'warn')).catch(() => {});
}
function colorShortcuts() { call('gbColorShortcuts').then(() => toast(T('فتحت لك المجلد. اسحب الملف على زر بالستريم دك ✓', 'Folder opened. Drag a file onto a Stream Deck key ✓'))).catch(() => {}); }

function renderColorGames() {
  const d = S.col.info || {}, games = d.games || {}, list = d.profiles || [];
  const opts = (sel) => list.map((p) => `<option value="${esc(p.name)}"${p.name === sel ? ' selected' : ''}>${esc(p.name)}</option>`).join('');
  const rows = Object.keys(games).sort().map((g) => `<div class="col-game"><div class="cg-exe">${esc(g)}</div>
      <select onchange="call('gbColorGame', ${esc(JSON.stringify(g))}, this.value).then(renderColors)">${opts(games[g])}</select>
      <button class="btn small ghost" title="${T('حذف', 'Delete')}" onclick="call('gbColorGame', ${esc(JSON.stringify(g))}, '').then(renderColors)"><svg><use href="#i-x"/></svg></button></div>`).join('');
  $('colGames').innerHTML = rows || `<div class="foot" style="margin:0">${T('ما فيه ألعاب مربوطة ببروفايل للحين.', 'No games linked to a profile yet.')}</div>`;
  $('colGameProfile').innerHTML = list.length ? opts('') : `<option value="">${T('احفظ بروفايل أول', 'Save a profile first')}</option>`;
  $('colGameList').innerHTML = [...new Set((d.known || []).map((x) => String(x).toLowerCase()))].map((x) => `<option value="${esc(x)}">`).join('');
}

function colorAddGame() {
  let exe = ($('colGameExe').value || '').trim().toLowerCase();
  const prof = $('colGameProfile').value;
  if (!exe || !prof) { toast(T('اكتب ملف اللعبة واختار بروفايل', 'Type the game file and pick a profile'), 'warn'); return; }
  if (!exe.endsWith('.exe')) exe += '.exe';
  call('gbColorGame', exe, prof).then((d) => { $('colGameExe').value = ''; renderColors(d); }).catch(() => {});
}
document.addEventListener('click', (e) => {
  const b = e.target.closest('#colChannel button');
  if (!b) return;
  S.col.ch = b.dataset.v;
  document.querySelectorAll('#colChannel button').forEach((x) => x.classList.toggle('on', x === b));
  colorSliders();
});

/* ------------------------------------------------------------ processes */
function hue(name) { let h = 0; for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) % 360; return h; }
function avatar(name) {
  const h = hue(name);
  return `<div class="avatar" style="background:hsl(${h % 12} ${48 + h % 30}% ${12 + h % 9}%);color:#fff">${esc((name || '?').replace(/[^a-z0-9]/gi, '').charAt(0) || '?')}</div>`;
}

function loadProcs() { call('gbProcesses').catch(() => {}); }

function onProcs(list) {
  S.procs = list || [];
  renderProcs();
}

function renderProcs() {
  const q = $('procSearch').value.trim().toLowerCase();
  const { key, dir } = S.sort;
  let rows = S.procs.filter((p) => !q || p.key.includes(q) || (p.exe || '').toLowerCase().includes(q));
  rows.sort((a, b) => {
    if (a.running !== b.running) return a.running ? -1 : 1;
    let x = a[key], y = b[key];
    if (key === 'name') { x = a.key; y = b.key; return dir * (x < y ? -1 : x > y ? 1 : 0); }
    if (key === 'selected') { x = a.selected ? 1 : 0; y = b.selected ? 1 : 0; }
    return dir * ((x || 0) - (y || 0));
  });
  const html = rows.map((p) => {
    let ctrl;
    if (p.protected) ctrl = T('<span class="chip shield" title="برنامج نظام أو حماية ما ينفع يتوقف">محمي</span>', '<span class="chip shield" title="A system or protection app that can\'t be paused">Protected</span>');
    else ctrl = `<label class="switch"><input type="checkbox" data-proc="${esc(p.key)}" ${p.selected ? 'checked' : ''}><span class="knob"></span></label>`;
    let status = '';
    if (!p.running) status = T('<span class="chip off">مو شغال الحين — محفوظ بالقائمة</span>', '<span class="chip off">Not running now — kept in the list</span>');
    else if (p.suspended) status = T(`<span class="chip paused"><svg width="12" height="12" style="fill:currentColor"><use href="#i-pause"/></svg>موقوف (${p.suspended})</span>`, `<span class="chip paused"><svg width="12" height="12" style="fill:currentColor"><use href="#i-pause"/></svg>Paused (${p.suspended})</span>`);
    if (p.caution) status += `<div class="caution-text">${esc(p.caution)}</div>`;
    return `<tr>
      <td>${ctrl}</td>
      <td><div class="app-cell">${avatar(p.key)}<div style="min-width:0"><div class="app-name">${esc(p.name)}</div><div class="app-path" title="${esc(p.exe)}">${esc(p.exe || '')}</div></div></div></td>
      <td class="num">${p.running ? p.count : '—'}</td>
      <td class="num">${p.running ? (p.cpu || 0).toFixed(1) + '%' : '—'}</td>
      <td class="num">${p.running ? fmtMB(p.mem_mb || 0) : '—'}</td>
      <td class="status">${status}</td></tr>`;
  }).join('');
  $('procBody').innerHTML = html || T('<tr><td colspan="6" class="muted">ما فيه برامج</td></tr>', '<tr><td colspan="6" class="muted">No apps</td></tr>');
  const sel = S.procs.filter((p) => p.selected);
  const mem = sel.reduce((a, p) => a + (p.mem_mb || 0), 0);
  $('procFoot').textContent = T(`محدد للإيقاف: ${sel.length} برنامج • ذاكرتها الحين تقريباً ${fmtMB(mem)} • المعروض: ${rows.length} برنامج`, `Selected to pause: ${sel.length} apps • their memory now about ${fmtMB(mem)} • shown: ${rows.length} apps`);
  document.querySelectorAll('thead th[data-sort]').forEach((th) => th.classList.toggle('sorted', th.dataset.sort === key));
}

function bindProcs() {
  $('procSearch').addEventListener('input', renderProcs);
  $('procBody').addEventListener('change', (e) => {
    const name = e.target.dataset.proc;
    if (!name) return;
    const p = S.procs.find((x) => x.key === name);
    if (p) p.selected = e.target.checked;
    if (e.target.checked && p && p.caution) toast(p.name + ': ' + p.caution, 'warn');
    call('gbSetSuspend', name, e.target.checked).catch((err) => toast(String(err), 'err'));
    renderProcs();
  });
  document.querySelectorAll('thead th[data-sort]').forEach((th) => th.addEventListener('click', () => {
    const k = th.dataset.sort;
    S.sort = { key: k, dir: S.sort.key === k ? -S.sort.dir : (k === 'name' ? 1 : -1) };
    renderProcs();
  }));
}

/* ------------------------------------------------------------ games */
function renderGames() {
  const list = S.settings.games || [];
  $('gameList').innerHTML = list.length ? list.map((g) => T(`
    <div class="game-item">${avatar(g)}<div class="app-name">${esc(g)}</div>
      <button class="btn ghost x" data-game="${esc(g)}" title="حذف"><svg><use href="#i-x"/></svg></button></div>`, `
    <div class="game-item">${avatar(g)}<div class="app-name">${esc(g)}</div>
      <button class="btn ghost x" data-game="${esc(g)}" title="Remove"><svg><use href="#i-x"/></svg></button></div>`)).join('')
    : T('<div class="empty">ما ضفت ألعاب بنفسك. ألعاب المتاجر المعروفة تنكشف تلقائياً.</div>', `<div class="empty">You haven't added games yourself. Games from the known stores are detected automatically.</div>`);
}

async function addGame(name) {
  if (!name) return;
  try { S.settings = await call('gbAddGame', name); renderGames(); toast(T('تمت إضافة ', 'Added ') + name); } catch (e) { oops(T('ما انضافت اللعبة.', "The game wasn't added."), e); }
}

function bindGames() {
  $('gameFile').addEventListener('change', (e) => {
    const f = e.target.files[0];
    if (f) addGame(f.name.toLowerCase());
    e.target.value = '';
  });
  $('gameList').addEventListener('click', async (e) => {
    const b = e.target.closest('[data-game]');
    if (!b) return;
    S.settings = await call('gbRemoveGame', b.dataset.game);
    renderGames();
  });
}

function pickRunning() { call('gbRunningApps'); toast(T('جاري قراءة البرامج المفتوحة...', 'Reading open apps...')); }

async function onApps(apps) {
  if (!apps || !apps.length) { toast(T('ما لقيت برامج مفتوحة. شغّل اللعبة أول.', "No open apps found. Start the game first."), 'warn'); return; }
  const html = T('<div class="muted small">شغّل اللعبة أول، بعدين اختارها من هالقائمة:</div><div class="pick-list">', '<div class="muted small">Start the game first, then pick it from this list:</div><div class="pick-list">') +
    apps.map((a, i) => `<label><input type="checkbox" value="${esc(a.name)}" id="pk${i}">${avatar(a.name)}<div style="min-width:0"><div class="app-name">${esc(a.name)}</div><div class="app-path">${esc(a.exe)}</div></div></label>`).join('') + '</div>';
  if (await modal(T('اختار اللعبة', 'Pick the game'), html, T('إضافة', 'Add'))) {
    for (const el of document.querySelectorAll('.pick-list input:checked')) await addGame(el.value);
  }
}

/* ------------------------------------------------------------ cleaning */
function renderClean() {
  const sel = new Set(S.settings.clean_selected || []);
  $('cleanBody').innerHTML = S.targets.map((t) => `<tr>
    <td><label class="switch"><input type="checkbox" data-clean="${t.key}" ${sel.has(t.key) ? 'checked' : ''}><span class="knob"></span></label></td>
    <td>${esc(t.title)}${t.needs_admin && !S.admin ? T(' <span class="chip off">يحتاج مسؤول</span>', ' <span class="chip off">needs admin</span>') : ''}</td>
    <td>${t.scanned ? T(`${humanSize(t.size)} <span class="muted small">(${L(t.files.toLocaleString('en-US'))} ملف)</span>`, `${humanSize(t.size)} <span class="muted small">(${L(t.files.toLocaleString('en-US'))} files)</span>`) : '—'}</td>
    <td class="small muted">${esc(t.note || '')}</td></tr>`).join('');
}

function cleanBusy(on) {
  S.cleaning = on;
  $('scanBtn').disabled = on; $('cleanBtn').disabled = on;
  $('cleanProg').classList.toggle('busy', on);
}

function scanClean() {
  S.scanned = true;
  cleanBusy(true);
  $('cleanStatus').textContent = T('جاري الفحص...', 'Scanning...');
  call('gbCleanScan').catch((e) => { cleanBusy(false); oops(T('ما كمل الفحص.', "The look-over didn't finish."), e, scanClean); });
}

function onCleanScan(targets) {
  S.targets = targets;
  cleanBusy(false);
  renderClean();
  const sel = new Set(S.settings.clean_selected || []);
  const total = targets.filter((t) => sel.has(t.key)).reduce((a, t) => a + t.size, 0);
  $('cleanStatus').textContent = T('المحدد يحرر تقريباً: ', 'The selection frees about: ') + humanSize(total);
}

async function confirmClean() {
  const sel = new Set(S.settings.clean_selected || []);
  const chosen = S.targets.filter((t) => sel.has(t.key));
  if (!chosen.length) { toast(T('اختار شي تنظفه أول', 'Pick something to clean first'), 'warn'); return; }
  const recycle = chosen.some((t) => t.key === 'recycle_bin');
  const html = T('<div>بيتم تنظيف:</div><ul>', '<div>Will clean:</div><ul>') + chosen.map((t) => `<li>${esc(t.title)}</li>`).join('') + '</ul>' +
    (recycle ? T('<div class="note warn" style="margin:8px 0 0"><svg><use href="#i-warn"/></svg><div>سلة المحذوفات بتنحذف نهائياً.</div></div>', '<div class="note warn" style="margin:8px 0 0"><svg><use href="#i-warn"/></svg><div>The Recycle Bin will be emptied for good.</div></div>') : '');
  if (!(await modal(T('تأكيد التنظيف', 'Confirm cleaning'), html, T('نظّف', 'Clean'), recycle))) return;
  cleanBusy(true);
  $('cleanStatus').textContent = T('جاري التنظيف...', 'Cleaning...');
  call('gbClean', chosen.map((t) => t.key)).catch((e) => { cleanBusy(false); oops(T('ما كمل التنظيف.', "The cleaning didn't finish."), e); });
}

function onCleanDone(r) {
  cleanBusy(false);
  const text = T(`✔ خلصنا: انحذف ${r.deleted.toLocaleString('en-US')} ملف، وتحرر ${humanSize(r.freed)}. تم تخطي ${r.skipped.toLocaleString('en-US')} ملف مستخدم حالياً.`, `✔ Done: deleted ${r.deleted.toLocaleString('en-US')} files and freed ${humanSize(r.freed)}. Skipped ${r.skipped.toLocaleString('en-US')} files that are in use.`);
  $('cleanStatus').textContent = text;
  $('quickResult').textContent = text;
  toast(T('تم التنظيف — تحرر ', 'Cleaning done — freed ') + humanSize(r.freed));
  scanClean();
}

function bindClean() {
  $('cleanBody').addEventListener('change', (e) => {
    const k = e.target.dataset.clean;
    if (!k) return;
    const sel = new Set(S.settings.clean_selected || []);
    e.target.checked ? sel.add(k) : sel.delete(k);
    setSetting('clean_selected', [...sel]).then(() => onCleanScan(S.targets));
  });
}

/* ------------------------------------------------------------ RAM */
async function loadRam() {
  let m;
  try { m = await call('gbMemory'); } catch (e) { return; }
  const g = (mb) => L((mb / 1024).toFixed(1) + ' GB');
  setTile('rUsed', g(m.used_mb), tempClass(m.percent, 80, 92), T(`من ${g(m.total_mb)} (${Math.round(m.percent)}%)`, `of ${g(m.total_mb)} (${Math.round(m.percent)}%)`), m.percent);
  $('rAvail').textContent = g(m.available_mb);
  if (m.has_lists) {
    $('rStandby').textContent = g(m.standby_mb);
    $('rFree').textContent = g(m.free_mb);
    $('rFreeSub').textContent = 'Modified: ' + g(m.modified_mb);
  } else {
    $('rStandby').textContent = '--'; $('rFree').textContent = '--';
    $('rFreeSub').textContent = T('يحتاج تشغيل كمسؤول', 'Needs to run as administrator');
  }
  $('ramLead').textContent = T(`إجمالي الرام ${g(m.total_mb)}.`, `Total RAM ${g(m.total_mb)}.`);
}

function freeRam() {
  $('freeBtn').disabled = true;
  $('ramResult').textContent = T('جاري التفضية...', 'Freeing...');
  call('gbFreeRAM').catch(() => { $('freeBtn').disabled = false; });
}

function onRamDone(r) {
  $('freeBtn').disabled = false;
  let text;
  if (r.ok) {
    text = T(`✔ تمت التفضية — تحرر تقريباً ${fmtMB(r.freed_mb)}`, `✔ RAM freed — about ${fmtMB(r.freed_mb)}`);
    if (r.free_mb) text += T(` • الفاضي الحين ${fmtMB(r.free_mb)}`, ` • free now ${fmtMB(r.free_mb)}`);
    if (r.trimmed) text += T(` • تم تقليص ${r.trimmed} برنامج`, ` • trimmed ${r.trimmed} apps`);
  } else text = '✖ ' + (r.message || T('فشل', 'Failed'));
  $('ramResult').textContent = text;
  $('quickResult').textContent = text;
  toast(text, r.ok ? '' : 'err');
  if (S.page === 'ram') loadRam();
}

/* ------------------------------------------------------------ log */
// the log: kept here so it can be searched and filtered by kind
S.logLines = [];
const LOG_KIND = {
  err: /خطأ|ما قدر|تعذر|فشل|ما كمل|ما انحفظ|ما اشتغل|مستخدم من برنامج|error|fail|couldn't|didn't|wasn't|⚠/i,
  rec: /تسجيل|التصوير|الإعادة|مقطع|المونتاج|الاستوديو|كاميرا|record|replay|clip|studio|camera/i,
  game: /وضع اللعب|اللعب|لعبة|أولوية|عملية|game|priority|process/i,
  net: /شبكة|بنج|DNS|الخط|سرعة|راوتر|network|ping|speed|router|line/i,
  guard: /فحص|حماية|صيانة|تنظيف|تحديث|Defender|إصلاح|scan|guard|maintenance|clean|update|repair/i,
};
function logMatch(line) {
  const q = ($('logSearch') || {}).value || '', f = segGet('logFilter') || 'all';
  if (q && !line.toLowerCase().includes(q.trim().toLowerCase())) return false;
  return f === 'all' || LOG_KIND[f].test(line);
}
function logRow(line) {
  const div = document.createElement('div');
  const m = /^(\d\d:\d\d:\d\d)\s+(.*)$/.exec(line);
  if (m) div.innerHTML = `<span class="ts">${m[1]}</span>${esc(m[2])}`;
  else div.textContent = line;
  if (LOG_KIND.err.test(line)) div.className = 'log-err';
  return div;
}
function appendLog(line) {
  S.logLines.push(line);
  if (S.logLines.length > 3000) S.logLines.splice(0, S.logLines.length - 3000);
  if (!logMatch(line)) return;
  const v = $('logView');
  const atBottom = v.scrollHeight - v.scrollTop - v.clientHeight < 40;
  v.appendChild(logRow(line));
  while (v.childNodes.length > 1500) v.removeChild(v.firstChild);
  if (atBottom) v.scrollTop = v.scrollHeight;
}
function renderLog() {
  const v = $('logView'), frag = document.createDocumentFragment();
  const list = S.logLines.filter(logMatch).slice(-1500);
  list.forEach((l) => frag.appendChild(logRow(l)));
  v.innerHTML = ''; v.appendChild(frag);
  if (!list.length) v.innerHTML = `<div class="muted">${T('ما فيه شي يطابق.', 'Nothing matches.')}</div>`;
  v.scrollTop = v.scrollHeight;
}
function exportLog() {
  const lines = S.logLines.filter(logMatch);
  call('gbLogExport', lines.join('\r\n')).then((ok) => toast(ok ? T('انحفظ السجل على سطح المكتب ✓', 'Log saved to the desktop ✓') : T('ما قدرنا نحفظ السجل', "Couldn't save the log"), ok ? '' : 'err')).catch(() => {});
}
function updInstallAuto(on) { call('gbUpdateInstallAuto', on).then(renderUpdate).catch(() => {}); }

/* ------------------------------------------------------------ PC health */
function loadHealth() {
  S.healthLoaded = true;
  $('healthBtn').disabled = true;
  $('healthBody').innerHTML = `<div class="foot">${T('نقرا الهارديسكات والرام...', 'Reading drives and memory...')}</div>`;
  call('gbHealth').catch(() => { $('healthBtn').disabled = false; });
}
function onHealth(d) {
  $('healthBtn').disabled = false;
  const r = d.report || {}, t = d.temps || {}, warn = d.warn || {};
  const gb = (b) => (b / 1e9 >= 1000 ? (b / 1e12).toFixed(1) + ' TB' : Math.round(b / 1e9) + ' GB');
  const V = { good: ['c-ok', T('سليم ✓', 'Healthy ✓')], watch: ['c-warn', T('انتبه له: سوّ نسخة احتياطية لملفاتك المهمة', 'Keep an eye on it: back up your important files')], replace: ['c-hot', T('قرّب يخرب: انقل ملفاتك وبدّله', 'Close to failing: move your files and replace it')], unknown: ['muted', T('ويندوز ما يعطي معلومات عنه', "Windows doesn't report on it")] };
  const disks = (r.disks || []).map((x) => {
    const v = V[x.verdict] || V.unknown;
    const life = x.wear != null ? `<div class="h-bar"><i style="width:${Math.max(2, 100 - x.wear)}%"></i></div><div class="foot" style="margin:2px 0 0">${T(`باقي من عمره تقريباً ${100 - x.wear}%`, `About ${100 - x.wear}% of its life left`)}${x.hours ? T(` · اشتغل ${x.hours} ساعة`, ` · ${x.hours} hours of use`) : ''}${x.temp ? T(` · حرارته ${x.temp}°`, ` · ${x.temp}°`) : ''}</div>` : '';
    return `<div class="h-item"><div class="h-top"><b dir="auto">${esc(x.name || '')}</b><span class="muted small" translate="no">${esc([x.bus, x.media, gb(x.size || 0)].filter((q) => q && q !== 'Unspecified').join(' · '))}</span></div><div class="${v[0]}">${v[1]}</div>${life}</div>`;
  }).join('');
  const ram = r.ram || {};
  const ramLine = ram.speed ? (ram.profile === 'on' ? ['c-ok', T(`الرام ${ram.kind} شغّالة على ${ram.speed} MT/s — الوضع السريع (XMP/EXPO) شغّال ✓`, `${ram.kind} RAM runs at ${ram.speed} MT/s — the fast profile (XMP/EXPO) is on ✓`)]
    : ['c-warn', T(`الرام ${ram.kind} شغّالة على ${ram.speed} MT/s، وهذي السرعة العادية. لو رامك تدعم سرعة أعلى، فعّل ${ram.kind === 'DDR5' ? 'EXPO أو XMP' : 'XMP'} من البايوس عشان تاخذ أداء أحسن بالألعاب.`, `${ram.kind} RAM runs at ${ram.speed} MT/s, the standard speed. If your RAM supports more, turn on ${ram.kind === 'DDR5' ? 'EXPO or XMP' : 'XMP'} in the BIOS for better game performance.`)]) : ['muted', T('ما قدرنا نقرا سرعة الرام.', "Couldn't read the RAM speed.")];
  const tl = (name, idle, load, peak, w) => {
    if (!idle && !load && !peak) return `<div class="h-item"><b>${name}</b><div class="muted small">${T('ما فيه قراءات للحين (تحتاج قراءة الحرارة شغّالة).', 'No readings yet (temperature reading needs to be working).')}</div></div>`;
    const cls = peak >= w ? 'c-warn' : 'c-ok';
    return `<div class="h-item"><b>${name}</b><div class="h-temps"><span>${T('مرتاح', 'At rest')} <b translate="no">${idle ? Math.round(idle) + '°' : '--'}</b></span><span>${T('وقت الضغط', 'Under load')} <b translate="no">${load ? Math.round(load) + '°' : '--'}</b></span><span>${T('أعلى شي', 'Highest')} <b class="${cls}" translate="no">${peak ? Math.round(peak) + '°' : '--'}</b></span></div></div>`;
  };
  $('healthBody').innerHTML = `${d.error ? `<div class="foot c-warn">${T('ما قدرنا نقرا كل شي: ', "Couldn't read everything: ")}${esc(d.error)}</div>` : ''}
    <div class="h-grid"><div><div class="h-h">${T('الهارديسكات', 'Drives')}</div>${disks || `<div class="muted small">--</div>`}</div>
    <div><div class="h-h">${T('الرام', 'Memory')}</div><div class="h-item"><div class="${ramLine[0]}">${ramLine[1]}</div></div>
    <div class="h-h">${T('الحرارة من وقت ما اشتغل البرنامج', 'Temperatures since the program started')}</div>${tl(T('المعالج', 'Processor'), t.cpuIdle, t.cpuLoad, t.cpuPeak, warn.cpu || 80)}${tl(T('كرت الشاشة', 'Graphics card'), t.gpuIdle, t.gpuLoad, t.gpuPeak, warn.gpu || 78)}</div></div>`;
}

/* ------------------------------------------------------------ line watch (router vs internet) */
S.line = { r: [], i: [], on: false };
function lineWatch() {
  if (S.line.on) { call('gbLineWatch', false, 0).catch(() => {}); return; }
  S.line = { r: [], i: [], on: true };
  $('lineBtn').innerHTML = `<svg><use href="#i-x"/></svg>${T('وقّف', 'Stop')}`;
  $('lineStats').style.display = 'none'; $('lineVerdict').textContent = '';
  call('gbLineWatch', true, 2).catch(() => {});
  drawLine();
}
function drawLine() {
  const cv = $('lineChart'); if (!cv) return;
  const w = cv.clientWidth || 600, h = 150, dpr = window.devicePixelRatio || 1;
  cv.width = w * dpr; cv.height = h * dpr;
  const c = cv.getContext('2d'); c.scale(dpr, dpr);
  c.clearRect(0, 0, w, h);
  const all = [...S.line.r, ...S.line.i].filter((v) => v >= 0);
  const top = Math.max(40, ...all) * 1.15;
  c.strokeStyle = 'rgba(255,255,255,.07)'; c.fillStyle = '#85707a'; c.font = '11px Tektur, sans-serif';
  for (const g of [0.25, 0.5, 0.75]) { const y = h - g * (h - 10); c.beginPath(); c.moveTo(0, y); c.lineTo(w, y); c.stroke(); c.fillText(Math.round(top * g) + ' ms', 4, y - 3); }
  const n = 120, step = w / (n - 1);
  const plot = (arr, color) => {
    c.strokeStyle = color; c.lineWidth = 2; c.beginPath(); let pen = false;
    arr.slice(-n).forEach((v, k) => {
      const x = k * step;
      if (v < 0) { c.fillStyle = color; c.fillRect(x - 2, 2, 4, h - 4); pen = false; return; } // lost: a tall mark
      const y = h - Math.min(1, v / top) * (h - 10) - 2;
      if (pen) c.lineTo(x, y); else c.moveTo(x, y); pen = true;
    });
    c.stroke();
  };
  plot(S.line.i, 'rgba(255,75,92,.95)');
  plot(S.line.r, 'rgba(255,255,255,.85)');
}
function onLineTick(d) {
  if (d.router > -2) S.line.r.push(d.router);
  S.line.i.push(d.internet);
  $('lineLeft').textContent = T(`باقي ${d.left} ثانية`, `${d.left} s left`);
  drawLine();
}
function onLineDone(d) {
  S.line.on = false;
  $('lineBtn').innerHTML = `<svg><use href="#i-net"/></svg>${T('ابدأ المراقبة', 'Start watching')}`;
  $('lineLeft').textContent = '';
  if (d.error) { $('lineVerdict').textContent = T('ما قدرنا نرسل بنج من هالجهاز.', "Couldn't send pings from this PC."); return; }
  const box = (title, s) => `<div class="tile"><div class="t-label">${title}</div><div class="line-st"><span>${T('فقدان', 'Loss')} <b translate="no">${s.loss.toFixed(1)}%</b></span><span>${T('المتوسط', 'Average')} <b translate="no">${s.avg.toFixed(0)} ms</b></span><span>${T('التذبذب', 'Jitter')} <b translate="no">${s.jitter.toFixed(1)} ms</b></span></div></div>`;
  $('lineStats').innerHTML = box(T('الراوتر', 'Router') + (d.gateway ? ` <span class="muted small" dir="ltr">${esc(d.gateway)}</span>` : ''), d.router) + box(T('الإنترنت', 'Internet'), d.internet);
  $('lineStats').style.display = '';
  const v = {
    ok: ['c-ok', T('الخط ممتاز ✓ لا فقدان ولا تذبذب يذكر، من البيت لين الإنترنت.', 'The line is excellent ✓ no loss and hardly any jitter, from your home to the internet.')],
    home: ['c-warn', T('المشكلة بالبيت: حتى الراوتر يتأخر أو يضيع بنج. لو على واي فاي جرّب كيبل أو قرّب من الراوتر، ولو على كيبل جرّب كيبل ثاني أو ريستارت للراوتر.', 'The problem is at home: even the router lags or drops pings. On Wi-Fi, try a cable or move closer; on a cable, try another cable or restart the router.')],
    isp: ['c-warn', T('بيتك سليم، والمشكلة بعد الراوتر (من شركة الإنترنت). لو تكرر، كلّمهم وقول لهم فيه فقدان حزم (Packet loss) وعطهم الأرقام.', 'Your home network is fine; the problem is after the router (your internet provider). If it keeps happening, call them about packet loss and give them these numbers.')],
    busy: ['c-warn', T('الخط سليم بس فيه قفزات بالبنج، غالباً شي يحمّل بالبيت (تحديثات أو تحميل أو بث). وقّف التحميلات وجرّب مرة ثانية.', 'The line is fine but the ping jumps, usually something downloading at home (updates, downloads, streams). Stop downloads and try again.')],
    nogw: ['c-warn', T('ما لقينا الراوتر. تأكد إن الجهاز متصل بالشبكة.', "We couldn't find the router. Make sure the PC is connected.")],
    short: ['', T('المراقبة كانت قصيرة، خلّها تكمل دقيقتين.', 'The watch was too short; let it run two minutes.')],
  }[d.verdict] || ['', ''];
  $('lineVerdict').className = 'foot ' + v[0]; $('lineVerdict').textContent = v[1];
}

/* ------------------------------------------------------------ file check and Windows repair */
function checkFile() {
  $('fileCheckBtn').disabled = true;
  $('fileCheckOut').innerHTML = `<div class="foot">${T('اختار الملف من النافذة...', 'Choose the file in the window...')}</div>`;
  call('gbFileCheck').catch(() => { $('fileCheckBtn').disabled = false; });
}
function onFileCheck(d) {
  $('fileCheckBtn').disabled = false;
  if (d.cancelled) { $('fileCheckOut').innerHTML = ''; return; }
  if (d.busy) { $('fileCheckOut').innerHTML = `<div class="foot">${T('نفحص ', 'Checking ')}<b dir="auto">${esc(d.name || '')}</b>...</div>`; return; }
  if (d.error) { $('fileCheckOut').innerHTML = `<div class="foot c-warn">${esc(d.error)}</div>`; return; }
  const r = d.result || {};
  const def = { clean: ['c-ok', T('Windows Defender: ما لقى شي ✓', 'Windows Defender: nothing found ✓')], threat: ['c-hot', T('Windows Defender: فيه خطر! لا تفتحه، واحذفه.', "Windows Defender: it's dangerous! Don't open it; delete it.")] }[r.defender] || ['c-warn', T('Windows Defender ما قدر يفحصه (يمكن مطفي).', "Windows Defender couldn't check it (it may be off).")];
  const sig = r.signed === 'Valid' ? ['c-ok', T(`موقّع رقمياً من: ${r.signer || '؟'} ✓`, `Digitally signed by: ${r.signer || '?'} ✓`)]
    : r.signed === 'NotSigned' ? ['muted', T('مب موقّع رقمياً (عادي لملفات كثيرة، بس انتبه من البرامج).', 'Not digitally signed (normal for many files, but be careful with programs).')]
      : r.signed ? ['c-hot', T(`التوقيع مب سليم (${r.signed}) — الملف ممكن انعدّل.`, `The signature isn't valid (${r.signed}) — the file may have been changed.`)] : ['muted', ''];
  $('fileCheckOut').innerHTML = `<div class="fc-box"><div class="fc-name" dir="auto">${esc(r.name)} <span class="muted small">${humanSize(r.size || 0)}</span></div>
    <div class="${def[0]}">${def[1]}</div>${sig[1] ? `<div class="${sig[0]}">${sig[1]}</div>` : ''}
    <div class="fc-hash"><span class="muted small">SHA-256</span><code dir="ltr">${esc(r.sha256)}</code><button class="btn small ghost" onclick="copyText(${esc(JSON.stringify(r.sha256 || ''))})">${T('نسخ', 'Copy')}</button></div>
    <button class="btn small" onclick="gbOpenURL('https://www.virustotal.com/gui/file/${esc(r.sha256)}')">${T('شوف نتيجته بـ VirusTotal', 'See it on VirusTotal')}</button>
    <div class="foot">${T('VirusTotal يفتح بالمتصفح ويدوّر بالبصمة بس. لو ما عندهم نتيجة، ترفع الملف بنفسك من موقعهم إذا تبي.', 'VirusTotal opens in the browser and looks up the fingerprint only. If it has no result, you can upload the file yourself on their site.')}</div></div>`;
}
function copyText(t) { if (navigator.clipboard) navigator.clipboard.writeText(t).then(() => toast(T('انسخ ✓', 'Copied ✓'))).catch(() => {}); }
async function repairWindows() {
  if (!await modal(T('صلّح ملفات ويندوز', 'Repair Windows files'), T('بنشغّل DISM وبعده SFC. ياخذون من ١٠ إلى ٣٠ دقيقة، والأفضل يكون الإنترنت شغّال. تقدر تكمل شغلك عادي.', 'DISM runs first, then SFC. They take 10 to 30 minutes, ideally with the internet on. You can keep using the PC.'), T('ابدأ', 'Start'))) return;
  $('repairBtn').disabled = true;
  call('gbRepairWindows').catch(() => { $('repairBtn').disabled = false; });
}
function onRepair(d) {
  const st = $('repairStatus');
  if (d.step) { st.className = 'foot'; st.textContent = d.step === 'dism' ? T('١/٢ يصلّح نسخة ويندوز (DISM)... هذا أطول جزء.', '1/2 Repairing the Windows image (DISM)... the longest part.') : T('٢/٢ يفحص ملفات النظام (SFC)...', '2/2 Checking system files (SFC)...'); return; }
  $('repairBtn').disabled = false;
  const r = d.result || {}, sf = r.sfc || {};
  if (r.error === 'admin') { st.className = 'foot c-warn'; st.textContent = T('الإصلاح يحتاج البرنامج يشتغل كمسؤول. سكّره وافتحه من جديد ووافق على طلب ويندوز.', 'Repair needs the program to run as administrator. Close it, open it again and accept Windows\' prompt.'); return; }
  const parts = [];
  parts.push({ Healthy: T('نسخة ويندوز سليمة ✓', 'The Windows image is healthy ✓'), Repairable: T('نسخة ويندوز فيها خراب يتصلّح — سوّ ريستارت وشغّلها مرة ثانية.', 'The Windows image has fixable damage — restart and run this again.'), NonRepairable: T('نسخة ويندوز فيها خراب ما يتصلّح من هني. ممكن تحتاج إصلاح ويندوز من إعداداته.', "The Windows image has damage that can't be fixed from here. You may need to repair Windows from its settings.") }[r.image] || T('DISM ما كمل (يمكن الإنترنت مقطوع).', "DISM didn't finish (the internet may be off)."));
  if (!sf.checked) parts.push(T('SFC ما كمل.', "SFC didn't finish."));
  else if (!sf.repaired && !sf.failed) parts.push(T('ملفات النظام سليمة، ما فيها شي ✓', 'System files are fine ✓'));
  else if (sf.failed) parts.push(T(`SFC صلّح ${sf.repaired} ملف، وفيه ${sf.failed} ما تصلّح. سوّ ريستارت وجرّب مرة ثانية.`, `SFC fixed ${sf.repaired} files, and ${sf.failed} could not be fixed. Restart and try again.`));
  else parts.push(T(`SFC لقى ${sf.repaired} ملف خربان وصلّحه ✓ سوّ ريستارت.`, `SFC found ${sf.repaired} broken files and fixed them ✓ Restart the PC.`));
  st.className = 'foot ' + ((r.image === 'Healthy' && sf.checked && !sf.failed) ? 'c-ok' : 'c-warn');
  st.textContent = parts.join(' ');
}

/* ------------------------------------------------------------ empty folders */
function scanEmpty() {
  $('emptyScanBtn').disabled = true;
  $('emptyList').innerHTML = `<div class="muted small">${T('ندوّر...', 'Searching...')}</div>`;
  call('gbEmptyScan').catch(() => {});
}
function onEmptyList(list) {
  $('emptyScanBtn').disabled = false;
  S.emptyDirs = list || [];
  $('emptyActs').hidden = !S.emptyDirs.length;
  $('emptyList').innerHTML = S.emptyDirs.length ? S.emptyDirs.map((d, i) => `<label class="empty-row"><input type="checkbox" data-empty="${i}"><span class="empty-path" dir="ltr" title="${esc(d.path)}">${esc(d.path)}</span><span class="muted small">${T(`من ${d.age} يوم`, `${d.age} days old`)}</span></label>`).join('')
    : `<div class="muted small">${T('ما لقينا مجلدات فاضية قديمة 👌', 'No old empty folders found 👌')}</div>`;
}
function emptyToggleAll() { document.querySelectorAll('[data-empty]').forEach((c) => { c.checked = $('emptyAll').checked; }); }
async function removeEmpty() {
  const pick = [...document.querySelectorAll('[data-empty]:checked')].map((c) => S.emptyDirs[+c.dataset.empty].path);
  if (!pick.length) { toast(T('اختار المجلدات أول', 'Pick the folders first')); return; }
  if (!await modal(T('حذف المجلدات الفاضية', 'Delete empty folders'), T(`بينحذف ${pick.length} مجلد فاضي. لو صار فيه أي ملف بعد الفحص، ما ينحذف.`, `${pick.length} empty folders will be deleted. Any that got a file since the search stay.`), T('احذف', 'Delete'), true)) return;
  call('gbEmptyRemove', pick).then((r) => {
    r = r || {};
    toast(T(`انحذف ${r.removed || 0} مجلد ✓`, `Deleted ${r.removed || 0} folders ✓`) + (r.kept ? T(` · ${r.kept} ما انحذف`, ` · ${r.kept} kept`) : ''));
    scanEmpty();
  }).catch(() => {});
}

/* ------------------------------------------------------------ recording preview and webcam */
function renderCam() {
  const c = (recCfg().cam) || {}, sel = $('recCamDev');
  if (!sel) return;
  const list = [...new Set([...(S.cams || []), c.device].filter(Boolean))];
  sel.innerHTML = `<option value="">${T('بدون كاميرا', 'No camera')}</option>` + list.map((d) => `<option value="${esc(d)}">${esc(d)}</option>`).join('');
  sel.value = c.device || '';
  const pos = S.camPos || c.pos || 'br';
  document.querySelectorAll('#recCamPos button').forEach((b) => { b.classList.toggle('on', b.dataset.v === pos); b.setAttribute('aria-checked', b.dataset.v === pos); });
  segSet('recCamSize', String(c.size || 22));
  const off = !sel.value;
  document.querySelectorAll('#recCamPos button, #recCamSize button').forEach((b) => { b.disabled = off; });
}
function recCamSave() {
  const dev = $('recCamDev').value;
  recSave();
  if (dev) { $('recCamMsg').textContent = T('نجرّب الكاميرا...', 'Trying the camera...'); call('gbRecCameraTest', dev).catch(() => {}); }
}
function onCamTest(d) {
  $('recCamMsg').className = 'foot ' + (d.ok ? 'c-ok' : 'c-warn');
  $('recCamMsg').textContent = d.ok ? T('الكاميرا شغّالة ✓ بتطلع على التسجيل.', 'The camera works ✓ It will be on the recording.')
    : T('ما قدرنا نفتح الكاميرا. يمكن برنامج ثاني ماخذها (مثل OBS) — جرّب OBS Virtual Camera.', "Couldn't open the camera. Another program may be using it (like OBS) — try OBS Virtual Camera.");
}
// the live preview: a picture stream from the program that the page shows by
// itself (like a camera); messages only say what the picture shows
function prevStream(on) {
  const img = $('recPrevImg');
  if (!img) return;
  const live = /^https?:/.test(location.href);
  if (on && live && !img.dataset.on) {
    img.dataset.on = '1';
    img.onload = () => { img.hidden = false; $('recPrevEmpty').hidden = true; };
    // the stream can drop (the program restarted it): try again while the page is open
    img.onerror = () => { delete img.dataset.on; setTimeout(() => { if (S.page === 'record' && !document.hidden) prevStream(true); }, 1000); };
    img.src = location.href.replace(/[?#].*$/, '').replace(/[^/]*$/, '') + 'preview.mjpg?t=' + Date.now();
  } else if (!on && img.dataset.on) {
    delete img.dataset.on;
    img.onload = img.onerror = null;
    img.removeAttribute('src'); // closes the stream
    img.hidden = true; $('recPrevEmpty').hidden = false;
  }
}
function onRecPreview(d) {
  const img = $('recPrevImg');
  if (d.img && img) { img.src = d.img; img.hidden = false; $('recPrevEmpty').hidden = true; } // no stream: pictures as messages
  // the camera is drawn into the picture when it could be opened; otherwise a box shows where it goes
  const cam = $('recPrevCam'), busy = d.cam === 'busy';
  cam.hidden = !busy; $('recPrevNote').hidden = !busy;
  if (busy) Object.assign(cam.style, { left: d.cx / d.w * 100 + '%', top: d.cy / d.h * 100 + '%', width: d.cw / d.w * 100 + '%', height: d.ch / d.h * 100 + '%' });
  $('recPrevLive').hidden = !d.live;
  if (d.w && d.h) $('recPrev').style.aspectRatio = `${d.w} / ${d.h}`;
}
// the preview stops while the window is hidden or minimised
document.addEventListener('visibilitychange', () => {
  if (S.page === 'record') { call('gbRecPreview', !document.hidden).catch(() => {}); prevStream(!document.hidden); }
});

/* ------------------------------------------------------------ library */
S.lib = { clips: [], thumbs: {}, asked: {} };
function codecName(c) { return { hevc: 'H.265', av1: 'AV1', h264: 'H.264' }[c] || ''; }
function todayStamp() { const d = new Date(), p = (n) => String(n).padStart(2, '0'); return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`; }
function loadLib() {
  call('gbLibList').then((d) => {
    if (!d) return;
    S.lib.clips = d.clips || [];
    S.lib.folder = d.folder || '';
    renderLib();
  }).catch(() => {});
}
const rawClips = () => (S.lib.clips || []).filter((c) => !c.edited); // what the studio made is on the Montage page
function libVisible() {
  const all = rawClips();
  const q = $('libSearch').value.trim().toLowerCase(), f = segGet('libFilter') || 'all', g = $('libGame').value, today = todayStamp();
  const list = all.filter((c) => (!q || (c.title || '').toLowerCase().includes(q) || (c.game || '').toLowerCase().includes(q))
    && (!g || c.game === g)
    && (f === 'all' || (f === 'today' && (c.date || '').startsWith(today)) || (f === 'replay' && c.replay) || (f === 'auto' && c.auto) || (f === 'shots' && c.shot)
      || (f === 'marks' && (c.markers || []).length)));
  const by = {
    new: (a, b) => (b.date || '').localeCompare(a.date || ''),
    old: (a, b) => (a.date || '').localeCompare(b.date || ''),
    long: (a, b) => (b.duration || 0) - (a.duration || 0),
    big: (a, b) => (b.size || 0) - (a.size || 0),
  }[$('libSort').value] || (() => 0);
  return list.slice().sort(by);
}
function renderLib() {
  if (!$('libGrid')) return;
  const all = rawClips();
  const games = [...new Set(all.map((c) => c.game).filter(Boolean))].sort();
  const gsel = $('libGame'), gv = gsel.value;
  gsel.innerHTML = `<option value="">${T('كل الألعاب', 'All games')}</option>` + games.map((g) => `<option value="${esc(g)}">${esc(g)}</option>`).join('');
  gsel.value = games.includes(gv) ? gv : '';
  gsel.hidden = games.length < 2;
  $('libFolderBtn').disabled = !S.lib.folder && !recCfg().folder;
  const list = libVisible();
  const size = all.reduce((n, c) => n + (c.size || 0), 0);
  $('libAutoClear').hidden = (segGet('libFilter') || 'all') !== 'auto' || !all.some((c) => c.auto && !c.kept);
  $('libTidy').hidden = !all.length;
  $('libStats').textContent = all.length ? (list.length === all.length ? T(`${all.length} مقطع · ${humanSize(size)}`, `${all.length} clips · ${humanSize(size)}`)
    : T(`يطلع ${list.length} من ${all.length} مقطع`, `Showing ${list.length} of ${all.length} clips`)) : '';
  if (!all.length) {
    $('libGrid').innerHTML = `<div class="empty lib-empty">${T('ما فيه مقاطع للحين. صوّر من صفحة التصوير أو شغّل الإعادة الفورية، والمقاطع تطلع هني.', 'No clips yet. Record from the Recording page or turn on instant replay, and your clips show up here.')}<div style="margin-top:12px"><button class="btn primary" onclick="go('record')"><svg><use href="#i-rec"/></svg>${T('روح للتصوير', 'Go to Recording')}</button></div></div>`;
    return;
  }
  if (!list.length) {
    $('libGrid').innerHTML = `<div class="empty lib-empty">${T('ما فيه مقاطع تطابق البحث.', 'No clips match.')}</div>`;
    return;
  }
  $('libGrid').innerHTML = list.map((c) => {
    const src = S.lib.thumbs[c.file];
    const meta2 = [c.shot ? `${c.width}×${c.height}` : c.height ? c.height + 'p' : '', codecName(c.codec), humanSize(c.size || 0)].filter(Boolean).map((x) => L(x));
    if ((c.markers || []).length) meta2.push(T(`${c.markers.length} علامة`, `${c.markers.length} markers`));
    const tag = c.auto ? (c.kept ? T('لقطة محفوظة', 'Kept moment') : T('لقطة', 'Moment')) : c.shot ? T('صورة', 'Picture') : c.replay ? T('إعادة', 'Replay') : '';
    return `<article class="lib-card" data-file="${esc(c.file)}">
      <button class="lib-thumb" data-act="play" title="${T('تشغيل', 'Play')}">
        ${src ? `<img alt="" src="${src}">` : `<span class="lib-ph${src === '' ? ' fail' : ''}"><svg><use href="#i-film"/></svg></span>`}
        ${c.shot ? '' : `<span class="lib-dur" translate="no">${recClockJS(c.duration || 0)}</span>`}
        ${tag ? `<span class="lib-tag">${tag}</span>` : ''}
        <span class="lib-play"><svg><use href="#${c.shot ? 'i-search' : 'i-play'}"/></svg></span>
      </button>
      <div class="lib-body">
        <div class="lib-title" title="${esc(c.title)}">${esc(c.title)}</div>
        <div class="lib-meta">${[c.game ? esc(c.game) : '', L(esc(c.date || ''))].filter(Boolean).join(' · ')}</div>
        <div class="lib-meta">${meta2.join(' · ')}</div>
        <div class="lib-acts">
          ${c.shot ? '' : `<button class="btn primary small" data-act="studio"><svg><use href="#i-layers"/></svg>${T('عدّل', 'Edit')}</button>
          ${c.auto ? `<button class="btn small" data-act="smart"><svg><use href="#i-bolt"/></svg>${T('مونتاج ذكي', 'Smart edit')}</button>` : `<button class="btn small" data-act="trim"><svg><use href="#i-cut"/></svg>${T('قص سريع', 'Quick trim')}</button>`}`}
          ${c.auto ? `<button class="btn small${c.kept ? ' on' : ''}" data-act="keep" aria-pressed="${!!c.kept}"><svg><use href="#i-star"/></svg>${c.kept ? T('محفوظة', 'Kept') : T('احتفظ', 'Keep')}</button>` : ''}
          <span class="spacer"></span>
          <button class="btn ghost small icon" data-act="phone" title="${T('أرسله لتلفونك', 'Send it to your phone')}" aria-label="${T('أرسله لتلفونك', 'Send it to your phone')}"><svg><use href="#i-phone"/></svg></button>
          <button class="btn ghost small icon" data-act="rename" title="${T('غيّر الاسم', 'Rename')}" aria-label="${T('غيّر الاسم', 'Rename')}"><svg><use href="#i-edit"/></svg></button>
          <button class="btn ghost small icon" data-act="reveal" title="${T('افتح مكانه', 'Show in folder')}" aria-label="${T('افتح مكانه', 'Show in folder')}"><svg><use href="#i-folder"/></svg></button>
          <button class="btn ghost small icon" data-act="delete" title="${T('احذف', 'Delete')}" aria-label="${T('احذف', 'Delete')}"><svg><use href="#i-x"/></svg></button>
        </div>
      </div>
    </article>`;
  }).join('');
  for (const c of list) {
    if (!(c.file in S.lib.thumbs) && !S.lib.asked[c.file]) { S.lib.asked[c.file] = 1; call('gbLibThumb', c.file).catch(() => {}); }
  }
}
function libCard(file) { return [...document.querySelectorAll('.lib-card')].find((el) => el.dataset.file === file); }
function onLibThumb(d) {
  S.lib.thumbs[d.file] = d.src || '';
  const card = libCard(d.file);
  if (!card) return;
  const ph = card.querySelector('.lib-ph');
  if (ph && d.src) { const img = document.createElement('img'); img.alt = ''; img.src = d.src; ph.replaceWith(img); }
  else if (ph) ph.classList.add('fail');
}
function onLibSession(d) {
  if (d.auto) {
    const n = shotsWord(d.auto);
    toast(T(`عندك ${n} 🎬 شوفها بالمكتبة واختار اللي يعجبك.`, `You have ${n} 🎬 See them in the library and pick the ones you like.`), 'ok');
    segSet('libFilter', 'auto'); if ($('libSearch')) $('libSearch').value = '';
    if (S.page === 'library') loadLib();
    return;
  }
  toast(T(`مقاطع اليوم: صوّرت ${d.count} مقطع باللعبة 🎬`, `Today's clips: you made ${d.count} clips in the game 🎬`));
  if (S.page === 'library') { segSet('libFilter', 'today'); loadLib(); }
}
async function libRename(file) {
  const c = (S.lib.clips || []).find((x) => x.file === file) || {};
  const html = `<div>${T('اكتب الاسم الجديد للمقطع:', 'Type the clip\'s new name:')}</div><input type="text" id="libNewName" class="lib-name-in" maxlength="150" value="${esc(c.title || '')}"><div class="foot" id="libNameMsg"></div>`;
  const p = modal(T('غيّر اسم المقطع', 'Rename clip'), html, T('احفظ الاسم', 'Save name'));
  setTimeout(() => { const i = $('libNewName'); if (i) { i.focus(); i.select(); } }, 50);
  if (!await p) return;
  const name = ($('libNewName') || {}).value || '';
  const r = await call('gbLibRename', file, name).catch(() => null);
  if (r && r.ok) { toast(T('تغيّر الاسم ✓', 'Renamed ✓')); delete S.lib.thumbs[file]; return; }
  toast({
    bad: T('الاسم فيه رموز ما تنفع بأسماء الملفات، مثل / أو : أو ?', 'The name has characters files can\'t use, like / or : or ?'),
    exists: T('فيه مقطع ثاني بنفس الاسم. اختار اسم ثاني.', 'Another clip already has that name. Pick another one.'),
  }[(r || {}).reason] || T('ما قدرنا نغيّر الاسم. يمكن المقطع مفتوح ببرنامج ثاني.', "Couldn't rename it. The clip may be open in another program."), 'err');
}
function libStudio(file, mode) {
  call('gbStudioOpen', file, mode).then((ok) => {
    if (ok) toast(mode === 'trim' ? T('ينفتح القص السريع...', 'Opening quick trim...') : T('ينفتح الاستوديو...', 'Opening the studio...'));
    else toast(T('ما قدرنا نفتح المقطع. يمكن انحذف أو انتقل.', "Couldn't open the clip. It may have been deleted or moved."), 'err');
  }).catch(() => {});
}
document.addEventListener('click', (e) => {
  const b = e.target.closest('.lib-card [data-act]');
  if (!b) return;
  const file = b.closest('.lib-card').dataset.file, mon = !!b.closest('#monGrid');
  switch (b.dataset.act) {
    case 'play': call(mon ? 'gbMonOpen' : 'gbRecOpen', file); break;
    case 'studio': libStudio(file, ''); break;
    case 'trim': libStudio(file, 'trim'); break;
    case 'smart': libStudio(file, 'smart'); break;
    case 'rename': libRename(file); break;
    case 'reveal': call(mon ? 'gbMonReveal' : 'gbRecReveal', file); break;
    case 'delete': recDelete(file); break;
    case 'phone': phoneSend(file); break;
    case 'keep': call('gbLibKeep', file, b.getAttribute('aria-pressed') !== 'true').catch(() => {}); break;
  }
});

/* ------------------------------------------------------------ montage: finished videos, and files for the phone */
S.mon = { items: null, folders: [], thumbs: {}, asked: {}, show: 60 };
function loadMon() { if (!S.mon.items) $('monGrid').innerHTML = `<div class="empty lib-empty">${T('نقرا الملفات...', 'Reading the files...')}</div>`; call('gbMonLoad').catch(() => {}); }
function onMon(d) {
  const key = JSON.stringify(d); if (key === S.mon.key) return; // nothing new: the page stays as it is
  Object.assign(S.mon, { key, items: d.items || [], folders: d.folders || [], raw: d.raw || 0, more: !!d.more }); monDraw();
}
function monList() {
  const q = $('monSearch').value.trim().toLowerCase(), f = segGet('monFilter') || 'all';
  const by = { new: (a, b) => (b.date || '').localeCompare(a.date || ''), old: (a, b) => (a.date || '').localeCompare(b.date || ''), big: (a, b) => (b.size || 0) - (a.size || 0), name: (a, b) => a.title.localeCompare(b.title) }[$('monSort').value];
  return (S.mon.items || []).filter((c) => (!q || c.file.split(/[\\/]/).pop().toLowerCase().includes(q)) && (f === 'all' || (f === 'studio' ? c.studio : c.kind === f))).sort(by);
}
function monDraw(top) {
  if (top) S.mon.show = 60;
  const all = S.mon.items || [], list = monList(), size = all.reduce((n, c) => n + (c.size || 0), 0);
  $('monFolders').innerHTML = S.mon.folders.map((f) => `<span class="mon-folder${f.ok ? '' : ' off'}"><button class="mon-open" data-monopen="${esc(f.path)}" title="${T('افتح المجلد', 'Open the folder')}"><svg><use href="#i-folder"/></svg><bdi>${esc(f.path)}</bdi>${f.ok ? '' : `<small>${T('مو موجود الحين', 'not there now')}</small>`}</button><button class="mon-x" data-mondel="${esc(f.path)}" title="${T('شيله من هني، والملفات تبقى بمكانها', 'Take it off this page; the files stay')}" aria-label="${T('شيل المجلد من هني', 'Take the folder off this page')}"><svg><use href="#i-x"/></svg></button></span>`).join('');
  const notes = [all.length ? (list.length === all.length ? T(`${all.length} ملف · ${humanSize(size)}`, `${all.length} files · ${humanSize(size)}`) : T(`يطلع ${list.length} من ${all.length} ملف`, `Showing ${list.length} of ${all.length} files`)) : ''];
  if (S.mon.raw) notes.push(T(`فيه ${S.mon.raw} من تصويرك الخام بنفس المجلد، تلقاهم بالمكتبة`, `${S.mon.raw} of your raw recordings are in the same folder; find them in the Library`));
  if (S.mon.more) notes.push(T('المجلد فيه ملفات وايد، فما طلعت كلها', 'The folder has too many files to show them all'));
  $('monStats').textContent = notes.filter(Boolean).join(' · ');
  const shown = list.slice(0, S.mon.show); $('monMore').hidden = shown.length === list.length;
  if (!list.length) {
    $('monGrid').innerHTML = `<div class="empty lib-empty">${all.length ? T('ما فيه ملفات تطابق البحث.', 'No files match.') : S.mon.folders.length ? T('المجلد فاضي. حط فيه أي ملف ويطلع هني.', 'The folder is empty. Put any file in it and it shows up here.') : T('ما فيه شي للحين. أي فيديو تحفظه من الاستوديو يطلع هني بروحه، أو اختار مجلد فيه ملفاتك.', 'Nothing yet. Any video you save from the studio shows up here by itself, or choose a folder with your files.') + `<div style="margin-top:12px"><button class="btn primary" onclick="call('gbMonFolderAdd')"><svg><use href="#i-folder"/></svg>${T('اختار مجلد', 'Choose a folder')}</button></div>`}</div>`;
    return;
  }
  const word = { video: T('فيديو', 'Video'), image: T('صورة', 'Picture'), audio: T('صوت', 'Sound'), other: T('ملف', 'File') };
  $('monGrid').innerHTML = shown.map((c) => {
    const t = S.mon.thumbs[c.file] || {}, i = t.info || {}, dur = c.duration || i.duration, w = c.width || i.width, h = c.height || i.height;
    const wait = !(c.file in S.mon.thumbs) && c.kind !== 'other' && c.kind !== 'audio' && !c.cloud;
    const pic = t.src ? `<img alt="" src="${t.src}">` : c.kind === 'video' || c.kind === 'image' ? `<span class="lib-ph${wait ? '' : ' fail'}"><svg><use href="#i-film"/></svg></span>` : `<span class="mon-ext" translate="no">${esc((c.ext || '?').slice(0, 6).toUpperCase())}</span>`;
    const see = c.kind === 'other' ? T('افتح مكانه', 'Show in folder') : T('افتحه', 'Open it');
    return `<article class="lib-card" data-file="${esc(c.file)}">
      <button class="lib-thumb" data-act="play" title="${see}" aria-label="${see}">${pic}
        ${dur && c.kind !== 'image' ? `<span class="lib-dur" translate="no">${recClockJS(dur)}</span>` : ''}
        ${c.studio ? `<span class="lib-tag">${T('من الاستوديو', 'Studio')}</span>` : ''}
        <span class="lib-play"><svg><use href="#${c.kind === 'other' ? 'i-folder' : c.kind === 'image' ? 'i-search' : 'i-play'}"/></svg></span>
      </button>
      <div class="lib-body">
        <div class="lib-title" title="${esc(c.file)}">${esc(c.title)}</div>
        <div class="lib-meta">${[word[c.kind], L(esc(c.date || ''))].join(' · ')}</div>
        <div class="lib-meta">${[w && h ? L(`${w}×${h}`) : '', L(esc((c.ext || '').toUpperCase())), L(humanSize(c.size || 0)), c.cloud ? T('محفوظ بالسحابة', 'Kept in the cloud') : ''].filter(Boolean).join(' · ')}</div>
        <div class="lib-acts">
          <button class="btn primary small" data-act="phone"><svg><use href="#i-phone"/></svg>${T('لتلفونك', 'To phone')}</button>
          ${c.kind === 'video' ? `<button class="btn small" data-act="studio"><svg><use href="#i-layers"/></svg>${T('عدّل', 'Edit')}</button>` : ''}
          <span class="spacer"></span>
          ${c.studio ? `<button class="btn ghost small icon" data-act="rename" title="${T('غيّر الاسم', 'Rename')}" aria-label="${T('غيّر الاسم', 'Rename')}"><svg><use href="#i-edit"/></svg></button>` : ''}
          <button class="btn ghost small icon" data-act="reveal" title="${T('افتح مكانه', 'Show in folder')}" aria-label="${T('افتح مكانه', 'Show in folder')}"><svg><use href="#i-folder"/></svg></button>
          ${c.studio ? `<button class="btn ghost small icon" data-act="delete" title="${T('احذف', 'Delete')}" aria-label="${T('احذف', 'Delete')}"><svg><use href="#i-x"/></svg></button>` : ''}
        </div>
      </div>
    </article>`;
  }).join('');
  for (const c of shown) if (c.kind !== 'other' && !c.cloud && !S.mon.asked[c.file]) { S.mon.asked[c.file] = 1; call('gbMonThumb', c.file).catch(() => {}); }
}
function onMonThumb(d) {
  S.mon.thumbs[d.file] = d;
  clearTimeout(S.mon.t); S.mon.t = setTimeout(() => { if (S.page === 'montage') monDraw(); }, 150); // many arrive together
}
document.addEventListener('click', (e) => {
  const f = e.target.closest('#monFilter button'), o = e.target.closest('[data-monopen]'), x = e.target.closest('[data-mondel]');
  if (f) { segSet('monFilter', f.dataset.v); monDraw(true); }
  if (o) call('gbMonFolderOpen', o.dataset.monopen).catch(() => {});
  if (x) call('gbMonFolderRemove', x.dataset.mondel).then(() => toast(T('انشال المجلد من هني. ملفاته بمكانها.', 'The folder is off this page. Its files are where they were.'), 'ok')).catch(() => {});
});

/* ------------------------------------------------------------ moments, pictures, the phone, old clips */
function shotsWord(n) { return T(n === 1 ? 'لقطة وحدة' : n === 2 ? 'لقطتين' : n > 10 ? `${n} لقطة` : `${n} لقطات`, n === 1 ? '1 moment' : `${n} moments`); }
function mmRender() {
  const c = (S.settings || {}).clips || {}; if (!$('mmCard')) return;
  $('mmAuto').checked = !!c.auto; $('mmMarks').checked = !!c.marks; $('mmShot').checked = !!c.shot_key; segSet('mmLevel', c.level || 2);
  $('mmBody').classList.toggle('dim', !c.auto); $('mmLight').className = 'rp-light' + (c.auto ? ' on' : '');
  if (HK.which !== 'shot') { $('hkShot').textContent = hkCombo('shot'); $('hkShot').classList.remove('capturing'); }
}
function mmSet() {
  const c = Object.assign({}, (S.settings || {}).clips, { auto: $('mmAuto').checked, marks: $('mmMarks').checked, shot_key: $('mmShot').checked, level: Number(segGet('mmLevel')) || 2 });
  return call('gbClipsSet', c).then((r) => {
    if (r && r.settings) S.settings = r.settings;
    mmRender(); const m = $('mmMsg'); m.className = 'foot hk-msg' + (r && r.ok ? '' : ' c-warn');
    const mic = (recCfg().tracks || []).some((t) => t.kind === 'input');
    m.textContent = !(r && r.ok) ? T('الاختصار ماخذه برنامج ثاني. اضغط «غيّر» واختار غيره.', 'Another program has that shortcut. Press Change and pick another.')
      : c.auto && !recCfg().folder ? T('اختار مكان حفظ المقاطع من فوق أول.', 'Choose where clips are saved (above) first.')
        : c.auto && !mic ? T('ما فيه مايك بتراكات الصوت، فبيعتمد على صوت اللعبة بس. أضف المايك عشان يمسك لقطاتك أدق.', 'There is no microphone in the sound tracks, so only the game’s sound is used. Add the microphone for better picks.') : '';
  }).catch(() => {});
}
document.addEventListener('click', (e) => { if (e.target.closest('#mmLevel button')) { segSet('mmLevel', e.target.closest('button').dataset.v); mmSet(); } });
async function phoneSend(file) {
  const d = await call('gbPhoneSend', file).catch(() => null);
  if (!d || d.error) { toast((d && d.error) || T('ما قدرنا نجهّز الملف للتلفون.', "Couldn't get the file ready for the phone."), 'err'); return; }
  const html = `<div class="ph-box"><div class="ph-qr">${d.qr}</div><ol><li>${T('خل التلفون على نفس شبكة الواي فاي مال البيت.', 'Put the phone on the same home Wi-Fi.')}</li><li>${T('افتح الكاميرا ووجّهها على الرمز، واضغط الرابط اللي يطلع.', 'Open the camera, point it at the code, and tap the link that appears.')}</li><li>${T('اضغط «نزّله على التلفون».', 'Tap “Download to the phone”.')}</li></ol></div>
    <div class="foot" id="phState" aria-live="polite">${T('الرابط يشتغل داخل شبكة بيتك بس، ويتسكر بروحه لما تسكّر هالنافذة.', 'The link only works inside your home network, and closes when you close this window.')}</div>`;
  await modal(T('أرسله لتلفونك', 'Send it to your phone'), html, T('خلصت', 'Done'), false, true);
  call('gbPhoneStop').catch(() => {});
}
function onPhone(d) {
  const e = $('phState'); if (!e) return;
  if (d.got) { e.textContent = T('وصل للتلفون ✓', 'It arrived on the phone ✓'); e.className = 'foot c-ok'; }
  if (d.ended) { e.textContent = T('انتهى وقت الرابط. سكّر النافذة واضغط زر التلفون مرة ثانية.', 'The link has expired. Close this window and press the phone button again.'); e.className = 'foot c-warn'; }
}
async function libAutoClear() {
  const list = (S.lib.clips || []).filter((c) => c.auto && !c.kept); if (!list.length) return;
  const size = list.reduce((n, c) => n + (c.size || 0), 0);
  if (!await modal(T('امسح اللقطات الباقية', 'Clear the other moments'), T(`عندك ${shotsWord(list.length)} ما ضغطت عليها «احتفظ» (${L(humanSize(size))}). تنتقل لسلة المحذوفات، وتقدر ترجعها منها.`, `${shotsWord(list.length)} you did not press Keep on (${humanSize(size)}). They go to the Recycle Bin, and you can bring them back from there.`), T('امسحها', 'Clear them'), true)) return;
  libTidyDo(list.map((c) => c.file));
}
function libTidyDo(files) {
  return call('gbLibTidy', files).then((r) => { if (r && r.count) toast(T(`انتقل ${r.count} ملف لسلة المحذوفات (${humanSize(r.size)}). المساحة ترجع لما تفضّي السلة.`, `${r.count} files went to the Recycle Bin (${humanSize(r.size)}). The space comes back when you empty it.`), 'ok'); else toast(T('ما انتقل شي. يمكن الملفات مفتوحة ببرنامج ثاني.', 'Nothing was moved. The files may be open in another program.'), 'warn'); }).catch(() => {});
}
// old clips: suggested, never taken without a yes. What a project uses, what
// came out of the studio and what he kept are left alone.
async function libTidy() {
  const used = new Set(((await call('gbProjects').catch(() => [])) || []).map((p) => (p.source || '').toLowerCase()));
  const old = (days) => { const t = new Date(Date.now() - days * 864e5), p = (n) => String(n).padStart(2, '0'), d = `${t.getFullYear()}-${p(t.getMonth() + 1)}-${p(t.getDate())}`; return (S.lib.clips || []).filter((c) => (c.date || '9') < d && !c.edited && !c.kept && !used.has((c.file || '').toLowerCase())).sort((a, b) => (b.size || 0) - (a.size || 0)); };
  const rows = (days) => { const l = old(days); return l.length ? l.map((c) => `<label class="td-row"><input type="checkbox" data-f="${esc(c.file)}" data-s="${c.size || 0}" checked><span>${esc(c.title)}</span><small>${L(esc((c.date || '').slice(0, 10)))} · ${L(humanSize(c.size || 0))}</small></label>`).join('') : `<div class="empty">${T('ما فيه مقاطع أقدم من هالمدة.', 'No clips older than that.')}</div>`; };
  const sum = () => { const c = [...document.querySelectorAll('#tdList input:checked')]; $('tdSum').textContent = c.length ? T(`محدد ${c.length} · ${humanSize(c.reduce((n, x) => n + Number(x.dataset.s), 0))}`, `${c.length} selected · ${humanSize(c.reduce((n, x) => n + Number(x.dataset.s), 0))}`) : T('ما حددت شي', 'Nothing selected'); $('mOk').disabled = !c.length; };
  const start = [90, 60, 30].find((d) => old(d).length) || 30;
  const p = modal(T('نظّف المقاطع القديمة', 'Tidy up old clips'), `<div>${T('هذي مقاطع قديمة ما عدلت عليها. شيل الصح عن اللي تبيه، والباقي ينتقل لسلة المحذوفات.', 'These are old clips you have not edited. Untick the ones you want; the rest go to the Recycle Bin.')}</div>
    <div class="seg" id="tdDays" style="margin:12px 0">${[30, 60, 90].map((d) => `<button data-v="${d}" class="${d === start ? 'on' : ''}">${T(`أقدم من ${d} يوم`, `Older than ${d} days`)}</button>`).join('')}</div>
    <div class="td-list" id="tdList">${rows(start)}</div><div class="foot" id="tdSum"></div>`, T('انقلها للسلة', 'Move to the bin'), true);
  $('tdDays').onclick = (e) => { const b = e.target.closest('button'); if (!b) return; segSet('tdDays', b.dataset.v); $('tdList').innerHTML = rows(Number(b.dataset.v)); sum(); };
  $('tdList').onchange = sum; sum();
  const yes = await p; $('mOk').disabled = false;
  if (yes) libTidyDo([...document.querySelectorAll('#tdList input:checked')].map((x) => x.dataset.f));
}

/* ------------------------------------------------------------ instant replay */
function rpSettings() { return (S.rp && S.rp.settings) || {}; }
function rpLen(sec) {
  const fixed = { 30: T('30 ثانية', '30 seconds'), 60: T('دقيقة', 'minute'), 120: T('دقيقتين', '2 minutes'), 300: T('5 دقايق', '5 minutes') }[sec];
  if (fixed) return fixed;
  if (sec > 60) { const m = +(sec / 60).toFixed(1); return T(`${m} ${Number.isInteger(m) && m > 10 ? 'دقيقة' : 'دقايق'}`, `${m} minutes`); }
  return T(`${sec} ثانية`, `${sec} seconds`);
}
const RP_FIXED = [30, 60, 120, 300];
// about how much disk the buffer takes, from the picture settings as they are
// on the page now (size, frames, quality, compression), capped like the encoder
function rpMbps() {
  let h = Number($('recHeight') && $('recHeight').value) || 0;
  if (!h) { // same as the screen
    const mons = (S.rec && S.rec.monitors) || [], dev = $('recMonitor') && $('recMonitor').value;
    const m = mons.find((x) => x.device === dev) || mons.find((x) => x.primary) || mons[0];
    h = (m && m.h) || recCfg().height || 1080;
  }
  const fps = Number(segGet('recFps')) || recCfg().fps || 60;
  const q = segGet('recQuality') || recCfg().quality || 'balanced', codec = segGet('recCodec') || recCfg().codec || 'hevc';
  const base = 25 * Math.pow(h / 1080, 1.6) * Math.pow(fps / 60, 0.7);
  const k = ({ high: 1.5, balanced: 1, small: 0.55 }[q] || 1) * ({ h264: 1, hevc: 0.65, av1: 0.55 }[codec] || 0.65);
  const cap = h >= 2000 ? 120 : h >= 1400 ? 70 : h >= 1000 ? 45 : 25;
  return Math.min(cap, base * k);
}
function rpDiskText(sec) {
  const gb = rpMbps() * sec / 8 / 1024;
  const n = gb >= 10 ? Math.round(gb) : Math.max(0.1, +gb.toFixed(1));
  return T(`تاخذ من مساحة قرص C تقريباً ${n} غيغا (تختلف شوي حسب اللعبة)، والمساحة ترجع فاضية لما تطفي الإعادة الفورية.`, `Uses about ${n} GB on drive C (a bit more or less depending on the game); the space is freed when you turn instant replay off.`);
}
// the length chosen on the page now (custom minutes while typing)
function rpSecsNow() {
  if (segGet('rpSecs') === 'custom') { const m = Number($('rpMins').value); if (m > 0) return Math.round(Math.min(60, Math.max(0.5, m)) * 60); }
  return Number(segGet('rpSecs')) || rpSettings().seconds || 60;
}
function rpRefreshDisk() { if ($('rpDisk')) $('rpDisk').textContent = rpDiskText(rpSecsNow()); }
// one place that shows the length: the chosen button, the minutes box and the disk line
function rpShowLen(secs, custom) {
  segSet('rpSecs', custom ? 'custom' : secs);
  $('rpCustom').hidden = !custom;
  if (custom && document.activeElement !== $('rpMins')) $('rpMins').value = +(secs / 60).toFixed(1);
  $('rpDisk').textContent = rpDiskText(secs);
}
function rpDiskLive() { rpRefreshDisk(); }
function renderReplay(d) {
  if (!d || !$('rpCard')) return;
  S.rp = d;
  const s = d.settings || {};
  $('rpOn').checked = !!s.on;
  const secs = s.seconds || 60;
  rpShowLen(secs, !RP_FIXED.includes(secs) || !!S.rpCustom);
  segSet('rpSens', s.sensitivity || 2);
  $('rpOutside').checked = !!s.outside_game;
  $('rpKey').checked = !!s.use_hotkey;
  $('rpVoice').checked = !!s.voice;
  $('rpVoice').disabled = !d.voice;
  $('rpTeach').textContent = d.voice ? T('غيّر الكلمة', 'Change the word') : T('سجّل كلمتك', 'Record your word');
  $('rpVoiceMore').hidden = !d.voice;
  if (HK.which !== 'replay') { $('hkReplay').textContent = s.hotkey || 'Ctrl+Alt+S'; $('hkReplay').classList.remove('capturing'); }
  $('rpBody').classList.toggle('dim', !s.on);
  const st = {
    off: [T('طافية. شغّلها من الزر اللي فوق.', 'Off. Turn it on with the switch above.'), ''],
    on: [T(`شغّالة: تحتفظ بآخر ${rpLen(s.seconds)}`, `On: keeping the last ${rpLen(s.seconds)}`) + (s.voice && d.listening ? T('، وتسمع كلمتك', ', and listening for your word') : ''), 'c-ok'],
    waiting: [T('جاهزة: تشتغل بروحها أول ما تبدأ لعبة.', 'Ready: starts by itself when a game starts.'), ''],
    no_folder: [T('اختار مكان حفظ المقاطع من فوق أول.', 'Choose where clips are saved (above) first.'), 'c-warn'],
    error: [T('ما اشتغلت: ', "Didn't start: ") + (d.error || ''), 'c-warn'],
  }[d.state] || ['', ''];
  $('rpStatus').textContent = st[0];
  $('rpStatus').className = 'rp-status' + (st[1] ? ' ' + st[1] : '');
  $('rpLight').className = 'rp-light' + (d.state === 'on' ? ' on' : '');
  $('rpSaveBtn').disabled = d.state !== 'on';
}
function rpMsg(text, cls) { const m = $('rpMsg'); m.className = 'foot hk-msg' + (cls ? ' ' + cls : ''); m.textContent = text; }
function rpCollect(patch) {
  return Object.assign({}, rpSettings(), {
    on: $('rpOn').checked, seconds: rpSecsPicked(), outside_game: $('rpOutside').checked,
    use_hotkey: $('rpKey').checked, voice: $('rpVoice').checked, sensitivity: Number(segGet('rpSens')) || 2,
  }, patch || {});
}
function rpReason(r, combo) {
  return {
    invalid: T(`الأزرار ${combo} ما تنفع. حط Ctrl أو Alt مع الحرف أو الرقم، مثلاً Ctrl+Alt+S.`, `${combo} can't be used. Add Ctrl or Alt to the letter or number, for example Ctrl+Alt+S.`),
    same: T(`${combo} هو نفس اختصار التسجيل أو العلامة. اختار أزرار ثانية.`, `${combo} is already the shortcut for recording or the marker. Pick other keys.`),
    taken: T(`الأزرار ${combo} ماخذها برنامج ثاني. جرّب غيرها.`, `${combo} is taken by another program. Try other keys.`),
  }[r.reason] || T('ما قدرنا نحفظ التغيير.', "Couldn't save the change.");
}
function rpSecsPicked() {
  const v = segGet('rpSecs');
  S.rpCustom = v === 'custom';
  let secs;
  if (v !== 'custom') secs = Number(v) || 60;
  else {
    let m = Number($('rpMins').value);
    if (!(m > 0)) { m = Math.max(10, Math.round((rpSettings().seconds || 600) / 60)); $('rpMins').value = m; }
    secs = Math.round(Math.min(60, Math.max(0.5, m)) * 60);
  }
  rpShowLen(secs, S.rpCustom); // shown right away, before the program answers
  return secs;
}
function rpSet(patch) {
  return call('gbReplaySet', rpCollect(patch)).then((r) => {
    r = r || {};
    if (r.info) renderReplay(r.info);
    if (!r.ok) rpMsg(rpReason(r, rpCollect(patch).hotkey), 'c-warn');
    else if (!patch || !patch.hotkey) rpMsg('');
    return r;
  }).catch(() => {});
}
function rpHotkey(combo) {
  rpSet({ hotkey: combo, use_hotkey: true }).then((r) => {
    if (r && r.ok) rpMsg(T(`تم ✓ الاختصار الجديد ${combo}`, `Done ✓ The new shortcut is ${combo}`), 'c-ok');
    else if (r) rpMsg(rpReason(r, combo), 'c-warn');
  });
}

S.vt = null;
const VT_BAD = {
  quiet: T('ما سمعنا شي. قرّب من المايك وجرّب مرة ثانية.', "We didn't hear anything. Move closer to the mic and try again."),
  unclear: T('الكلمة ما كانت واضحة. قولها مرة وحدة بصوت واضح.', "The word wasn't clear. Say it once, clearly."),
};
async function voiceOpen() {
  if (S.vtTest) voiceTest();
  S.vt = { done: [false, false, false], busy: -1 };
  const steps = [0, 1, 2].map((i) => `<div class="vt-step" id="vt${i}"><span class="vt-n">${i + 1}</span><span class="vt-msg" id="vtMsg${i}">${T('ما تسجّلت للحين', 'Not recorded yet')}</span><button class="btn small vt-btn" onclick="voiceTake(${i})">${T('سجّل', 'Record')}</button></div>`).join('');
  const html = `<div>${T('قول نفس الكلمة ثلاث مرات. كل مرة اضغط «سجّل» وقولها خلال ثانيتين.', 'Say the same word three times. Each time, press "Record" and say it within two seconds.')}</div>
    <div class="foot" style="margin-top:6px">${T('اختار كلمة قصيرة ما تقولها كثير وانت تلعب، مثل «سمايل احفظ».', "Pick a short word you don't say much while playing, like \"Smile save\".")}</div>
    <div class="vt-steps">${steps}</div>
    <div class="foot">${T('الصوت ما يطلع من جهازك وما ينحفظ. ينحفظ بس شكل الكلمة عشان البرنامج يعرفها.', "The sound never leaves your PC and isn't kept. Only the shape of the word is saved so the program can recognise it.")}</div>`;
  const p = modal(T('سجّل كلمتك', 'Record your word'), html, T('احفظ الكلمة', 'Save the word'));
  $('mOk').disabled = true;
  const ok = await p;
  $('mOk').disabled = false;
  S.vt = null;
  if (!ok) return;
  const r = await call('gbVoiceTrain').catch(() => null);
  if (r && r.ok) {
    renderReplay(r.info);
    toast(T('انحفظت الكلمة ✓ اضغط «جرّب الكلمة» وقولها عشان تتأكد', 'Word saved ✓ Press "Try the word" and say it to check'));
  } else toast(T('ما قدرنا نحفظ الكلمة. سجّلها مرة ثانية بصوت أوضح.', "Couldn't save the word. Record it again more clearly."), 'err');
}
function voiceTake(i) {
  if (!S.vt || S.vt.busy >= 0) return;
  S.vt.busy = i;
  document.querySelectorAll('.vt-btn').forEach((b) => { b.disabled = true; });
  $('vt' + i).className = 'vt-step live';
  $('vtMsg' + i).textContent = T('قول الكلمة الحين...', 'Say the word now...');
  call('gbVoiceTake', i).catch(() => onVoiceTake({ step: i, ok: false }));
}
function onVoiceTake(d) {
  if (!S.vt) return;
  const i = d.step;
  S.vt.busy = -1;
  S.vt.done[i] = !!d.ok;
  $('vt' + i).className = 'vt-step ' + (d.ok ? 'done' : 'bad');
  $('vtMsg' + i).textContent = d.ok ? T('تمام ✓', 'Got it ✓') : (VT_BAD[d.reason] || VT_BAD.unclear);
  document.querySelectorAll('.vt-btn').forEach((b) => { b.disabled = false; });
  $('mOk').disabled = !S.vt.done.every(Boolean);
}
function voiceTest() {
  const on = !S.vtTest;
  S.vtTest = on;
  clearTimeout(S.vtTimer);
  $('rpTestBtn').textContent = on ? T('وقّف التجربة', 'Stop the test') : T('جرّب الكلمة', 'Try the word');
  $('rpTest').className = 'foot rp-test';
  $('rpTest').textContent = on ? T('قول كلمتك الحين... وجرّب كلام ثاني بعد عشان تتأكد إنه ما يحفظ بالغلط.', 'Say your word now... and try other words too, to check it doesn\'t save by mistake.') : '';
  call('gbVoiceTest', on).catch(() => {});
  if (on) S.vtTimer = setTimeout(() => { if (S.vtTest) voiceTest(); }, 30000);
}
function onVoiceHeard(d) {
  if (!S.vtTest) return;
  $('rpTest').className = 'foot rp-test' + (d.ok ? ' c-ok' : ' c-warn');
  $('rpTest').textContent = d.ok ? T('✓ عرفها: هذي كلمتك، وكانت بتحفظ الإعادة.', '✓ Recognised: that\'s your word, it would save the replay.')
    : T('✗ سمعنا كلام بس مب كلمتك. لو كانت كلمتك، خل الحساسية «سهلة» أو سجّلها من جديد.', "✗ Heard speech, but not your word. If it was your word, set sensitivity to \"Easy\" or record it again.");
}
async function voiceForget() {
  if (!await modal(T('احذف الكلمة؟', 'Delete the word?'), T('الحفظ بالصوت بيطفى لين تسجّل كلمة جديدة.', 'Saving by voice turns off until you record a new word.'), T('احذف', 'Delete'), true)) return;
  if (S.vtTest) voiceTest();
  call('gbVoiceForget').then(renderReplay).catch(() => {});
}

/* ------------------------------------------------------------ events from Go */
window.gbEvent = (name, data) => {
  switch (name) {
    case 'state': S.state = data; renderState(); break;
    case 'reading': onReading(data); break;
    case 'procs': onProcs(data); if (S.guide && S.guide.step === 2) guideRender(); break;
    case 'found_games': S.guide.found = data || []; guideRender(); break;
    case 'lib_games': S.lch.list = data || []; if (S.page === 'launcher') renderLauncher(); break;
    case 'ready': renderReady(data); break;
    case 'tt_state': renderTT(data); break;
    case 'ready_done': onReadyDone(data || {}); break;
    case 'play_end': onPlayEnd(data || {}); break;
    case 'tr_get': trGet(data || {}); break;
    case 'gt_sizes': S.gt.sizes = data || {}; if (S.page === 'gtools') gtSizes(); break;
    case 'gt_saves': S.gt.saves = data || {}; if (S.page === 'gtools') gtSaves(); break;
    case 'gt_save_done': gtSaveDone(data || {}); break;
    case 'advice': renderAdvice(data || []); break;
    case 'crash': onCrash(data || {}); break;
    case 'changes': renderChanges(data || {}); break;
    case 'change_done': onChangeDone(data || {}); break;
    case 'report': onReport(data || {}); break;
    case 'report_done': onReportDone(data || {}); break;
    case 'log': appendLog(data); break;
    case 'clean_scan': onCleanScan(data); break;
    case 'clean_progress': $('cleanStatus').textContent = data; break;
    case 'clean_done': onCleanDone(data); break;
    case 'ram_done': onRamDone(data); break;
    case 'apps': onApps(data); break;
    case 'specs': renderSpecs(data); break;
    case 'upd_ready': onUpdReady(data); break;
    case 'upd_list': onUpdList(data); break;
    case 'upd_item': onUpdItem(data); break;
    case 'upd_done': onUpdDone(data); break;
    case 'net_result': onNetResult(data); break;
    case 'net_speed_progress': onSpeedProgress(data); break;
    case 'net_speed': onSpeed(data); break;
    case 'rec_status': renderRecStatus(data || {}); break;
    case 'opt_scan': setToolBusy(false); renderOptScan(data || {}); break;
    case 'opt_applied': onOptResult(data || {}, true); break;
    case 'opt_undone': onOptResult(data || {}, true); break;
    case 'opt_perf': setToolBusy(false); renderPerf((data || {}).checks, (data || {}).at); break;
    case 'guard_progress': onGuardProgress(data || {}); break;
    case 'guard_done': onGuardDone(data || {}); break;
    case 'guard_fixed': onGuardFixed(data || {}); break;
    case 'guard_restored': onGuardRestored(data || {}); break;
    case 'color_changed': if (!S.col.dirty) renderColors(data); break;
    case 'update_state': renderUpdate(data); break;
    case 'nv_state': renderNv(data); break;
    case 'prestream': renderPre(data); break;
    case 'maint_state': renderMaint(data); break;
    case 'maint_progress': $('mtProg').textContent = data; break;
    case 'rec_done': onRecDone(data || {}); break;
    case 'rec_clips': renderClips(data); S.lib.clips = data || []; if (S.page === 'library') renderLib(); if (S.page === 'montage') loadMon(); break;
    case 'montage': onMon(data || {}); break;
    case 'mon_thumb': onMonThumb(data || {}); break;
    case 'lib_thumb': onLibThumb(data || {}); break;
    case 'lib_session': onLibSession(data || {}); break;
    case 'phone': onPhone(data || {}); break;
    case 'rec_folder': onRecFolder(data || {}); break;
    case 'rec_need_folder': onRecNeedFolder(); break;
    case 'rec_encoder': onRecEncoder(data || {}); break;
    case 'rec_levels': onRecLevels(data); break;
    case 'rec_preview': onRecPreview(data || {}); break;
    case 'empty_dirs': onEmptyList(data); break;
    case 'file_check': onFileCheck(data || {}); break;
    case 'line_tick': onLineTick(data || {}); break;
    case 'health': onHealth(data || {}); break;
    case 'line_done': onLineDone(data || {}); break;
    case 'repair_progress': onRepair(data || {}); break;
    case 'repair_done': onRepair({ result: data }); break;
    case 'rec_cameras': S.cams = data || []; renderCam(); break;
    case 'rec_camera_test': onCamTest(data || {}); break;
    case 'replay_state': renderReplay(data); break;
    case 'replay_saved': toast(T('انحفظت الإعادة ✓ وتلقاها بالمكتبة', 'Replay saved ✓ You can find it in the library')); break;
    case 'voice_take': onVoiceTake(data || {}); break;
    case 'voice_heard': onVoiceHeard(data || {}); break;
    case 'settings': S.settings = data; renderSettings(); renderGames(); modeApply(); navApply(); tipsRender(); break;
    case 'startup': $('startupToggle').disabled = false; $('startupToggle').checked = !!data.on; if (!data.ok) toast(T('ما قدرنا نضبط التشغيل مع ويندوز', "Couldn't set up start with Windows"), 'err'); break;
    case 'pawnio': S.pawnio = data || ''; renderFoot(); if (data) toast(T('تم تثبيت PawnIO ✔ — سكّر البرنامج وافتحه من جديد عشان تشتغل حرارة المعالج', 'PawnIO installed ✔ — close the program and open it again for CPU temperature to work')); break;
    case 'toast': toast(data.text, data.kind || ''); break;
    case 'go': go(data); break;
    case 'theme': ThemeKit.set(data); themeDraw(); break;
  }
};

function renderFoot() {
  $('sideFoot').innerHTML = `<div><b>v${esc(S.version)}</b> • ${S.admin ? T('مسؤول ✔', 'Admin ✔') : T('مو مسؤول ✖', 'Not admin ✖')}</div>` +
    `<div>PawnIO: ${S.pawnio ? esc(S.pawnio) + ' ✔' : T('غير مثبت', 'Not installed')}</div>`;
}

/* ------------------------------------------------------------ game readiness, play time */
// each check: its name, what it means when it needs fixing, and what the button does
const READY = {
  gamemode: { t: () => T('وضع الألعاب بويندوز', 'Windows Game Mode'),
    bad: () => T('مطفي. لما يكون شغّال، ويندوز يعطي اللعبة الأولوية ويوقف تحديثاته وقت اللعب.', 'Off. When on, Windows gives the game priority and holds its updates while you play.'), fix: 'set' },
  hags: { t: () => T('جدولة كرت الشاشة (HAGS)', 'Hardware GPU scheduling (HAGS)'),
    bad: () => T('مطفية. تقلل التأخير، وتحتاجها ميزة توليد الفريمات بكروت NVIDIA الجديدة. تشتغل بعد إعادة تشغيل الجهاز.', "Off. It lowers latency, and newer NVIDIA cards need it for frame generation. It starts after a restart."), fix: 'set' },
  dvr: { t: () => T('تسجيل Xbox بالخلفية', 'Xbox background recording'),
    bad: () => T('شغّال ويسجّل اللعب طول الوقت، وهذا ياخذ من الفريمات. Smile Booster يصوّر بداله.', 'On: it records your play all the time, which costs frames. Smile Booster records instead.'), fix: 'set' },
  mouse: { t: () => T('تسريع الماوس', 'Mouse acceleration'),
    bad: () => T('شغّال («تحسين دقة المؤشر»). يخلي حركة الماوس تتغير حسب سرعتك، فالتصويب ما يكون ثابت.', 'On (“Enhance pointer precision”). The pointer moves by how fast you move, so aiming isn’t consistent.'), fix: 'set' },
  windowed: { t: () => T('تحسين الألعاب اللي بنافذة', 'Optimisations for windowed games'),
    bad: () => T('مطفي. يقلل التأخير بالألعاب اللي بنافذة أو بدون حواف (ويندوز 11).', 'Off. It lowers latency in windowed and borderless games (Windows 11).'), fix: 'set' },
  power: { t: () => T('أعلى أداء للطاقة وقت اللعب', 'Top power plan while playing'),
    bad: () => T('مطفي. البرنامج يقدر يحوّل الجهاز لأعلى أداء وقت اللعب ويرجّعه بعدها.', 'Off. The program can switch to the highest-performance plan while you play and back after.'),
    btn: () => T('شغّله', 'Turn on'), run: () => setSetting('power_plan_switch', true).then(readyLoad) },
  auto: { t: () => T('وضع اللعب يشتغل بروحه', 'Game mode turns on by itself'),
    bad: () => T('مطفي، فلازم تشغّله بنفسك كل مرة.', 'Off, so you have to turn it on yourself each time.'),
    btn: () => T('شغّله', 'Turn on'), run: () => setSetting('auto_boost', true).then(readyLoad) },
  games: { t: () => T('ألعابك مضافة', 'Your games are added'),
    bad: () => T('ما ضفت ولا لعبة. لو ضفتها البرنامج يعرف متى تلعب بالضبط.', "You haven't added any games. Add them so the program knows exactly when you play."),
    btn: () => T('ضيف ألعابك', 'Add your games'), run: () => go('games') },
  pause: { t: () => T('برامج توقف وقت اللعب', 'Apps that pause while you play'),
    bad: () => T('ما اخترت ولا برنامج، فكلها تاخذ من جهازك وأنت تلعب.', 'None chosen, so they all keep using your PC while you play.'),
    btn: () => T('اختار البرامج', 'Choose apps'), run: () => go('procs') },
  driver: { t: () => T('تعريف كرت الشاشة', 'Graphics driver'),
    bad: (i) => i && i.latest ? T(`فيه نسخة أجدد (${L(i.latest)})، وعندك ${L(i.installed)}.`, `A newer one is out (${i.latest}); you have ${i.installed}.`)
      : T(`تعريفك عمره ${L(String((i && i.age_days) || 0))} يوم، وغالباً فيه أجدد.`, `Your driver is ${(i && i.age_days) || 0} days old; a newer one is likely out.`),
    good: (i) => i && i.installed ? T(`آخر نسخة (${L(i.installed)}).`, `The latest (${i.installed}).`) : '',
    btn: () => T('صفحة التحميل', 'Download page'), run: () => call('gbNvOpen') },
  xmp: { t: () => T('الرام بسرعتها الكاملة (XMP / EXPO)', 'RAM at full speed (XMP / EXPO)'),
    bad: (i) => T(`الرام تشتغل على ${L(((i && i.speed) || '?') + ' MT/s')}، وهذي غالباً أبطأ من سرعتها. السرعة الكاملة تنشغل من البايوس.`, `Your RAM runs at ${(i && i.speed) || '?'} MT/s, likely below its rated speed. Full speed is turned on in the BIOS.`),
    good: (i) => i && i.speed ? T(`شغّالة على ${L(i.speed + ' MT/s')}.`, `Running at ${i.speed} MT/s.`) : '',
    btn: () => T('شلون؟', 'How?'), run: () => modal(T('شغّل سرعة الرام الكاملة', 'Turn on full RAM speed'),
      `<ol class="help-steps"><li>${T('أعد تشغيل الجهاز واضغط Delete أو F2 وهو يشتغل عشان تدخل البايوس.', 'Restart and press Delete or F2 while it starts to open the BIOS.')}</li>` +
      `<li>${T('دوّر على XMP (إنتل) أو EXPO (AMD)، وغالباً تلقاه بصفحة الرام أو OC أو Ai Tweaker.', 'Find XMP (Intel) or EXPO (AMD), usually under the RAM, OC or Ai Tweaker page.')}</li>` +
      `<li>${T('اختار Profile 1، واحفظ واطلع (غالباً F10).', 'Pick Profile 1, then save and exit (usually F10).')}</li></ol>` +
      `<p class="muted">${T('لو الجهاز ما اشتغل بعدها، البايوس يرجع للإعدادات الآمنة بروحه بعد كم محاولة.', "If the PC doesn't start after that, the BIOS goes back to safe settings by itself after a few tries.")}</p>`, T('فهمت', 'Got it'), false, true) },
  disk: { t: () => T('مساحة قرص ويندوز', 'Space on the Windows drive'),
    bad: (i) => T(`باقي ${L(i.free + ' GB')} من ${L(i.total + ' GB')}. الألعاب والتحديثات تحتاج مساحة.`, `${i.free} GB left of ${i.total} GB. Games and updates need room.`),
    good: (i) => i ? T(`باقي ${L(i.free + ' GB')}.`, `${i.free} GB free.`) : '',
    btn: () => T('نظّف', 'Clean up'), run: () => go('clean') },
  temp: { t: () => T('حرارة المعالج وهو مرتاح', 'Processor temperature at rest'),
    bad: (i) => T(`${L(i.c + '°C')} وهو مرتاح، وهذي عالية. يمكن يحتاج تنظيف غبار، أو شيّك على المروحة والمعجون الحراري.`, `${i.c}°C at rest, which is high. It may need dusting, or check the fan and thermal paste.`),
    good: (i) => i ? T(`${L(i.c + '°C')} وهو مرتاح.`, `${i.c}°C at rest.`) : '',
    btn: () => T('شوف الحرارة', 'See temperatures'), run: () => go('temps') },
};
function readyLoad() { call('gbReady').catch(() => {}); }
function renderReady(d) {
  if (!d) return;
  S.ready = d;
  const items = d.items || [], waiting = items.some((i) => i.state === 'wait');
  const cls = d.score >= 85 ? 'c-ok' : d.score >= 60 ? 'c-warn' : 'c-hot';
  ring('readyRing', d.score, 100, cls, String(d.score), '/100');
  const fix = items.filter((i) => i.state === 'fix').length;
  $('readyTitle').textContent = fix ? T(`${fix} أشياء تقدر تحسّنها`, `${fix} things you can improve`) : T('جهازك جاهز للعب ✓', 'Your PC is ready to play ✓');
  if (fix === 1) $('readyTitle').textContent = T('شي واحد تقدر تحسّنه', 'One thing you can improve');
  $('readySub').textContent = waiting ? T('باقي كم فحص يخلص...', 'A few checks are still running...') : T('النقاط من الفحوصات اللي تنطبق على جهازك.', 'The score counts the checks that apply to your PC.');
  const order = { fix: 0, wait: 1, ok: 2, na: 3 };
  $('readyList').innerHTML = [...items].sort((a, b) => order[a.state] - order[b.state]).map((it) => {
    const r = READY[it.id];
    if (!r) return '';
    const icon = { ok: '✓', fix: '!', wait: '…', na: '–' }[it.state];
    let desc = '';
    if (it.state === 'fix') desc = r.bad(it.info || {});
    else if (it.state === 'ok') desc = r.good ? r.good(it.info) : T('تمام.', 'Fine.');
    else if (it.state === 'wait') desc = T('نفحص...', 'Checking...');
    else desc = T('ما ينطبق على جهازك.', "Doesn't apply to your PC.");
    let btns = '';
    if (it.state === 'fix') btns += `<button class="btn small primary" data-rfix="${it.id}">${esc(r.fix === 'set' ? T('صلّحه', 'Fix it') : r.btn())}</button>`;
    if (it.changed) btns += `<button class="btn small ghost" data-rundo="${it.id}" title="${T('رجّعه مثل ما كان قبل البرنامج', 'Put it back as it was before the program')}">${T('رجّع', 'Undo')}</button>`;
    if (it.state === 'fix' && it.admin && !d.admin) desc += ' ' + T('(يحتاج تشغيل البرنامج كمسؤول)', '(needs the program running as administrator)');
    return `<div class="ready-row ${it.state}"><span class="ready-ico ${it.state}">${icon}</span><div class="ready-txt"><b>${esc(r.t())}</b><span>${esc(desc)}</span></div><div class="ready-btns">${btns}</div></div>`;
  }).join('');
}
function onReadyDone(d) {
  const r = READY[d.id], name = r ? r.t() : d.id;
  if (d.ok) {
    toast(d.undo ? T(`رجّعنا «${name}» مثل ما كان`, `“${name}” is back as it was`) : T(`تم: ${name} ✓`, `Done: ${name} ✓`), 'ok');
    const it = (S.ready && S.ready.items || []).find((x) => x.id === d.id);
    if (it && it.restart) toast(T('هالتغيير يشتغل بعد ما تعيد تشغيل الجهاز.', 'This change takes effect after you restart the PC.'), 'warn');
  } else if (d.admin) {
    modal(T('يحتاج صلاحية المسؤول', 'Needs administrator rights'), `<p>${T('هالإعداد ينحفظ لكل الجهاز، فلازم البرنامج يشتغل كمسؤول. نعيد تشغيله كمسؤول الحين؟', 'This setting is saved for the whole PC, so the program has to run as administrator. Restart it as administrator now?')}</p>`, T('أعد التشغيل كمسؤول', 'Restart as administrator')).then((ok) => { if (ok) gbRestartAdmin(); });
  } else toast(T('ما قدرنا نغيّره: ', "Couldn't change it: ") + (d.error || ''), 'err');
}
function projInit() {
  $('projList').addEventListener('click', (e) => { const b = e.target.closest('[data-proj]'); if (b) projOpen(b.dataset.proj); });
}
function readyInit() {
  $('readyList').addEventListener('click', (e) => {
    const f = e.target.closest('[data-rfix]'), u = e.target.closest('[data-rundo]');
    if (f) {
      const r = READY[f.dataset.rfix];
      if (r.fix === 'set') { f.disabled = true; call('gbReadyFix', f.dataset.rfix).catch(() => {}); } else r.run();
    }
    if (u) { u.disabled = true; call('gbReadyUndo', u.dataset.rundo).catch(() => {}); }
  });
}

// what held the frames back, in words
const VERDICT = {
  gpu: { t: () => T('كرت الشاشة شغّال بكامل طاقته', 'The graphics card is working flat out'),
    p: () => T('وهذا الطبيعي: الكرت هو اللي يحدد الفريمات. عشان فريمات أكثر، خفّف إعدادات الرسوم أو الدقة.', 'That’s normal: the card sets the frame rate. For more frames, lower the graphics settings or resolution.') },
  cpu: { t: () => T('المعالج هو اللي ماسك الفريمات', 'The processor is holding the frames back'),
    p: () => T('كرت الشاشة ينتظر المعالج. خلّ البرامج اللي بالخلفية توقف وقت اللعب، وتأكد إن الرام بسرعتها الكاملة، وخفّف الإعدادات اللي تتعب المعالج مثل مسافة الرؤية والزحمة.', 'The graphics card waits for the processor. Pause background apps while playing, make sure your RAM runs at full speed, and lower settings that load the processor such as view distance and crowds.') },
  cap: { t: () => T('الفريمات واقفة عند حد', 'The frame rate is capped'),
    p: () => T('لا الكرت ولا المعالج مضغوطين، فالفريمات محدودة بحد الفريمات أو V-Sync أو اللعبة نفسها. إذا تبي أكثر، ارفع حد الفريمات باللعبة.', 'Neither the card nor the processor is busy, so a frame limit, V-Sync or the game itself holds it. For more, raise the game’s frame limit.') },
  mixed: { t: () => T('متوازن', 'Balanced'),
    p: () => T('الضغط يتنقل بين الكرت والمعالج حسب المكان باللعبة، فما فيه شي واحد ماسك الفريمات.', 'The load moves between the card and the processor depending on where you are in the game; nothing single holds it back.') },
};
const gameTitle = (exe) => String(exe || '').replace(/\.exe$/i, '');
function fmtPlayed(sec) {
  const h = Math.floor(sec / 3600), m = Math.round((sec % 3600) / 60);
  if (h) return T(`${L(String(h))} ساعة و ${L(String(m))} دقيقة`, `${h} h ${m} min`);
  return T(`${L(String(m))} دقيقة`, `${m} min`);
}
function fmtDay(unix) {
  const d = new Date(unix * 1000), now = new Date(), day = 86400000;
  const diff = Math.floor((new Date(now.toDateString()) - new Date(d.toDateString())) / day);
  if (diff <= 0) return T('اليوم', 'today');
  if (diff === 1) return T('أمس', 'yesterday');
  return T(`قبل ${L(String(diff))} يوم`, `${diff} days ago`);
}
function verdictHtml(v, live) {
  if (!v || !v.label) return '';
  const x = VERDICT[v.label];
  const nums = [T(`كرت الشاشة ${L(Math.round(v.gpu) + '%')}`, `GPU ${Math.round(v.gpu)}%`)];
  if (v.core) nums.push(T(`أعلى نواة ${L(Math.round(v.core) + '%')}`, `Busiest core ${Math.round(v.core)}%`));
  if (v.fps) nums.push(T(`الفريمات ${L(String(Math.round(v.fps)))}`, `FPS ${Math.round(v.fps)}`));
  return `<div class="verdict"><div><b>${live ? T('الحين: ', 'Now: ') : ''}${esc(x.t())}</b><p>${esc(x.p())}</p><div class="v-nums">${nums.map((n) => `<span>${n}</span>`).join('')}</div></div></div>`;
}
function renderPlay(d) {
  if (!d) return;
  S.play = d;
  const games = d.games || [], live = d.live || {};
  // the readiness page: a game being played now, otherwise the last one with a result
  const now = Object.entries(live).find(([, v]) => v && v.label);
  const last = games.find((g) => g.check && g.check.label);
  let html = '';
  if (now) html = `<div class="sub" style="margin:10px 0 0">${esc(gameTitle(now[0]))}</div>` + verdictHtml(now[1], true);
  else if (last) html = `<div class="sub" style="margin:10px 0 0">${esc(gameTitle(last.exe))} · ${fmtDay(last.last)}</div>` + verdictHtml(last.check, false);
  else html = `<div class="empty">${T('ما فيه نتيجة للحين. العب شوي ووضع اللعب شغّال، والنتيجة تطلع هني.', 'No result yet. Play a while with game mode on and it shows here.')}</div>`;
  $('playLast').innerHTML = html;
  $('playList').innerHTML = games.length ? games.map((g) => `<div class="play-row">${avatar(g.exe)}<div class="app-name">${esc(gameTitle(g.exe))}<small dir="${EN ? 'ltr' : 'rtl'}">${fmtPlayed(g.total)} · ${T('آخر مرة', 'last played')} ${fmtDay(g.last)}</small></div>` +
    (g.check && g.check.label ? `<span class="vchip ${g.check.label}" title="${esc(VERDICT[g.check.label].p())}">${esc(VERDICT[g.check.label].t())}</span>` : '') + '</div>').join('')
    : `<div class="empty">${T('للحين ما لعبت شي ووضع اللعب شغّال.', "You haven't played anything with game mode on yet.")}</div>`;
}
function loadPlay() { call('gbPlayList').then(renderPlay).catch(() => {}); }
function onPlayEnd(d) {
  const g = d.game || {}, v = g.check && g.check.label ? VERDICT[g.check.label] : null;
  toast((d.line || T(`${gameTitle(g.exe)}: لعبت ${d.minutes} دقيقة`, `${gameTitle(g.exe)}: played ${d.minutes} min`)) + '.' + (v ? ' ' + v.t() + '.' : ''));
  if (S.page === 'games' || S.page === 'ready') loadPlay();
  if (S.page === 'reports') loadReports();
}

/* ------------------------------------------------------------ game tools: space, saves, sensitivity, upgrades */
S.gt = { tab: 'size', sizes: null, saves: null };
function gtOpen() {
  for (const [k, id] of [['size', 'gtSize'], ['save', 'gtSave'], ['sens', 'gtSens'], ['tr', 'gtTr']]) $(id).hidden = S.gt.tab !== k;
  segSet('gtTabs', S.gt.tab);
  if (S.gt.tab === 'size') { if (!S.gt.sizes) $('gtList').innerHTML = `<div class="empty">${T('نحسب المساحة...', 'Adding up the space...')}</div>`; call('gbGtSizes').catch(() => {}); }
  if (S.gt.tab === 'save') { if (!S.gt.saves) $('gtSaves').innerHTML = `<div class="empty">${T('ندوّر على تخزينات ألعابك...', 'Looking for your saves...')}</div>`; call('gbSaves').catch(() => {}); }
  if (S.gt.tab === 'sens') snInit();
  if (S.gt.tab === 'tr') call('gbTrState').then((d) => { S.tr = d || {}; trRender(); }).catch(() => {});
}
// the game's screen in Arabic: what it needs, then its shortcut
function trRender() {
  const d = S.tr || {}, c = (S.settings || {}).screen_tr || {}, box = $('trBody'); if (!box) return;
  if (!d.ready) {
    const p = d.total ? Math.round((d.done || 0) / d.total * 100) : 0;
    box.innerHTML = d.busy ? `<div class="row"><b>${T('ننزّل الترجمة...', 'Downloading the translation...')} ${L(p + '%')}</b><span class="spacer"></span><button class="btn small ghost" data-tr="stop">${T('وقّف', 'Stop')}</button></div><div class="bar" style="margin-top:8px"><i style="width:${p}%"></i></div>`
      : `<div class="row"><div class="o-text">${T('تحتاج تنزّلها مرة وحدة، حجمها', 'It has to be downloaded once,')} ${L(humanSize(d.size || 0))}${T('، وبعدها تشتغل بدون إنترنت. مجانية.', ', and then works without the internet. Free.')}</div><button class="btn primary" data-tr="get">${T('نزّل الترجمة', 'Download')}</button></div>`;
    return;
  }
  box.innerHTML = `<div class="opt hk-row"><div class="o-text"><div class="o-title">${T('اختصار الترجمة', 'Translation shortcut')}</div><div class="o-desc">${T('يشتغل وانت داخل اللعبة. إذا لعبتك «ملء الشاشة» وما طلعت الترجمة، خلها «نافذة بدون إطار» من إعدادات اللعبة.', 'Works inside the game. If the game is full screen and nothing shows, set it to borderless window.')}</div></div>
      <span class="kbd hk-key" id="hkTr" translate="no">${esc(hkCombo('tr'))}</span><button class="btn small" onclick="hkCapture('tr')">${T('غيّر', 'Change')}</button><label class="switch"><input type="checkbox" id="trOn" ${c.on ? 'checked' : ''}><span class="knob"></span></label></div>
    <div class="row" style="margin-top:12px"><button class="btn" data-tr="now">${T('جربها: بعد 4 ثواني', 'Try it: in 4 seconds')}</button><span class="spacer"></span><button class="btn small ghost" data-tr="remove">${T('احذف ملفات الترجمة', 'Delete its files')}</button></div>`;
  $('trOn').onchange = () => call('gbTrKey', $('trOn').checked).then((r) => { if (r && r.settings) S.settings = r.settings; $('trMsg').textContent = r && r.ok ? '' : T('الاختصار ماخذه برنامج ثاني. اضغط «غيّر» واختار غيره.', 'Another program has that shortcut. Press Change and pick another.'); trRender(); }).catch(() => {});
}
document.addEventListener('click', (e) => {
  const b = e.target.closest('[data-tr]'); if (!b) return; const k = b.dataset.tr;
  if (k === 'get') { S.tr = { ...S.tr, busy: true, done: 0, total: S.tr.size }; $('trMsg').textContent = ''; call('gbTrGet').catch(() => {}); trRender(); }
  else if (k === 'stop') call('gbTrStop').catch(() => {});
  else if (k === 'now') { call('gbTrNow').catch(() => {}); $('trMsg').textContent = T('روح للعبة أو أي صفحة إنجليزية الحين...', 'Go to the game or any English page now...'); setTimeout(() => { if ($('trMsg')) $('trMsg').textContent = ''; }, 9000); }
  else if (k === 'remove') call('gbTrRemove').then((d) => { S.tr = d; if (S.settings && S.settings.screen_tr) S.settings.screen_tr.on = false; trRender(); }).catch(() => {});
});
function trGet(d) { if (d.state) { S.tr = d.state; $('trMsg').textContent = d.error || ''; } else S.tr = { ...S.tr, busy: true, done: d.done, total: d.total }; if (S.page === 'gtools' && S.gt.tab === 'tr') trRender(); }
const gtIcon = (g) => g.icon ? `<img class="gt-ic" alt="" src="${esc(g.icon)}">` : '<span class="gt-ic"></span>';
const gtDays = (g) => g.last ? Math.floor((Date.now() / 1000 - g.last) / 86400) : g.sure ? 1e6 : -1; // -1: nobody knows
function gtSizes() {
  const d = S.gt.sizes || {}, all = d.games || [], old = segGet('gtSort') === 'old';
  $('gtDrives').innerHTML = (d.drives || []).map((x) => { const used = x.total ? (x.total - x.free) / x.total * 100 : 0; return `<div class="card gt-drive"><b>${L(esc(x.drive))}</b><span>${T(`فاضي ${humanSize(x.free)} من ${humanSize(x.total)}`, `${humanSize(x.free)} free of ${humanSize(x.total)}`)}</span><i class="gt-bar"><i style="width:${used.toFixed(1)}%" class="${used > 90 ? 'hot' : ''}"></i></i></div>`; }).join('');
  const list = (old ? all.filter((g) => gtDays(g) >= 60) : all.slice()).sort((a, b) => b.size - a.size), sum = list.reduce((n, g) => n + Math.max(0, g.size), 0);
  $('gtSum').textContent = old ? (list.length ? T(`${list.length} لعبة ما لعبتها من شهرين أو أكثر، وتاخذ ${humanSize(sum)}.`, `${list.length} games not played for two months or more take ${humanSize(sum)}.`) : '') : T(`${list.length} لعبة تاخذ ${humanSize(sum)}.`, `${list.length} games take ${humanSize(sum)}.`);
  const top = Math.max(1, ...list.map((g) => g.size));
  $('gtList').innerHTML = list.length ? list.map((g) => { const n = gtDays(g); return `<div class="gt-row">${gtIcon(g)}<div class="gt-txt"><b><bdi>${esc(g.name)}</bdi></b><small>${L(esc(g.drive))} · ${n < 0 ? T('ما نعرف متى لعبتها', 'we don’t know when you played it') : n >= 1e6 ? T('ما لعبتها أبداً', 'never played') : T('آخر مرة ', 'last played ') + fmtDay(g.last)}</small><i class="gt-bar"><i style="width:${(Math.max(0, g.size) / top * 100).toFixed(1)}%"></i></i></div><span class="gt-n">${g.size < 0 ? '...' : g.size ? humanSize(g.size) : '–'}</span><button class="btn small ghost" data-gtdel="${esc(g.id)}">${T('إلغاء التثبيت', 'Uninstall')}</button></div>`; }).join('')
    : `<div class="empty">${old ? T('ما عندك ألعاب منسية ✓', 'No forgotten games ✓') : T('ما لقينا ألعاب.', 'No games found.')}</div>`;
}
const saveWhy = (w) => w === 'before' ? T('قبل الترجيع', 'before putting back') : T('نسختك', 'yours');
function gtSaves() {
  const list = (S.gt.saves || {}).games || [];
  $('gtSaves').innerHTML = list.length ? list.map((g) => { const size = (g.places || []).reduce((n, p) => n + p.size, 0), guess = (g.places || []).some((p) => p.guess); return `<div class="gt-save"><div class="gt-row">${gtIcon(g)}<div class="gt-txt"><b><bdi>${esc(g.name)}</bdi></b><small>${(g.places || []).length ? humanSize(size) + (guess ? ' · ' + T('لقيناها من الاسم، تأكد من المكان', 'found by name; check the place') : '') : T('ما لقينا تخزيناتها الحين، بس عندك نسخ', 'Its saves aren’t there now, but you have copies')}</small></div>
      ${(g.places || []).length ? `<button class="btn small primary" data-gtcopy="${esc(g.id)}">${T('خذ نسخة', 'Make a copy')}</button>` : ''}</div>
      ${(g.places || []).map((p) => `<div class="gt-path" title="${esc(p.path)}"><bdi dir="ltr">${esc(p.path)}</bdi></div>`).join('')}
      ${(g.copies || []).map((c) => `<div class="gt-copy"><span>${L(new Date(c.at * 1000).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' }))}</span><small>${humanSize(c.size)} · ${saveWhy(c.why)}</small><button class="btn small ghost" data-gtback="${esc(g.id)}" data-f="${esc(c.file)}"><svg><use href="#i-undo"/></svg>${T('رجّعها', 'Put it back')}</button></div>`).join('')}</div>`; }).join('')
    : `<div class="empty">${T('ما لقينا تخزينات على جهازك. الألعاب الأونلاين تحفظ تقدمك بسيرفراتها.', 'No saves found on this PC. Online games keep your progress on their servers.')}</div>`;
}
function gtSaveDone(d) {
  if (d.running) { toast(T('سكّر اللعبة أول، وبعدها رجّع النسخة.', 'Close the game first, then put the copy back.'), 'warn'); gtSaves(); return; }
  if (d.ok) toast(d.act === 'copy' ? T('انحفظت النسخة ✓', 'Copy saved ✓') : T('رجعت التخزينات ✓ واللي كان موجود قبلها انحفظ بنسخة.', 'The saves are back ✓ What was there before is kept in a copy.'), 'ok');
  else toast(d.none ? T('ما فيه ملفات ننسخها.', 'There are no files to copy.') : T('ما ضبطت. يمكن اللعبة مفتوحة أو القرص مليان. التفاصيل بالسجل.', 'It didn’t work. The game may be open or the drive full. Details are in the log.'), 'err');
}
// degrees the view turns for one step of the mouse at sensitivity 1 (normal aim, the games' own settings)
const SENS = [['cs2', 'Counter-Strike 2', 0.022], ['apex', 'Apex Legends', 0.022], ['cod', 'Call of Duty / Warzone', 0.0066], ['eft', 'Escape from Tarkov', 0.125], ['fn', 'Fortnite (%)', 0.005555], ['mc', 'Minecraft (%)', 0], ['ow', 'Overwatch 2', 0.0066], ['r6', 'Rainbow Six Siege', 0.00572957795], ['val', 'VALORANT', 0.07]];
const snDeg = (k, v) => k === 'mc' ? Math.pow(v / 200 * 0.6 + 0.2, 3) * 1.2 : v * SENS.find((x) => x[0] === k)[2];
const snInv = (k, deg) => k === 'mc' ? (Math.cbrt(deg / 1.2) - 0.2) / 0.6 * 200 : deg / SENS.find((x) => x[0] === k)[2];
function snInit() {
  if (!$('snFrom').options.length) {
    const o = SENS.map(([k, n]) => `<option value="${k}">${n}</option>`).join('') + `<option value="cm">${T('لعبة ثانية (بالسنتيمتر)', 'Another game (in cm)')}</option>`;
    $('snFrom').innerHTML = o; $('snTo').innerHTML = o; $('snFrom').value = 'r6'; $('snTo').value = 'eft';
    for (const id of ['snFrom', 'snTo', 'snVal', 'snDpi']) $(id).addEventListener('input', snDraw);
  }
  snDraw();
}
function snDraw() {
  const f = $('snFrom').value, t = $('snTo').value, v = Number($('snVal').value), dpi = Number($('snDpi').value);
  $('snValT').textContent = f === 'cm' ? T('كم سنتيمتر تلف لفة كاملة', 'Centimetres for a full turn') : T('حساسيتك فيها', 'Your sensitivity in it');
  let deg = 0; if (v > 0 && dpi >= 50) deg = f === 'cm' ? 360 * 2.54 / (v * dpi) : snDeg(f, v);
  const cm = deg > 0 ? 360 * 2.54 / (deg * dpi) : 0, out = deg > 0 && t !== 'cm' ? snInv(t, deg) : 0;
  $('snCm').textContent = cm ? cm.toFixed(1) + ' cm' : '–';
  $('snOut').textContent = !deg ? '–' : t === 'cm' ? cm.toFixed(1) + ' cm' : out > 0 ? String(Number(out.toFixed(out < 1 ? 3 : 2))) : '–';
  const whole = ['r6', 'mc'].includes(t);
  $('snNote').textContent = t === 'mc' && deg && out <= 0 ? T('ماين كرافت ما تنزل لهالبطء. نزّل سرعة الماوس.', 'Minecraft can’t go that slow. Lower the mouse’s DPI.')
    : T('للتصويب العادي بدون منظار، وبإعدادات اللعبة الأصلية.', 'For normal aim without a scope, with the game’s own settings.') + (whole ? ' ' + T('هاللعبة تقبل أرقام صحيحة، فاختار الأقرب.', 'This game takes whole numbers; pick the nearest.') : '') + ' ' + T('لعبتك مو بالقائمة؟ اختار «لعبة ثانية» وقيس اللفة الكاملة بالمسطرة.', 'Game not listed? Choose “Another game” and measure a full turn with a ruler.');
}
const ADVICE = {
  xmp: () => [T('شغّل سرعة الرام الكاملة أول (مجاني)', 'First, run your RAM at full speed (free)'), T('رامك تشتغل بسرعة أقل من سرعتها. تتفعّل من البيوس باسم XMP أو EXPO.', 'Your RAM runs below its rated speed. Turn on XMP or EXPO in the BIOS.')],
  disk: (i) => [T('فضّي قرص الويندوز (مجاني)', 'Free up the Windows drive (free)'), T(`باقي ${L(i.free + '%')} بس، والقرص المليان يبطّئ الجهاز.`, `Only ${i.free}% is left, and a full drive slows the PC.`)],
  ram: (i, l) => l === 'buy' ? [T('زيد الرام', 'Add RAM'), T(`عندك ${L(i.gb + ' GB')}` + (i.peak ? `، ووصل استخدامها ${L(i.peak + '%')} وانت تلعب.` : '، وأغلب الألعاب الجديدة تبي 16 أو أكثر.'), `You have ${i.gb} GB` + (i.peak ? `, and it reached ${i.peak}% while you played.` : ', and most new games want 16 or more.'))]
    : [T('الرام كافية', 'Your RAM is enough'), T(`عندك ${L(i.gb + ' GB')}، ما تحتاج تزيدها.`, `You have ${i.gb} GB; no need for more.`)],
  cpu: (i) => [T('المعالج هو اللي يفرق معاك', 'The processor is what would help'), T(`بألعابك كرت الشاشة ينتظر المعالج ${L(i.cpu + '%')} من الوقت. كرت أقوى ما راح يزيد فريماتك وايد قبل المعالج.`, `In your games the graphics card waits for the processor ${i.cpu}% of the time. A stronger card won’t add much before the processor.`)],
  gpu: (i) => [T('كرت الشاشة هو اللي يفرق معاك', 'The graphics card is what would help'), T(`بألعابك الكرت شغّال بكامل طاقته ${L(i.gpu + '%')} من الوقت. وقبل لا تشتري، جرّب تنزّل الدقة أو الإعدادات وشوف إذا الفريمات تكفيك.`, `In your games the card works flat out ${i.gpu}% of the time. Before buying, try a lower resolution or settings and see if the frames are enough.`)],
  none: (i) => [T('ما تحتاج ترقّي شي الحين', 'You don’t need to upgrade anything now'), T(`الفريمات واقفة عند حد ${L(i.cap + '%')} من الوقت، وقطعك فيها قوة زايدة.`, `The frames sit at a limit ${i.cap}% of the time, and your parts have power to spare.`)],
  even: () => [T('جهازك متوازن', 'Your PC is balanced'), T('ما فيه قطعة وحدة ماسكة الفريمات، فترقية قطعة وحدة ما تفرق وايد.', 'No single part holds the frames back, so changing just one won’t do much.')],
  play: () => [T('العب شوي أول', 'Play a while first'), T('نحتاج نشوف جهازك وانت تلعب عشان نقولك أي قطعة تفرق.', 'We need to see your PC while you play to say which part would help.')],
};
function renderAdvice(list) {
  $('advList').innerHTML = list.map((a) => { const w = (ADVICE[a.id] || (() => null))(a.info || {}, a.level); return w ? `<div class="ready-row ${a.level === 'ok' ? 'ok' : a.level === 'info' ? 'wait' : 'fix'}"><span class="ready-ico ${a.level === 'ok' ? 'ok' : a.level === 'info' ? 'wait' : 'fix'}">${a.level === 'ok' ? '✓' : a.level === 'info' ? '…' : '!'}</span><div class="ready-txt"><b>${w[0]}</b><span>${w[1]}</span></div></div>` : ''; }).join('');
}
document.addEventListener('click', async (e) => {
  const q = (s) => e.target.closest(s); let b;
  if ((b = q('#gtTabs button'))) { S.gt.tab = b.dataset.v; gtOpen(); }
  else if ((b = q('#gtSort button'))) { segSet('gtSort', b.dataset.v); gtSizes(); }
  else if ((b = q('[data-gtdel]'))) {
    const g = ((S.gt.sizes || {}).games || []).find((x) => x.id === b.dataset.gtdel) || {};
    if (await modal(T('إلغاء تثبيت اللعبة', 'Uninstall the game'), g.steam ? T(`بيفتح لك Steam ويسألك قبل لا يحذف <b>${esc(g.name)}</b>.`, `Steam will open and ask you before it removes <b>${esc(g.name)}</b>.`) : T(`بتفتح لك صفحة البرامج بالويندوز. دوّر على <b>${esc(g.name)}</b> واحذفها منها.`, `Windows’ apps page will open. Find <b>${esc(g.name)}</b> there and remove it.`), T('افتح', 'Open'))) call('gbGtUninstall', g.id).catch(() => {});
  } else if ((b = q('[data-gtcopy]'))) { b.disabled = true; call('gbSavesCopy', b.dataset.gtcopy).catch(() => {}); }
  else if ((b = q('[data-gtback]'))) {
    if (await modal(T('ترجيع النسخة', 'Put the copy back'), T('التخزينات الحالية تنحفظ بنسخة أول، وبعدها ترجع هالنسخة مكانها. إذا اللعبة تستخدم حفظ Steam السحابي، ممكن يسألك Steam أي نسخة تبي: اختار اللي على جهازك.', 'The current saves are copied first, then this copy takes their place. If the game uses Steam Cloud, Steam may ask which one you want: choose the one on this PC.'), T('رجّعها', 'Put it back'))) { b.disabled = true; call('gbSavesBack', b.dataset.gtback, b.dataset.f).catch(() => {}); }
  }
});

/* ------------------------------------------------------------ play reports, and what the program changed */
function loadReports() { call('gbReports').then(renderReports).catch(() => {}); }
const prNum = (v, u) => v ? `<b dir="ltr">${Math.round(v)}${u}</b>` : '<b>–</b>';
function renderReports(list) {
  list = list || []; const r = list[0], c = (r && r.check) || {}, v = VERDICT[c.label];
  $('prLast').innerHTML = r ? `<div class="card pr-last"><div class="row"><div><small>${T('آخر لعبة', 'Last game')} · ${fmtDay(r.at)}</small><h2><bdi>${esc(r.name || gameTitle(r.exe))}</bdi></h2></div></div>
    <div class="pr-nums"><div><small>${T('مدة اللعب', 'Played')}</small><b>${fmtPlayed(r.secs)}</b></div><div><small>${T('متوسط الفريمات', 'Average FPS')}</small>${prNum(c.fps, '')}</div><div><small>${T('أعلى حرارة للمعالج', 'Hottest processor')}</small>${prNum(c.cpu_max, '°C')}</div><div><small>${T('أعلى حرارة للكرت', 'Hottest graphics card')}</small>${prNum(c.gpu_max, '°C')}</div></div>
    ${v ? `<div class="pr-why"><b>${esc(v.t())}</b><p>${esc(v.p())}</p></div>` : `<div class="foot">${T('اللعب كان قصير، فما فيه قراءات كافية للفريمات.', 'It was a short session, so there are not enough readings for the frames.')}</div>`}</div>`
    : `<div class="card"><div class="empty">${T('ما فيه تقارير للحين. العب ووضع اللعب شغّال، ولما تسكّر اللعبة يطلع تقريرها هني.', 'No reports yet. Play with game mode on, and when you close the game its report shows here.')}</div></div>`;
  $('prList').innerHTML = list.length > 1 ? `<div class="pr-row pr-head"><span>${T('اللعبة', 'Game')}</span><span>${T('متى', 'When')}</span><span>${T('المدة', 'Length')}</span><span>${T('الفريمات', 'Frames')}</span><span>${T('المعالج / الكرت', 'CPU / GPU')}</span></div>` + list.slice(1).map((x) => { const k = x.check || {}; return `<div class="pr-row"><b><bdi>${esc(x.name || gameTitle(x.exe))}</bdi></b><span>${fmtDay(x.at)}</span><span>${fmtPlayed(x.secs)}</span><span>${k.fps ? T(`${L(String(Math.round(k.fps)))} فريم`, `${Math.round(k.fps)} FPS`) : '–'}</span><span>${k.cpu_max && k.gpu_max ? L(`${Math.round(k.cpu_max)}° / ${Math.round(k.gpu_max)}°`) : '–'}</span></div>`; }).join('') : `<div class="empty">${T('التقارير السابقة تتجمع هني.', 'Earlier reports gather here.')}</div>`;
}
S.ch = { list: [] };
function loadChanges() { if (!S.ch.list.length) $('chList').innerHTML = `<div class="card"><div class="empty">${T('نقرا التعديلات...', 'Reading the changes...')}</div></div>`; call('gbChanges').catch(() => {}); }
const CH_GROUP = {
  game: () => [T('إعدادات اللعب بالويندوز', 'Windows settings for games'), T('من صفحة «جاهزية اللعب»', 'From the Game readiness page')],
  start: () => [T('أشياء وقفناها من إنها تشتغل مع الويندوز', 'Things kept from starting with Windows'), T('من صفحة «تحسين الجهاز»', 'From the PC tune-up page')],
  net: () => [T('الشبكة', 'Network'), T('من صفحة «الشبكة»', 'From the Network page')],
  guard: () => [T('إصلاحات الأمان', 'Security fixes'), T('من صفحة «الحماية». ترجيعها يرجّع المشكلة اللي انصلحت.', 'From the Protection page. Putting them back brings back the problem they fixed.')],
};
const CH_KIND = { Services: () => T('خدمة', 'Service'), Tasks: () => T('مهمة مجدولة', 'Scheduled task'), Store: () => T('برنامج من المتجر', 'Store app'), Startup: () => T('برنامج', 'Program') };
function chName(c) {
  if (c.group === 'game') return READY[c.key] ? READY[c.key].t() : c.key;
  if (c.group === 'net') return c.kind === 'dns' ? T('تغيير DNS', 'DNS changed') : c.kind === 'nic' ? T('توفير الطاقة بكرت الشبكة', 'Network card power saving') : T('تغيير DNS وتوفير الطاقة بكرت الشبكة', 'DNS and network card power saving');
  return c.show || T('إصلاحات أمان', 'Security fixes');
}
function renderChanges(d) {
  S.ch.list = d.list || []; const by = {}; S.ch.list.forEach((c, i) => (by[c.group] = by[c.group] || []).push([c, i]));
  $('chList').innerHTML = S.ch.list.length ? ['game', 'start', 'net', 'guard'].filter((g) => by[g]).map((g) => { const [t, s] = CH_GROUP[g](); return `<div class="card"><h2>${t}</h2><div class="sub">${s}</div>${by[g].map(([c, i]) => `<div class="ch-row"><div><b><bdi>${esc(chName(c))}</bdi></b><small>${[CH_KIND[c.kind] ? CH_KIND[c.kind]() : '', c.when ? L(esc(c.when.slice(0, 16))) : ''].filter(Boolean).join(' · ')}</small></div><button class="btn small" data-chundo="${i}"><svg><use href="#i-undo"/></svg>${T('رجّع', 'Put back')}</button></div>`).join('')}</div>`; }).join('')
    : `<div class="card"><div class="empty">${T('ما فيه تعديلات الحين ✓ جهازك مثل ما كان.', 'No changes now ✓ Your PC is as it was.')}</div></div>`;
}
function onChangeDone(d) {
  if (d.busy) { toast(T('فيه شغل ثاني يشتغل الحين. انتظره يخلص وجرّب.', 'Something else is running now. Let it finish, then try.'), 'warn'); loadChanges(); }
  else if (d.ok) { toast(T(`رجع «${chName(d)}» مثل ما كان ✓`, `“${chName(d)}” is back as it was ✓`), 'ok'); if (['start', 'game', 'net'].includes(d.group)) toast(T('بعض التعديلات ما ترجع كاملة إلا بعد ما تعيد تشغيل الجهاز.', 'Some changes are only fully back after you restart the PC.')); }
  else if (d.admin) onReadyDone({ admin: true, id: d.key });
  else toast(T('ما رجع: ', "It wasn't put back: ") + (d.error || ''), 'err');
}
document.addEventListener('click', async (e) => {
  const b = e.target.closest('[data-chundo]'); if (!b) return; const c = S.ch.list[+b.dataset.chundo]; if (!c) return;
  if (!await modal(T('ترجيع التعديل', 'Put it back'), c.group === 'guard' ? T('هذا إصلاح أمان. إذا رجّعته ترجع المشكلة اللي كانت قبله. متأكد؟', 'This was a security fix. Putting it back brings back the problem it fixed. Are you sure?') : T(`يرجع <b>${esc(chName(c))}</b> مثل ما كان قبل البرنامج.`, `<b>${esc(chName(c))}</b> goes back to how it was before the program.`), T('رجّع', 'Put back'), c.group === 'guard')) return;
  document.querySelectorAll('[data-chundo]').forEach((x) => { x.disabled = true; }); b.textContent = T('نرجّعه...', 'Putting it back...');
  call('gbChangeUndo', { group: c.group, kind: c.kind, key: c.key, show: c.show || '' }).catch(() => loadChanges());
});

/* ------------------------------------------------------------ reporting a problem */
S.rep = { text: '', open: false, queue: [] };
// one page for both: a problem the user noticed, and one the program noticed by itself
async function repOpen(kind, first = '') {
  if (S.rep.open || $('modal').classList.contains('on')) { if (kind !== 'user') S.rep.queue.push(kind); return; }
  S.rep.open = true; S.rep.text = '';
  call('gbReport', kind).catch(() => {});
  const title = kind === 'studio' ? T('الاستوديو انقفل بروحه', 'The studio closed by itself') : kind === 'app' ? T('البرنامج انقفل بروحه', 'The program closed by itself') : T('بلّغ عن مشكلة', 'Report a problem');
  const lead = kind === 'studio' ? T('صارت مشكلة وانقفل الاستوديو. إذا كنت تشتغل على مشروع، تلقاه بصفحة «الاستوديو».', 'Something went wrong and the studio closed. If you were working on a project, you can find it on the Studio page.')
    : kind === 'app' ? T('المرة اللي فاتت صارت مشكلة وانقفل البرنامج. الحين رجع يشتغل.', 'Something went wrong last time and the program closed. It is running again now.') : T('اكتب لنا شنو صار، وبنشوفها ونصلحها.', 'Tell us what happened, and we will look into it.');
  const p = modal(title, `<p style="margin-top:0">${lead}</p>
    <textarea id="repNote" class="rep-note" maxlength="800" rows="4" placeholder="${T('شنو كنت تسوي لما صارت؟ (اختياري إذا انقفل بروحه)', 'What were you doing when it happened? (optional if it closed by itself)')}">${esc(first)}</textarea>
    <details class="rep-see"><summary>${T('شوف اللي بينرسل بالضبط', 'See exactly what is sent')}</summary><pre id="repText" dir="ltr">${T('نجهّز التفاصيل...', 'Getting the details ready...')}</pre></details>
    <div class="foot">${T('ما ينرسل شي إلا إذا ضغطت «أرسل البلاغ». اسمك وأسماء مجلداتك وملفاتك تنشال منه، ويوصل لصاحب البرنامج بس.', 'Nothing is sent unless you press Send report. Your name and the names of your folders and files are taken out, and only the program’s maker gets it.')}</div>`,
  T('أرسل البلاغ', 'Send report'), false, false, kind === 'user' ? T('إلغاء', 'Cancel') : T('تجاهل', 'Ignore'));
  const ok = $('mOk'), ready = () => { ok.disabled = !S.rep.text || (kind === 'user' && $('repNote').value.trim().length < 3); };
  S.rep.ready = ready; $('repNote').oninput = ready; ready();
  let note = ''; const keep = () => { note = $('repNote') ? $('repNote').value : ''; }; $('repNote').addEventListener('input', keep); keep();
  const yes = await p; ok.disabled = false; S.rep.open = false; S.rep.ready = null;
  if (yes) { toast(T('نرسل البلاغ...', 'Sending the report...')); call('gbReportSend', note).catch(() => {}); }
  else if (kind !== 'user') call('gbCrashIgnore').catch(() => {});
  const next = S.rep.queue.shift(); if (next) setTimeout(() => repOpen(next), 400);
}
function onReport(d) { S.rep.text = d.text || ' '; if ($('repText')) $('repText').textContent = d.text || ''; if (S.rep.ready) S.rep.ready(); }
function onReportDone(d) {
  if (d.ok) { toast(T('وصل البلاغ ✓ شكراً لك.', 'The report arrived ✓ Thank you.'), 'ok'); return; }
  modal(T('ما قدرنا نرسله الحين', 'It couldn’t be sent now'), d.saved ? T('حفظنا البلاغ بملف على سطح المكتب. اضغط «افتح الدسكورد» وارسله هناك.', 'The report is saved in a file on your desktop. Press Open Discord and send it there.') : T('جرّب بعد شوي، أو كلّمنا بالدسكورد.', 'Try again later, or message us on Discord.'), T('افتح الدسكورد', 'Open Discord')).then((y) => { if (y) call('gbOpenURL', d.discord).catch(() => {}); });
}
function onCrash(d) { if (!$('guide').hidden) { S.rep.queue.push(d.kind); return; } repOpen(d.kind); }

/* TwitchTest: fetched from its official page, kept up to date, started on request */
function ttOpen() { $('ttBtn').disabled = true; call('gbTTOpen').catch(() => {}); }
function renderTT(d) {
  if (!d) return;
  const msg = {
    checking: T('نشيّك على آخر نسخة بموقع TwitchTest...', 'Checking TwitchTest’s site for the newest version...'),
    downloading: T(`نحمّل TwitchTest ${d.latest || ''} من موقعه الرسمي...`, `Downloading TwitchTest ${d.latest || ''} from its official site...`),
    scanning: T('نفحصه بـ Windows Defender قبل لا نشغّله...', 'Checking it with Windows Defender before starting it...'),
    starting: T('نشغّله... لو طلع لك سؤال ويندوز وافق عليه.', 'Starting it... If Windows asks, say yes.'),
    done: T(`اشتغل TwitchTest ${d.installed || ''} ✓ حط مفتاح البث فيه واختار السيرفرات القريبة منك.`, `TwitchTest ${d.installed || ''} is open ✓ Enter your stream key and pick the servers near you.`),
    error: d.err || '',
  }[d.phase];
  if (msg) $('ttStatus').textContent = msg;
  else if (d.installed) $('ttStatus').textContent = T(`عندك TwitchTest ${d.installed}، ويتحدث بروحه لما تفتحه.`, `You have TwitchTest ${d.installed}; it updates itself when you open it.`);
  $('ttStatus').className = 'foot' + (d.phase === 'error' ? ' c-warn' : '');
  $('ttBtn').disabled = !!d.busy;
}

/* the studio's saved projects, on the Library page */
function loadProjects() {
  call('gbProjects').then((list) => {
    list = list || [];
    $('projList').innerHTML = list.length ? list.slice(0, 6).map((r) => `<div class="play-row">${avatar(r.title)}<div class="app-name">${esc(r.title)}<small dir="${EN ? 'ltr' : 'rtl'}">${r.missing ? T('الملف انحذف أو انتقل', 'The file was deleted or moved') : T('آخر مرة', 'Last opened') + ' ' + fmtDay(r.at)}</small></div>` +
      `<button class="btn small" data-proj="${esc(r.path)}" ${r.missing ? 'disabled' : ''}>${T('افتح', 'Open')}</button></div>`).join('')
      : `<div class="empty">${T('ما حفظت مشاريع للحين. بالاستوديو اضغط «احفظ المشروع» فوق.', 'No saved projects yet. In the studio, press “Save the project” at the top.')}</div>`;
  }).catch(() => {});
}
function studioNew() {
  const b = $('studioNew'); b.disabled = true; setTimeout(() => { b.disabled = false; }, 2500);
  call('gbStudioNew').then((ok) => { if (ok) toast(T('ينفتح الاستوديو...', 'Opening the studio...')); else oops(T('ما انفتح الاستوديو.', "The studio didn't open."), '', studioNew); }).catch(() => {});
}
window.addEventListener('focus', () => { if (S.page === 'studio') loadProjects(); if (S.page === 'montage') loadMon(); });
function projOpen(path) {
  call('gbProjectOpen', path).then((r) => {
    if (r && r.error) toast(r.error, 'err');
    else if (r && r.ok) toast(T('ينفتح بالاستوديو...', 'Opening in the studio...'));
  }).catch(() => {});
}

/* ------------------------------------------------------------ ease: help for each page, words explained */
// what each page does, and how to use it, in the window's language
const H = (ar, en, sa, se) => ({ what: () => T(ar, en), steps: () => (EN ? se : sa) });
const HELP = {
  launcher: H('كل ألعابك من Steam و Epic و Xbox و GOG و Ubisoft وغيرها بمكان واحد. اضغط «العب» وتشتغل من متجرها.',
    'All your games from Steam, Epic, Xbox, GOG, Ubisoft and more in one place. Press “Play” and it starts from its store.',
    ['الألعاب الجديدة تطلع هني بروحها، ووضع اللعب يشتغل معاها تلقائياً.', 'لعبة ما لقيناها؟ اضغط «أضف لعبة» واختار ملف تشغيلها (exe).', 'زر النقاط الثلاث على البطاقة يخفي اللعبة أو يفتح مكانها.'],
    ['New games show up here by themselves, and game mode comes on with them.', 'A game we missed? Press “Add a game” and pick its exe.', 'The three-dot button on a card hides the game or opens its folder.']),
  home: H('الصفحة الأولى: تشغّل منها وضع اللعب، وتشوف حرارة جهازك والرام، وفيها اقتراحات تسرّع جهازك بضغطة.',
    'The first page: turn game mode on, see your temperatures and RAM, and get tips that speed up your PC in one click.',
    ['اضغط زر التشغيل الكبير قبل لا تلعب، أو شغّل «تفعيل تلقائي لما تشتغل لعبة» وهو يشتغل بروحه.', 'تحت «اقتراحات لجهازك» كل اقتراح معاه زر يصلّحه.', 'الإجراءات السريعة تحت تنظّف وتفضّي الرام وتصوّر بضغطة.'],
    ['Press the big power button before you play, or turn on “Turn on automatically when a game starts”.', 'Under “Tips for your PC”, each tip has a button that fixes it.', 'The quick actions below clean, free RAM and record in one click.']),
  procs: H('تختار البرامج اللي توقف مؤقتاً وقت اللعب عشان ما تاخذ من المعالج. ترجع لحالها لما تسكّر اللعبة.',
    'Choose the programs that pause while you play so they don’t take processor time. They come back when you close the game.',
    ['فعّل المفتاح جنب أي برنامج تبيه يوقف وقت اللعب.', 'البرنامج الموقوف يبقى مفتوح بكل حالته، بس ما يشتغل.', 'الدسكورد و OBS ما يوقفون أبداً.'],
    ['Turn on the switch next to any program you want paused while playing.', 'A paused program stays open as it was; it just doesn’t run.', 'Discord and OBS are never paused.']),
  ready: H('نقاط جهازك من 100 للعب: إعدادات ويندوز للألعاب، وتعريف كرت الشاشة، وسرعة الرام، والمساحة، والحرارة. وتحت تشوف شنو ماسك الفريمات وأنت تلعب.',
    "Your PC's score out of 100 for gaming: Windows game settings, the graphics driver, RAM speed, disk space and temperature. Below, see what holds your frames back while you play.",
    ['اضغط «صلّحه» جنب أي شي ناقص. تعديلات ويندوز لها زر «رجّع».', 'بعض الإعدادات تحتاج البرنامج يشتغل كمسؤول، وبعضها يشتغل بعد إعادة تشغيل الجهاز.', 'العب شوي ووضع اللعب شغّال، وتطلع لك نتيجة «شنو ماسك الفريمات».'],
    ['Press “Fix it” next to anything missing. Windows changes have an “Undo” button.', 'Some settings need the program running as administrator, and some take effect after a restart.', 'Play a while with game mode on to see what holds your frames back.']),
  games: H('هني تقول للبرنامج شنو ألعابك، عشان يعرف متى تلعب ويشغّل وضع اللعب بروحه.',
    'Tell the program which games you play, so it knows when you’re playing and turns game mode on by itself.',
    ['اضغط «إضافة ملف exe» واختار ملف تشغيل اللعبة، أو «من البرامج المفتوحة الحين» واللعبة شغّالة، أو اسحب الملف على النافذة.', 'البرنامج يلقى ألعاب Steam و Epic وغيرها بروحه بعد.'],
    ['Press “Add exe file” and pick the game’s .exe, or “From the apps open now” while the game runs, or drag the file onto the window.', 'The program also finds Steam, Epic and other library games by itself.']),
  clean: H('تنظّف الملفات المؤقتة اللي تتجمع وتاخذ مساحة من الهارديسك.', 'Cleans the temporary files that pile up and take disk space.',
    ['اضغط «فحص» عشان تشوف الحجم.', 'اختار اللي تبيه واضغط «نظّف المحدد». الملفات المستخدمة الحين ما تنلمس.'],
    ['Press “Scan” to see the size.', 'Pick what you want and press “Clean selected”. Files in use are left alone.']),
  ram: H('تشوف شكثر رام مستخدمة، وتفضّي الرام المحجوزة بدون فايدة قبل اللعب.', 'See how much RAM is used, and free RAM that is held for nothing before you play.',
    ['اضغط «فضّي الرام الحين» قبل لا تلعب.', 'تقدر تخليه يفضّيها بروحه من «تلقائي وقت اللعب».'],
    ['Press “Free up RAM now” before you play.', 'You can let it free RAM by itself under “Automatic while gaming”.']),
  temps: H('حرارة المعالج وكرت الشاشة والفريمات، والنافذة العائمة اللي تطلع فوق اللعبة.', 'Processor and graphics card temperatures and FPS, and the overlay that shows on top of your game.',
    ['شغّل النافذة العائمة واختار شنو يطلع فيها.', 'تحرّكها بـ Ctrl+Shift+M وتخفيها بـ Ctrl+Shift+O.'],
    ['Turn the overlay on and choose what it shows.', 'Move it with Ctrl+Shift+M and hide it with Ctrl+Shift+O.']),
  colors: H('تغيّر سطوع وتباين وألوان الشاشة، وتحفظها بروفايلات تتحول بينها بضغطة أو لكل لعبة.', 'Change your screen’s brightness, contrast and colours, and save them as profiles to switch in one click or per game.',
    ['اختار الشاشة، وحرّك الأشرطة لين يعجبك الشكل.', 'اضغط «احفظ كبروفايل».'],
    ['Pick the screen and move the sliders until you like it.', 'Press “Save as profile”.']),
  specs: H('قطع جهازك وأرقامها، وصحة الهارديسكات والرام والحرارة.', 'Your PC’s parts and their numbers, and the health of your drives, RAM and temperatures.',
    ['تقدر تنسخ المواصفات وترسلها لأي أحد يساعدك.'], ['You can copy the specs and send them to someone helping you.']),
  updates: H('تفحص برامجك وتحدّثها من مصدرها الرسمي بدون ما تفتح كل برنامج.', 'Checks your programs and updates them from their official source without opening each one.',
    ['اضغط «فحص التحديثات»، بعدين حدّث اللي تبيه.'], ['Press “Check for updates”, then update what you want.']),
  record: H('تصوّر اللعب بكرت الشاشة بدون OBS، وكل صوت بتراك. وفيها المعاينة والكاميرا والإعادة الفورية.', 'Record your games on the graphics card without OBS, with each sound on its own track. Preview, camera and instant replay are here too.',
    ['اختار مجلد الحفظ، واضغط «ابدأ التسجيل» أو Ctrl+Alt+R من داخل اللعبة.', 'المعاينة توريك بالضبط اللي بيتصوّر.', 'الإعادة الفورية تحفظ آخر دقائق من اللعب بكلمة أو اختصار.'],
    ['Pick a folder, then press “Start recording” or Ctrl+Alt+R from inside the game.', 'The preview shows exactly what gets recorded.', 'Instant replay saves the last minutes of play with a word or a shortcut.']),
  gtools: H('مساحة ألعابك، ونسخ من تخزيناتها، وتحويل الحساسية من لعبة للثانية، وترجمة شاشة اللعبة للعربي.', 'The space your games take, copies of their saves, your sensitivity turned from one game to another, and the game’s screen in Arabic.',
    ['«المنسية» توريك الألعاب اللي ما لعبتها من زمان وكم تاخذ.', 'قبل لا ترجّع نسخة تخزين، سكّر اللعبة.', 'محوّل الحساسية للتصويب العادي، مو للمنظار.'],
    ['“Forgotten” shows games you have not played for long and the space they take.', 'Close the game before you put a copy of its saves back.', 'The sensitivity is for normal aim, not for scopes.']),
  reports: H('كم لعبت، والفريمات، والحرارة بعد كل لعبة، وأي قطعة تفرق لو بترقّي جهازك.', 'How long you played, the frame rate and the temperatures after each game, and which part would help if you upgrade.',
    ['التقرير ينضاف بروحه لما تسكّر اللعبة.', 'لازم وضع اللعب يكون شغّال.'], ['A report is added by itself when you close the game.', 'Game mode has to be on.']),
  changes: H('كل شي غيّره البرنامج بجهازك، ومعاه زر يرجعه.', 'Everything the program changed on your PC, with a button to put it back.',
    ['اضغط «رجّع» جنب التعديل، وبس هو يرجع.', 'بعض التعديلات تحتاج تعيد تشغيل الجهاز.'], ['Press “Put back” beside a change; only that one goes back.', 'Some changes need the PC restarted.']),
  studio: H('تمنتج أي فيديو من جهازك، وتحفظه كمشروع ترجع له متى ما تبي.', 'Edit any video on your PC, and save it as a project to come back to.',
    ['اضغط «افتح الاستوديو فاضي» وأضف فيديوهاتك.', 'بالاستوديو اضغط «احفظ المشروع»، وبعدها كل تعديل ينحفظ بروحه.', 'افتح ملف المشروع بضغطتين من أي مجلد وكمّل عليه.'],
    ['Press “Open the studio empty” and add your videos.', 'In the studio press “Save the project”; after that every change saves by itself.', 'Double-click the project file in any folder to go on with it.']),
  library: H('كل المقاطع اللي صوّرتها. تفتح أي مقطع بالاستوديو أو تقصّه بسرعة.', 'All the clips you recorded. Open any of them in the studio or trim it quickly.',
    ['اضغط على مقطع عشان تفتحه.', 'تقدر تدوّر باسم اللعبة.'], ['Click a clip to open it.', 'You can search by game name.']),
  montage: H('فيديوهاتك الجاهزة من الاستوديو، وكل الملفات اللي بالمجلدات اللي تختارها. وترسل أي واحد لتلفونك.', 'Your finished videos from the studio, and every file in the folders you choose. Send any of them to your phone.',
    ['أي فيديو تحفظه من الاستوديو يطلع هني بروحه.', 'اضغط «اختار مجلد»، وأي ملف تحطه فيه يطلع هني.', 'اضغط زر التلفون على الملف ووجّه كاميرا التلفون على الرمز.'],
    ['Any video you save from the studio shows up here by itself.', 'Press “Choose a folder”; any file you put in it shows up here.', 'Press the phone button on a file and point the phone’s camera at the code.']),
  network: H('تفحص الإنترنت، وتقيس السرعة، وتعرف إذا المشكلة من الراوتر ولا من شركة الإنترنت.', 'Checks your internet, measures its speed, and tells whether a problem is your router or your provider.',
    ['اضغط «ابدأ الفحص» وانتظر لين يخلص.', 'كل مشكلة يطلع لها حل بزر، وكل تعديل تقدر ترجعه.'],
    ['Press “Start check” and wait until it’s done.', 'Each problem comes with a fix button, and every change can be undone.']),
  optimizer: H('يوقف البرامج والخدمات اللي تشتغل مع الويندوز بدون فايدة. ما ينحذف شي، وكل تعديل له رجوع.', 'Turns off programs and services that start with Windows for no reason. Nothing is deleted, and every change can be undone.',
    ['اضغط «افحص الجهاز» وشوف المقترحات.', 'البرامج المهمة مثل الدسكورد و OBS و MSI Center ما تنلمس.'],
    ['Press “Scan the PC” and look at the suggestions.', 'Important programs like Discord, OBS and MSI Center are never touched.']),
  maint: H('صيانة تلقائية لجهازك بالموعد اللي تختاره، مع تقرير.', 'Automatic care for your PC at the time you choose, with a report.',
    ['اختار الأيام والساعة وشنو يسوي، أو اضغط «شغّل الصيانة الحين».', 'لو كنت تلعب أو تصوّر، ينتظر لين تخلص.'], ['Pick the days, the hour and what it does, or press “Run maintenance now”.', 'If you’re playing or recording, it waits until you’re done.']),
  guard: H('يفحص جهازك من البرامج الضارة والتعديلات المشبوهة. الفحص يقرا بس وما يرسل شي للإنترنت.', 'Scans your PC for malware and suspicious changes. It only reads, and sends nothing to the internet.',
    ['اضغط «ابدأ الفحص» وانتظر.', 'تقدر تفحص أي ملف قبل لا تفتحه من «افحص ملف».'], ['Press “Start check” and wait.', 'You can check any file before opening it under “Check a file”.']),
  settings: H('شلون يشتغل البرنامج مع ويندوز، ونسخة من إعداداتك.', 'How the program works with Windows, and a copy of your settings.',
    ['تقدر تخلي البرنامج يشتغل مع ويندوز.', 'فوق تشوف كم ياخذ البرنامج من جهازك.'], ['You can have the program start with Windows.', 'At the top you see how much the program itself uses.']),
  log: H('كل شي يسويه البرنامج ينكتب هني.', 'Everything the program does is written here.',
    ['لو صارت مشكلة، صدّر السجل وأرسله.'], ['If something goes wrong, export the log and send it.']),
  appupdate: H('نسختك من البرنامج، وشنو الجديد في كل تحديث.', 'Your version of the program, and what’s new in each update.',
    ['لو فيه نسخة جديدة، اضغط «حدّث الحين».'], ['If there’s a new version, press “Update now”.']),
  support: H('لو حاب تدعم البرنامج عشان يستمر ويتطور.', 'If you’d like to support the program so it keeps growing.', [], []),
  about: H('عن البرنامج وعني، وروابط قنواتي وسيرفر الدسكورد.', 'About the program and me, and links to my channels and Discord server.', [], []),
};
function helpOpen(page) {
  const h = HELP[page];
  if (!h) return;
  const b = document.querySelector(`.nav button[data-page="${page}"]`), name = b ? b.textContent.trim() : '';
  const steps = h.steps();
  const html = `<p class="help-what">${esc(h.what())}</p>` + (steps.length ? `<b class="help-how">${T('شلون تستعملها', 'How to use it')}</b><ul class="help-steps">${steps.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>` : '');
  modal(T(`شنو تسوي صفحة «${name}»؟`, `What does “${name}” do?`), html, T('فهمت', 'Got it'), false, true);
  glossify($('mBody'));
}
function helpButtons() {
  document.querySelectorAll('section.page').forEach((sec) => {
    const page = sec.id.replace('page-', ''), h1 = sec.querySelector('h1');
    if (!HELP[page] || !h1 || h1.querySelector('.help-btn')) return;
    const b = document.createElement('button');
    b.type = 'button'; b.className = 'help-btn'; b.textContent = EN ? '?' : '؟';
    b.title = T('شنو تسوي هالصفحة؟', 'What does this page do?'); b.setAttribute('aria-label', b.title);
    b.addEventListener('click', () => helpOpen(page));
    h1.appendChild(b);
  });
}

// technical words get a dotted line and a short explanation when you point at them
const TERMS = {
  'DISM': ['أداة من ويندوز تصلّح ملفات النظام الخربانة من نسخة ويندوز الأصلية.', 'A Windows tool that repairs broken system files from the original copy of Windows.'],
  'SFC': ['يفحص ملفات ويندوز ويرجّع أي ملف خربان.', 'Checks Windows’ files and restores any broken one.'],
  'XMP': ['وضع السرعة الكاملة للرام (إنتل). ينشغل من البايوس، وبدونه الرام تشتغل أبطأ من سرعتها.', 'Your RAM’s full-speed profile (Intel). It’s turned on in the BIOS; without it the RAM runs slower than it can.'],
  'EXPO': ['وضع السرعة الكاملة للرام (AMD). ينشغل من البايوس، وبدونه الرام تشتغل أبطأ من سرعتها.', 'Your RAM’s full-speed profile (AMD). It’s turned on in the BIOS; without it the RAM runs slower than it can.'],
  'DNS': ['مثل دليل للإنترنت: يحوّل أسماء المواقع لعناوين. السريع يخلي المواقع تفتح أسرع.', 'Like the internet’s phone book: it turns site names into addresses. A fast one makes sites open sooner.'],
  'FPS': ['الفريمات: كم صورة تطلع بالثانية. كل ما زادت، اللعب أنعم.', 'Frames per second: how many pictures are shown each second. Higher is smoother.'],
  'HEVC': ['صيغة فيديو (H.265) تعطي نفس الجودة بحجم أصغر من H.264.', 'A video format (H.265) that gives the same quality in a smaller file than H.264.'],
  'H.265': ['صيغة فيديو (HEVC) تعطي نفس الجودة بحجم أصغر من H.264.', 'A video format (HEVC) that gives the same quality in a smaller file than H.264.'],
  'H.264': ['أشهر صيغة فيديو، تشتغل على كل الأجهزة والمواقع.', 'The most common video format; it plays on every device and site.'],
  'AV1': ['أحدث صيغة فيديو: أصغر حجم بنفس الجودة، بس تحتاج كرت شاشة حديث.', 'The newest video format: the smallest files for the same quality, but it needs a recent graphics card.'],
  'PowerShell': ['نافذة أوامر ويندوز. البرنامج يستخدمها لبعض الإعدادات.', 'Windows’ command window. The program uses it for some settings.'],
  'BattlEye': ['حماية ضد الغش في ألعاب مثل تركوف. البرنامج ما يدخل في اللعبة، فهو آمن معاها.', 'Anti-cheat in games like Tarkov. The program never goes into the game, so it’s safe with it.'],
  'Ping': ['البنج: الوقت اللي تاخذه الإشارة توصل السيرفر وترجع. كل ما قل أحسن.', 'The time a signal takes to reach the server and come back. Lower is better.'],
  'Jitter': ['التذبذب: كم يتغير البنج. إذا عالي تحس بلاق حتى لو البنج زين.', 'How much your ping jumps around. High jitter feels laggy even with a good ping.'],
  'البنج': ['الوقت اللي تاخذه الإشارة توصل السيرفر وترجع. كل ما قل أحسن.', 'The time a signal takes to reach the server and come back. Lower is better.'],
  'التذبذب': ['كم يتغير البنج. إذا عالي تحس بلاق حتى لو البنج زين.', 'How much your ping jumps around. High jitter feels laggy even with a good ping.'],
  'فقدان الحزم': ['إشارات تضيع بالطريق. أي فقدان يسبب لاق وتقطيع.', 'Signals lost on the way. Any loss causes lag and stutter.'],
  'الفريمات': ['كم صورة تطلع بالثانية. كل ما زادت، اللعب أنعم.', 'How many pictures are shown each second. Higher is smoother.'],
};
const termRe = new RegExp('(?<![A-Za-z0-9.])(' + Object.keys(TERMS).filter((k) => /^[A-Za-z]/.test(k)).map((k) => k.replace('.', '\\.')).join('|') + ')(?![A-Za-z0-9])' +
  '|(' + Object.keys(TERMS).filter((k) => !/^[A-Za-z]/.test(k)).join('|') + ')(?![\\u0600-\\u06FF])');
function glossify(root) {
  if (!root) return;
  const done = new Set([...root.querySelectorAll('.term')].map((t) => t.dataset.t));
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
    acceptNode: (n) => (!n.nodeValue.trim() || n.parentElement.closest('script, style, button, input, textarea, select, option, .term, .log, .nav, .find-list, .toast, [translate=no], svg, code')) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT,
  });
  const nodes = [];
  while (walk.nextNode()) nodes.push(walk.currentNode);
  for (const n of nodes) {
    const m = termRe.exec(n.nodeValue);
    if (!m) continue;
    const word = m[1] || m[2];
    if (done.has(word)) continue; // one explained word per page is enough
    done.add(word);
    const after = n.splitText(m.index);
    after.splitText(word.length);
    const span = document.createElement('span');
    span.className = 'term'; span.dataset.t = word; span.tabIndex = 0; span.textContent = word;
    after.replaceWith(span);
  }
}
function tipInit() {
  const tip = document.createElement('div');
  tip.className = 'tip'; tip.hidden = true; tip.setAttribute('role', 'tooltip');
  document.body.appendChild(tip);
  const show = (el) => {
    const t = TERMS[el.dataset.t];
    if (!t) return;
    tip.textContent = EN ? t[1] : t[0];
    tip.hidden = false;
    const r = el.getBoundingClientRect(), w = tip.offsetWidth, h = tip.offsetHeight;
    tip.style.left = Math.max(8, Math.min(innerWidth - w - 8, r.left + r.width / 2 - w / 2)) + 'px';
    tip.style.top = (r.top - h - 8 > 8 ? r.top - h - 8 : r.bottom + 8) + 'px';
  };
  const hide = () => { tip.hidden = true; };
  document.addEventListener('mouseover', (e) => { const t = e.target.closest && e.target.closest('.term'); if (t) show(t); });
  document.addEventListener('mouseout', (e) => { if (e.target.closest && e.target.closest('.term')) hide(); });
  document.addEventListener('focusin', (e) => { if (e.target.classList && e.target.classList.contains('term')) show(e.target); });
  document.addEventListener('focusout', hide);
  $('main').addEventListener('scroll', hide, { passive: true });
  // pages fill in as data comes: explain the words there too (a moment later, all at once)
  let timer;
  new MutationObserver(() => {
    clearTimeout(timer);
    timer = setTimeout(() => glossify(document.querySelector('section.page.on')), 400);
  }).observe($('main'), { childList: true, subtree: true });
}

/* ------------------------------------------------------------ ease: menu groups, simple mode, search, notifications */
// Arabic and English text made comparable: no diacritics, one form of alef, taa marbuta and yaa
const normText = (s) => String(s || '').toLowerCase().replace(/[ً-ْـ]/g, '').replace(/[أإآ]/g, 'ا').replace(/ة/g, 'ه').replace(/ى/g, 'ي').replace(/\s+/g, ' ').trim();

// the sidebar has the sections; the pages of the open section are tabs over the page
const secOf = (page) => { const b = document.querySelector(`#subTabs button[data-page="${page}"]`); return b ? b.closest('.nav-items').dataset.g : ''; };
function navApply() {
  const g = secOf(S.page); let n = 0;
  document.querySelectorAll('#nav [data-sec]').forEach((b) => b.classList.toggle('on', b.dataset.sec === g));
  document.querySelectorAll('#subTabs .nav-items').forEach((x) => { x.hidden = x.dataset.g !== g; if (!x.hidden) n = [...x.children].filter((b) => !(isSimple() && b.hasAttribute('data-adv'))).length; });
  $('subTabs').hidden = n < 2;
}
function navReveal(page) { const g = secOf(page); if (g) (S.secPage = S.secPage || {})[g] = page; navApply(); }
// a section opens on the page that was last open in it
function secGo(g) {
  const list = [...document.querySelectorAll(`#subTabs [data-g="${g}"] button`)].filter((b) => !(isSimple() && b.hasAttribute('data-adv'))), last = (S.secPage || {})[g];
  go((list.find((b) => b.dataset.page === last) || list[0]).dataset.page);
}
function homeStudio() {
  call('gbLibList').then((d) => {
    const c = ((d || {}).clips || []).find((x) => !x.edited && !x.shot);
    if (c) libStudio(c.file, ''); else { go('library'); toast(T('ما عندك مقاطع للحين. صوّر مقطع وافتحه بالاستوديو.', 'No clips yet. Record one and open it in the studio.')); }
  }).catch(() => {});
}
function themeDraw() { if ($('themeBox')) themePicker($('themeBox'), (v) => call('gbSetSetting', 'theme', v).then((x) => { if (x) S.settings = x; }).catch(() => {})); }

const isSimple = () => S.settings.ui_mode !== 'advanced';
function modeApply() {
  document.body.classList.toggle('simple', isSimple());
  segSet('modeSeg', isSimple() ? 'simple' : 'advanced');
  const cur = document.querySelector(`.nav button[data-page="${S.page}"]`);
  if (isSimple() && cur && cur.hasAttribute('data-adv')) go('home'); else navApply();
}
function modeSet(v) {
  if ((v === 'advanced') === !isSimple()) return;
  S.settings.ui_mode = v; modeApply();
  call('gbSetSetting', 'ui_mode', v).then((s) => { if (s) S.settings = s; }).catch(() => {});
  toast(v === 'advanced' ? T('الوضع المتقدم: تطلع كل الصفحات والخيارات.', 'Advanced: every page and option shows.')
    : T('الوضع البسيط: تطلع الصفحات والخيارات الأساسية بس.', 'Simple: only the main pages and options show.'));
}

/* search: pages, headings, settings and the help texts */
function findIndex() {
  const out = [], seen = new Set();
  const add = (text, page, el, kind) => {
    text = String(text || '').replace(/\s+/g, ' ').trim();
    if (!text || text.length < 2 || text.length > 140) return;
    const k = page + '|' + text;
    if (seen.has(k)) return;
    seen.add(k); out.push({ text, page, el, kind, n: normText(text) });
  };
  document.querySelectorAll('.nav button[data-page]').forEach((b) => {
    if (isSimple() && b.hasAttribute('data-adv')) return;
    add(b.textContent, b.dataset.page, null, 'page');
  });
  document.querySelectorAll('section.page').forEach((sec) => {
    const page = sec.id.replace('page-', '');
    const nb = document.querySelector(`.nav button[data-page="${page}"]`);
    if (isSimple() && nb && nb.hasAttribute('data-adv')) return;
    sec.querySelectorAll('h2, h3, label, .o-title, .btn').forEach((el) => {
      if (isSimple() && el.closest('[data-adv]')) return;
      if (el.closest('.modal, .find-list')) return;
      add(el.textContent, page, el, el.tagName === 'BUTTON' ? 'button' : 'item');
    });
    const h = HELP[page];
    if (h) add(h.what(), page, null, 'help');
  });
  return out;
}
function findRun() {
  const box = $('findBox'), list = $('findList'), q = normText(box.value);
  if (!q) { list.hidden = true; list.innerHTML = ''; return; }
  const words = q.split(' ');
  const rank = { page: 0, item: 1, button: 2, help: 3 };
  const hits = findIndex().filter((e) => words.every((w) => e.n.includes(w)))
    .sort((a, b) => (rank[a.kind] - rank[b.kind]) || (a.n.indexOf(words[0]) - b.n.indexOf(words[0])) || a.text.length - b.text.length).slice(0, 12);
  S.findHits = hits;
  const pageName = (p) => { const b = document.querySelector(`.nav button[data-page="${p}"]`); return b ? b.textContent.trim() : p; };
  list.innerHTML = hits.length ? hits.map((h, i) => `<button type="button" data-i="${i}" class="${i === 0 ? 'on' : ''}">${esc(h.kind === 'help' ? T('شرح صفحة ', 'About the page ') + pageName(h.page) : h.text)}<small>${esc(h.kind === 'page' ? T('صفحة', 'Page') : pageName(h.page))}</small></button>`).join('')
    : `<div class="find-none">${T('ما لقينا شي بهالكلمة.', 'Nothing found for that.')}</div>`;
  list.hidden = false;
}
function findGo(i) {
  const h = (S.findHits || [])[i];
  if (!h) return;
  $('findBox').value = ''; $('findList').hidden = true;
  go(h.page);
  if (h.kind === 'help') { helpOpen(h.page); return; }
  const el = h.el && (h.el.closest('.card, .set-row, .row, label') || h.el);
  if (el && h.kind !== 'page') {
    setTimeout(() => {
      el.scrollIntoView({ block: 'center' });
      el.classList.add('found');
      setTimeout(() => el.classList.remove('found'), 1800);
    }, 60);
  }
}
function findInit() {
  const box = $('findBox'), list = $('findList');
  let timer;
  box.addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(findRun, 120); });
  box.addEventListener('keydown', (e) => {
    const items = [...list.querySelectorAll('button')], cur = items.findIndex((b) => b.classList.contains('on'));
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      if (!items.length) return;
      const n = (cur + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
      items.forEach((b, i) => b.classList.toggle('on', i === n));
      items[n].scrollIntoView({ block: 'nearest' });
    } else if (e.key === 'Enter') { e.preventDefault(); findGo(cur < 0 ? 0 : cur); }
    else if (e.key === 'Escape') { box.value = ''; list.hidden = true; box.blur(); }
  });
  list.addEventListener('click', (e) => { const b = e.target.closest('button[data-i]'); if (b) findGo(+b.dataset.i); });
  box.addEventListener('blur', () => setTimeout(() => { if (document.activeElement !== box) list.hidden = true; }, 200));
  box.addEventListener('focus', () => { if (box.value) findRun(); });
  // Ctrl+F searches the program
  window.addEventListener('keydown', (e) => { if (e.ctrlKey && keyOf(e) === 'f') { e.preventDefault(); box.focus(); box.select(); } });
}

/* notifications centre: every message the program showed this session */
S.notes = { list: [], seen: 0 };
function notesLoad() { call('gbNotes').then((d) => { if (d) { S.notes = { list: d.list || [], seen: d.seen || 0 }; bellRender(); } }).catch(() => {}); }
function noteAdd(text, kind) {
  const now = Date.now(), last = S.notes.list[S.notes.list.length - 1];
  if (last && last.text === text && now - last.at < 5000) last.at = now;
  else S.notes.list.push({ at: now, text, kind });
  if (S.notes.list.length > 60) S.notes.list.shift();
  call('gbNoteAdd', text, kind || '').catch(() => {});
  bellRender();
}
function bellRender() {
  const unread = S.notes.list.filter((n) => n.at > S.notes.seen).length;
  $('bellN').hidden = !unread;
  $('bellN').textContent = unread > 9 ? '9+' : String(unread);
}
function fmtAgo(ms) {
  const m = Math.round((Date.now() - ms) / 60000);
  if (m < 1) return T('الحين', 'just now');
  if (m < 60) return T(`قبل ${L(m)} دقيقة`, `${m} min ago`);
  const d = new Date(ms), p = (n) => String(n).padStart(2, '0');
  return L(`${p(d.getHours())}:${p(d.getMinutes())}`);
}
function bellOpen() {
  const items = [...S.notes.list].reverse();
  const html = items.length ? `<div class="notes">${items.map((n) => `<div class="note-row ${esc(n.kind || '')}${n.at > S.notes.seen ? ' new' : ''}"><span>${esc(n.text)}</span><small>${fmtAgo(n.at)}</small></div>`).join('')}</div>`
    : `<div class="foot">${T('ما فيه تنبيهات للحين. كل رسالة يطلعها البرنامج تنحفظ هني لين تسكّره.', 'No notifications yet. Every message the program shows is kept here until you close it.')}</div>`;
  S.notes.seen = Date.now(); bellRender();
  call('gbNotesSeen').catch(() => {});
  modal(T('التنبيهات', 'Notifications'), html, T('تمام', 'OK'), false, !items.length, T('امسح الكل', 'Clear all')).then((ok) => {
    if (ok || !items.length) return;
    S.notes.list = []; bellRender(); call('gbNotesClear').catch(() => {});
  });
}

/* home: tips for this PC, each with a button that does it */
const TIPS = [
  { id: 'games', show: () => !(S.settings.games || []).length,
    text: () => T('ما ضفت ولا لعبة. لو ضفت ألعابك، البرنامج يعرف متى تلعب بالضبط.', "You haven't added any games. Add yours so the program knows exactly when you play."),
    btn: () => T('ضيف ألعابك', 'Add your games'), run: () => go('games') },
  { id: 'auto', show: () => !S.settings.auto_boost,
    text: () => T('وضع اللعب ما يشتغل بروحه لما تفتح لعبة.', "Game mode doesn't turn on by itself when a game opens."),
    btn: () => T('شغّله تلقائي', 'Turn it on automatically'), run: () => setSetting('auto_boost', true).then(tipsRender) },
  { id: 'pause', show: () => !(S.settings.suspend_list || []).length,
    text: () => T('ما اخترت ولا برنامج يوقف وقت اللعب، فكل البرامج تاخذ من جهازك وأنت تلعب.', 'No programs are set to pause while you play, so they all keep using your PC.'),
    btn: () => T('اختار البرامج', 'Choose programs'), run: () => go('procs') },
  { id: 'startup', show: () => $('startupToggle') && !$('startupToggle').checked,
    text: () => T('البرنامج ما يشتغل مع ويندوز، فما يسرّع لعبتك إلا إذا فتحته بنفسك.', "The program doesn't start with Windows, so it only helps when you open it yourself."),
    btn: () => T('شغّله مع ويندوز', 'Start with Windows'), run: () => { const t = $('startupToggle'); t.checked = true; t.disabled = true; call('gbStartup', true); setTimeout(tipsRender, 1500); } },
  { id: 'ram', show: () => S.reading && S.reading.ram_percent >= 80 && !(S.state && S.state.active),
    text: () => T(`الرام مستخدمة ${L(Math.round(S.reading.ram_percent) + '%')}، وهذا واجد قبل اللعب.`, `RAM is ${Math.round(S.reading.ram_percent)}% used, which is a lot before playing.`),
    btn: () => T('فضّي الرام', 'Free up RAM'), run: () => freeRam() },
  { id: 'hot', show: () => S.reading && S.reading.cpu_temp >= (S.settings.temp_hot_cpu || 90) && (S.reading.cpu_load ?? 100) < 30,
    text: () => T(`حرارة المعالج ${L(Math.round(S.reading.cpu_temp) + '°C')} وهو مرتاح. يمكن يحتاج تنظيف غبار أو شيّك على المروحة.`, `The processor is at ${Math.round(S.reading.cpu_temp)}°C while idle. It may need dusting, or check the fan.`),
    btn: () => T('شوف الحرارة', 'See temperatures'), run: () => go('temps') },
  { id: 'maint', show: () => S.settings.maint && !S.settings.maint.on,
    text: () => T('الصيانة التلقائية مطفية. تنظّف جهازك وتفحصه بروحها بالموعد اللي تختاره.', 'Automatic maintenance is off. It cleans and checks your PC by itself at the time you choose.'),
    btn: () => T('شغّلها', 'Turn it on'), run: () => go('maint') },
];
function tipsRender() {
  const off = new Set(S.settings.tips_off || []);
  const list = TIPS.filter((t) => !off.has(t.id) && t.show());
  const key = list.map((t) => t.id + ':' + t.text()).join('|');
  if (key === S.tipsKey) return; // nothing changed: leave the buttons alone
  S.tipsKey = key;
  $('tipsList').innerHTML = list.length ? list.map((t) => `<div class="tip-row" data-id="${t.id}"><span>${esc(t.text())}</span>` +
    `<button class="btn small primary" data-do="${t.id}">${esc(t.btn())}</button>` +
    `<button class="btn ghost small tip-x" data-off="${t.id}" title="${T('لا تقترحها مرة ثانية', "Don't suggest this again")}" aria-label="${T('لا تقترحها مرة ثانية', "Don't suggest this again")}"><svg><use href="#i-x"/></svg></button></div>`).join('')
    : `<div class="tips-ok">${T('جهازك جاهز، ما عندنا اقتراحات الحين.', 'Your PC is ready. No tips right now.')}</div>`;
}
function tipsInit() {
  $('tipsList').addEventListener('click', (e) => {
    const d = e.target.closest('[data-do]'), x = e.target.closest('[data-off]');
    if (d) { const t = TIPS.find((t) => t.id === d.dataset.do); if (t) t.run(); }
    if (x) {
      const list = [...new Set([...(S.settings.tips_off || []), x.dataset.off])];
      S.settings.tips_off = list; tipsRender();
      call('gbSetSetting', 'tips_off', list).then((s) => { if (s) { S.settings = s; tipsRender(); } }).catch(() => {});
    }
  });
  tipsRender();
  setInterval(() => { if (S.page === 'home' && !document.hidden) tipsRender(); }, 3000);
}

/* game library: every game on the PC, from every store, started from one place */
S.lch = { list: null, sort: 'recent', from: 'all', q: '', hidden: false, menu: '', dirs: null };
const LCH_STORES = ['Steam', 'Epic', 'Xbox', 'Battle.net', 'GOG', 'Ubisoft'];
const lchFrom = (g) => (g.from === 'mine' || g.from === 'folder' ? g.from : LCH_STORES.includes(g.from) ? g.from : 'other');
const lchFromName = (k) => (k === 'mine' ? T('أضفتها بنفسك', 'Added by you') : k === 'folder' ? T('مجلداتي', 'My folders') : k === 'other' ? T('غيرها', 'Other') : k);
// "My game folders": folders the user keeps games in
function renderLchDirs() {
  const d = S.lch.dirs, box = $('lchDirs');
  if (!d) { box.innerHTML = ''; return; }
  box.innerHTML = d.length
    ? `<span>${T('مجلدات ألعابي:', 'My game folders:')}</span>` + d.map((p) => `<span class="lch-dir" title="${esc(p)}"><svg><use href="#i-folder"/></svg><bdi dir="ltr">${esc(p)}</bdi><button data-dirdel="${esc(p)}" aria-label="${esc(T('شيل المجلد ', 'Remove the folder ') + p)}" title="${T('شيل المجلد', 'Remove the folder')}"><svg><use href="#i-x"/></svg></button></span>`).join('')
    : `<span class="lch-dirs-tip">${T('في ألعاب ما طلعت؟ اضغط «أضف مجلد ألعاب» واختار المجلد اللي تحط فيه ألعابك، وكل لعبة داخله تطلع هنا.', 'Some games missing? Press “Add a game folder” and pick the folder you keep your games in. Every game inside it will show up here.')}</span>`;
}
// a time in words: "ساعة و15 دقيقة", "416 ساعة" (from ten hours on, whole hours)
function timeWords(sec) {
  let m = Math.max(1, Math.round(sec / 60)), h = Math.floor(m / 60); m -= h * 60;
  if (h >= 10) m = 0;
  if (EN) return [h ? `${h} h` : '', m ? `${m} min` : ''].filter(Boolean).join(' ');
  const n = (v, one, two, few, many) => (v === 1 ? one : v === 2 ? two : (v % 100 >= 3 && v % 100 <= 10) ? `${v} ${few}` : `${v} ${many}`);
  const H = h ? n(h, 'ساعة', 'ساعتين', 'ساعات', 'ساعة') : '', M = m ? n(m, 'دقيقة', 'دقيقتين', 'دقايق', 'دقيقة') : '';
  return H && M ? `${H} و${M}` : H || M;
}
// today's play and the whole of it; a game not played today says when it was
function lchPlayed(g) {
  if (!g.total && !g.last) return T('ما لعبتها للحين', 'Not played yet');
  const all = g.total ? T(`المجموع: ${timeWords(g.total)}`, `Total: ${timeWords(g.total)}`) : '';
  const day = g.today >= 60 ? T(`اليوم: ${timeWords(g.today)}`, `Today: ${timeWords(g.today)}`) : g.last ? T(`آخر مرة: ${lchAgo(g.last)}`, `Last played: ${lchAgo(g.last)}`) : '';
  return [day, all].filter(Boolean).join(' · ');
}
async function lchName(id) {
  const g = (S.lch.list || []).find((x) => x.id === id); if (!g) return;
  const ok = await modal(T('اسم اللعبة بمواقع التقييم', 'The game’s name on rating sites'), `<p>${T('إذا فتح لك الموقع لعبة ثانية، اكتب الاسم الصحيح بالإنجليزي مثل ما هو بالموقع. خلّه فاضي عشان يرجع للاسم الأصلي.', 'If a site opens another game, type the right name as the site has it. Leave it empty to go back to the original name.')}</p>
    <label class="lch-hours"><input type="text" id="lchNameIn" class="wide" maxlength="120" dir="ltr" value="${esc(g.site_name || g.name)}" aria-label="${T('اسم اللعبة', 'The game’s name')}"></label>`, T('احفظ', 'Save'));
  const v = $('lchNameIn') ? $('lchNameIn').value.trim() : null;
  if (!ok || v == null) return;
  call('gbLibName', id, v).then((l) => { if (Array.isArray(l)) { S.lch.list = l; renderLauncher(); toast(T('انحفظ الاسم.', 'The name was saved.'), 'ok'); } }).catch(() => {});
}
async function lchHours(id) {
  const g = (S.lch.list || []).find((x) => x.id === id); if (!g) return;
  const ok = await modal(T('ساعات اللعبة', 'The game’s hours'), `<p>${T(`كم ساعة لعبت «${esc(g.name)}» لين الحين؟ البرنامج يكمل عليها بروحه.`, `How many hours have you played “${esc(g.name)}” so far? The program goes on counting from there.`)}</p>
    <label class="lch-hours"><input type="number" id="lchHoursIn" min="0" max="100000" step="0.5" value="${Math.round(g.total / 360) / 10}" dir="ltr"> ${T('ساعة', 'hours')}</label>`, T('احفظ', 'Save'));
  const v = parseFloat(($('lchHoursIn') || {}).value);
  if (!ok || !(v >= 0)) return;
  call('gbLibHours', id, Math.min(v, 100000)).then((l) => { if (Array.isArray(l)) { S.lch.list = l; renderLauncher(); toast(T('انحفظت الساعات.', 'The hours were saved.'), 'ok'); } }).catch(() => {});
}
function lchAgo(t) {
  if (!t) return '';
  const d = Math.floor((new Date().setHours(0, 0, 0, 0) - new Date(t * 1000).setHours(0, 0, 0, 0)) / 864e5);
  if (d <= 0) return T('اليوم', 'today');
  if (d === 1) return T('أمس', 'yesterday');
  if (d < 30) return T(`قبل ${d} يوم`, `${d} days ago`);
  return new Date(t * 1000).toLocaleDateString(EN ? 'en-GB' : 'ar-KW-u-nu-latn', { day: 'numeric', month: 'short' });
}
function lchArt(g, big) {
  if (g.cover) return `<img class="cover" src="${esc(g.cover)}" alt="" loading="lazy" onerror="this.remove()">`;
  const bg = g.hero || g.logo || g.icon || '';
  const pic = g.logo ? `<img class="logo" src="${esc(g.logo)}" alt="" loading="lazy" onerror="this.remove()">` : g.icon ? `<img src="${esc(g.icon)}" alt="" loading="lazy" onerror="this.remove()">` : '';
  return `${bg ? `<div class="tile-bg" style="background-image:url('${esc(bg)}')"></div>` : ''}<div class="tile">${pic}${big ? '' : `<span>${esc(g.name)}</span>`}</div>`;
}
function loadLauncher() {
  call('gbLibGames').then((l) => { if (Array.isArray(l)) { S.lch.list = l; renderLauncher(); } }).catch(() => {});
  call('gbLibFolders').then((d) => { S.lch.dirs = Array.isArray(d) ? d : []; renderLchDirs(); }).catch(() => {});
}
// the websites about a game: their short name, and what is there
function lchSites(g) {
  return [
    g.steam ? ['steam', 'Steam', T('تقييم اللاعبين', 'Players’ rating'), T('يفتح صفحة اللعبة بستيم: كم واحد مدحها وكم واحد ذمها', 'Opens the game on Steam: how many liked it and how many didn’t')] : null,
    ['metacritic', 'Metacritic', T('تقييم النقاد', 'Critics’ rating'), T('يفتح صفحتها بموقع يجمع تقييم المواقع والمجلات من 100', 'Opens its page on a site that gathers reviewers’ scores out of 100')],
    ['hltb', 'HowLongToBeat', T('كم تاخذ لين تختمها', 'How long to finish'), T('يدوّر عليها بموقع يقول كم ساعة القصة، وكم ساعة مع المهام الجانبية', 'Looks it up on a site that says how many hours the story takes, and with the side quests')],
  ].filter(Boolean);
}
// the banner: the game chosen in the list, or the one played last
function lchHero() {
  const all = S.lch.list || [], hero = $('lchHero'), pick = all.find((g) => g.id === S.lch.pick);
  const g = pick || (S.lch.q.trim() ? null : all.filter((x) => !x.hidden && x.last).sort((a, b) => b.last - a.last)[0]);
  hero.hidden = !g;
  if (!g) return;
  hero.style.backgroundImage = g.hero || g.cover ? `url('${(g.hero || g.cover).replace(/'/g, '%27')}')` : '';
  hero.innerHTML = `<div class="in"><div class="lch-last"><small>${pick ? T('اللعبة اللي اخترتها', 'The game you picked') : T('آخر لعبة لعبتها', 'Last played')}</small><h2>${esc(g.name)}</h2><p${g.time_by ? ` title="${esc(T(`المجموع من ${g.time_by}، واليوم يحسبه البرنامج.`, `The total is from ${g.time_by}; today is counted by the program.`))}"` : ''}>${esc(lchPlayed(g))}</p></div>
    <div class="lch-sites">${lchSites(g).map(([k, n, d, t]) => `<button data-site="${k}" data-gid="${esc(g.id)}" title="${esc(t)}"><b translate="no">${n}</b><small>${esc(d)}</small></button>`).join('')}</div>
    <button class="btn primary" data-play="${esc(g.id)}"><svg><use href="#i-play"/></svg>${g.last ? T('كمّل اللعب', 'Keep playing') : T('العب', 'Play')}</button></div>`;
}
// a press on a game shows it in the banner; a second press goes back to the last one played
function lchPick(id) {
  S.lch.pick = S.lch.pick === id ? '' : id;
  document.querySelectorAll('#lchGrid .lch-card').forEach((c) => { const on = c.dataset.id === S.lch.pick; c.classList.toggle('on', on); c.setAttribute('aria-current', on); });
  lchHero();
  const h = $('lchHero');
  if (S.lch.pick && !h.hidden && h.getBoundingClientRect().top < 60) h.scrollIntoView({ block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
}
function renderLauncher() {
  const all = S.lch.list;
  const grid = $('lchGrid');
  if (!all) { grid.innerHTML = `<div class="lch-empty">${T('ندوّر على ألعابك...', 'Looking for your games...')}</div>`; return; }
  const shown = all.filter((g) => !g.hidden);
  // the store buttons, with how many games each has
  const count = {};
  shown.forEach((g) => { const k = lchFrom(g); count[k] = (count[k] || 0) + 1; });
  const keys = [...LCH_STORES, 'folder', 'other', 'mine'].filter((k) => count[k]);
  if (S.lch.from !== 'all' && !count[S.lch.from]) S.lch.from = 'all';
  $('lchFrom').innerHTML = keys.length > 1 ? [['all', T('الكل', 'All'), shown.length], ...keys.map((k) => [k, lchFromName(k), count[k]])]
    .map(([k, n, c]) => `<button data-from="${k}" class="${S.lch.from === k ? 'on' : ''}" aria-pressed="${S.lch.from === k}">${esc(n)}<b>${c}</b></button>`).join('') : '';
  const q = S.lch.q.trim().toLowerCase();
  let list = all.filter((g) => (S.lch.hidden || !g.hidden) && (S.lch.from === 'all' || lchFrom(g) === S.lch.from) && (!q || g.name.toLowerCase().includes(q)));
  const byName = (a, b) => a.name.localeCompare(b.name);
  list.sort(S.lch.sort === 'name' ? byName : S.lch.sort === 'most' ? (a, b) => b.total - a.total || byName(a, b) : (a, b) => b.last - a.last || byName(a, b));
  lchHero();
  const nHidden = all.filter((g) => g.hidden).length;
  $('lchHiddenRow').hidden = !nHidden; $('lchHiddenN').textContent = nHidden;
  if (!list.length) {
    grid.innerHTML = `<div class="lch-empty">${all.length ? T('ما فيه لعبة بهالاسم.', 'No game by that name.') : T('ما لقينا ألعاب بجهازك. اضغط «أضف مجلد ألعاب» أو «أضف لعبة».', "We didn't find games on your PC. Press “Add a game folder” or “Add a game”.")}</div>`;
    return;
  }
  grid.innerHTML = list.map((g) => `<article class="lch-card${g.hidden ? ' hidden-game' : ''}${S.lch.pick === g.id ? ' on' : ''}" data-id="${esc(g.id)}" tabindex="0" aria-current="${S.lch.pick === g.id}" aria-label="${esc(g.name)}">
    <div class="lch-art">${lchArt(g)}<button class="lch-play" data-play="${esc(g.id)}" aria-label="${esc(T('العب ', 'Play ') + g.name)}"><svg><use href="#i-play"/></svg>${T('العب', 'Play')}</button></div>
    <button class="lch-more" data-more="${esc(g.id)}" aria-label="${esc(T('خيارات ', 'Options for ') + g.name)}" aria-expanded="${S.lch.menu === g.id}">⋯</button>
    ${S.lch.menu === g.id ? `<div class="lch-menu" role="menu">
      ${lchSites(g).map(([k, n, d, t]) => `<button role="menuitem" class="site" data-site="${k}" data-gid="${esc(g.id)}" title="${esc(t)}"><b translate="no">${n}</b><small>${esc(d)}</small></button>`).join('')}<hr>
      <button role="menuitem" data-folder="${esc(g.id)}">${T('افتح مكان اللعبة', 'Show the game’s folder')}</button>
      <button role="menuitem" data-hide="${esc(g.id)}" data-on="${g.hidden ? 0 : 1}">${g.hidden ? T('رجّعها للمكتبة', 'Show it again') : T('اخفها من المكتبة', 'Hide it from the library')}</button>
      <button role="menuitem" data-name="${esc(g.id)}">${T('صحّح اسم اللعبة', 'Correct the game’s name')}</button>
      ${g.time_by || !g.exe ? '' : `<button role="menuitem" data-hours="${esc(g.id)}">${T('عدّل الساعات', 'Set the hours')}</button>`}
      ${g.mine ? `<button role="menuitem" data-remove="${esc(g.id)}">${T('شيلها من المكتبة', 'Remove it from the library')}</button>` : ''}
    </div>` : ''}
    <div class="lch-meta"><b title="${esc(g.name)}">${esc(g.name)}</b><small><bdi>${esc(lchFrom(g) === 'other' ? (g.from || lchFromName('other')) : lchFromName(lchFrom(g)))}</bdi> · ${esc(g.total ? timeWords(g.total) : lchPlayed(g))}</small></div>
  </article>`).join('');
  lchMenuFit();
}
// an open menu stays whole on the screen, wherever its game is
function lchMenuFit() {
  const m = document.querySelector('.lch-menu'); if (!m) return;
  m.style.transform = '';
  let box = { left: 0, right: innerWidth, top: 0, bottom: innerHeight };
  for (let p = m.parentElement; p; p = p.parentElement) if (/(auto|scroll|hidden|clip)/.test(getComputedStyle(p).overflow + getComputedStyle(p).overflowX)) { const b = p.getBoundingClientRect(); box = { left: Math.max(box.left, b.left), right: Math.min(box.right, b.left + p.clientLeft + p.clientWidth), top: Math.max(box.top, b.top), bottom: Math.min(box.bottom, b.bottom) }; }
  const tabs = $('subTabs').getBoundingClientRect(); // the tabs stay on top while the page moves
  if (tabs.height) box.top = Math.max(box.top, tabs.bottom);
  const r = m.getBoundingClientRect(), pad = 8;
  let x = 0, y = 0;
  if (r.right > box.right - pad) x = box.right - pad - r.right;
  if (r.left + x < box.left + pad) x = box.left + pad - r.left;
  if (r.top < box.top + pad) y = box.top + pad - r.top;
  else if (r.bottom > box.bottom - pad) y = Math.max(box.bottom - pad - r.bottom, box.top + pad - r.top);
  if (x || y) m.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
}
addEventListener('resize', () => lchMenuFit());
function lchPlay(id, btn) {
  const g = (S.lch.list || []).find((x) => x.id === id);
  if (btn) { btn.disabled = true; setTimeout(() => { btn.disabled = false; }, 4000); }
  call('gbLibPlay', id).then((ok) => {
    if (ok) toast(T(`تشتغل الحين: ${g ? g.name : ''}`, `Starting: ${g ? g.name : ''}`), 'ok');
    else toast(T('ما قدرنا نشغّلها. جرّب تشغّلها من متجرها.', "It couldn't be started. Try starting it from its store."), 'err');
  }).catch(() => {});
}
function launcherInit() {
  const page = $('page-launcher');
  $('lchSearch').addEventListener('input', (e) => { S.lch.q = e.target.value; renderLauncher(); });
  $('lchSort').addEventListener('click', (e) => {
    const b = e.target.closest('button[data-v]'); if (!b) return;
    S.lch.sort = b.dataset.v;
    $('lchSort').querySelectorAll('button').forEach((x) => x.classList.toggle('on', x === b));
    renderLauncher();
  });
  $('lchShowHidden').addEventListener('change', (e) => { S.lch.hidden = e.target.checked; renderLauncher(); });
  $('lchAdd').addEventListener('click', () => call('gbLibAdd').then((l) => {
    if (Array.isArray(l)) { S.lch.list = l; renderLauncher(); toast(T('انضافت اللعبة للمكتبة، ووضع اللعب بيشتغل معاها.', 'The game was added, and game mode will come on with it.'), 'ok'); }
  }).catch(() => {}));
  $('lchRescan').addEventListener('click', () => { call('gbLibRescan').catch(() => {}); toast(T('ندوّر على ألعابك...', 'Looking for your games...')); });
  $('lchDirAdd').addEventListener('click', () => call('gbLibFolderAdd').then((d) => {
    if (Array.isArray(d)) { S.lch.dirs = d; renderLchDirs(); toast(T('انضاف المجلد. ندوّر على الألعاب اللي فيه...', 'Folder added. Looking for the games in it...'), 'ok'); }
  }).catch(() => {}));
  // right click on a game: the same menu as its three dots
  page.addEventListener('contextmenu', (e) => {
    const c = e.target.closest('.lch-card[data-id]'); if (!c) return;
    e.preventDefault(); S.lch.menu = c.dataset.id; renderLauncher();
    const m = page.querySelector('.lch-menu button'); if (m) m.focus();
  });
  page.addEventListener('click', (e) => {
    let b;
    if ((b = e.target.closest('[data-from]'))) { S.lch.from = b.dataset.from; renderLauncher(); return; }
    if ((b = e.target.closest('[data-dirdel]'))) {
      call('gbLibFolderRemove', b.dataset.dirdel).then((d) => { if (Array.isArray(d)) { S.lch.dirs = d; renderLchDirs(); } }).catch(() => {});
      return;
    }
    if ((b = e.target.closest('[data-site]'))) {
      call('gbLibSite', b.dataset.gid, b.dataset.site).then((ok) => { if (!ok) toast(T('ما لقينا صفحة لهاللعبة.', 'No page for this game.'), 'warn'); }).catch(() => {});
      if (S.lch.menu) { S.lch.menu = ''; renderLauncher(); }
      return;
    }
    if ((b = e.target.closest('[data-play]'))) { lchPlay(b.dataset.play, b); return; }
    if ((b = e.target.closest('[data-more]'))) { S.lch.menu = S.lch.menu === b.dataset.more ? '' : b.dataset.more; renderLauncher(); const m = page.querySelector('.lch-menu button'); if (m) m.focus(); return; }
    const done = (l) => { S.lch.menu = ''; if (Array.isArray(l)) S.lch.list = l; renderLauncher(); };
    if ((b = e.target.closest('[data-folder]'))) { call('gbLibFolder', b.dataset.folder).catch(() => {}); done(); return; }
    if ((b = e.target.closest('[data-name]'))) { const id = b.dataset.name; done(); lchName(id); return; }
    if ((b = e.target.closest('[data-hours]'))) { const id = b.dataset.hours; done(); lchHours(id); return; }
    if ((b = e.target.closest('[data-hide]'))) { call('gbLibHide', b.dataset.hide, b.dataset.on === '1').then(done).catch(() => {}); return; }
    if ((b = e.target.closest('[data-remove]'))) { call('gbLibRemove', b.dataset.remove).then(done).catch(() => {}); return; }
    if (S.lch.menu) { if (!e.target.closest('.lch-menu')) { S.lch.menu = ''; renderLauncher(); } return; }
    if ((b = e.target.closest('.lch-card[data-id]'))) lchPick(b.dataset.id);
  });
  page.addEventListener('keydown', (e) => { if ((e.key === 'Enter' || e.key === ' ') && e.target.matches('.lch-card')) { e.preventDefault(); lchPick(e.target.dataset.id); } if (e.key === 'Escape' && S.lch.menu) { S.lch.menu = ''; renderLauncher(); } });
}

/* first-run guide: language, games, apps to pause, recording, start with Windows */
S.guide = { step: 0, found: null, pick: {} };
const GUIDE = [
  { title: () => T('أهلاً فيك بـ Smile Booster', 'Welcome to Smile Booster'),
    body: () => `<p>${T('خلنا نجهّز البرنامج لك بخمس خطوات سريعة. أول شي: شنو لغتك؟', "Let's set the program up for you in five quick steps. First: which language?")}</p>
      <div class="g-langs"><button class="btn ${EN ? '' : 'primary'}" data-lang="ar">العربية</button><button class="btn ${EN ? 'primary' : ''}" data-lang="en">English</button></div>` },
  { title: () => T('ألعابك', 'Your games'),
    enter: () => { if (!S.guide.found) call('gbFindGames').catch(() => {}); },
    body: () => {
      const f = S.guide.found;
      if (!f) return `<p>${T('ندوّر على الألعاب المثبتة بجهازك...', 'Looking for the games installed on your PC...')}</p>`;
      const head = `<p>${T('هذي الألعاب اللي لقيناها. حدد اللي تلعبها، ووضع اللعب يشتغل بروحه معاها.', 'These are the games we found. Tick the ones you play, and game mode turns on by itself with them.')}</p>`;
      if (!f.length) return `<p>${T('ما لقينا ألعاب مثبتة. البرنامج يعرف ألعاب Steam و Epic وغيرها لما تشغّلها، وتقدر تضيف أي لعبة من صفحة الألعاب.', "We didn't find installed games. The program still spots Steam, Epic and other games when you run them, and you can add any game on the Games page.")}</p>`;
      const have = new Set(S.settings.games || []);
      return head + `<div class="g-list">${f.map((g) => `<label class="g-item"><input type="checkbox" data-exe="${esc(g.exe)}" ${S.guide.pick[g.exe] ?? true ? 'checked' : ''} ${have.has(g.exe) ? 'checked disabled' : ''}><span>${esc(g.name)}</span><small>${esc(g.from || '')}</small></label>`).join('')}</div>`;
    },
    leave: () => {
      const have = new Set(S.settings.games || []);
      document.querySelectorAll('#gBody input[data-exe]').forEach((c) => {
        S.guide.pick[c.dataset.exe] = c.checked;
        if (c.checked && !have.has(c.dataset.exe)) call('gbAddGame', c.dataset.exe).then((s) => { if (s) S.settings = s; }).catch(() => {});
      });
    } },
  { title: () => T('البرامج اللي توقف وقت اللعب', 'Apps that pause while you play'),
    enter: () => call('gbProcesses').catch(() => {}),
    body: () => {
      const rows = (S.procs || []).filter((p) => p.running && !p.protected && p.mem_mb >= 40).sort((a, b) => b.mem_mb - a.mem_mb).slice(0, 10);
      const head = `<p>${T('هذي البرامج المفتوحة الحين وتاخذ أكثر من جهازك. حدد اللي تبيها توقف مؤقتاً وقت اللعب، وترجع بروحها بعد. الدسكورد و OBS ما يوقفون أبداً.', "These apps are open now and use the most. Tick the ones to pause while you play; they come back by themselves after. Discord and OBS are never paused.")}</p>`;
      if (!S.procs || !S.procs.length) return head + `<p class="muted">${T('نقرا البرامج...', 'Reading the apps...')}</p>`;
      if (!rows.length) return head + `<p class="muted">${T('ما فيه برامج ثقيلة مفتوحة الحين. تقدر تختار بعدين من «البرامج بالخلفية».', 'No heavy apps are open now. You can choose later under “Background apps”.')}</p>`;
      return head + `<div class="g-list">${rows.map((p) => `<label class="g-item"><input type="checkbox" data-proc="${esc(p.key)}" ${p.selected ? 'checked' : ''}><span>${esc(p.name)}</span><small>${fmtMB(p.mem_mb)}</small></label>`).join('')}</div>`;
    } },
  { title: () => T('التصوير', 'Recording'),
    enter: () => call('gbRecInfo').then((d) => { if (d) { S.guide.rec = d.settings || {}; guideRender(); } }).catch(() => {}),
    body: () => {
      const folder = (S.guide.rec && S.guide.rec.folder) || '';
      return `<p>${T('وين تبي تنحفظ مقاطعك؟', 'Where should your clips be saved?')}</p>
        <div class="g-folder"><span>${folder ? esc(folder) : T('ما اخترت مجلد للحين', 'No folder chosen yet')}</span><button class="btn small" id="gFolder">${T('اختار مجلد', 'Choose folder')}</button></div>
        <p>${T('تبدأ التصوير وتوقفه من داخل اللعبة بـ', 'Start and stop recording from inside the game with')} <span class="kbd">${esc(S.settings.rec_hotkey || 'Ctrl+Alt+R')}</span>. ${T('تقدر تغيّره من صفحة التصوير.', 'You can change it on the Recording page.')}</p>`;
    } },
  { title: () => T('آخر شي', 'One last thing'),
    body: () => `<div class="opt"><div class="o-text"><div class="o-title">${T('شغّل البرنامج مع ويندوز', 'Start the program with Windows')}</div><div class="o-desc">${T('عشان وضع اللعب يشتغل بروحه لما تفتح لعبة، حتى لو ما فتحت البرنامج.', 'So game mode turns on by itself when a game opens, even if you never opened the program.')}</div></div><label class="switch"><input type="checkbox" id="gStartup" ${$('startupToggle').checked ? 'checked' : ''}><span class="knob"></span></label></div>
      <div class="opt"><div class="o-text"><div class="o-title">${T('شكل البرنامج', 'Window layout')}</div><div class="o-desc">${T('البسيط يطلع الأساسيات بس. تقدر تغيّره أي وقت من فوق القائمة.', 'Simple shows only the basics. You can change it any time above the menu.')}</div></div>
      <div class="seg" id="gMode"><button data-v="simple" class="${isSimple() ? 'on' : ''}">${T('بسيط', 'Simple')}</button><button data-v="advanced" class="${isSimple() ? '' : 'on'}">${T('متقدم', 'Advanced')}</button></div></div>` },
];
function guideOpen(step) {
  S.guide.step = Math.max(0, Math.min(GUIDE.length - 1, step || 0));
  $('guide').hidden = false;
  guideEnter();
}
function guideEnter() {
  const g = GUIDE[S.guide.step];
  call('gbGuideSetStep', S.guide.step).catch(() => {});
  if (g.enter) g.enter();
  guideRender();
}
function guideRender() {
  if ($('guide').hidden) return;
  const g = GUIDE[S.guide.step], last = S.guide.step === GUIDE.length - 1;
  $('gDots').innerHTML = GUIDE.map((_, i) => `<i class="${i <= S.guide.step ? 'on' : ''}"></i>`).join('');
  $('gTitle').textContent = g.title();
  $('gBody').innerHTML = g.body();
  $('gNext').textContent = last ? T('يلا نبدأ', "Let's go") : T('التالي', 'Next');
  $('gBack').hidden = S.guide.step === 0;
}
function guideClose() {
  $('guide').hidden = true;
  call('gbGuideSetStep', 0).catch(() => {});
  if (S.settings.setup !== 1) call('gbSetSetting', 'setup', 1).then((s) => { if (s) S.settings = s; }).catch(() => {});
  S.settings.setup = 1;
}
function guideStep(d) {
  const g = GUIDE[S.guide.step];
  if (d > 0 && g.leave) g.leave();
  if (d > 0 && S.guide.step === GUIDE.length - 1) { guideClose(); go('home'); toast(T('البرنامج جاهز ✓', 'All set ✓'), 'ok'); return; }
  S.guide.step += d;
  guideEnter();
}
function guideInit() {
  $('gNext').addEventListener('click', () => guideStep(1));
  $('gBack').addEventListener('click', () => guideStep(-1));
  $('gSkip').addEventListener('click', guideClose);
  $('gBody').addEventListener('click', (e) => {
    const lang = e.target.closest('[data-lang]');
    if (lang) {
      if ((lang.dataset.lang === 'en') === EN) { guideStep(1); return; }
      call('gbGuideSetStep', 1).then(() => switchLang()).catch(() => {}); // the page reloads in the other language, the guide goes on
      return;
    }
    if (e.target.closest('#gFolder')) call('gbRecPickFolder').catch(() => {});
    const m = e.target.closest('#gMode button');
    if (m) { modeSet(m.dataset.v); segSet('gMode', m.dataset.v); }
  });
  $('gBody').addEventListener('change', (e) => {
    const t = e.target;
    if (t.dataset.proc) {
      const p = (S.procs || []).find((x) => x.key === t.dataset.proc);
      if (p) p.selected = t.checked;
      call('gbSetSuspend', t.dataset.proc, t.checked).catch(() => {});
    }
    if (t.id === 'gStartup') { const s = $('startupToggle'); s.checked = t.checked; s.disabled = true; call('gbStartup', t.checked); }
  });
  // a new user gets the guide; a language change in the middle of it carries on where it was
  call('gbGuideStep').then((n) => { if (S.settings.setup !== 1 || n > 0) guideOpen(n || 0); })
    .catch(() => { if (S.settings.setup !== 1) guideOpen(0); });
}

function easeInit() {
  readyInit(); projInit();
  helpButtons(); tipInit(); tipsInit(); guideInit(); launcherInit(); glossify(document.querySelector('section.page.on'));
  document.querySelectorAll('#nav [data-sec]').forEach((b) => b.addEventListener('click', () => secGo(b.dataset.sec)));
  themeDraw();
  document.querySelectorAll('#modeSeg button').forEach((b) => b.addEventListener('click', () => modeSet(b.dataset.v)));
  $('bellBtn').addEventListener('click', bellOpen);
  findInit();
  navApply(); modeApply(); notesLoad();
}

/* ------------------------------------------------------------ start */
// the key pressed, whatever the keyboard's language: with the Arabic keyboard
// the S key gives "س", so shortcuts go by the key itself (e.code)
function keyOf(e) {
  const c = e.code || '';
  if (/^Key[A-Z]$/.test(c)) return c.slice(3).toLowerCase();
  if (/^Digit[0-9]$/.test(c)) return c.slice(5);
  return { BracketLeft: '[', BracketRight: ']', Equal: '=', Minus: '-', NumpadAdd: '+', NumpadSubtract: '-' }[c] || (e.key || '').toLowerCase();
}
function blockBrowserKeys() {
  window.addEventListener('keydown', (e) => {
    const k = keyOf(e);
    if (e.key === 'F5' || e.key === 'F12' || (e.ctrlKey && ['r', 'p', 'f', 'u', 'j', 'g', 's'].includes(k)) || (e.ctrlKey && e.shiftKey && k === 'i')) e.preventDefault();
  });
  window.addEventListener('contextmenu', (e) => { if (!e.target.closest('.log')) e.preventDefault(); });
  document.addEventListener('dragover', (e) => e.preventDefault());
  document.addEventListener('drop', (e) => {
    e.preventDefault();
    const f = e.dataTransfer.files[0];
    if (f && /\.exe$/i.test(f.name)) { go('games'); addGame(f.name.toLowerCase()); }
  });
}

function scaleShow() { const v = +((S.settings || {}).ui_scale || 1); document.querySelectorAll('#scaleSeg button').forEach((b) => { const on = Math.abs(+b.dataset.v - v) < 0.01; b.classList.toggle('on', on); b.setAttribute('aria-pressed', on); }); }
function scaleInit() {
  $('scaleSeg').addEventListener('click', (e) => { const b = e.target.closest('button'); if (!b) return; setSetting('ui_scale', +b.dataset.v).then(scaleShow); });
  scaleShow();
}
async function start() {
  blockBrowserKeys();
  document.querySelectorAll('.nav button[data-page]').forEach((b) => b.addEventListener('click', () => go(b.dataset.page)));
  bindSettings(); bindProcs(); bindGames(); bindClean();
  let init;
  try { init = await call('gbInit'); } catch (e) { oops(T('ما قدرنا نفتح الواجهة.', "The window couldn't start."), e, () => location.reload()); return; }
  S.settings = init.settings; S.state = init.state; S.admin = init.admin; S.version = init.version;
  S.targets = init.targets || []; S.pawnio = init.pawnio || ''; S.startup = init.startup;
  $('adminBanner').style.display = S.admin ? 'none' : '';
  $('startupToggle').checked = !!init.startup;
  renderSettings(); renderState(); renderGames(); renderClean(); renderFoot();
  easeInit(); homeOrder(); scaleInit();
  (init.log || []).forEach(appendLog);
  if (init.reading) onReading(init.reading);
  else { gauge($('gCpu'), null, 'c-muted'); gauge($('gGpu'), null, 'c-muted'); }
  call('gbUpdateState').then(renderUpdate).catch(() => {});
  call('gbNvState').then(renderNv).catch(() => {});
  if (init.page) go(init.page);
}

document.addEventListener('DOMContentLoaded', start);

/* ------------------------------------------------------------ a box beside every slider to type its exact number */
// data-show: how the slider's value is shown (100 = as %, 0.01 = gamma); data-unit after the box;
// data-nonum: no box (the slider has its own)
const numDec = (x) => { const s = String(+(+x).toFixed(6)); const i = s.indexOf('.'); return i < 0 ? 0 : Math.min(3, s.length - i - 1); };
function numOf(r) { const k = +(r.dataset.show || 1), st = +(r.step || 1) || 1; return { k, dec: numDec(st * k) }; }
function numBoxOf(r) { const w = r.nextElementSibling; return w && w.classList.contains('num-wrap') ? w.firstElementChild : null; }
function numSync(r) {
  const b = numBoxOf(r); if (!b || document.activeElement === b) return;
  const { k, dec } = numOf(r), v = (+r.value * k).toFixed(dec);
  if (b.value !== v) b.value = v;
}
function numAttach(r) {
  if (r.dataset.nonum != null || numBoxOf(r)) return;
  const { k } = numOf(r);
  const w = document.createElement('span'); w.className = 'num-wrap';
  const b = document.createElement('input');
  b.type = 'number'; b.className = 'num-box'; b.step = 'any'; b.min = +r.min * k; b.max = +r.max * k;
  b.setAttribute('translate', 'no');
  b.title = T('اكتب الرقم واضغط Enter', 'Type the number and press Enter');
  b.setAttribute('aria-label', (r.getAttribute('aria-label') || r.title || '') + ' ' + T('(اكتب الرقم)', '(type the number)'));
  w.appendChild(b);
  if (r.dataset.unit) { const u = document.createElement('i'); u.textContent = r.dataset.unit; w.appendChild(u); }
  r.after(w);
  numSync(r);
  b.addEventListener('focus', () => b.select());
  b.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') { e.preventDefault(); b.blur(); }
    else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); b.dataset.undo = '1'; b.blur(); }
  });
  b.addEventListener('blur', () => {
    if (b.dataset.undo) { delete b.dataset.undo; numSync(r); return; }
    const v = parseFloat(String(b.value).replace(',', '.'));
    if (!isFinite(v)) { numSync(r); return; }
    const before = r.value;
    r.value = String(v / numOf(r).k); // the slider keeps it in its range and steps
    numSync(r);
    if (r.value === before) return;
    r.dispatchEvent(new Event('input', { bubbles: true }));
    r.dispatchEvent(new Event('change', { bubbles: true }));
  });
}
function numAll() { document.querySelectorAll('input[type=range]').forEach((r) => { numAttach(r); numSync(r); }); }
document.addEventListener('input', (e) => { if (e.target.type === 'range') numSync(e.target); }, true);
let numQueued = false;
new MutationObserver(() => { if (!numQueued) { numQueued = true; requestAnimationFrame(() => { numQueued = false; numAll(); }); } })
  .observe(document.documentElement, { childList: true, subtree: true });
setInterval(numAll, 500); // values set by code (no event) show too
