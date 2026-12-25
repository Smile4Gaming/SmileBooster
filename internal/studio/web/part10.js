/* part 10: where and how a video is saved, shortcuts of your own, coming back to
   the same place, and settings to share with friends */
const S10 = { name: '', range: false, folder: '', free: -1 };

/* ------------------------------------------------------------ saving: the name, the folder, a part of the video, the disk's room */
const hasRange = () => S.markIn != null || S.markOut != null;
const rangeOf = () => [S.markIn ?? 0, Math.min(S.markOut ?? outDur(), outDur())];
function saveBox() {
  const [a, b] = rangeOf(), has = hasRange(), base = (S.clip.file || '').split(/[\\/]/).pop().replace(/\.[^.]+$/, '');
  return `<div class="save10">
    <label class="fld"><span>${T('اسم الفيديو', 'The video’s name')}</span><input type="text" id="svName" maxlength="60" dir="auto" value="${esc(S10.name)}" placeholder="${esc(base)}"></label>
    <div class="fld"><span>${T('ينحفظ في', 'Saved to')}</span><div class="row"><b class="sv-dir" translate="no" dir="ltr" title="${esc(S10.folder)}">${esc(S10.folder)}</b><button class="btn small" id="svDir"><svg><use href="#i-folder"/></svg>${T('غيّر المكان', 'Change')}</button></div></div>
    <label class="chk${has ? '' : ' off'}"><input type="checkbox" id="svRange" ${S10.range && has ? 'checked' : ''} ${has ? '' : 'disabled'}> ${has ? T(`احفظ المنطقة المحددة بس (${fmt(a)} إلى ${fmt(b)})`, `Save only the marked range (${fmt(a)} to ${fmt(b)})`) : T('عشان تحفظ جزء من الفيديو بس: حط I عند بدايته و O عند نهايته', 'To save only a part: press I at its start and O at its end')}</label>
    <div class="sv-room" id="svRoom" role="status" hidden></div></div>`;
}
// how big it will be against the room on the disk
function saveMB() {
  const P = S.exp.preset; if (P === 'copy' || S.exp.multi) return 0;
  const x = fmtOf(P), full = x ? fmtMB(x.f) : fmtMB({ ext: 'mp4', vcodec: P === 'yt4k' ? 'hevc' : 'h264', acodec: 'aac', akbps: 192, arate: 48000, height: P === 'yt4k' ? 2160 : 1080, fps: Math.min(60, Math.max(24, S.clip.fps)), rate: 'quality', quality: 4 });
  const [a, b] = rangeOf(); return S10.range && hasRange() ? full * (b - a) / Math.max(0.1, outDur()) : full;
}
function roomShow() {
  const el = $('svRoom'); if (!el) return;
  const mb = saveMB(), free = S10.free, gb = (v) => (v / 1024).toFixed(1);
  const bad = free >= 0 && (free < 500 || (mb > 0 && free < mb * 1.3 + 200));
  el.hidden = !bad;
  if (bad) el.textContent = T(`المساحة بهالقرص قليلة: باقي ${gb(free)} جيجا بس${mb > 200 ? `، والفيديو ممكن ياخذ ${gb(mb * 1.3)} جيجا` : ''}. غيّر المكان أو فضّي مساحة.`, `This drive is nearly full: ${gb(free)} GB left${mb > 200 ? `, and the video may take ${gb(mb * 1.3)} GB` : ''}. Change the folder or free some space.`);
}
function roomAsk() { call('stFolderInfo', S10.folder).then((r) => { if (r) { S10.folder = r.folder || S10.folder; S10.free = r.free; roomShow(); } }).catch(() => {}); }
document.addEventListener('click', (e) => {
  if (!e.target.closest('#svDir')) return;
  call('stFolderPick', S10.folder).then((r) => { if (!r || !r.folder) return; S10.folder = r.folder; S10.free = r.free; S.init.folder = r.folder; const d = document.querySelector('.sv-dir'); if (d) { d.textContent = d.title = r.folder; } roomShow(); }).catch(() => {});
});
document.addEventListener('input', (e) => { if (e.target.id === 'svName') S10.name = e.target.value; });
document.addEventListener('change', (e) => { if (e.target.id === 'svRange') { S10.range = e.target.checked; roomShow(); } });
// the project cut down to the marked range (the project itself is not touched)
function rangeProject(P0, a, b) {
  const keep = S.P, rip = S.ripple, end = (S.P = JSON.parse(JSON.stringify(P0)), outDur());
  try {
    // starting or ending inside a transition: only the piece that comes in, or goes out, is kept
    const st0 = starts(), segs0 = S.P.segments;
    const killA = new Set(), killB = new Set(); segs0.forEach((s, i) => { if (!i || !s.trans) return; const t0 = st0[i], t1 = t0 + s.trans.dur; if (a > t0 && a < t1) killA.add(segs0[i - 1].id); if (b > t0 && b < t1 && !(a > t0)) killB.add(s.id); });
    const drop = (x, y, kill) => {
      if (y - x < 0.02) return;
      const st = starts(), cuts = [];
      S.P.segments.forEach((s, i) => { const s0 = st[i]; if (kill.has(s.id)) { cuts.push({ id: s.id, from: s.in - 1, to: s.out + 1 }); return; } const x0 = Math.max(x, s0), x1 = Math.min(y, s0 + segDur(s)); if (x1 - x0 > 0.01) cuts.push({ id: s.id, from: s.in + (x0 - s0) * s.speed, to: s.in + (x1 - s0) * s.speed }); });
      // a gap that is left out is shorter by that much
      S.P.segments.forEach((s, i) => { if (s.gap > 0) { const g0 = st[i] - s.gap, n = Math.min(y, st[i]) - Math.max(x, g0); if (n > 0) s.gap = Math.max(0, s.gap - n); } });
      cutOut(cuts, true); rippleOut(x, y);
    };
    drop(b, end, killB); drop(0, a, killA);
    if (!S.P.segments.length) return null;
    const len = b - a;
    if (S.P.segments[0]) delete S.P.segments[0].trans;
    S.P.overlays = S.P.overlays.filter((o) => o.start < len - 0.05).map((o) => { o.end = Math.min(o.end, len); return o; });
    S.P.audio = S.P.audio.filter((o) => o.start < len - 0.05).map((o) => { if (!o.link) o.len = Math.min(o.len, len - o.start); return o; });
    normalize();
    return S.P;
  } finally { S.P = keep; S.ripple = rip; }
}
// the end of saving, when the owner may be somewhere else: a sound, a blinking
// button on the taskbar and a Windows notification
function savedPing(name) {
  call('stDone', name || '').catch(() => {});
  try {
    const ac = audioCtx(); if (!ac) return; if (ac.state === 'suspended') ac.resume();
    [[659, 0], [880, 0.13]].forEach(([f, t]) => { const o = ac.createOscillator(), g = ac.createGain(), t0 = ac.currentTime + t; o.frequency.value = f; g.gain.setValueAtTime(0, t0); g.gain.linearRampToValueAtTime(0.16, t0 + 0.02); g.gain.exponentialRampToValueAtTime(0.001, t0 + 0.4); o.connect(g).connect(ac.destination); o.start(t0); o.stop(t0 + 0.45); });
  } catch (e) { /* the notification is enough */ }
}

/* ------------------------------------------------------------ coming back to the same place */
function viewSoon() {
  clearTimeout(S10.vt);
  S10.vt = setTimeout(() => { if (!S.trim && S.P && !(S.exp && S.exp.temp)) call('stViewSave', S.t, S.px, $('tlScroll').scrollLeft).catch(() => {}); }, 1200);
}
function viewBack(v) {
  if (!v || S.trim) return;
  if (v.px > 0) { S.px = clamp(v.px, 0.05, 600); renderTimeline(); }
  if (v.t > 0.2 && v.t < outDur()) { seek(v.t); $('tlScroll').scrollLeft = v.x || 0; toast(T('رجّعناك لنفس المكان اللي وقفت عنده.', 'Back where you left off.')); }
}

/* ------------------------------------------------------------ shortcuts: your own, or ready ones */
// id, group, what it does, its keys, what runs, [the keys in the Vegas style]
const KEY_ACTS = () => [
  ['play', 0, T('تشغيل / إيقاف', 'Play / pause'), 'Space', () => togglePlay(), 'Space'],
  ['stop', 0, T('إيقاف', 'Pause'), 'K', () => { if (S.playing) pause(); }, 'K'],
  ['back5', 0, T('خمس ثواني لورا', 'Five seconds back'), 'J', () => seek(S.t - 5), 'J'],
  ['fwd5', 0, T('خمس ثواني لقدّام', 'Five seconds forward'), 'L', () => seek(S.t + 5), 'L'],
  ['framel', 0, T('فريم لورا', 'One frame back'), 'ArrowLeft', () => stepFrame(-1), 'Alt+ArrowLeft'],
  ['framer', 0, T('فريم لقدّام', 'One frame forward'), 'ArrowRight', () => stepFrame(1), 'Alt+ArrowRight'],
  ['secl', 0, T('ثانية لورا', 'One second back'), 'Shift+ArrowLeft', () => seek(S.t - 1), 'ArrowLeft'],
  ['secr', 0, T('ثانية لقدّام', 'One second forward'), 'Shift+ArrowRight', () => seek(S.t + 1), 'ArrowRight'],
  ['home', 0, T('أول الفيديو', 'Start of the video'), 'Home', () => seek(0), 'Home'],
  ['end', 0, T('آخر الفيديو', 'End of the video'), 'End', () => seek(outDur()), 'End'],
  ['mprev', 0, T('العلامة اللي قبل', 'Previous marker'), '[', () => jumpMarker(-1), 'Ctrl+ArrowLeft'],
  ['mnext', 0, T('العلامة اللي بعد', 'Next marker'), ']', () => jumpMarker(1), 'Ctrl+ArrowRight'],
  ['split', 1, T('قص عند المؤشر', 'Split at the playhead'), 'S', () => splitHere(), 'S'],
  ['in', 1, T('بداية منطقة', 'Start of a range'), 'I', () => markAt('in'), 'I'],
  ['out', 1, T('نهاية منطقة', 'End of a range'), 'O', () => markAt('out'), 'O'],
  ['clear', 1, T('الغي المنطقة', 'Clear the range'), 'X', () => clearRange(), 'X'],
  ['marker', 1, T('حط علامة (أو شيلها)', 'Add a marker (or remove it)'), 'M', () => toggleMarker(), 'M'],
  ['voice', 1, T('سجّل تعليق صوتي', 'Record a voiceover'), 'R', () => recOpen(), 'Ctrl+R'],
  ['magnet', 1, T('المغناطيس', 'The magnet'), 'N', () => toggleMagnet(), 'F8'],
  ['ripple', 1, T('بدون فراغ', 'No gaps'), '', () => toggleRipple(), 'Ctrl+L'],
  ['dup', 1, T('كرّر المحدد', 'Duplicate the selection'), 'Ctrl+D', () => duplicateSel(), 'Ctrl+D'],
  ['freeze', 1, T('جمّد اللقطة', 'Freeze the frame'), '', () => freezeHere(), ''],
  ['undo', 1, T('تراجع', 'Undo'), 'Ctrl+Z', () => undo(), 'Ctrl+Z'],
  ['redo', 1, T('إعادة', 'Redo'), 'Ctrl+Y', () => redo(), 'Ctrl+Shift+Z'],
  ['files', 2, T('أضف ملفات', 'Add files'), 'Ctrl+I', () => binAdd(), 'Ctrl+I'],
  ['atrack', 2, T('أضف تراك صوت', 'Add an audio track'), 'Ctrl+Q', () => addTrack(), 'Ctrl+Q'],
  ['vtrack', 2, T('أضف تراك فيديو', 'Add a video track'), 'Ctrl+Shift+Q', () => addVTrack(), 'Ctrl+Shift+Q'],
  ['zin', 3, T('كبّر الخط الزمني', 'Zoom the timeline in'), '=', () => tlZoom(1), 'ArrowUp'],
  ['zout', 3, T('صغّر الخط الزمني', 'Zoom the timeline out'), '-', () => tlZoom(-1), 'ArrowDown'],
  ['save', 3, T('احفظ المشروع', 'Save the project'), 'Ctrl+S', () => projSave(false), 'Ctrl+S'],
  ['saveas', 3, T('احفظ باسم', 'Save as'), 'Ctrl+Shift+S', () => projSave(true), 'Ctrl+Shift+S'],
  ['open', 3, T('افتح مشروع', 'Open a project'), 'Ctrl+O', () => projOpen(''), 'Ctrl+O'],
  ['export', 3, T('احفظ الفيديو', 'Save the video'), 'Ctrl+E', () => openExport(), 'Ctrl+M'],
  ['history', 3, T('سجل التعديلات', 'Edit history'), 'Ctrl+H', () => toggleHistory(), 'Ctrl+H'],
];
const KEY_GROUPS = () => [T('التشغيل والتنقل', 'Playing and moving'), T('القص والتعديل', 'Cutting and editing'), T('الملفات والتراكات', 'Files and tracks'), T('العرض والمشروع', 'View and project')];
// these always do the same thing: they can't be given to something else
const KEY_FIXED = ['Escape', 'Delete', 'Backspace', 'F1', 'Ctrl+C', 'Ctrl+V', 'Ctrl+X', 'Enter', 'Tab'];
function keyCfg() { if (!S10.keys) { try { S10.keys = JSON.parse(S.init.keys || '{}') || {}; } catch (e) { S10.keys = {}; } } return S10.keys; }
function keyMap() { // action -> its keys now
  const c = keyCfg(), own = c.own || {}, m = {};
  for (const a of KEY_ACTS()) m[a[0]] = own[a[0]] != null ? own[a[0]] : c.set === 'vegas' ? a[5] : a[3];
  return m;
}
function comboOf(e) {
  let k = e.key;
  if (k === ' ') k = 'Space';
  if (!/^(Arrow|Space$|Home$|End$|Page|Insert$|Enter$|Tab$|Escape$|Delete$|Backspace$|F\d)/.test(k)) { k = keyOf(e); if (k === '+') k = '='; if (k === '_') k = '-'; k = k.length === 1 ? k.toUpperCase() : k; }
  if (/^(Control|Shift|Alt|Meta|AltGraph|CONTROL|SHIFT|ALT|META)$/i.test(k)) return '';
  return (e.ctrlKey ? 'Ctrl+' : '') + (e.altKey ? 'Alt+' : '') + (e.shiftKey && k !== '=' ? 'Shift+' : '') + k;
}
const KEY_SHOW = { ArrowLeft: '←', ArrowRight: '→', ArrowUp: '↑', ArrowDown: '↓', Space: 'Space', '=': '+', '-': '−' };
const keyShow = (c) => (c ? c.split('+').filter(Boolean).map((x) => KEY_SHOW[x] || x).join(' + ') : T('بدون', 'None'));
function keySave() { call('stKeys', JSON.stringify(keyCfg())).catch(() => {}); }
// runs the action of the pressed keys; says whether there is one
function keyRun(e) {
  const c = comboOf(e); if (!c) return false;
  const m = keyMap(), a = KEY_ACTS().find((x) => m[x[0]] === c);
  if (!a) return false;
  e.preventDefault(); a[4](); return true;
}
function keysBody() {
  const c = keyCfg(), m = keyMap(), acts = KEY_ACTS(), seg = (v, n) => `<button data-kset="${v}" class="${(c.set || '') === v ? 'on' : ''}">${n}</button>`;
  return `<div class="row wrap" style="margin-bottom:10px"><div class="seg">${seg('', T('مال البرنامج', 'The program’s'))}${seg('vegas', T('مثل سوني فيقاس', 'Like Sony Vegas'))}</div><span class="spacer"></span><button class="btn small ghost" id="kReset"${Object.keys(c.own || {}).length || c.set ? '' : ' disabled'}>${T('رجّع الأصلي', 'Back to the original')}</button></div>
    <p class="foot" style="margin:0 0 8px">${T('اضغط على أي اختصار، وبعدها اضغط الأزرار اللي تبيها بداله.', 'Click any shortcut, then press the keys you want instead.')}</p>
    <div class="keys-table keys10">${KEY_GROUPS().map((g, i) => `<h4>${esc(g)}</h4>` + acts.filter((a) => a[1] === i).map((a) => `<button class="kb${S10.wait === a[0] ? ' wait' : ''}${(c.own || {})[a[0]] != null ? ' own' : ''}" data-kact="${a[0]}" translate="no" dir="ltr">${S10.wait === a[0] ? '…' : esc(keyShow(m[a[0]]))}</button><span>${esc(a[2])}</span>`).join('')).join('')}
      <h4>${T('ثابتة', 'Always the same')}</h4><kbd translate="no">Delete</kbd><span>${T('احذف المحدد (أو المنطقة)', 'Delete the selection (or the range)')}</span><kbd translate="no">Ctrl + C / V / X</kbd><span>${T('انسخ / الصق / قص', 'Copy / paste / cut')}</span><kbd translate="no">F1</kbd><span>${T('هالصفحة', 'This page')}</span><kbd translate="no">Esc</kbd><span>${T('الغي التحديد أو سكّر القائمة', 'Deselect or close the menu')}</span></div>`;
}
function keysAll() {
  S10.wait = '';
  modal(T('الاختصارات', 'Shortcuts'), keysBody(), T('تمام', 'OK'), { noCancel: true, wide: true }).then(() => { S10.wait = ''; $('mBody').onclick = null; rangeHint(); });
  const again = () => { const y = $('mBody').scrollTop; $('mBody').innerHTML = keysBody(); $('mBody').scrollTop = y; };
  S10.keysAgain = again;
  $('mBody').onclick = (e) => {
    const c = keyCfg(); let b;
    if ((b = e.target.closest('[data-kset]'))) { c.set = b.dataset.kset; c.own = {}; keySave(); S10.wait = ''; again(); }
    else if (e.target.closest('#kReset')) { S10.keys = { used: c.used }; keySave(); S10.wait = ''; again(); toast(T('رجعت الاختصارات الأصلية ✓', 'The original shortcuts are back ✓')); }
    else if ((b = e.target.closest('[data-kact]'))) { S10.wait = S10.wait === b.dataset.kact ? '' : b.dataset.kact; again(); }
  };
}
// the next keys pressed go to the action that waits for them
document.addEventListener('keydown', (e) => {
  if (!S10.wait || !$('modal').classList.contains('on')) return;
  e.preventDefault(); e.stopImmediatePropagation();
  if (e.key === 'Escape') { S10.wait = ''; S10.keysAgain(); return; }
  const c = comboOf(e); if (!c) return; // only Ctrl or Shift so far
  if (KEY_FIXED.includes(c)) { toast(T('هالزر ثابت وما يتغيّر. اختار غيره.', 'That key is fixed. Pick another.'), 'err'); return; }
  const cfg = keyCfg(), m = keyMap(), id = S10.wait, other = KEY_ACTS().find((a) => a[0] !== id && m[a[0]] === c);
  cfg.own = cfg.own || {}; cfg.own[id] = c;
  if (other) { cfg.own[other[0]] = ''; toast(T(`${keyShow(c)} كان لـ«${other[2]}»، فصار بدون اختصار.`, `${keyShow(c)} belonged to “${other[2]}”, which has none now.`)); }
  S10.wait = ''; keySave(); S10.keysAgain();
}, true);

/* ------------------------------------------------------------ your ways of saving, shortcuts and colours as one file for a friend */
/* ------------------------------------------------------------ what is used most comes first */
function usedUp(kind, id) { const c = keyCfg(), u = c.used = c.used || {}, k = kind + ':' + id; u[k] = (u[k] || 0) + 1; const n = Object.keys(u); if (n.length > 80) n.sort((a, b) => u[a] - u[b]).slice(0, 20).forEach((x) => delete u[x]); keySave(); }
function usedFirst(kind, list, idOf) {
  const u = keyCfg().used || {}, n = (x) => u[kind + ':' + idOf(x)] || 0, top = list.filter((x) => n(x) >= 2).sort((a, b) => n(b) - n(a)).slice(0, 6);
  return [...top, ...list.filter((x) => !top.includes(x))];
}
/* ------------------------------------------------------------ the channel's logo: one clear place for intros and outros */
async function brandLogoPick() {
  const l = await call('stMineAdd', 'sticker').catch(() => null); if (!l || !l.length) return false;
  S.mySt = [...l, ...(S.mySt || []).filter((m) => !l.some((n) => n.file === m.file))];
  const b = brand(); b.logo = l[0].file; S.urls[b.logo] = l[0].url; brandKeep(); return true;
}
function brandLogoCard() {
  const b = brand(), u = b.logo ? S.urls[b.logo] : '';
  return `<button class="brand-logo10${b.logo ? '' : ' none'}" id="blPick">${u ? `<img alt="" src="${esc(u)}" class="${b.round ? 'round' : ''}">` : '<svg><use href="#i-photo"/></svg>'}<span><b>${T('شعار قناتك', 'Your channel’s logo')}</b><small>${b.logo ? T('يطلع بكل القوالب. اضغط تغيّره.', 'It shows in every template. Click to change it.') : T('اضغط هني وحط شعارك، ويطلع بكل القوالب.', 'Click here to add it; it shows in every template.')}</small></span></button>`;
}
async function shareOut() {
  const F = fmts(), data = { kind: 'smile-studio-settings', v: 1, formats: { own: F.own, fav: F.fav }, keys: { set: keyCfg().set || '', own: keyCfg().own || {} } };
  const r = await call('stShareSave', JSON.stringify(data)).catch(() => null);
  if (r && r.ok) toast(T('انحفظ الملف ✓ أرسله لربعك، ويفتحونه من نفس القائمة.', 'File saved ✓ Send it to your friends; they open it from the same menu.'));
  else if (r && r.error) toast(T('ما انحفظ الملف.', "The file wasn't saved."), 'err');
}
async function shareIn() {
  const r = await call('stShareLoad').catch(() => null); if (!r) return;
  let d = null; try { d = JSON.parse(r.data || ''); } catch (e) { d = null; }
  if (!d || d.kind !== 'smile-studio-settings') { if (r.data !== undefined && !r.cancelled) toast(T('هالملف مو إعدادات استوديو.', 'That is not a studio settings file.'), 'err'); return; }
  const list = (Array.isArray(d.formats && d.formats.own) ? d.formats.own : []).filter((x) => x && x.f && FMT_EXT[x.f.ext]).slice(0, 40);
  const keys = d.keys && typeof d.keys === 'object' && (d.keys.set || Object.keys(d.keys.own || {}).length);
  if (!list.length && !keys) { toast(T('الملف فاضي.', 'The file is empty.')); return; }
  const ok = await modal(T('إعدادات من صديق', 'Settings from a friend'), `<p>${T(`فيه ${list.length} طريقة حفظ.`, `${list.length} ways of saving.`)}</p>${keys ? `<label class="chk"><input type="checkbox" id="shKeys"> ${T('خذ اختصاراته بعد (بتتبدل اختصاراتك)', 'Take the shortcuts too (yours are replaced)')}</label>` : ''}`, T('ضيفها', 'Add them'));
  if (!ok) return;
  const F = fmts(); let n = 0;
  for (const x of list) { const f = fmtFix({ ...x.f }), name = String(x.name || T('من صديق', 'From a friend')).slice(0, 60); if (F.own.some((o) => o.name === name && JSON.stringify(o.f) === JSON.stringify(f))) continue; F.own.push({ id: uid('own'), name, f }); n++; }
  fmtKeep();
  if (keys && S10.shKeys) { const own = {}; for (const a of KEY_ACTS()) { const v = (d.keys.own || {})[a[0]]; if (typeof v === 'string' && v.length < 40) own[a[0]] = v; } S10.keys = { set: d.keys.set === 'vegas' ? 'vegas' : '', own, used: keyCfg().used }; keySave(); rangeHint(); }
  toast(T(`انضافت ${n} طريقة حفظ ✓`, `${n} ways of saving added ✓`));
}
document.addEventListener('change', (e) => { if (e.target.id === 'shKeys') S10.shKeys = e.target.checked; });

/* ------------------------------------------------------------ the empty studio: nothing in it until the first videos are added */
function emptyInit() {
  mixInit(); menuInit(); dropInit(); layoutStage(); renderRail(); renderTimeline(); renderInspector(); renderMixer();
  document.querySelector('.app').classList.add('empty10');
  for (const q of ['#menubar', '#railTabs', '#rail', '#insp', '#tlWrap', '.transport', '#exportBtn', '#projBtn', '#aspectSeg', '#undoBtn', '#redoBtn', '#histBtn']) document.querySelectorAll(q).forEach((x) => { x.inert = true; });
  $('saveState').textContent = T('فاضي. أضف فيديوهاتك وابدأ', 'Empty. Add your videos to begin');
  const box = document.createElement('div'); box.className = 'start10'; box.id = 'start10';
  box.innerHTML = `<h2>${T('مشروع جديد', 'New project')}</h2><p>${T('اختار فيديوهات من أي مكان بجهازك. تقدر تختار أكثر من واحد، وتنحط ورا بعض.', 'Pick videos from anywhere on your PC. You can pick several; they go one after another.')}</p>
    <button class="btn primary" id="stGo"><svg><use href="#i-plus"/></svg>${T('أضف فيديوهات من جهازك', 'Add videos from your PC')}</button>
    <button class="btn" id="stProj"><svg><use href="#i-folder"/></svg>${T('افتح مشروع محفوظ', 'Open a saved project')}</button><div id="stRec"></div>`;
  $('stage').appendChild(box);
  $('stGo').onclick = emptyStart; $('stProj').onclick = () => projOpen('');
  call('stRecent').then((l) => {
    l = (l || []).filter((x) => !x.missing).slice(0, 4); if (!l.length) return;
    $('stRec').innerHTML = `<h4>${T('مشاريعك الأخيرة', 'Your recent projects')}</h4>` + l.map((x) => `<button data-p="${esc(x.path)}" title="${esc(x.path)}"><svg><use href="#i-film"/></svg><span dir="auto">${esc(x.title)}</span><small>${fmtWhen(x.at)}</small></button>`).join('');
    $('stRec').onclick = (e) => { const b = e.target.closest('[data-p]'); if (b) projOpen(b.dataset.p); };
  }).catch(() => {});
  window.addEventListener('resize', () => { layoutStage(); renderTimeline(); });
  $('stGo').focus();
}
function emptyStart() {
  const b = $('stGo'); if (!b || b.disabled) return; b.disabled = true;
  call('stStart').then((r) => {
    if (r && r.ok) { stageMsg(T('نجهّز مشروعك...', 'Getting your project ready...')); return; }
    b.disabled = false;
    if (r && r.error) toast(r.error === 'novideo' ? T('اختار فيديو واحد على الأقل، وبعدها ضيف الصور والأصوات.', 'Pick at least one video first; pictures and sounds come after.') : T('ما قدرنا نفتح هالفيديو. جرّب غيره.', "That video couldn't be opened. Try another."), 'err');
  }).catch(() => { b.disabled = false; });
}
