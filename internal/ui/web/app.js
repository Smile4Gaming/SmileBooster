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
  const el = document.createElement('div');
  el.className = 'toast ' + kind;
  el.textContent = text;
  $('toasts').appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .3s'; }, 4200);
  setTimeout(() => el.remove(), 4600);
}

function modal(title, html, okText = T('تمام', 'OK'), danger = false, hideCancel = false) {
  return new Promise((resolve) => {
    $('mTitle').textContent = title;
    $('mBody').innerHTML = html;
    const ok = $('mOk'), cancel = $('mCancel');
    ok.textContent = okText;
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
  S.page = page;
  document.querySelectorAll('.nav button').forEach((b) => b.classList.toggle('on', b.dataset.page === page));
  document.querySelectorAll('.page').forEach((p) => p.classList.toggle('on', p.id === 'page-' + page));
  $('main').scrollTop = 0;
  clearInterval(S.procTimer); clearInterval(S.ramTimer);
  if (page === 'procs') { loadProcs(); S.procTimer = setInterval(loadProcs, 2500); }
  if (page === 'ram') { loadRam(); S.ramTimer = setInterval(loadRam, 2000); }
  if (page === 'clean' && !S.scanned) scanClean();
  if (page === 'network') loadNet();
  if (page === 'record') loadRec();
  if (page === 'optimizer') loadOpt();
  if (page === 'guard') loadGuard();
  if (page === 'about') renderAbout();
  if (page === 'colors') loadColors();
  else if (S.col.dirty) { call('gbColorEndPreview', S.col.dev).catch(() => {}); S.col.dirty = false; }
  if (page === 'temps' && S.reading) onReading(S.reading);
  if (page === 'specs' && !S.specsLoaded) loadSpecs(false);
  if (page === 'updates') enterUpdates();
  if (page === 'log') { const v = $('logView'); v.scrollTop = v.scrollHeight; }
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
  } catch (e) { toast(T('تعذر حفظ الإعداد: ', "Couldn't save the setting: ") + e, 'err'); }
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
  call('gbToggle').catch((e) => { toast(String(e), 'err'); $('toggleBtn').disabled = false; });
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
      <button class="btn primary" id="updRunBtn" onclick="runUpdates()" disabled><svg><use href="#i-update"/></svg>تحديث المحدد (صامت)</button>
    </div>
    <div class="table-wrap"><table><thead><tr><th></th><th>البرنامج</th><th>الإصدار</th><th>المصدر</th><th>الحالة</th></tr></thead>
      <tbody id="updTbody">${rows}</tbody></table></div>
    <div class="foot" id="updStatus"></div>`, `<div class="toolbar">
      <label class="switch"><input type="checkbox" id="updAll"><span class="knob"></span><span class="small">Select all</span></label>
      <span class="spacer"></span>
      <span class="muted small">${S.updItems.length} apps have an update</span>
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

function onSpeedProgress(d) {
  const v = Number(d.value) || 0;
  if (d.stage === 'ping') { $('spPing').textContent = v.toFixed(0); $('spStatus').textContent = T('جاري قياس البنج...', 'Measuring ping...'); }
  if (d.stage === 'down') { $('spDown').textContent = fmtMbps(v); $('spStatus').textContent = T('جاري قياس التحميل...', 'Measuring download...'); }
  if (d.stage === 'up') { $('spUp').textContent = fmtMbps(v); $('spStatus').textContent = T('جاري قياس الرفع...', 'Measuring upload...'); }
}

function showSpeed(r, old) {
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
  $('recCursor').checked = !!c.cursor;
  $('recMix').checked = !!c.mix;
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
    </div>`, `
    <div class="rec-track" data-i="${i}">
      <div class="rt-num">${i + 1 + (recCfg().mix && tracks.length > 1 ? 1 : 0)}</div>
      <input type="text" class="rt-name" value="${esc(t.name)}" maxlength="24" placeholder="Track name" onchange="recSave()" ${busy ? 'disabled' : ''}>
      <button class="btn ghost rt-del" title="Delete track" onclick="recDelTrack(${i})" ${busy ? 'disabled' : ''}><svg><use href="#i-x"/></svg></button>
      <select class="rt-kind" onchange="recKindChanged(${i})" ${busy ? 'disabled' : ''}>${REC_KINDS.map(([k, l]) => `<option value="${k}"${k === t.kind ? ' selected' : ''}>${l}</option>`).join('')}</select>
      <select class="rt-target" onchange="recSave()" ${busy ? 'disabled' : ''}>${targetOptions(t.kind, t.target)}</select>
      ${live[i] ? `<div class="rt-status">${esc(srcStatusText(live[i]))}</div>` : ''}
    </div>`)).join('') || T('<div class="foot">ما فيه تراكات صوت. التصوير بيكون صورة بس.</div>', '<div class="foot">No audio tracks. The recording will be picture only.</div>');
  $('recAddTrack').disabled = busy || tracks.length >= 5;
}

function readTracks() {
  return [...document.querySelectorAll('#recTracks .rec-track')].map((row) => ({
    name: row.querySelector('.rt-name').value.trim() || 'Track',
    kind: row.querySelector('.rt-kind').value,
    target: row.querySelector('.rt-target').value,
  }));
}

function recSave() {
  if (!S.rec) return;
  const c = {
    folder: recCfg().folder || '',
    monitor: $('recMonitor').value,
    fps: Number(segGet('recFps')) || 60,
    height: Number($('recHeight').value) || 0,
    quality: segGet('recQuality') || 'balanced',
    codec: segGet('recCodec') || 'hevc',
    cursor: $('recCursor').checked,
    mix: $('recMix').checked,
    tracks: readTracks(),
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
  return which === 'marker' ? (s.marker_hotkey || 'Ctrl+Alt+B') : (s.rec_hotkey || 'Ctrl+Alt+R');
}
function hkEl(which) { return $(which === 'marker' ? 'hkMarker' : 'hkRec'); }
function renderHotkeys() {
  const r = hkCombo('rec');
  if ($('homeRecKey')) $('homeRecKey').textContent = T(`أو اضغط ${r}`, `or press ${r}`);
  for (const w of ['rec', 'marker']) {
    const el = hkEl(w);
    if (el && HK.which !== w) { el.textContent = hkCombo(w); el.classList.remove('capturing'); }
  }
  if (S.rec && S.rec.status) renderRecStatus(S.rec.status);
}
function hkMsg(text, cls) { const m = $('hkMsg'); m.className = 'foot hk-msg' + (cls ? ' ' + cls : ''); m.textContent = text; }
function hkCapture(which) {
  HK.which = which;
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
    HK.which = ''; renderHotkeys(); hkMsg('');
    return;
  }
  const key = hkKeyName(e.code);
  if (!key) return; // Ctrl/Alt/Shift on their own: wait for the main key
  const combo = [e.ctrlKey && 'Ctrl', e.altKey && 'Alt', e.shiftKey && 'Shift', e.metaKey && 'Win', key].filter(Boolean).join('+');
  HK.which = '';
  call('gbSetHotkey', which, combo).then((r) => {
    r = r || {};
    if (r.ok) {
      S.settings = r.settings;
      if (S.rec) S.rec.hotkeys = true;
      renderHotkeys();
      const now = hkCombo(which);
      if (r.active) hkMsg(T(`تم ✓ الاختصار الجديد ${now}`, `Done ✓ The new shortcut is ${now}`), 'c-ok');
      else hkMsg(T(`انحفظ ${now}، بس الاختصارات طافية من الإعدادات. شغّلها وسوّ إعادة تشغيل للبرنامج.`, `Saved ${now}, but shortcuts are turned off in Settings. Turn them on and restart the program.`), 'c-warn');
      return;
    }
    renderHotkeys();
    const other = which === 'rec' ? T('العلامة', 'the marker') : T('التسجيل', 'recording');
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
  $('recClipCount').textContent = list.length ? T(`${list.length} مقطع`, `${list.length} clips`) : '';
  $('recClips').innerHTML = list.length ? list.map((c) => T(`
    <div class="clip">
      <div class="clip-ic"><svg><use href="#i-play"/></svg></div>
      <div class="clip-text">
        <div class="clip-title">${esc(c.title)}</div>
        <div class="clip-meta">${L(esc(c.date || ''))} · ${L(recClockJS(c.duration || 0))} · ${humanSize(c.size || 0)}${c.height ? ' · ' + L(c.height + 'p') : ''}${c.codec ? ' · ' + L(c.codec === 'hevc' ? 'H.265' : 'H.264') : ''}${(c.markers || []).length ? ` · ${c.markers.length} علامة` : ''}${(c.tracks || []).length ? ` · ${c.tracks.length} تراك صوت` : ''}</div>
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
        <div class="clip-meta">${L(esc(c.date || ''))} · ${L(recClockJS(c.duration || 0))} · ${humanSize(c.size || 0)}${c.height ? ' · ' + L(c.height + 'p') : ''}${c.codec ? ' · ' + L(c.codec === 'hevc' ? 'H.265' : 'H.264') : ''}${(c.markers || []).length ? ` · ${c.markers.length} markers` : ''}${(c.tracks || []).length ? ` · ${c.tracks.length} audio tracks` : ''}</div>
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
  if (S.rec) { S.rec.settings.folder = d.folder; renderRecSettings(); }
  toast(T('انحفظ مكان المقاطع ✓', 'Clip folder saved ✓'));
  if (S.rec && S.rec.startAfterFolder) { S.rec.startAfterFolder = false; recToggle(); }
}

function onRecEncoder(d) {
  const names = { hevc_nvenc: 'NVIDIA NVENC · H.265', h264_nvenc: 'NVIDIA NVENC · H.264', hevc_amf: 'AMD · H.265', h264_amf: 'AMD · H.264', hevc_qsv: 'Intel · H.265', h264_qsv: 'Intel · H.264', h264_mf: T('ويندوز · H.264', 'Windows · H.264') };
  const el = $('recQualityHint');
  const base = REC_HINT[recCfg().quality || 'balanced'] + ' ' + CODEC_HINT[recCfg().codec || 'hevc'];
  el.innerHTML = esc(base) + (d.name ? T(`<br>يصوّر بـ: <b>${L(esc(names[d.name] || d.name))}</b>`, `<br>Records with: <b>${L(esc(names[d.name] || d.name))}</b>`) : d.error ? `<br><span class="c-warn">${esc(d.error)}</span>` : '');
}

document.addEventListener('click', (e) => {
  const b = e.target.closest('#recFps button, #recQuality button, #recCodec button');
  if (!b || b.parentElement.closest('[disabled]')) return;
  b.parentElement.querySelectorAll('button').forEach((x) => x.classList.toggle('on', x === b));
  recSave();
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
  $('guardChangesWrap').style.display = ch.length ? '' : 'none';
  $('guardChangesSum').textContent = T(`شنو تغيّر من الفحص اللي قبله (${added.length} جديد، ${ch.length - added.length} انشال)`, `What changed since the previous scan (${added.length} new, ${ch.length - added.length} removed)`);
  $('guardChanges').innerHTML = ch.map((x) => `<div class="gc ${x.change}"><span>${x.change === 'added' ? T('＋ انضاف', '＋ added') : T('－ انشال', '－ removed')}</span><b>${esc(x.kindAr || x.kind)}</b><code>${esc(x.item)}</code></div>`).join('');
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
  const show = u.version && (u.state === 'available' || busy || (u.state === 'error' && u.version));
  $('updBanner').style.display = show ? '' : 'none';
  if (show) {
    $('updBannerTitle').textContent = busy ? (u.state === 'installing' ? T('يثبّت التحديث...', 'Installing the update...') : T(`ينزّل التحديث... ${u.pct || 0}%`, `Downloading the update... ${u.pct || 0}%`))
      : T(`فيه نسخة جديدة من Smile Booster: ${u.version}`, `A new version of Smile Booster is out: ${u.version}`);
    $('updBannerSub').textContent = u.state === 'error' ? (u.err || '') : T('التحديث ياخذ دقيقة، وإعداداتك تبقى مثل ما هي.', 'The update takes about a minute, and your settings stay as they are.');
  }
  document.querySelectorAll('.upd-go').forEach((b) => { b.disabled = busy || !u.installable; });
}
function updCheck() { call('gbUpdateCheck').catch(() => {}); }
function updAuto(on) { call('gbUpdateAuto', on).then(renderUpdate).catch(() => {}); }
function updPage() { if (S.upd && S.upd.page) call('gbOpenURL', S.upd.page); }
async function updInstall() {
  const u = S.upd || {};
  if (!u.installable) { updPage(); return; }
  const mb = u.size ? Math.round(u.size / 1048576) : 0;
  if (!await modal(T(`تحديث إلى ${u.version}`, `Update to ${u.version}`),
    T(`البرنامج بينزّل التحديث${mb ? ` (${mb} ميقا)` : ''} من GitHub ويتأكد إن الملف سليم، بعدين يتسكّر شوي ويرجع يفتح لحاله.<br>لو تسجّل الحين، التسجيل ينحفظ أول. وإعداداتك تبقى مثل ما هي.`,
      `The program downloads the update${mb ? ` (${mb} MB)` : ''} from GitHub and checks the file, then closes for a moment and opens again by itself.<br>If you're recording, the recording is saved first. Your settings stay as they are.`),
    T('حدّث الحين', 'Update now'))) return;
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
  try { S.settings = await call('gbAddGame', name); renderGames(); toast(T('تمت إضافة ', 'Added ') + name); } catch (e) { toast(String(e), 'err'); }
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
  call('gbCleanScan').catch((e) => { cleanBusy(false); toast(String(e), 'err'); });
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
  call('gbClean', chosen.map((t) => t.key)).catch((e) => { cleanBusy(false); toast(String(e), 'err'); });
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
function appendLog(line) {
  const v = $('logView');
  const atBottom = v.scrollHeight - v.scrollTop - v.clientHeight < 40;
  const div = document.createElement('div');
  const m = /^(\d\d:\d\d:\d\d)\s+(.*)$/.exec(line);
  if (m) div.innerHTML = `<span class="ts">${m[1]}</span>${esc(m[2])}`;
  else div.textContent = line;
  v.appendChild(div);
  while (v.childNodes.length > 1500) v.removeChild(v.firstChild);
  if (atBottom) v.scrollTop = v.scrollHeight;
}

/* ------------------------------------------------------------ events from Go */
window.gbEvent = (name, data) => {
  switch (name) {
    case 'state': S.state = data; renderState(); break;
    case 'reading': onReading(data); break;
    case 'procs': onProcs(data); break;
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
    case 'rec_done': onRecDone(data || {}); break;
    case 'rec_clips': renderClips(data); break;
    case 'rec_folder': onRecFolder(data || {}); break;
    case 'rec_need_folder': onRecNeedFolder(); break;
    case 'rec_encoder': onRecEncoder(data || {}); break;
    case 'settings': S.settings = data; renderSettings(); renderGames(); break;
    case 'startup': $('startupToggle').disabled = false; $('startupToggle').checked = !!data.on; if (!data.ok) toast(T('ما قدرنا نضبط التشغيل مع ويندوز', "Couldn't set up start with Windows"), 'err'); break;
    case 'pawnio': S.pawnio = data || ''; renderFoot(); if (data) toast(T('تم تثبيت PawnIO ✔ — سكّر البرنامج وافتحه من جديد عشان تشتغل حرارة المعالج', 'PawnIO installed ✔ — close the program and open it again for CPU temperature to work')); break;
    case 'toast': toast(data.text, data.kind || ''); break;
    case 'go': go(data); break;
  }
};

function renderFoot() {
  $('sideFoot').innerHTML = `<div><b>v${esc(S.version)}</b> • ${S.admin ? T('مسؤول ✔', 'Admin ✔') : T('مو مسؤول ✖', 'Not admin ✖')}</div>` +
    `<div>PawnIO: ${S.pawnio ? esc(S.pawnio) + ' ✔' : T('غير مثبت', 'Not installed')}</div>`;
}

/* ------------------------------------------------------------ start */
function blockBrowserKeys() {
  window.addEventListener('keydown', (e) => {
    const k = e.key.toLowerCase();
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

async function start() {
  blockBrowserKeys();
  document.querySelectorAll('.nav button').forEach((b) => b.addEventListener('click', () => go(b.dataset.page)));
  bindSettings(); bindProcs(); bindGames(); bindClean();
  let init;
  try { init = await call('gbInit'); } catch (e) { toast(T('تعذر الاتصال بالبرنامج: ', "Couldn't connect to the program: ") + e, 'err'); return; }
  S.settings = init.settings; S.state = init.state; S.admin = init.admin; S.version = init.version;
  S.targets = init.targets || []; S.pawnio = init.pawnio || ''; S.startup = init.startup;
  $('adminBanner').style.display = S.admin ? 'none' : '';
  $('startupToggle').checked = !!init.startup;
  renderSettings(); renderState(); renderGames(); renderClean(); renderFoot();
  (init.log || []).forEach(appendLog);
  if (init.reading) onReading(init.reading);
  else { gauge($('gCpu'), null, 'c-muted'); gauge($('gGpu'), null, 'c-muted'); }
  call('gbUpdateState').then(renderUpdate).catch(() => {});
  if (init.page) go(init.page);
}

document.addEventListener('DOMContentLoaded', start);
