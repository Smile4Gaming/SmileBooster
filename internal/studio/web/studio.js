'use strict';
/* Smile Booster studio. The st* functions come from Go (WebView2 bindings) and
   return promises; Go pushes progress through window.stEvent(name, data).
   Times: pieces (segments) and zoom areas use the source clip's time; text,
   stickers, sounds and captions use the final video's time. */

const $ = (id) => document.getElementById(id);
const EN = document.documentElement.lang === 'en';
const T = (ar, en) => (EN ? en : ar);
const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const clamp = (v, a, b) => Math.min(Math.max(v, a), b);
const uid = (p) => p + Math.random().toString(36).slice(2, 8);
const hasArabic = (s) => /[؀-ۿ]/.test(s || '');

/* ------------------------------------------------------------ language (same as the main window) */
const I18N_INLINE = new Set(['B', 'I', 'STRONG', 'EM', 'CODE', 'BR', 'SPAN', 'A', 'KBD', 'SMALL', 'U']);
const i18nKey = (s) => String(s).trim().replace(/\s+/g, ' ');
function i18nUnits(root) {
  const out = [];
  const simple = (el) => [...el.children].every((c) => I18N_INLINE.has(c.tagName) && !c.id && simple(c));
  const walk = (el) => {
    if (el.tagName === 'SCRIPT' || el.tagName === 'STYLE' || el.namespaceURI === 'http://www.w3.org/2000/svg' || el.getAttribute('translate') === 'no') return;
    for (const a of ['title', 'placeholder', 'aria-label']) if (hasArabic(el.getAttribute(a))) out.push({ el, attr: a, key: i18nKey(el.getAttribute(a)) });
    const textAr = [...el.childNodes].some((n) => n.nodeType === 3 && hasArabic(n.nodeValue));
    if (textAr && simple(el)) { out.push({ el, key: i18nKey(el.innerHTML) }); return; }
    if (textAr) for (const n of el.childNodes) if (n.nodeType === 3 && hasArabic(n.nodeValue)) out.push({ node: n, key: i18nKey(n.nodeValue) });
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

/* ------------------------------------------------------------ small helpers */
function call(name, ...args) {
  const f = window[name];
  return typeof f === 'function' ? Promise.resolve(f(...args)) : Promise.reject(new Error('missing ' + name));
}
function fmt(t, tenths = true) {
  t = Math.max(0, t || 0);
  const m = Math.floor(t / 60), s = t - m * 60;
  const ss = tenths ? s.toFixed(1).padStart(4, '0') : String(Math.floor(s)).padStart(2, '0');
  return `${String(m).padStart(2, '0')}:${ss}`;
}
function toast(text, kind = '') {
  const el = document.createElement('div');
  el.className = 'toast' + (kind ? ' ' + kind : '');
  el.textContent = text;
  $('toasts').appendChild(el);
  setTimeout(() => el.remove(), 4200);
}
function modal(title, html, okText = T('تمام', 'OK'), opts = {}) {
  return new Promise((resolve) => {
    $('mTitle').textContent = title;
    $('mBody').innerHTML = html;
    const box = document.querySelector('#modal .modal');
    box.classList.toggle('wide', !!opts.wide);
    const ok = $('mOk'), cancel = $('mCancel');
    ok.textContent = okText;
    ok.style.display = opts.noOk ? 'none' : '';
    ok.disabled = false;
    cancel.textContent = opts.cancelText || T('إلغاء', 'Cancel');
    cancel.style.display = opts.noCancel ? 'none' : '';
    $('modal').classList.add('on');
    const done = (v) => { $('modal').classList.remove('on'); ok.onclick = cancel.onclick = null; S.modalClose = null; resolve(v); };
    S.modalClose = done;
    ok.onclick = () => done(true);
    cancel.onclick = () => done(false);
  });
}
function closeModal(v) { if (S.modalClose) S.modalClose(v); }
const debounce = (fn, ms) => { let t = 0; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; };

/* ------------------------------------------------------------ state */
const S = {
  clip: null, P: null, trim: false, urls: {},
  t: 0, playing: false, clock: 0, clockT: 0,
  sel: null, undo: [], redo: [], px: 60,
  media: { audio: {}, strip: '', stripCount: 0 }, waves: {},
  sfx: null, music: null, zoomParts: [], cuts: null, cursor: false,
  rail: 'media', stickerCat: 'words', modalClose: null, rectMode: '', binKind: 'all', binDrag: null, mixerOff: false, menuOwner: '', menuActs: {},
  solo: new Set(), markIn: null, markOut: null, copied: null, projPath: '',
};

/* project timing (same rules as the Go side) */
const segDur = (s) => (s.out - s.in) / s.speed;
function starts() {
  const st = []; let t = 0;
  S.P.segments.forEach((s, i) => { t += s.gap || 0; if (i > 0 && s.trans) t -= s.trans.dur; st.push(t); t += segDur(s); });
  return st;
}
function outDur() {
  const segs = S.P.segments; if (!segs.length) return 0;
  const st = starts(); let end = st[segs.length - 1] + segDur(segs[segs.length - 1]);
  for (const o of S.P.overlays) if (o.kind === 'video' && o.vt) end = Math.max(end, o.end); // a track above can play on after it
  return end;
}
// where output time t is: the piece (and the next one during a transition);
// gap = true in empty time between pieces (black, no sound)
function locate(t) {
  const segs = S.P.segments, st = starts();
  for (let i = segs.length - 1; i >= 0; i--) {
    if (t >= st[i] - 1e-6) {
      const s = segs[i], local = Math.min(t - st[i], segDur(s) - 1e-3);
      return { i, st: st[i], src: s.in + local * s.speed, gap: t > st[i] + segDur(s) + 1e-4 };
    }
  }
  return { i: 0, st: st[0] || 0, src: segs[0] ? segs[0].in : 0, gap: !!segs.length };
}
// the pieces in source order around piece s: how far its ends can be trimmed
function srcRoom(s) {
  let lo = 0, hi = s.src ? ((mediaOf(s.src) || {}).len || 0) : S.clip.duration;
  const key = (s.src || '').toLowerCase();
  for (const o of S.P.segments) {
    if (o === s || (o.src || '').toLowerCase() !== key) continue;
    if (o.out <= s.in + 1e-6) lo = Math.max(lo, o.out);
    else if (o.in >= s.out - 1e-6) hi = Math.min(hi, o.in);
  }
  return [lo, hi];
}
function toOutput(src) {
  const st = starts();
  for (let i = 0; i < S.P.segments.length; i++) { const s = S.P.segments[i]; if (!s.src && src >= s.in && src < s.out) return st[i] + (src - s.in) / s.speed; }
  return -1;
}
function normalize() {
  const P = S.P, d = S.clip.duration;
  // the list is the play order. A piece of another video stays only while
  // that video is in the project's files.
  P.segments = P.segments.filter((s) => !s.src || mediaOf(s.src));
  const ownKeys = (it) => { // each piece has its own points (a split piece used to share them)
    const k = (it.keys || []).filter((x) => [x.at, x.x, x.y, x.scale, x.rot].every((v) => v == null || isFinite(v))).map((x) => ({ at: +x.at || 0, x: +x.x || 0, y: +x.y || 0, scale: +x.scale || 1, rot: +x.rot || 0 }));
    if (k.length) it.keys = k.sort((a, b) => a.at - b.at); else { delete it.keys; delete it.key_lin; }
  };
  P.overlays.forEach(ownKeys);
  P.segments.forEach((s) => {
    ownKeys(s);
    if (s.look) s.look = { ...s.look };
    if (s.rev) s.rev = { ...s.rev };
    if (s.key) { if (/^#[0-9a-f]{6}$/i.test(s.key.c || '')) s.key = { ...s.key }; else delete s.key; }
    colorNorm(s);
    const dd = s.src ? (mediaOf(s.src).len || 0) : d;
    s.in = clamp(s.in, 0, dd); s.out = clamp(s.out, 0, dd); s.speed = clamp(s.speed || 1, 0.25, 4);
    if (s.look) {
      const L = s.look;
      if (L.fit !== 'fill') delete L.fit;
      L.scale = Math.round(clamp(+L.scale || 1, 0.05, 5) * 1000) / 1000;
      L.x = Math.round(clamp(+L.x || 0, -1.5, 1.5) * 1000) / 1000; L.y = Math.round(clamp(+L.y || 0, -1.5, 1.5) * 1000) / 1000;
      L.rot = Math.round(((+L.rot || 0) % 360) * 10) / 10;
      if (!L.fit && L.scale === 1 && !L.x && !L.y && !L.rot) delete s.look;
    }
    if (!s.src) delete s.src;
  });
  P.segments = P.segments.filter((s) => s.out - s.in >= 0.1);
  P.segments.forEach((s, i) => {
    const g = Math.round(clamp(+s.gap || 0, 0, 3600) * 1000) / 1000;
    if (g >= 0.01) s.gap = g; else delete s.gap;
    const d = segDur(s), fo = Math.round(clamp(+s.fade_out || 0, 0, d) * 100) / 100, fi = Math.round(clamp(+s.fade_in || 0, 0, d - fo) * 100) / 100;
    if (fo > 0) s.fade_out = fo; else delete s.fade_out;
    if (fi > 0) s.fade_in = fi; else delete s.fade_in;
    if (i === 0 || !s.trans || s.trans.type === 'none' || s.gap) { delete s.trans; return; }
    let lim = Math.min(segDur(P.segments[i - 1]), segDur(s)) / 2;
    if (i >= 2 && P.segments[i - 1].trans) lim = Math.min(lim, (segDur(P.segments[i - 1]) - P.segments[i - 1].trans.dur) / 2);
    if (lim < 0.1) delete s.trans; else s.trans.dur = clamp(s.trans.dur, 0.1, lim);
  });
  vidNorm(P);
  const od = outDur();
  if (P.fade) {
    const f = P.fade; f.in = clamp(+f.in || 0, 0, 10); f.out = clamp(+f.out || 0, 0, 10);
    if (f.in + f.out > od && f.in + f.out > 0) { const k = od / (f.in + f.out); f.in *= k; f.out *= k; }
    f.in = Math.round(f.in * 100) / 100; f.out = Math.round(f.out * 100) / 100;
  }
  P.overlays.forEach((o) => { if (isCover(o)) coverNorm(o); if (o.kind !== 'video' || !o.vt) { o.start = clamp(o.start, 0, od); o.end = clamp(o.end, o.start, od); } });
  linkSync(true);
  P.overlays = P.overlays.filter((o) => o.end - o.start >= 0.1);
  P.audio.forEach((a) => { a.start = Math.max(0, a.start); a.len = Math.min(a.len, od - a.start); });
  P.audio = P.audio.filter((a) => a.len >= 0.05);
  P.audio_tracks = clamp(Math.round(P.audio_tracks || 1), 1, 8);
  P.audio.forEach((a) => { a.track = clamp(Math.round(a.track || 0), 0, P.audio_tracks - 1); });
  rowsFit(P);
  if (P.captions && P.captions.lines) P.captions.lines = P.captions.lines.filter((c) => c.to > c.from && c.from < od);
}
// later: the caller shifts the rest itself and tidies up after (tidying before
// would cut what lies past the new, shorter end)
function cutOut(cuts, later) {
  let n = 0;
  for (const c of cuts) {
    const out = [];
    let carry = 0; // the gap before a piece removed whole stays before the next one
    for (const s0 of S.P.segments) {
      const nOut = out.length;
      const s = carry ? { ...s0, gap: (s0.gap || 0) + carry } : s0; carry = 0;
      // cuts are times in the opened clip; one with an id is for that piece only
      if ((c.id ? c.id !== s.id : s.src) || c.to <= s.in || c.from >= s.out) { out.push(s); continue; }
      n++;
      const keepA = c.from - s.in >= 0.1, keepB = s.out - c.to >= 0.1;
      if (!keepA && !keepB) { carry = s.gap || 0; linkSplit(s, []); continue; }
      if (keepA) { const a = { ...s, out: c.from }; if (keepB) delete a.fade_out; out.push(a); }
      if (keepB) { const b = { ...s, in: c.to, id: uid('s') }; if (keepA) { delete b.trans; delete b.gap; delete b.fade_in; } out.push(b); }
      linkSplit(s, out.slice(nOut));
    }
    S.P.segments = out;
  }
  if (!later) normalize();
  return n;
}

/* undo / autosave */
const saveSoon = debounce(() => {
  if (S.exp && S.exp.temp) { saveSoon(); return; } // a short clip is being drawn: the project is put away for a moment
  call('stSave', S.P).then((ok) => { $('saveState').textContent = ok ? (S.projPath ? projLabel() + ' · ' + T('انحفظ تلقائياً ✓', 'saved automatically ✓') : S.fresh ? T('ما انحفظ كمشروع للحين. اضغط «احفظ المشروع»', 'Not saved as a project yet. Press “Save the project”') : T('انحفظت التعديلات تلقائياً ✓', 'Changes saved automatically ✓')) : T('ما قدرنا نحفظ التعديلات', "Couldn't save the changes"); }).catch(() => {});
}, 700);
function commit(fn, label) {
  if (S.batch) { fn(); normalize(); return; } // several at once: one step of the history, made by groupDo
  const before = JSON.stringify(S.P);
  fn();
  normalize();
  if (JSON.stringify(S.P) === before) { renderAll(); return; }
  pushUndo(before, label);
  $('saveState').textContent = T('جاري الحفظ...', 'Saving...');
  saveSoon();
  renderAll();
}
// one step of the edit history: the project before it, and what the step did
function pushUndo(before, label) {
  let name = label;
  if (!name) { try { name = stepName(JSON.parse(before), S.P); } catch (e) { name = T('تعديل', 'Edit'); } }
  S.undo.push({ p: before, label: name, at: Date.now() });
  if (S.undo.length > 200) { S.undo.shift(); S.histCut = true; }
  S.redo = [];
  if (S.histOpen) renderHistory();
}
function histStep(back) {
  const from = back ? S.undo : S.redo, to = back ? S.redo : S.undo, e = from.pop();
  to.push({ p: JSON.stringify(S.P), label: e.label, at: e.at });
  S.P = JSON.parse(e.p);
  return e;
}
function undo() { if (!S.undo.length) return; const e = histStep(true); afterHistory(); toast(T('تراجعت عن: ', 'Undone: ') + e.label); }
function redo() { if (!S.redo.length) return; const e = histStep(false); afterHistory(); toast(T('رجّعت: ', 'Redone: ') + e.label); }
// jumps to the moment after the first n steps
function histJump(n) {
  let moved = false;
  while (S.undo.length > n) { histStep(true); moved = true; }
  while (S.undo.length < n && S.redo.length) { histStep(false); moved = true; }
  if (moved) afterHistory();
}
function afterHistory() { projDefaults(); normalize(); saveSoon(); refreshZoom(); S.sel = null; renderAll(); if (S.histOpen) renderHistory(); ensureUrls().then(() => { renderAll(); if (S.rail === 'media') renderRail(); }); }
// what a step did, in a few words, from the project before and after it
function stepName(b, a) {
  const J = JSON.stringify, byId = (l) => new Map((l || []).map((x) => [x.id, x]));
  const first = (x, y, keys) => keys.find((k) => J(x[k]) !== J(y[k]));
  const ovName = (o) => (o.kind === 'text' ? T('نص', 'text') : o.kind === 'image' ? T('صورة', 'picture') : o.kind === 'video' ? T('فيديو فوق الفيديو', 'video on top') : isCover(o) ? T('تغطية', 'cover') : T('ملصق', 'sticker'));
  const move = T('الحركة مع الوقت', 'Movement over time');
  if (J(b.segments) !== J(a.segments)) {
    const B = byId(b.segments), A = byId(a.segments);
    const added = a.segments.filter((x) => !B.has(x.id)), gone = b.segments.filter((x) => !A.has(x.id));
    const ups = (P) => P.overlays.filter((o) => o.kind === 'video' && o.vt).length;
    if ((gone.length && !added.length && ups(a) > ups(b)) || (added.length === 1 && !gone.length && ups(a) < ups(b))) return T('نقلت فيديو لتراك ثاني', 'Moved a video to another track');
    if (added.length && gone.length) return T('قصيت جزء من الفيديو', 'Cut part of the video');
    if (added.length === 1) {
      const n = added[0];
      if (a.segments.some((x) => x !== n && B.has(x.id) && (x.src || '') === (n.src || '') && Math.abs(x.out - n.in) < 0.002 && B.get(x.id).out > x.out + 0.001)) return T('قصيت قطعة لنصين', 'Split a piece');
      return n.src && !(b.media || []).some((m) => m.file === n.src) ? T('أضفت فيديو', 'Added a video') : T('أضفت قطعة فيديو', 'Added a video piece');
    }
    if (added.length) return T('أضفت قطع فيديو', 'Added video pieces');
    if (gone.length) return gone.length > 1 ? T('حذفت قطع فيديو', 'Deleted video pieces') : T('حذفت قطعة فيديو', 'Deleted a video piece');
    if (J(b.segments.map((x) => x.id)) !== J(a.segments.map((x) => x.id))) return T('حركت قطعة فيديو', 'Moved a video piece');
    for (const x of a.segments) {
      const o = B.get(x.id); if (J(o) === J(x)) continue;
      const k = first(o, x, ['color', 'in', 'out', 'speed', 'trans', 'fade_in', 'fade_out', 'keys', 'key_lin', 'look', 'gap', 'mute']);
      if (k === 'trans') return !x.trans ? T('شلت انتقال', 'Removed a transition') : !o.trans ? T('أضفت انتقال', 'Added a transition') : T('غيرت الانتقال', 'Changed a transition');
      return ({ color: T('غيرت الألوان', 'Changed the colours'), in: T('غيرت طول قطعة', 'Trimmed a piece'), out: T('غيرت طول قطعة', 'Trimmed a piece'), speed: T('غيرت السرعة', 'Changed the speed'),
        fade_in: T('ظهور واختفاء قطعة', 'Piece fade'), fade_out: T('ظهور واختفاء قطعة', 'Piece fade'), keys: move, key_lin: move,
        look: T('شكل الصورة', 'How the picture sits'), gap: T('حركت قطعة فيديو', 'Moved a video piece'), mute: T('كتم صوت بقطعة', 'Muted in a piece') })[k] || T('عدلت قطعة فيديو', 'Edited a video piece');
    }
  }
  if (J(b.overlays) !== J(a.overlays)) {
    const B = byId(b.overlays), A = byId(a.overlays);
    const added = a.overlays.filter((x) => !B.has(x.id)), gone = b.overlays.filter((x) => !A.has(x.id));
    if (added.length) return T('أضفت ', 'Added a ') + ovName(added[0]);
    if (gone.length) return T('حذفت ', 'Deleted a ') + ovName(gone[0]);
    for (const x of a.overlays) {
      const o = B.get(x.id); if (J(o) === J(x)) continue;
      const k = first(o, x, ['text', 'color', 'speed', 'vt', 'start', 'end', 'vol', 'fade_in', 'fade_out', 'keys', 'key_lin', 'x', 'y', 'w', 'rot', 'in', 'out', 'loop', 'style']), n = ovName(x);
      if (k === 'style' && (o.style || {}).size !== (x.style || {}).size) return T('غيرت حجم ال', 'Resized the ') + n;
      return ({ text: T('كتبت بالنص', 'Edited the text'), color: T('غيرت الألوان', 'Changed the colours'), vol: T('غيرت مستوى صوت', 'Changed a sound volume'), speed: T('غيرت السرعة', 'Changed the speed'), vt: T('نقلت فيديو لتراك ثاني', 'Moved a video to another track'), fade_in: T('ظهور واختفاء قطعة', 'Piece fade'), fade_out: T('ظهور واختفاء قطعة', 'Piece fade'), start: T('غيرت وقت ال', 'Changed the time of the ') + n, end: T('غيرت وقت ال', 'Changed the time of the ') + n,
        keys: move, key_lin: move, x: T('حركت ال', 'Moved the ') + n, y: T('حركت ال', 'Moved the ') + n, w: T('غيرت حجم ال', 'Resized the ') + n,
        rot: T('لفيت ال', 'Turned the ') + n, in: T('حركة الدخول والخروج', 'In and out animation'), out: T('حركة الدخول والخروج', 'In and out animation'), loop: T('حركة مستمرة', 'Keeps moving') })[k] || T('شكل ال', 'Look of the ') + n;
    }
  }
  if (J(b.audio) !== J(a.audio)) {
    const B = byId(b.audio), A = byId(a.audio);
    if (a.audio.some((x) => !B.has(x.id))) return T('أضفت صوت', 'Added a sound');
    if (b.audio.some((x) => !A.has(x.id))) return T('حذفت صوت', 'Deleted a sound');
    for (const x of a.audio) {
      const o = B.get(x.id); if (J(o) === J(x)) continue;
      const k = first(o, x, ['link', 'start', 'track', 'in', 'len', 'volume', 'fade_in', 'fade_out']);
      return ({ link: x.link ? T('ربطت صوت بالفيديو', 'Linked a sound to the video') : T('فكيت ربط صوت', 'Unlinked a sound'), start: T('حركت صوت', 'Moved a sound'), track: T('حركت صوت', 'Moved a sound'), in: T('غيرت طول صوت', 'Trimmed a sound'), len: T('غيرت طول صوت', 'Trimmed a sound'),
        volume: T('غيرت مستوى صوت', 'Changed a sound volume'), fade_in: T('ظهور واختفاء صوت', 'Sound fade'), fade_out: T('ظهور واختفاء صوت', 'Sound fade') })[k] || T('عدلت صوت', 'Edited a sound');
    }
  }
  if (J(b.captions) !== J(a.captions)) {
    const lb = b.captions.lines || [], la = a.captions.lines || [];
    if (!lb.length && la.length) return T('سويت الترجمة', 'Made the captions');
    if (la.length > lb.length) return T('أضفت سطر ترجمة', 'Added a caption line');
    if (la.length < lb.length) return T('حذفت سطر ترجمة', 'Deleted a caption line');
    if (J(lb.map((l) => l.text)) !== J(la.map((l) => l.text))) return T('عدلت كلام الترجمة', 'Edited the captions');
    if (J(lb) !== J(la)) return T('غيرت وقت الترجمة', 'Changed caption times');
    if (b.captions.on !== a.captions.on) return a.captions.on ? T('شغلت الترجمة', 'Turned captions on') : T('طفيت الترجمة', 'Turned captions off');
    return T('شكل الترجمة', 'Caption look');
  }
  const other = [['vtracks', T('تراكات الفيديو', 'Video tracks')], ['tracks', T('المكسر وفلاتر الصوت', 'Mixer and sound filters')], ['rows', T('المكسر وفلاتر الصوت', 'Mixer and sound filters')],
    ['fade', T('ظهور واختفاء الفيديو كله', 'Whole-video fade')], ['vertical', T('الشكل الطولي', 'Vertical layout')], ['zoom', T('الزوم', 'Zoom')],
    ['markers', T('العلامات', 'Markers')], ['media', T('ملفات المشروع', 'Project files')], ['audio_tracks', T('تراكات الصوت', 'Audio tracks')], ['duck', T('توطية الموسيقى', 'Music ducking')]];
  for (const [k, n] of other) if (J(b[k]) !== J(a[k])) return n;
  return T('تعديل', 'Edit');
}
// the list of steps: click one to go back (or forward) to it
function toggleHistory(force) {
  const open = force != null ? force : !S.histOpen;
  S.histOpen = open;
  let pop = $('histPop');
  if (!open) { if (pop) pop.hidden = true; $('histBtn').classList.remove('on'); return; }
  if (!pop) {
    pop = document.createElement('div'); pop.id = 'histPop'; pop.className = 'hist-pop'; pop.setAttribute('role', 'dialog');
    document.body.appendChild(pop);
    pop.addEventListener('click', (e) => { const b = e.target.closest('[data-hist]'); if (b) histJump(+b.dataset.hist); });
    document.addEventListener('pointerdown', (e) => { if (S.histOpen && !e.target.closest('#histPop, #histBtn, #popMenu')) toggleHistory(false); });
  }
  pop.hidden = false; $('histBtn').classList.add('on');
  const r = $('histBtn').getBoundingClientRect();
  pop.style.top = (r.bottom + 6) + 'px';
  pop.style.left = Math.max(8, Math.min(window.innerWidth - 330, r.left + r.width / 2 - 160)) + 'px';
  renderHistory();
}
function renderHistory() {
  const pop = $('histPop'); if (!pop) return;
  const u = S.undo.length, r = S.redo.length, rows = [];
  const tm = (at) => (at ? new Date(at).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' }) : '');
  for (let k = u + r; k >= 0; k--) { // newest on top: steps undone (can come back), where you are, older steps
    let label, at;
    if (k === 0) label = S.histCut ? T('أقدم خطوة محفوظة', 'Oldest kept step') : T('البداية', 'Start');
    else if (k <= u) ({ label, at } = S.undo[k - 1]);
    else ({ label, at } = S.redo[r - (k - u)]);
    rows.push(`<button class="hist-row${k === u ? ' now' : ''}${k > u ? ' undone' : ''}" data-hist="${k}"><span class="hn">${esc(label)}</span>${k === u ? `<b>${T('أنت هني', 'You are here')}</b>` : ''}<i translate="no">${tm(at)}</i></button>`);
  }
  pop.innerHTML = `<div class="hist-head"><b>${T('سجل التعديلات', 'Edit history')}</b><span>${T('اضغط على أي خطوة عشان ترجع لها. اللي بعدها تقدر ترجعه بعد.', 'Click any step to go back to it. The steps after it can still come back.')}</span></div>
    <div class="hist-list">${rows.join('')}</div>`;
  const now = pop.querySelector('.hist-row.now'); if (now) now.scrollIntoView({ block: 'nearest' });
}

/* ------------------------------------------------------------ preview engine */
const V = { vids: [], ctx: null, actx: null, tracks: {}, clips: {}, duckGain: 1, raf: 0, frameReq: 0 };

function makeVideo(src) {
  const v = document.createElement('video');
  v.muted = true; v.preload = 'auto'; v.playsInline = true; v.crossOrigin = 'anonymous';
  v.style.cssText = 'position:fixed;width:2px;height:2px;opacity:0;pointer-events:none;left:0;top:0';
  v.src = src; v.dataset.url = src;
  // a new place that came while it was still on its way to the last one: show
  // this picture first, then go to the newest place (the ones between are skipped)
  const landed = () => {
    const w = v._want; v._want = null;
    if (S.playing) { requestDraw(); return; }
    if (S.P) draw();
    if (w != null && Math.abs(v.currentTime - w) > 0.02) { v._at = performance.now(); v.currentTime = w; }
  };
  v.addEventListener('seeked', landed);
  v.addEventListener('error', () => { v._want = null; const f = v.dataset.file; if (f) askMediaProxy(f, true); else if (S.clip && v.dataset.url === S.clip.src) onVideoError(); });
  v.addEventListener('loadeddata', () => { if (!v.seeking) landed(); });
  document.body.appendChild(v);
  return v;
}
// send a player to a moment of its file. While it is still on its way
// somewhere, only the newest wish is kept: starting over on every movement of
// the mouse would never show a picture.
function goTo(v, t, tol) {
  if (v.seeking && performance.now() - (v._at || 0) < 4000) { v._want = t; return; }
  v._want = null;
  if (Math.abs(v.currentTime - t) > tol) { v._at = performance.now(); v.currentTime = t; }
}
function setVideoSource(src) {
  V.vids.forEach((v) => v.remove());
  V.mainSrc = src;
  V.vids = [makeVideo(src), makeVideo(src)];
}
function onVideoError() {
  if (S.mustLight) return;
  S.mustLight = true;
  if (V.light) { lightApply(); return; }
  stageMsg(T('نجهّز نسخة معاينة خفيفة على كرت الشاشة...', 'Making a light preview copy on the graphics card...'));
  lightAsk();
}
/* the preview's quality. Heavy clips play a light copy (made once, in the
   background), saving always uses the original file:
   '' automatic: the light copy when there is one, drawn at full size
   full: the original file; half, quarter: the light copy, drawn smaller */
const VIEWS = () => [['', T('تلقائي', 'Automatic')], ['full', T('كاملة', 'Full')], ['half', T('نص', 'Half')], ['quarter', T('ربع', 'Quarter')]];
const viewQ = () => panels().view || '';
const isHeavy = (w, h, fps, codec) => w * h * (fps || 60) > 1920 * 1080 * 40 || (!!codec && codec !== 'h264');
function lightAsk() { if (S.lightAsked) return; S.lightAsked = true; S.lightPct = 0; viewBtn(); call('stProxy').catch(() => {}); }
function lightWanted() { // ask for the copies the project still needs
  if (S.trim || viewQ() === 'full') return;
  const c = S.clip; if (isHeavy(c.w, c.h, c.fps, c.codec)) lightAsk();
  for (const s of [...S.P.segments, ...S.P.overlays]) if (s.src && s.kind !== 'image') lightFor(s.src);
}
function lightFor(file) { // another video, once it is used in the project
  if (S.trim || viewQ() === 'full' || S.urls['vp:' + file] || (S.mproxy || {})[file]) return;
  const m = mediaOf(file); if (m && isHeavy(m.w, m.h, m.fps, m.codec)) askMediaProxy(file, false);
}
function lightApply() {
  const url = V.light && (S.mustLight || viewQ() !== 'full') ? V.light : S.clip.src;
  if (V.mainSrc !== url) V.mainSrc = url; // the players change over by themselves (playerFor)
  if (S.P.segments.length) { syncMedia(S.playing); requestDraw(); }
}
function setView(q) {
  panels().view = q; savePanels(); viewBtn();
  lightWanted(); lightApply(); layoutStage(); renderOverlaysAt(S.t, true);
}
function viewBtn() {
  const b = $('viewQ'); if (!b) return;
  const n = (VIEWS().find((x) => x[0] === viewQ()) || VIEWS()[0])[1], p = S.lightPct;
  b.querySelector('span').textContent = T('المعاينة: ', 'Preview: ') + n;
  b.querySelector('i').textContent = p == null ? '' : Math.round(p * 100) + '%';
  b.title = p == null ? T('جودة المعاينة وأنت تمنتج. الفيديو اللي تحفظه يطلع بالجودة الكاملة دايماً.', 'The preview’s quality while editing. The video you save always has full quality.')
    : T('نجهّز نسخة خفيفة عشان المعاينة تصير أسرع. كمّل شغلك، بتتبدل بروحها.', 'Making a light copy so the preview gets faster. Keep working, it switches by itself.');
}
function viewMenu(btn) {
  const r = btn.getBoundingClientRect(), acts = {}, items = VIEWS().map(([q, n]) => {
    acts['v' + q] = () => setView(q);
    const why = { '': T('الأفضل لأغلب الناس', 'best for most people'), full: T('المقطع الأصلي', 'the original clip'), half: T('أخف', 'lighter'), quarter: T('للمشاريع الثقيلة وايد', 'for very heavy projects') }[q];
    return mi('v' + q, `${n} (${why})`, '', '', { on: () => viewQ() === q });
  });
  popMenu(items, EN ? r.left : r.right, r.top - 190, 'view', acts);
}
function stageMsg(t) { const m = $('stageMsg'); m.hidden = !t; m.textContent = t || ''; }
/* other videos from the project's files: which file a piece plays, and a light
   preview copy when the window can't play its format */
const mediaOf = (file) => (S.P.media || []).find((m) => m.kind === 'video' && file && m.file.toLowerCase() === String(file).toLowerCase());
const mediaURL = (file) => (viewQ() !== 'full' || (S.mustM || {})[file] || !S.urls[file] ? S.urls['vp:' + file] : '') || S.urls[file] || '';
const soundURL = (file) => ((S.mustM || {})[file] ? S.urls['vp:' + file] : '') || S.urls[file] || '';
function pieceURL(s) { return s && s.src ? mediaURL(s.src) : V.mainSrc; }
// the player plays the file of piece s (switching files only when it has to)
function playerFor(v, s) {
  if (s && s.src) lightFor(s.src);
  const url = pieceURL(s); if (!url || v.dataset.url === url) return;
  v._want = null; v.src = url; v.dataset.url = url; v.dataset.file = s && s.src ? s.src : '';
}
// must: the window can't play the file itself, so there is no picture until the copy is ready
function askMediaProxy(file, must) {
  S.mproxy = S.mproxy || {}; S.mustM = S.mustM || {};
  if (must) S.mustM[file] = true;
  if (S.urls['vp:' + file]) { if (must) requestDraw(); return; }
  if (must) stageMsg(T('نجهّز نسخة معاينة خفيفة للفيديو...', 'Making a light preview copy of the video...'));
  if (S.mproxy[file]) return;
  S.mproxy[file] = true;
  call('stMediaProxy', file).catch(() => {});
}
// the sound of another video in the preview (its first sound track)
function mediaAudio(file) {
  const url = soundURL(file); if (!url) return null;
  V.mvids = V.mvids || {};
  let p = V.mvids[file];
  if (p && p.url === url) return p;
  if (p) { try { p.el.pause(); } catch {} }
  const el = new Audio(); el.preload = 'auto'; el.src = url; el.crossOrigin = 'anonymous';
  p = { el, url, gain: null };
  const ac = audioCtx();
  if (ac) { try { const src = ac.createMediaElementSource(el); p.gain = ac.createGain(); src.connect(p.gain).connect(ac.destination); } catch (e) { p.gain = null; } }
  V.mvids[file] = p;
  return p;
}
// which sound of another video plays on a track (same rule as the saving):
// the same stream as the opened clip when it has it, else its only sound on the first heard track
function mediaStreamOf(m, k) {
  const t = S.P.tracks[k]; if (!m || !t) return -1;
  if ((m.audio || 0) > t.stream && (m.audio || 0) > 1) return t.stream;
  const first = S.P.tracks.findIndex((x) => !x.mute && x.volume > 0);
  return k === first && (m.audio || 0) > 0 ? 0 : -1;
}

function audioCtx() {
  if (!V.actx) { try { V.actx = new AudioContext(); } catch (e) { V.actx = null; } }
  return V.actx;
}
// one audio element per recorded source, with a gain (up to 200 %)
function trackPlayer(k) {
  const url = S.media.audio[k];
  if (!url) return null;
  let p = V.tracks[k];
  if (p && p.url === url) return p;
  const el = new Audio(); el.preload = 'auto'; el.src = url; el.crossOrigin = 'anonymous';
  p = { el, url, gain: null, an: null };
  const ac = audioCtx();
  if (ac) { try { const src = ac.createMediaElementSource(el); p.gain = ac.createGain(); src.connect(p.gain).connect(ac.destination); p.an = meterNode(ac, p.gain); } catch (e) { p.gain = null; } }
  V.tracks[k] = p;
  return p;
}
function clipPlayer(a) {
  const url = S.urls[a.file];
  if (!url) return null;
  let p = V.clips[a.id];
  if (p && p.url === url) return p;
  const el = new Audio(); el.preload = 'auto'; el.src = url; el.crossOrigin = 'anonymous';
  p = { el, url, gain: null, an: null };
  const ac = audioCtx();
  if (ac) { try { const src = ac.createMediaElementSource(el); p.gain = ac.createGain(); src.connect(p.gain).connect(ac.destination); p.an = meterNode(ac, p.gain); } catch (e) { p.gain = null; } }
  V.clips[a.id] = p;
  return p;
}
// the level meters on the mixer listen after each sound's volume
function meterNode(ac, from) { const an = ac.createAnalyser(); an.fftSize = 512; from.connect(an); return an; }
function setGain(p, g) { if (p.gain) p.gain.gain.value = g; else p.el.volume = clamp(g, 0, 1); }

function frameSize() {
  const P = S.P;
  if (P.vertical.on) return { w: 1080, h: 1920 };
  return { w: S.clip.w, h: S.clip.h };
}
function layoutStage() {
  const stage = S.trim ? $('trimStage') : $('stage');
  const r = stage.getBoundingClientRect();
  const fs = frameSize(), pad = 24;
  const sc = Math.min((r.width - pad) / fs.w, (r.height - pad) / fs.h);
  const w = Math.max(40, Math.floor(fs.w * sc)), h = Math.max(40, Math.floor(fs.h * sc));
  const cv = $('view');
  const dpr = (window.devicePixelRatio || 1) * (S.trim ? 1 : { half: 0.5, quarter: 0.25 }[viewQ()] || 1);
  cv.width = Math.round(w * dpr); cv.height = Math.round(h * dpr);
  cv.style.width = w + 'px'; cv.style.height = h + 'px';
  if (cv.parentElement !== stage) stage.prepend(cv);
  const cr = cv.getBoundingClientRect(), sr = stage.getBoundingClientRect();
  for (const id of ['ovLayer', 'capLayer', 'rectLayer']) {
    const l = $(id); if (!l) continue;
    if (l.parentElement !== stage) stage.appendChild(l);
    Object.assign(l.style, { left: cr.left - sr.left + 'px', top: cr.top - sr.top + 'px', width: w + 'px', height: h + 'px' });
  }
  S.view = { w, h, dpr };
  requestDraw();
}

// the zoom window at a source moment (full frame when not zoomed)
function zoomWin(src) {
  const W = S.clip.w, H = S.clip.h;
  for (const p of S.zoomParts) {
    if (src < p.from || src >= p.to || !p.keys.length) continue;
    const k = p.keys;
    let j = 0; while (j + 1 < k.length && k[j + 1].t <= src) j++;
    const a = k[j], b = k[Math.min(j + 1, k.length - 1)], f = b.t > a.t ? clamp((src - a.t) / (b.t - a.t), 0, 1) : 0;
    const l = (x, y) => x + (y - x) * f;
    return { x0: l(a.x0, b.x0), y0: l(a.y0, b.y0), x1: l(a.x1, b.x1), y1: l(a.y1, b.y1) };
  }
  return { x0: 0, y0: 0, x1: W, y1: H };
}
// a piece from another video, or with its own look (size, place, turn), is
// first made into a frame-shaped picture; the rest (9:16) works on that
const pieceCvs = [document.createElement('canvas'), document.createElement('canvas')];
function pieceImg(s, vid, src, slot) {
  const raw = s && S12.pick === s.id, ky = raw ? null : bgKeyOf(s), plain = !s || (!s.src && !s.look && !hasKeys(s) && !ky), ready = vid && vid.readyState >= 2 && vid.videoWidth;
  if (ready && s && !raw && (s.color || ky)) vid = gradeImg(vid, vid.videoWidth, vid.videoHeight, keyColor(s), 1600, ky) || vid;
  if (plain) return [vid, src];
  if (!ready) return [null, -1];
  const PW = Math.min(1280, S.clip.w), PH = Math.max(2, Math.round(PW * S.clip.h / S.clip.w));
  const cv = pieceCvs[slot || 0];
  if (cv.width !== PW || cv.height !== PH) { cv.width = PW; cv.height = PH; }
  const c = cv.getContext('2d');
  if (ky) keyBehind(c, s.key, PW, PH); else { c.fillStyle = '#000'; c.fillRect(0, 0, PW, PH); }
  const vw = vid.videoWidth || vid.width, vh = vid.videoHeight || vid.height;
  let sx = 0, sy = 0, sw = vw, sh = vh, nw, nh;
  if (!s.src) { // the opened clip: its zoom first, then the look
    const z = zoomWin(src), kx = vw / S.clip.w, ky = vh / S.clip.h;
    sx = z.x0 * kx; sy = z.y0 * ky; sw = (z.x1 - z.x0) * kx; sh = (z.y1 - z.y0) * ky; nw = S.clip.w; nh = S.clip.h;
  } else { const m = mediaOf(s.src) || {}; nw = m.w || vw; nh = m.h || vh; }
  const L = pieceLook(s), f = (L.fit === 'fill' ? Math.max : Math.min)(S.clip.w / nw, S.clip.h / nh) * (L.scale || 1), k = PW / S.clip.w;
  const w = nw * f * k, h = nh * f * k;
  c.save(); c.translate(PW / 2 + (L.x || 0) * PW, PH / 2 + (L.y || 0) * PH); c.rotate((L.rot || 0) * Math.PI / 180);
  c.drawImage(vid, sx, sy, sw, sh, -w / 2, -h / 2, w, h); c.restore();
  return [cv, -1];
}
function drawPiece(ctx, j, vid, src, cw, ch) {
  const [im, zs] = pieceImg(S.P.segments[j], vid, src, j % 2);
  return drawSource(ctx, im, zs, cw, ch);
}
// draws one source frame (with zoom and the 9:16 layout) into ctx
function drawSource(ctx, vid, src, cw, ch) {
  const isCv = vid instanceof HTMLCanvasElement;
  if (!vid || (!isCv && vid.readyState < 2)) return false;
  const vw = isCv ? vid.width : (vid.videoWidth || S.clip.w), vh = isCv ? vid.height : (vid.videoHeight || S.clip.h);
  const kx = vw / S.clip.w, ky = vh / S.clip.h; // a proxy may be smaller
  const z = zoomWin(src);
  // rect in the zoomed frame -> rect in the video element
  const map = (x, y, w, h) => {
    const sx = (z.x1 - z.x0) / S.clip.w, sy = (z.y1 - z.y0) / S.clip.h;
    return [(z.x0 + x * sx) * kx, (z.y0 + y * sy) * ky, w * sx * kx, h * sy * ky];
  };
  const V9 = S.P.vertical;
  if (!V9.on) { ctx.drawImage(vid, ...map(0, 0, S.clip.w, S.clip.h), 0, 0, cw, ch); return true; }
  const sw = S.clip.w, sh = S.clip.h;
  const game = V9.game || { x: sw / 4, y: 0, w: sw / 2, h: sh };
  const gcx = game.x + game.w / 2, gcy = game.y + game.h / 2;
  const around = (aspect) => {
    let h = sh, w = h * aspect; if (w > sw) { w = sw; h = w / aspect; }
    return [clamp(gcx - w / 2, 0, sw - w), clamp(gcy - h / 2, 0, sh - h), w, h];
  };
  if (V9.layout === 'split' && V9.cam) {
    const c = V9.cam, camH = Math.min(cw * c.h / c.w, ch * 0.42);
    ctx.drawImage(vid, ...map(c.x, c.y, c.w, c.h), 0, 0, cw, camH);
    ctx.drawImage(vid, ...map(...around(cw / (ch - camH))), 0, camH, cw, ch - camH);
  } else if (V9.layout === 'crop') {
    ctx.drawImage(vid, ...map(...around(cw / ch)), 0, 0, cw, ch);
  } else {
    const sc = Math.max(cw / sw, ch / sh), bw = sw * sc, bh = sh * sc;
    ctx.save(); ctx.filter = `blur(${Math.round(cw / 45)}px) brightness(0.92)`;
    ctx.drawImage(vid, ...map(0, 0, sw, sh), (cw - bw) / 2, (ch - bh) / 2, bw, bh); ctx.restore();
    const fh = cw * sh / sw;
    ctx.drawImage(vid, ...map(0, 0, sw, sh), 0, (ch - fh) / 2, cw, fh);
  }
  return true;
}
const tmpCanvas = document.createElement('canvas');
// the whole video's own fade at output time t (1 = nothing faded)
function edgeK(t, what) {
  const f = S.P && S.P.fade; if (!f || (!f.in && !f.out) || f['no_' + what]) return 1;
  let k = 1;
  if (f.in > 0) k = Math.min(k, t / f.in);
  if (f.out > 0) k = Math.min(k, (outDur() - t) / f.out);
  return clamp(k, 0, 1);
}
function draw() {
  V.frameReq = 0;
  if (!S.view || !S.P) return;
  const veil = $('fadeVeil'); if (veil) veil.style.opacity = S.trim ? 0 : 1 - edgeK(S.t, 'picture');
  const cv = $('view'), ctx = cv.getContext('2d');
  const cw = cv.width, ch = cv.height;
  const black = () => { ctx.fillStyle = '#000'; ctx.fillRect(0, 0, cw, ch); };
  const segs = S.P.segments; if (!segs.length) { black(); return; }
  const st = starts(), t = S.t;
  const L = locate(t), i = L.i;
  if (L.gap) { black(); renderOverlaysAt(t); renderCaptionAt(t); return; } // empty time: black
  // a transition into the next piece?
  const nx = i + 1 < segs.length && segs[i + 1].trans && t >= st[i + 1] ? i + 1 : -1;
  // a player that is still on its way has no picture yet: keep the last one instead of going black
  const wait = (j) => { const v = V.vids[j % 2]; return !v || v.seeking || v.readyState < 2 || v.dataset.url !== pieceURL(segs[j]); };
  if (wait(i) || (nx >= 0 && wait(nx))) { renderOverlaysAt(t); renderCaptionAt(t); return; }
  black();
  const cur = nx >= 0 ? i : (i > 0 && segs[i].trans && t < st[i] + segs[i].trans.dur ? i : i);
  const A = V.vids[i % 2];
  if (nx < 0) {
    // inside the start of piece i that came in with a transition: draw it blended with i-1
    if (i > 0 && segs[i].trans && t < st[i] + segs[i].trans.dur) drawTrans(ctx, cw, ch, i - 1, i, (t - st[i]) / segs[i].trans.dur, t, st);
    else {
      drawPiece(ctx, i, A, L.src, cw, ch);
      const k = segFadeK(i, t, st);
      if (k < 1) { ctx.fillStyle = `rgba(0,0,0,${1 - k})`; ctx.fillRect(0, 0, cw, ch); }
    }
  } else drawTrans(ctx, cw, ch, i, nx, (t - st[nx]) / segs[nx].trans.dur, t, st);
  void cur;
  renderOverlaysAt(t);
  renderCaptionAt(t);
}
function srcAt(j, t, st) { const s = S.P.segments[j]; return s.in + clamp(t - st[j], 0, segDur(s) - 1e-3) * s.speed; }
function drawTrans(ctx, cw, ch, a, b, p, t, st) {
  const va = V.vids[a % 2], vb = V.vids[b % 2], sa = srcAt(a, t, st), sb = srcAt(b, t, st);
  paintTrans(ctx, cw, ch, S.P.segments[b].trans.type, p,
    (c) => drawPiece(c, a, va, sa, cw, ch), (c) => drawPiece(c, b, vb, sb, cw, ch));
}
/* transitions: drawn by the same rules as FFmpeg's xfade, so the preview looks
   like the saved video. P is xfade's progress (1 at the start, 0 at the end);
   A and B paint the outgoing and incoming picture over the whole canvas. */
const ss = (e0, e1, x) => { const t = clamp((x - e0) / (e1 - e0), 0, 1); return t * t * (3 - 2 * t); };
const fract = (v) => v - Math.floor(v);
const frand = (x, y) => fract(Math.sin(x * 12.9898 + y * 78.233) * 43758.545);
const trLayer = document.createElement('canvas'), trMask = document.createElement('canvas'), trSmall = document.createElement('canvas');
function trFit(c, w, h) { if (c.width !== w || c.height !== h) { c.width = w; c.height = h; } return c.getContext('2d'); }
// paint into the spare canvas and give it back
function trPaint(cw, ch, paint, filter) {
  const c = trFit(trLayer, cw, ch);
  c.save(); c.globalCompositeOperation = 'source-over'; c.globalAlpha = 1; c.filter = 'none';
  c.fillStyle = '#000'; c.fillRect(0, 0, cw, ch); paint(c); c.restore();
  return trLayer;
}
// add a picture on top, scaled by k (light adds up, like xfade's sums)
function trAdd(ctx, cw, ch, paint, k, filter) {
  if (k <= 0.002) return;
  const l = trPaint(cw, ch, paint);
  ctx.save(); ctx.globalCompositeOperation = 'lighter'; ctx.globalAlpha = Math.min(1, k); if (filter) ctx.filter = filter;
  ctx.drawImage(l, 0, 0); ctx.restore();
}
function trAddColor(ctx, cw, ch, color, k) {
  if (k <= 0.002) return;
  ctx.save(); ctx.globalCompositeOperation = 'lighter'; ctx.globalAlpha = Math.min(1, k); ctx.fillStyle = color; ctx.fillRect(0, 0, cw, ch); ctx.restore();
}
// B over A through a per-pixel weight (worked out on a smaller grid)
function trMasked(ctx, cw, ch, P, fn, A, B) {
  A(ctx);
  const mw = Math.min(cw, 384), mh = Math.max(1, Math.round(mw * ch / cw));
  const mc = trFit(trMask, mw, mh), img = mc.createImageData(mw, mh), d = img.data;
  const kx = cw / mw, ky = ch / mh;
  for (let y = 0, i = 0; y < mh; y++) {
    const fy = (y + 0.5) * ky;
    for (let x = 0; x < mw; x++, i += 4) { d[i] = d[i + 1] = d[i + 2] = 255; d[i + 3] = 255 * clamp(fn((x + 0.5) * kx, fy, cw, ch, P), 0, 1); }
  }
  mc.putImageData(img, 0, 0);
  const l = trPaint(cw, ch, B), lc = trLayer.getContext('2d');
  lc.save(); lc.globalCompositeOperation = 'destination-in'; lc.imageSmoothingEnabled = true; lc.drawImage(trMask, 0, 0, cw, ch); lc.restore();
  ctx.drawImage(l, 0, 0);
}
function trShift(ctx, paint, dx, dy) { ctx.save(); ctx.translate(dx, dy); paint(ctx); ctx.restore(); }
const geo = (f) => ({ d: f });
const msk = (f) => ({ m: f });
const smooth = (f) => msk((x, y, W, H, P) => ss(0, 1, f(x, y, W, H) - 2 * P + 1)); // B weight = smoothstep(1 + f - 2P)
const slice = (f) => msk((x, y, W, H, P) => { const v = f(x, y, W, H); return ss(-0.5, 0, v - P * 1.5) <= fract(10 * v) ? 0 : 1; });
const TR = {
  fade: { d: (ctx, cw, ch, P, A, B) => { trAdd(ctx, cw, ch, A, P); trAdd(ctx, cw, ch, B, 1 - P); } },
  dissolve: msk((x, y, W, H, P) => (frand(Math.floor(x), Math.floor(y)) * 2 + P * 2 - 1.5 >= 0.5 ? 0 : 1)),
  fadeblack: { d: (ctx, cw, ch, P, A, B) => { const s1 = ss(0.8, 1, P), s2 = ss(0.2, 1, P); trAdd(ctx, cw, ch, A, P * s1); trAdd(ctx, cw, ch, B, (1 - P) * (1 - s2)); } },
  fadewhite: { d: (ctx, cw, ch, P, A, B) => { const s1 = ss(0.8, 1, P), s2 = ss(0.2, 1, P); trAdd(ctx, cw, ch, A, P * s1); trAdd(ctx, cw, ch, B, (1 - P) * (1 - s2)); trAddColor(ctx, cw, ch, '#fff', P * (1 - s1) + (1 - P) * s2); } },
  fadegrays: { d: (ctx, cw, ch, P, A, B) => { const s1 = ss(0.8, 1, P), s2 = ss(0.2, 1, P); trAdd(ctx, cw, ch, A, P * s1); trAdd(ctx, cw, ch, A, P * (1 - s1), 'grayscale(1)'); trAdd(ctx, cw, ch, B, (1 - P) * s2, 'grayscale(1)'); trAdd(ctx, cw, ch, B, (1 - P) * (1 - s2)); } },
  hblur: { d: (ctx, cw, ch, P, A, B) => {
    const mix = (c) => { trAdd(c, cw, ch, A, P); trAdd(c, cw, ch, B, 1 - P); };
    const prog = P <= 0.5 ? P * 2 : (1 - P) * 2, size = 1 + (cw / 2) * prog;
    const sw = Math.max(1, Math.round(cw / size)), sc = trFit(trSmall, sw, ch);
    const tmp = document.createElement('canvas'); tmp.width = cw; tmp.height = ch; const tc = tmp.getContext('2d'); tc.fillStyle = '#000'; tc.fillRect(0, 0, cw, ch); mix(tc);
    sc.imageSmoothingEnabled = true; sc.imageSmoothingQuality = 'high'; sc.drawImage(tmp, 0, 0, sw, ch);
    ctx.imageSmoothingEnabled = true; ctx.drawImage(trSmall, 0, 0, cw, ch);
  } },
  wipeleft: msk((x, y, W, H, P) => (x > W * P ? 1 : 0)),
  wiperight: msk((x, y, W, H, P) => (x > W * (1 - P) ? 0 : 1)),
  wipeup: msk((x, y, W, H, P) => (y > H * P ? 1 : 0)),
  wipedown: msk((x, y, W, H, P) => (y > H * (1 - P) ? 0 : 1)),
  wipetl: msk((x, y, W, H, P) => (x <= W * P && y <= H * P ? 0 : 1)),
  wipetr: msk((x, y, W, H, P) => (x > W * (1 - P) && y <= H * P ? 0 : 1)),
  wipebl: msk((x, y, W, H, P) => (x <= W * P && y > H * (1 - P) ? 0 : 1)),
  wipebr: msk((x, y, W, H, P) => (x > W * (1 - P) && y > H * (1 - P) ? 0 : 1)),
  diagtl: smooth((x, y, W, H) => (x / W) * (y / H)),
  diagtr: smooth((x, y, W, H) => ((W - 1 - x) / W) * (y / H)),
  diagbl: smooth((x, y, W, H) => (x / W) * ((H - 1 - y) / H)),
  diagbr: smooth((x, y, W, H) => ((W - 1 - x) / W) * ((H - 1 - y) / H)),
  radial: msk((x, y, W, H, P) => ss(0, 1, Math.atan2(x - W / 2, y - H / 2) - (P - 0.5) * (Math.PI * 2.5))),
  slide: geo((ctx, cw, ch, P, A, B) => { trShift(ctx, A, -cw * (1 - P), 0); trShift(ctx, B, cw * P, 0); }),
  slideright: geo((ctx, cw, ch, P, A, B) => { trShift(ctx, A, cw * (1 - P), 0); trShift(ctx, B, -cw * P, 0); }),
  slideup: geo((ctx, cw, ch, P, A, B) => { trShift(ctx, A, 0, -ch * (1 - P)); trShift(ctx, B, 0, ch * P); }),
  slidedown: geo((ctx, cw, ch, P, A, B) => { trShift(ctx, A, 0, ch * (1 - P)); trShift(ctx, B, 0, -ch * P); }),
  whip: smooth((x, y, W) => x / W), // FFmpeg's smoothleft
  smoothright: smooth((x, y, W) => (W - 1 - x) / W),
  smoothup: smooth((x, y, W, H) => y / H),
  smoothdown: smooth((x, y, W, H) => (H - 1 - y) / H),
  coverleft: geo((ctx, cw, ch, P, A, B) => { A(ctx); trShift(ctx, B, cw * P, 0); }),
  coverright: geo((ctx, cw, ch, P, A, B) => { A(ctx); trShift(ctx, B, -cw * P, 0); }),
  coverup: geo((ctx, cw, ch, P, A, B) => { A(ctx); trShift(ctx, B, 0, ch * P); }),
  coverdown: geo((ctx, cw, ch, P, A, B) => { A(ctx); trShift(ctx, B, 0, -ch * P); }),
  revealleft: geo((ctx, cw, ch, P, A, B) => { B(ctx); trShift(ctx, A, -cw * (1 - P), 0); }),
  revealright: geo((ctx, cw, ch, P, A, B) => { B(ctx); trShift(ctx, A, cw * (1 - P), 0); }),
  revealup: geo((ctx, cw, ch, P, A, B) => { B(ctx); trShift(ctx, A, 0, -ch * (1 - P)); }),
  revealdown: geo((ctx, cw, ch, P, A, B) => { B(ctx); trShift(ctx, A, 0, ch * (1 - P)); }),
  zoom: { d: (ctx, cw, ch, P, A, B) => { // FFmpeg's zoomin: dive into the middle of A, then fade to B
    B(ctx);
    const k = 1 / Math.max(ss(0.5, 1, P), 1 / 60), a = ss(0, 0.5, P);
    if (a <= 0.002) return;
    ctx.save(); ctx.globalAlpha = a; ctx.translate(cw / 2, ch / 2); ctx.scale(k, k); ctx.translate(-cw / 2, -ch / 2); A(ctx); ctx.restore();
  } },
  circleopen: msk((x, y, W, H, P) => 1 - ss(0, 1, Math.hypot(x - W / 2, y - H / 2) / Math.hypot(W / 2, H / 2) + (P - 0.5) * 3)),
  circleclose: msk((x, y, W, H, P) => 1 - ss(0, 1, 1 - Math.hypot(x - W / 2, y - H / 2) / Math.hypot(W / 2, H / 2) + (P - 0.5) * 3)),
  circlecrop: { d: (ctx, cw, ch, P, A, B) => {
    const z = Math.pow(2 * Math.abs(P - 0.5), 3) * Math.hypot(cw / 2, ch / 2);
    ctx.save(); ctx.beginPath(); ctx.arc(cw / 2, ch / 2, Math.max(0, z), 0, Math.PI * 2); ctx.clip(); (P < 0.5 ? B : A)(ctx); ctx.restore();
  } },
  vertopen: smooth((x, y, W) => 1 - Math.abs(x - W / 2) / (W / 2)),
  vertclose: smooth((x, y, W) => Math.abs(x - W / 2) / (W / 2)),
  horzopen: smooth((x, y, W, H) => 1 - Math.abs(y - H / 2) / (H / 2)),
  horzclose: smooth((x, y, W, H) => Math.abs(y - H / 2) / (H / 2)),
  squeezeh: geo((ctx, cw, ch, P, A, B) => { B(ctx); if (P <= 0.001) return; ctx.save(); ctx.translate(0, ch * (0.5 - P / 2)); ctx.scale(1, P); A(ctx); ctx.restore(); }),
  squeezev: geo((ctx, cw, ch, P, A, B) => { B(ctx); if (P <= 0.001) return; ctx.save(); ctx.translate(cw * (0.5 - P / 2), 0); ctx.scale(P, 1); A(ctx); ctx.restore(); }),
  glitch: { d: (ctx, cw, ch, P, A, B) => { // FFmpeg's pixelize: bigger blocks to the middle, cross-fading
    const dist = Math.ceil(Math.min(P, 1 - P) * 50) / 50, sq = 2 * dist * Math.min(cw, ch) / 20;
    const tmp = document.createElement('canvas'); tmp.width = cw; tmp.height = ch; const tc = tmp.getContext('2d');
    tc.fillStyle = '#000'; tc.fillRect(0, 0, cw, ch); trAdd(tc, cw, ch, A, P); trAdd(tc, cw, ch, B, 1 - P);
    if (sq < 1) { ctx.drawImage(tmp, 0, 0); return; }
    const sw = Math.max(1, Math.round(cw / sq)), sh = Math.max(1, Math.round(ch / sq)), sc = trFit(trSmall, sw, sh);
    sc.imageSmoothingEnabled = true; sc.drawImage(tmp, 0, 0, sw, sh);
    ctx.save(); ctx.imageSmoothingEnabled = false; ctx.drawImage(trSmall, 0, 0, cw, ch); ctx.restore();
  } },
  hlslice: slice((x, y, W) => x / W),
  hrslice: slice((x, y, W) => (W - 1 - x) / W),
  vuslice: slice((x, y, W, H) => y / H),
  vdslice: slice((x, y, W, H) => (H - 1 - y) / H),
};
function paintTrans(ctx, cw, ch, type, p, A, B) {
  const P = 1 - clamp(p, 0, 1), d = TR[type] || TR.fade;
  ctx.save(); ctx.fillStyle = '#000'; ctx.fillRect(0, 0, cw, ch);
  if (d.m) trMasked(ctx, cw, ch, P, d.m, A, B); else d.d(ctx, cw, ch, P, A, B);
  ctx.restore();
}
function requestDraw() { if (!V.frameReq) V.frameReq = requestAnimationFrame(draw); }

/* syncing the hidden players with the output clock */
function syncMedia(playing) {
  const segs = S.P.segments; if (!segs.length) return;
  const st = starts(), t = S.t;
  syncPips(playing);
  const active = new Set();
  const L = locate(t);
  if (L.gap) { // empty time: pictures wait at the next piece, the recorded sound stops
    const nx = st[L.i] > t ? L.i : L.i + 1;
    V.vids.forEach((v, slot) => {
      if (!v.paused) v.pause();
      if (nx < segs.length && nx % 2 === slot) { playerFor(v, segs[nx]); goTo(v, segs[nx].in, 0.05); }
    });
    for (const f in V.mvids || {}) { const p = V.mvids[f]; if (!p.el.paused) p.el.pause(); }
    S.P.tracks.forEach((tr, k) => { const p = trackPlayer(k); if (p && !p.el.paused) p.el.pause(); });
  } else active.add(L.i);
  if (L.i + 1 < segs.length && segs[L.i + 1].trans && t >= st[L.i + 1]) active.add(L.i + 1);
  if (L.i > 0 && segs[L.i].trans && t < st[L.i] + segs[L.i].trans.dur) active.add(L.i - 1);
  // preload the next piece in the free player
  const next = L.i + 1;
  if (!L.gap) V.vids.forEach((v, slot) => {
    let j = [...active].find((x) => x % 2 === slot);
    if (j === undefined) {
      if (next < segs.length && next % 2 === slot) { playerFor(v, segs[next]); if (!v.paused) v.pause(); goTo(v, segs[next].in, 0.05); }
      else if (!v.paused) v.pause();
      return;
    }
    const s = segs[j], want = srcAt(j, t, st);
    playerFor(v, s);
    v.playbackRate = s.speed;
    if (playing) {
      goTo(v, want, 0.3);
      if (v.paused) v.play().catch(() => {});
    } else {
      if (!v.paused) v.pause();
      goTo(v, want, 0.02);
    }
  });
  // sound: each recorded source follows the main piece (the newer one after half a transition)
  let main = L.i;
  if (L.i + 1 < segs.length && segs[L.i + 1].trans && t >= st[L.i + 1] + segs[L.i + 1].trans.dur / 2) main = L.i + 1;
  const ms = segs[main], msrc = srcAt(main, t, st);
  // another video's piece: its own sound instead of the opened clip's tracks
  const mfile = !L.gap && ms.src ? ms.src : '';
  for (const f in V.mvids || {}) { const p = V.mvids[f]; if (f !== mfile && !p.el.paused) p.el.pause(); }
  if (mfile) {
    S.P.tracks.forEach((tr, k) => { const p = trackPlayer(k); if (p && !p.el.paused) p.el.pause(); });
    const m = mediaOf(mfile), k0 = S.P.tracks.findIndex((x) => !x.mute && x.volume > 0), p = m && m.audio ? mediaAudio(mfile) : null;
    if (p && k0 >= 0) {
      const tr = S.P.tracks[k0];
      let g = (ms.mute || []).includes(k0) ? 0 : tr.volume / 100 * segFadeK(main, t, st) * edgeK(t, 'sound');
      if (S.solo.size && !S.solo.has('t' + k0)) g = 0;
      setGain(p, g); p.el.playbackRate = ms.speed;
      if (playing) { if (Math.abs(p.el.currentTime - msrc) > 0.25) p.el.currentTime = msrc; if (p.el.paused) p.el.play().catch(() => {}); }
      else if (!p.el.paused) p.el.pause();
    }
  }
  if (!L.gap && !mfile) S.P.tracks.forEach((tr, k) => {
    const p = trackPlayer(k); if (!p) return;
    let g = tr.mute || (ms.mute || []).includes(k) ? 0 : tr.volume / 100 * segFadeK(main, t, st) * edgeK(t, 'sound');
    if (S.solo.size && !S.solo.has('t' + k)) g = 0; // solo: only the chosen channels are heard (preview only)
    setGain(p, g);
    p.el.playbackRate = ms.speed;
    if (playing) { if (Math.abs(p.el.currentTime - msrc) > 0.25) p.el.currentTime = msrc; if (p.el.paused) p.el.play().catch(() => {}); }
    else if (!p.el.paused) p.el.pause();
  });
  // music ducks while the mic speaks (from the mic's waveform)
  const mic = S.P.tracks.findIndex((x) => x.kind === 'mic');
  let duck = 1;
  if (mic >= 0 && S.P.duck > 0 && S.waves[mic]) {
    const w = S.waves[mic], idx = Math.floor(msrc * 50);
    let loud = false; for (let q = idx - 10; q <= idx + 5; q++) if (w[q] > 70) loud = true;
    duck = loud ? 1 - S.P.duck / 100 : 1;
  }
  V.duckGain += (duck - V.duckGain) * 0.25;
  for (const a of S.P.audio) {
    const p = clipPlayer(a); if (!p) continue;
    const local = t - a.start;
    if (playing && local >= 0 && local < a.len) {
      let g = a.volume / 100;
      if (a.fade_in > 0) g *= clamp(local / a.fade_in, 0, 1);
      if (a.fade_out > 0) g *= clamp((a.len - local) / a.fade_out, 0, 1);
      if (a.kind === 'music') g *= V.duckGain;
      g *= edgeK(t, 'sound');
      const row = rowOf(a);
      g *= row.mute ? 0 : row.volume / 100;
      if (S.solo.size && !S.solo.has('r' + (a.track || 0))) g = 0;
      setGain(p, g);
      const want = a.in + local;
      if (Math.abs(p.el.currentTime - want) > 0.3) p.el.currentTime = want;
      if (p.el.paused) p.el.play().catch(() => {});
    } else if (!p.el.paused) p.el.pause();
  }
}
function tick() {
  V.raf = 0;
  if (!S.playing) return;
  const now = performance.now();
  S.t = S.clockT + (now - S.clock) / 1000;
  const end = S.trim ? S.trimOut : outDur();
  if (S.t >= end) { S.t = end; pause(); updateTime(); return; }
  syncMedia(true);
  draw();
  updateTime();
  mixMeters();
  V.raf = requestAnimationFrame(tick);
}
function play() {
  if (S.playing) return;
  const ac = audioCtx(); if (ac && ac.state === 'suspended') ac.resume();
  const end = S.trim ? S.trimOut : outDur();
  if (S.t >= end - 0.05) S.t = S.trim ? S.trimIn : 0;
  S.playing = true; S.clock = performance.now(); S.clockT = S.t;
  setPlayIcon(true);
  syncMedia(true);
  V.raf = requestAnimationFrame(tick);
}
function pause() {
  S.playing = false; setPlayIcon(false);
  syncMedia(false); requestDraw(); mixMeters(true);
}
function togglePlay() { if (S.playing) pause(); else play(); }
function setPlayIcon(on) {
  for (const id of ['playBtn', 'trimPlay']) { const b = $(id); if (b) b.innerHTML = `<svg><use href="#i-${on ? 'pause' : 'play'}"/></svg>`; }
}
function seek(t) {
  const end = S.trim ? S.clip.duration : outDur();
  S.t = clamp(t, 0, Math.max(0, end - 0.001));
  if (S.playing) { S.clock = performance.now(); S.clockT = S.t; }
  syncMedia(S.playing);
  requestDraw(); updateTime();
  if (!S.trim) { keysRefresh(); viewSoon(); }
}
function stepFrame(d) { if (S.playing) pause(); seek(S.t + d / (S.clip.fps || 60)); }
function updateTime() {
  if (S.trim) { $('trimNow').textContent = fmt(S.t); renderTrimHead(); return; }
  $('tcNow').textContent = fmt(S.t);
  $('tcTotal').textContent = '/ ' + fmt(outDur(), false);
  const L = locate(S.t);
  const ls = S.P.segments[L.i];
  $('tcSrc').textContent = L.gap ? T('فراغ', 'Gap') : ls && ls.src ? `${(mediaOf(ls.src) || {}).name || T('فيديو', 'Video')}: ${fmt(L.src)}` : T('بالمقطع الأصلي: ', 'In the original: ') + fmt(L.src);
  const ph = $('playhead'); if (ph) ph.style.left = S.t * S.px + 'px';
  if (S.rail === 'color' && !S.playing) colorThumbsSoon(); if (S.rail === 'green' && !S.playing) greenFollow();
  if (S.playing) { const sc = $('tlScroll'), x = S.t * S.px; if (x > sc.scrollLeft + sc.clientWidth - 60 || x < sc.scrollLeft) sc.scrollLeft = x - 80; }
}

/* ------------------------------------------------------------ text, stickers, pictures */
// [family, name, kind (ar: Arabic and English, en: English only, win: Windows' own, me: the owner's), file]
const FONTS = [...(window.FONT_PACK || []).map(([n, f, k]) => [n, n, k, f]), ...['Segoe UI', 'Segoe UI Black', 'Arial Black', 'Impact', 'Tektur', 'Tahoma', 'Sakkal Majalla', 'Arabic Typesetting', 'Comic Sans MS'].map((n) => [n, n, 'win'])];
{ // the browser reads a font file only when something is written with it
  const st = document.createElement('style');
  st.textContent = (window.FONT_PACK || []).map(([n, f, k, latin]) => (k === 'ar' ? `@font-face{font-family:"${n}";src:url(f/font-${f}.arabic) format("woff2");font-weight:1 1000;unicode-range:U+0600-06FF,U+0750-077F,U+0870-08FF,U+FB50-FDFF,U+FE70-FEFF}` : '')
    + (latin ? `@font-face{font-family:"${n}";src:url(f/font-${f}.latin) format("woff2");font-weight:1 1000;unicode-range:U+0000-05FF,U+1E00-20CF}` : '')).join('\n');
  document.head.appendChild(st);
}
// text looks: the starting point; everything can be changed afterwards
const TEMPLATES = [
  { id: 'classic', in: 'pop', ar: 'كلاسيك', en: 'Classic', style: { font: 'Segoe UI Black', size: 0.075, color: '#ffffff', stroke: '#000000', sw: 0.16, shadow: true, box: '' } },
  { id: 'neon', in: 'fade', loop: 'pulse', ar: 'نيون', en: 'Neon', style: { font: 'Segoe UI Black', size: 0.08, color: '#ffe3e6', stroke: '#ff2b3f', sw: 0.05, glow: '#ff2b3f', shadow: false, box: '' } },
  { id: 'boxed', in: 'slide-right', ar: 'صندوق أحمر', en: 'Red box', style: { font: 'Segoe UI Black', size: 0.06, color: '#ffffff', stroke: '', sw: 0, shadow: false, box: '#e01426' } },
  { id: 'title', in: 'zoom', ar: 'عنوان كبير', en: 'Big title', style: { font: 'Tektur', size: 0.12, color: '#ffffff', stroke: '#e01426', sw: 0.1, shadow: true, box: '' } },
  { id: 'caption', in: 'slide-up', ar: 'شريط أسود', en: 'Black bar', style: { font: 'Segoe UI', size: 0.055, color: '#ffd23f', stroke: '', sw: 0, shadow: false, box: 'rgba(0,0,0,0.78)' } },
  { id: 'comic', in: 'drop', ar: 'كوميك', en: 'Comic', style: { font: 'Impact', size: 0.09, color: '#ffd23f', stroke: '#000000', sw: 0.2, shadow: true, box: '' } },
  // the looks people use now
  { id: 'tiktok', in: 'pop', ar: 'تيك توك', en: 'Short video', style: { font: 'Cairo', size: 0.065, color: '#111111', stroke: '', sw: 0, hl: '#ffffff' } },
  { id: 'beast', in: 'zoom', loop: 'beat', ar: 'تحدي', en: 'Challenge', style: { font: 'Lalezar', size: 0.11, color: '#ffe11a', stroke: '#000000', sw: 0.17, hs: [0.05, 0.08, '#000000'] } },
  { id: 'fire', in: 'pop', loop: 'shake', ar: 'نار', en: 'Fire', style: { font: 'Lalezar', size: 0.11, color: '#ffb300', grad: ['#fff27a', '#ff2a00'], stroke: '#3a0500', sw: 0.12, glow: '#ff5a00' } },
  { id: 'gold', in: 'zoom', ar: 'ذهب', en: 'Gold', style: { font: 'Changa', size: 0.1, color: '#ffd76a', grad: ['#fff6c8', '#c98a12'], stroke: '#4a2c00', sw: 0.06, ext: [0.1, '#6b4300'] } },
  { id: 'ice', in: 'slide-down', loop: 'float', ar: 'ثلج', en: 'Ice', style: { font: 'Changa', size: 0.095, color: '#c9f3ff', grad: ['#ffffff', '#46b7ff'], stroke: '#06305c', sw: 0.1, glow: '#58c8ff' } },
  { id: 'three', in: 'drop', ar: 'مجسّم', en: '3D', style: { font: 'Lalezar', size: 0.11, color: '#ffffff', stroke: '', sw: 0, ext: [0.17, '#e01426'], hs: [0.12, 0.24, 'rgba(0,0,0,0.45)'] } },
  { id: 'double', in: 'pop', loop: 'pulse', ar: 'حدين', en: 'Double edge', style: { font: 'Changa', size: 0.095, color: '#ffffff', stroke: '#e01426', sw: 0.12, s2: '#ffffff', sw2: 0.26 } },
  { id: 'hollow', in: 'zoom', ar: 'مفرّغ', en: 'Hollow', style: { font: 'Cairo', size: 0.11, color: 'none', stroke: '#ffffff', sw: 0.05, shadow: false } },
  { id: 'glitch', in: 'fade', loop: 'shake', ar: 'خلل', en: 'Glitch', style: { font: 'Changa', size: 0.1, color: '#ffffff', stroke: '', sw: 0, split: ['#ff0050', '#00e5ff', 0.045] } },
  { id: 'marker', in: 'words', ar: 'قلم تعليم', en: 'Highlighter', style: { font: 'Marhey', size: 0.07, color: '#16120a', stroke: '', sw: 0, hl: '#ffe94a', skew: -0.08 } },
  { id: 'royal', in: 'fade', ar: 'ملكي', en: 'Royal', style: { font: 'Aref Ruqaa', size: 0.11, color: '#ffe9b0', grad: ['#fffbe6', '#e0b04a'], stroke: '#2b1500', sw: 0.05, shadow: true } },
  { id: 'horror', in: 'zoom', loop: 'shake', ar: 'رعب', en: 'Horror', style: { font: 'Rakkas', size: 0.12, color: '#d10d1a', grad: ['#ff3b3b', '#5a0008'], stroke: '#000000', sw: 0.1, glow: '#7a0010' } },
  { id: 'fun', in: 'drop', loop: 'swing', ar: 'مرح', en: 'Fun', style: { font: 'Lemonada', size: 0.08, color: '#ffffff', stroke: '#7a2bff', sw: 0.16, hs: [0.04, 0.07, '#ffc93c'] } },
  { id: 'fast', in: 'slide-left', ar: 'سرعة', en: 'Fast', style: { font: 'Cairo', size: 0.09, color: '#ffffff', stroke: '', sw: 0, box: '#111111', skew: -0.22, grad: ['#ffffff', '#ff5566'] } },
  { id: 'candy', ar: 'حلاوة', en: 'Candy', in: 'drop', style: { font: 'Baloo Bhaijaan 2', size: 0.1, color: '#ff8fd0', grad: ['#ffd1ec', '#ff3d9a'], stroke: '#ffffff', sw: 0.12, s2: '#b3126a', sw2: 0.24 } },
  { id: 'toxic', ar: 'سام', en: 'Toxic', in: 'pop', loop: 'shake', style: { font: 'Rakkas', size: 0.115, color: '#b7ff2a', grad: ['#efff8a', '#4fbf00'], stroke: '#0c2600', sw: 0.12, glow: '#8dff00' } },
  { id: 'night', ar: 'بنفسجي مضيء', en: 'Violet glow', in: 'fade', loop: 'pulse', style: { font: 'Alexandria', size: 0.085, color: '#f0e4ff', stroke: '#9b5cff', sw: 0.05, glow: '#8a3dff' } },
  { id: 'cyan', ar: 'سماوي مضيء', en: 'Cyan glow', in: 'zoom', loop: 'pulse', style: { font: 'Readex Pro', size: 0.085, color: '#e6fdff', stroke: '#19e3ff', sw: 0.05, glow: '#00c8ff' } },
  { id: 'sunset', ar: 'غروب', en: 'Sunset', in: 'slide-up', style: { font: 'Almarai', size: 0.095, color: '#ff8a5c', grad: ['#ffd36e', '#ff2f7d'], stroke: '#2a0a26', sw: 0.09 } },
  { id: 'ocean', ar: 'بحر', en: 'Ocean', in: 'slide-right', loop: 'float', style: { font: 'Marhey', size: 0.095, color: '#7ff0e4', grad: ['#d6fff6', '#0a8fd6'], stroke: '#03304a', sw: 0.11 } },
  { id: 'silver', ar: 'فضي', en: 'Silver', in: 'zoom', style: { font: 'Changa', size: 0.1, color: '#e8edf2', grad: ['#ffffff', '#8b97a5'], stroke: '#1c232b', sw: 0.06, ext: [0.1, '#48525e'] } },
  { id: 'bronze', ar: 'نحاسي', en: 'Bronze', in: 'drop', style: { font: 'Jomhuria', size: 0.16, color: '#e9a36a', grad: ['#ffdcb8', '#9a4c17'], stroke: '#2e1300', sw: 0.05, ext: [0.07, '#5a2a0c'] } },
  { id: 'block', ar: 'مجسّم أصفر', en: 'Yellow 3D', in: 'drop', style: { font: 'Lalezar', size: 0.115, color: '#ffe11a', stroke: '#111111', sw: 0.05, ext: [0.2, '#c45a00'] } },
  { id: 'block2', ar: 'مجسّم أزرق', en: 'Blue 3D', in: 'spin', style: { font: 'Lalezar', size: 0.115, color: '#ffffff', stroke: '#04224d', sw: 0.05, ext: [0.2, '#1766e0'] } },
  { id: 'retro', ar: 'قديم', en: 'Retro', in: 'slide-left', style: { font: 'Lemonada', size: 0.085, color: '#ffe8c2', stroke: '#7a2417', sw: 0.1, hs: [0.09, 0.11, '#2aa198'] } },
  { id: 'pop2', ar: 'بوب', en: 'Pop art', in: 'pop', loop: 'beat', style: { font: 'Baloo Bhaijaan 2', size: 0.11, color: '#ffffff', stroke: '#111111', sw: 0.14, hs: [0.09, 0.1, '#ff2b8a'] } },
  { id: 'green', ar: 'أخضر الربح', en: 'Win green', in: 'zoom', loop: 'beat', style: { font: 'Alexandria', size: 0.095, color: '#2bff88', stroke: '#00331a', sw: 0.16, shadow: true } },
  { id: 'redbig', ar: 'خطر', en: 'Danger', in: 'zoom', loop: 'shake', style: { font: 'Cairo', size: 0.11, color: '#ff1f35', stroke: '#ffffff', sw: 0.13, s2: '#000000', sw2: 0.26 } },
  { id: 'blackwhite', ar: 'أبيض وأسود', en: 'Black on white', in: 'slide-up', style: { font: 'Alexandria', size: 0.075, color: '#000000', stroke: '', sw: 0, box: '#ffffff' } },
  { id: 'bluebox', ar: 'صندوق أزرق', en: 'Blue box', in: 'slide-right', style: { font: 'Almarai', size: 0.065, color: '#ffffff', stroke: '', sw: 0, box: '#1766e0' } },
  { id: 'greenbox', ar: 'صندوق أخضر', en: 'Green box', in: 'pop', style: { font: 'Almarai', size: 0.065, color: '#062414', stroke: '', sw: 0, box: '#2bff88' } },
  { id: 'purplehl', ar: 'سطور بنفسجي', en: 'Violet lines', in: 'words', style: { font: 'Tajawal', size: 0.07, color: '#ffffff', stroke: '', sw: 0, hl: '#7a2bff' } },
  { id: 'redhl', ar: 'سطور حمر', en: 'Red lines', in: 'words', style: { font: 'Tajawal', size: 0.07, color: '#ffffff', stroke: '', sw: 0, hl: '#e01426' } },
  { id: 'blackhl', ar: 'سطور سود', en: 'Black lines', in: 'type', style: { font: 'Readex Pro', size: 0.065, color: '#ffffff', stroke: '', sw: 0, hl: '#000000' } },
  { id: 'glitch2', ar: 'خلل بنفسجي', en: 'Violet glitch', in: 'fade', loop: 'shake', style: { font: 'Noto Kufi Arabic', size: 0.085, color: '#ffffff', stroke: '', sw: 0, split: ['#9b5cff', '#23ff9c', 0.05] } },
  { id: 'hollow2', ar: 'مفرّغ أحمر', en: 'Red hollow', in: 'zoom', style: { font: 'Alexandria', size: 0.11, color: 'none', stroke: '#ff2b3f', sw: 0.05, glow: '' } },
  { id: 'hollow3', ar: 'مفرّغ مجسّم', en: 'Hollow shadow', in: 'slide-left', style: { font: 'Changa', size: 0.11, color: 'none', stroke: '#ffd23f', sw: 0.05 } },
  { id: 'news', ar: 'خبر عاجل', en: 'Breaking', in: 'slide-right', loop: 'blink', style: { font: 'Noto Kufi Arabic', size: 0.06, color: '#ffffff', stroke: '', sw: 0, box: '#b80012', skew: -0.18 } },
  { id: 'story', ar: 'قصة', en: 'Story', in: 'type', style: { font: 'Amiri', size: 0.09, color: '#fff6e0', stroke: '#000000', sw: 0.05, shadow: true } },
  { id: 'diwani', ar: 'خط فخم', en: 'Calligraphy', in: 'fade', style: { font: 'Gulzar', size: 0.085, color: '#ffffff', stroke: '#000000', sw: 0.05, glow: '#d9a441' } },
  { id: 'kufi', ar: 'كوفي', en: 'Kufi', in: 'zoom', style: { font: 'Reem Kufi', size: 0.105, color: '#ffffff', stroke: '#0a0306', sw: 0.1, hs: [0.05, 0.06, '#e01426'] } },
  { id: 'hand', ar: 'خط يد', en: 'Handwriting', in: 'type', loop: 'swing', style: { font: 'Playpen Sans Arabic', size: 0.08, color: '#ffffff', stroke: '#111111', sw: 0.1 } },
  { id: 'gothic', ar: 'أسطوري', en: 'Legend', in: 'fade', loop: 'float', style: { font: 'Blaka', size: 0.13, color: '#ffd76a', grad: ['#fff1c0', '#b5651d'], stroke: '#1a0a00', sw: 0.07, glow: '#ff7a00' } },
  { id: 'digital', ar: 'رقمي', en: 'Digital', in: 'type', loop: 'blink', style: { font: 'Handjet', size: 0.12, color: '#6dff6d', stroke: '#002a00', sw: 0.05, glow: '#1fff1f' } },
];
const ANIMS = [['none', 'بدون', 'None'], ['fade', 'تلاشي', 'Fade'], ['pop', 'يكبر فجأة', 'Pop'], ['slide-up', 'من تحت', 'From below'],
  ['slide-down', 'من فوق', 'From above'], ['slide-left', 'من اليمين', 'From the right'], ['slide-right', 'من اليسار', 'From the left'], ['type', 'كتابة حرف حرف', 'Typewriter'],
  ['words', 'كلمة كلمة', 'Word by word'], ['zoom', 'يصغر من كبير', 'From big'], ['drop', 'يطيح وينط', 'Drop and bounce'], ['spin', 'يلف ويدخل', 'Spin']];
// moves that go on all the time: [id, ar, en, frames in one round, what it does at u (0..1)]
const LOOPS = [
  ['pulse', 'نبض هادي', 'Pulse', 30, (u) => ({ sc: 1 + 0.06 * Math.sin(u * 2 * Math.PI) })],
  ['beat', 'دقة قوية', 'Beat', 15, (u) => ({ sc: 1 + 0.15 * Math.exp(-7 * u) })],
  ['shake', 'رجفة', 'Shake', 12, (u) => { const k = Math.floor(u * 12); return { rot: [1.5, -2, 1, -1, 2, -1.5, 0.5, -2, 2, -0.5, 1.5, -1][k], jx: [3, -4, 2, 4, -3, 1, -2, 4, -4, 2, -1, 3][k] / 1000, jy: [-3, 2, 4, -2, -4, 3, 1, -3, 2, 4, -4, -1][k] / 1000 }; }],
  ['swing', 'يتمايل', 'Swing', 60, (u) => ({ rot: 6 * Math.sin(u * 2 * Math.PI) })],
  ['float', 'يطفو', 'Float', 60, (u) => ({ jy: 0.014 * Math.sin(u * 2 * Math.PI) })],
  ['blink', 'يومض', 'Blink', 24, (u) => ({ lop: u < 0.5 ? 1 : 0.25 })],
];
const stickerById = (id) => (window.STICKER_MAP || new Map()).get(id);
const imgCache = {};
function loadImg(src) {
  if (imgCache[src]) return imgCache[src];
  const im = new Image(); im.crossOrigin = 'anonymous'; im.src = src;
  im.onload = () => { requestDraw(); renderOverlaysAt(S.t, true); };
  imgCache[src] = im;
  return im;
}
function stickerImg(st) { return loadImg('data:image/svg+xml;charset=utf-8,' + encodeURIComponent(st.svg)); }

// draws an overlay at full size for a frame of size OW x OH; typeP (0..1) shows
// part of the text for the typewriter. Returns a canvas (rotation included).
function renderOverlay(o, OW, OH, typeP = 1) {
  const c = document.createElement('canvas');
  let w, h, paint;
  if (o.kind === 'text') {
    const st = o.style || {};
    const size = Math.max(8, (st.size || 0.07) * OH);
    const font = `900 ${size}px "${st.font || 'Segoe UI Black'}", "Segoe UI", Tahoma, sans-serif`;
    let text = o.text || '';
    const lines = text.split('\n'); needFont(st.font);
    const m = document.createElement('canvas').getContext('2d'); m.font = font;
    m.textBaseline = 'middle';
    const box = lines.map((l) => m.measureText(l)), lw = box.map((q) => q.width);
    // some fonts reach far above or below their line
    const reach = Math.max(0, ...box.map((q) => Math.max(q.actualBoundingBoxAscent - size * 0.04, q.actualBoundingBoxDescent + size * 0.04) - size * 0.59));
    const sw = (st.sw || 0) * size, sw2 = (st.sw2 || 0) * size, ext = st.ext ? st.ext[0] * size : 0, hs = st.hs || null;
    const pad = Math.max(st.box ? size * 0.35 : 0, st.hl ? size * 0.32 : 0, Math.max(sw, sw2) + size * 0.1, ext + size * 0.1, hs ? Math.max(hs[0], hs[1]) * size + sw : 0, st.split ? size * 0.15 : 0, st.glow ? size * 0.4 : 0);
    const lh = size * (st.hl ? 1.42 : 1.18) + reach * 2, skew = st.skew || 0;
    h = Math.ceil(lines.length * lh + pad * 2);
    w = Math.ceil(Math.max(...lw, size * 0.5) + pad * 2 + Math.abs(skew) * h);
    const shown = Math.ceil([...text].length * typeP);
    paint = (ctx) => {
      ctx.font = font; ctx.textBaseline = 'middle'; ctx.textAlign = 'center'; ctx.lineJoin = 'round';
      if (skew) ctx.transform(1, 0, skew, 1, -skew * h / 2, 0);
      const iw = Math.abs(skew) * h / 2;
      if (st.box) { ctx.fillStyle = st.box; roundRect(ctx, iw, 0, w - iw * 2, h, size * 0.25); ctx.fill(); }
      let left = shown;
      lines.forEach((l, i) => {
        const chars = [...l]; const part = chars.slice(0, Math.max(0, left)).join(''); left -= chars.length + 1;
        if (!part) return;
        const mid = pad + lh * (i + 0.5), y = mid + size * 0.04;
        ctx.direction = hasArabic(l) ? 'rtl' : 'ltr';
        // when typing, keep the letters where the full line puts them
        const full = m.measureText(l).width, now = m.measureText(part).width;
        const x = w / 2 + (ctx.direction === 'rtl' ? 1 : -1) * (full - now) / 2;
        const put = (color, dx = 0, dy = 0) => { ctx.fillStyle = color; ctx.fillText(part, x + dx, y + dy); };
        const edge = (color, lw2, dx = 0, dy = 0) => { ctx.lineWidth = lw2; ctx.strokeStyle = color; ctx.strokeText(part, x + dx, y + dy); };
        if (st.hl) { ctx.fillStyle = st.hl; roundRect(ctx, x - now / 2 - size * 0.28, mid - lh / 2 - size * 0.02, now + size * 0.56, lh + size * 0.04, size * 0.2); ctx.fill(); }
        if (hs) { put(hs[2], hs[0] * size, hs[1] * size); if (sw) edge(hs[2], sw, hs[0] * size, hs[1] * size); }
        if (st.shadow) { put('rgba(0,0,0,0.55)', size * 0.06, size * 0.07); if (sw) edge('rgba(0,0,0,0.55)', sw, size * 0.06, size * 0.07); }
        if (ext) for (let d = Math.ceil(ext); d > 0; d--) { put(st.ext[1], d * 0.45, d); if (sw) edge(st.ext[1], sw, d * 0.45, d); }
        if (sw2) edge(st.s2 || '#ffffff', sw2);
        const face = st.color === 'none' ? '' : st.color || '#fff';
        if (st.glow) { ctx.save(); ctx.shadowColor = st.glow; ctx.shadowBlur = size * 0.45; put(face || st.glow); ctx.restore(); }
        if (sw && st.stroke && !face) { // hollow: only the outside line, no lines where joined letters meet
          const q = document.createElement('canvas'); q.width = w; q.height = h; const z = q.getContext('2d');
          Object.assign(z, { font, textBaseline: 'middle', textAlign: 'center', lineJoin: 'round', direction: ctx.direction, lineWidth: sw * 2, strokeStyle: st.stroke });
          z.strokeText(part, x, y); z.globalCompositeOperation = 'destination-out'; z.fillText(part, x, y);
          ctx.drawImage(q, 0, 0);
        } else if (sw && st.stroke) edge(st.stroke, sw);
        if (st.split) { ctx.save(); ctx.globalCompositeOperation = 'source-over'; put(st.split[0], -st.split[2] * size, 0); put(st.split[1], st.split[2] * size, 0); ctx.restore(); }
        if (st.grad) { const gr = ctx.createLinearGradient(0, y - size * 0.45, 0, y + size * 0.4); gr.addColorStop(0, st.grad[0]); gr.addColorStop(1, st.grad[1]); put(gr); } else if (face) put(face);
      });
    };
  } else {
    let im = null, ratio = 1;
    if (o.kind === 'emoji') {
      w = Math.max(8, Math.round((o.w || 0.12) * OW)); h = w;
      paint = (ctx) => { ctx.font = `${w * 0.86}px "Segoe UI Emoji", "Apple Color Emoji", sans-serif`; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; ctx.fillText(o.src, w / 2, h / 2 + w * 0.06); };
    } else {
      if (o.kind === 'sticker') { const st = stickerById(o.src); if (st) { im = stickerImg(st); ratio = st.h / st.w; } }
      else { const url = S.urls[o.src]; if (url) im = loadImg(url); }
      if (im && im.naturalWidth) ratio = im.naturalHeight / im.naturalWidth;
      w = Math.max(8, Math.round((o.w || 0.25) * OW)); h = Math.max(8, Math.round(w * ratio));
      paint = (ctx) => { if (im && im.complete && im.naturalWidth) ctx.drawImage(im, 0, 0, w, h); };
    }
  }
  const rad = (o.rot || 0) * Math.PI / 180, cos = Math.abs(Math.cos(rad)), sin = Math.abs(Math.sin(rad));
  const bw = Math.ceil(w * cos + h * sin), bh = Math.ceil(w * sin + h * cos);
  c.width = Math.max(2, bw + (bw % 2)); c.height = Math.max(2, bh + (bh % 2));
  const ctx = c.getContext('2d');
  ctx.translate(c.width / 2, c.height / 2); ctx.rotate(rad); ctx.translate(-w / 2, -h / 2);
  paint(ctx);
  c.baseW = w; c.baseH = h;
  return c;
}
function roundRect(ctx, x, y, w, h, r) {
  ctx.beginPath(); ctx.moveTo(x + r, y); ctx.arcTo(x + w, y, x + w, y + h, r); ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r); ctx.arcTo(x, y, x + w, y, r); ctx.closePath();
}
// how an overlay moves at time t: opacity, offset (fraction of the frame), scale, typed part
const animDur = (o) => Math.min(0.35, (o.end - o.start) / 3);
const typeDur = (o) => Math.min(1.2, [...(o.text || '')].length * 0.05 + 0.2, (o.end - o.start) / 2);
const easeBack = (p) => { const c1 = 1.70158, c3 = c1 + 1; return 1 + c3 * Math.pow(p - 1, 3) + c1 * Math.pow(p - 1, 2); };
const wordsDur = (o, n) => Math.min(n * 0.28, (o.end - o.start) * 0.7) || 0.1;
const bounceUp = (p) => { // how high it still is: falls, then two small bounces
  if (p < 0.45) return 1 - (p / 0.45) ** 2;
  if (p < 0.78) return 0.28 * (1 - ((p - 0.615) / 0.165) ** 2);
  return 0.08 * Math.max(0, 1 - ((p - 0.89) / 0.11) ** 2);
};
// drawn frame by frame for the saving (what FFmpeg can't do by itself)
const byFrame = (o) => hasKeys(o) || !!o.loop || ['zoom', 'drop', 'spin', 'words'].includes(o.in) || ['zoom', 'spin'].includes(o.out);
function animAt(o, t) {
  const d = animDur(o), pin = clamp((t - o.start) / d, 0, 1), pout = clamp((t - (o.end - d)) / d, 0, 1);
  const r = { op: 1, dx: 0, dy: 0, sc: 1, type: 1 };
  const off = (k) => ({ 'slide-left': [0.3, 0], 'slide-right': [-0.3, 0], 'slide-up': [0, 0.3], 'slide-down': [0, -0.3] }[k] || [0, 0]);
  const [ix, iy] = off(o.in), [ox, oy] = off(o.out);
  r.dx = ix * Math.pow(1 - pin, 2) - ox * Math.pow(pout, 2);
  r.dy = iy * Math.pow(1 - pin, 2) - oy * Math.pow(pout, 2);
  if (o.in === 'fade') r.op *= pin;
  if (o.out === 'fade') r.op *= 1 - pout;
  if (o.in === 'pop') r.sc *= Math.max(0.01, easeBack(pin));
  if (o.out === 'pop') r.sc *= Math.max(0.01, 1 - pout * pout);
  if (o.in === 'type' && o.kind === 'text') r.type = clamp((t - o.start) / typeDur(o), 0, 1);
  r.rot = 0; r.jx = 0; r.jy = 0; r.lop = 1;
  if (o.in === 'words' && o.kind === 'text') { // up to the end of the last word that is in
    const txt = [...(o.text || '')], ends = []; txt.forEach((c, i) => { if (!/\s/.test(c) && (i + 1 === txt.length || /\s/.test(txt[i + 1]))) ends.push(i + 1); });
    const n = Math.min(ends.length, Math.floor(clamp((t - o.start) / wordsDur(o, ends.length), 0, 1) * ends.length) + 1);
    r.type = ends.length ? ends[n - 1] / txt.length : 1;
  }
  const e3 = 1 - Math.pow(1 - pin, 3);
  if (o.in === 'zoom') { r.sc *= 1 + 0.9 * (1 - e3); r.lop *= Math.min(1, pin * 2.5); }
  if (o.out === 'zoom') { r.sc *= 1 + 0.9 * pout * pout; r.lop *= 1 - pout; }
  if (o.in === 'spin') { r.rot += -200 * (1 - e3); r.sc *= Math.max(0.01, e3); }
  if (o.out === 'spin') { r.rot += 200 * pout * pout; r.sc *= Math.max(0.01, 1 - pout); }
  if (o.in === 'drop') { const q = clamp((t - o.start) / Math.min(0.7, (o.end - o.start) / 2), 0, 1); r.jy -= 0.16 * bounceUp(q); r.lop *= Math.min(1, q * 6); }
  const L = LOOPS.find((x) => x[0] === o.loop);
  if (L) { // on whole frames, so the saving can use each drawn picture again every round
    const q = L[4]((Math.floor((t - o.start) * 30 + 1e-6) % L[3]) / L[3]);
    r.sc *= q.sc || 1; r.rot += q.rot || 0; r.jx += q.jx || 0; r.jy += q.jy || 0; r.lop *= q.lop ?? 1;
  }
  r.op *= r.lop;
  return r;
}

/* overlays on the preview: drawn small, moved with CSS */
const OV = { els: {} };
function renderOverlaysAt(t, force) {
  if (S.trim || !S.view) return;
  const layer = $('ovLayer'), fs = frameSize(), k = S.view.w / fs.w;
  const keep = new Set();
  const now = t;
  for (const o of S.P.overlays) {
    const sel = S.sel && S.sel.kind === 'ov' && S.sel.id === o.id, fx = S.fx && S.fx.id === o.id;
    t = fx ? S.fx.at : now; // its move is being shown
    if (!(t >= o.start && t < o.end) && (!sel || o.vt)) continue;
    if (vtOff(o)) continue;
    keep.add(o.id);
    let e = OV.els[o.id];
    if (!e) {
      const el = document.createElement('div'); el.className = 'ov'; el.dataset.id = o.id;
      el.innerHTML = '<canvas></canvas><i class="hd scale"></i><i class="hd rot"></i>';
      layer.appendChild(el);
      e = OV.els[o.id] = { el, key: '' };
      bindOverlayDrag(el);
    }
    // paused on the selected one: show it whole (not half-way through its entrance)
    const a = !S.playing && sel && !fx ? { op: 1, dx: 0, dy: 0, sc: 1, type: 1 } : animAt(o, t);
    // moving over time: drawn straight, then placed, sized and turned with CSS
    const pip = o.kind === 'video';
    const kv = hasKeys(o) || pip ? ovNow(o, t) : null, rend = kv ? { ...o, rot: 0 } : o;
    if (isCover(o)) { e.key = 'cover'; e.w = Math.round(o.w * S.view.w); e.h = Math.round(o.h * S.view.h); if (inCover(o, t)) coverPaint(o, e.el.querySelector('canvas'), t); }
    else if (pip) { const z = pipSize(o, S.view.w); e.w = z.w; e.h = z.h; e.key = 'pip'; pipPaint(o, e.el.querySelector('canvas')); }
    const key = JSON.stringify([o.kind, o.text, o.style, o.w, kv ? 'k' : o.rot, o.src, fs.w, fs.h, S.view.w, a.type < 1 ? Math.round(a.type * 40) : 1, imgReady(o)]);
    if (!pip && !isCover(o) && (force || e.key !== key)) {
      e.key = key;
      const c = renderOverlay(rend, fs.w * k, fs.h * k, a.type);
      const cv = e.el.querySelector('canvas'); cv.width = c.width; cv.height = c.height; cv.getContext('2d').drawImage(c, 0, 0);
      e.w = c.width; e.h = c.height;
      if (o.kind === 'text') o.w = c.baseW / (fs.w * k);
    }
    const inTime = (t >= o.start && t < o.end);
    Object.assign(e.el.style, {
      width: e.w + 'px', height: e.h + 'px', left: ((kv ? kv.x : o.x) * S.view.w - e.w / 2) + 'px', top: ((kv ? kv.y : o.y) * S.view.h - e.h / 2) + 'px',
      zIndex: pip && o.vt ? o.vt : isCover(o) ? 20 : 30, opacity: inTime ? a.op * (pip ? ovFadeK(o, t) : 1) : 0.35, transform: `translate(${a.dx * S.view.w + (a.jx || 0) * S.view.h}px, ${(a.dy + (a.jy || 0)) * S.view.h}px) scale(${a.sc * (kv ? kv.scale : 1)}) rotate(${(kv ? kv.rot : 0) + (a.rot || 0)}deg)`,
    });
    e.el.classList.toggle('sel', !!sel); e.el.classList.toggle('cover', isCover(o));
  }
  t = now;
  for (const id of Object.keys(OV.els)) if (!keep.has(id)) { OV.els[id].el.remove(); delete OV.els[id]; }
  renderPieceBox();
}
/* the selected video piece gets the same box as a picture: drag it to move,
   the corner to make it bigger or smaller, the top handle to turn it */
function selPiece() { return S.sel && S.sel.kind === 'seg' ? S.P.segments.find((x) => x.id === S.sel.id) : null; }
function renderPieceBox() {
  const layer = $('ovLayer'); let el = $('pieceBox');
  const g = selPiece();
  let show = false;
  if (g && !S.P.vertical.on && !S.trim && S.view) {
    const i = S.P.segments.indexOf(g), st = starts();
    show = S.t >= st[i] - 1e-3 && S.t <= st[i] + segDur(g) + 1e-3;
  }
  if (!show) { if (el) el.hidden = true; return; }
  if (!el) {
    el = document.createElement('div'); el.id = 'pieceBox'; el.className = 'ov sel piecebox';
    el.innerHTML = '<i class="hd scale"></i><i class="hd rot"></i>';
    layer.insertBefore(el, layer.firstChild); // under the texts and stickers, so they can still be picked
    bindPieceBox(el);
  }
  el.hidden = false;
  const m = g.src ? mediaOf(g.src) : null, nw = (m && m.w) || S.clip.w, nh = (m && m.h) || S.clip.h, L = pieceLook(g);
  const f = (L.fit === 'fill' ? Math.max : Math.min)(S.clip.w / nw, S.clip.h / nh) * (L.scale || 1), kv = S.view.w / S.clip.w;
  const w = nw * f * kv, h = nh * f * kv, cx = (0.5 + (L.x || 0)) * S.view.w, cy = (0.5 + (L.y || 0)) * S.view.h;
  Object.assign(el.style, { width: w + 'px', height: h + 'px', left: (cx - w / 2) + 'px', top: (cy - h / 2) + 'px', transform: `rotate(${L.rot || 0}deg)` });
  // handles stay on the part of the box you can see (a big video goes past the frame)
  const top = cy - h / 2, left = cx - w / 2;
  el.querySelector('.hd.rot').style.top = (Math.max(0, -top) + 8) + 'px';
  el.querySelector('.hd.rot').style.left = clamp(S.view.w / 2 - left, 16, Math.max(16, w - 16)) + 'px';
  el.querySelector('.hd.scale').style.right = (Math.max(0, left + w - S.view.w) + 6) + 'px';
  el.querySelector('.hd.scale').style.bottom = (Math.max(0, top + h - S.view.h) + 6) + 'px';
}
function bindPieceBox(el) {
  el.addEventListener('pointerdown', (ev) => {
    ev.stopPropagation();
    const g = selPiece(); if (!g) return;
    const mode = ev.target.classList.contains('scale') ? 'scale' : ev.target.classList.contains('rot') ? 'rot' : 'move';
    const r0 = $('ovLayer').getBoundingClientRect(), L0 = { ...pieceLook(g) };
    const cx = r0.left + (0.5 + (L0.x || 0)) * r0.width, cy = r0.top + (0.5 + (L0.y || 0)) * r0.height;
    const sx = ev.clientX, sy = ev.clientY, d0 = Math.hypot(sx - cx, sy - cy) || 1;
    el.setPointerCapture(ev.pointerId);
    let moved = false;
    const mv = (e) => {
      if (!moved && Math.hypot(e.clientX - sx, e.clientY - sy) < 3) return;
      moved = true;
      lookEdit(g, (L) => {
        if (mode === 'move') { L.x = clamp((L0.x || 0) + (e.clientX - sx) / r0.width, -1.5, 1.5); L.y = clamp((L0.y || 0) + (e.clientY - sy) / r0.height, -1.5, 1.5); }
        else if (mode === 'scale') L.scale = clamp((L0.scale || 1) * Math.hypot(e.clientX - cx, e.clientY - cy) / d0, 0.05, 5);
        else { let a = Math.round(Math.atan2(e.clientY - cy, e.clientX - cx) * 180 / Math.PI + 90); if (a > 180) a -= 360; if (Math.abs(a) < 4) a = 0; L.rot = a; }
      });
      renderPieceBox();
    };
    const up = () => { el.removeEventListener('pointermove', mv); el.removeEventListener('pointerup', up); if (moved) lookDone(); };
    el.addEventListener('pointermove', mv); el.addEventListener('pointerup', up);
  });
}
function imgReady(o) {
  if (o.kind === 'sticker') { const st = stickerById(o.src); return st ? stickerImg(st).complete : 0; }
  if (o.kind === 'image') { const u = S.urls[o.src]; return u ? loadImg(u).complete : 0; }
  return 1;
}
function bindOverlayDrag(el) {
  el.addEventListener('pointerdown', (ev) => {
    ev.stopPropagation();
    const id = el.dataset.id, o = S.P.overlays.find((x) => x.id === id); if (!o) return;
    select('ov', id); if (isCover(o)) { coverDrag(o, ev, el); return; }
    const mode = ev.target.classList.contains('scale') ? 'scale' : ev.target.classList.contains('rot') ? 'rot' : 'move';
    const before = JSON.stringify(S.P);
    const r0 = $('ovLayer').getBoundingClientRect();
    const kv0 = hasKeys(o) ? ovNow(o) : null; // moving over time: the change goes into the point at the playhead
    const sx = ev.clientX, sy = ev.clientY, ox = kv0 ? kv0.x : o.x, oy = kv0 ? kv0.y : o.y, ow = o.w, osz = (o.style || {}).size;
    const cx = r0.left + ox * r0.width, cy = r0.top + oy * r0.height;
    const d0 = Math.hypot(ev.clientX - cx, ev.clientY - cy) || 1;
    el.setPointerCapture(ev.pointerId);
    const mv = (e) => {
      if (kv0) {
        const v = { ...ovNow(o) };
        if (mode === 'move') { v.x = clamp(ox + (e.clientX - sx) / r0.width, -0.5, 1.5); v.y = clamp(oy + (e.clientY - sy) / r0.height, -0.5, 1.5); }
        else if (mode === 'scale') v.scale = clamp(kv0.scale * Math.hypot(e.clientX - cx, e.clientY - cy) / d0, 0.05, 10);
        else { v.rot = Math.round(Math.atan2(e.clientY - cy, e.clientX - cx) * 180 / Math.PI + 90); if (Math.abs(v.rot) < 4) v.rot = 0; }
        keyUpsert(o, keyTime(o, 'ov'), v);
      } else if (mode === 'move') { o.x = clamp(ox + (e.clientX - sx) / r0.width, 0, 1); o.y = clamp(oy + (e.clientY - sy) / r0.height, 0, 1); }
      else if (mode === 'scale') {
        const f = clamp(Math.hypot(e.clientX - cx, e.clientY - cy) / d0, 0.1, 8);
        if (o.kind === 'text') o.style.size = clamp(osz * f, 0.015, 0.4); else o.w = clamp(ow * f, 0.02, 1.5);
      } else { o.rot = Math.round(Math.atan2(e.clientY - cy, e.clientX - cx) * 180 / Math.PI + 90); if (Math.abs(o.rot) < 4) o.rot = 0; }
      renderOverlaysAt(S.t); renderTimeline(); renderInspector(true);
    };
    const up = () => {
      el.removeEventListener('pointermove', mv); el.removeEventListener('pointerup', up);
      if (JSON.stringify(S.P) !== before) { pushUndo(before); saveSoon(); renderTimeline(); renderInspector(); }
    };
    el.addEventListener('pointermove', mv); el.addEventListener('pointerup', up);
  });
}

/* captions: one line at a time, drawn the same way for the preview and the export */
const CAP_STYLE = { font: 'Segoe UI Black', size: 0.055, color: '#ffffff', stroke: '#000000', sw: 0.18, box: '', pos: 0.84 };
function capStyle() { return Object.assign({}, CAP_STYLE, S.P.captions.style || {}); }
function capBox(OW, OH) { const st = capStyle(); const h = Math.round(st.size * OH * 2.9); const y = clamp(Math.round(st.pos * OH - h / 2), 0, OH - h); return { h: h + (h % 2), y }; }
function wrapLine(ctx, text, maxW) {
  const words = text.split(/\s+/); const lines = []; let cur = '';
  for (const w of words) { const n = cur ? cur + ' ' + w : w; if (ctx.measureText(n).width > maxW && cur) { lines.push(cur); cur = w; } else cur = n; }
  if (cur) lines.push(cur);
  if (lines.length > 2) { lines[1] = lines.slice(1).join(' '); lines.length = 2; }
  return lines;
}
function renderCaption(line, OW, OH, state) {
  const st = capStyle(); return drawCaption(state || capStates(line, st)[0], st, OW, OH, capBox(OW, OH).h);
}
let capShown = null;
function renderCaptionAt(t) {
  if (S.trim) return;
  const layer = $('capLayer');
  const C = S.P.captions;
  const line = C && C.on ? (C.lines || []).find((l) => t >= l.from && t < l.to) : null;
  const stt = line ? capStates(line, capStyle()).find((q) => t >= q.from - 1e-6 && t < q.to) : null;
  const key = stt ? capKey(stt) + JSON.stringify(capStyle()) + S.view.w : '';
  if (key === capShown) return;
  capShown = key;
  layer.innerHTML = '';
  if (!stt) return;
  const fs = frameSize(), k = S.view.w / fs.w;
  const c = renderCaption(line, Math.round(fs.w * k), Math.round(fs.h * k), stt);
  const box = capBox(fs.w * k, fs.h * k);
  c.style.cssText = `position:absolute;left:0;top:${box.y}px;width:${c.width}px;height:${c.height}px`;
  layer.appendChild(c);
}

/* ------------------------------------------------------------ timeline */
const ROWS = () => {
  const rows = [];
  for (let k = S.P.vtracks.length; k > 0; k--) rows.push({ id: 'vt' + k, kind: 'vt', vt: k, name: vtName(k) });
  rows.push({ id: 'v', kind: 'v', name: T('الفيديو', 'Video') });
  S.P.tracks.forEach((t, k) => rows.push({ id: 'a' + k, kind: 'a', k, name: t.title }));
  rows.push({ id: 'ov', kind: 'ov', name: T('نصوص وملصقات', 'Text & stickers') });
  if (S.P.captions && (S.P.captions.lines || []).length) rows.push({ id: 'cap', kind: 'cap', name: T('الترجمة', 'Captions') });
  for (let k = 0; k < (S.P.audio_tracks || 1); k++) rows.push({ id: 'mu' + k, kind: 'mu', tk: k, name: T(`تراك صوت ${k + 1}`, `Audio track ${k + 1}`) });
  return rows;
};
function lanes(items, a, b) { // stack overlapping items
  const ends = []; const lane = {};
  [...items].sort((x, y) => a(x) - a(y)).forEach((it) => {
    let l = ends.findIndex((e) => e <= a(it) + 1e-6); if (l < 0) { l = ends.length; ends.push(0); }
    ends[l] = b(it); lane[it.id] = l;
  });
  return { lane, n: Math.max(1, ends.length) };
}
function renderTimeline() {
  if (S.trim) return;
  const od = outDur(), sc = $('tlScroll');
  const minPx = (sc.clientWidth - 40) / Math.max(od, 1);
  if (!S.dragging) S.px = Math.max(S.px, Math.min(minPx, 400)); // not mid-drag: the scale would move under the mouse
  const W = Math.max(sc.clientWidth, od * S.px + 120);
  $('tlInner').style.width = W + 'px';
  const st = starts(), segs = S.P.segments;
  const heads = [], rows = [], hs = [];
  for (const r of ROWS()) {
    let html = '', hh = '';
    if (r.kind === 'v') {
      hh = `<div class="tl-head v"><span class="nm">${esc(r.name)}</span><button class="ibtn" data-addvt="1" title="${T('أضف تراك فيديو فوقه', 'Add a video track above it')} (Ctrl+Shift+Q)" aria-label="${T('أضف تراك فيديو فوقه', 'Add a video track above it')}"><svg><use href="#i-plus"/></svg></button></div>`;
      segs.forEach((s, i) => {
        const x = st[i] * S.px, w = segDur(s) * S.px;
        const sel = S.sel && S.sel.kind === 'seg' && S.sel.id === s.id ? ' sel' : '';
        const lbl = s.speed !== 1 ? `<span class="lbl">${s.speed}×</span>` : '';
        const mname = s.src ? `<span class="mname"><svg><use href="#i-film"/></svg>${esc((mediaOf(s.src) || {}).name || '')}</span>` : '';
        html += `<div class="blk seg${s.src ? ' media' : ''}${sel}" data-seg="${s.id}" style="left:${x}px;width:${w}px">${stripCv(s)}${mname}${lbl}${fadeMarks(s.fade_in, s.fade_out, true)}${keyMarks(s, 'seg', w)}<i class="edge l" data-edge="l"></i><i class="edge r" data-edge="r"></i></div>`;
        if (s.gap > 0) html += `<div class="blk gapb${S.sel && S.sel.kind === 'gap' && S.sel.id === s.id ? ' sel' : ''}" data-gap="${s.id}" style="left:${(st[i] - s.gap) * S.px}px;width:${s.gap * S.px}px" title="${T('فراغ: أسود بدون صوت. اختاره واضغط Delete تشيله.', 'Gap: black, no sound. Select it and press Delete to remove it.')}">${s.gap * S.px > 60 ? T('فراغ', 'Gap') : ''}</div>`;
        else if (i > 0) html += `${s.trans ? `<div class="xfade" style="left:${x}px;width:${s.trans.dur * S.px}px"><svg viewBox="0 0 100 100" preserveAspectRatio="none"><path d="M0 100C35 100 65 0 100 0M0 0C35 0 65 100 100 100"/></svg></div>` : ''}<div class="trans-pin${s.trans ? ' on' : ''}" data-trans="${s.id}" style="left:${(st[i] + (s.trans ? s.trans.dur / 2 : 0)) * S.px}px" title="${T('الانتقال بين القطعتين', 'Transition between the pieces')}"></div>`;
      });
      for (const p of S.zoomParts) for (const [a, b] of srcRangeToOut(p.from, p.to)) html += `<div class="zoomband" style="left:${a * S.px}px;width:${(b - a) * S.px}px"></div>`;
      for (const m of S.clip.markers || []) { const o = toOutput(m); if (o >= 0) html += `<div class="marker" style="left:${o * S.px}px"></div>`; }
      if (S.cuts) for (const c of S.cuts) for (const [a, b] of srcRangeToOut(c.from, c.to)) html += `<div class="cutband" style="left:${a * S.px}px;width:${(b - a) * S.px}px"></div>`;
    } else if (r.kind === 'vt') {
      const vt = S.P.vtracks[r.vt - 1];
      hh = `<div class="tl-head v vt" data-vt="${r.vt}"><button class="ibtn${vt.hide ? ' off' : ''}" data-vthide="${r.vt}" title="${vt.hide ? T('أظهر التراك', 'Show the track') : T('اخف التراك', 'Hide the track')}" aria-label="${vt.hide ? T('أظهر التراك', 'Show the track') : T('اخف التراك', 'Hide the track')}"><svg><use href="#i-${vt.hide ? 'eyeoff' : 'eye'}"/></svg></button><button class="ibtn${vt.mute ? ' off' : ''}" data-vtmute="${r.vt}" title="${vt.mute ? T('شغّل الصوت', 'Unmute') : T('اكتم', 'Mute')}" aria-label="${vt.mute ? T('شغّل الصوت', 'Unmute') : T('اكتم', 'Mute')}"><svg><use href="#i-${vt.mute ? 'mute' : 'vol'}"/></svg></button><span class="nm">${esc(r.name)}</span></div>`;
      const mine = S.P.overlays.filter((o) => o.kind === 'video' && o.vt === r.vt);
      if (!mine.length) html += `<span class="tl-empty">${T('اسحب فيديو من «ملفات المشروع» لهني، أو اسحب قطعة من تراك الفيديو', 'Drag a video here from “Project files”, or a piece from the video track')}</span>`;
      for (const o of mine) {
        const m = mediaOf(o.src) || {}, w = (o.end - o.start) * S.px, sel = S.sel && S.sel.kind === 'ov' && S.sel.id === o.id ? ' sel' : '';
        askMediaLook(m.file ? m : null);
        const wv = m.audio ? `<span class="vw${vt.mute || !o.vol ? ' muted' : ''}"><canvas data-mwave="${esc(o.src.toLowerCase())}" data-stream="0" data-k="0" data-in="${o.from || 0}" data-out="${(o.from || 0) + (o.end - o.start) * (o.speed || 1)}"></canvas></span>` : '';
        html += `<div class="blk seg media up${vt.hide ? ' hid' : ''}${sel}" data-ov="${o.id}" style="left:${o.start * S.px}px;width:${w}px">${stripCv({ src: o.src, in: o.from || 0, out: (o.from || 0) + (o.end - o.start) * (o.speed || 1) })}${wv}<span class="mname"><svg><use href="#i-film"/></svg>${esc(m.name || '')}</span>${(o.speed || 1) !== 1 ? `<span class="lbl">${o.speed}×</span>` : ''}${fadeMarks(o.fade_in, o.fade_out, true)}${keyMarks(o, 'ov', w)}<i class="edge l" data-edge="l"></i><i class="edge r" data-edge="r"></i></div>`;
      }
    } else if (r.kind === 'a') {
      const t = S.P.tracks[r.k];
      hh = `<div class="tl-head" data-track="${r.k}"><button class="ibtn${t.mute ? ' off' : ''}" data-mute="${r.k}" title="${t.mute ? T('شغّل الصوت', 'Unmute') : T('اكتم', 'Mute')}"><svg><use href="#i-${t.mute ? 'mute' : 'vol'}"/></svg></button><span class="nm" title="${esc(t.title)}">${esc(t.title)}</span><span class="dim" translate="no">${t.volume}%</span></div>`;
      segs.forEach((s, i) => {
        const m = s.src ? mediaOf(s.src) : null, ms = m ? mediaStreamOf(m, r.k) : -1;
        const silent = s.src && ms < 0; // another video with no sound for this track
        const pm = (s.mute || []).includes(r.k), muted = t.mute || pm || silent;
        // why a row is silent, when the mouse is on it
        let why = '';
        if (silent) {
          const home = S.P.tracks.findIndex((x, k) => mediaStreamOf(m, k) >= 0);
          why = !(m && m.audio) ? T('الفيديو هذا ما فيه صوت.', 'This video has no sound.')
            : T(`الفيديو هذا صوته واحد، وتلقاه بصف «${home >= 0 ? S.P.tracks[home].title : ''}».`, `This video has one sound; it is on the "${home >= 0 ? S.P.tracks[home].title : ''}" row.`);
        } else if (pm) why = T('صوت هالقطعة مكتوم بهالصف، أو انفصل وصار بتراك صوت لحاله.', 'This piece is muted on this row, or its sound was detached to its own sound track.');
        else if (t.mute) why = T('الصف هذا مكتوم كله.', 'This whole row is muted.');
        const body = !s.src ? `<canvas data-wave="${r.k}" data-in="${s.in}" data-out="${s.out}"></canvas>`
          : !silent ? `<canvas data-mwave="${esc(s.src.toLowerCase())}" data-stream="${ms}" data-k="${r.k}" data-in="${s.in}" data-out="${s.out}"></canvas>` : '';
        html += `<div class="blk aud${muted ? ' muted' : ''}${s.src ? ' media' : ''}" data-aseg="${s.id}" data-k="${r.k}" style="left:${st[i] * S.px}px;width:${segDur(s) * S.px}px"${why ? ` title="${esc(why)}"` : ''}>${body}${fadeMarks(s.fade_in, s.fade_out, false)}</div>`;
      });
    } else if (r.kind === 'ov') {
      const flat = S.P.overlays.filter((o) => !o.vt), L = lanes(flat, (o) => o.start, (o) => o.end);
      const u = rowH(r) - 8; r.n = L.n; r.h = L.n * u + 8;
      hh = `<div class="tl-head" style="height:${r.h}px"><span class="nm">${esc(r.name)}</span></div>`;
      for (const o of flat) {
        const sel = S.sel && S.sel.kind === 'ov' && S.sel.id === o.id ? ' sel' : '';
        const name = o.kind === 'text' ? (o.text || '').split('\n')[0] : isCover(o) ? T('تغطية', 'Cover') : o.kind === 'emoji' ? o.src : o.kind === 'sticker' ? ((stickerById(o.src) || {}).name || T('ملصق', 'Sticker')) : o.kind === 'video' ? (mediaOf(o.src) || {}).name || T('فيديو', 'Video') : T('صورة', 'Picture');
        html += `<div class="blk ovb${o.kind === 'video' ? ' pip' : ''}${sel}" data-ov="${o.id}" style="left:${o.start * S.px}px;width:${(o.end - o.start) * S.px}px;top:${4 + L.lane[o.id] * u}px;height:${u - 2}px;bottom:auto">${esc(name)}${keyMarks(o, 'ov', (o.end - o.start) * S.px)}<i class="edge l" data-edge="l"></i><i class="edge r" data-edge="r"></i></div>`;
      }
    } else if (r.kind === 'cap') {
      hh = `<div class="tl-head"><span class="nm">${esc(r.name)}</span></div>`;
      (S.P.captions.lines || []).forEach((c, i) => {
        const sel = S.sel && S.sel.kind === 'cap' && S.sel.idx === i ? ' sel' : '';
        html += `<div class="blk capb${sel}" data-cap="${i}" style="left:${c.from * S.px}px;width:${(c.to - c.from) * S.px}px">${esc(c.text)}<i class="edge l" data-edge="l"></i><i class="edge r" data-edge="r"></i></div>`;
      });
    } else {
      const mine = S.P.audio.filter((a) => (a.track || 0) === r.tk);
      const L = lanes(mine, (a) => a.start, (a) => a.start + a.len);
      const u = rowH(r) - 8; r.n = L.n; r.h = L.n * u + 8;
      hh = `<div class="tl-head mu${flashOn(r.tk) ? ' flash' : ''}" data-tk="${r.tk}" style="height:${r.h}px"><svg class="tk"><use href="#i-music"/></svg><span class="nm">${esc(r.name)}</span></div>`;
      if (!mine.length) html += `<span class="tl-empty">${T('اسحب صوت من «ملفات المشروع» لهني', 'Drag a sound here from “Project files”')}</span>`;
      for (const a of mine) {
        const sel = S.sel && S.sel.kind === 'au' && S.sel.id === a.id ? ' sel' : '';
        html += `<div class="blk mus${a.kind === 'sfx' ? ' sfx' : ''}${sel}" data-au="${a.id}" style="left:${a.start * S.px}px;width:${a.len * S.px}px;top:${4 + L.lane[a.id] * u}px;height:${u - 2}px;bottom:auto"${a.link ? ` title="${T('مربوط بقطعة فيديو: يتحركون مع بعض', 'Linked to a video piece: they move together')}"` : ''}>${a.link ? '<svg class="lk"><use href="#i-link"/></svg>' : ''}${esc(a.name)}${fadeMarks(a.fade_in, a.fade_out, true)}${a.beat ? beatMarks(a) : ''}<i class="edge l" data-edge="l"></i><i class="edge r" data-edge="r"></i></div>`;
      }
    }
    if (!r.h) r.h = rowH(r);
    hs.push(r); heads.push(hh);
    rows.push(`<div class="tl-row${r.kind === 'v' || r.kind === 'vt' ? ' v' : ''}${r.tk != null && flashOn(r.tk) ? ' flash' : ''}" data-row="${r.kind}"${r.vt ? ` data-vt="${r.vt}"` : ''}${r.tk != null ? ` data-tk="${r.tk}"` : ''} style="${r.h ? 'height:' + r.h + 'px' : ''}">${html}</div>`);
  }
  $('tlHeads').innerHTML = heads.join('');
  $('tlRows').innerHTML = rows.join('');
  rowGrips(hs); multiShow();
  tlWindow();
  drawRuler(W);
  drawWaves();
  updateTime();
  $('undoBtn').disabled = !S.undo.length; $('redoBtn').disabled = !S.redo.length;
}
// what is made once for another video: its picture, strip of pictures and waves
function mlookOf(file) { return (S.mlook || {})[(file || '').toLowerCase()] || null; }
function askMediaLook(m) {
  if (!m || m.kind !== 'video' || !m.file) return;
  S.mlook = S.mlook || {};
  const k = m.file.toLowerCase();
  if (S.mlook[k]) return;
  S.mlook[k] = { waves: {} };
  call('stMediaLook', m.file, m.audio || 0).catch(() => {});
}
function onMediaLook(d) {
  const L = S.mlook && S.mlook[(d.file || '').toLowerCase()]; if (!L) return;
  if (d.thumb) { L.thumb = d.thumb; if (S.rail === 'media') renderRail(); }
  if (d.strip) { L.strip = d.strip; L.count = d.count; L.cols = d.cols || d.count; L.len = d.len; drawStrips(); }
  if (d.wave) {
    const bin = atob(d.wave); const a = new Uint8Array(bin.length); for (let i = 0; i < bin.length; i++) a[i] = bin.charCodeAt(i);
    L.waves[d.stream] = a; drawWaves();
  }
}
function stripCv(s) {
  if (s.src) askMediaLook(mediaOf(s.src));
  return `<canvas class="strip" data-strip="${esc(s.src || '')}" data-in="${s.in}" data-out="${s.out}"></canvas>`;
}
function srcRangeToOut(a, b) {
  const st = starts(), out = [];
  S.P.segments.forEach((s, i) => {
    if (s.src) return; // times in the opened clip only
    const lo = Math.max(a, s.in), hi = Math.min(b, s.out);
    if (hi > lo) out.push([st[i] + (lo - s.in) / s.speed, st[i] + (hi - s.in) / s.speed]);
  });
  return out;
}
function drawRuler(W) {
  const cv = $('tlRuler'), dpr = window.devicePixelRatio || 1, [v0, v1] = S.tlWin, n = Math.max(1, Math.min(W, v1) - v0);
  cv.width = Math.round(n * dpr); cv.style.width = n + 'px'; cv.style.marginLeft = v0 + 'px'; cv.height = 26 * dpr;
  const c = cv.getContext('2d'); c.scale(dpr, dpr); c.translate(-v0, 0);
  c.fillStyle = '#030001'; c.fillRect(v0, 0, n, 26);
  const steps = [0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300];
  const step = steps.find((s) => s * S.px >= 70) || 600;
  c.fillStyle = '#85707a'; c.strokeStyle = ThemeKit.color('#3a141b'); c.font = '11px Tektur, sans-serif'; c.textBaseline = 'top';
  for (let j = Math.max(0, Math.floor((v0 - 60) / S.px / (step / 5))); (j * step / 5) * S.px < v0 + n; j++) {
    const t = Math.round(j * step / 5 * 1000) / 1000, x = Math.round(t * S.px) + 0.5, major = j % 5 === 0;
    c.beginPath(); c.moveTo(x, major ? 12 : 19); c.lineTo(x, 26); c.stroke();
    if (major) c.fillText(fmt(t, step < 1), x + 3, 2);
  }
  if (S.markIn != null || S.markOut != null) { // the I/O range
    const a = S.markIn ?? 0, b = S.markOut ?? outDur(), x0 = Math.min(a, b) * S.px, x1 = Math.max(a, b) * S.px;
    c.fillStyle = 'rgba(255, 176, 32, .22)'; c.fillRect(x0, 0, Math.max(1, x1 - x0), 26);
    c.fillStyle = '#ffb020';
    if (S.markIn != null) c.fillRect(Math.round(S.markIn * S.px), 0, 2, 26);
    if (S.markOut != null) c.fillRect(Math.round(S.markOut * S.px) - 1, 0, 2, 26);
  }
  c.fillStyle = '#6aa9ff';
  for (const m of S.P.markers || []) { // markers: small flags
    const x = Math.round(m * S.px);
    c.beginPath(); c.moveTo(x - 5, 0); c.lineTo(x + 5, 0); c.lineTo(x, 8); c.closePath(); c.fill();
    c.fillRect(x, 0, 1, 26);
  }
}
/* the ruler and the waves are drawn only around the part on screen (a long
   clip zoomed in is wider than any canvas can be), and again after scrolling */
function tlWindow() {
  const sc = $('tlScroll'), x = sc.scrollLeft, w = sc.clientWidth;
  S.tlW = $('tlInner').offsetWidth;
  S.tlWin = [Math.max(0, Math.floor(x - w * 0.75)), Math.ceil(x + w * 1.75)];
}
function tlScrolled() {
  if (S.trim || !S.tlWin || S.tlReq) return;
  S.tlReq = requestAnimationFrame(() => {
    S.tlReq = 0;
    const sc = $('tlScroll'), x = sc.scrollLeft, [v0, v1] = S.tlWin;
    if ((x < v0 + 40 && v0 > 0) || x + sc.clientWidth > v1 - 40) { tlWindow(); drawRuler(S.tlW); drawWaves(); }
  });
}
// the pictures of a video piece: each place shows the frame of its own time
const sheets = {};
function sheetOf(url) {
  let q = sheets[url]; if (q) return q.ok ? q : null;
  q = sheets[url] = new Image(); q.onload = () => { q.ok = true; drawStrips(); }; q.src = url; return null;
}
function drawStrips() {
  if (S.trim) return;
  if (!S.tlWin) tlWindow();
  const [v0, v1] = S.tlWin, dpr = window.devicePixelRatio || 1, todo = [];
  document.querySelectorAll('canvas[data-strip]').forEach((cv) => {
    const blk = cv.parentElement, left = parseFloat(blk.style.left) || 0, W = parseFloat(blk.style.width) || 0, a = Math.max(0, v0 - left), b = Math.min(W, v1 - left);
    if (b <= a) { if (cv.width > 1) cv.width = 1; return; }
    todo.push([cv, W, a, b, blk.clientHeight]);
  });
  for (const [cv, W, a, b, H] of todo) {
    const f = cv.dataset.strip, L = f ? mlookOf(f) || {} : { strip: S.media.strip, count: S.media.stripCount, cols: S.media.stripCols, len: S.clip.duration };
    const im = L.strip && L.count && L.len ? sheetOf(L.strip) : null;
    cv.style.left = a + 'px'; cv.style.right = 'auto'; cv.style.width = (b - a) + 'px';
    cv.width = im ? Math.max(1, Math.round((b - a) * dpr)) : 1; cv.height = Math.max(1, Math.round(H * dpr));
    if (!im) continue;
    const c = cv.getContext('2d'), tw = H * 16 / 9, in0 = +cv.dataset.in, len = +cv.dataset.out - in0, fw = im.width / Math.min(L.cols, L.count), fh = im.height / Math.ceil(L.count / L.cols);
    c.scale(dpr, dpr); c.translate(-a, 0);
    for (let k = Math.floor(a / tw); k * tw < b; k++) {
      const t = in0 + len * Math.min(1, (k * tw + tw / 2) / W), n = clamp(Math.floor(t / L.len * L.count), 0, L.count - 1);
      c.drawImage(im, (n % L.cols) * fw, Math.floor(n / L.cols) * fh, fw, fh, k * tw, 0, tw + 0.5, H);
    }
  }
}
function drawWaves() {
  if (!S.tlWin) tlWindow();
  drawStrips();
  const [v0, v1] = S.tlWin, dpr = window.devicePixelRatio || 1, todo = [];
  // measure everything first, draw after: mixing the two makes the page lay itself out for every piece
  document.querySelectorAll('canvas[data-wave], canvas[data-mwave]').forEach((cv) => {
    const blk = cv.closest('.blk'), left = parseFloat(blk.style.left) || 0, W = parseFloat(blk.style.width) || 0;
    const a = Math.max(0, v0 - left), b = Math.min(W, v1 - left);
    if (b <= a) { if (cv.width > 1) cv.width = 1; return; }
    todo.push([cv, W, a, b, cv.parentElement.clientHeight]);
  });
  for (const [cv, W, x0, x1, H0] of todo) {
    const mw = cv.dataset.mwave != null, k = mw ? +cv.dataset.k : +cv.dataset.wave;
    const w = mw ? ((S.mlook || {})[cv.dataset.mwave] || { waves: {} }).waves[+cv.dataset.stream] : S.waves[k];
    cv.style.left = x0 + 'px'; cv.style.right = 'auto'; cv.style.width = (x1 - x0) + 'px';
    cv.width = Math.max(1, Math.round((x1 - x0) * dpr)); cv.height = Math.max(1, Math.round(H0 * dpr));
    if (!w) continue;
    const c = cv.getContext('2d'), in0 = +cv.dataset.in, len = +cv.dataset.out - in0, a = in0 + len * x0 / W, b = in0 + len * x1 / W;
    const H = cv.height, mid = H / 2;
    c.fillStyle = ThemeKit.color(S.P.tracks[k].kind === 'mic' ? '#ff6b7a' : '#d8a3ab');
    c.beginPath();
    for (let x = 0; x < cv.width; x++) {
      const t0 = a + (b - a) * x / cv.width, t1 = a + (b - a) * (x + 1) / cv.width;
      let m = 0; for (let q = Math.floor(t0 * 50); q <= Math.floor(t1 * 50); q++) m = Math.max(m, w[q] || 0);
      const h = Math.max(1, m / 255 * H * 0.9);
      c.rect(x, mid - h / 2, 1, h);
    }
    c.fill();
  }
}
function tlZoom(d) { const od = outDur(); S.px = clamp(S.px * (d > 0 ? 1.5 : 1 / 1.5), ($('tlScroll').clientWidth - 40) / Math.max(od, 1), 600); renderTimeline(); }

/* timeline mouse work: seek, select, drag, resize */
function tlTime(ev) { const r = $('tlInner').getBoundingClientRect(); return (ev.clientX - r.left) / S.px; }
$('tlScroll').addEventListener('pointerdown', (ev) => {
  const t0 = tlTime(ev);
  const blk = ev.target.closest('.blk'), pin = ev.target.closest('.trans-pin');
  if (ev.button === 0 && ev.shiftKey) { bandStart(ev, t0); return; } // a box, also over the pieces
  if (pin) { select('trans', pin.dataset.trans); return; }
  const kd = ev.target.closest('.kd'); // a movement point: go to it
  if (kd && blk) { if (blk.dataset.seg) select('seg', blk.dataset.seg); else if (blk.dataset.ov) select('ov', blk.dataset.ov); if (S.playing) pause(); seek(+kd.dataset.kt); return; }
  if (!blk && ev.button === 0 && !ev.target.closest('.tl-ruler')) { if (S.playing) pause(); seek(t0); if (!ev.ctrlKey) select(null); bandStart(ev, t0); return; }
  if (!blk) { // empty space or ruler: seek, and keep seeking while dragging
    if (S.playing) pause();
    seek(t0); select(null);
    const mv = (e) => seek(tlTime(e)); const up = () => { window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); };
    window.addEventListener('pointermove', mv); window.addEventListener('pointerup', up);
    return;
  }
  const edge = ev.target.dataset.edge || '';
  const before = JSON.stringify(S.P);
  let changed = false;
  if (ev.button === 0 && !(ev.target.dataset.fade && !ev.ctrlKey) && groupDown(blk, ev, t0, before)) return;
  S.selRow = rowTag(blk);
  if (ev.target.dataset.fade) { fadeDrag(blk, ev.target.dataset.fade, before, t0); return; }
  if (blk.dataset.gap) { select('gap', blk.dataset.gap); seekIfIdle(t0); return; }
  if (blk.dataset.seg || blk.dataset.aseg) {
    const id = blk.dataset.seg || blk.dataset.aseg;
    select('seg', id);
    if (!edge) { segMove(id, t0, before); return; }
    const segs = S.P.segments, i = segs.findIndex((s) => s.id === id), s = segs[i];
    const in0 = s.in, out0 = s.out;
    const [lo, hi] = srcRoom(s);
    const mv = (e) => {
      const d = (tlTime(e) - t0) * s.speed;
      if (edge === 'l') s.in = clamp(in0 + d, lo, s.out - 0.2); else s.out = clamp(out0 + d, s.in + 0.2, hi);
      linkSync(false); changed = true; renderTimeline(); seek(edge === 'l' ? starts()[i] : starts()[i] + segDur(s) - 0.02);
    };
    dragLoop(mv, () => finishDrag(before, changed));
    return;
  }
  const kind = blk.dataset.ov ? 'ov' : blk.dataset.au ? 'au' : blk.dataset.cap ? 'cap' : '';
  if (kind === 'cap') { capDrag(+blk.dataset.cap, edge, t0, before); return; }
  const id = blk.dataset.ov || blk.dataset.au;
  select(kind, id);
  const it = kind === 'ov' ? S.P.overlays.find((o) => o.id === id) : S.P.audio.find((a) => a.id === id);
  if (!it) return;
  if (kind === 'au' && it.link && !edge) { segMove(it.link, t0, before); return; } // linked: the video piece goes with it
  const vid = it.kind === 'video', sp = it.speed || 1, od = vid ? 1e6 : outDur(), from0 = it.from || 0, room = vid ? (mediaOf(it.src) || {}).len || 0 : 0;
  let toMain = false;
  const a0 = kind === 'ov' ? it.start : it.start, b0 = kind === 'ov' ? it.end : it.start + it.len, in0 = it.in || 0;
  const pts = snapPoints(id);
  const mv = (e) => {
    const d = tlTime(e) - t0, free = !S.magnet || e.altKey;
    const snap = (t) => (free ? t : snapTo(t, pts));
    let a = a0, b = b0;
    if (edge === 'l') a = clamp(snap(a0 + d), 0, b0 - 0.1); else if (edge === 'r') b = clamp(snap(b0 + d), a0 + 0.1, od);
    else {
      const len = b0 - a0;
      let x = a0 + d;
      if (!free) { // whichever edge is nearer a point sticks
        const sa = snapTo(x, pts), sb = snapTo(x + len, pts) - len;
        const da = sa !== x ? Math.abs(sa - x) : Infinity, db = sb !== x ? Math.abs(sb - x) : Infinity;
        if (da < Infinity || db < Infinity) x = da <= db ? sa : sb;
      }
      a = clamp(x, 0, Math.max(0, od - len)); b = a + len;
    }
    if (vid) {
      if (!edge) { // onto another video track, the texts row, or the main track
        const under = document.elementFromPoint(e.clientX, e.clientY), row = under && under.closest('.tl-row'), k = row && row.dataset.row;
        toMain = k === 'v';
        if (k === 'vt') it.vt = +row.dataset.vt; else if (k === 'ov') delete it.vt;
        if (it.vt) { const len = b0 - a0; a = vtFit(it.vt, it.id, a, len); b = a + len; }
      } else if (it.vt) { // up to its neighbours on the track
        for (const x of S.P.overlays) if (x !== it && x.vt === it.vt) { if (edge === 'l' && x.end <= b0 + 1e-6) a = Math.max(a, x.end); if (edge === 'r' && x.start >= a0 - 1e-6) b = Math.min(b, x.start); }
      }
      // no further than its file goes
      if (edge === 'l') { a = Math.max(a, a0 - from0 / sp); it.from = from0 + (a - a0) * sp; } else if (edge === 'r') b = Math.min(b, a0 + (room - from0) / sp);
    }
    if (kind === 'ov') { it.start = a; it.end = b; }
    else {
      if (edge === 'l') it.in = Math.max(0, in0 + (a - a0));
      it.start = a; it.len = b - a; linkAnchor(it);
      if (!edge) { const under = document.elementFromPoint(e.clientX, e.clientY), row = under && under.closest('.tl-row[data-tk]'); if (row) it.track = +row.dataset.tk; }
    }
    changed = true; renderTimeline(); requestDraw();
    if (vid) rowGlow(toMain ? '[data-row="v"]' : '');
  };
  dragLoop(mv, () => { if (toMain && changed) ovDown(it, true); finishDrag(before, changed); if (vid) { syncMedia(S.playing); requestDraw(); } });
});
function seekIfIdle(t) { if (!S.playing) seek(t); }
/* fades on the timeline, like Sony Vegas: a handle in each top corner, dragged
   inwards; a slanted line shows how long the piece takes to come in or go */
function fadeMarks(fi, fo, handles) {
  const px = S.px, a = (fi || 0) * px, b = (fo || 0) * px;
  const curve = (cls, w, pts, v) => w > 0 ? `<span class="fcurve ${cls}" style="width:${w}px"><svg viewBox="0 0 100 100" preserveAspectRatio="none"><polygon points="${pts}"/><line ${cls === 'in' ? 'x1="0" y1="100" x2="100" y2="0"' : 'x1="0" y1="0" x2="100" y2="100"'}/></svg>${w > 44 ? `<i translate="no">${v.toFixed(1)}s</i>` : ''}</span>` : '';
  return curve('in', a, '0,0 100,0 0,100', fi || 0) + curve('out', b, '0,0 100,0 100,100', fo || 0) +
    (handles ? `<i class="fh in" data-fade="in" style="left:${Math.max(0, a - 5)}px" title="${T('اسحب: ظهور بالتدريج. ضغطتين تشيله.', 'Drag: fade in. Double-click removes it.')}"></i><i class="fh out" data-fade="out" style="right:${Math.max(0, b - 5)}px" title="${T('اسحب: اختفاء بالتدريج. ضغطتين تشيله.', 'Drag: fade out. Double-click removes it.')}"></i>` : '');
}
// the fade a piece of video gives at output time t (1 = full picture and sound)
function segFadeK(i, t, st) {
  const s = S.P.segments[i]; if (!s || (!s.fade_in && !s.fade_out)) return 1;
  const local = t - st[i], d = segDur(s);
  let k = 1;
  if (s.fade_in > 0) k = Math.min(k, local / s.fade_in);
  if (s.fade_out > 0) k = Math.min(k, (d - local) / s.fade_out);
  return clamp(k, 0, 1);
}
function fadeTarget(blk) {
  if (blk.dataset.seg) { const i = S.P.segments.findIndex((x) => x.id === blk.dataset.seg); return i < 0 ? null : { it: S.P.segments[i], start: starts()[i], len: segDur(S.P.segments[i]), half: false, kind: 'seg' }; }
  if (blk.dataset.ov) { const o = S.P.overlays.find((x) => x.id === blk.dataset.ov); return o ? { it: o, start: o.start, len: o.end - o.start, half: false, kind: 'ov' } : null; }
  if (blk.dataset.au) { const a = S.P.audio.find((x) => x.id === blk.dataset.au); return a ? { it: a, start: a.start, len: a.len, half: true, kind: 'au' } : null; }
  return null;
}
function fadeDrag(blk, which, before, t0) {
  const f = fadeTarget(blk); if (!f) return;
  const key = which === 'in' ? 'fade_in' : 'fade_out', other = which === 'in' ? 'fade_out' : 'fade_in';
  // a second press on the same handle right away removes the fade (the timeline
  // redraws on the first press, so the browser's own double-click never comes)
  const now = performance.now(), me = f.it.id + which;
  if (S.fadeTap && S.fadeTap.me === me && now - S.fadeTap.at < 450) {
    S.fadeTap = null;
    commit(() => { if (f.kind === 'seg') delete f.it[key]; else f.it[key] = 0; });
    return;
  }
  S.fadeTap = { me, at: now };
  select(f.kind, f.it.id);
  const v0 = f.it[key] || 0;
  let changed = false;
  const mv = (e) => {
    const d = tlTime(e) - t0;
    if (!changed && Math.abs(d * S.px) < 2) return;
    const max = f.half ? f.len / 2 : f.len - (f.it[other] || 0);
    let v = which === 'in' ? v0 + d : v0 - d;
    v = Math.round(clamp(v, 0, Math.max(0, max)) * 100) / 100;
    if (v < 0.03) v = 0;
    if (f.kind === 'seg' && !v) delete f.it[key]; else f.it[key] = v;
    changed = true; renderTimeline(); requestDraw();
  };
  dragLoop(mv, () => finishDrag(before, changed));
}
// segMove drags a video piece to another time, or between other pieces. The
// other pieces keep their places and are pushed on only when it lands on them;
// with "no gaps" on, the place it leaves closes up. Empty time is black.
function segMove(id, t0, before) {
  const segs0 = S.P.segments, i = segs0.findIndex((x) => x.id === id);
  if (i < 0) return;
  const st0 = starts(), snap = JSON.stringify(segs0), len = segDur(segs0[i]);
  const others = [];
  segs0.forEach((s, k) => {
    if (k === i) return;
    others.push({ id: s.id, a: st0[k] - (S.ripple && k > i ? len : 0), d: segDur(s), prev: k > 0 ? segs0[k - 1].id : '' });
  });
  const pts = [S.t, 0, ...others.flatMap((o) => [o.a, o.a + o.d]), ...(S.P.markers || [])];
  for (const o of S.P.overlays) pts.push(o.start, o.end);
  for (const a of S.P.audio) if (a.link !== id) pts.push(a.start, a.start + a.len);
  let moved = false, up = 0, last = st0[i];
  const place = (a) => {
    const x = crossPlace(JSON.parse(snap), i, a, st0);
    if (x) { S.P.segments = x; linkSync(false); return; }
    const copy = JSON.parse(snap), byId = Object.fromEntries(copy.map((s) => [s.id, s]));
    S.P.segments = arrangePieces(others.map((o) => ({ s: byId[o.id], a: o.a, d: o.d, prev: o.prev })), byId[id], len, a);
    linkSync(false);
  };
  const mv = (e) => {
    const d = tlTime(e) - t0;
    if (!moved && Math.abs(d * S.px) < 4) return; // a click, not a drag
    moved = true;
    let a = Math.max(0, st0[i] + d);
    if (S.magnet && !e.altKey) { // whichever end is nearer a point sticks
      const sa = snapTo(a, pts), sb = snapTo(a + len, pts) - len;
      const da = sa !== a ? Math.abs(sa - a) : Infinity, db = sb !== a ? Math.abs(sb - a) : Infinity;
      if (da < Infinity || db < Infinity) a = Math.max(0, da <= db ? sa : sb);
    }
    place(a); last = a;
    const under = document.elementFromPoint(e.clientX, e.clientY), row = under && under.closest('.tl-row[data-vt]');
    up = row ? +row.dataset.vt : 0;
    renderTimeline(); requestDraw(); rowGlow(up ? `[data-vt="${up}"]` : '');
  };
  const faded = () => { const g = S.P.segments, k = g.findIndex((x) => x.id === id), old = JSON.parse(snap), d = (s) => (s && s.trans ? s.trans.dur : 0), was = (s) => (s ? d(old.find((x) => x.id === s.id)) : 0); for (const s of [g[k], g[k + 1]]) if (d(s) && Math.abs(d(s) - was(s)) > 0.02) toast(T(`صار فيد ${d(s).toFixed(1)} ثانية بين القطعتين ✓ اضغط العلامة اللي بينهم عشان تغيّر شكله.`, `The two pieces now fade into each other for ${d(s).toFixed(1)} s ✓ Click the mark between them to change it.`)); };
  dragLoop(mv, () => { if (moved && up) { S.P = JSON.parse(before); if (segUp(S.P.segments.find((x) => x.id === id), up, last)) finishDrag(before, true); else renderAll(); } else if (moved) { finishDrag(before, true); faded(); seek(S.t); } else seekIfIdle(t0); });
}
// crossPlace: a piece pushed a little into the one beside it fades into it, as
// long as they overlap (like Sony Vegas). It gives the pieces as they become,
// or null when nothing overlaps or it is pushed past the middle (then it
// changes places). st0 is where the pieces were.
function crossPlace(segs, i, a, st0) {
  const me = segs[i], L = segs[i - 1], R = segs[i + 1], len = segDur(me), d = a - st0[i];
  const ovL = L ? st0[i - 1] + segDur(L) - a : 0, ovR = R ? a + len - st0[i + 1] : 0;
  const fits = (ov, x) => ov >= 0.1 && ov <= Math.min(segDur(x), len) / 2;
  const left = L && d < 0 && fits(ovL, L), right = R && d > 0 && fits(ovR, R);
  if (!left && !right) return null;
  const join = (s, ov) => { s.trans = { type: (s.trans && s.trans.type) || 'fade', dur: Math.round(ov * 1000) / 1000 }; delete s.gap; };
  const gapTo = (s, g) => { delete s.trans; g = Math.round(Math.max(0, g) * 1000) / 1000; if (g >= 0.01) s.gap = g; else delete s.gap; };
  if (left) { join(me, ovL); if (R && !S.ripple) { if (ovR >= 0.1) join(R, ovR); else gapTo(R, -ovR); } }
  else { join(R, ovR); if (!S.ripple) { if (L && ovL >= 0.1) join(me, ovL); else gapTo(me, L ? -ovL : a); } }
  return segs;
}
// arrangePieces puts piece `me` (length len) at time a among the others, which
// keep their places (each {s, a, d, prev}); one landing on another goes before
// or after it by where its start is, and what it lands on is pushed on.
function arrangePieces(others, me, len, a) {
    const items = others.slice().sort((x, y) => x.a - y.a);
    const k = items.filter((o) => o.a + o.d / 2 <= a + 1e-6).length;
    items.splice(k, 0, { s: me, a, d: len, prev: null, me: true });
    let end = 0, prevId = '';
    const out = [];
    for (const it of items) {
      let at = it.a;
      const tr = it.s.trans;
      if (tr && !it.me && it.prev === prevId && out.length && at <= end - tr.dur + 0.02) { delete it.s.gap; at = end - tr.dur; }
      else {
        delete it.s.trans;
        const g = Math.max(0, at - end);
        if (g >= 0.01) it.s.gap = Math.round(g * 1000) / 1000; else delete it.s.gap;
        at = end + (it.s.gap || 0);
      }
      end = at + it.d; prevId = it.s.id; out.push(it.s);
    }
    return out;
}
// insertVideo puts a whole video from the project's files on the video track at time t
function insertVideo(m, t) {
  const st = starts(), segs = S.P.segments;
  const others = segs.map((s, k) => ({ s, a: st[k], d: segDur(s), prev: k > 0 ? segs[k - 1].id : '' }));
  const seg = { id: uid('s'), in: 0, out: m.len, speed: 1, src: m.file };
  if (S.clip.file && m.file.toLowerCase() === S.clip.file.toLowerCase()) { delete seg.src; seg.out = Math.min(m.len, S.clip.duration); } // the opened clip itself: every tool works on it
  // inside a piece: it goes at that piece's nearer end, not through it
  const on = others.find((o) => t > o.a + 0.01 && t < o.a + o.d - 0.01);
  if (on) t = t - on.a < on.d / 2 ? on.a : on.a + on.d;
  const twice = segs.some((s) => (s.src || '') === (seg.src || '') && s.in < 0.05 && Math.abs(s.out - seg.out) < 0.05);
  commit(() => { S.P.segments = arrangePieces(others, seg, m.len, Math.max(0, t)); });
  select('seg', seg.id);
  if (m.codec && !canPlay(m.codec)) askMediaProxy(m.file);
  if (twice) { toast(T('هالفيديو كان موجود كامل بالخط الزمني، فصار مرتين. إذا ما تبيه اضغط Ctrl+Z.', 'This video was already on the timeline in full, so now it is there twice. Press Ctrl+Z if you don’t want that.')); return; }
  toast(T('انضاف الفيديو بتراك الفيديو ✓ تقدر تقصه وتحركه وتغيّر حجمه من اللوحة.', 'Video added to the video track ✓ You can cut it, move it and change its size from the panel.'));
}
// capRoom is where a caption line may sit: between the line before it and the line after it.
function capRoom(i) {
  const L = S.P.captions.lines;
  return [i > 0 ? L[i - 1].to : 0, i < L.length - 1 ? L[i + 1].from : outDur()];
}
// capDrag moves a caption line on the timeline, or its start or end (edge 'l' / 'r').
function capDrag(i, edge, t0, before) {
  select('cap', null, i);
  const c = (S.P.captions.lines || [])[i];
  if (!c) return;
  const [lo, hi] = capRoom(i), a0 = c.from, b0 = c.to, len = b0 - a0, w0 = c.w && [...c.w];
  const pts = snapPoints('').concat(...S.P.captions.lines.filter((_, k) => k !== i).map((l) => [l.from, l.to]));
  let changed = false;
  const mv = (e) => {
    const d = tlTime(e) - t0, free = !S.magnet || e.altKey;
    if (!changed && Math.abs(d * S.px) < 3) return; // a click, not a drag
    const snap = (t) => (free ? t : snapTo(t, pts));
    let a = a0, b = b0;
    if (edge === 'l') a = clamp(snap(a0 + d), lo, b0 - 0.2);
    else if (edge === 'r') b = clamp(snap(b0 + d), a0 + 0.2, hi);
    else {
      let x = a0 + d;
      if (!free) {
        const sa = snapTo(x, pts), sb = snapTo(x + len, pts) - len;
        const da = sa !== x ? Math.abs(sa - x) : Infinity, db = sb !== x ? Math.abs(sb - x) : Infinity;
        if (da < Infinity || db < Infinity) x = da <= db ? sa : sb;
      }
      a = clamp(x, lo, Math.max(lo, hi - len)); b = Math.min(hi, a + len);
    }
    if (edge === 'l') capSetFrom(c, Math.round(a * 100) / 100, w0, a0); else c.from = Math.round(a * 100) / 100;
    c.to = Math.round(b * 100) / 100;
    changed = true; renderTimeline(); requestDraw();
  };
  dragLoop(mv, () => { if (changed) finishDrag(before, true); else seekIfIdle(t0); });
}
// parseTime reads "1:02.5", "02.5" or "62.5" as seconds.
function parseTime(v) {
  const p = String(v).trim().replace(',', '.').split(':').map(Number);
  if (!p.length || p.some((x) => !isFinite(x))) return NaN;
  return p.reduce((acc, x) => acc * 60 + x, 0);
}
function dragLoop(mv, done) {
  S.dragging = true;
  const up = () => { window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); S.dragging = false; done(); renderTimeline(); };
  window.addEventListener('pointermove', mv); window.addEventListener('pointerup', up);
}
function finishDrag(before, changed) {
  if (!changed) return;
  linkTrim(JSON.parse(before));
  normalize();
  if (JSON.stringify(S.P) !== before) { pushUndo(before); saveSoon(); }
  renderAll();
}
$('tlScroll').addEventListener('scroll', () => { $('tlHeads').scrollTop = $('tlScroll').scrollTop; tlScrolled(); });
$('tlHeads').addEventListener('click', (ev) => {
  const m = ev.target.closest('[data-mute]');
  if (m) { const k = +m.dataset.mute; commit(() => { S.P.tracks[k].mute = !S.P.tracks[k].mute; }); return; }
  const vb = ev.target.closest('[data-vthide], [data-vtmute]');
  if (vb) { const hide = vb.dataset.vthide != null, x = S.P.vtracks[+(hide ? vb.dataset.vthide : vb.dataset.vtmute) - 1]; commit(() => { x[hide ? 'hide' : 'mute'] = !x[hide ? 'hide' : 'mute']; }); syncMedia(S.playing); return; }
  if (ev.target.closest('[data-addvt]')) { addVTrack(); return; }
  const h = ev.target.closest('[data-track]');
  if (h) select('trk', null, +h.dataset.track);
});

function select(kind, id, idx) {
  if (!S.keepMulti) S.multi = null;
  const fresh = kind === 'ov' && !(S.sel && S.sel.kind === 'ov' && S.sel.id === id);
  S.sel = kind ? { kind, id, idx } : null; S.fx = null;
  renderTimeline(); renderInspector(); renderOverlaysAt(S.t);
  if (kind === 'trans' || S.rail === 'trans') setRail('trans');
  else if (S.rail === 'color' || S.rail === 'green' || (S.rail === 'text' && S.textTab && S.textTab !== 'looks')) renderRail();
  if (fresh) fxPlay(selItem()); // selecting a text or sticker shows how it moves
}
function splitSeg(s, at) {
  const o = { ...s }, segs = S.P.segments;
  const b = { ...s, id: uid('s'), in: at }; delete b.trans; delete b.gap; delete b.fade_in; delete s.fade_out;
  s.out = at; segs.splice(segs.indexOf(s) + 1, 0, b);
  linkSplit(o, [s, b]);
  return b;
}
function splitHere() {
  const it = selItem(); // a selected sound or video on a track above is split, not the main track
  if (it && ((S.sel.kind === 'ov' && it.kind === 'video') || S.sel.kind === 'au')) {
    const au = S.sel.kind === 'au', end = au ? it.start + it.len : it.end, d = S.t - it.start;
    if (d > 0.1 && end - S.t > 0.1) {
      commit(() => {
        const b = { ...JSON.parse(JSON.stringify(it)), id: uid(au ? 'a' : 'o'), start: S.t };
        if (au) { b.in = (it.in || 0) + d; b.len = it.len - d; it.len = d; b.fade_in = 0; it.fade_out = 0; S.P.audio.push(b); linkAnchor(b); }
        else {
          b.from = (it.from || 0) + d * (it.speed || 1); it.end = S.t; delete b.fade_in; delete it.fade_out; b.in = 'none'; it.out = 'none';
          if (hasKeys(it)) b.keys = b.keys.map((k) => ({ ...k, at: k.at - d })).filter((k, i, l) => k.at >= 0 || (l[i + 1] && l[i + 1].at > 0) || i === l.length - 1).map((k) => (k.at < 0 ? { ...ovNow(it, S.t), at: 0 } : k));
          S.P.overlays.splice(S.P.overlays.indexOf(it) + 1, 0, b);
        }
      }, au ? T('قصيت صوت لنصين', 'Split a sound') : T('قصيت قطعة لنصين', 'Split a piece'));
      renderAll(); return;
    }
    if (it.vt) { toast(T('حط المؤشر داخل القطعة المختارة عشان تقصها.', 'Put the playhead inside the selected piece to split it.')); return; }
  }
  const segs = S.P.segments, st = starts(), L = locate(S.t), s = segs[L.i];
  if (!s) return;
  if (L.gap) { toast(T('المؤشر على فراغ، ما فيه فيديو تقصه هني.', "The playhead is on a gap; there's no video to split here.")); return; }
  if (L.src - s.in < 0.1 || s.out - L.src < 0.1) { toast(T('قرّب المؤشر من نص القطعة عشان تقصها.', 'Move the playhead into the piece to split it.')); return; }
  if (L.i + 1 < segs.length && segs[L.i + 1].trans && S.t >= st[L.i + 1]) { toast(T('ما تقدر تقص وسط انتقال.', "You can't split inside a transition.")); return; }
  commit(() => splitSeg(s, L.src));
  toast(T('انقصّت القطعة. اختار الجزء اللي ما تبيه واضغط «احذف».', 'Piece split. Select the part you don\'t want and press "Delete".'));
}
function deleteSel() {
  if (!S.batch && multiOn()) { groupDelete(); return; }
  const s = S.sel; if (!s) { toast(T('اختار شي من الخط الزمني أول.', 'Select something on the timeline first.')); return; }
  if (s.kind === 'seg') {
    if (S.P.segments.length < 2) { toast(T('لازم تبقى قطعة وحدة على الأقل.', 'At least one piece has to stay.')); return; }
    const segs = S.P.segments, i = segs.findIndex((x) => x.id === s.id), st = starts(), a = st[i], b = a + segDur(segs[i]);
    commit(() => {
      linkSplit(segs[i], []); // the sounds linked to it go with it
      const nx = segs[i + 1];
      if (nx) {
        if (S.ripple) nx.gap = (nx.gap || 0) + (segs[i].gap || 0); // the gap before it stays; its own time closes
        else { // the pieces after it stay where they are: a gap fills its place
          const prevEnd = i > 0 ? st[i - 1] + segDur(segs[i - 1]) : 0;
          nx.gap = Math.max(0, st[i + 1] - prevEnd); delete nx.trans;
        }
      }
      S.P.segments = segs.filter((x) => x.id !== s.id);
      if (S.ripple) rippleOut(a, b);
    });
  } else if (s.kind === 'ov') commit(() => { S.P.overlays = S.P.overlays.filter((x) => x.id !== s.id); });
  else if (s.kind === 'au') commit(() => {
    const del = S.P.audio.find((x) => x.id === s.id);
    S.P.audio = S.P.audio.filter((x) => x.id !== s.id);
    // no gaps: the sounds after it on the same track move back by its length
    if (S.ripple && del) for (const x of S.P.audio) if ((x.track || 0) === (del.track || 0) && x.start >= del.start + del.len - 0.01) x.start = Math.max(0, x.start - del.len);
  });
  else if (s.kind === 'cap') commit(() => { S.P.captions.lines.splice(s.idx, 1); });
  else if (s.kind === 'trans') commit(() => { const g = S.P.segments.find((x) => x.id === s.id); if (g) delete g.trans; });
  else if (s.kind === 'gap') { // remove a gap: what comes after moves back
    const segs = S.P.segments, i = segs.findIndex((x) => x.id === s.id);
    if (i >= 0 && segs[i].gap) { const b = starts()[i], a = b - segs[i].gap; commit(() => { delete segs[i].gap; rippleOut(a, b); }); }
  }
  S.sel = null; renderAll();
}

/* ------------------------------------------------------------ left panel: what can be added */
function setRail(tab) {
  S.rail = tab;
  renderRail(); navRender(); if (S.P && !S.sel) renderInspector();
}
function renderRail() {
  const body = $('railBody');
  if (S.rail === 'media') renderBin(body);
  else if (S.rail === 'text') renderTextRail(body);
  else if (S.rail === 'stickers') renderStickerRail(body);
  else if (S.rail === 'audio') renderAudioRail(body);
  else if (S.rail === 'trans') renderTransRail(body);
  else if (S.rail === 'color') renderColorRail(body);
  else if (S.rail === 'bumper') renderBumperRail(body);
  else if (S.rail === 'shorts') renderShorts(body);
  else if (S.rail === 'beat') renderBeat9(body);
  else if (S.rail === 'smart') renderSmart(body);
  else if (S.rail === 'hide') renderHide(body);
  else if (S.rail === 'styles') renderStyles(body);
  else if (S.rail === 'green') renderGreen(body);
  else { renderTools(body); body.querySelectorAll('.tool').forEach((t, i) => { if (i !== (S.toolTab || 0)) t.remove(); }); }
}
// searching the sound effects (the list follows each letter; the box keeps the focus)
$('railBody').addEventListener('input', (e) => {
  const box = e.target.id, key = { sfxQ: 'sfxQ', stQ: 'stQ', fontQ: 'fontQ' }[box]; if (!key) return;
  S[key] = e.target.value; S.stMax = 0;
  const pos = e.target.selectionStart;
  renderRail();
  const q = $(box); if (q) { q.focus(); q.setSelectionRange(pos, pos); }
});
$('railBody').addEventListener('click', (e) => {
  const tpl = e.target.closest('[data-tpl]'); if (tpl) { addText(tpl.dataset.tpl); return; }
  const cat = e.target.closest('[data-cat]'); if (cat) { S.stickerCat = cat.dataset.cat; S.stQ = ''; S.stMax = 0; renderRail(); return; }
  const st = e.target.closest('[data-st]'); if (st) { addSticker(st.dataset.st); return; }
  const b = e.target.closest('[data-em], [data-ssub], [data-ttab], [data-move], [data-font], [data-fcat], [data-myst], [data-mydel]'); if (!b) return;
  const d = b.dataset;
  if (d.em != null) addSticker(null, d.em);
  else if (d.ssub != null) { S.stSub = { ...(S.stSub || {}), [S.stickerCat]: d.ssub }; S.stMax = 0; renderRail(); }
  else if (d.ttab) { S.textTab = d.ttab; renderRail(); }
  else if (d.move != null) useMove(d.move);
  else if (d.font) useFont(d.font);
  else if (d.fcat) { S.fontCat = d.fcat; S.fontQ = ''; renderRail(); }
  else if (d.myst) addMine(d.myst);
  else if (d.mydel) { call('stMineHide', d.mydel).catch(() => {}); S.mySt = S.mySt.filter((x) => x.file !== d.mydel); renderRail(); }
});
function placeTime(len) { const od = outDur(); const a = clamp(S.t, 0, Math.max(0, od - 0.5)); return [a, Math.min(od, a + len)]; }
// a text font is read when it is first needed; then what is written with it is drawn again
const FONT_WAIT = {};
let fontRaf = 0;
function needFont(f) {
  if (!f || FONT_WAIT[f]) return FONT_WAIT[f] || Promise.resolve();
  const known = FONTS.find((x) => x[0] === f); if (!known || known[2] === 'win') return (FONT_WAIT[f] = Promise.resolve());
  return (FONT_WAIT[f] = document.fonts.load(`900 40px "${f}"`, known[2] === 'en' ? 'Aa' : 'Aa سمايل').catch(() => {}).then(() => {
    cancelAnimationFrame(fontRaf);
    fontRaf = requestAnimationFrame(() => {
      if (!S.P) return;
      renderOverlaysAt(S.t, true); capShown = null; renderCaptionAt(S.t);
      document.querySelectorAll('canvas[data-mv]').forEach((cv) => { if (cv.mv && !(mvRun && mvRun.cv === cv)) { cv.mv.still = null; mvDraw(cv, 0.72); } });
    });
  }));
}
const textFontsReady = () => Promise.all([needFont(S.P.captions && S.P.captions.on ? capStyle().font : ''), S.P.overlays.filter((o) => o.kind === 'text').map((o) => needFont((o.style || {}).font))]);

/* small live pictures of a text move or look: they play while the mouse is on them */
const MV_LEN = 2.4;
function mvDraw(cv, p) { // p: 0..1 of the whole show
  const x = cv.getContext('2d'), w = cv.width, h = cv.height, m = cv.mv, o = m.o, t = p * MV_LEN, a = animAt(o, Math.min(t, MV_LEN - 0.001));
  x.setTransform(1, 0, 0, 1, 0, 0); x.clearRect(0, 0, w, h);
  if (!m.still) { m.still = renderOverlay(o, w, h); m.k = Math.min(1, (w - 14) / m.still.width, (h - 14) / m.still.height); }
  const im = a.type < 1 ? renderOverlay(o, w, h, a.type) : m.still, k = m.k * a.sc;
  x.globalAlpha = clamp(a.op, 0, 1);
  x.translate(w / 2 + a.dx * w * 1.6 + a.jx * h * 3, h / 2 + (a.dy * 1.8 + a.jy * 3) * h); x.rotate(a.rot * Math.PI / 180); x.scale(k, k);
  x.drawImage(im, -im.width / 2, -im.height / 2);
}
let mvRun = null;
function mvPlay(cv) {
  if (mvRun) mvStop(mvRun.cv);
  const t0 = performance.now(), run = mvRun = { cv };
  const step = () => { if (mvRun !== run || !cv.isConnected) return; mvDraw(cv, Math.min(1, ((performance.now() - t0) / 1000 % (MV_LEN + 0.35)) / MV_LEN)); requestAnimationFrame(step); };
  step();
}
function mvStop(cv) { if (mvRun && mvRun.cv === cv) mvRun = null; mvDraw(cv, 0.72); }
function mvBind(cv, o) {
  cv.dataset.mv = '1'; cv.mv = { o: { kind: 'text', in: 'none', out: 'none', ...o, rot: 0, keys: null, start: 0, end: MV_LEN } };
  if (o.style) needFont(o.style.font);
  mvDraw(cv, 0.72);
  const b = cv.closest('button');
  b.onmouseenter = b.onfocus = () => mvPlay(cv); b.onmouseleave = b.onblur = () => mvStop(cv);
}
/* the move of the selected text or sticker on the big preview, without moving the playhead */
function fxPlay(o, part) {
  if (!o || o.kind === 'video' || isCover(o) || S.playing || S.trim) return;
  const len = o.end - o.start, inn = o.in === 'type' ? typeDur(o) : o.in === 'words' ? wordsDur(o, (o.text || '').split(/\s+/).length) : o.in === 'drop' ? 0.7 : o.in && o.in !== 'none' ? animDur(o) : 0;
  const parts = [];
  if (part !== 'out') parts.push([0, Math.min(len, inn + (o.loop ? 1.8 : 0.35))]);
  if (part === 'out' || (!part && o.out && o.out !== 'none')) parts.push([Math.max(0, len - animDur(o) - 0.3), len - 0.001]);
  if (!part && !inn && !o.loop && (!o.out || o.out === 'none')) return;
  const fx = S.fx = { id: o.id, at: o.start, t0: performance.now() }, total = parts.reduce((n, p) => n + p[1] - p[0], 0);
  const step = () => {
    if (S.fx !== fx) return;
    let q = (performance.now() - fx.t0) / 1000;
    if (q >= total || S.playing || !S.P.overlays.includes(o)) { S.fx = null; renderOverlaysAt(S.t); return; }
    for (const [a, b] of parts) { if (q <= b - a) { fx.at = o.start + a + q; break; } q -= b - a; }
    renderOverlaysAt(S.t); requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
}

const OUT_NAMES = { zoom: ['يكبر ويختفي', 'Grows away'], spin: ['يلف ويطلع', 'Spins away'], pop: ['يصغر فجأة', 'Shrinks'], 'slide-up': ['لفوق', 'Up'], 'slide-down': ['لتحت', 'Down'], 'slide-left': ['لليسار', 'To the left'], 'slide-right': ['لليمين', 'To the right'] };
const isGif = (o) => o.kind === 'image' && /\.gif$/i.test(o.src || '');
const TEXT_TABS = [['looks', 'الأشكال', 'Looks'], ['fonts', 'الخطوط', 'Fonts'], ['in', 'الدخول', 'In'], ['out', 'الخروج', 'Out'], ['loop', 'حركة مستمرة', 'Keeps moving']];
// what the text panel works on: the selected text, or for the moves any selected sticker or picture
const moveTarget = () => { const o = selItem(); return o && S.sel.kind === 'ov' && o.kind !== 'video' ? o : null; };
function renderTextRail(body) {
  const tab = S.textTab = S.textTab || 'looks', o = moveTarget(), txt = o && o.kind === 'text' ? o : null;
  const chips = `<div class="chips">${TEXT_TABS.map(([k, ar, en]) => `<button class="chip${tab === k ? ' on' : ''}" data-ttab="${k}">${T(ar, en)}</button>`).join('')}</div>`;
  if (tab === 'looks') {
    body.innerHTML = chips + `<h4>${T('وقف بالماوس على الشكل تشوف حركته، واضغط عليه ينضاف', 'Point at a look to see it move; click to add it')}</h4><div class="tpls">${usedFirst('tpl', TEMPLATES, (t) => t.id).map((t) => `<button class="tpl" data-tpl="${t.id}" title="${esc(T(t.ar, t.en))}" aria-label="${esc(T(t.ar, t.en))}"><canvas width="250" height="126"></canvas></button>`).join('')}</div>`;
    body.querySelectorAll('[data-tpl]').forEach((b) => { const t = TEMPLATES.find((x) => x.id === b.dataset.tpl); mvBind(b.querySelector('canvas'), { text: T(t.ar, t.en), style: { ...t.style, size: 0.5 }, in: t.in, out: 'fade', loop: t.loop }); });
  } else if (tab === 'fonts') renderFontList(body, chips, txt);
  else {
    const list = tab === 'loop' ? [['', 'بدون', 'None'], ...LOOPS] : ANIMS.filter(([k]) => (tab === 'in' || !['type', 'words', 'drop'].includes(k)) && !(o && isGif(o) && ['type', 'pop', 'words', 'zoom', 'drop', 'spin'].includes(k)) && !(o && !txt && ['type', 'words'].includes(k)));
    const cur = o ? (tab === 'loop' ? o.loop || '' : o[tab] || 'none') : null;
    body.innerHTML = chips + `<h4>${o ? T('وقف بالماوس على الحركة تشوفها، واضغط عليها تنحط على اللي اخترته', 'Point at a move to see it; click to use it on what you selected') : T('اختار نص أو ملصق بالأول، بعدين اضغط على الحركة', 'Select a text or sticker first, then click a move')}</h4>` +
      (o && isGif(o) && tab === 'loop' ? `<div class="foot">${T('الصور المتحركة (GIF) تتحرك بروحها.', 'GIFs already move by themselves.')}</div>` : `<div class="trans-grid">${list.map(([k, ar, en]) => `<button class="trans-card${cur === k ? ' on' : ''}" data-move="${k}"><canvas class="demo" width="150" height="84"></canvas>${tab === 'out' && OUT_NAMES[k] ? T(...OUT_NAMES[k]) : T(ar, en)}</button>`).join('')}</div>`);
    const look = txt ? { text: (txt.text || '').split('\n')[0].slice(0, 18) || 'Aa', style: { ...txt.style, size: 0.42 } } : { text: T('سمايل قيمنق', 'Smile Gaming'), style: { font: 'Lalezar', size: 0.42, color: '#ffffff', stroke: '#e01426', sw: 0.12 } };
    body.querySelectorAll('[data-move]').forEach((b) => { const k = b.dataset.move; mvBind(b.querySelector('canvas'), { ...(o && !txt ? { kind: o.kind, src: o.src, w: 0.3 } : look), in: tab === 'in' ? k : 'none', out: tab === 'out' ? k : 'none', loop: tab === 'loop' ? k : '' }); });
  }
}
function useMove(k) {
  const o = moveTarget(), tab = S.textTab;
  if (!o) { toast(T('اختار نص أو ملصق من الخط الزمني أو المعاينة أول.', 'Select a text or sticker on the timeline or preview first.')); return; }
  commit(() => { if (tab === 'loop') { if (k) o.loop = k; else delete o.loop; } else o[tab] = k; });
  $('railBody').querySelectorAll('[data-move]').forEach((b) => b.classList.toggle('on', b.dataset.move === k));
  fxPlay(o, tab);
}
function renderFontList(body, chips, txt) {
  const q = (S.fontQ || '').trim().toLowerCase(), cat = S.fontCat || 'ar', cur = txt ? (txt.style || {}).font : '';
  const list = FONTS.filter((f) => (q ? f[1].toLowerCase().includes(q) : f[2] === cat)), n = (k) => FONTS.filter((f) => f[2] === k).length;
  body.innerHTML = chips + `<input type="search" id="fontQ" placeholder="${T('دوّر على خط بالاسم...', 'Find a font by name...')}" value="${esc(S.fontQ || '')}" style="width:100%;margin-bottom:8px">
    <div class="chips">${[['ar', 'عربي', 'Arabic'], ['en', 'إنجليزي', 'English'], ['me', 'خطوطي', 'My fonts'], ['win', 'خطوط ويندوز', 'Windows fonts']].map(([k, a, e]) => `<button class="chip${cat === k && !q ? ' on' : ''}" data-fcat="${k}">${T(a, e)} <b translate="no">${n(k)}</b></button>`).join('')}</div>
    ${cat === 'me' && !q ? `<button class="btn small" id="fontAdd" style="margin-bottom:8px"><svg><use href="#i-plus"/></svg>${T('أضف خط من جهازك', 'Add a font from your PC')}</button><div class="foot" style="margin-bottom:8px">${T('الخطوط اللي تضيفها تبقى لكل مشاريعك.', 'Fonts you add stay for all your projects.')}</div>` : ''}
    <div class="fonts">${list.map(([f, name, k]) => `<button class="fontrow${cur === f ? ' on' : ''}" data-font="${esc(f)}"><span style="font-family:'${esc(f)}'" dir="auto">${k === 'en' ? 'Smile Gaming 123' : esc((txt && txt.text || '').split('\n')[0].slice(0, 22)) || 'سمايل قيمنق 123'}</span><i translate="no" dir="ltr">${esc(name)}</i></button>`).join('')}</div>`;
  const add = body.querySelector('#fontAdd'); if (add) add.onclick = () => call('stMineAdd', 'font').then((l) => { if (l && l.length) { mineFonts(l); renderRail(); } }).catch(() => {});
}
function useFont(f) {
  const o = moveTarget();
  if (!o || o.kind !== 'text') { addText('classic', f); return; }
  commit(() => { o.style = o.style || {}; o.style.font = f; }); needFont(f).then(() => renderOverlaysAt(S.t, true));
  $('railBody').querySelectorAll('[data-font]').forEach((b) => b.classList.toggle('on', b.dataset.font === f));
}
// the owner's own fonts and stickers, kept for every project
function mineFonts(list) {
  for (const m of list || []) {
    if (FONTS.some((f) => f[0] === m.name)) continue;
    try { document.fonts.add(new FontFace(m.name, `url("${m.url}")`, { weight: '1 1000' })); FONTS.push([m.name, m.name, 'me', m.file]); } catch (e) { /* not a font */ }
  }
}
function mineLoad() {
  call('stMineList', 'font').then((l) => { mineFonts(l); textFontsReady(); }).catch(() => {});
  call('stMineList', 'sticker').then((l) => { S.mySt = l || []; if (S.rail === 'stickers') renderRail(); }).catch(() => {});
}

const ST_CATS = [['words', 'كلمات', 'Words'], ['emoji', 'إيموجي', 'Emoji'], ['flags', 'أعلام', 'Flags'], ['lines', 'خطوط', 'Lines'], ['arrows', 'أسهم', 'Arrows'], ['shapes', 'أشكال', 'Shapes'], ['bubbles', 'فقاعات', 'Bubbles'], ['bursts', 'انفجارات', 'Bursts'], ['social', 'قناتك', 'Channel'], ['mine', 'ملصقاتي', 'My stickers']];
const EMO_CATS = [[0, 'وجوه', 'Faces'], [1, 'ناس وأيادي', 'People'], [3, 'حيوانات وطبيعة', 'Nature'], [4, 'أكل', 'Food'], [6, 'رياضة ولعب', 'Play'], [5, 'سفر وأماكن', 'Travel'], [7, 'أغراض', 'Things'], [8, 'رموز', 'Symbols']];
// Arabic is searched without its small differences
const plain = (x) => x.toLowerCase().replace(/[\u064b-\u0652\u0640]/g, '').replace(/[أإآ]/g, 'ا').replace(/ة/g, 'ه').replace(/ى/g, 'ي');
function renderStickerRail(body) {
  const cat = S.stickerCat, q = plain((S.stQ || '').trim()), sub = S.stSub || {};
  const subs = cat === 'words' ? [['ar', 'عربي', 'Arabic'], ['en', 'إنجليزي', 'English']] : cat === 'flags' ? [['r', 'مستطيل', 'Rectangle'], ['c', 'دائرة', 'Circle'], ['h', 'قلب', 'Heart']] : cat === 'emoji' ? EMO_CATS : null;
  const on = subs ? (sub[cat] ?? subs[0][0]) : null, EP = window.EMOJI_PACK || [];
  let list;
  if (cat === 'mine') list = (S.mySt || []).filter((m) => !q || plain(m.name).includes(q));
  else if (cat === 'emoji') list = (q ? EP.flat() : EP[+on] || []).filter((e) => !q || plain(e).includes(q)).map((e) => e.split('|'));
  else list = (window.STICKERS || []).filter((x) => x.cat === cat && (!q || plain(x.name).includes(q)) && (cat !== 'flags' || x.form === on) && (cat !== 'words' || q || hasArabic(x.name) === (on === 'ar')));
  if (q && cat !== 'mine') { // the word itself before words that only contain it
    const rank = (x) => { const w = plain(cat === 'emoji' ? x[1] : x.name).split(/\s+/); return w[0] === q ? 0 : w.includes(q) ? 1 : w.some((y) => y.startsWith(q)) ? 2 : 3; };
    list = list.map((x) => [rank(x), x]).sort((a, b) => a[0] - b[0]).map((x) => x[1]);
  }
  const max = S.stMax || 90, more = list.length > max && cat !== 'emoji';
  const tile = (x) => (cat === 'emoji' ? `<button class="tile emo" data-em="${x[0]}" title="${esc((x[1] || '').split(' ').slice(0, 3).join(' '))}">${x[0]}</button>`
    : cat === 'mine' ? `<div class="tile mine"><button data-myst="${esc(x.file)}" title="${esc(x.name)}"><img alt="${esc(x.name)}" src="${esc(x.url)}"></button><button class="ibtn" data-mydel="${esc(x.file)}" title="${T('شيله من ملصقاتي', 'Remove from my stickers')}" aria-label="${T('شيله من ملصقاتي', 'Remove from my stickers')}"><svg><use href="#i-del"/></svg></button></div>`
    : `<button class="tile${['lines', 'bubbles', 'words'].includes(cat) ? ' wide' : ''}" data-st="${esc(x.id)}" title="${esc(x.name)}"><img alt="" src="data:image/svg+xml;charset=utf-8,${encodeURIComponent(x.svg)}"></button>`);
  body.innerHTML = `<div class="chips">${ST_CATS.map(([id, ar, en]) => `<button class="chip${cat === id ? ' on' : ''}" data-cat="${id}">${T(ar, en)}</button>`).join('')}</div>
    <input type="search" id="stQ" placeholder="${T('دوّر بهالقسم...', 'Search this section...')}" value="${esc(S.stQ || '')}" style="width:100%;margin-bottom:8px">` +
    (subs && !(q && cat !== 'flags') ? `<div class="chips">${subs.map(([k, ar, en]) => `<button class="chip${String(on) === String(k) ? ' on' : ''}" data-ssub="${k}">${T(ar, en)}</button>`).join('')}</div>` : '') +
    (cat === 'mine' ? `<button class="btn small" id="mySt" style="margin-bottom:8px"><svg><use href="#i-plus"/></svg>${T('أضف صور أو GIF', 'Add pictures or GIFs')}</button><div class="foot" style="margin-bottom:8px">${T('تنحفظ هني وتلقاها بكل مشاريعك.', 'They stay here for all your projects.')}</div>` : '') +
    (list.length ? `<div class="tiles ${cat}${cat === 'emoji' ? ' emo' : ''}">${(more ? list.slice(0, max) : list).map(tile).join('')}</div>` : cat === 'mine' && !q ? '' : `<div class="foot">${T('ما لقينا شي بهالاسم.', 'Nothing by that name.')}</div>`) +
    (more ? `<button class="btn small ghost" id="stMore" style="width:100%;margin-top:8px">${T('اعرض أكثر', 'Show more')} (<span translate="no">${list.length - max}</span>)</button>` : '') +
    (cat === 'mine' ? '' : `<h4>${T('صورك', 'Your pictures')}</h4><button class="btn small" onclick="importImage()"><svg><use href="#i-photo"/></svg>${T('أضف صورة أو GIF', 'Add a picture or GIF')}</button><div class="foot" style="margin-top:6px">${T('الصور اللي تضيفها تنحفظ بـ«ملفات المشروع» بعد.', 'Pictures you add are kept in “Project files” too.')}</div>`);
  const m = body.querySelector('#mySt'); if (m) m.onclick = () => call('stMineAdd', 'sticker').then((l) => { if (l && l.length) { const had = new Set(l.map((x) => x.file)); S.mySt = [...l, ...(S.mySt || []).filter((x) => !had.has(x.file))]; renderRail(); } }).catch(() => {});
  const mo = body.querySelector('#stMore');
  if (mo) { const go = () => { if (!mo.isConnected) return; const y = body.scrollTop; S.stMax = max + 120; renderRail(); $('railBody').scrollTop = y; }; mo.onclick = go; if (S.stObs) S.stObs.disconnect(); S.stObs = new IntersectionObserver((e) => { if (e[0].isIntersecting && body.scrollTop > 0) go(); }, { root: body }); S.stObs.observe(mo); }
}
function addMine(file) {
  const m = (S.mySt || []).find((x) => x.file === file); if (!m) return;
  S.urls[m.file] = m.url;
  const [a, b] = placeTime(2.5), o = { id: uid('o'), kind: 'image', src: m.file, start: a, end: b, x: 0.5, y: 0.45, w: 0.22, rot: 0, in: 'fade', out: 'fade' };
  commit(() => S.P.overlays.push(o)); select('ov', o.id);
}
function addText(tid, font) {
  const t = TEMPLATES.find((x) => x.id === tid) || TEMPLATES[0]; usedUp('tpl', t.id);
  const [a, b] = placeTime(3);
  const o = { id: uid('o'), kind: 'text', start: a, end: b, x: 0.5, y: 0.3, w: 0.3, rot: 0, in: t.in || 'pop', out: 'fade', text: T('اكتب هني', 'Your text'), style: JSON.parse(JSON.stringify(t.style)) };
  if (t.loop) o.loop = t.loop; if (font) o.style.font = font; needFont(o.style.font);
  commit(() => S.P.overlays.push(o));
  select('ov', o.id);
  setTimeout(() => { const ta = $('ovText'); if (ta) { ta.focus(); ta.select(); } }, 30);
}
function addSticker(id, emoji) {
  const s = emoji ? { emoji } : stickerById(id); if (!s) return;
  const [a, b] = placeTime(2.5);
  const o = { id: uid('o'), kind: s.emoji ? 'emoji' : 'sticker', src: s.emoji || s.id, start: a, end: b, x: 0.5, y: 0.45, w: s.emoji ? 0.1 : clamp(0.22 * s.w / 300, 0.12, 0.4), rot: 0, in: 'pop', out: 'fade' };
  commit(() => S.P.overlays.push(o));
  select('ov', o.id);
}
function importImage() {
  call('stImport', 'image').then((r) => {
    if (!r || !r.ok) return;
    S.urls[r.file] = r.url;
    binKeep([{ file: r.file, url: r.url, name: r.name, kind: 'image' }]);
    const [a, b] = placeTime(3);
    const o = { id: uid('o'), kind: 'image', src: r.file, start: a, end: b, x: 0.5, y: 0.5, w: 0.3, rot: 0, in: 'fade', out: 'fade' };
    commit(() => S.P.overlays.push(o)); select('ov', o.id);
  }).catch(() => {});
}

/* sounds: built-in effects and the music folders */
const MOODS = [['hype', 'حماس', 'Hype'], ['calm', 'هدوء', 'Calm'], ['tutorial', 'شرح', 'Tutorial'], ['action', 'أكشن', 'Action']];
// the built-in sound effects by section (Mood in sfx.go), and the search
const SFX_CATS = [['all', 'الكل', 'All'], ['ui', 'واجهة وتنبيهات', 'Interface'], ['game', 'ألعاب', 'Games'], ['whoosh', 'انتقالات', 'Transitions'], ['hit', 'ضربات', 'Hits'],
  ['tension', 'تشويق', 'Tension'], ['fun', 'مضحكة', 'Funny'], ['scifi', 'خيال علمي', 'Sci-fi'], ['sport', 'رياضة', 'Sports'], ['nature', 'طبيعة', 'Nature'], ['music', 'موسيقى قصيرة', 'Short music'], ['horror', 'رعب', 'Horror']];
function sfxShown() {
  const cat = S.sfxCat || 'all', q = (S.sfxQ || '').trim().toLowerCase();
  return (S.sfx || []).filter((x) => (cat === 'all' || x.mood === cat) && (!q || x.ar.toLowerCase().includes(q) || x.en.toLowerCase().includes(q)));
}
let previewAudio = null;
function previewSound(url) { if (previewAudio) previewAudio.pause(); previewAudio = new Audio(url); previewAudio.play().catch(() => {}); }
function renderAudioRail(body) {
  if (!S.sfx) { call('stSFX').then((l) => { S.sfx = l || []; (S.sfx || []).forEach((s) => { S.urls[s.file] = s.url; }); if (S.rail === 'audio') renderRail(); }).catch(() => {}); }
  if (!S.music) { call('stMusic').then((m) => { S.music = m || {}; setMusicUrls(); if (S.rail === 'audio') renderRail(); }).catch(() => {}); }
  S.mood = S.mood || 'hype';
  const fx = sfxShown().map((s) => `<div class="list-item"><button class="ibtn" data-prev-sfx="${esc(s.url)}" title="${T('اسمع', 'Listen')}"><svg><use href="#i-play"/></svg></button><span class="nm">${esc(EN ? s.en : s.ar)}</span><span class="dim" translate="no">${s.len.toFixed(1)}s</span><button class="ibtn" data-add-sfx="${esc(s.id)}" title="${T('أضف عند المؤشر', 'Add at the playhead')}"><svg><use href="#i-plus"/></svg></button></div>`).join('');
  const songs = ((S.music || {})[S.mood] || []).map((m) => `<div class="list-item"><button class="ibtn" data-prev-sfx="${esc(m.url)}"><svg><use href="#i-play"/></svg></button><span class="nm">${esc(m.name)}</span><button class="ibtn" data-add-music="${esc(m.file)}" title="${T('أضف', 'Add')}"><svg><use href="#i-plus"/></svg></button></div>`).join('');
  body.innerHTML = `<h4>${T('موسيقى حسب الجو', 'Music by mood')}</h4>
    <div class="chips">${MOODS.map(([id, ar, en]) => `<button class="chip${S.mood === id ? ' on' : ''}" data-mood="${id}">${T(ar, en)}</button>`).join('')}</div>
    ${songs || `<div class="foot">${T('ما فيه موسيقى بهالقسم. حط ملفاتك (MP3 أو WAV) هني وتطلع بالقائمة. تقدر تاخذ موسيقى مجانية من مكتبة يوتيوب الصوتية أو Pixabay.', 'No music in this mood yet. Put your files (MP3 or WAV) here and they show up. Free music: the YouTube Audio Library or Pixabay.')}</div>`}
    <div class="row wrap" style="margin:8px 0 4px">
      <button class="btn small" data-music-import="${S.mood}"><svg><use href="#i-plus"/></svg>${T('أضف ملف', 'Add a file')}</button>
      <button class="btn small ghost" data-music-folder="${S.mood}"><svg><use href="#i-folder"/></svg>${T('افتح المجلد', 'Open the folder')}</button>
    </div>
    <div class="row wrap" style="margin-bottom:6px">
      <button class="btn small ghost" data-link="https://studio.youtube.com/channel/UC/music">${T('مكتبة يوتيوب الصوتية', 'YouTube Audio Library')}</button>
      <button class="btn small ghost" data-link="https://pixabay.com/music/">Pixabay</button>
    </div>
    <h4>${T('مؤثرات صوتية (من البرنامج، بدون حقوق)', 'Sound effects (made by the program, no rights issues)')} <span class="dim" translate="no">${(S.sfx || []).length || ''}</span></h4>
    <input type="search" class="sfx-q" id="sfxQ" placeholder="${T('دوّر على صوت...', 'Search sounds...')}" value="${esc(S.sfxQ || '')}" aria-label="${T('دوّر على صوت', 'Search sounds')}">
    <div class="chips sfx-cats">${SFX_CATS.map(([id, ar, en]) => `<button class="chip${(S.sfxCat || 'all') === id ? ' on' : ''}" data-sfxcat="${id}">${T(ar, en)}</button>`).join('')}</div>
    <div id="sfxList">${fx || `<div class="foot">${S.sfx ? T('ما لقينا صوت بهالاسم.', 'No sound with that name.') : T('جاري التجهيز...', 'Getting ready...')}</div>`}</div>
    <button class="btn small" style="margin-top:6px" data-import-audio="1"><svg><use href="#i-plus"/></svg>${T('أضف صوت من جهازك', 'Add a sound from your PC')}</button>`;
}
function setMusicUrls() { for (const m of Object.values(S.music || {})) for (const f of m) S.urls[f.file] = f.url; }
function audioLen(url) {
  return new Promise((res) => { const a = new Audio(); a.preload = 'metadata'; a.onloadedmetadata = () => res(a.duration || 0); a.onerror = () => res(0); a.src = url; });
}
// the first sound track with room at this time
function freeTrack(a, len) {
  for (let k = 0; k < (S.P.audio_tracks || 1); k++) if (!S.P.audio.some((x) => (x.track || 0) === k && x.start < a + len - 0.01 && x.start + x.len > a + 0.01)) return k;
  return 0;
}
async function addAudio(kind, file, name, len, where = {}) {
  const od = outDur();
  if (!len) len = await audioLen(S.urls[file]);
  const start = where.at != null ? clamp(where.at, 0, Math.max(0, od - 0.1))
    : kind === 'music' && !S.P.audio.some((a) => a.kind === 'music') && S.t < 1 ? 0 : clamp(S.t, 0, Math.max(0, od - 0.1));
  const ln = Math.min(len || 5, od - start);
  const a = { id: uid('a'), kind, file, name, start, in: 0, len: ln, volume: kind === 'music' ? 35 : 100, fade_in: kind === 'music' ? 1 : 0, fade_out: kind === 'music' ? 2 : 0, track: where.track != null ? where.track : freeTrack(start, ln) };
  commit(() => S.P.audio.push(a));
  select('au', a.id);
  showTrack(a.track);
}
$('railBody').addEventListener('click', (e) => {
  const q = (s) => e.target.closest(s);
  let b;
  if ((b = q('[data-prev-sfx]'))) previewSound(b.dataset.prevSfx);
  else if ((b = q('[data-add-sfx]'))) { const s = S.sfx.find((x) => x.id === b.dataset.addSfx); if (s) addAudio('sfx', s.file, EN ? s.en : s.ar, s.len); }
  else if ((b = q('[data-add-music]'))) { const m = (S.music[S.mood] || []).find((x) => x.file === b.dataset.addMusic); if (m) addAudio('music', m.file, m.name, 0); }
  else if ((b = q('[data-mood]'))) { S.mood = b.dataset.mood; renderRail(); }
  else if ((b = q('[data-sfxcat]'))) { S.sfxCat = b.dataset.sfxcat; renderRail(); }
  else if ((b = q('[data-music-folder]'))) call('stMusicFolder', b.dataset.musicFolder);
  else if ((b = q('[data-music-import]'))) call('stMusicImport', b.dataset.musicImport).then((r) => { if (r && r.ok) { S.music = r.music; setMusicUrls(); renderRail(); } });
  else if ((b = q('[data-import-audio]'))) call('stImport', 'audio').then((r) => { if (r && r.ok) { S.urls[r.file] = r.url; binKeep([{ file: r.file, url: r.url, name: r.name, kind: 'audio' }]); addAudio('sfx', r.file, r.name, 0); } });
  else if ((b = q('[data-link]'))) call('stOpenURL', b.dataset.link);
});

/* transitions */
// [id, Arabic, English, section]
const TRANS = [
  ['fade', 'تلاشي ناعم', 'Crossfade', 'soft'], ['dissolve', 'ذوبان', 'Dissolve', 'soft'], ['fadeblack', 'تلاشي للأسود', 'Fade to black', 'soft'],
  ['fadewhite', 'وميض أبيض', 'Flash to white', 'soft'], ['fadegrays', 'عبر الأبيض والأسود', 'Through grey', 'soft'], ['hblur', 'ضبابي', 'Blur', 'soft'],
  ['wipeleft', 'مسح لليسار', 'Wipe left', 'wipe'], ['wiperight', 'مسح لليمين', 'Wipe right', 'wipe'], ['wipeup', 'مسح لفوق', 'Wipe up', 'wipe'], ['wipedown', 'مسح لتحت', 'Wipe down', 'wipe'],
  ['wipetl', 'زاوية لفوق يسار', 'Corner to top left', 'wipe'], ['wipetr', 'زاوية لفوق يمين', 'Corner to top right', 'wipe'], ['wipebl', 'زاوية لتحت يسار', 'Corner to bottom left', 'wipe'], ['wipebr', 'زاوية لتحت يمين', 'Corner to bottom right', 'wipe'],
  ['diagtl', 'مايل لفوق يسار', 'Diagonal to top left', 'wipe'], ['diagtr', 'مايل لفوق يمين', 'Diagonal to top right', 'wipe'], ['diagbl', 'مايل لتحت يسار', 'Diagonal to bottom left', 'wipe'], ['diagbr', 'مايل لتحت يمين', 'Diagonal to bottom right', 'wipe'],
  ['radial', 'عقارب الساعة', 'Clock wipe', 'wipe'],
  ['slide', 'انزلاق لليسار', 'Slide left', 'push'], ['slideright', 'انزلاق لليمين', 'Slide right', 'push'], ['slideup', 'انزلاق لفوق', 'Slide up', 'push'], ['slidedown', 'انزلاق لتحت', 'Slide down', 'push'],
  ['whip', 'مسح ناعم لليسار', 'Soft wipe left', 'push'], ['smoothright', 'مسح ناعم لليمين', 'Soft wipe right', 'push'], ['smoothup', 'مسح ناعم لفوق', 'Soft wipe up', 'push'], ['smoothdown', 'مسح ناعم لتحت', 'Soft wipe down', 'push'],
  ['coverleft', 'تغطية لليسار', 'Cover left', 'push'], ['coverright', 'تغطية لليمين', 'Cover right', 'push'], ['coverup', 'تغطية لفوق', 'Cover up', 'push'], ['coverdown', 'تغطية لتحت', 'Cover down', 'push'],
  ['revealleft', 'كشف لليسار', 'Reveal left', 'push'], ['revealright', 'كشف لليمين', 'Reveal right', 'push'], ['revealup', 'كشف لفوق', 'Reveal up', 'push'], ['revealdown', 'كشف لتحت', 'Reveal down', 'push'],
  ['zoom', 'تكبير', 'Zoom in', 'shape'], ['circleopen', 'دائرة تنفتح', 'Circle open', 'shape'], ['circleclose', 'دائرة تتسكر', 'Circle close', 'shape'], ['circlecrop', 'دائرة سودة', 'Iris', 'shape'],
  ['vertopen', 'باب ينفتح', 'Doors open', 'shape'], ['vertclose', 'باب يتسكر', 'Doors close', 'shape'], ['horzopen', 'ستارة تنفتح', 'Blinds open', 'shape'], ['horzclose', 'ستارة تتسكر', 'Blinds close', 'shape'],
  ['squeezeh', 'ضغط من فوق وتحت', 'Squeeze flat', 'shape'], ['squeezev', 'ضغط من الجنبين', 'Squeeze thin', 'shape'],
  ['glitch', 'تشويش مربعات', 'Pixelate', 'fx'], ['hlslice', 'شرائح لليسار', 'Slices left', 'fx'], ['hrslice', 'شرائح لليمين', 'Slices right', 'fx'], ['vuslice', 'شرائح لفوق', 'Slices up', 'fx'], ['vdslice', 'شرائح لتحت', 'Slices down', 'fx'],
];
const TRANS_CATS = [['all', 'الكل', 'All'], ['soft', 'ناعمة', 'Soft'], ['wipe', 'مسح', 'Wipes'], ['push', 'انزلاق وتغطية', 'Slide & cover'], ['shape', 'أشكال', 'Shapes'], ['fx', 'شرائح وتشويش', 'Slices & pixels']];
// the little moving examples: two made-up pictures
function demoFrame(c, w, h, b) {
  const g = c.createLinearGradient(0, 0, w, h);
  if (b) { g.addColorStop(0, '#1d3f73'); g.addColorStop(1, '#3d8fb8'); } else { g.addColorStop(0, '#5a0f1a'); g.addColorStop(1, '#d9472e'); }
  c.fillStyle = g; c.fillRect(0, 0, w, h);
  c.fillStyle = b ? 'rgba(255,255,255,.85)' : 'rgba(255,230,200,.9)'; c.font = `800 ${Math.round(h * 0.5)}px Segoe UI, sans-serif`; c.textAlign = 'center'; c.textBaseline = 'middle';
  c.fillText(b ? 'B' : 'A', w / 2, h / 2 + 1);
}
function demoDraw(cv, id, p) {
  const c = cv.getContext('2d'), w = cv.width, h = cv.height;
  paintTrans(c, w, h, id, p, (x) => demoFrame(x, w, h, false), (x) => demoFrame(x, w, h, true));
}
let demoRun = null;
function demoPlay(cv) {
  if (demoRun) cancelAnimationFrame(demoRun.raf);
  const t0 = performance.now(), id = cv.dataset.demo;
  const step = () => {
    const k = ((performance.now() - t0) / 1600) % 1, p = clamp((k - 0.15) / 0.7, 0, 1); // hold A, play, hold B
    demoDraw(cv, id, p);
    demoRun = { cv, raf: requestAnimationFrame(step) };
  };
  step();
}
function demoStop(cv) { if (demoRun && demoRun.cv === cv) { cancelAnimationFrame(demoRun.raf); demoRun = null; } demoDraw(cv, cv.dataset.demo, 0.5); }
function edgeFadeBox() {
  const f = S.P.fade || { in: 0, out: 0 };
  return `<div class="tool"><h5>${T('بداية ونهاية الفيديو', 'Start and end of the video')}</h5>
    <div class="foot">${T('الفيديو كامل يطلع من الأسود ويختفي له، مع النصوص والملصقات والترجمة والموسيقى.', 'The whole video comes in from black and goes out to black, with the texts, stickers, captions and music.')}</div>
    <div class="grid2">${fld(T('يطلع من الأسود', 'Fade in'), (f.in || 0).toFixed(1) + 's', `<input type="range" id="pfIn" data-unit="s" min="0" max="5" step="0.1" value="${f.in || 0}">`)}${fld(T('يختفي للأسود', 'Fade out'), (f.out || 0).toFixed(1) + 's', `<input type="range" id="pfOut" data-unit="s" min="0" max="5" step="0.1" value="${f.out || 0}">`)}</div>
    <div class="row" style="gap:14px"><label class="chk"><input type="checkbox" id="pfPic" ${f.no_picture ? '' : 'checked'}> ${T('الصورة', 'Picture')}</label><label class="chk"><input type="checkbox" id="pfSnd" ${f.no_sound ? '' : 'checked'}> ${T('الصوت', 'Sound')}</label></div>
    <div class="foot">${T('صفر يعني بدون.', 'Zero means none.')}</div></div>`;
}
function bindEdgeFade(body) {
  const lblOf = (el, v) => { const b = el.closest('.fld') && el.closest('.fld').querySelector('label b'); if (b) b.textContent = v; };
  for (const [id, key] of [['pfIn', 'in'], ['pfOut', 'out']]) {
    const r = body.querySelector('#' + id); if (!r) continue;
    r.oninput = () => lblOf(r, (+r.value).toFixed(1) + 's');
    r.onchange = () => { commit(() => { S.P.fade = S.P.fade || { in: 0, out: 0 }; S.P.fade[key] = +r.value; }); seek(key === 'in' ? 0 : Math.max(0, outDur() - S.P.fade.out - 0.5)); };
  }
  for (const [id, key] of [['pfPic', 'no_picture'], ['pfSnd', 'no_sound']]) {
    const c = body.querySelector('#' + id); if (!c) continue;
    c.onchange = () => commit(() => { S.P.fade = S.P.fade || { in: 0, out: 0 }; if (c.checked) delete S.P.fade[key]; else S.P.fade[key] = true; });
  }
}
function renderTransRail(body) {
  const s = cutNear();
  const n = S.P.segments.length;
  body.innerHTML = edgeFadeBox() + (n < 2 ? `<div class="foot">${T('الانتقالات تنحط بين قطعتين. قص الفيديو أول («قص هني» تحت)، بعدين اضغط على المعيّن بين القطعتين.', 'Transitions go between two pieces. Split the video first ("Split here" below), then click the diamond between the pieces.')}</div>`
    : !s ? `<div class="foot">${T('اضغط على المعيّن ◆ بين قطعتين بالخط الزمني، واختار الانتقال هني.', 'Click the ◆ diamond between two pieces on the timeline, then pick the transition here.')}</div>`
      : `<h4>${T('الانتقال لهالقطعة', 'Transition into this piece')}</h4>`) +
    `<div class="chips" id="trCats">${TRANS_CATS.map(([k, ar, en]) => `<button class="chip${(S.trCat || 'all') === k ? ' on' : ''}" data-trcat="${k}">${T(ar, en)}${k === 'all' ? ` <b translate="no">${TRANS.length}</b>` : ''}</button>`).join('')}</div>` +
    `<div class="trans-grid">${usedFirst('tr', TRANS.filter((x) => (S.trCat || 'all') === 'all' || x[3] === S.trCat), (x) => x[0]).map(([id, ar, en]) => `<button class="trans-card${s && s.trans && s.trans.type === id ? ' on' : ''}" data-tr="${id}" ${s ? '' : 'aria-disabled="true"'}><canvas class="demo" data-demo="${id}" width="120" height="68"></canvas>${T(ar, en)}</button>`).join('')}</div>` +
    (s ? `<div class="fld" style="margin-top:12px"><label>${T('المدة', 'Length')}<b translate="no">${s.trans ? s.trans.dur.toFixed(2) : '0.50'}s</b></label><input type="range" id="trDur" data-unit="s" min="0.2" max="2" step="0.05" value="${s.trans ? s.trans.dur : 0.5}"></div>
      <button class="btn small ghost" data-tr="none">${T('بدون انتقال (قص مباشر)', 'No transition (straight cut)')}</button>
      <div class="row" style="margin-top:10px"><button class="btn small" onclick="applyTransAll()">${T('نفس الانتقال لكل القطع', 'Same transition everywhere')}</button></div>` : '');
  const dur = $('trDur');
  if (dur) dur.oninput = () => commit(() => { if (s.trans) s.trans.dur = +dur.value; });
  body.querySelectorAll('canvas[data-demo]').forEach((cv) => {
    demoDraw(cv, cv.dataset.demo, 0.5);
    const card = cv.closest('.trans-card');
    card.onmouseenter = () => demoPlay(cv); card.onmouseleave = () => demoStop(cv);
    card.onfocus = () => demoPlay(cv); card.onblur = () => demoStop(cv);
  });
  body.querySelectorAll('[data-trcat]').forEach((b) => { b.onclick = () => { S.trCat = b.dataset.trcat; renderRail(); }; });
  bindEdgeFade(body);
}
$('railBody').addEventListener('click', (e) => {
  const b = e.target.closest('[data-tr]'); if (!b) return;
  const near = cutNear(); if (!near) { toast(T('الانتقالات تنحط بين قطعتين. قص الفيديو أول.', 'Transitions go between two pieces. Split the video first.')); return; }
  const id = near.id, type = b.dataset.tr; if (type !== 'none') usedUp('tr', type); if (!S.sel || S.sel.id !== id) select('trans', id);
  commit(() => { const s = S.P.segments.find((x) => x.id === id); if (!s) return; if (type === 'none') delete s.trans; else s.trans = { type, dur: s.trans ? s.trans.dur : 0.5 }; });
  renderRail();
  const st = starts(), i = S.P.segments.findIndex((x) => x.id === id); if (i > 0) seek(Math.max(0, st[i] - 0.8));
});
function applyTransAll() {
  const s = cutNear(); if (!s || !s.trans) return;
  commit(() => S.P.segments.forEach((g, i) => { if (i > 0) g.trans = { ...s.trans }; }));
}

/* ------------------------------------------------------------ tools */
S.silence = { still: true, min: 1, busy: false, msg: '' };
S.capJob = { busy: false, msg: '', pct: 0, need: false };
function renderTools(body) {
  const W = S.whisper || {};
  const mic = S.P.tracks.findIndex((t) => t.kind === 'mic');
  const capTrack = S.capTrack != null ? S.capTrack : Math.max(mic, 0);
  const zl = S.P.zoom.level;
  body.innerHTML = `
  <div class="tool"><h5><svg><use href="#i-silence"/></svg>${T('حذف الفراغات', 'Remove dead time')}</h5>
    <p>${T('يدوّر على الأماكن اللي ما فيها كلام، ويشيلها ويجمع اللقطات الحية ورا بعض. تشوف اللي بينحذف قبل لا يتطبق.', 'Finds stretches with no talking, removes them and puts the live moments together. You see what goes before it applies.')}</p>
    <div class="seg wrap" id="silMode"><button data-v="1" class="${S.silence.still ? 'on' : ''}">${T('ما فيه كلام ولا حركة', 'No talking and no movement')}</button><button data-v="0" class="${S.silence.still ? '' : 'on'}">${T('ما فيه كلام بس', 'No talking only')}</button></div>
    <div class="fld" style="margin-top:8px"><label>${T('أقل مدة للفراغ', 'Shortest gap')}<b translate="no">${S.silence.min}s</b></label><input type="range" id="silMin" data-unit="s" min="0.1" max="8" step="0.1" value="${S.silence.min}"></div>
    ${S.cuts ? `<div class="foot c-warn" style="margin-bottom:8px">${S.silence.msg}</div><div class="row"><button class="btn small primary" onclick="applyCuts()">${T('احذفها', 'Remove them')}</button><button class="btn small ghost" onclick="S.cuts=null;renderAll()">${T('إلغاء', 'Cancel')}</button></div>`
      : `<button class="btn small" id="silRun" ${S.silence.busy ? 'disabled' : ''} onclick="runSilence()">${S.silence.busy ? T('جاري التحليل...', 'Analysing...') : T('حلّل المقطع', 'Analyse the clip')}</button><div class="foot">${esc(S.silence.msg)}</div>`}
  </div>
  <div class="tool"><h5><svg><use href="#i-cc"/></svg>${T('ترجمة تلقائية للكلام', 'Automatic captions')}</h5>
    <p>${T('يكتب كلامك من تراك المايك ويحطه على الفيديو. يشتغل على جهازك بدون إنترنت، وتقدر تعدّل الكلمات بعدين.', 'Writes what you say from the mic track onto the video. Works on your PC without the internet, and you can fix the words afterwards.')}</p>
    <div class="grid2"><select id="capTrack">${S.P.tracks.map((t, k) => `<option value="${k}"${k === capTrack ? ' selected' : ''}>${esc(t.title)}</option>`).join('')}</select>
      <select id="capLang"><option value="ar"${(S.P.captions.lang || 'ar') === 'ar' ? ' selected' : ''}>${T('عربي', 'Arabic')}</option><option value="en"${S.P.captions.lang === 'en' ? ' selected' : ''}>English</option><option value="auto"${S.P.captions.lang === 'auto' ? ' selected' : ''}>${T('يعرف اللغة بروحه', 'Detect the language')}</option></select></div>
    ${(S.P.captions.lang || 'ar') === 'ar' ? `<div class="seg wrap" id="capModel" style="margin-top:8px"><button data-v="gulf" class="${capOpt().model === 'gulf' ? 'on' : ''}">${T('خليجي (أدق للهجة)', 'Gulf dialect (more accurate)')}</button><button data-v="normal" class="${capOpt().model === 'normal' ? 'on' : ''}">${T('عادي', 'Standard')}</button></div>
    ${capOpt().model === 'gulf' && !W.gulf ? `<div class="foot">${T('أول مرة ينزل نموذج اللهجة (حوالي 870 ميغا) مرة وحدة.', 'The first time, the dialect model downloads once (about 870 MB).')}</div>` : ''}` : ''}
    <div class="fld" style="margin-top:8px"><label>${T('كلمات تبيها تنكتب صح', 'Words to spell right')}</label><input type="text" id="capWords" value="${esc(capOpt().words)}" placeholder="${T('مثال: سمايل، تاركوف، أبو فهد', 'e.g. Smile, Tarkov, Abu Fahad')}"></div>
    <div class="foot">${T('اكتبها صح مثل ما تبيها تطلع، مو الغلط، وافصل بينها بفاصلة.', 'Write them the right way, not the wrong one, separated by commas.')}</div>
    ${capOpt().fixes.length ? `<div class="fld" style="margin-top:8px"><label>${T('تصحيحات محفوظة', 'Saved fixes')}</label><div class="fix-chips">${capOpt().fixes.map(([f, w], i) => `<span class="fix-chip"><s>${esc(f)}</s>←<b>${esc(w) || T('(تنحذف)', '(removed)')}</b><button data-fixdel="${i}" title="${T('احذف التصحيح', 'Remove the fix')}">×</button></span>`).join('')}</div></div>` : ''}
    <label class="chk" style="margin-top:8px"><input type="checkbox" id="capSure" ${capOpt().all ? '' : 'checked'}> ${T('اكتب اللي متأكد منه بس', 'Write only what it is sure of')}</label>
    <div class="foot">${T('الكلمة اللي ما سمعها زين يحط مكانها نقط «…» بدل ما يكتبها غلط، والجملة اللي أغلبها مو واضح ما يكتبها. العربي يسمعه مرتين، فياخذ وقت أكثر.', 'A word it did not hear well becomes “…” instead of a wrong word, and a line that is mostly unclear is not written. Arabic is heard twice, so it takes longer.')}</div>
    ${S.capJob.need ? whisperPanel(W) : `<button class="btn small" style="margin-top:8px" ${S.capJob.busy ? 'disabled' : ''} onclick="runCaptions()">${S.capJob.busy ? T('جاري الكتابة...', 'Writing...') : (S.P.captions.lines || []).length ? T('اكتبها من جديد', 'Write them again') : T('اكتب الكلام', 'Write the words')}</button>`}
    ${S.capJob.busy || S.capJob.msg ? `<div class="prog"><i style="width:${Math.round(S.capJob.pct * 100)}%"></i></div><div class="foot">${esc(S.capJob.msg)}</div>` : ''}
    ${(S.P.captions.lines || []).length ? `<label class="chk"><input type="checkbox" id="capOn" ${S.P.captions.on ? 'checked' : ''}> ${T('اعرض الترجمة على الفيديو', 'Show captions on the video')}</label><button class="btn small ghost" onclick="select('cap', null, 0); $('insp').querySelector('[data-cline]').scrollIntoView({ block: 'center' })">${T('عدّل الكلمات والشكل', 'Edit the words and look')}</button>` : `<button class="btn small ghost" style="margin-top:8px" onclick="capAddLine()">${T('أو اكتبها بيدك: أضف سطر عند المؤشر', 'Or type it yourself: add a line at the playhead')}</button>`}
  </div>
  <div class="tool"><h5><svg><use href="#i-phone"/></svg>${T('نسخة طولية 9:16', 'Vertical 9:16')}</h5>
    <p>${T('للتيك توك والريلز والشورتس. اختار الشكل، وحدد مكان الكاميرا ووسط اللعب من المعاينة.', 'For TikTok, Reels and Shorts. Pick a layout and mark the camera and the middle of the game on the preview.')}</p>
    <label class="chk"><input type="checkbox" id="vOn" ${S.P.vertical.on ? 'checked' : ''}> ${T('خل الفيديو طولي', 'Make the video vertical')}</label>
    <div class="seg wrap" id="vLayout"><button data-v="split" class="${S.P.vertical.layout === 'split' ? 'on' : ''}">${T('الكاميرا فوق واللعب تحت', 'Camera on top, game below')}</button><button data-v="crop" class="${S.P.vertical.layout === 'crop' ? 'on' : ''}">${T('اللعب بس', 'Game only')}</button><button data-v="blur" class="${S.P.vertical.layout === 'blur' ? 'on' : ''}">${T('كامل مع خلفية مضبّبة', 'Whole picture, blurred behind')}</button></div>
    <div class="row wrap" style="margin-top:8px"><button class="btn small" onclick="editRects('cam')">${T('حدد الكاميرا', 'Mark the camera')}</button><button class="btn small" onclick="editRects('game')">${T('حدد وسط اللعب', 'Mark the game')}</button></div>
    ${S.rectMode ? `<div class="foot c-warn" style="margin-top:6px">${T('حرّك المربع وغيّر حجمه على المعاينة، بعدين اضغط «تم».', 'Move and resize the box on the preview, then press "Done".')} <button class="btn small primary" onclick="editRects('')">${T('تم', 'Done')}</button></div>` : ''}
  </div>
  <div class="tool"><h5><svg><use href="#i-mouse"/></svg>${T('تكبير يتبع الماوس', 'Zoom that follows the mouse')}</h5>
    <p>${S.cursor ? T('يكبّر بنعومة حول الماوس بالأماكن اللي تختارها، ويرجع لحاله.', 'Zooms in smoothly around the mouse where you choose, then back out.') : T('هالمقطع ما فيه مكان الماوس محفوظ (يتسجّل بالمقاطع الجديدة بس). التكبير بيكون على نص الشاشة.', "This clip has no saved mouse position (only new recordings have it). The zoom will be on the middle of the screen.")}</p>
    <div class="fld"><label>${T('قوة التكبير', 'Zoom strength')}<b translate="no">${zl.toFixed(1)}×</b></label><input type="range" id="zLevel" data-unit="×" min="1.2" max="3" step="0.1" value="${zl}"></div>
    <div class="row wrap"><button class="btn small" onclick="addZoomHere()"><svg><use href="#i-plus"/></svg>${T('كبّر هني', 'Zoom here')}</button>${S.cursor ? `<button class="btn small" onclick="autoZoom()">${T('تلقائي (لما تستخدم الماوس)', 'Automatic (when you use the mouse)')}</button>` : ''}</div>
    ${S.P.zoom.regions.map((r, i) => `<div class="list-item" style="margin-top:6px"><span class="nm" translate="no" dir="ltr">${fmt(r.from)} → ${fmt(r.to)}</span><button class="ibtn" data-t="${+r.from}" onclick="seekSrc(+this.dataset.t)" title="${T('روح له', 'Go there')}"><svg><use href="#i-play"/></svg></button><button class="ibtn" data-i="${i}" onclick="delZoom(+this.dataset.i)" title="${T('احذف', 'Delete')}"><svg><use href="#i-x"/></svg></button></div>`).join('')}
  </div>
  <div class="tool"><h5><svg><use href="#i-photo"/></svg>${T('صورة مصغرة', 'Thumbnail')}</h5>
    <p>${T('قوالب جاهزة ليوتيوب من لقطات الفيديو، تكتب عليها وتحط ملصقات وصور.', 'Ready templates for YouTube from the video’s frames, with your words, stickers and pictures.')}</p>
    <button class="btn small" onclick="openThumb()">${T('افتح صانع الصور المصغرة', 'Open the thumbnail maker')}</button>
  </div>`;
  const q = (id) => body.querySelector('#' + id);
  q('silMin').oninput = (e) => { S.silence.min = +e.target.value; e.target.previousElementSibling.querySelector('b').textContent = S.silence.min + 's'; };
  q('silMode').onclick = (e) => { const b = e.target.closest('button'); if (b) { S.silence.still = b.dataset.v === '1'; renderRail(); } };
  q('capTrack').onchange = (e) => { S.capTrack = +e.target.value; };
  q('capLang').onchange = (e) => { commit(() => { S.P.captions.lang = e.target.value; }); renderRail(); };
  if (q('capModel')) q('capModel').onclick = (e) => { const b = e.target.closest('button'); if (b) { capOpt().model = b.dataset.v; renderRail(); } };
  document.querySelectorAll('[data-fixdel]').forEach((b) => { b.onclick = () => delCapFix(+b.dataset.fixdel); });
  q('capSure').onchange = (e) => { capOpt().all = !e.target.checked; };
  q('capWords').onchange = (e) => { capOpt().words = e.target.value.trim(); call('stCapWords', capOpt().words).catch(() => {}); };
  if (q('capOn')) q('capOn').onchange = (e) => commit(() => { S.P.captions.on = e.target.checked; });
  q('vOn').onchange = (e) => setVertical(e.target.checked);
  q('vLayout').onclick = (e) => { const b = e.target.closest('button'); if (b) commit(() => { S.P.vertical.layout = b.dataset.v; if (b.dataset.v === 'split' && !S.P.vertical.cam) S.P.vertical.cam = defaultCam(); }); };
  q('zLevel').onchange = (e) => { commit(() => { S.P.zoom.level = +e.target.value; }); refreshZoom(); };
}
function whisperPanel(W) {
  const busy = S.capJob.dl;
  return `<div class="foot c-warn" style="margin:8px 0">${T('أول مرة: البرنامج يحتاج ينزّل أداة الكتابة (Whisper) ونموذج اللغة مرة وحدة، وبعدها يشتغل بدون إنترنت.', 'First time: the program needs to download the writing tool (Whisper) and its language model once; after that it works offline.')}</div>
    ${W.nvidia ? `<label class="chk"><input type="radio" name="wg" value="1" checked> ${T('على كرت الشاشة (أسرع، تحميل حوالي 1.3 جيجا)', 'On the graphics card (faster, about 1.3 GB to download)')}</label>
    <label class="chk"><input type="radio" name="wg" value="0"> ${T('على المعالج (تحميل حوالي 600 ميغا)', 'On the processor (about 600 MB to download)')}</label>` : `<div class="foot">${T('بيشتغل على المعالج (تحميل حوالي 600 ميغا).', 'It runs on the processor (about 600 MB to download).')}</div>`}
    <div class="row" style="margin-top:6px"><button class="btn small primary" ${busy ? 'disabled' : ''} onclick="getWhisper()">${T('نزّلها الحين', 'Download now')}</button>${busy ? `<button class="btn small ghost" onclick="call('stWhisperCancel')">${T('وقّف', 'Stop')}</button>` : ''}</div>`;
}
function getWhisper() {
  const r = document.querySelector('input[name=wg]:checked');
  S.capJob.dl = true; S.capJob.msg = T('يبدأ التحميل...', 'Starting the download...'); S.capJob.pct = 0; renderRail();
  call('stWhisperGet', r ? r.value === '1' : !!(S.whisper || {}).nvidia).catch(() => {});
}
function runSilence() {
  S.silence.busy = true; S.silence.msg = ''; renderRail();
  call('stSilence', S.P, S.silence.still, S.silence.min).catch(() => {});
}
function applyCuts() {
  const cuts = S.cuts; S.cuts = null;
  const before = outDur();
  commit(() => cutOut(cuts));
  toast(T(`انحذف ${fmt(before - outDur(), false)} من الفراغات ✓ تقدر ترجعها بزر التراجع.`, `Removed ${fmt(before - outDur(), false)} of dead time ✓ Undo brings it back.`));
}
// capLeft says how many words were left out for not being clear.
function capLeft(d) { return d.left ? T(` كلمات مو واضحة تركناها: ${d.left}`, ` Unclear words left out: ${d.left}`) : ''; }
function capOpt() {
  if (!S.capOpt) S.capOpt = {};
  if (S.capOpt.model !== 'normal') S.capOpt.model = 'gulf';
  if (typeof S.capOpt.words !== 'string') S.capOpt.words = '';
  if (!Array.isArray(S.capOpt.fixes)) S.capOpt.fixes = [];
  return S.capOpt;
}
// addCapFix saves a correction (wrong → right) that later captions get automatically.
function addCapFix(f, w) {
  f = (f || '').trim(); w = (w || '').trim();
  if (!f || f === w || f.length > 60 || w.length > 60) return;
  const o = capOpt();
  o.fixes = o.fixes.filter((x) => x[0] !== f).concat([[f, w]]);
  call('stCapFixes', o.fixes).catch(() => {});
}
function delCapFix(i) {
  const o = capOpt();
  o.fixes.splice(i, 1);
  call('stCapFixes', o.fixes).catch(() => {});
  renderRail();
}
// applyCapFixes puts the saved corrections on new lines (whole words only).
function applyCapFixes(lines) {
  const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  let n = 0;
  for (const [f, w] of capOpt().fixes) {
    let re;
    try { re = new RegExp('(?<![\\p{L}\\p{N}])' + esc(f) + '(?![\\p{L}\\p{N}])', 'gu'); } catch (e) { continue; }
    for (const l of lines) {
      const t = l.text.replace(re, () => { n++; return w; });
      if (t !== l.text) capSetText(l, t.replace(/\s+/g, ' ').trim());
    }
  }
  return n;
}
// addCapWord puts a corrected word in the user's list, so Whisper gets it next time.
function addCapWord(w) {
  w = (w || '').trim();
  if (!w || w.length > 40) return;
  const o = capOpt(), have = o.words.split(/[,،\n]/).map((x) => x.trim().toLowerCase());
  if (have.includes(w.toLowerCase())) return;
  o.words = o.words ? o.words + '، ' + w : w;
  call('stCapWords', o.words).catch(() => {});
}
function runCaptions() {
  S.capJob = { busy: true, pct: 0, msg: T('نجهّز الصوت...', 'Preparing the sound...') };
  const k = S.capTrack != null ? S.capTrack : Math.max(S.P.tracks.findIndex((t) => t.kind === 'mic'), 0);
  renderRail();
  const o = capOpt();
  call('stCaptions', S.P, k, S.P.captions.lang || 'ar', { model: o.model, words: o.words, all: !!o.all }).catch(() => {});
  S.P.captions.track = k;
}
function defaultCam() { const w = Math.round(S.clip.w * 0.22), h = Math.round(w * 9 / 16); return { x: 20, y: 20, w, h }; }
function setVertical(on) {
  commit(() => { S.P.vertical.on = on; if (on && !S.P.vertical.game) S.P.vertical.game = { x: Math.round(S.clip.w / 4), y: 0, w: Math.round(S.clip.w / 2), h: S.clip.h }; });
  document.querySelectorAll('#aspectSeg button').forEach((b) => b.classList.toggle('on', (b.dataset.v === '9') === on));
  layoutStage(); renderOverlaysAt(S.t, true);
}
$('aspectSeg').addEventListener('click', (e) => { const b = e.target.closest('button'); if (b) setVertical(b.dataset.v === '9'); });

// marking the camera / the game on the (16:9) picture
function editRects(kind) {
  S.rectMode = kind;
  const layer = $('rectLayer');
  if (!kind) { layer.hidden = true; layer.innerHTML = ''; if (S.rectWasVertical) setVertical(true); S.rectWasVertical = false; renderRail(); return; }
  if (S.P.vertical.on) { S.rectWasVertical = true; S.P.vertical.on = false; layoutStage(); document.querySelectorAll('#aspectSeg button').forEach((b) => b.classList.toggle('on', b.dataset.v === '16')); }
  if (kind === 'cam' && !S.P.vertical.cam) S.P.vertical.cam = defaultCam();
  if (kind === 'game' && !S.P.vertical.game) S.P.vertical.game = { x: Math.round(S.clip.w / 4), y: 0, w: Math.round(S.clip.w / 2), h: S.clip.h };
  layer.hidden = false;
  const r = S.P.vertical[kind], k = S.view.w / S.clip.w;
  layer.innerHTML = `<div class="rbox" style="left:${r.x * k}px;top:${r.y * k}px;width:${r.w * k}px;height:${r.h * k}px"><span>${kind === 'cam' ? T('الكاميرا', 'Camera') : T('وسط اللعب', 'Game')}</span><i></i></div>`;
  const box = layer.firstChild;
  box.onpointerdown = (ev) => {
    const before = JSON.stringify(S.P), resize = ev.target.tagName === 'I';
    const sx = ev.clientX, sy = ev.clientY, o = { ...r };
    box.setPointerCapture(ev.pointerId);
    box.onpointermove = (e) => {
      const dx = (e.clientX - sx) / k, dy = (e.clientY - sy) / k;
      if (resize) { r.w = Math.round(clamp(o.w + dx, 40, S.clip.w - r.x)); r.h = Math.round(clamp(o.h + dy, 40, S.clip.h - r.y)); }
      else { r.x = Math.round(clamp(o.x + dx, 0, S.clip.w - r.w)); r.y = Math.round(clamp(o.y + dy, 0, S.clip.h - r.h)); }
      Object.assign(box.style, { left: r.x * k + 'px', top: r.y * k + 'px', width: r.w * k + 'px', height: r.h * k + 'px' });
    };
    box.onpointerup = () => { box.onpointermove = null; if (JSON.stringify(S.P) !== before) { pushUndo(before); saveSoon(); } };
  };
  renderRail();
}

// zoom
function refreshZoom() {
  call('stZoomPath', S.P.zoom.regions, S.P.zoom.level).then((p) => { S.zoomParts = p || []; renderTimeline(); requestDraw(); }).catch(() => {});
}
function addZoomHere() {
  const L = locate(S.t), s = S.P.segments[L.i];
  const from = Math.max(s.in, L.src - 0.5), to = Math.min(s.out, L.src + 3.5);
  commit(() => S.P.zoom.regions.push({ from, to }));
  refreshZoom();
}
function autoZoom() {
  call('stAutoZoom').then((r) => {
    if (!r || !r.length) { toast(T('ما لقينا أماكن استخدمت فيها الماوس.', "We didn't find moments where you used the mouse.")); return; }
    commit(() => { S.P.zoom.regions = r; }); refreshZoom();
    toast(T(`انضاف تكبير بـ ${r.length} مكان ✓`, `Added zoom in ${r.length} places ✓`));
  }).catch(() => {});
}
function delZoom(i) { commit(() => S.P.zoom.regions.splice(i, 1)); refreshZoom(); }
function seekSrc(src) { const o = toOutput(src); if (o >= 0) seek(o); }

/* ------------------------------------------------------------ right panel: the selected thing */
const SPEEDS = [0.25, 0.5, 0.75, 1, 1.5, 2, 4];
function fld(label, val, input) { return `<div class="fld"><label>${label}${val != null ? `<b translate="no">${val}</b>` : ''}</label>${input}</div>`; }
function renderInspector(light) { renderInspector0(light); foldInsp($('insp')); }
function renderInspector0(light) {
  const box = $('insp'), s = S.sel;
  if (light && s && s.kind === 'ov' && document.activeElement && box.contains(document.activeElement)) return; // don't disturb typing
  if (!s) { inspTool(box); return; }
  if (s.kind === 'seg') { const g = S.P.segments.find((x) => x.id === s.id); if (g) { box.innerHTML = inspSeg(g); bindSeg(box, g); return; } }
  if (s.kind === 'gap') {
    const g = S.P.segments.find((x) => x.id === s.id);
    if (g && g.gap) {
      box.innerHTML = `<h3>${T('فراغ', 'Gap')}</h3><div class="sub" translate="no" dir="ltr">${fmt(g.gap)}</div>
        <p class="foot">${T('وقت فاضي بين قطع الفيديو: يطلع أسود وبدون صوت بالفيديو المحفوظ.', 'Empty time between video pieces: it comes out black with no sound in the saved video.')}</p>
        <button class="btn small" id="gapDel">${T('شيل الفراغ', 'Remove the gap')}</button>
        <p class="foot">${T('اللي بعده يرجع لورا ويلصق بالقطعة اللي قبله.', 'What comes after it moves back to meet the piece before.')}</p>`;
      $('gapDel').onclick = () => deleteSel();
      return;
    }
  }
  if (s.kind === 'ov') { const o = S.P.overlays.find((x) => x.id === s.id); if (o && isCover(o)) { box.innerHTML = inspCover(o); bindCover(box, o); return; } if (o) { box.innerHTML = inspOv(o); bindOv(box, o); return; } }
  if (s.kind === 'au') { const a = S.P.audio.find((x) => x.id === s.id); if (a) { box.innerHTML = inspAu(a); bindAu(box, a); return; } }
  if (s.kind === 'trk') { box.innerHTML = inspTrack(s.idx); bindTrack(box, s.idx); return; }
  if (s.kind === 'cap') { box.innerHTML = inspCaptions(); bindCaptions(box); return; }
  if (s.kind === 'trans') { p9Trans(box); return; }
  inspTool(box);
}
function inspProject() {
  const mic = S.P.tracks.some((t) => t.kind === 'mic');
  return `<h3>${T('المقطع', 'The clip')}</h3><div class="sub">${T('اختار أي شي بالخط الزمني عشان تعدّله. هني إعدادات المقطع كله.', 'Select anything on the timeline to edit it. These settings are for the whole clip.')}</div>
  <div class="foot" style="margin-bottom:10px">${T('الطول بعد التعديل', 'Length after editing')}: <b translate="no">${fmt(outDur(), false)}</b> · ${T('الأصلي', 'Original')}: <span translate="no">${fmt(S.clip.duration, false)}</span></div>
  <div class="foot" style="margin-bottom:10px">${T('صوت كل مصدر وكل تراك صوت بالمكسر تحت.', 'Each source and every audio track are on the mixer below.')}</div>
  ${mic ? fld(T('توطية الموسيقى لما تتكلم', 'Lower the music when you talk'), S.P.duck + '%', `<input type="range" id="pDuck" data-unit="%" min="0" max="90" step="5" value="${S.P.duck}">`) : ''}
  <div class="hr"></div>
  <button class="btn small ghost" onclick="resetProject()">${T('ارجع للمقطع الأصلي', 'Back to the original clip')}</button>`;
}
function bindProject(box) {
  box.querySelectorAll('[data-tvol]').forEach((r) => { r.oninput = () => { r.previousElementSibling.querySelector('b').textContent = r.value + '%'; }; r.onchange = () => commit(() => { S.P.tracks[+r.dataset.tvol].volume = +r.value; }); });
  const d = box.querySelector('#pDuck'); if (d) { d.oninput = () => { d.previousElementSibling.querySelector('b').textContent = d.value + '%'; }; d.onchange = () => commit(() => { S.P.duck = +d.value; }); }
}
// the studio's own language: the program keeps its own
async function studioLang() {
  if (S.exp && S.exp.running) { toast(T('استنى لين يخلص الحفظ.', 'Wait until saving is done.')); return; }
  try { await call('stSave', S.P); } catch (e) { /* kept by the autosave anyway */ }
  const ok = await call('stSetLang', EN ? 'ar' : 'en').catch(() => false);
  if (ok) location.reload();
}
async function resetProject() {
  if (!await modal(T('ترجع للمقطع الأصلي؟', 'Go back to the original clip?'), T('كل التعديلات على هالمقطع بتنمسح (القص والنصوص والأصوات). المقطع الأصلي نفسه ما يتغيّر.', 'All edits to this clip are cleared (cuts, text, sounds). The original clip itself never changes.'), T('امسح التعديلات', 'Clear the edits'))) return;
  const keep = S.P.media || [];
  const p = await call('stReset');
  if (!p) return;
  pushUndo(JSON.stringify(S.P), T('رجعت للمقطع الأصلي', 'Back to the original clip')); S.P = p; S.P.media = keep; afterHistory();
}
function inspSeg(g) {
  const i = S.P.segments.indexOf(g), m = g.src ? mediaOf(g.src) : null, L = pieceLook(g);
  return `<h3>${m ? T('فيديو: ', 'Video: ') + esc(m.name) : T('قطعة فيديو', 'Video piece') + ' ' + (i + 1)}</h3><div class="sub" translate="no" dir="ltr">${fmt(g.in)} → ${fmt(g.out)}</div>
  ${fld(T('السرعة', 'Speed'), g.speed + '×', `<div class="seg wrap" id="segSpeed">${SPEEDS.map((v) => `<button data-v="${v}" class="${g.speed === v ? 'on' : ''}">${v}×</button>`).join('')}</div>`)}
  <div class="grid2">${fld(T('يطلع من الأسود', 'Fade in from black'), (g.fade_in || 0).toFixed(1) + 's', `<input type="range" id="segFi" data-unit="s" min="0" max="${Math.min(10, segDur(g)).toFixed(1)}" step="0.1" value="${g.fade_in || 0}">`)}${fld(T('يختفي للأسود', 'Fade out to black'), (g.fade_out || 0).toFixed(1) + 's', `<input type="range" id="segFo" data-unit="s" min="0" max="${Math.min(10, segDur(g)).toFixed(1)}" step="0.1" value="${g.fade_out || 0}">`)}</div>
  <div class="foot">${T('والصوت يعلى وينزل معاه. تقدر تسحبها بعد من زوايا القطعة فوق بالخط الزمني.', 'The sound rises and falls with it. You can also drag them from the top corners of the piece on the timeline.')}</div>
  <div class="foot" style="margin:-4px 0 12px">${T('أسرع للمشي واللوت، وأبطأ للحظة الحلوة.', 'Faster for walking and looting, slower for the big moment.')}</div>
  <div class="row wrap" style="margin-bottom:4px">
    <button class="btn small${g.rev ? ' on' : ''}" id="segRev"><svg><use href="#i-reverse"/></svg>${g.rev ? T('رجّعه للأمام', 'Play it forwards') : T('شغّله بالعكس', 'Play it backwards')}</button>
    <button class="btn small" id="segFreeze"><svg><use href="#i-freeze"/></svg>${T('جمّد اللقطة عند المؤشر', 'Freeze the frame here')}</button>
    <button class="btn small${g.color ? ' on' : ''}" id="segColor"><svg><use href="#i-color"/></svg>${T('الألوان', 'Colours')}</button><button class="btn small${g.key ? ' on' : ''}" id="segKey"><svg><use href="#i-pip"/></svg>${T('شيل الخلفية', 'Remove the background')}</button>${bumpMade(g.src) ? `<button class="btn small" id="segBump"><svg><use href="#i-text"/></svg>${bumpKindOf(g.src) === 'intro' ? T('عدّل المقدمة', 'Change the intro') : T('عدّل الخاتمة', 'Change the outro')}</button>` : ''}</div>
  <div class="hr"></div>
  <div class="lbl" style="color:var(--muted);font-size:12.5px;margin-bottom:6px">${T('شكل الصورة', 'How the picture sits')}</div>
  ${fld(T('الصورة', 'Picture'), '', `<div class="seg wrap" id="lkFit"><button data-v="" class="${L.fit === 'fill' ? '' : 'on'}">${T('كاملة بحواف سوداء', 'Whole, black bars')}</button><button data-v="fill" class="${L.fit === 'fill' ? 'on' : ''}">${T('تعبّي الشاشة', 'Fill the screen')}</button></div>`)}
  ${fld(T('الحجم', 'Size'), Math.round((L.scale || 1) * 100) + '%', `<input type="range" id="lkScale" data-unit="%" min="5" max="500" step="1" value="${Math.round((L.scale || 1) * 100)}">`)}
  <!--more-->${fld(T('اللف', 'Turn'), (L.rot || 0) + '°', `<input type="range" id="lkRot" data-unit="°" min="-180" max="180" step="1" value="${L.rot || 0}">`)}
  <div class="row wrap" style="margin:-4px 0 10px"><button class="btn small ghost" data-lkturn="-90">↺ 90°</button><button class="btn small ghost" data-lkturn="90">↻ 90°</button></div>
  <div class="grid2">${fld(T('يمين ويسار', 'Left / right'), Math.round((L.x || 0) * 100) + '%', `<input type="range" id="lkX" data-unit="%" min="-100" max="100" step="1" value="${Math.round((L.x || 0) * 100)}">`)}${fld(T('فوق وتحت', 'Up / down'), Math.round((L.y || 0) * 100) + '%', `<input type="range" id="lkY" data-unit="%" min="-100" max="100" step="1" value="${Math.round((L.y || 0) * 100)}">`)}</div>
  <div class="row wrap" style="margin-bottom:6px"><button class="btn small ghost" id="lkCenter">${T('رجّعه للنص', 'Back to the middle')}</button><button class="btn small ghost" id="lkReset">${T('رجّع الشكل الأصلي', 'Original look')}</button></div>
  <div class="foot">${T('بالمعاينة بعد: اسحب الفيديو عشان تحركه، والزاوية تحت عشان تكبره أو تصغره، والدائرة فوق عشان تلفه.', 'In the preview too: drag the video to move it, the bottom corner to make it bigger or smaller, the top circle to turn it.')}</div>
  ${keysSection(g, 'seg')}
  <div class="hr"></div>
  <div class="lbl" style="color:var(--muted);font-size:12.5px;margin-bottom:4px">${T('اكتم بهالقطعة', 'Mute in this piece')}</div>
  ${S.P.tracks.map((t, k) => `<label class="chk"><input type="checkbox" data-smute="${k}" ${(g.mute || []).includes(k) ? 'checked' : ''}> ${esc(t.title)}</label>`).join('')}
  <button class="btn small" id="segDetach" style="margin-top:8px">${T('افصل الصوت عن الفيديو', 'Detach the sound')}</button>
  <button class="btn small" id="segLink" style="margin-top:8px"><svg><use href="#i-link"/></svg>${T('اربط الأصوات اللي تحتها', 'Link the sounds under it')}</button>
  ${linkedTo(g.id).length ? `<button class="btn small ghost" id="segUnlink" style="margin-top:8px">${T('فك الربط', 'Unlink')} (<span translate="no">${linkedTo(g.id).length}</span>)</button>` : ''}
  <!--/more--><div class="foot">${T('صوت القطعة ينحط بتراك صوت لحاله بنفس المكان، وتقدر تحركه أو تقصه أو تحذفه بروحه.', 'The piece’s sound goes to its own sound track at the same place, to move, trim or delete on its own.')}</div>
  <div class="hr"></div>
  <div class="row wrap"><button class="btn small" onclick="splitHere()"><svg><use href="#i-cut"/></svg>${T('قص عند المؤشر', 'Split at the playhead')}</button><button class="btn small danger" onclick="deleteSel()"><svg><use href="#i-del"/></svg>${T('احذف القطعة', 'Delete the piece')}</button></div>`;
}
// a piece's look: on the piece, or (once it moves over time) in the point at the playhead
function lookApply(g, fn) {
  g.look = g.look || {};
  if (!hasKeys(g)) { fn(g.look); return; }
  const L = { ...pieceLook(g) };
  fn(L);
  keyUpsert(g, keyTime(g, 'seg'), { x: L.x || 0, y: L.y || 0, scale: L.scale || 1, rot: L.rot || 0 });
}
// it changes live while a slider moves, and becomes one undo step when it's let go
function lookEdit(g, fn) {
  if (!S.lookBefore) S.lookBefore = JSON.stringify(S.P);
  lookApply(g, fn);
  requestDraw();
  if (hasKeys(g)) renderPieceBox();
}

/* movement over time: points on a piece (its source time) or an overlay (seconds
   from its start) with place, size and turn; in between they change gradually */
const KEY_EPS = 1 / 30;
const hasKeys = (it) => !!(it && it.keys && it.keys.length);
function keysAt(keys, at, lin) {
  const n = keys.length;
  if (at <= keys[0].at) return { ...keys[0] };
  if (at >= keys[n - 1].at) return { ...keys[n - 1] };
  let i = 1; while (keys[i].at < at) i++;
  const a = keys[i - 1], b = keys[i], span = b.at - a.at;
  let u = span > 1e-6 ? (at - a.at) / span : 1;
  if (!lin) u = u * u * (3 - 2 * u);
  const v = (k, d) => (a[k] ?? d) + ((b[k] ?? d) - (a[k] ?? d)) * u;
  return { at, x: v('x', 0), y: v('y', 0), scale: v('scale', 1), rot: v('rot', 0) };
}
function itemSpan(it, kind) { // where it is on the timeline
  if (kind === 'seg') { const a = starts()[S.P.segments.indexOf(it)]; return [a, a + segDur(it)]; }
  return [it.start, it.end];
}
function keyTime(it, kind, t = S.t) {
  if (kind === 'seg') return clamp(it.in + (t - itemSpan(it, kind)[0]) * (it.speed || 1), it.in, it.out);
  return clamp(t - it.start, 0, it.end - it.start);
}
function keyOutTime(it, kind, at) {
  return kind === 'seg' ? itemSpan(it, kind)[0] + (at - it.in) / (it.speed || 1) : it.start + at;
}
function keyUpsert(it, at, v) {
  it.keys = it.keys || [];
  let k = it.keys.find((x) => Math.abs(x.at - at) < KEY_EPS);
  if (!k) { k = { at }; it.keys.push(k); it.keys.sort((a, b) => a.at - b.at); }
  Object.assign(k, { x: v.x, y: v.y, scale: v.scale, rot: v.rot });
}
function pieceLook(s, t = S.t) {
  const L = s.look || {};
  if (!hasKeys(s)) return L;
  const k = keysAt(s.keys, keyTime(s, 'seg', t), s.key_lin);
  return { fit: L.fit, scale: k.scale, x: k.x, y: k.y, rot: k.rot };
}
function ovNow(o, t = S.t) { // an overlay's place, size (times its own) and turn
  if (!hasKeys(o)) return { x: o.x, y: o.y, scale: 1, rot: o.rot || 0 };
  return keysAt(o.keys, clamp(t - o.start, 0, o.end - o.start), o.key_lin);
}
function keyNowVals(it, kind) {
  if (kind === 'seg') { const L = pieceLook(it); return { x: L.x || 0, y: L.y || 0, scale: L.scale || 1, rot: L.rot || 0 }; }
  const v = ovNow(it); return { x: v.x, y: v.y, scale: v.scale, rot: v.rot };
}
function keyHereIdx(it, kind) {
  if (!hasKeys(it)) return -1;
  const [a, b] = itemSpan(it, kind); if (S.t < a - 1e-3 || S.t > b + 1e-3) return -1;
  const at = keyTime(it, kind); return it.keys.findIndex((k) => Math.abs(k.at - at) < KEY_EPS);
}
function keyAdd(it, kind) {
  const [a, b] = itemSpan(it, kind);
  if (S.t < a - 1e-3 || S.t > b + 1e-3) seek(a);
  if (keyHereIdx(it, kind) >= 0) return;
  const v = keyNowVals(it, kind);
  commit(() => keyUpsert(it, keyTime(it, kind), v), T('حطيت نقطة حركة', 'Added a movement point'));
  if ((it.keys || []).length === 1) toast(T('انحطت أول نقطة ✓ روح لوقت ثاني وغيّر الحجم أو المكان أو اللف.', 'First point added ✓ Go to another time and change the size, place or turn.'));
}
function keyDel(it, kind) {
  const i = keyHereIdx(it, kind); if (i < 0) return;
  if (it.keys.length === 1) { keysClear(it, kind); return; }
  commit(() => { it.keys.splice(i, 1); }, T('شلت نقطة حركة', 'Removed a movement point'));
}
// no more movement: it stays as it is at the playhead
function keysClear(it, kind) {
  const v = keyNowVals(it, kind);
  commit(() => {
    if (kind === 'seg') it.look = { ...(it.look || {}), x: v.x, y: v.y, scale: v.scale, rot: ((Math.round(v.rot) % 360) + 540) % 360 - 180 };
    else {
      it.x = clamp(v.x, 0, 1); it.y = clamp(v.y, 0, 1); it.rot = Math.round(v.rot);
      if (it.kind === 'text') { it.style = it.style || {}; it.style.size = clamp((it.style.size || 0.07) * v.scale, 0.015, 0.4); } else it.w = clamp(it.w * v.scale, 0.02, 1.5);
    }
    delete it.keys; delete it.key_lin;
  }, T('شلت كل نقاط الحركة', 'Removed all movement points'));
}
function keyJump(it, kind, d) {
  const ts = (it.keys || []).map((k) => keyOutTime(it, kind, k.at)).sort((a, b) => a - b);
  const nx = d > 0 ? ts.find((x) => x > S.t + 1e-3) : [...ts].reverse().find((x) => x < S.t - 1e-3);
  if (nx == null) return;
  if (S.playing) pause();
  seek(nx);
}
function keysSection(it, kind) {
  const keys = it.keys || [], here = keyHereIdx(it, kind) >= 0, [a, b] = itemSpan(it, kind);
  const pct = (t) => clamp((t - a) / Math.max(b - a, 1e-3), 0, 1) * 100;
  const dots = keys.map((k) => {
    const ot = keyOutTime(it, kind, k.at);
    if (ot < a - 1e-3 || ot > b + 1e-3) return '';
    return `<button class="kdot${Math.abs(ot - S.t) < KEY_EPS ? ' on' : ''}" style="left:${pct(ot)}%" data-kseek="${ot}" title="${fmt(ot)}" aria-label="${T('روح للنقطة', 'Go to the point')} ${fmt(ot)}"></button>`;
  }).join('');
  const how = kind === 'seg' ? T('غيّر الحجم أو المكان أو اللف', 'change the size, place or turn') : T('حرّكه أو كبّره أو لفّه بالمعاينة', 'move, resize or turn it in the preview');
  return `<div class="hr"></div>
  <div class="lbl" style="color:var(--muted);font-size:12.5px;margin-bottom:6px">${T('الحركة مع الوقت', 'Movement over time')}</div>
  <div class="kstrip" dir="ltr"><i class="kline"></i>${dots}<i class="kph" style="left:${pct(S.t)}%"></i></div>
  <div class="row wrap" style="margin:8px 0">
    <button class="btn small${here ? ' on' : ''}" id="kAdd"><span class="kdia"></span>${here ? T('فيه نقطة هني', 'Point here') : T('حط نقطة هني', 'Add a point here')}</button>
    <span class="row" dir="ltr" style="gap:4px"><button class="ibtn" id="kPrev" title="${T('النقطة اللي قبل', 'Previous point')}" aria-label="${T('النقطة اللي قبل', 'Previous point')}"${keys.length ? '' : ' disabled'}><svg><use href="#i-back"/></svg></button><button class="ibtn" id="kNext" title="${T('النقطة اللي بعد', 'Next point')}" aria-label="${T('النقطة اللي بعد', 'Next point')}"${keys.length ? '' : ' disabled'}><svg><use href="#i-fwd"/></svg></button></span>
    ${here ? `<button class="btn small ghost" id="kDel">${T('شيل هالنقطة', 'Remove this point')}</button>` : ''}
  </div>
  ${keys.length > 1 ? `<label class="chk"><input type="checkbox" id="kSmooth" ${it.key_lin ? '' : 'checked'}> ${T('حركة ناعمة: تبدأ وتوقف بهدوء', 'Smooth: starts and stops gently')}</label>` : ''}
  ${keys.length ? `<button class="btn small ghost" id="kClear" style="margin:6px 0">${T('شيل كل النقاط', 'Remove all points')}</button>` : ''}
  <div class="foot">${keys.length ? T('روح لوقت ثاني و', 'Go to another time and ') + how + T('، وتنحط نقطة جديدة بروحها. بين كل نقطتين يتحرك بالتدريج.', ': a new point is added by itself. Between two points it moves gradually.')
    : T('حط نقطة هني، بعدين روح لوقت ثاني و', 'Add a point here, then go to another time and ') + how + T(': يتحرك بينهم بالتدريج. مثل تكبير بطيء على لحظة الكيل.', ': it moves between them gradually. Like a slow zoom on the kill.')}</div>`;
}
function bindKeys(box, it, kind) {
  const q = (id) => box.querySelector('#' + id);
  if (!q('kAdd')) return;
  q('kAdd').onclick = () => keyAdd(it, kind);
  q('kPrev').onclick = () => keyJump(it, kind, -1);
  q('kNext').onclick = () => keyJump(it, kind, 1);
  if (q('kDel')) q('kDel').onclick = () => keyDel(it, kind);
  if (q('kClear')) q('kClear').onclick = () => keysClear(it, kind);
  if (q('kSmooth')) q('kSmooth').onchange = () => commit(() => { if (q('kSmooth').checked) delete it.key_lin; else it.key_lin = true; });
  box.querySelectorAll('[data-kseek]').forEach((b) => { b.onclick = () => { if (S.playing) pause(); seek(+b.dataset.kseek); }; });
}
// the panel follows the playhead while something with points is selected
let keysRaf = 0;
function keysRefresh() {
  if (S.playing || keysRaf || !S.sel || !['seg', 'ov'].includes(S.sel.kind) || !hasKeys(selItem())) return;
  keysRaf = requestAnimationFrame(() => {
    keysRaf = 0;
    const a = document.activeElement;
    if (a && $('insp').contains(a) && (a.type === 'range' || a.tagName === 'TEXTAREA')) return;
    renderInspector(true);
  });
}
function keyMarks(it, kind, w) {
  if (!hasKeys(it)) return '';
  return it.keys.map((k) => {
    const x = (kind === 'seg' ? (k.at - it.in) / (it.speed || 1) : k.at) * S.px;
    return x < -1 || x > w + 1 ? '' : `<i class="kd" style="left:${x}px" data-kt="${keyOutTime(it, kind, k.at)}" title="${T('نقطة حركة', 'Movement point')}"></i>`;
  }).join('');
}
function lookDone() {
  const before = S.lookBefore; S.lookBefore = null;
  if (!before) return;
  normalize();
  if (JSON.stringify(S.P) !== before) { pushUndo(before); saveSoon(); }
  renderAll();
}
function bindSeg(box, g) {
  const lab = (el, v) => { const b = el.closest('.fld') && el.closest('.fld').querySelector('label b'); if (b) b.textContent = v; };
  box.querySelector('#lkFit').onclick = (e) => { const b = e.target.closest('button'); if (b) commit(() => { g.look = g.look || {}; if (b.dataset.v) g.look.fit = 'fill'; else delete g.look.fit; }); };
  for (const [id, key, k, unit] of [['lkScale', 'scale', 100, '%'], ['lkRot', 'rot', 1, '°'], ['lkX', 'x', 100, '%'], ['lkY', 'y', 100, '%']]) {
    const r = box.querySelector('#' + id);
    r.oninput = () => { lookEdit(g, (L) => { L[key] = +r.value / k; }); lab(r, r.value + unit); };
    r.onchange = lookDone;
  }
  box.querySelectorAll('[data-lkturn]').forEach((b) => { b.onclick = () => commit(() => lookApply(g, (L) => { let a = (L.rot || 0) + +b.dataset.lkturn; if (a > 180) a -= 360; if (a < -180) a += 360; L.rot = a; })); });
  box.querySelector('#segKey').onclick = () => setRail('green');
  box.querySelector('#lkCenter').onclick = () => commit(() => lookApply(g, (L) => { L.x = 0; L.y = 0; }));
  box.querySelector('#lkReset').onclick = () => commit(() => { delete g.look; delete g.keys; delete g.key_lin; });
  bindKeys(box, g, 'seg');
  box.querySelector('#segDetach').onclick = () => detachAudio(g);
  box.querySelector('#segLink').onclick = () => linkUnder(g);
  if (box.querySelector('#segUnlink')) box.querySelector('#segUnlink').onclick = () => unlink(linkedTo(g.id));
  box.querySelector('#segRev').onclick = () => reverseSeg(g);
  if (box.querySelector('#segBump')) box.querySelector('#segBump').onclick = () => bumpOpen(null, null, bumpMade(g.src));
  box.querySelector('#segFreeze').onclick = () => freezeHere();
  box.querySelector('#segColor').onclick = () => setRail('color');
  const lbl = (el, v) => { const b = el.closest('.fld') && el.closest('.fld').querySelector('label b'); if (b) b.textContent = v; };
  for (const [id, key] of [['segFi', 'fade_in'], ['segFo', 'fade_out']]) {
    const r = box.querySelector('#' + id);
    r.oninput = () => lbl(r, (+r.value).toFixed(1) + 's');
    r.onchange = () => commit(() => { g[key] = +r.value; });
  }
  box.querySelector('#segSpeed').onclick = (e) => { const b = e.target.closest('button'); if (b) commit(() => { g.speed = +b.dataset.v; }); };
  box.querySelectorAll('[data-smute]').forEach((c) => { c.onchange = () => commit(() => { const k = +c.dataset.smute; g.mute = (g.mute || []).filter((x) => x !== k); if (c.checked) g.mute.push(k); }); });
}
function animSelect(id, v, out) {
  const pip = S.sel && S.sel.kind === 'ov' && (selItem() || {}).kind === 'video';
  const it = selItem() || {}, gif = it.kind === 'image' && /\.gif$/i.test(it.src || '');
  const outName = OUT_NAMES, list = ANIMS.filter(([k]) => !(out && ['type', 'words', 'drop'].includes(k)) && !((pip || gif) && ['type', 'pop', 'words', 'zoom', 'drop', 'spin'].includes(k)) && !(['type', 'words'].includes(k) && it.kind !== 'text'));
  return `<select id="${id}">${list.map(([k, ar, en]) => `<option value="${k}"${v === k ? ' selected' : ''}>${out && outName[k] ? T(...outName[k]) : T(ar, en)}</option>`).join('')}</select>`;
}
function inspOv(o) {
  const st = o.style || {}, rotNow = hasKeys(o) ? Math.round(ovNow(o).rot) : (o.rot || 0);
  const isText = o.kind === 'text';
  return `<h3>${isText ? T('نص', 'Text') : o.kind === 'video' ? (o.vt ? vtName(o.vt) : T('فيديو فوق الفيديو', 'Video on top')) : o.kind === 'image' ? T('صورة', 'Picture') : T('ملصق', 'Sticker')}</h3><div class="sub" translate="no" dir="ltr">${fmt(o.start)} → ${fmt(o.end)}</div>
  ${isText ? fld(T('الكلام', 'Words'), null, `<textarea id="ovText" dir="auto">${esc(o.text)}</textarea>`) +
    fld(T('شكل جاهز', 'Ready look'), null, `<select id="ovTpl"><option value="">${T('اختار شكل...', 'Pick a look...')}</option>${TEMPLATES.map((t) => `<option value="${t.id}">${T(t.ar, t.en)}</option>`).join('')}</select>`) +
    `<div class="grid2">${fld(T('الخط', 'Font'), null, `<select id="ovFont">${FONTS.map(([f, n, en]) => `<option value="${esc(f)}"${st.font === f ? ' selected' : ''} style="font-family:'${esc(f)}'">${esc(n)}${en === 'en' ? T(' (إنجليزي بس)', ' (English only)') : ''}</option>`).join('')}</select>`)}
      ${fld(T('اللون', 'Colour'), null, `<div class="row"><input type="color" id="ovColor" value="${toHex(st.color || '#ffffff')}"><input type="color" id="ovStroke" value="${toHex(st.stroke || '#000000')}" title="${T('لون الحدود', 'Outline colour')}"></div>`)}</div>
    ${fld(T('حجم الخط', 'Text size'), Math.round((st.size || 0.07) * 1000) / 10, `<input type="range" id="ovSize" data-show="100" min="0.02" max="0.3" step="0.005" value="${st.size || 0.07}">`)}
    <!--more-->${fld(T('سماكة الحدود', 'Outline'), null, `<input type="range" id="ovSw" data-show="100" min="0" max="0.35" step="0.01" value="${st.sw || 0}">`)}
    <div class="row wrap"><label class="chk"><input type="checkbox" id="ovShadow" ${st.shadow ? 'checked' : ''}> ${T('ظل', 'Shadow')}</label><label class="chk"><input type="checkbox" id="ovBox" ${st.box ? 'checked' : ''}> ${T('خلفية', 'Background')}</label><input type="color" id="ovBoxColor" value="${toHex(st.box || '#e01426')}"></div><!--/more-->`
    : fld(T('الحجم', 'Size'), Math.round(o.w * 100) + '%', `<input type="range" id="ovW" data-show="100" data-unit="%" min="0.03" max="1" step="0.01" value="${o.w}">`)}
  ${o.kind === 'video' ? pipFields(o) : ''}
  <!--more-->${fld(T('الميلان', 'Rotation'), rotNow + '°', `<input type="range" id="ovRot" data-unit="°" min="-180" max="180" step="1" value="${rotNow}">`)}<!--/more-->
  ${o.kind === 'video' ? '' : `<div class="row wrap" style="margin-bottom:8px"><button class="btn small" id="ovSee"><svg><use href="#i-play"/></svg>${T('شوف الحركة', 'See the move')}</button><button class="btn small" id="ovMoves">${T('كل الحركات بالصور', 'All moves in pictures')}</button>${isText ? `<button class="btn small" id="ovFonts">${T('كل الخطوط', 'All fonts')}</button>` : ''}</div>`}<div class="grid2">${fld(T('الدخول', 'In'), null, animSelect('ovIn', o.in, false))}${fld(T('الخروج', 'Out'), null, animSelect('ovOut', o.out, true))}</div>
  ${o.kind === 'video' || /\.gif$/i.test(o.kind === 'image' ? o.src : '') ? '' : fld(T('حركة مستمرة', 'Keeps moving'), null, `<select id="ovLoop"><option value="">${T('بدون', 'None')}</option>${LOOPS.map(([k, ar, en]) => `<option value="${k}"${o.loop === k ? ' selected' : ''}>${T(ar, en)}</option>`).join('')}</select>`)}
  <!--more--><div class="grid2">${fld(T('يبدأ', 'Starts'), null, `<input type="number" id="ovStart" step="0.1" min="0" value="${o.start.toFixed(2)}">`)}${fld(T('ينتهي', 'Ends'), null, `<input type="number" id="ovEnd" step="0.1" min="0" value="${o.end.toFixed(2)}">`)}</div>
  ${keysSection(o, 'ov')}<!--/more-->
  <div class="hr"></div>
  <div class="row wrap"><button class="btn small" onclick="ovFromHere()">${T('يبدأ من المؤشر', 'Start at the playhead')}</button><button class="btn small" data-vt="${o.vt ? 1 : ''}" onclick="this.dataset.vt ? duplicateSel() : dupOv()">${T('نسخة ثانية', 'Duplicate')}</button><button class="btn small danger" onclick="deleteSel()"><svg><use href="#i-del"/></svg>${T('احذف', 'Delete')}</button></div>`;
}
function toHex(c) {
  if (/^#[0-9a-f]{6}$/i.test(c)) return c;
  const m = String(c).match(/\d+/g); if (!m) return '#ffffff';
  return '#' + m.slice(0, 3).map((x) => (+x).toString(16).padStart(2, '0')).join('');
}
function bindOv(box, o) {
  const q = (id) => box.querySelector('#' + id);
  const live = (fn) => () => { fn(); renderOverlaysAt(S.t); renderTimeline(); };
  // sliders: live while moving, one undo step when let go
  const liveU = (fn) => () => { if (!S.liveBefore) S.liveBefore = JSON.stringify(S.P); live(fn)(); };
  const done = () => { const b = S.liveBefore; S.liveBefore = null; normalize(); if (b && JSON.stringify(S.P) !== b) { pushUndo(b); saveSoon(); } renderAll(); };
  const save = (fn) => () => commit(fn);
  const st = () => (o.style = o.style || {});
  if (q('ovText')) {
    let before = null;
    q('ovText').onfocus = () => { before = JSON.stringify(S.P); };
    q('ovText').oninput = live(() => { o.text = q('ovText').value; });
    q('ovText').onblur = () => { if (before && JSON.stringify(S.P) !== before) { pushUndo(before); saveSoon(); } before = null; };
    q('ovFont').onchange = save(() => { st().font = q('ovFont').value; needFont(st().font); });
    q('ovColor').onchange = save(() => { st().color = q('ovColor').value; delete st().grad; });
    q('ovStroke').onchange = save(() => { st().stroke = q('ovStroke').value; if (!st().sw) st().sw = 0.12; });
    q('ovSize').oninput = liveU(() => { st().size = +q('ovSize').value; }); q('ovSize').onchange = done;
    q('ovSw').oninput = liveU(() => { st().sw = +q('ovSw').value; }); q('ovSw').onchange = done;
    q('ovShadow').onchange = save(() => { st().shadow = q('ovShadow').checked; });
    q('ovBox').onchange = save(() => { st().box = q('ovBox').checked ? q('ovBoxColor').value : ''; });
    q('ovBoxColor').onchange = save(() => { if (st().box) st().box = q('ovBoxColor').value; });
  } else { q('ovW').oninput = liveU(() => { o.w = +q('ovW').value; }); q('ovW').onchange = done; }
  q('ovRot').oninput = liveU(() => { if (hasKeys(o)) keyUpsert(o, keyTime(o, 'ov'), { ...ovNow(o), rot: +q('ovRot').value }); else o.rot = +q('ovRot').value; }); q('ovRot').onchange = done;
  bindKeys(box, o, 'ov');
  if (o.kind === 'video') bindPip(box, o, liveU, done);
  if (q('ovSee')) q('ovSee').onclick = () => fxPlay(o);
  if (q('ovMoves')) q('ovMoves').onclick = () => { S.textTab = 'in'; setRail('text'); };
  if (q('ovFonts')) q('ovFonts').onclick = () => { S.textTab = 'fonts'; setRail('text'); };
  if (q('ovLoop')) q('ovLoop').onchange = () => { commit(() => { if (q('ovLoop').value) o.loop = q('ovLoop').value; else delete o.loop; }); fxPlay(o, 'loop'); };
  if (q('ovTpl')) q('ovTpl').onchange = save(() => { const t = TEMPLATES.find((x) => x.id === q('ovTpl').value); if (t) needFont(t.style.font); if (t) o.style = { ...JSON.parse(JSON.stringify(t.style)), size: st().size || t.style.size }; });
  q('ovIn').onchange = () => { commit(() => { o.in = q('ovIn').value; }); fxPlay(o, 'in'); }; q('ovOut').onchange = () => { commit(() => { o.out = q('ovOut').value; }); fxPlay(o, 'out'); };
  q('ovStart').onchange = save(() => { const len = o.end - o.start; o.start = Math.max(0, +q('ovStart').value); o.end = Math.max(o.start + 0.1, o.vt ? o.start + len : Math.min(o.start + len, outDur())); if (o.vt) { o.start = vtFit(o.vt, o.id, o.start, len); o.end = o.start + len; } });
  q('ovEnd').onchange = save(() => { o.end = Math.max(o.start + 0.1, +q('ovEnd').value); });
}
function ovFromHere() { const o = S.P.overlays.find((x) => x.id === S.sel.id); if (!o) return; commit(() => { const len = o.end - o.start; o.start = o.vt ? vtFit(o.vt, o.id, S.t, len) : S.t; o.end = o.vt ? o.start + len : Math.min(outDur(), S.t + len); }); }
function dupOv() {
  const o = S.P.overlays.find((x) => x.id === S.sel.id); if (!o) return;
  const c = JSON.parse(JSON.stringify(o)); c.id = uid('o'); c.x = clamp(c.x + 0.04, 0, 1); c.y = clamp(c.y + 0.04, 0, 1);
  commit(() => S.P.overlays.push(c)); select('ov', c.id);
}
function inspAu(a) {
  return `<h3>${a.kind === 'music' ? T('موسيقى', 'Music') : T('مؤثر صوتي', 'Sound effect')}</h3><div class="sub">${esc(a.name)}</div>
  ${fld(T('الصوت', 'Volume'), a.volume + '%', `<input type="range" id="auVol" data-unit="%" min="0" max="200" step="1" value="${a.volume}">`)}
  <!--more--><div class="grid2">${fld(T('يبدأ بالتدريج', 'Fade in'), a.fade_in.toFixed(1) + 's', `<input type="range" id="auFi" data-unit="s" min="0" max="5" step="0.1" value="${a.fade_in}">`)}${fld(T('يختفي بالتدريج', 'Fade out'), a.fade_out.toFixed(1) + 's', `<input type="range" id="auFo" data-unit="s" min="0" max="5" step="0.1" value="${a.fade_out}">`)}</div>
  ${(S.P.audio_tracks || 1) > 1 ? fld(T('التراك', 'Track'), null, `<select id="auTrack">${[...Array(S.P.audio_tracks)].map((_, k) => `<option value="${k}"${(a.track || 0) === k ? ' selected' : ''}>${T(`تراك صوت ${k + 1}`, `Audio track ${k + 1}`)}</option>`).join('')}</select>`) : ''}
  <div class="grid2">${fld(T('يبدأ عند', 'Starts at'), null, `<input type="number" id="auStart" step="0.1" min="0" value="${a.start.toFixed(2)}">`)}${fld(T('المدة', 'Length'), null, `<input type="number" id="auLen" step="0.1" min="0.1" value="${a.len.toFixed(2)}">`)}</div><!--/more-->
  ${a.kind === 'music' ? `<div class="foot" style="margin-bottom:10px">${T('الموسيقى تنزل لحالها لما تتكلم (تقدر تغيّر النسبة من إعدادات المقطع).', 'Music goes down by itself when you talk (change how much in the clip settings).')}</div>` : ''}
  <div class="row wrap" style="margin-bottom:8px">${a.link ? `<button class="btn small on" id="auUnlink"><svg><use href="#i-link"/></svg>${T('مربوط بالفيديو · فك الربط', 'Linked to the video · Unlink')}</button>` : `<button class="btn small" id="auLink"><svg><use href="#i-link"/></svg>${T('اربطه بالفيديو اللي فوقه', 'Link it to the video above it')}</button>`}</div>
  <div class="foot" style="margin-bottom:10px">${T('المربوط يتحرك وينقص وينحذف مع قطعة الفيديو.', 'A linked sound moves, gets cut and is deleted with its video piece.')}</div>
  ${a.len > 4 ? beatPanel(a) + '<div class="hr"></div>' : ''}
  <div class="row wrap"><button class="btn small" onclick="auFromHere()">${T('يبدأ من المؤشر', 'Start at the playhead')}</button><button class="btn small danger" onclick="deleteSel()"><svg><use href="#i-del"/></svg>${T('احذف', 'Delete')}</button></div>`;
}
function bindAu(box, a) {
  const q = (id) => box.querySelector('#' + id);
  const lbl = (el, v) => { el.previousElementSibling.querySelector('b').textContent = v; };
  q('auVol').oninput = () => lbl(q('auVol'), q('auVol').value + '%'); q('auVol').onchange = () => commit(() => { a.volume = +q('auVol').value; });
  q('auFi').oninput = () => lbl(q('auFi'), (+q('auFi').value).toFixed(1) + 's'); q('auFi').onchange = () => commit(() => { a.fade_in = +q('auFi').value; });
  q('auFo').oninput = () => lbl(q('auFo'), (+q('auFo').value).toFixed(1) + 's'); q('auFo').onchange = () => commit(() => { a.fade_out = +q('auFo').value; });
  if (q('auTrack')) q('auTrack').onchange = () => commit(() => { a.track = +q('auTrack').value; });
  if (q('auLink')) q('auLink').onclick = () => linkSound(a);
  if (q('auUnlink')) q('auUnlink').onclick = () => unlink([a]);
  bindBeat(box, a);
  q('auStart').onchange = () => commit(() => { a.start = Math.max(0, +q('auStart').value); linkAnchor(a); });
  q('auLen').onchange = () => commit(() => { a.len = Math.max(0.1, +q('auLen').value); });
}
function auFromHere() { const a = S.P.audio.find((x) => x.id === S.sel.id); if (a) commit(() => { a.start = S.t; linkAnchor(a); }); }
function inspTrack(k) {
  const t = S.P.tracks[k];
  return `<h3>${esc(t.title)}</h3><div class="sub">${{ mic: T('المايك', 'Microphone'), game: T('صوت اللعبة', 'Game sound'), voice: T('محادثة صوتية', 'Voice chat'), other: T('مصدر صوت', 'Sound source') }[t.kind]}</div>
  ${fld(T('الصوت', 'Volume'), t.volume + '%', `<input type="range" id="trVol" data-unit="%" min="0" max="200" step="1" value="${t.volume}">`)}
  <label class="chk"><input type="checkbox" id="trMute" ${t.mute ? 'checked' : ''}> ${T('اكتمه بكل المقطع', 'Mute it in the whole clip')}</label>
  <div class="foot">${T('عشان تكتمه بقطعة وحدة بس: اختار القطعة بالخط الزمني.', 'To mute it in one piece only: select that piece on the timeline.')}</div>`;
}
function bindTrack(box, k) {
  const v = box.querySelector('#trVol');
  v.oninput = () => { v.previousElementSibling.querySelector('b').textContent = v.value + '%'; };
  v.onchange = () => commit(() => { S.P.tracks[k].volume = +v.value; });
  box.querySelector('#trMute').onchange = (e) => commit(() => { S.P.tracks[k].mute = e.target.checked; });
}
function inspCaptions() {
  const st = capStyle(), lines = S.P.captions.lines || [], cur = S.sel && S.sel.kind === 'cap' ? S.sel.idx || 0 : lines.findIndex((l) => S.t >= l.from && S.t < l.to);
  return `<h3>${T('الترجمة', 'Captions')}</h3><div class="sub">${T('عدّل أي كلمة غلط، والشكل يتطبق على كل الأسطر.', 'Fix any wrong word; the look applies to every line.')}</div>
  <button class="btn small" id="cAdd" style="margin-bottom:8px"><svg><use href="#i-plus"/></svg>${T('أضف سطر عند المؤشر', 'Add a line at the playhead')}</button>
  <div class="lbl">${T('أشكال جاهزة (وقف بالماوس تشوفها)', 'Ready looks (point to see them)')}</div>${capLookCards()}
  <div class="grid2">${fld(T('الكلمة وقت ما تنقال', 'The word being said'), null, `<select id="cWord">${CAP_WORDS.map(([k, ar, en]) => `<option value="${k}"${(st.word || '') === k ? ' selected' : ''}>${T(ar, en)}</option>`).join('')}</select>`)}
    ${fld(T('كم كلمة بالشاشة', 'Words on screen'), null, `<select id="cChunk">${[[0, 'السطر كامل', 'Whole line'], [1, '1', '1'], [2, '2', '2'], [3, '3', '3'], [4, '4', '4'], [5, '5', '5'], [6, '6', '6']].map(([k, ar, en]) => `<option value="${k}"${(st.chunk || 0) === k ? ' selected' : ''}>${T(ar, en)}</option>`).join('')}</select>`)}</div>
  ${st.word && st.word !== 'dim' ? fld(T('لون الكلمة', 'Colour of the word'), null, `<input type="color" id="cHi" value="${toHex(st.hi || '#ffe11a')}">`) : ''}
  <!--more--><div class="grid2">${fld(T('الخط', 'Font'), null, `<select id="cFont">${FONTS.map(([f, n]) => `<option value="${esc(f)}"${st.font === f ? ' selected' : ''}>${esc(n)}</option>`).join('')}</select>`)}
    ${fld(T('اللون', 'Colour'), null, `<div class="row"><input type="color" id="cColor" value="${toHex(st.color)}"><input type="color" id="cStroke" value="${toHex(st.stroke || '#000000')}" title="${T('لون الحدود', 'Outline colour')}"></div>`)}</div>
  ${fld(T('حجم الخط', 'Text size'), null, `<input type="range" id="cSize" data-show="100" min="0.03" max="0.1" step="0.002" value="${st.size}">`)}
  ${fld(T('المكان من فوق لتحت', 'Height on screen'), null, `<input type="range" id="cPos" data-show="100" data-unit="%" min="0.1" max="0.92" step="0.01" value="${st.pos}">`)}
  <label class="chk"><input type="checkbox" id="cBox" ${st.box ? 'checked' : ''}> ${T('خلفية سوداء ورا الكلام', 'Black background behind the words')}</label><!--/more-->
  <div class="hr"></div>
  <div class="stack"><input type="text" id="cFind" placeholder="${T('الكلمة الغلط', 'Wrong word')}"><input type="text" id="cWith" placeholder="${T('الكلمة الصح', 'Right word')}"></div>
  <button class="btn small" id="cRepl" style="margin-top:6px">${T('بدّلها بكل الأسطر', 'Replace in every line')}</button>
  <div class="foot">${T('البرنامج يحفظ التصحيح، وبالمقاطع الجاية يبدّل هالكلمة بروحه.', 'The fix is saved, and in later clips this word is replaced automatically.')}</div>
  <div class="hr"></div>
  <div style="max-height:46vh;overflow:auto">${lines.map((l, i) => `<div class="list-item" style="flex-direction:column;align-items:stretch${i === cur ? ';border-color:var(--accent)' : ''}"><div class="row"><button class="ibtn" data-cgo="${i}"><svg><use href="#i-play"/></svg></button><span class="cap-times" dir="ltr" translate="no"><input type="text" class="cap-t" data-ct="${i}" data-end="0" value="${fmt(l.from)}" title="${T('وقت البداية', 'Start time')}"> → <input type="text" class="cap-t" data-ct="${i}" data-end="1" value="${fmt(l.to)}" title="${T('وقت النهاية', 'End time')}"></span><span class="spacer"></span><button class="ibtn" data-cdel="${i}"><svg><use href="#i-x"/></svg></button></div><textarea data-cline="${i}" dir="auto" style="min-height:38px">${esc(l.text)}</textarea></div>`).join('')}</div>`;
}
function bindCaptions(box) {
  const q = (id) => box.querySelector('#' + id);
  const st = () => (S.P.captions.style = Object.assign({}, CAP_STYLE, S.P.captions.style || {}));
  bindCapLooks(box); q('cAdd').onclick = () => capAddLine();
  q('cWord').onchange = () => commit(() => { st().word = q('cWord').value; if (!st().hi) st().hi = '#ffe11a'; }); q('cChunk').onchange = () => commit(() => { st().chunk = +q('cChunk').value; });
  if (q('cHi')) q('cHi').onchange = () => commit(() => { st().hi = q('cHi').value; });
  q('cFont').onchange = () => commit(() => { st().font = q('cFont').value; });
  q('cColor').onchange = () => commit(() => { st().color = q('cColor').value; });
  q('cStroke').onchange = () => commit(() => { st().stroke = q('cStroke').value; });
  q('cSize').onchange = () => commit(() => { st().size = +q('cSize').value; });
  q('cPos').onchange = () => commit(() => { st().pos = +q('cPos').value; });
  q('cBox').onchange = () => commit(() => { st().box = q('cBox').checked ? 'rgba(0,0,0,0.72)' : ''; });
  q('cRepl').onclick = () => {
    const f = q('cFind').value.trim(), w = q('cWith').value.trim();
    if (!f) { q('cFind').focus(); return; }
    let n = 0;
    const lines = S.P.captions.lines || [];
    const hits = lines.filter((l) => l.text.includes(f)).length;
    if (!hits) { toast(T('ما لقينا هالكلمة بالأسطر.', "That word isn't in the lines.")); return; }
    commit(() => { lines.forEach((l) => { const c = l.text.split(f).length - 1; if (c) { n += c; capSetText(l, l.text.split(f).join(w).replace(/\s+/g, ' ').trim()); } }); });
    addCapWord(w);
    addCapFix(f, w);
    toast(T(`تبدّلت ${n} مرة ✓ وانحفظ التصحيح للمقاطع الجاية.`, `Replaced ${n} times ✓ The fix is saved for later clips.`));
  };
  box.querySelectorAll('[data-cline]').forEach((ta) => { ta.onchange = () => commit(() => { capSetText(S.P.captions.lines[+ta.dataset.cline], ta.value); }); });
  box.querySelectorAll('[data-ct]').forEach((inp) => {
    inp.onchange = () => {
      const i = +inp.dataset.ct, l = S.P.captions.lines[i], end = inp.dataset.end === '1', t = parseTime(inp.value);
      if (!l || !isFinite(t)) { if (l) inp.value = fmt(end ? l.to : l.from); return; }
      const [lo, hi] = capRoom(i);
      commit(() => { if (end) l.to = Math.round(clamp(t, l.from + 0.2, hi) * 100) / 100; else capSetFrom(l, Math.round(clamp(t, lo, l.to - 0.2) * 100) / 100, l.w && [...l.w], l.from); });
    };
    inp.onkeydown = (e) => { if (e.key === 'Enter') inp.blur(); e.stopPropagation(); };
  });
  box.querySelectorAll('[data-cgo]').forEach((b) => { b.onclick = () => seek(S.P.captions.lines[+b.dataset.cgo].from + 0.01); });
  box.querySelectorAll('[data-cdel]').forEach((b) => { b.onclick = () => commit(() => S.P.captions.lines.splice(+b.dataset.cdel, 1)); });
}

/* ------------------------------------------------------------ saving the video */
const PRESETS = [
  ['copy', 'بدون فقد جودة', 'No quality loss', 'أسرع شي: ينسخ القطع مثل ما هي. للقص بس.', 'Fastest: copies the pieces as they are. Cuts only.'],
  ['yt1080', 'يوتيوب 1080p', 'YouTube 1080p', 'جودة عالية، H.264، لحد 60 فريم.', 'High quality, H.264, up to 60 fps.'],
  ['yt4k', 'يوتيوب 4K', 'YouTube 4K', 'أعلى جودة، H.265. يوتيوب يعطي فيديوهات 4K جودة أحسن.', 'Best quality, H.265. YouTube gives 4K uploads better quality.'],
  ['social', 'تيك توك وريلز', 'TikTok & Reels', 'متوازن للنشر بالجوال. خله طولي من فوق لو تبي 9:16.', 'Balanced for phones. Switch to vertical at the top for 9:16.'],
  ['light', 'دسكورد (أقل من 10 ميغا)', 'Discord (under 10 MB)', 'يصغّر الحجم عشان يترفع بدون نيترو.', 'Shrinks the file so it uploads without Nitro.'],
];
S.exp = { preset: 'yt1080', running: false, loud: '', multi: false, picks: ['yt1080'], queue: [], results: [], total: 1 };
// evening the sound to a platform's loudness when saving: chosen by the preset unless picked
const LOUDS = [['off', () => T('بدون تغيير', 'Leave as is'), ''], ['youtube', () => 'YouTube', '-14 LUFS'], ['tiktok', () => 'TikTok', '-14 LUFS'], ['twitch', () => 'Twitch', '-14 LUFS']];
function expLoud() {
  if (S.exp.preset === 'copy') return 'off';
  if (S.exp.loud) return S.exp.loud;
  return { yt1080: 'youtube', yt4k: 'youtube', social: 'tiktok' }[S.exp.preset] || 'off';
}
function loudRow() {
  const way = fmtOf(S.exp.preset); if (S.exp.preset === 'copy' || (way && way.f.acodec === 'none')) return '';
  const cur = expLoud();
  return `<div class="loud-row"><div class="lbl">${T('مستوى الصوت حسب المنصة', 'Loudness for the platform')}<small>${T('يرفع الصوت الواطي ويوطّي العالي لنفس المستوى اللي تشغّل فيه المنصة، فما يطلع فيديوك أوطى من غيره ولا يتشوّه.', 'Brings the whole sound to the level the platform plays at, so your video is not quieter than others and does not distort.')}</small></div>
    <div class="loud-seg" role="group" aria-label="${T('مستوى الصوت حسب المنصة', 'Loudness for the platform')}">${LOUDS.map(([id, name, n]) => `<button data-loud="${id}" class="${cur === id ? 'on' : ''}" aria-pressed="${cur === id}">${esc(name())}${n ? `<small translate="no">${n}</small>` : ''}</button>`).join('')}</div></div>`;
}
function base() { return location.href.replace(/[?#].*$/, '').replace(/\/?$/, '/'); }
async function upload(job, name, canvas) {
  const blob = await new Promise((r) => canvas.toBlob(r, 'image/png'));
  const res = await fetch(base() + 'up/' + job + '/' + name, { method: 'PUT', body: blob });
  if (!res.ok) throw new Error('upload ' + res.status);
}
async function pool(tasks, n = 6) { const q = [...tasks]; await Promise.all([...Array(n)].map(async () => { while (q.length) await q.shift()(); })); }
// draws every overlay (and its pop / typewriter frames) and the captions at the export size
async function drawForExport(job, W, H, progress) {
  const media = { overlays: {}, captions: { files: [], durs: [] }, cap_y: 0 };
  const tasks = [], fps = 30;
  await lutsForExport(media); await textFontsReady(); await backsForExport(media, tasks, job);
  for (const o of S.P.overlays) {
    if (isCover(o)) continue; // the program makes it from the picture itself
    if (o.kind === 'video') { pipForExport(o, W, media, tasks, job); continue; }
    if (o.kind === 'image' && /\.gif$/i.test(o.src)) continue;
    const full = renderOverlay(o, W, H, 1), files = [], durs = [];
    const blank = () => { const c = document.createElement('canvas'); c.width = full.width; c.height = full.height; return c; };
    const add = (c, d) => { const name = `${o.id}_${S.pngN = (S.pngN || 0) + 1}.png`; files.push(name); durs.push(d); tasks.push(() => upload(job, name, c)); };
    if (byFrame(o)) { // every frame sized and turned on one square (its place moves in the export)
      const base = { ...o, rot: 0 }, still = renderOverlay(base, W, H, 1), ks = hasKeys(o) ? Math.max(...o.keys.map((k) => k.scale || 1)) : 1;
      const big = ks * (o.in === 'pop' ? 1.12 : 1) * (o.in === 'zoom' || o.out === 'zoom' ? 1.9 : 1) * (o.loop ? 1.16 : 1);
      const side = Math.min(8192, 2 * Math.ceil((Math.hypot(still.width, still.height) * big + (o.in === 'drop' ? 0.34 : 0) * H + (o.loop ? 0.035 * H : 0)) / 2) + 4);
      const n = Math.max(1, Math.round((o.end - o.start) * fps)), had = {}, typed = {};
      let last = '';
      for (let f = 0; f < n; f++) {
        const tt = o.start + f / fps, kv = ovNow(o, tt), a = animAt(o, tt);
        const sc = Math.max(0.01, kv.scale * a.sc), tp = a.type < 1 ? Math.round(a.type * 200) / 200 : 1, rot = kv.rot + a.rot;
        const sig = [sc.toFixed(3), rot.toFixed(1), tp, (a.jx * H).toFixed(1), (a.jy * H).toFixed(1), a.lop.toFixed(2)].join('|');
        if (sig === last) { durs[durs.length - 1] += 1 / fps; continue; }
        last = sig;
        if (had[sig]) { files.push(had[sig]); durs.push(1 / fps); continue; } // the same picture as before
        const c = document.createElement('canvas'); c.width = c.height = side;
        const ctx = c.getContext('2d'), im = tp < 1 ? (typed[tp] = typed[tp] || renderOverlay(base, W, H, a.type)) : still;
        ctx.globalAlpha = a.lop; ctx.translate(side / 2 + a.jx * H, side / 2 + a.jy * H); ctx.rotate(rot * Math.PI / 180); ctx.scale(sc, sc); ctx.drawImage(im, -im.width / 2, -im.height / 2);
        add(c, 1 / fps); had[sig] = files[files.length - 1];
      }
      media.overlays[o.id] = { files, durs };
      continue;
    }
    let used = 0;
    if (o.in === 'pop' || (o.in === 'type' && o.kind === 'text')) {
      const dd = o.in === 'type' ? typeDur(o) : animDur(o), nf = Math.max(2, Math.round(dd * fps));
      for (let f = 0; f < nf; f++) {
        const p = f / nf, c = blank(), ctx = c.getContext('2d');
        if (o.in === 'pop') { const s = Math.max(0.01, easeBack(p)); ctx.translate(c.width / 2, c.height / 2); ctx.scale(s, s); ctx.drawImage(full, -c.width / 2, -c.height / 2); }
        else ctx.drawImage(renderOverlay(o, W, H, p), 0, 0);
        add(c, 1 / fps);
      }
      used += nf / fps;
    }
    const outN = o.out === 'pop' ? Math.max(2, Math.round(animDur(o) * fps)) : 0;
    add(full, Math.max(0.04, o.end - o.start - used - outN / fps));
    for (let f = 1; f <= outN; f++) {
      const q = f / outN, s = Math.max(0.01, 1 - q * q), c = blank(), ctx = c.getContext('2d');
      ctx.translate(c.width / 2, c.height / 2); ctx.scale(s, s); ctx.drawImage(full, -c.width / 2, -c.height / 2);
      add(c, 1 / fps);
    }
    media.overlays[o.id] = { files, durs };
  }
  const C = S.P.captions;
  if (C && C.on && (C.lines || []).length) {
    const box = capBox(W, H), st = capStyle(); media.cap_y = box.y;
    const blankC = document.createElement('canvas'); blankC.width = W; blankC.height = box.h;
    tasks.push(() => upload(job, 'cap_blank.png', blankC));
    let t = 0;
    const lines = [...C.lines].sort((a, b) => a.from - b.from);
    lines.forEach((l, i) => {
      if (l.from > t + 0.01) { media.captions.files.push('cap_blank.png'); media.captions.durs.push(l.from - t); }
      const had = {}; // a line has a picture for each word that lights up
      capStates(l, st).forEach((q) => {
        const a = Math.max(q.from, t); if (q.to - a < 0.002) return;
        const key = capKey(q);
        if (!had[key]) { const name = had[key] = `cap_${i}_${Object.keys(had).length}.png`; tasks.push(() => upload(job, name, renderCaption(l, W, H, q))); }
        media.captions.files.push(had[key]); media.captions.durs.push(q.to - a); t = q.to;
      });
    });
    media.captions.files.push('cap_blank.png'); media.captions.durs.push(Math.max(0.05, outDur() - t));
  }
  let done = 0; const total = tasks.length;
  await pool(tasks.map((f) => async () => { await f(); done++; progress(done / Math.max(total, 1)); }));
  return media;
}
function onlyCuts() {
  const P = S.P;
  if (P.overlays.length || P.audio.length || P.zoom.regions.length || (P.captions.on && (P.captions.lines || []).length) || P.vertical.on) return false;
  if (P.segments.some((s) => s.speed !== 1 || s.trans || (s.mute || []).length || (s.keys || []).length || s.src || s.look || s.color || s.key || s.gap || s.fade_in || s.fade_out)) return false;
  return !P.tracks.some((t) => t.volume !== 100 || t.mute);
}
async function openExport(pub) {
  if (S.playing) pause();
  if (S.exp.running) { showExportProgress(); return; }
  if (S.exp.preset === 'copy' && !onlyCuts()) S.exp.preset = 'yt1080';
  if (S.exp.preset !== 'copy' && !PRESETS.some((x) => x[0] === S.exp.preset) && !fmtOf(S.exp.preset)) S.exp.preset = 'yt1080';
  S10.folder = S.init.folder; S10.range = hasRange(); roomAsk();
  S9.edit = null; S9.pub = pub === true; if (S9.pub && S10.note == null) S10.note = true; const p = modal(T('احفظ الفيديو', 'Save the video'), presetCards(), T('ابدأ', 'Start'), { wide: true }); fmtBind(); fmtDraw();
  const ok = await p;
  $('mBody').onclick = null; $('mBody').onchange = null; $('mBody').oninput = null;
  if (!ok) return;
  startExport();
}
// one version, or several one after another (each with its own name)
function startExport() {
  const only = onlyCuts();
  const list = S.exp.multi ? S.exp.picks.filter((id) => (id !== 'copy' || only) && (PRESETS.some((x) => x[0] === id) || fmtOf(id))) : [S.exp.preset];
  if (!list.length) { toast(T('اختار نسخة وحدة على الأقل.', 'Pick at least one version.')); return; }
  S.exp.part = S10.range && hasRange() ? rangeOf() : null;
  if (S.exp.part && S.exp.part[1] - S.exp.part[0] < 0.3) { toast(T('المنطقة قصيرة واجد.', 'The range is too short.')); return; }
  if (S.exp.part && !rangeProject(S.P, ...S.exp.part)) { toast(T('المنطقة كلها فراغ، ما فيها فيديو.', 'The range is empty: there is no video in it.')); return; }
  S.exp.queue = list.slice(1); S.exp.results = []; S.exp.noteFile = ''; S.exp.total = list.length;
  runExport(list[0]);
}
const copiesAr = (n) => (n === 1 ? 'نسخة وحدة' : n === 2 ? 'نسختين' : n <= 10 ? `${n} نسخ` : `${n} نسخة`);
function expStep() {
  if (S.exp.total < 2) return '';
  const own = fmtOf(S.exp.preset), p = own ? [0, fmtName(own), fmtName(own)] : PRESETS.find(([id]) => id === S.exp.preset) || [], short = (x) => (x || '').replace(/\s*\(.*\)\s*$/, '');
  if (S.exp.shorts) return T(`المقطع ${S.exp.total - S.exp.queue.length} من ${S.exp.total} · `, `Clip ${S.exp.total - S.exp.queue.length} of ${S.exp.total} · `);
  return T(`النسخة ${S.exp.total - S.exp.queue.length} من ${S.exp.total}: ${short(p[1])} · `, `Version ${S.exp.total - S.exp.queue.length} of ${S.exp.total}: ${short(p[2])} · `);
}
async function runExport(preset) {
  const short = preset && preset.short, P0 = S.P; if (short) preset = 'social'; else S.exp.shorts = false;
  S.exp.preset = preset;
  S.exp.running = true; S.exp.pct = 0; S.exp.msg = expStep() + T('نجهّز النصوص والملصقات...', 'Preparing text and stickers...');
  showExportProgress();
  try {
    if (short) { S.exp.temp = true; S.P = shortProject(short); }
    else if (S.exp.part) { S.exp.temp = true; S.P = rangeProject(P0, ...S.exp.part); }
    const plan = await call('stExportPlan', expWay(S.exp.preset), !!S.P.vertical.on);
    if (!plan || !plan.ok) throw new Error('plan');
    S.exp.job = plan.job;
    const media = S.exp.preset === 'copy' ? { overlays: {}, captions: { files: [], durs: [] }, cap_y: 0 }
      : await drawForExport(plan.job, plan.w, plan.h, (f) => { S.exp.msg = expStep() + T(`نجهّز النصوص والملصقات... ${Math.round(f * 100)}%`, `Preparing text and stickers... ${Math.round(f * 100)}%`); showExportProgress(); });
    if (short) media.name = (short.title || '').trim() || T('مقطع قصير', 'Short clip');
    else { media.title = S10.name.trim(); media.several = S.exp.total > 1; if (!(S.exp.results || []).length) media.note = pubNote(); }
    S.exp.msg = expStep() + T('يحفظ على كرت الشاشة...', 'Saving on the graphics card...');
    showExportProgress();
    await call('stExportRun', plan.job, Object.assign({}, S.P, { loud: expLoud() }), expWay(S.exp.preset), media);
  } catch (e) {
    S.exp.running = false; S.exp.queue = [];
    if (S.exp.job) call('stJobEnd', S.exp.job).catch(() => {});
    closeModal(false);
    toast(T('ما قدرنا نبدأ الحفظ: ', "Couldn't start saving: ") + e.message, 'err');
  } finally { if (S.P !== P0) { S.P = P0; S.exp.temp = false; if (short && S.exp.preset0) S.exp.preset = S.exp.preset0; capShown = null; renderAll(); } S.exp.temp = false; }
}
function savedList(clips) {
  return clips.map((c) => `<div class="saved-row"><b translate="no" dir="auto">${esc((c.file || '').split(/[\\/]/).pop())}</b><span class="row"><button class="btn small" data-f="${esc(c.file || '')}" onclick="call('stOpen', this.dataset.f)"><svg><use href="#i-play"/></svg>${T('شغّله', 'Play it')}</button><button class="btn small" data-f="${esc(c.file || '')}" onclick="call('stReveal', this.dataset.f)"><svg><use href="#i-folder"/></svg>${T('افتح مكانه', 'Show in folder')}</button></span></div>`).join('');
}
function noteLine() { const f = S.exp.noteFile; return f ? `<div class="saved-row" style="margin-top:12px"><b translate="no" dir="auto">${esc(f.split(/[\\/]/).pop())}</b><button class="btn small" data-f="${esc(f)}" onclick="call('stOpen', this.dataset.f)"><svg><use href="#i-text"/></svg>${T('افتح النوتة', 'Open the text file')}</button></div>` : ''; }
function showExportProgress() {
  const html = `<div style="text-align:center;padding:10px 0"><div class="big-pct" translate="no">${Math.round((S.exp.pct || 0) * 100)}%</div>
    <div class="prog"><i style="width:${(S.exp.pct || 0) * 100}%"></i></div><div class="foot">${esc(S.exp.msg || '')}${S.exp.eta > 3 ? ' · ' + T('باقي تقريباً ', 'About ') + fmt(S.exp.eta, false) + T('', ' left') : ''}</div></div>`;
  if (!$('modal').classList.contains('on') || !$('mBody').querySelector('.big-pct')) {
    modal(T('جاري الحفظ', 'Saving'), html, '', { noOk: true, cancelText: T('وقّف الحفظ', 'Stop saving') }).then((v) => { if (v === false && S.exp.running) call('stCancel').catch(() => {}); });
  } else $('mBody').innerHTML = html;
}
function onExport(d) {
  if (d.pct != null) { S.exp.pct = d.pct; S.exp.eta = d.eta || 0; if (d.step === 'measure') S.exp.was = S.exp.msg, S.exp.msg = expStep() + T('يقيس أسرع طريقة لهالفيديو بدون ما تنزل الجودة...', 'Measuring the fastest way for this video at the same quality...'); else if (S.exp.was) { S.exp.msg = S.exp.was; S.exp.was = ''; } if (S.exp.running) showExportProgress(); return; }
  S.exp.running = false;
  const saved = S.exp.results || [];
  if (d.cancelled) { S.exp.queue = []; closeModal(true); toast(saved.length ? T(`وقّفنا الحفظ. انحفظت ${saved.length} من ${S.exp.total}.`, `Saving stopped. ${saved.length} of ${S.exp.total} were saved.`) : T('وقّفنا الحفظ.', 'Saving stopped.')); return; }
  if (d.error) {
    S.exp.queue = []; closeModal(true);
    modal(T('ما انحفظ الفيديو', "The video wasn't saved"), esc(d.error) + (saved.length ? `<div class="foot" style="margin:10px 0 6px">${T('هذي انحفظت قبل الغلط:', 'These were saved before the error:')}</div>${savedList(saved)}` : ''), T('تمام', 'OK'), { noCancel: true });
    return;
  }
  if (d.done && d.note) S.exp.noteFile = d.note;
  if (d.done && S.exp.total > 1) {
    saved.push(d.clip || {}); S.exp.results = saved;
    if (S.exp.queue.length) { runExport(S.exp.queue.shift()); return; }
    closeModal(true); savedPing(T(`انحفظت ${copiesAr(saved.length)}`, `${saved.length} versions saved`));
    modal(T(`انحفظت ${copiesAr(saved.length)} ✓`, `${saved.length} versions saved ✓`), `${savedList(saved)}<div class="foot" style="margin-top:8px">${T('كلها بخانة «المونتاج» بالبرنامج، وتقدر ترسلها لتلفونك منها.', 'They are all on the Montage page of the program, and you can send them to your phone from there.')}</div>${noteLine()}`, T('تمام', 'OK'), { noCancel: true, wide: true });
    return;
  }
  if (d.done) {
    const c = d.clip || {};
    closeModal(true); savedPing((c.file || '').split(/[\\/]/).pop());
    modal(T('انحفظ الفيديو ✓', 'Video saved ✓'), `<div><b translate="no" dir="auto">${esc((c.file || '').split(/[\\/]/).pop())}</b></div><div class="foot" style="margin-top:6px">${T('ياخذته', 'Took')} ${fmt(d.secs || 0, false)} · ${T('تلقاه بخانة «المونتاج»، وتقدر ترسله لتلفونك منها', 'It is on the Montage page, and you can send it to your phone from there')}</div>
      <div class="row" style="margin-top:14px"><button class="btn" data-f="${esc(c.file || '')}" onclick="call('stOpen', this.dataset.f)"><svg><use href="#i-play"/></svg>${T('شغّله', 'Play it')}</button><button class="btn" data-f="${esc(c.file || '')}" onclick="call('stReveal', this.dataset.f)"><svg><use href="#i-folder"/></svg>${T('افتح مكانه', 'Show in folder')}</button><button class="btn" onclick="closeModal(true); pubOpen()"><svg><use href="#i-text"/></svg>${T('عناوين وهاشتاقات', 'Titles and hashtags')}</button></div>${noteLine()}`,
    T('تمام', 'OK'), { noCancel: true });
  }
}

/* ------------------------------------------------------------ quick trim */
function setupTrim() {
  $('app').hidden = true; $('app').style.display = 'none';
  $('trimApp').hidden = false;
  $('trimName').textContent = S.clip.title;
  S.full = S.P;
  S.P = { segments: [{ id: 'trim', in: 0, out: S.clip.duration, speed: 1 }], tracks: S.full.tracks.map((t) => ({ ...t, volume: 100, mute: false })),
    overlays: [], audio: [], duck: 0, zoom: { level: 1.8, regions: [] }, captions: { on: false, lines: [] }, vertical: { on: false, layout: 'blur' } };
  S.trimIn = 0; S.trimOut = S.clip.duration;
  layoutStage(); renderTrim();
  const bar = $('trimBar');
  bar.onpointerdown = (ev) => {
    const r = bar.getBoundingClientRect(), tAt = (e) => clamp((e.clientX - r.left) / r.width, 0, 1) * S.clip.duration;
    const h = ev.target.dataset.h;
    if (S.playing) pause();
    const mv = (e) => {
      const t = tAt(e);
      if (h === 'in') { S.trimIn = Math.min(t, S.trimOut - 0.5); seek(S.trimIn); }
      else if (h === 'out') { S.trimOut = Math.max(t, S.trimIn + 0.5); seek(S.trimOut - 0.05); }
      else seek(t);
      renderTrim();
    };
    mv(ev); dragLoop(mv, () => {});
  };
}
function renderTrim() {
  const d = S.clip.duration;
  Object.assign($('trimSel').style, { left: S.trimIn / d * 100 + '%', width: (S.trimOut - S.trimIn) / d * 100 + '%' });
  $('trimLen').textContent = `${fmt(S.trimIn)} → ${fmt(S.trimOut)} · ${fmt(S.trimOut - S.trimIn)}`;
  $('trimLen').dir = 'ltr';
  if (S.media.strip) Object.assign($('trimStrip').style, { backgroundImage: `url('${S.media.strip}')`, backgroundSize: '100% 100%' });
  renderTrimHead();
}
function renderTrimHead() { const h = $('trimHead'); if (h) h.style.left = S.t / S.clip.duration * 100 + '%'; }
function trimSet(which) { if (which === 'in') S.trimIn = Math.min(S.t, S.trimOut - 0.5); else S.trimOut = Math.max(S.t, S.trimIn + 0.5); renderTrim(); }
function doTrim(exact) {
  if (S.playing) pause();
  $('trimFast').disabled = $('trimExact').disabled = true;
  $('trimNote').textContent = T('جاري الحفظ...', 'Saving...');
  call('stTrim', S.trimIn, S.trimOut, exact).catch(() => {});
}
function onTrim(d) {
  if (d.pct != null) { $('trimNote').textContent = T('جاري الحفظ... ', 'Saving... ') + Math.round(d.pct * 100) + '%'; return; }
  $('trimFast').disabled = $('trimExact').disabled = false;
  if (d.error) { $('trimNote').textContent = d.error; return; }
  if (d.done) {
    const f = (d.clip || {}).file || '';
    $('trimNote').innerHTML = `${T('انحفظ ✓', 'Saved ✓')} <b dir="auto">${esc(f.split(/[\\/]/).pop())}</b> <button class="btn small" data-f="${esc(f)}" onclick="call('stReveal', this.dataset.f)">${T('افتح مكانه', 'Show in folder')}</button>`;
  }
}
function openFullStudio() {
  if (S.playing) pause();
  S.trim = false; S.P = S.full;
  $('trimApp').hidden = true; $('app').hidden = false; $('app').style.display = '';
  $('stage').prepend($('view'));
  layoutStage(); renderAll(); refreshZoom();
}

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

/* ------------------------------------------------------------ magnet and "no gaps" */
const saved = (k, d) => { try { const v = localStorage.getItem(k); return v == null ? d : v === '1'; } catch (e) { return d; } };
const keep = (k, v) => { try { localStorage.setItem(k, v ? '1' : '0'); } catch (e) { /* only remembered while open */ } };
S.magnet = saved('st-magnet', true);
S.ripple = saved('st-ripple', true);
function togUI() {
  const m = $('magnetBtn'), r = $('rippleBtn');
  if (m) { m.classList.toggle('on', S.magnet); m.setAttribute('aria-pressed', S.magnet); }
  if (r) { r.classList.toggle('on', S.ripple); r.setAttribute('aria-pressed', S.ripple); }
}
function toggleMagnet() { S.magnet = !S.magnet; keep('st-magnet', S.magnet); togUI(); toast(S.magnet ? T('المغناطيس شغّال: اللي تسحبه يلزق بالمؤشر وبأطراف الأشياء الثانية.', 'Magnet on: what you drag sticks to the playhead and to the edges of other things.') : T('المغناطيس طافي.', 'Magnet off.')); }
function toggleRipple() { S.ripple = !S.ripple; keep('st-ripple', S.ripple); togUI(); toast(S.ripple ? T('بدون فراغ: لما تحذف شي، اللي بعده يتقدم ويسد مكانه.', 'No gaps: when you delete something, what comes after moves back to fill its place.') : T('الحذف صار يخلي مكانه فاضي.', 'Deleting now leaves an empty space.')); }
// where things stick: the playhead, the start and end, cuts between pieces, markers, every other text, sticker and sound
function snapPoints(skip) {
  const pts = [S.t, 0, outDur(), ...starts(), ...(S.P.markers || [])];
  for (const o of S.P.overlays) if (o.id !== skip) pts.push(o.start, o.end);
  for (const a of S.P.audio) if (a.id !== skip) { pts.push(a.start, a.start + a.len); if (a.beat) for (const b of beatsOf(a)) pts.push(b.t); }
  return pts;
}
function snapTo(t, pts) {
  let best = t, bd = 9 / S.px; // 9 pixels on the timeline
  for (const p of pts) { const d = Math.abs(p - t); if (d < bd) { bd = d; best = p; } }
  return best;
}
// the movement points of something that loses the time a..b: the ones after come earlier, and it goes on from where it would be at b
function keysCut(o, a, b) {
  const was = { ...o }, n0 = o.start > a ? a : o.start, at = (t) => (t >= b ? t - (b - a) : t) - n0, L = o.keys.filter((k) => o.start + k.at <= a - 0.06 || o.start + k.at >= b + 0.02).map((k) => ({ ...k, at: at(o.start + k.at) })), put = (t, src) => { const v = ovNow(was, src); L.push({ at: Math.max(0, t - n0), x: v.x, y: v.y, scale: v.scale, rot: v.rot }); };
  if (o.start < a - 0.05) put(a - 0.05, a); if (o.end > b) put(a, b); o.keys = L.sort((x, y) => x.at - y.at); if (!o.keys.length) put(a, b);
}
// "no gaps": when the video from a to b is cut out, what sits after it moves back with it
function rippleOut(a, b) {
  const d = b - a; if (d <= 0.01) return;
  for (const o of S.P.overlays) {
    if (hasKeys(o) && o.start < b && o.end > a) keysCut(o, a, b);
    if (o.start >= b) { o.start -= d; o.end -= d; } else if (o.start > a) { if (o.kind === 'video') o.from = (o.from || 0) + (b - o.start) * (o.speed || 1); o.end = Math.max(a + 0.1, o.end - d); o.start = a; } else if (o.end > b) o.end -= d; else if (o.end > a) o.end = Math.max(o.start + 0.1, a);
  }
  for (const x of S.P.audio) {
    if (x.link && S.P.segments.some((g) => g.id === x.link)) continue; // it follows its piece
    if (x.start >= b) x.start -= d;
    else if (x.start > a) { const cut = Math.min(x.len - 0.1, b - x.start); x.in = (x.in || 0) + cut; x.len -= cut; x.start = a; }
  }
  if (S.P.captions && S.P.captions.lines) for (const l of S.P.captions.lines) {
    if (l.from >= b) { l.from -= d; l.to -= d; } else if (l.from >= a && l.to <= b) l.to = l.from; // cut out whole: dropped after
    else if (l.from > a) { capSetFrom(l, b, l.w, l.from); l.from = a; l.to -= d; } else if (l.to > b) l.to -= d; else if (l.to > a) l.to = a;
  }
  S.P.markers = (S.P.markers || []).filter((m) => m <= a || m >= b).map((m) => (m >= b ? m - d : m));
}

/* ------------------------------------------------------------ voiceover: talk over the video while it plays */
S.rec = null;
async function recOpen() {
  if (S.rec || S.trim) return;
  if (S.playing) pause();
  let devs = [];
  try { devs = (await navigator.mediaDevices.enumerateDevices()).filter((d) => d.kind === 'audioinput'); } catch (e) { /* the default mic is used */ }
  let mic = '';
  try { mic = localStorage.getItem('st-mic') || ''; } catch (e) { /* none remembered */ }
  const opts = devs.filter((d) => d.deviceId && d.deviceId !== 'default' && d.deviceId !== 'communications');
  const html = `<p class="muted" style="margin:0 0 12px">${T('الفيديو يشتغل من مكان المؤشر، وتتكلم عليه. صوتك ينحط على تراك صوت بنفس اللحظة. توقف بزر «وقّف» أو المسافة.', 'The video plays from the playhead while you talk over it. Your voice goes onto an audio track at the same moment. Stop with “Stop” or Space.')}</p>
    ${opts.length > 1 ? `<label class="fld"><span>${T('المايك', 'Microphone')}</span><select id="recMic"><option value="">${T('المايك الأساسي بالويندوز', 'Windows default microphone')}</option>${opts.map((d) => `<option value="${esc(d.deviceId)}"${d.deviceId === mic ? ' selected' : ''}>${esc(d.label || T('مايك', 'Microphone'))}</option>`).join('')}</select></label>` : ''}
    <p class="muted" style="margin:10px 0 0;font-size:12px">${T('إذا تسمع من سماعات خارجية، صوت الفيديو بيدخل بالتسجيل. الأفضل سماعة رأس.', 'If you listen on speakers, the video’s sound will get into the recording. Headphones are best.')}</p>`;
  if (!(await modal(T('سجّل تعليق صوتي', 'Record a voiceover'), html, T('ابدأ التسجيل', 'Start recording')))) return;
  const sel = $('recMic'); if (sel) { mic = sel.value; try { localStorage.setItem('st-mic', mic); } catch (e) { /* not remembered */ } }
  let stream;
  try { stream = await navigator.mediaDevices.getUserMedia({ audio: mic ? { deviceId: { exact: mic }, echoCancellation: false, noiseSuppression: false, autoGainControl: false } : { echoCancellation: false, noiseSuppression: false, autoGainControl: false } }); }
  catch (e) { toast(T('ما قدرنا نفتح المايك. تأكد إنه موصول وإن الويندوز يسمح للبرامج تستخدمه.', "Couldn't open the microphone. Check it is plugged in and Windows lets apps use it."), 'err'); return; }
  const type = ['audio/webm;codecs=opus', 'audio/webm'].find((t) => window.MediaRecorder && MediaRecorder.isTypeSupported(t)) || '';
  let rec;
  try { rec = new MediaRecorder(stream, type ? { mimeType: type, audioBitsPerSecond: 160000 } : undefined); } catch (e) { stream.getTracks().forEach((t) => t.stop()); toast(T('ما قدرنا نبدأ التسجيل.', "Couldn't start recording."), 'err'); return; }
  if (!(await call('stVoiceStart').catch(() => false))) { stream.getTracks().forEach((t) => t.stop()); toast(T('ما قدرنا نبدأ التسجيل.', "Couldn't start recording."), 'err'); return; }
  const r = { rec, stream, at: S.t, t0: 0, len: 0, sending: Promise.resolve(), keep: true };
  S.rec = r;
  rec.ondataavailable = (ev) => {
    if (!ev.data || !ev.data.size) return;
    r.sending = r.sending.then(() => ev.data.arrayBuffer()).then((buf) => {
      let bin = ''; const u = new Uint8Array(buf);
      for (let i = 0; i < u.length; i += 0x8000) bin += String.fromCharCode.apply(null, u.subarray(i, i + 0x8000));
      return call('stVoiceChunk', btoa(bin));
    }).catch(() => {});
  };
  rec.onstop = () => { r.sending.then(() => call('stVoiceDone', r.keep)).catch(() => {}); stream.getTracks().forEach((t) => t.stop()); };
  rec.start(1000);
  r.t0 = performance.now();
  play();
  recBar(true);
  r.tick = setInterval(() => {
    r.len = (performance.now() - r.t0) / 1000;
    const el = $('recTime'); if (el) el.textContent = fmt(r.len);
    if (!S.playing && r.len > 0.3) recStop(true); // the video reached its end
  }, 200);
}
function recBar(on) {
  let bar = $('recBar');
  if (!on) { if (bar) bar.remove(); return; }
  if (!bar) {
    bar = document.createElement('div'); bar.id = 'recBar'; bar.className = 'rec-bar'; bar.setAttribute('role', 'status');
    bar.innerHTML = `<span class="rec-dot"></span><b>${T('يسجّل', 'Recording')}</b><span id="recTime" translate="no">0:00</span>
      <button class="btn small primary" id="recStopBtn">${T('وقّف وحط الصوت', 'Stop and place it')}</button><button class="btn small ghost" id="recCancelBtn">${T('إلغاء', 'Cancel')}</button>`;
    $('stage').appendChild(bar);
    $('recStopBtn').onclick = () => recStop(true);
    $('recCancelBtn').onclick = () => recStop(false);
  }
}
function recStop(keepIt) {
  const r = S.rec; if (!r || r.stopping) return;
  r.stopping = true; r.keep = keepIt && r.len >= 0.3;
  clearInterval(r.tick);
  r.len = (performance.now() - r.t0) / 1000;
  if (S.playing) pause();
  try { r.rec.stop(); } catch (e) { /* already stopped */ }
  recBar(false);
  if (!r.keep) { S.rec = null; toast(T('انلغى التسجيل.', 'Recording cancelled.')); return; }
  toast(T('نحفظ صوتك...', 'Saving your voice...'));
  S.recDone = { at: r.at, len: r.len };
  S.rec = null;
}
function recSaved(d) {
  const w = S.recDone; S.recDone = null;
  if (!w) return;
  if (!d || !d.ok) { toast(T('ما قدرنا نحفظ التسجيل.', "Couldn't save the recording."), 'err'); return; }
  S.urls[d.file] = d.url;
  const od = outDur(), start = clamp(w.at, 0, Math.max(0, od - 0.1)), len = Math.max(0.1, Math.min(w.len, od - start));
  const n = S.P.audio.filter((a) => /^voice-/.test((a.file || '').split(/[\\/]/).pop())).length + 1;
  let track = freeTrack(start, len);
  const busy = S.P.audio.some((x) => (x.track || 0) === track && x.start < start + len - 0.01 && x.start + x.len > start + 0.01);
  const a = { id: uid('a'), kind: 'sfx', file: d.file, name: T(`تعليق صوتي ${n}`, `Voiceover ${n}`), start, in: 0, len, volume: 100, fade_in: 0, fade_out: 0, track };
  commit(() => {
    if (busy && (S.P.audio_tracks || 1) < 8) { a.track = S.P.audio_tracks || 1; S.P.audio_tracks = a.track + 1; } // every track busy then: a new one
    S.P.audio.push(a);
  });
  select('au', a.id);
  showTrack(a.track);
  toast(T('انحط صوتك على الخط الزمني ✓', 'Your voice is on the timeline ✓'), 'ok');
}

/* ------------------------------------------------------------ messages from Go */
window.stEvent = (name, d) => {
  if (event11(name, d)) return;
  d = d || {};
  switch (name) {
    case 'st_fxprev': fxPrevReady(d); break;
    case 'st_voice': recSaved(d); break;
    case 'st_media':
      if (d.kind === 'audio') { S.media.audio[d.track] = d.url; if (S.playing) syncMedia(true); }
      if (d.kind === 'strip') { S.media.strip = d.url; S.media.stripCount = d.count; S.media.stripCols = d.cols || d.count; if (S.trim) renderTrim(); else drawStrips(); }
      break;
    case 'st_wave': {
      const bin = atob(d.data || ''); const a = new Uint8Array(bin.length); for (let i = 0; i < bin.length; i++) a[i] = bin.charCodeAt(i);
      S.waves[d.track] = a; drawWaves(); break;
    }
    case 'st_mlook': onMediaLook(d); break;
    case 'st_reverse': onReverse(d); break;
    case 'st_bumper': onBumper(d); break;
    case 'st_beats': onBeats(d); break;
    case 'st_suggest': onSuggest(d); break;
    case 'st_trends': onTrends(d); break;
    case 'st_searches': onSearches(d); break;
    case 'st_size': onSizeTest(d); break;
    case 'st_mproxy': { // another video's light copy
      const must = (S.mustM || {})[d.file];
      if (d.pct != null) { if (must) stageMsg(T('نجهّز نسخة معاينة خفيفة للفيديو... ', 'Making a light preview copy of the video... ') + Math.round(d.pct * 100) + '%'); S.lightPct = d.pct; viewBtn(); break; }
      S.lightPct = null; viewBtn();
      if (d.url) { S.urls['vp:' + d.file] = d.url; if (must) stageMsg(''); syncMedia(S.playing); requestDraw(); }
      else if (d.error && must) { stageMsg(''); toast(T('ما قدرنا نجهّز معاينة هالفيديو. الحفظ بيشتغل عادي.', "Couldn't make a preview of this video. Saving still works."), 'err'); }
      break;
    }
    case 'st_proxy': // the opened clip's light copy
      if (d.pct != null) { if (S.mustLight) stageMsg(T('نجهّز نسخة معاينة خفيفة على كرت الشاشة... ', 'Making a light preview copy on the graphics card... ') + Math.round(d.pct * 100) + '%'); S.lightPct = d.pct; viewBtn(); break; }
      S.lightPct = null; viewBtn();
      if (d.url) { V.light = d.url; if (S.mustLight) stageMsg(''); if (!V.vids.length) setVideoSource(d.url); lightApply(); }
      else if (d.error && S.mustLight) stageMsg(d.error === 'room' ? T('ما في مساحة كافية بالهارد لنسخة المعاينة. الحفظ بيشتغل عادي.', 'Not enough disk space for the preview copy. Saving still works.') : T('ما قدرنا نجهّز المعاينة. الحفظ بيشتغل عادي.', "Couldn't make the preview. Saving still works."));
      break;
    case 'st_silence':
      if (d.done) {
        S.silence.busy = false;
        if (!d.cuts || !d.cuts.length) { S.cuts = null; S.silence.msg = T('ما لقينا فراغات طويلة. المقطع حي من أوله لآخره 👌', 'No long dead time found. The clip is alive start to end 👌'); }
        else { S.cuts = d.cuts; S.silence.msg = T(`بينحذف ${fmt(d.total, false)} من ${d.cuts.length} مكان (معلّمة بالأحمر بالخط الزمني).`, `${fmt(d.total, false)} in ${d.cuts.length} places would go (marked red on the timeline).`); }
        renderAll();
      } else if (d.error) { S.silence.busy = false; S.silence.msg = T('ما كمل التحليل.', "The analysis didn't finish."); renderRail(); }
      else { S.silence.msg = d.step === 'video' ? T('يدوّر على الحركة... ', 'Looking for movement... ') + (d.pct ? Math.round(d.pct * 100) + '%' : '') : T('يسمع الصوت...', 'Listening...'); if (S.rail === 'tools') { const f = document.querySelector('#silRun + .foot'); if (f) f.textContent = S.silence.msg; } }
      break;
    case 'st_whisper':
      if (d.state) S.whisper = d.state;
      if (d.ready) { S.capJob = { busy: false, need: false, msg: '' }; toast(T('أداة الكتابة جاهزة ✓', 'The writing tool is ready ✓')); runCaptions(); return; }
      if (d.error || d.cancelled) { S.capJob.dl = false; S.capJob.msg = d.error || T('وقّفنا التحميل.', 'Download stopped.'); }
      else if (d.step === 'unpack') { S.capJob.msg = T('نفك ملفات الأداة...', 'Unpacking the tool...'); }
      else if (d.total) { S.capJob.pct = d.done / d.total; S.capJob.msg = (d.step === 'model' ? T('نموذج اللغة: ', 'Language model: ') : T('البرنامج: ', 'Program: ')) + `${Math.round(d.done / 1048576)} / ${Math.round(d.total / 1048576)} MB`; }
      if (S.rail === 'tools') renderRail();
      break;
    case 'st_captions':
      if ((d.done || d.error || d.cancelled) && shortsCaps(d)) { if (S.rail === 'tools') renderRail(); break; }
      if (d.done) { S8.capSrc = (d.source || []).filter((l) => l.text); applyCapFixes(S8.capSrc); S8.capNone = false; }
      if (d.need) { S8.shWait = false; S.capJob = { busy: false, need: true, msg: '', pct: 0 }; S.whisper = d.state; toolGo(1); return; }
      if (d.done) {
        S.capJob = { busy: false, msg: '', pct: 0 };
        if (d.gulf) S.whisper.gulf = true;
        if (d.note) toast(d.note);
        const fixed = applyCapFixes(d.lines || []);
        commit(() => { S.P.captions.lines = (d.lines || []).filter((l) => l.text); S.P.captions.on = true; });
        if (fixed) setTimeout(() => toast(T(`تصحّحت ${fixed} كلمة من تصحيحاتك المحفوظة ✓`, `${fixed} words fixed from your saved fixes ✓`)), 2600);
        toast((d.lines || []).length ? T(`انكتب ${d.lines.length} سطر ✓ راجعها وعدّل اللي تبيه.`, `${d.lines.length} lines written ✓ Check them and fix what you want.`) + capLeft(d) : d.left ? T('الكلام مو واضح بهالتراك، فما كتبناه.', "The talking on this track isn't clear, so it wasn't written.") : T('ما سمعنا كلام بهالتراك.', "We didn't hear any talking on this track."));
        if ((d.lines || []).length) select('cap', null, 0);
      } else if (d.error || d.cancelled) { S.capJob = { busy: false, msg: d.error || '', pct: 0 }; }
      else { S.capJob.busy = true; S.capJob.pct = d.pct || 0; S.capJob.msg = d.step === 'words' ? T('يكتب الكلام... ', 'Writing the words... ') + Math.round((d.pct || 0) * 100) + '%'
        : d.step === 'gulf' ? T('ننزّل نموذج اللهجة (مرة وحدة): ', 'Downloading the dialect model (once): ') + (d.total ? `${Math.round(d.got / 1048576)} / ${Math.round(d.total / 1048576)} MB` : '')
        : T('نجهّز الصوت...', 'Preparing the sound...');
        if (d.step === 'gulf' && d.total) S.capJob.pct = d.got / d.total; }
      if (S.rail === 'tools') renderRail();
      break;
    case 'st_export': onExport(d); break;
    case 'st_trim': onTrim(d); break;
  }
};

/* ------------------------------------------------------------ sound filters: per mixer channel, added when saving */
const FX_PRESETS = [
  { id: 'none', name: () => T('بدون فلاتر', 'No filters'), fx: {} },
  { id: 'clear', name: () => T('صوت مايك واضح', 'Clear mic'), fx: { highpass: 80, gate: 25, denoise: 35, comp: 45, deess: 30, treble: 2, limit: true } },
  { id: 'aiclean', name: () => T('تنظيف ذكي', 'AI clean'), fx: { highpass: 80, ai: 100, gate: 15, comp: 45, deess: 30, treble: 1, limit: true } },
  { id: 'podcast', name: () => T('بودكاست', 'Podcast'), fx: { highpass: 90, gate: 35, denoise: 45, comp: 70, bass: 2, mid: 1, deess: 40, gain: 2, limit: true } },
  { id: 'noisy', name: () => T('غرفة فيها ضجة', 'Noisy room'), fx: { highpass: 100, gate: 50, denoise: 80, comp: 40, limit: true } },
  { id: 'game', name: () => T('صوت اللعبة', 'Game sound'), fx: { comp: 35, bass: 2, limit: true } },
  { id: 'radio', name: () => T('راديو', 'Radio'), fx: { highpass: 350, mid: 6, treble: -10, comp: 80, gain: 2, limit: true } },
  { id: 'deep', name: () => T('صوت عميق', 'Deep voice'), fx: { pitch: -3, bass: 4, comp: 40, limit: true } },
  { id: 'chipmunk', name: () => T('صوت سنجاب', 'Chipmunk'), fx: { pitch: 7, limit: true } },
  { id: 'hall', name: () => T('قاعة كبيرة', 'Big hall'), fx: { echo: 60 } },
];
const FX_ROWS = [
  { k: 'gain', min: -20, max: 20, step: 0.1, unit: 'dB', name: () => T('علو الصوت', 'Loudness'), help: () => T('يرفع أو يوطّي القناة كلها.', 'Makes the whole channel louder or quieter.') },
  { k: 'highpass', min: 0, max: 400, step: 10, unit: 'Hz', name: () => T('قص الأصوات الثقيلة', 'Cut low rumble'), help: () => T('يشيل الهمهمة والزنّة وضربات المايك. 80 مناسب للصوت.', 'Takes out hum, rumble and mic bumps. 80 suits a voice.') },
  { k: 'gate', min: 0, max: 100, step: 1, unit: '%', name: () => T('بوابة الضوضاء', 'Noise gate'), help: () => T('تسكّت الخلفية لما ما تتكلم.', 'Silences the background while you are not talking.') },
  { k: 'ai', min: 0, max: 100, step: 1, unit: '%', name: () => T('إزالة الضوضاء الذكية', 'AI noise removal'), help: () => T('ذكاء اصطناعي يشتغل على جهازك بدون إنترنت: يشيل المروحة والمكيف والوشيش، ويخفف صوت الكيبورد، ويخلي صوتك وضحكك.', 'AI that runs on your PC, no internet: takes out fans, AC and hiss, softens the keyboard, and keeps your voice and laughs.') },
  { k: 'denoise', min: 0, max: 100, step: 1, unit: '%', name: () => T('إزالة الضوضاء', 'Noise removal'), help: () => T('يشيل الصوت الثابت مثل المروحة والمكيف.', 'Takes out steady noise like a fan or the AC.') },
  { k: 'comp', min: 0, max: 100, step: 1, unit: '%', name: () => T('الضاغط', 'Compressor'), help: () => T('يقرّب الصوت العالي من الواطي، فيصير الكلام مسموع وثابت.', 'Brings loud and quiet closer, so speech is clear and even.') },
  { k: 'bass', min: -12, max: 12, step: 0.1, unit: 'dB', eq: true, name: () => T('الثقيل', 'Bass'), help: () => '' },
  { k: 'mid', min: -12, max: 12, step: 0.1, unit: 'dB', eq: true, name: () => T('الوسط', 'Mids'), help: () => '' },
  { k: 'treble', min: -12, max: 12, step: 0.1, unit: 'dB', eq: true, name: () => T('الحاد', 'Treble'), help: () => '' },
  { k: 'deess', min: 0, max: 100, step: 1, unit: '%', name: () => T('تخفيف السين والصفير', 'Soften “s” sounds'), help: () => T('يخفف الصوت الحاد لحرف السين والشين.', 'Softens the sharp hiss of “s” and “sh”.') },
  { k: 'echo', min: 0, max: 100, step: 1, unit: '%', name: () => T('الصدى', 'Echo'), help: () => T('قليل يعطي إحساس غرفة، وكثير يصير صدى واضح.', 'A little feels like a room, a lot is a clear echo.') },
  { k: 'pitch', min: -12, max: 12, step: 1, unit: '', name: () => T('طبقة الصوت', 'Pitch'), help: () => T('أقل من صفر أثقل، وأكثر من صفر أحد.', 'Below zero is deeper, above zero is higher.') },
];
// ready-made sound effects (made with FFmpeg in the program: see VoiceFx in audiofx.go)
const FX_VOICES = [
  [() => T('أجهزة', 'Devices'), [['robot', 'روبوت', 'Robot'], ['phone', 'تلفون', 'Phone'], ['oldphone', 'تلفون قديم', 'Old phone'], ['walkie', 'لاسلكي', 'Walkie-talkie'], ['megaphone', 'مكبر صوت', 'Megaphone'], ['pa', 'إعلان مطار', 'Airport call'], ['helmet', 'خوذة وقناع', 'Helmet']]],
  [() => T('أماكن', 'Places'), [['underwater', 'تحت الماء', 'Underwater'], ['cave', 'كهف', 'Cave'], ['stadium', 'ملعب', 'Stadium'], ['hall', 'قاعة كبيرة', 'Big hall'], ['canyon', 'صدى جبال', 'Canyon'], ['distant', 'صوت بعيد', 'Far away']]],
  [() => T('شخصيات', 'Characters'), [['monster', 'وحش', 'Monster'], ['demon', 'شيطان', 'Demon'], ['giant', 'عملاق', 'Giant'], ['chipmunk', 'سنجاب', 'Chipmunk'], ['alien', 'فضائي', 'Alien'], ['ghost', 'شبح', 'Ghost']]],
  [() => T('ستايل', 'Style'), [['8bit', '\u200e8-bit', '8-bit'], ['space', 'فضاء', 'Space'], ['wobble', 'صوت يرجف', 'Wobble'], ['choppy', 'صوت يتقطع', 'Choppy'], ['dizzy', 'دوخة', 'Dizzy'], ['distort', 'تشويش', 'Distortion']]],
];
const fxVoiceName = (id) => { for (const [, list] of FX_VOICES) for (const [v, ar, en] of list) if (v === id) return T(ar, en); return ''; };
// the effects list stays open or closed as the user left it
document.addEventListener('toggle', (e) => { if (S.fx && e.target.classList && e.target.classList.contains('fx-vox')) S.fx.voxOpen = e.target.open; }, true);
function fxActive(fx) { return !!fx && !fx.off && (FX_ROWS.some((r) => +fx[r.k]) || !!fx.limit || !!fx.voice); }
// only the settings that are on are kept
function fxClean(fx) {
  const o = {};
  FX_ROWS.forEach((r) => { const v = +fx[r.k] || 0; if (v && !(r.k === 'highpass' && v < 40)) o[r.k] = v; });
  if (fx.limit) o.limit = true;
  if (fx.voice) o.voice = fx.voice;
  if (!Object.keys(o).length) return null;
  if (fx.preset) o.preset = fx.preset;
  if (fx.off) o.off = true;
  return o;
}
function fxVal(r, v) {
  if (r.k === 'highpass') return v < 40 ? T('مطفي', 'Off') : v + ' Hz';
  if (r.k === 'pitch') return (v > 0 ? '+' : '') + v;
  if (r.unit === 'dB') return (v > 0 ? '+' : '') + v + ' dB';
  return v ? v + '%' : T('مطفي', 'Off');
}
// what "Hear before and after" plays for a channel: its sound at the play head
function fxSource(c) {
  if (!c.bus) { const k = +c.id.slice(1); return { file: '', stream: S.P.tracks[k].stream, at: locate(S.t).src }; }
  const list = S.P.audio.filter((a) => (a.track || 0) === c.row);
  if (!list.length) return null;
  const a = list.find((a) => S.t >= a.start && S.t < a.start + a.len) || list[0];
  return { file: a.file, stream: 0, at: a.in + clamp(S.t - a.start, 0, Math.max(0, a.len - 1)) };
}
function fxBody() {
  const E = S.fx.edit, on = !!(S.fx.els || S.fx.wait);
  const row = (r) => { const v = +E[r.k] || 0; return `<div class="fx-row"><div class="fx-lab"><b>${esc(r.name())}</b>${r.help() ? `<small>${esc(r.help())}</small>` : ''}</div>
    <input type="range" min="${r.min}" max="${r.max}" step="${r.step}" value="${v}" data-fxk="${r.k}" data-unit="${r.unit}" aria-label="${esc(r.name())}"></div>`; };
  return `<div class="fx-presets" role="group" aria-label="${T('قوالب جاهزة', 'Ready-made')}">${FX_PRESETS.map((p) => `<button class="${(E.preset || 'none') === p.id ? 'on' : ''}" data-fxp="${p.id}">${esc(p.name())}</button>`).join('')}</div>
  <details class="fx-vox"${E.voice || S.fx.voxOpen ? ' open' : ''}>
    <summary>${T('مؤثرات الصوت', 'Sound effects')} <small>(${FX_VOICES.reduce((n, g) => n + g[1].length, 0)})</small><b><bdi>${E.voice ? esc(fxVoiceName(E.voice)) : T('بدون مؤثر', 'No effect')}</bdi></b></summary>
    <div class="fx-vox-body">${FX_VOICES.map(([g, list]) => `<div class="fx-vox-grp"><span>${esc(g())}</span><div>${list.map(([id, ar, en]) => `<button data-fxv="${id}" class="${E.voice === id ? 'on' : ''}" aria-pressed="${E.voice === id}"><bdi>${esc(T(ar, en))}</bdi></button>`).join('')}</div></div>`).join('')}
      <button class="btn small ghost" data-fxv="" ${E.voice ? '' : 'disabled'}>${T('بدون مؤثر', 'No effect')}</button></div>
  </details>
  <div class="fx-grid">
    ${FX_ROWS.filter((r) => !r.eq).slice(0, 5).map(row).join('')}
    <div class="fx-eq"><div class="fx-sub">${T('معادل الصوت', 'Equalizer')}</div>${FX_ROWS.filter((r) => r.eq).map(row).join('')}</div>
    ${FX_ROWS.filter((r) => !r.eq).slice(5).map(row).join('')}
    <label class="fx-check"><input type="checkbox" data-fxlimit ${E.limit ? 'checked' : ''}> <span><b>${T('الليمتر', 'Limiter')}</b><small>${T('يمنع التشويش لما يعلى الصوت فجأة (مثل الصراخ).', 'Stops distortion when the sound suddenly gets loud (like shouting).')}</small></span></label>
  </div>
  <div class="fx-foot">
    <button class="btn small primary" data-fxprev ${S.fx.src ? '' : 'disabled'}>${on ? T('وقّف', 'Stop') : T('اسمع قبل وبعد', 'Hear before and after')}</button>
    <div class="fx-ab" role="group" aria-label="${T('اللي تسمعه الحين', 'What you hear now')}" ${S.fx.els ? '' : 'hidden'}>
      <button data-fxab="b" class="${S.fx.ab === 'b' ? 'on' : ''}" aria-pressed="${S.fx.ab === 'b'}">${T('بدون الفلاتر', 'Without filters')}</button><button data-fxab="a" class="${S.fx.ab === 'a' ? 'on' : ''}" aria-pressed="${S.fx.ab === 'a'}">${T('بالفلاتر', 'With filters')}</button>
    </div>
    <span class="fx-state" id="fxState" aria-live="polite">${esc(S.fx.say || (S.fx.src ? T('يشغّل 10 ثواني من مكان المؤشر وتعيد نفسها. بدّل بين «بدون» و«بالفلاتر» وأنت تسمع.', 'Plays 10 seconds from the play head, over and over. Switch between “without” and “with” while you listen.') : T('ما فيه أصوات بهالقناة للحين.', 'There are no sounds on this channel yet.')))}</span>
    <label class="fx-off"><input type="checkbox" data-fxoff ${E.off ? 'checked' : ''}> ${T('اطفها مؤقتاً', 'Turn off for now')}</label>
    <button class="btn small ghost" data-fxclear ${fxActive(Object.assign({}, E, { off: false })) ? '' : 'disabled'}><svg><use href="#i-x"/></svg>${T('شيل الفلاتر', 'Remove the filters')}</button>
  </div>
  <p class="fx-note">${T('الفلاتر تنضاف على الفيديو وقت الحفظ. المعاينة العادية تشغّل الصوت بدونها.', 'The filters are added to the video when you save it. The normal preview plays the sound without them.')}</p>`;
}
function fxOpen(c) {
  if (S.playing) pause();
  S.fx = { c, edit: Object.assign({}, c.get().fx || {}), src: fxSource(c), els: null, wait: false, ab: 'b', say: '' };
  modal(T('فلاتر الصوت: ', 'Sound filters: ') + c.name, fxBody(), T('تمام', 'OK'), { wide: true }).then((ok) => {
    fxStop();
    const f = S.fx; S.fx = null;
    if (ok && f) commit(() => { f.c.get().fx = fxClean(f.edit); });
  });
  const body = $('mBody');
  const changed = () => { // a setting changed: what you hear follows (made again a moment later)
    delete S.fx.edit.preset;
    body.querySelectorAll('[data-fxp]').forEach((b) => b.classList.remove('on'));
    if (S.fx.els || S.fx.wait) fxAgain();
  };
  body.oninput = (e) => {
    const k = e.target.dataset.fxk; if (!k || !S.fx) return;
    const r = FX_ROWS.find((x) => x.k === k), v = +e.target.value;
    S.fx.edit[k] = v;
    void r;
    changed();
  };
  body.onchange = (e) => {
    if (!S.fx) return;
    if (e.target.matches('[data-fxlimit]')) { S.fx.edit.limit = e.target.checked; changed(); }
    if (e.target.matches('[data-fxoff]')) S.fx.edit.off = e.target.checked;
  };
  body.onclick = (e) => {
    if (!S.fx) return;
    let b;
    if ((b = e.target.closest('[data-fxp]'))) {
      const p = FX_PRESETS.find((x) => x.id === b.dataset.fxp);
      S.fx.edit = Object.assign({ preset: p.id }, p.fx);
      if (S.fx.els || S.fx.wait) fxAgain();
      body.innerHTML = fxBody();
      const pb = body.querySelector(`[data-fxp="${p.id}"]`); if (pb) pb.focus();
      return;
    }
    if ((b = e.target.closest('[data-fxab]'))) { fxAB(b.dataset.fxab); return; }
    if ((b = e.target.closest('[data-fxv]'))) { // a sound effect (the same one again takes it off)
      const v = b.dataset.fxv;
      S.fx.edit.voice = v && S.fx.edit.voice !== v ? v : '';
      if (!S.fx.edit.voice) delete S.fx.edit.voice;
      delete S.fx.edit.preset;
      S.fx.voxOpen = true;
      if (S.fx.els || S.fx.wait) fxAgain();
      body.innerHTML = fxBody();
      const f = body.querySelector(`[data-fxv="${v}"]`); if (f && !f.disabled) f.focus();
      if (S.fx.src && !S.fx.els && !S.fx.wait && S.fx.edit.voice) fxSay(T('اضغط «اسمع قبل وبعد» عشان تسمع المؤثر.', 'Press “Hear before and after” to hear the effect.'));
      return;
    }
    if (e.target.closest('[data-fxclear]')) { // every filter of this channel off
      S.fx.edit = {};
      if (S.fx.els || S.fx.wait) fxAgain();
      body.innerHTML = fxBody();
      fxSay(T('انشالت كل الفلاتر. اضغط «تمام» عشان تنحفظ.', 'All filters removed. Press “OK” to keep it.'));
      return;
    }
    if (e.target.closest('[data-fxprev]')) { if (S.fx.els || S.fx.wait) fxStop(); else fxPreview(); }
  };
}
function fxSay(t) { if (S.fx) S.fx.say = t; const el = $('fxState'); if (el) el.textContent = t; }
function fxUI() { // the play button and the switch follow the state
  const f = S.fx; if (!f) return;
  const b = document.querySelector('#mBody [data-fxprev]');
  if (b) b.textContent = f.els || f.wait ? T('وقّف', 'Stop') : T('اسمع قبل وبعد', 'Hear before and after');
  const ab = document.querySelector('#mBody .fx-ab');
  if (ab) {
    ab.hidden = !f.els;
    ab.querySelectorAll('[data-fxab]').forEach((x) => { const on = x.dataset.fxab === f.ab; x.classList.toggle('on', on); x.setAttribute('aria-pressed', on); });
  }
}
function fxAsk() {
  const f = S.fx; if (!f || !f.src) return;
  f.wait = true;
  const fx = fxClean(f.edit) || {}; delete fx.off;
  call('stFxPreview', f.src.file, f.src.stream, f.src.at, fx).catch(() => { f.wait = false; fxSay(T('ما قدرنا نجهّز المقطع.', "Couldn't get it ready.")); fxUI(); });
}
function fxPreview() {
  fxSay(T('نجهّز المقطع...', 'Getting it ready...'));
  fxAsk(); fxUI();
}
// settings changed while listening: make the piece again a moment after the last change
const fxAgain = debounce(() => {
  if (!S.fx || !(S.fx.els || S.fx.wait)) return;
  fxSay(T('نحدّث الصوت بالإعدادات الجديدة...', 'Updating the sound with the new settings...'));
  fxAsk();
}, 650);
function fxPrevReady(d) {
  const f = S.fx; if (!f || !f.wait) return;
  f.wait = false;
  if (!d.ok) { fxSay(T('ما قدرنا نجهّز المقطع.', "Couldn't get it ready.")); fxUI(); return; }
  // both play together, over and over; the switch only changes which one is heard
  const at = f.els ? f.els.b.currentTime : 0;
  fxHalt(f);
  const mk = (url) => { const el = new Audio(url); el.loop = true; el.preload = 'auto'; return el; };
  const els = { b: mk(d.before), a: mk(d.after) };
  f.els = els;
  fxAB(f.ab);
  let ready = 0;
  const go = () => {
    if (++ready < 2 || f.els !== els) return;
    els.b.currentTime = els.a.currentTime = at;
    els.b.play().catch(() => {}); els.a.play().catch(() => {});
  };
  els.b.addEventListener('canplaythrough', go, { once: true });
  els.a.addEventListener('canplaythrough', go, { once: true });
  f.sync = setInterval(() => { // keep the two together
    if (f.els !== els) return;
    if (Math.abs(els.a.currentTime - els.b.currentTime) > 0.04) els.a.currentTime = els.b.currentTime;
  }, 400);
  fxSay(T('بدّل بين «بدون الفلاتر» و«بالفلاتر» وأنت تسمع. المقطع يعيد نفسه.', 'Switch between “Without filters” and “With filters” while you listen. The piece plays over and over.'));
  fxUI();
}
function fxAB(which) {
  const f = S.fx; if (!f) return;
  f.ab = which === 'a' ? 'a' : 'b';
  if (f.els) { f.els.b.volume = f.ab === 'b' ? 1 : 0; f.els.a.volume = f.ab === 'a' ? 1 : 0; }
  fxUI();
}
function fxHalt(f) {
  if (f.sync) { clearInterval(f.sync); f.sync = 0; }
  if (f.els) { for (const el of [f.els.b, f.els.a]) { el.pause(); el.removeAttribute('src'); el.load(); } f.els = null; }
}
function fxStop() {
  const f = S.fx; if (!f) return;
  f.wait = false;
  fxHalt(f);
  fxSay('');
  const el = $('fxState');
  if (el) el.textContent = f.src ? T('يشغّل 10 ثواني من مكان المؤشر وتعيد نفسها. بدّل بين «بدون» و«بالفلاتر» وأنت تسمع.', 'Plays 10 seconds from the play head, over and over. Switch between “without” and “with” while you listen.') : '';
  fxUI();
}

/* ------------------------------------------------------------ mixer: every sound in one fixed place */
// every audio track has its own mixer channel (rows[i] for track i)
function rowOf(a) { return (S.P.rows && S.P.rows[a.track || 0]) || { volume: 100, mute: false }; }
// one channel per audio track; an older project's "music" and "effects"
// channels move to the sounds (volume) and the tracks they are on (filters)
function rowsFit(P) {
  P.rows = Array.isArray(P.rows) ? P.rows : [];
  for (const [bus, music] of [[P.music, true], [P.sfx, false]]) {
    if (!bus) continue;
    const g = bus.mute ? 0 : (bus.volume == null ? 100 : bus.volume) / 100;
    for (const a of P.audio || []) {
      if ((a.kind === 'music') !== music) continue;
      if (g !== 1) a.volume = Math.round(a.volume * g);
      const r = a.track || 0;
      if (bus.fx) { while (P.rows.length <= r) P.rows.push({ volume: 100, mute: false }); if (!P.rows[r].fx) P.rows[r].fx = Object.assign({}, bus.fx); }
    }
  }
  delete P.music; delete P.sfx;
  const n = P.audio_tracks || 1;
  while (P.rows.length < n) P.rows.push({ volume: 100, mute: false });
  P.rows.length = n;
}
function mixChannels() {
  const ch = S.P.tracks.map((t, k) => ({ id: 't' + k, name: t.title, vol: t.volume, mute: !!t.mute, get: () => S.P.tracks[k] }));
  rowsFit(S.P);
  S.P.rows.forEach((r, i) => ch.push({ id: 'r' + i, row: i, name: T('تراك صوت ', 'Audio track ') + (i + 1), short: T('صوت ', 'Audio ') + (i + 1), bus: true, vol: r.volume, mute: !!r.mute, get: () => S.P.rows[i], n: S.P.audio.filter((a) => (a.track || 0) === i).length }));
  return ch;
}
function renderMixer() {
  const box = $('mxStrips');
  if (!box || !S.P) return;
  if (box.contains(document.activeElement) && document.activeElement.classList.contains('mx-fader') && S.mixDragging) return; // don't disturb a fader in use
  box.innerHTML = mixChannels().map((c) => `<div class="mx-strip${c.bus ? ' bus' : ''}${S.solo.has(c.id) ? ' solo' : ''}${c.mute || (c.bus && !c.n) ? ' off' : ''}" data-ch="${c.id}">
    <label class="mx-val" title="${T('اكتب الصوت (من 0 إلى 200)', 'Type the volume (0 to 200)')}"><input type="number" min="0" max="200" step="1" value="${c.vol}" aria-label="${esc(c.name)}" translate="no">%</label>
    <div class="mx-body"><div class="mx-meter"><i></i></div><input class="mx-fader" data-nonum type="range" min="0" max="200" step="5" value="${c.vol}" aria-label="${esc(c.name)}" title="${esc(c.name)}: ${c.vol}%"></div>
    <div class="mx-btns"><button class="m${c.mute ? ' on' : ''}" data-mx="m" title="${T('اكتم', 'Mute')} (M)">M</button><button class="s${S.solo.has(c.id) ? ' on' : ''}" data-mx="s" title="${T('اسمعه لحاله (بالمعاينة بس)', 'Hear it alone (preview only)')}">S</button></div>
    <button class="mx-fx${fxActive(c.get().fx) ? ' on' : ''}" data-mx="fx" title="${esc(T('فلاتر الصوت: ', 'Sound filters: ') + c.name)}">${T('فلاتر', 'FX')}</button>
    <div class="mx-name" title="${esc(c.name)}">${esc(c.short || c.name)}</div></div>`).join('');
  mixFit();
}
// the upright sliders are as long as their strip is tall
function mixFit() {
  const body = $('mxStrips').querySelector('.mx-body');
  if (body) $('mxStrips').style.setProperty('--fl', Math.max(40, body.clientHeight - 8) + 'px');
}
function mixInit() {
  const box = $('mxStrips');
  const chan = (el) => mixChannels().find((c) => c.id === el.closest('.mx-strip').dataset.ch);
  box.addEventListener('pointerdown', (e) => { if (e.target.classList.contains('mx-fader')) { S.mixDragging = true; e.target.dataset.old = e.target.value; } });
  // while dragging, the sound follows at once; letting go keeps it (one undo step)
  box.addEventListener('input', (e) => {
    const f = e.target; if (!f.classList.contains('mx-fader')) return;
    if (f.dataset.old == null) f.dataset.old = chan(f).get().volume;
    chan(f).get().volume = +f.value;
    f.closest('.mx-strip').querySelector('.mx-val input').value = f.value;
    syncMedia(S.playing);
  });
  box.addEventListener('change', (e) => {
    const f = e.target;
    if (f.matches('.mx-val input')) { // a typed volume
      const c = chan(f), v = clamp(Math.round(+f.value || 0), 0, 200);
      f.value = v; f.blur();
      commit(() => { c.get().volume = v; });
      return;
    }
    if (!f.classList.contains('mx-fader')) return;
    S.mixDragging = false;
    const c = chan(f), v = +f.value;
    c.get().volume = +(f.dataset.old ?? v); delete f.dataset.old;
    commit(() => { c.get().volume = v; });
  });
  box.addEventListener('keydown', (e) => {
    const f = e.target; if (!f.matches('.mx-val input')) return;
    if (e.key === 'Enter') f.blur();
    else if (e.key === 'Escape') { f.value = chan(f).get().volume; f.blur(); e.stopPropagation(); }
  });
  box.addEventListener('focusin', (e) => { if (e.target.matches('.mx-val input')) e.target.select(); });
  box.addEventListener('click', (e) => {
    const b = e.target.closest('[data-mx]'); if (!b) return;
    const c = chan(b);
    if (b.dataset.mx === 'fx') { fxOpen(c); return; }
    if (b.dataset.mx === 'm') commit(() => { c.get().mute = !c.get().mute; });
    else { if (S.solo.has(c.id)) S.solo.delete(c.id); else S.solo.add(c.id); renderMixer(); syncMedia(S.playing); }
  });
}
// level of each channel while playing (the loudest point of the last moment)
const meterBuf = new Float32Array(512);
function peakOf(an) {
  if (!an) return 0;
  an.getFloatTimeDomainData(meterBuf);
  let m = 0; for (let i = 0; i < meterBuf.length; i++) m = Math.max(m, Math.abs(meterBuf[i]));
  return m;
}
function mixMeters(off) {
  const box = $('mxStrips'); if (!box) return;
  S.meterTick = (S.meterTick || 0) + 1;
  if (!off && S.meterTick % 2) return; // every other screen refresh is enough
  const level = {};
  if (!off) {
    S.P.tracks.forEach((t, k) => { const p = V.tracks[k]; level['t' + k] = p ? peakOf(p.an) : 0; });
    for (const a of S.P.audio) {
      const p = V.clips[a.id], id = 'r' + (a.track || 0);
      if (p && !p.el.paused) level[id] = Math.max(level[id] || 0, peakOf(p.an));
    }
  }
  box.querySelectorAll('.mx-strip').forEach((st) => {
    const v = level[st.dataset.ch] || 0, db = v > 0 ? 20 * Math.log10(v) : -60;
    const bar = st.querySelector('.mx-meter i'), h = st.querySelector('.mx-meter').clientHeight;
    bar.style.setProperty('--mh', h + 'px');
    bar.style.height = clamp((db + 60) / 60, 0, 1) * 100 + '%';
  });
}

/* ------------------------------------------------------------ project files, recent projects, old versions */
function projLabel() {
  return S.projPath ? T('المشروع: ', 'Project: ') + S.projPath.split(/[\\/]/).pop().replace(/\.sbproj$/i, '') : '';
}
async function projSave(as) {
  closeMenu();
  const r = await call('stProjectSave', S.P, !!as).catch((e) => ({ error: String(e) }));
  if (!r || r.cancelled) return;
  if (r.error) { toast(T('ما قدرنا نحفظ المشروع: ', "Couldn't save the project: ") + r.error, 'err'); return; }
  S.projPath = r.path;
  $('saveState').textContent = projLabel() + ' · ' + T('انحفظ ✓', 'saved ✓');
  toast(T(`انحفظ المشروع «${r.title}» ✓`, `Project “${r.title}” saved ✓`));
}
async function projOpen(path) {
  closeMenu();
  const r = await call('stProjectOpen', path || '').catch((e) => ({ error: String(e) }));
  if (!r || r.cancelled) return;
  if (r.error) { toast(r.error, 'err'); return; }
  if (r.elsewhere && S.empty) { toast(T(`ينفتح «${r.title}»...`, `Opening “${r.title}”...`)); return; }
  if (r.elsewhere) { toast(T(`المشروع «${r.title}» لمقطع ثاني، فانفتح بنافذة لحاله.`, `“${r.title}” is for another clip, so it opened in its own window.`)); return; }
  pushUndo(JSON.stringify(S.P), T('فتحت مشروع', 'Opened a project')); S.P = r.project; S.projPath = r.path;
  afterHistory();
  $('saveState').textContent = projLabel();
  toast(T(`انفتح المشروع «${r.title}»`, `Opened “${r.title}”`));
}
const fmtWhen = (unix) => new Date(unix * 1000).toLocaleString(EN ? 'en-GB' : 'ar-KW-u-nu-latn', { dateStyle: 'medium', timeStyle: 'short' });
async function projVersions() {
  closeMenu();
  const list = await call('stVersions').catch(() => []) || [];
  const why = { save: T('حفظ', 'Saved'), auto: T('تلقائي', 'Automatic'), restore: T('قبل ما رجّعنا نسخة', 'Before a restore'), reset: T('قبل المسح', 'Before clearing') };
  const html = list.length ? `<div class="sub">${T('البرنامج يحفظ نسخة من تعديلك كل ما تحفظ، وكل عشر دقايق شغل، وقبل ما ترجّع نسخة ثانية. اختار وحدة عشان ترجعها، وتعديلك الحين ينحفظ قبلها.', 'A copy of your editing is kept on every save, every ten minutes of work, and before you bring another back. Pick one to bring it back; your editing now is kept first.')}</div>` +
    `<div class="vlist">${list.map((v) => `<button class="vrow" data-ver="${v.id}"><b>${esc(fmtWhen(v.at))}</b><span>${esc(why[v.why] || v.why)} · ${T('قطع', 'pieces')} ${v.pieces} · ${T('الطول', 'length')} <span translate="no">${fmt(v.length, false)}</span> · ${T('عناصر', 'items')} ${v.items}</span></button>`).join('')}</div>`
    : `<div class="sub">${T('ما فيه نسخ قديمة للحين. أول ما تحفظ أو تشتغل عشر دقايق تنحفظ نسخة.', 'No old versions yet. One is kept when you save or after ten minutes of work.')}</div>`;
  const p = modal(T('النسخ القديمة', 'Old versions'), html, T('تمام', 'OK'), { noCancel: true, wide: true });
  $('mBody').querySelectorAll('[data-ver]').forEach((b) => { b.onclick = async () => {
    closeModal(false);
    const r = await call('stVersionLoad', b.dataset.ver).catch((e) => ({ error: String(e) }));
    if (!r || r.error) { toast(T('ما قدرنا نرجّع النسخة.', "Couldn't bring the version back."), 'err'); return; }
    pushUndo(JSON.stringify(S.P), T('رجعت نسخة قديمة', 'Brought back an old version')); S.P = r.project; afterHistory();
    toast(T('رجعت النسخة ✓ (تقدر تتراجع بـ Ctrl+Z)', 'Version brought back ✓ (Ctrl+Z undoes it)'));
  }; });
  await p;
}
async function renderRecent() {
  const list = (await call('stRecent').catch(() => [])) || [];
  $('recentList').innerHTML = list.length ? list.slice(0, 8).map((r) => `<button data-recent="${esc(r.path)}" ${r.missing ? 'disabled' : ''} title="${esc(r.path)}"><svg><use href="#i-folder"/></svg><span>${esc(r.title)}</span><small>${r.missing ? T('انحذف', 'gone') : esc(fmtWhen(r.at))}</small></button>`).join('')
    : `<div class="empty">${T('ما فيه مشاريع محفوظة للحين.', 'No saved projects yet.')}</div>`;
}
function closeMenu() { closeMenus(); }
function projDefaults() {
  const P = S.P;
  // a project from Go may hold no list at all (null): the page always needs one
  P.overlays = P.overlays || []; P.audio = P.audio || []; P.tracks = P.tracks || []; P.segments = P.segments || [];
  P.captions = P.captions || { on: false, lines: [] }; P.captions.lines = P.captions.lines || [];
  P.zoom = P.zoom || { level: 1.8, regions: [] }; P.zoom.regions = P.zoom.regions || [];
  P.vertical = P.vertical || { on: false, layout: 'blur' };
  P.fade = P.fade || { in: 0, out: 0 };
  P.markers = P.markers || [];
  P.media = P.media || []; P.vtracks = P.vtracks || [];
  P.audio_tracks = P.audio_tracks || 1;
  rowsFit(P);
}
// links for the pictures and sounds of a project that was opened or brought back
async function ensureUrls() {
  const P = S.P;
  const need = [...P.overlays.filter((o) => o.kind === 'image').map((o) => o.src), ...P.segments.map((s) => s.key && s.key.bgf), ...P.audio.map((a) => a.file), ...(P.media || []).map((m) => m.file)].filter((f) => f && !S.urls[f]);
  if (!need.length) return;
  Object.assign(S.urls, (await call('stURLs', [...new Set(need)]).catch(() => null)) || {});
}

function markAt(kind) {
  if (kind === 'in') S.markIn = S.t; else S.markOut = S.t;
  if (S.markIn != null && S.markOut != null && S.markOut < S.markIn) [S.markIn, S.markOut] = [S.markOut, S.markIn];
  renderTimeline(); rangeHint();
}
function rangeHint() {
  const has = S.markIn != null || S.markOut != null;
  $('tlHint').textContent = has ? T(`المنطقة: ${fmt(S.markIn ?? 0)} ← ${fmt(S.markOut ?? outDur())} · Delete يقصها · X يلغيها`, `Range: ${fmt(S.markIn ?? 0)} → ${fmt(S.markOut ?? outDur())} · Delete cuts it · X clears it`)
    : ((m) => T(`مسافة: تشغيل · ${keyShow(m.split)}: قص · ${keyShow(m.in)} و ${keyShow(m.out)}: منطقة · ${keyShow(m.marker)}: علامة · F1: كل الاختصارات`, `${keyShow(m.play)}: play · ${keyShow(m.split)}: split · ${keyShow(m.in)} and ${keyShow(m.out)}: range · ${keyShow(m.marker)}: marker · F1: all shortcuts`))(keyMap());
}
function clearRange() { S.markIn = S.markOut = null; renderTimeline(); rangeHint(); }
// cut the I–O range out of the final video
function cutRange() {
  const a = S.markIn ?? 0, b = S.markOut ?? outDur();
  if (b - a < 0.1) { toast(T('المنطقة قصيرة واجد.', 'The range is too short.')); return; }
  if (a <= 0.05 && b >= outDur() - 0.05) { toast(T('ما تقدر تقص الفيديو كله.', "You can't cut the whole video.")); return; }
  const st = starts(), cuts = [];
  S.P.segments.forEach((s, i) => {
    const s0 = st[i], s1 = s0 + segDur(s), x0 = Math.max(a, s0), x1 = Math.min(b, s1);
    if (x1 - x0 > 0.01) cuts.push({ id: s.id, from: s.in + (x0 - s0) * s.speed, to: s.in + (x1 - s0) * s.speed });
  });
  commit(() => { cutOut(cuts, S.ripple); if (S.ripple) rippleOut(a, b); });
  clearRange(); seek(a);
  toast(T('انقصّت المنطقة ✓ (Ctrl+Z يرجّعها)', 'Range cut ✓ (Ctrl+Z brings it back)'));
}
function toggleMarker() {
  const m = S.P.markers || [], near = m.findIndex((x) => Math.abs(x - S.t) < 0.25);
  commit(() => { if (near >= 0) S.P.markers.splice(near, 1); else S.P.markers.push(S.t); S.P.markers.sort((x, y) => x - y); });
}
function jumpMarker(d) {
  const m = (S.P.markers || []).filter((x) => (d > 0 ? x > S.t + 0.05 : x < S.t - 0.05));
  if (!m.length) return;
  seek(d > 0 ? m[0] : m[m.length - 1]);
}
const COPYABLE = ['ov', 'au', 'seg', 'cap'];
function selItem(s = S.sel) {
  if (!s) return null;
  if (s.kind === 'ov') return S.P.overlays.find((x) => x.id === s.id);
  if (s.kind === 'au') return S.P.audio.find((x) => x.id === s.id);
  if (s.kind === 'seg') return S.P.segments.find((x) => x.id === s.id);
  if (s.kind === 'cap') return (S.P.captions.lines || [])[s.idx];
  return null;
}
function copySel() {
  const s = S.sel, item = selItem();
  if (!item) { toast(T('اختار قطعة فيديو أو نص أو ملصق أو صوت أو سطر ترجمة عشان تنسخه.', 'Select a video piece, text, sticker, sound or caption line to copy it.')); return null; }
  const m = s.kind === 'seg' && item.src ? mediaOf(item.src) : null;
  S.copied = { kind: s.kind, data: JSON.parse(JSON.stringify(item)), media: m ? JSON.parse(JSON.stringify(m)) : null,
    linked: s.kind === 'seg' ? JSON.parse(JSON.stringify(linkedTo(item.id))) : [] };
  return S.copied;
}
// cut: copied, then taken away
function cutSel() {
  if (multiOn()) { multiOnly(); return; }
  if (!S.sel || !COPYABLE.includes(S.sel.kind)) { toast(T('اختار شي عشان تقصه.', 'Select something to cut it.')); return; }
  if (S.sel.kind === 'seg' && S.P.segments.length < 2) { toast(T('لازم تبقى قطعة وحدة على الأقل.', 'At least one piece has to stay.')); return; }
  if (!copySel()) return;
  deleteSel();
  toast(T('انقص ✓ اضغط Ctrl+V عشان تلصقه بمكان المؤشر.', 'Cut ✓ Press Ctrl+V to paste it at the playhead.'));
}
function pasteAt(t, from, track) {
  const c = from || S.copied;
  if (!c) { toast(T('ما نسخت شي للحين (Ctrl+C).', "Nothing copied yet (Ctrl+C).")); return; }
  const d = JSON.parse(JSON.stringify(c.data));
  if (c.kind === 'seg') { pasteSeg(d, c.media, t, null, c.linked); return; }
  if (c.kind === 'cap') {
    const len = d.to - d.from; d.from = clamp(t, 0, Math.max(0, outDur() - 0.2)); d.to = Math.min(outDur(), d.from + len);
    commit(() => { S.P.captions.lines.push(d); S.P.captions.lines.sort((x, y) => x.from - y.from); }, T('لصقت سطر ترجمة', 'Pasted a caption line'));
    const i = S.P.captions.lines.findIndex((l) => Math.abs(l.from - d.from) < 1e-3 && l.text === d.text);
    if (i >= 0) select('cap', null, i);
    return;
  }
  if (c.kind === 'ov') { d.id = uid('o'); const len = d.end - d.start; if (d.vt > S.P.vtracks.length) d.vt = S.P.vtracks.length; if (d.vt) t = vtFit(d.vt, d.id, t, len); d.start = t; d.end = t + len; commit(() => { S.P.overlays.push(d); }); select('ov', d.id); }
  else { d.id = uid('a'); d.start = t; delete d.link; delete d.link_at; if (track != null) d.track = track; commit(() => { S.P.audio.push(d); }); select('au', d.id); }
}
// a copied video piece goes in at the playhead (at the nearer end of the piece it is in),
// or right after a given piece; what comes after it moves on
function pasteSeg(d, media, t, after, linked) {
  if (d.src && !mediaOf(d.src) && !media) { toast(T('الفيديو اللي منه القطعة مو موجود بملفات المشروع.', "The video this piece comes from isn't in the project files."), 'err'); return; }
  const st = starts(), segs = S.P.segments;
  const others = segs.map((x, k) => ({ s: x, a: st[k], d: segDur(x), prev: k > 0 ? segs[k - 1].id : '' }));
  d.id = uid('s'); delete d.gap; delete d.trans;
  if (after) t = st[segs.indexOf(after)] + segDur(after);
  else { const on = others.find((o) => t > o.a + 0.01 && t < o.a + o.d - 0.01); if (on) t = t - on.a < on.d / 2 ? on.a : on.a + on.d; }
  commit(() => {
    if (d.src && !mediaOf(d.src)) S.P.media = [...(S.P.media || []), media];
    S.P.segments = arrangePieces(others, d, segDur(d), Math.max(0, t));
    for (const a of linked || []) S.P.audio.push({ ...a, id: uid('a'), link: d.id }); // its linked sounds come too
  }, T('لصقت قطعة فيديو', 'Pasted a video piece'));
  select('seg', d.id);
}
// the sound of a video piece goes to its own place on the sound tracks (at the same
// time), and the piece itself becomes silent
async function detachAudio(s) {
  if (!s) { toast(T('اختار قطعة فيديو أول.', 'Select a video piece first.')); return; }
  const m = s.src ? mediaOf(s.src) : null, jobs = [];
  S.P.tracks.forEach((t, k) => {
    if (t.mute || (s.mute || []).includes(k)) return;
    const stream = m ? mediaStreamOf(m, k) : t.stream;
    if (stream == null || stream < 0) return;
    jobs.push({ k, stream, title: t.title, volume: t.volume });
  });
  if (!jobs.length) { toast(T('ما فيه صوت بهالقطعة تقدر تفصله.', 'There is no sound in this piece to detach.')); return; }
  toast(T('نفصل الصوت...', 'Detaching the sound...'));
  const got = [];
  for (const j of jobs) {
    const r = await call('stDetachAudio', s.src || '', j.stream, s.in, s.out, s.speed || 1).catch(() => null);
    if (!r || !r.ok) { toast(T('ما قدرنا نفصل الصوت.', "Couldn't detach the sound."), 'err'); return; }
    got.push({ ...j, ...r });
  }
  const base = m ? m.name : (S.clip.title || T('المقطع', 'Clip'));
  commit(() => {
    const seg = S.P.segments.find((x) => x.id === s.id); if (!seg) return;
    const at = starts()[S.P.segments.indexOf(seg)];
    let rows = S.P.audio_tracks || 1;
    for (const r of got) {
      S.urls[r.file] = r.url;
      const name = got.length > 1 || !m ? `${base} · ${r.title}` : base;
      S.P.media = S.P.media || [];
      if (!S.P.media.some((x) => x.file.toLowerCase() === r.file.toLowerCase())) S.P.media.push({ id: uid('m'), kind: 'audio', file: r.file, name, len: r.len });
      const free = (k) => !S.P.audio.some((x) => (x.track || 0) === k && x.start < at + r.len - 0.01 && x.start + x.len > at + 0.01);
      let tr = -1;
      for (let k = 0; k < rows; k++) if (free(k)) { tr = k; break; }
      if (tr < 0) tr = rows < 8 ? rows++ : 0;
      S.P.audio.push({ id: uid('a'), kind: 'sfx', file: r.file, name, start: at, in: 0, len: r.len, volume: clamp(r.volume ?? 100, 0, 200),
        fade_in: seg.fade_in || 0, fade_out: seg.fade_out || 0, track: tr });
      seg.mute = [...new Set([...(seg.mute || []), r.k])];
    }
    S.P.audio_tracks = rows;
  }, T('فصلت الصوت عن الفيديو', 'Detached the sound from the video'));
  toast(T('انفصل الصوت ✓ صار بتراك الصوت تحت. تبيه يتحرك مع الفيديو؟ اختاره واضغط «اربطه».', 'Sound detached ✓ It is on the sound tracks below. Want it to move with the video? Select it and press "Link".'));
}
function duplicateSel() {
  if (multiOn()) { multiOnly(); return; }
  const c = copySel(); if (!c) return;
  if (c.kind === 'seg') { pasteSeg(JSON.parse(JSON.stringify(c.data)), c.media, 0, selItem(), c.linked); return; }
  pasteAt(c.kind === 'ov' ? c.data.end : c.kind === 'cap' ? c.data.to : c.data.start + c.data.len, c);
}

/* ------------------------------------------------------------ colours: one table for the preview and the saving */
const LUT_N = 33;
const lum = (r, g, b) => 0.2126 * r + 0.7152 * g + 0.0722 * b;
const mixv = (a, b, k) => a + (b - a) * k;
const satv = (r, g, b, k) => { const l = lum(r, g, b); return [l + (r - l) * k, l + (g - l) * k, l + (b - l) * k]; };
const curve = (v, k) => mixv(v, ss(0, 1, v), k); // a soft S: darker darks, brighter brights
// colour a dark part one way and a bright part another
function split(r, g, b, dark, light, k) {
  const l = clamp(lum(r, g, b), 0, 1), d = (1 - l) * (1 - l) * k, h = l * l * k;
  return [r + dark[0] * d + light[0] * h, g + dark[1] * d + light[1] * h, b + dark[2] * d + light[2] * h];
}
const LOOKS = [
  ['vivid', 'حيوي', 'Vivid', (r, g, b) => satv(curve(r, 0.35), curve(g, 0.35), curve(b, 0.35), 1.35)],
  ['clear', 'صافي', 'Clear', (r, g, b) => { const f = (v) => curve(clamp((v - 0.035) * 1.1, 0, 1), 0.3); return satv(f(r), f(g), f(b), 1.12); }],
  ['cinema', 'سينمائي', 'Cinema', (r, g, b) => { [r, g, b] = split(curve(r, 0.4), curve(g, 0.4), curve(b, 0.4), [-0.05, 0.02, 0.09], [0.1, 0.03, -0.09], 1); return satv(r, g, b, 1.05); }],
  ['warm', 'دافي', 'Warm', (r, g, b) => split(r * 1.05, g * 1.0, b * 0.88, [0.03, 0.01, 0], [0.04, 0.02, -0.03], 1)],
  ['gold', 'ذهبي', 'Golden', (r, g, b) => { [r, g, b] = satv(curve(r, 0.25), curve(g, 0.25), curve(b, 0.25), 0.85); return [r * 1.1 + 0.02, g * 1.0 + 0.01, b * 0.72]; }],
  ['cold', 'بارد', 'Cold', (r, g, b) => split(r * 0.9, g * 0.99, b * 1.08, [0, 0.01, 0.05], [-0.02, 0, 0.04], 1)],
  ['night', 'ليلي', 'Night', (r, g, b) => { [r, g, b] = satv(r, g, b, 0.65); return [r * r * 0.35 + r * 0.33, g * g * 0.35 + g * 0.42, b * b * 0.3 + b * 0.62 + 0.02]; }],
  ['neon', 'نيون', 'Neon', (r, g, b) => { [r, g, b] = split(curve(r, 0.5), curve(g, 0.5), curve(b, 0.5), [0.09, -0.04, 0.16], [0.06, -0.02, 0.08], 1); return satv(r, g, b, 1.35); }],
  ['blood', 'أحمر', 'Red', (r, g, b) => { const l = lum(r, g, b), k = clamp((r - Math.max(g, b)) * 2.2, 0, 1), c = curve(l, 0.6); return [mixv(c * 1.02 + 0.02, r, k), mixv(c * 0.9, g * 0.8, k), mixv(c * 0.92, b * 0.8, k)]; }],
  ['horror', 'رعب', 'Horror', (r, g, b) => { [r, g, b] = satv(curve(r, 0.7), curve(g, 0.7), curve(b, 0.7), 0.4); return [r * 0.86, g * 0.97 + 0.01, b * 0.88]; }],
  ['war', 'حربي', 'Battlefield', (r, g, b) => { [r, g, b] = satv(curve(r, 0.6), curve(g, 0.6), curve(b, 0.6), 0.55); return split(r, g, b, [0, 0.02, 0.01], [0.04, 0.03, -0.05], 1); }],
  ['forest', 'غابة', 'Forest', (r, g, b) => split(r * 0.94, g * 1.04, b * 0.9, [-0.02, 0.05, 0.02], [0.03, 0.03, -0.04], 1)],
  ['faded', 'باهت', 'Faded', (r, g, b) => { [r, g, b] = satv(r, g, b, 0.78); return [r * 0.84 + 0.09, g * 0.84 + 0.085, b * 0.82 + 0.1]; }],
  ['retro', 'قديم', 'Retro', (r, g, b) => { [r, g, b] = satv(r, g, b, 0.8); return [curve(r, 0.3) * 0.92 + 0.07, g * 0.88 + 0.05, b * 0.68 + 0.12]; }],
  ['sepia', 'بني', 'Sepia', (r, g, b) => { const l = curve(lum(r, g, b), 0.2); return [l * 1.07 + 0.02, l * 0.88 + 0.01, l * 0.66]; }],
  ['bw', 'أبيض وأسود', 'Black & white', (r, g, b) => { const l = lum(r, g, b); return [l, l, l]; }],
  ['noir', 'أسود قوي', 'Noir', (r, g, b) => { const l = curve(curve(clamp(0.4 * r + 0.5 * g + 0.1 * b, 0, 1), 0.9), 0.5) * 0.97; return [l, l, l]; }],
];
const CSETS = [['bright', 'الإضاءة', 'Brightness'], ['con', 'التباين', 'Contrast'], ['sat', 'قوة الألوان', 'Colour strength'], ['warm', 'بارد ← دافي', 'Cold → warm']];
function colorNorm(it) {
  if (!it.color) { delete it.color; return; }
  const c = { ...it.color }, n = {};
  const am = Math.round(clamp(c.amount == null ? 100 : +c.amount || 0, 0, 100));
  if (c.look && am && (c.look === 'file' ? c.file : LOOKS.some((l) => l[0] === c.look))) { n.look = c.look; n.amount = am; if (c.look === 'file') n.file = c.file; }
  for (const [k] of CSETS) { const v = Math.round(clamp(+c[k] || 0, -100, 100)); if (v) n[k] = v; }
  if (Object.keys(n).length) it.color = n; else delete it.color;
}
const colorKey = (c) => JSON.stringify([c.look, c.file, c.amount, c.bright, c.con, c.sat, c.warm, ...(c.spill ? [c.spill] : [])]);
const LUTS = new Map(), LUTF = {}; // tables made, and the owner's files that were read
const b64bytes = (d) => { const bin = atob(d || ''), a = new Uint8Array(bin.length); for (let i = 0; i < bin.length; i++) a[i] = bin.charCodeAt(i); return a; };
async function lutFile(file) {
  if (!LUTF[file]) LUTF[file] = call('stLutLoad', file).then((d) => { const a = b64bytes(d); LUTF[file] = a.length === LUT_N ** 3 * 3 ? a : 'bad'; }).catch(() => { LUTF[file] = 'bad'; });
  if (LUTF[file] instanceof Promise) await LUTF[file];
  return LUTF[file];
}
// the colour table of a setting (null while its file is being read)
function lutFor(c) {
  const key = colorKey(c), had = LUTS.get(key); if (had) return had;
  let fn = null, tab = null;
  if (c.look === 'file') {
    tab = LUTF[c.file];
    if (!(tab instanceof Uint8Array)) { if (tab !== 'bad') { lutFile(c.file).then(() => { requestDraw(); colorThumbsSoon(); }); return null; } tab = null; }
  } else if (c.look) fn = (LOOKS.find((l) => l[0] === c.look) || [])[3];
  const N = LUT_N, out = new Uint8Array(N * N * N * 3), am = (c.amount == null ? 100 : c.amount) / 100;
  const br = (c.bright || 0) / 100, co = (c.con || 0) / 100, sa = (c.sat || 0) / 100, wa = (c.warm || 0) / 100;
  const gam = Math.pow(2, -br * 1.1), one = (v) => { // brightness bends the middle and keeps black and white
    v = Math.pow(v, gam); return co >= 0 ? mixv(v, clamp((v - 0.5) * 1.8 + 0.5, 0, 1), co * 0.6) : mixv(v, 0.5 + (v - 0.5) * 0.45, -co);
  };
  let i = 0;
  for (let z = 0; z < N; z++) for (let y = 0; y < N; y++) for (let x = 0; x < N; x++, i += 3) {
    let R = x / (N - 1), G = y / (N - 1), B = z / (N - 1); if (c.spill === 'g') G = Math.min(G, Math.max(R, B)); else if (c.spill === 'b') B = Math.min(B, Math.max(R, G)); // the background's light on the edges
    let r = one(R), g = one(G), b = one(B);
    if (wa) { r *= 1 + wa * 0.16; g *= 1 + wa * 0.02; b *= 1 - wa * 0.2; }
    if (sa) [r, g, b] = satv(r, g, b, sa > 0 ? 1 + sa : 1 + sa);
    r = clamp(r, 0, 1); g = clamp(g, 0, 1); b = clamp(b, 0, 1);
    let q = null;
    if (fn) q = fn(r, g, b);
    else if (tab) q = lutAt(tab, r, g, b);
    if (q) { r = mixv(r, q[0], am); g = mixv(g, q[1], am); b = mixv(b, q[2], am); }
    out[i] = Math.round(clamp(r, 0, 1) * 255); out[i + 1] = Math.round(clamp(g, 0, 1) * 255); out[i + 2] = Math.round(clamp(b, 0, 1) * 255);
  }
  if (LUTS.size > 60) LUTS.delete(LUTS.keys().next().value);
  LUTS.set(key, out);
  return out;
}
function lutAt(tab, r, g, b) { // between the table's steps
  const N = LUT_N, q = [r, g, b].map((v) => clamp(v, 0, 1) * (N - 1)), i = q.map((v) => Math.min(N - 2, Math.floor(v))), f = q.map((v, k) => v - i[k]), o = [0, 0, 0];
  for (let c = 0; c < 8; c++) {
    const x = c & 1, y = (c >> 1) & 1, z = c >> 2, w = (x ? f[0] : 1 - f[0]) * (y ? f[1] : 1 - f[1]) * (z ? f[2] : 1 - f[2]);
    if (!w) continue;
    const p = ((i[2] + z) * N * N + (i[1] + y) * N + i[0] + x) * 3;
    for (let k = 0; k < 3; k++) o[k] += w * tab[p + k] / 255;
  }
  return o;
}
// a picture with its colours changed, on the graphics card (a small slow copy when that is missing)
const GR = { cv: document.createElement('canvas'), gl: undefined, tex: new Map() };
function gradeInit() {
  GR.gl = null; GR.tex = new Map();
  let gl; try { gl = GR.cv.getContext('webgl2', { alpha: true, premultipliedAlpha: true, antialias: false, depth: false }); } catch (e) { gl = null; }
  if (!gl) return;
  const sh = (type, src) => { const x = gl.createShader(type); gl.shaderSource(x, src); gl.compileShader(x); return x; };
  const pr = gl.createProgram();
  gl.attachShader(pr, sh(gl.VERTEX_SHADER, '#version 300 es\nin vec2 p; out vec2 v; void main() { v = vec2(p.x, 1.0 - p.y); gl_Position = vec4(p * 2.0 - 1.0, 0.0, 1.0); }'));
  gl.attachShader(pr, sh(gl.FRAGMENT_SHADER, `#version 300 es
precision highp float; precision highp sampler3D;
in vec2 v; uniform sampler2D im; uniform sampler3D lut; out vec4 o;
void main() { vec3 c = texture(im, v).rgb; vec4 q = texture(lut, c * (${LUT_N - 1}.0 / ${LUT_N}.0) + 0.5 / ${LUT_N}.0); o = vec4(q.rgb * q.a, q.a); }`));
  gl.linkProgram(pr);
  if (!gl.getProgramParameter(pr, gl.LINK_STATUS)) return;
  gl.useProgram(pr);
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW);
  const loc = gl.getAttribLocation(pr, 'p'); gl.enableVertexAttribArray(loc); gl.vertexAttribPointer(loc, 2, gl.FLOAT, false, 0, 0);
  gl.uniform1i(gl.getUniformLocation(pr, 'im'), 0); gl.uniform1i(gl.getUniformLocation(pr, 'lut'), 1);
  gl.pixelStorei(gl.UNPACK_ALIGNMENT, 1);
  GR.im = gl.createTexture(); gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, GR.im);
  for (const k of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(gl.TEXTURE_2D, k, gl.CLAMP_TO_EDGE);
  for (const k of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_2D, k, gl.LINEAR);
  GR.gl = gl;
}
GR.cv.addEventListener('webglcontextlost', (e) => { e.preventDefault(); GR.gl = null; });
GR.cv.addEventListener('webglcontextrestored', () => { GR.gl = undefined; requestDraw(); });
function gradeImg(im, w0, h0, color, max = 1600, key = null) {
  let lut = lutFor(color); if (!lut) return null; if (key) lut = keyLut(lut, key); const al = !!key;
  if (GR.gl === undefined) gradeInit();
  const gl = GR.gl, lim = gl ? max : Math.min(max, 480), k = Math.min(1, lim / w0), w = Math.max(2, Math.round(w0 * k)), h = Math.max(2, Math.round(h0 * k));
  if (!gl) {
    const c = GR.slow = GR.slow || document.createElement('canvas'), x = trFit(c, w, h);
    x.drawImage(im, 0, 0, w, h);
    const d = x.getImageData(0, 0, w, h), a = d.data, N = LUT_N;
    for (let i = 0; i < a.length; i += 4) { const p = (Math.round(a[i + 2] / 255 * (N - 1)) * N * N + Math.round(a[i + 1] / 255 * (N - 1)) * N + Math.round(a[i] / 255 * (N - 1))) * 3; const p4 = al ? p / 3 * 4 : p; a[i] = lut[p4]; a[i + 1] = lut[p4 + 1]; a[i + 2] = lut[p4 + 2]; if (al) a[i + 3] = lut[p4 + 3]; }
    x.putImageData(d, 0, 0);
    return c;
  }
  try {
    if (GR.cv.width !== w || GR.cv.height !== h) { GR.cv.width = w; GR.cv.height = h; }
    gl.viewport(0, 0, w, h);
    gl.activeTexture(gl.TEXTURE1);
    let t = GR.tex.get(lut);
    if (!t) {
      if (GR.tex.size > 40) { const [k0, t0] = GR.tex.entries().next().value; gl.deleteTexture(t0); GR.tex.delete(k0); }
      t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_3D, t);
      for (const q of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T, gl.TEXTURE_WRAP_R]) gl.texParameteri(gl.TEXTURE_3D, q, gl.CLAMP_TO_EDGE);
      for (const q of [gl.TEXTURE_MIN_FILTER, gl.TEXTURE_MAG_FILTER]) gl.texParameteri(gl.TEXTURE_3D, q, gl.LINEAR);
      gl.texImage3D(gl.TEXTURE_3D, 0, al ? gl.RGBA8 : gl.RGB8, LUT_N, LUT_N, LUT_N, 0, al ? gl.RGBA : gl.RGB, gl.UNSIGNED_BYTE, lut);
      GR.tex.set(lut, t);
    } else gl.bindTexture(gl.TEXTURE_3D, t);
    gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, GR.im);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, im);
    gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    return GR.cv;
  } catch (e) { return null; }
}
// what the colours panel works on: the selected piece or video on top, else the piece at the playhead
function colorTarget() {
  const it = selItem();
  if (it && S.sel.kind === 'seg') return it;
  if (it && S.sel.kind === 'ov' && it.kind === 'video') return it;
  const L = locate(S.t); return L.gap ? null : S.P.segments[L.i];
}
function renderColorRail(body) {
  const g = colorTarget();
  if (!g) { body.innerHTML = `<div class="foot">${T('المؤشر على فراغ. حطه على فيديو أو اختار قطعة.', 'The playhead is on a gap. Put it on a video, or select a piece.')}</div>`; return; }
  const c = g.color || {}, i = S.P.segments.indexOf(g), top = i < 0;
  if (!S.lutList) { S.lutList = []; call('stLutList').then((l) => { S.lutList = l || []; if (S.lutList.length && S.rail === 'color') renderRail(); }).catch(() => {}); }
  const card = (id, name, on, file) => `<button class="trans-card look${on ? ' on' : ''}" data-look="${id}"${file ? ` data-file="${esc(file)}"` : ''} aria-pressed="${on}"><canvas width="160" height="90"></canvas><span dir="auto">${esc(name)}</span></button>`;
  body.innerHTML = `<h4>${top ? T('ألوان الفيديو اللي فوق', 'Colours of the video on top') : T('ألوان القطعة', 'Colours of piece') + ` <span translate="no">${i + 1}</span>`}</h4>
    <div class="trans-grid looks">${card('', T('بدون', 'None'), !c.look)}${LOOKS.map(([id, ar, en]) => card(id, T(ar, en), c.look === id)).join('')}${S.lutList.map((l) => card('file', l.name, c.look === 'file' && c.file === l.file, l.file)).join('')}</div>
    ${c.look ? fld(T('قوة الشكل', 'Strength of the look'), c.amount + '%', `<input type="range" data-cs="amount" data-unit="%" min="1" max="100" step="1" value="${c.amount}">`) : ''}
    <div class="hr"></div>
    ${CSETS.map(([k, ar, en]) => fld(T(ar, en), c[k] || 0, `<input type="range" data-cs="${k}" min="-100" max="100" step="1" value="${c[k] || 0}">`)).join('')}
    <div class="row wrap" style="margin:8px 0">${top || S.P.segments.length < 2 ? '' : `<button class="btn small" data-cact="all">${T('نفس الألوان لكل القطع', 'Same colours on every piece')}</button>`}<button class="btn small ghost" data-cact="reset"${g.color ? '' : ' disabled'}>${T('رجّع الألوان الأصلية', 'Original colours')}</button></div>
    <div class="hr"></div>
    <button class="btn small" data-cact="file"><svg><use href="#i-plus"/></svg>${T('أضف ملف ألوان من جهازك', 'Add a colour file from your PC')}</button>
    <div class="foot" style="margin-top:6px">${T('ملفات الألوان الجاهزة (LUT) اللي آخرها cube. تلقى منها مجاني بالنت، وتنحفظ هني لكل مشاريعك.', 'Ready-made LUT files ending in .cube. They stay here for all your projects.')}</div>`;
  body.querySelectorAll('[data-look]').forEach((b) => { b.onclick = () => {
    commit(() => { const n = { ...(g.color || {}) }; delete n.file; if (b.dataset.look) { if (!n.look) n.amount = 100; n.look = b.dataset.look; if (b.dataset.file) n.file = b.dataset.file; } else delete n.look; g.color = n; });
    const again = [...$('railBody').querySelectorAll('[data-look]')].find((x) => x.dataset.look === b.dataset.look && x.dataset.file === b.dataset.file); if (again) again.focus({ preventScroll: true });
  }; });
  body.querySelectorAll('[data-cs]').forEach((r) => {
    r.oninput = () => {
      if (!S.lookBefore) S.lookBefore = JSON.stringify(S.P);
      g.color = { ...(g.color || {}), [r.dataset.cs]: +r.value };
      const l = r.closest('.fld').querySelector('label b'); if (l) l.textContent = r.value + (r.dataset.unit || '');
      requestDraw();
    };
    r.onchange = () => { if (!S.lookBefore) r.oninput(); lookDone(); };
  });
  body.querySelectorAll('[data-cact]').forEach((b) => { b.onclick = () => {
    const a = b.dataset.cact;
    if (a === 'reset') commit(() => { delete g.color; });
    else if (a === 'all') { commit(() => { for (const x of S.P.segments) if (g.color) x.color = { ...g.color }; else delete x.color; }); toast(T('صارت نفس الألوان على كل القطع ✓', 'The same colours are on every piece ✓')); }
    else call('stLutPick').then((r) => {
      if (!r) return;
      if (!r.ok) { toast(T('ما قدرنا نقرأ هالملف. لازم يكون ملف ألوان آخره cube.', "Couldn't read this file. It has to be a .cube colour file."), 'err'); return; }
      LUTF[r.file] = b64bytes(r.data);
      if (!S.lutList.some((l) => l.file === r.file)) S.lutList.push({ file: r.file, name: r.name });
      commit(() => { g.color = { ...(g.color || {}), look: 'file', file: r.file, amount: 100 }; });
    }).catch(() => {});
  }; });
  colorThumbs();
}
let thumbWait = 0;
function colorThumbsSoon() { clearTimeout(thumbWait); thumbWait = setTimeout(colorThumbs, 160); }
// each look shown on the picture at the playhead
function colorThumbs() {
  if (S.rail !== 'color' || !S.P) return;
  const g = colorTarget(); if (!g) return;
  const i = S.P.segments.indexOf(g), v = i < 0 ? (pipPlayer(g) || {}).el : V.vids[(locate(S.t).i === i ? i : locate(S.t).i) % 2];
  if (!v || v.readyState < 2 || !v.videoWidth) { colorThumbs.n = (colorThumbs.n || 0) + 1; if (colorThumbs.n < 20) colorThumbsSoon(); return; }
  colorThumbs.n = 0;
  const small = document.createElement('canvas'); small.width = 160; small.height = 90;
  const k = Math.max(160 / v.videoWidth, 90 / v.videoHeight), w = v.videoWidth * k, h = v.videoHeight * k;
  small.getContext('2d').drawImage(v, (160 - w) / 2, (90 - h) / 2, w, h);
  $('railBody').querySelectorAll('[data-look]').forEach((b) => {
    const x = b.querySelector('canvas').getContext('2d'), id = b.dataset.look;
    x.drawImage((id && gradeImg(small, 160, 90, { look: id, file: b.dataset.file, amount: 100 })) || small, 0, 0, 160, 90);
  });
}
const tab64 = (t) => { let bin = ''; for (let i = 0; i < t.length; i += 8192) bin += String.fromCharCode(...t.subarray(i, i + 8192)); return btoa(bin); };
async function lutsForExport(media) {
  media.luts = {}; media.lut_of = {};
  const names = {};
  for (const it of [...S.P.segments, ...S.P.overlays]) {
    const ky = !it.kind || it.kind === 'video' ? bgKeyOf(it) : null, col = ky ? keyColor(it) : it.color; if (!col) continue;
    if (ky) { const k = 'm' + JSON.stringify(ky); if (!names[k]) { names[k] = 'c' + Object.keys(names).length; media.luts[names[k]] = tab64(matteFor(ky)); } media.lut_of[it.id + ':m'] = names[k]; }
    if (col.look === 'file' && await lutFile(col.file) === 'bad') throw new Error(T('ملف الألوان مو موجود', 'the colour file is missing'));
    const key = colorKey(col);
    if (!names[key]) {
      const n = names[key] = 'c' + Object.keys(names).length, t = lutFor(col); media.luts[n] = tab64(t);
    }
    media.lut_of[it.id] = names[key];
  }
}

/* ------------------------------------------------------------ a video over the video */
function pipSize(o, W) {
  const m = mediaOf(o.src) || {}, e = (v) => Math.max(2, Math.round(v / 2) * 2), w = e(o.w * W);
  return { w, h: (o.style || {}).shape === 'circle' || !m.w ? w : e(w * m.h / m.w) };
}
function pipPath(x, w, h, shape) {
  x.beginPath();
  if (shape === 'circle') x.arc(w / 2, h / 2, Math.min(w, h) / 2, 0, Math.PI * 2);
  else if (shape === 'rect') x.rect(0, 0, w, h);
  else roundRect(x, 0, 0, w, h, Math.min(w, h) * 0.09);
}
function pipBorder(x, w, h, st) {
  if (!st.bw) return;
  pipPath(x, w, h, st.shape); x.save(); x.clip();
  pipPath(x, w, h, st.shape); x.lineWidth = st.bw * w * 2; x.strokeStyle = st.bc || '#ffffff'; x.stroke(); x.restore();
}
function pipPlayer(o) {
  lightFor(o.src);
  const url = mediaURL(o.src); if (!url) return null;
  V.pips = V.pips || {};
  let p = V.pips[o.id];
  if (p && p.url === url) return p;
  if (p) { p.el.pause(); p.el.remove(); }
  const el = makeVideo(url); el.dataset.file = o.src; el.muted = false;
  p = V.pips[o.id] = { el, url, gain: null };
  const ac = audioCtx();
  if (ac) { try { const src = ac.createMediaElementSource(el); p.gain = ac.createGain(); src.connect(p.gain).connect(ac.destination); } catch (e) { p.gain = null; } }
  return p;
}
function syncPips(playing) {
  const t = S.t, live = new Set();
  for (const o of S.P.overlays) {
    if (o.kind !== 'video') continue;
    live.add(o.id);
    const on = t >= o.start && t < o.end, sel = S.sel && S.sel.kind === 'ov' && S.sel.id === o.id;
    if (!on && !sel && !(t < o.start && t > o.start - 1.5) && !(V.pips && V.pips[o.id])) continue;
    const p = pipPlayer(o); if (!p) continue;
    const sp = o.speed || 1, v = p.el, want = (o.from || 0) + clamp(t - o.start, 0, Math.max(0, o.end - o.start - 0.02)) * sp;
    setGain(p, S.solo.size || (o.vt && (S.P.vtracks[o.vt - 1] || {}).mute) || vtOff(o) ? 0 : (o.vol || 0) / 100 * edgeK(t, 'sound') * ovFadeK(o, t));
    v.playbackRate = sp;
    if (playing && on) { goTo(v, want, 0.3); if (v.paused) v.play().catch(() => {}); }
    else { if (!v.paused) v.pause(); goTo(v, want, 0.02); }
  }
  for (const id in V.pips || {}) if (!live.has(id)) { V.pips[id].el.pause(); V.pips[id].el.remove(); delete V.pips[id]; }
}
function pipPaint(o, cv) {
  const z = pipSize(o, S.view.w * (S.view.dpr || 1)), x = trFit(cv, z.w, z.h), st = o.style || {}, p = pipPlayer(o), v = p && p.el;
  if (v && v.readyState < 2 && cv._ok === z.w + 'x' + z.h) return; // still on its way: keep the last picture
  cv._ok = v && v.readyState >= 2 ? z.w + 'x' + z.h : '';
  x.clearRect(0, 0, z.w, z.h);
  x.save(); pipPath(x, z.w, z.h, st.shape); x.clip();
  if (v && v.readyState >= 2 && v.videoWidth) {
    const raw = S12.pick === o.id, ky = raw ? null : bgKeyOf(o), im = (!raw && (o.color || ky) && gradeImg(v, v.videoWidth, v.videoHeight, keyColor(o), 960, ky)) || v, iw = im.videoWidth || im.width, ih = im.videoHeight || im.height;
    const k = Math.max(z.w / iw, z.h / ih), sw = z.w / k, sh = z.h / k;
    x.drawImage(im, (iw - sw) / 2, (ih - sh) / 2, sw, sh, 0, 0, z.w, z.h);
  } else { x.fillStyle = '#1c1430'; x.fillRect(0, 0, z.w, z.h); }
  x.restore();
  pipBorder(x, z.w, z.h, st);
}
function pipForExport(o, W, media, tasks, job) {
  const z = pipSize(o, W), st = o.style || {}, e = {};
  const mk = () => { const c = document.createElement('canvas'); c.width = z.w; c.height = z.h; return c; };
  if (st.shape !== 'rect') { const c = mk(), x = c.getContext('2d'); x.fillStyle = '#000'; x.fillRect(0, 0, z.w, z.h); x.fillStyle = '#fff'; pipPath(x, z.w, z.h, st.shape); x.fill(); e.mask = o.id + '_mask.png'; tasks.push(() => upload(job, e.mask, c)); }
  if (st.bw) { const c = mk(); pipBorder(c.getContext('2d'), z.w, z.h, st); e.frame = o.id + '_frame.png'; tasks.push(() => upload(job, e.frame, c)); }
  media.pips = media.pips || {}; media.pips[o.id] = e;
}
function addPip(m, t) {
  const od = outDur(), a = clamp(t, 0, Math.max(0, od - 0.5)), fs = frameSize(), tall = (m.h || 9) / (m.w || 16);
  // top corner, about a third of the width; a tall video no higher than half the frame
  const w = Math.round(Math.min(0.34, 0.5 * fs.h / (fs.w * tall)) * 1000) / 1000, hf = w * fs.w * tall / fs.h;
  const o = { id: uid('o'), kind: 'video', src: m.file, start: a, end: Math.min(od, a + (m.len || 3)), from: 0, x: clamp(0.97 - w / 2, 0, 1), y: clamp(0.04 + hf / 2, 0, 1), w, rot: 0, in: 'fade', out: 'fade', vol: m.audio ? 100 : 0, style: { shape: 'round', bw: 0.008, bc: '#ffffff' } };
  commit(() => S.P.overlays.push(o)); select('ov', o.id); syncMedia(S.playing); requestDraw();
  if (m.codec && !canPlay(m.codec)) askMediaProxy(m.file);
  toast(T('انحط الفيديو فوق الفيديو ✓ حركه وكبره من المعاينة، وغيّر شكله من اللوحة.', 'The video is on top ✓ Move and resize it in the preview, and change its shape in the panel.'));
}
function pipFields(o) {
  const st = o.style || {}, sh = st.shape || 'round', m = mediaOf(o.src) || {}, len = Math.min(10, o.end - o.start).toFixed(1);
  return `<div class="row wrap" style="margin:-4px 0 10px"><button class="btn small ghost" id="pipFull">${T('كبّره على الشاشة كاملة', 'Make it fill the screen')}</button><button class="btn small ghost" id="pipDown">${T('نزّله للتراك الأساسي', 'Move to the main track')}</button></div>
  ${fld(T('السرعة', 'Speed'), (o.speed || 1) + '×', `<div class="seg wrap" id="pipSpeed">${SPEEDS.map((v) => `<button data-v="${v}" class="${(o.speed || 1) === v ? 'on' : ''}">${v}×</button>`).join('')}</div>`)}
  <div class="grid2">${fld(T('يظهر بالتدريج', 'Fade in'), (o.fade_in || 0).toFixed(1) + 's', `<input type="range" id="pipFi" data-unit="s" min="0" max="${len}" step="0.1" value="${o.fade_in || 0}">`)}${fld(T('يختفي بالتدريج', 'Fade out'), (o.fade_out || 0).toFixed(1) + 's', `<input type="range" id="pipFo" data-unit="s" min="0" max="${len}" step="0.1" value="${o.fade_out || 0}">`)}</div>
  ${bgKeyOf(o) ? '' : fld(T('الشكل', 'Shape'), null, `<div class="seg wrap" id="pipShape">${[['rect', 'مستطيل', 'Rectangle'], ['round', 'زوايا ناعمة', 'Rounded'], ['circle', 'دائرة', 'Circle']].map(([k, ar, en]) => `<button data-v="${k}" class="${sh === k ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`)}
  ${bgKeyOf(o) ? '' : `<div class="grid2">${fld(T('سماكة الإطار', 'Border'), null, `<input type="range" id="pipBw" data-show="1000" min="0" max="0.05" step="0.001" value="${st.bw || 0}">`)}${fld(T('لون الإطار', 'Border colour'), null, `<input type="color" id="pipBc" value="${toHex(st.bc || '#ffffff')}">`)}</div>`}
  ${S.rail === 'green' ? '' : keyFields(o)}
  ${m.audio ? fld(T('صوته', 'Its sound'), (o.vol || 0) + '%', `<input type="range" id="pipVol" data-unit="%" min="0" max="200" step="1" value="${o.vol || 0}">`) : ''}
  <button class="btn small${o.color ? ' on' : ''}" id="pipColor" style="margin-bottom:10px"><svg><use href="#i-color"/></svg>${T('الألوان', 'Colours')}</button>`;
}
function bindPip(box, o, liveU, done) {
  const q = (id) => box.querySelector('#' + id), st = () => (o.style = o.style || {});
  if (q('pipShape')) q('pipShape').onclick = (e) => { const b = e.target.closest('button'); if (b) commit(() => { st().shape = b.dataset.v; }); };
  if (q('pipBw')) { q('pipBw').oninput = liveU(() => { st().bw = +q('pipBw').value; }); q('pipBw').onchange = done; }
  if (q('pipBc')) q('pipBc').onchange = () => commit(() => { st().bc = q('pipBc').value; if (!st().bw) st().bw = 0.008; });
  if (q('pipVol')) { q('pipVol').oninput = liveU(() => { o.vol = +q('pipVol').value; const b = q('pipVol').closest('.fld').querySelector('label b'); if (b) b.textContent = o.vol + '%'; }); q('pipVol').onchange = done; }
  bindKeyBg(box, o, liveU, done); q('pipColor').onclick = () => setRail('color');
  q('pipFull').onclick = () => commit(() => { o.w = fullW(o); o.x = 0.5; o.y = 0.5; o.rot = 0; delete o.keys; st().shape = 'rect'; st().bw = 0; });
  q('pipDown').onclick = () => ovDown(o);
  q('pipSpeed').onclick = (e) => { const b = e.target.closest('button'); if (b) commit(() => { const v = +b.dataset.v, src = (o.end - o.start) * (o.speed || 1); o.speed = v; o.end = o.start + src / v; if (o.vt) for (const x of S.P.overlays) if (x !== o && x.vt === o.vt && x.start > o.start) o.end = Math.min(o.end, x.start); }); };
  for (const [id, k] of [['pipFi', 'fade_in'], ['pipFo', 'fade_out']]) { q(id).oninput = liveU(() => { o[k] = +q(id).value; const b = q(id).closest('.fld').querySelector('label b'); if (b) b.textContent = o[k].toFixed(1) + 's'; }); q(id).onchange = done; }
}

/* ------------------------------------------------------------ video tracks above the main one (o.vt: 1 is the lowest) */
const vtName = (k) => T('فيديو ', 'Video ') + (k + 1);
const vtOff = (o) => !!(o.vt && (S.P.vtracks[o.vt - 1] || {}).hide);
function ovFadeK(o, t) {
  let k = 1;
  if (o.fade_in > 0) k = Math.min(k, (t - o.start) / o.fade_in);
  if (o.fade_out > 0) k = Math.min(k, (o.end - t) / o.fade_out);
  return clamp(k, 0, 1);
}
function vidNorm(P) {
  P.vtracks = (P.vtracks || []).slice(0, 4);
  P.overlays = P.overlays.filter((o) => {
    if (o.kind !== 'video') { delete o.vt; return true; }
    const m = mediaOf(o.src); if (!m) return false;
    const len = m.len || 0;
    o.speed = clamp(+o.speed || 1, 0.25, 4); o.start = Math.max(0, o.start);
    o.from = Math.round(clamp(+o.from || 0, 0, Math.max(0, len - 0.1)) * 1000) / 1000;
    o.end = Math.min(o.end, o.start + (len - o.from) / o.speed);
    o.w = clamp(o.w, 0.02, 1.5); o.vol = Math.round(clamp(+o.vol || 0, 0, 200));
    const d = Math.max(0, o.end - o.start), fo = Math.round(clamp(+o.fade_out || 0, 0, d) * 100) / 100, fi = Math.round(clamp(+o.fade_in || 0, 0, d - fo) * 100) / 100;
    if (fo) o.fade_out = fo; else delete o.fade_out; if (fi) o.fade_in = fi; else delete o.fade_in;
    o.vt = Math.min(+o.vt || 0, P.vtracks.length); if (!o.vt) delete o.vt;
    colorNorm(o);
    return d >= 0.1;
  });
  const rank = (o) => (o.vt ? o.vt : isCover(o) ? 8 : 9); // the drawing order: the lowest track first, texts last
  P.overlays = P.overlays.map((o, i) => [o, i]).sort((a, b) => rank(a[0]) - rank(b[0]) || a[1] - b[1]).map((x) => x[0]);
}
// the free place on a track nearest to time a (pieces on one track do not overlap)
function vtFit(vt, id, a, len) {
  const on = S.P.overlays.filter((o) => o.vt === vt && o.id !== id), free = (x) => x >= -1e-6 && !on.some((o) => x < o.end - 1e-4 && x + len > o.start + 1e-4);
  if (free(a)) return a;
  let best = Math.max(0, ...on.map((o) => o.end));
  for (const o of on) for (const x of [o.end, o.start - len]) if (free(x) && Math.abs(x - a) < Math.abs(best - a)) best = x;
  return best;
}
function rowGlow(sel) {
  document.querySelectorAll('.tl-row.drop-on').forEach((x) => x.classList.remove('drop-on'));
  const r = sel && document.querySelector('.tl-row' + sel); if (r) r.classList.add('drop-on');
}
function addVTrack() {
  closeMenus();
  if (S.P.vtracks.length >= 4) { toast(T('وصلت لأكثر عدد: 4 تراكات فوق الأساسي.', 'That is the most: 4 tracks above the main one.')); return 0; }
  commit(() => { S.P.vtracks.push({}); }, T('أضفت تراك فيديو', 'Added a video track'));
  $('tlScroll').scrollTop = 0;
  toast(T(`انضاف «${vtName(S.P.vtracks.length)}» ✓ اسحب له فيديو. اللي فوق يغطي اللي تحته.`, `“${vtName(S.P.vtracks.length)}” added ✓ Drag a video onto it. A higher track covers the ones below.`));
  return S.P.vtracks.length;
}
function delVTrack(k) {
  const had = S.P.overlays.some((o) => o.vt === k);
  commit(() => {
    S.P.overlays = S.P.overlays.filter((o) => o.vt !== k);
    for (const o of S.P.overlays) if (o.vt > k) o.vt--;
    S.P.vtracks.splice(k - 1, 1);
  }, T('حذفت تراك فيديو', 'Deleted a video track'));
  S.sel = null; renderAll();
  toast(had ? T('انحذف التراك مع فيديوهاته (Ctrl+Z يرجّعه).', 'Track deleted with its videos (Ctrl+Z brings it back).') : T('انحذف التراك.', 'Track deleted.'));
}
// the width that makes a video fill the frame whole, without cutting it
function fullW(o, fs = frameSize()) { const m = mediaOf(o.src) || {}; return m.w ? Math.min(1, (fs.h / fs.w) * (m.w / m.h)) : 1; }
function addVid(m, t, vt) {
  const o = { id: uid('o'), kind: 'video', src: m.file, vt, from: 0, speed: 1, x: 0.5, y: 0.5, w: 1, rot: 0, in: 'none', out: 'none', vol: m.audio ? 100 : 0, style: { shape: 'rect', bw: 0 } };
  o.w = fullW(o); o.start = vtFit(vt, o.id, Math.max(0, t), m.len); o.end = o.start + m.len;
  commit(() => S.P.overlays.push(o)); select('ov', o.id); syncMedia(S.playing); requestDraw();
  if (m.codec && !canPlay(m.codec)) askMediaProxy(m.file);
}
// a piece of the main track goes up to a video track, looking the same
function segUp(s, vt, at) {
  if (!s) return false;
  if (S.P.segments.length < 2) { toast(T('لازم تبقى قطعة وحدة على الأقل بالتراك الأساسي. قص الفيديو أول.', 'At least one piece has to stay on the main track. Split the video first.')); return false; }
  const segs = S.P.segments, i = segs.indexOf(s), st = starts();
  if (!s.src) mediaFrom({ file: S.clip.file, url: S.clip.src, len: S.clip.duration, w: S.clip.w, h: S.clip.h, fps: S.clip.fps, codec: S.clip.codec, audio: Math.max(0, ...S.P.tracks.map((t) => t.stream + 1)) }, S.clip.title);
  const src = s.src || mediaOf(S.clip.file).file, L = s.look || {}, m = mediaOf(src), clip = { w: S.clip.w, h: S.clip.h };
  const o = { id: uid('o'), kind: 'video', src, vt, from: s.in, speed: s.speed || 1, rot: L.rot || 0, in: 'none', out: 'none', style: { shape: 'rect', bw: 0 } };
  let w = fullW(o, clip); if (L.fit === 'fill') w = Math.max(1, (clip.h / clip.w) * (m.w / m.h));
  Object.assign(o, { w: w * (hasKeys(s) ? 1 : L.scale || 1), x: 0.5 + (L.x || 0), y: 0.5 + (L.y || 0), vol: m.audio && S.P.tracks.some((t, k) => !t.mute && !(s.mute || []).includes(k)) ? 100 : 0 });
  if (s.key) o.style.key = { ...s.key }; if (s.color) o.color = { ...s.color }; if (s.fade_in) o.fade_in = s.fade_in; if (s.fade_out) o.fade_out = s.fade_out;
  if (hasKeys(s)) { o.keys = s.keys.map((k) => ({ at: Math.max(0, (k.at - s.in) / o.speed), x: 0.5 + k.x, y: 0.5 + k.y, scale: k.scale, rot: k.rot })); if (s.key_lin) o.key_lin = true; }
  const len = segDur(s); o.start = vtFit(vt, o.id, Math.max(0, at), len); o.end = o.start + len;
  const nx = segs[i + 1];
  if (nx) { delete nx.trans; if (S.ripple) nx.gap = (nx.gap || 0) + (s.gap || 0); else nx.gap = Math.max(0, st[i + 1] - (i > 0 ? st[i - 1] + segDur(segs[i - 1]) : 0)); }
  for (const a of linkedTo(s.id)) { delete a.link; delete a.link_at; }
  segs.splice(i, 1); S.P.overlays.push(o); S.sel = { kind: 'ov', id: o.id };
  return true;
}
function moveUp(s) {
  if (S.P.segments.length < 2) { segUp(s); return; }
  const before = JSON.stringify(S.P), at = starts()[S.P.segments.indexOf(s)];
  if (!S.P.vtracks.length) S.P.vtracks.push({});
  if (segUp(s, S.P.vtracks.length, at)) finishDrag(before, true);
}
// and back down to the main track, at the same time
function ovDown(o, inDrag) {
  const before = JSON.stringify(S.P), m = mediaOf(o.src); if (!m) return;
  const main = !!S.clip.file && o.src.toLowerCase() === S.clip.file.toLowerCase(), sp = o.speed || 1, clip = { w: S.clip.w, h: S.clip.h }, fw = fullW(o, clip), len = o.end - o.start;
  const s = { id: uid('s'), in: o.from || 0, out: (o.from || 0) + len * sp, speed: sp };
  if (!main) s.src = o.src;
  s.look = { scale: o.w / fw, x: o.x - 0.5, y: o.y - 0.5, rot: o.rot || 0 };
  if (hasKeys(o)) { s.keys = o.keys.map((k) => ({ at: s.in + k.at * sp, x: k.x - 0.5, y: k.y - 0.5, scale: (k.scale || 1) * o.w / fw, rot: k.rot })); if (o.key_lin) s.key_lin = true; }
  if (o.style && o.style.key) s.key = { ...o.style.key }; if (o.color) s.color = { ...o.color }; if (o.fade_in) s.fade_in = o.fade_in; if (o.fade_out) s.fade_out = o.fade_out;
  if (!o.vol) s.mute = S.P.tracks.map((t, k) => k);
  const st = starts(), segs = S.P.segments, others = segs.map((x, k) => ({ s: x, a: st[k], d: segDur(x), prev: k > 0 ? segs[k - 1].id : '' }));
  let t = o.start; const on = others.find((x) => t > x.a + 0.01 && t < x.a + x.d - 0.01);
  if (on) t = t - on.a < on.d / 2 ? on.a : on.a + on.d;
  S.P.overlays = S.P.overlays.filter((x) => x.id !== o.id);
  S.P.segments = arrangePieces(others, s, len, t); S.sel = { kind: 'seg', id: s.id };
  if (!inDrag) finishDrag(before, true);
}

/* ------------------------------------------------------------ sounds linked to a video piece */
const linkedTo = (id) => S.P.audio.filter((a) => a.link === id);
function selLinked() { const it = selItem(); return !it ? [] : S.sel.kind === 'seg' ? linkedTo(it.id) : S.sel.kind === 'au' && it.link ? [it] : []; }
// remember which moment of its piece a linked sound starts on
function linkAnchor(a) {
  const i = a.link ? S.P.segments.findIndex((s) => s.id === a.link) : -1; if (i < 0) return;
  const s = S.P.segments[i]; a.link_at = Math.round((s.in + (a.start - starts()[i]) * s.speed) * 1e4) / 1e4;
}
// linked sounds go where their piece went
function linkSync(crop) {
  const st = starts();
  for (const a of S.P.audio) {
    if (!a.link) { delete a.link; delete a.link_at; continue; }
    const i = S.P.segments.findIndex((s) => s.id === a.link);
    if (i < 0) { if (crop) { delete a.link; delete a.link_at; } continue; }
    const s = S.P.segments[i]; if (a.link_at == null) linkAnchor(a);
    const x = st[i] + (a.link_at - s.in) / s.speed;
    if (x < -0.001 && crop) { a.in = (a.in || 0) - x; a.len += x; a.start = 0; linkAnchor(a); } else a.start = Math.max(0, Math.round(x * 1e4) / 1e4);
  }
}
// piece o became these pieces (none: it was deleted): its linked sounds are cut the same way
function linkSplit(o, parts) {
  const out = [];
  for (const a of S.P.audio) {
    if (a.link !== o.id) { out.push(a); continue; }
    if (!parts.length) continue;
    const v = o.speed || 1, r0 = a.link_at, r1 = r0 + a.len * v;
    if (r0 < o.in - 0.03 || r1 > o.out + 0.03) { // it reaches past the piece: kept whole, on the part it starts on
      out.push({ ...a, link: (parts.find((p) => r0 < p.out) || parts[parts.length - 1]).id }); continue;
    }
    let first = true;
    for (const p of parts) {
      const lo = Math.max(r0, p.in), hi = Math.min(r1, p.out); if (hi - lo < 0.05 * v) continue;
      const n = { ...a, id: first ? a.id : uid('a'), link: p.id, link_at: lo, in: (a.in || 0) + (lo - r0) / v, len: (hi - lo) / v };
      if (lo > r0 + 0.01) n.fade_in = 0; if (hi < r1 - 0.01) n.fade_out = 0;
      out.push(n); first = false;
    }
  }
  S.P.audio = out;
}
function linkTrim(before) { // after a drag: pieces that got shorter take their sounds with them
  for (const o of before.segments || []) {
    const s = S.P.segments.find((x) => x.id === o.id);
    if (s && (s.in > o.in + 1e-4 || s.out < o.out - 1e-4) && linkedTo(s.id).length) linkSplit(o, [s]);
  }
}
function linkSound(a) {
  const st = starts(); let best = null, most = 0.01;
  S.P.segments.forEach((s, i) => { const n = Math.min(a.start + a.len, st[i] + segDur(s)) - Math.max(a.start, st[i]); if (n > most) { most = n; best = s; } });
  if (!best) { toast(T('ما فيه فيديو فوق هالصوت.', 'There is no video above this sound.')); return; }
  commit(() => { a.link = best.id; linkAnchor(a); });
  toast(T('انربط الصوت بالفيديو ✓ صاروا يتحركون مع بعض.', 'Sound linked to the video ✓ They move together now.'));
}
function linkUnder(s) {
  const i = S.P.segments.indexOf(s), a0 = starts()[i], a1 = a0 + segDur(s);
  const list = S.P.audio.filter((a) => !a.link && Math.min(a.start + a.len, a1) - Math.max(a.start, a0) > a.len * 0.5);
  if (!list.length) { toast(linkedTo(s.id).length ? T('الأصوات اللي تحتها مربوطة من قبل ✓', 'The sounds under it are already linked ✓') : T('ما فيه أصوات تحت هالقطعة تنربط.', 'There are no sounds under this piece to link.')); return; }
  commit(() => { for (const a of list) { a.link = s.id; linkAnchor(a); } }, T('ربطت صوت بالفيديو', 'Linked a sound to the video'));
  toast(T('انربط الصوت بالفيديو ✓ صاروا يتحركون مع بعض.', 'Sound linked to the video ✓ They move together now.'));
}
function linkSel() { const it = selItem(); if (!it) return; if (S.sel.kind === 'au') linkSound(it); else if (S.sel.kind === 'seg') linkUnder(it); }
function unlink(list) {
  if (!list.length) return;
  commit(() => { for (const a of list) { delete a.link; delete a.link_at; } }, T('فكيت ربط صوت', 'Unlinked a sound'));
  toast(T('انفك الربط ✓ كل واحد يتحرك بروحه.', 'Unlinked ✓ Each one moves on its own.'));
}

/* ------------------------------------------------------------ freeze a frame, play backwards */
const pieceName = (s) => (s.src ? (mediaOf(s.src) || {}).name : S.clip.title) || T('فيديو', 'Video');
function mediaFrom(r, name) {
  S.urls[r.file] = r.url; S.P.media = S.P.media || [];
  if (!mediaOf(r.file)) S.P.media.push({ id: uid('m'), kind: 'video', file: r.file, name, len: r.len, w: r.w, h: r.h, fps: r.fps, audio: r.audio || 0, codec: r.codec || '' });
}
async function freezeHere() {
  const L = locate(S.t), s0 = S.P.segments[L.i];
  if (!s0 || L.gap) { toast(T('حط المؤشر على فيديو عشان تجمّد اللقطة.', 'Put the playhead on a video to freeze its frame.')); return; }
  const nx = S.P.segments[L.i + 1];
  if (nx && nx.trans && S.t >= starts()[L.i + 1]) { toast(T('ما تقدر تجمّد وسط انتقال.', "You can't freeze inside a transition.")); return; }
  if (S.freezing) return; S.freezing = true;
  if (S.playing) pause();
  toast(T('نجمّد اللقطة...', 'Freezing the frame...'));
  const at = L.src, r = await call('stFreeze', s0.src || '', at).catch(() => null); S.freezing = false;
  const s = S.P.segments.find((x) => x.id === s0.id);
  if (!r || !r.ok) { toast(T('ما قدرنا نجمّد اللقطة.', "Couldn't freeze the frame."), 'err'); return; }
  if (!s || at < s.in - 0.01 || at > s.out + 0.01) return;
  const len = Math.min(2, r.len || 2), f = { id: uid('s'), src: r.file, in: 0, out: len, speed: 1 };
  if (s.color) f.color = { ...s.color }; if (s.key) f.key = { ...s.key };
  const k = pieceLook(s), L2 = { ...(k || {}) }; // it sits exactly like the moving picture did
  if (!s.src && !s.look && !hasKeys(s)) { const z = zoomWin(at), q = S.clip.w / (z.x1 - z.x0); if (q > 1.001) Object.assign(L2, { scale: q, x: (0.5 - (z.x0 + z.x1) / 2 / S.clip.w) * q, y: (0.5 - (z.y0 + z.y1) / 2 / S.clip.h) * q }); }
  if (Object.keys(L2).length) f.look = L2;
  commit(() => {
    mediaFrom(r, T('لقطة مجمدة · ', 'Freeze · ') + pieceName(s));
    const segs = S.P.segments, i = segs.indexOf(s), t0 = starts()[i] + (at - s.in) / s.speed;
    if (S.ripple) { // what comes after it moves on by its length
      for (const o of S.P.overlays) if (o.start >= t0 - 0.01) { o.start += len; o.end += len; }
      for (const a of S.P.audio) if (!a.link && a.start >= t0 - 0.01) a.start += len;
      for (const c of S.P.captions.lines || []) if (c.from >= t0 - 0.01) { c.from += len; c.to += len; }
      S.P.markers = (S.P.markers || []).map((m) => (m > t0 ? m + len : m));
    }
    if (at - s.in < 0.1) { if (s.gap) f.gap = s.gap; delete s.gap; delete s.trans; segs.splice(i, 0, f); }
    else { if (s.out - at >= 0.1) splitSeg(s, at); else if (segs[i + 1]) delete segs[i + 1].trans; segs.splice(i + 1, 0, f); }
  }, T('جمدت لقطة', 'Froze a frame'));
  select('seg', f.id); seek(starts()[S.P.segments.findIndex((x) => x.id === f.id)] + 0.02);
  toast(T('انجمدت اللقطة ثانيتين ✓ اسحب طرفها عشان تطولها أو تقصرها (لحد 30 ثانية).', 'Frame frozen for 2 seconds ✓ Drag its edge to make it longer or shorter (up to 30 seconds).'));
}
const keysFlip = (s, end) => { if (hasKeys(s)) s.keys = s.keys.map((k) => ({ ...k, at: Math.max(0, end - k.at) })).sort((a, b) => a.at - b.at); };
function reverseSeg(g) {
  if (!g) { toast(T('اختار قطعة فيديو أول.', 'Select a video piece first.')); return; }
  if (g.rev) { // turned back: no work needed, the original is still there
    commit(() => {
      const r = g.rev, a = r.out - g.out, b = r.out - g.in, mine = linkedTo(g.id);
      keysFlip(g, r.out); g.in = a; g.out = b; if (r.src) g.src = r.src; else delete g.src; delete g.rev;
      mine.forEach(linkAnchor);
    }, T('رجعت القطعة للأمام', 'Played a piece forwards again'));
    seek(S.t); return;
  }
  if (S.revJob) { toast(T('فيه قطعة قاعدة تنعكس، انتظرها تخلص.', 'A piece is being reversed; wait for it.')); return; }
  S.revJob = { id: uid('r'), seg: g.id, src: g.src || '', in: g.in, out: g.out };
  stageMsg(T('نعكس القطعة...', 'Reversing the piece...'));
  call('stReverse', S.revJob.id, S.revJob.src, g.in, g.out).catch(() => onReverse({ id: S.revJob && S.revJob.id, error: true }));
}
function onReverse(d) {
  const j = S.revJob; if (!j || j.id !== d.id) return;
  if (d.pct != null) { stageMsg(T('نعكس القطعة... ', 'Reversing the piece... ') + Math.round(d.pct * 100) + '%'); return; }
  S.revJob = null; stageMsg('');
  if (d.error || !d.media) { toast(T('ما قدرنا نعكس القطعة.', "Couldn't reverse the piece."), 'err'); return; }
  const g = S.P.segments.find((x) => x.id === j.seg);
  if (!g || (g.src || '') !== j.src || g.in !== j.in || g.out !== j.out) { toast(T('تغيّرت القطعة وهي تنعكس. اعكسها مرة ثانية.', 'The piece changed while it was being reversed. Reverse it again.')); return; }
  commit(() => {
    const mine = linkedTo(g.id);
    mediaFrom(d.media, T('بالعكس · ', 'Backwards · ') + pieceName(g));
    keysFlip(g, j.out); g.rev = { in: j.in, out: j.out }; if (j.src) g.rev.src = j.src;
    g.src = d.media.file; g.in = 0; g.out = Math.min(d.media.len, j.out - j.in);
    mine.forEach(linkAnchor);
  }, T('عكست قطعة', 'Reversed a piece'));
  seek(S.t);
  toast(T('صارت القطعة تشتغل بالعكس مع صوتها ✓', 'The piece plays backwards with its sound ✓'));
}

/* ------------------------------------------------------------ the channel's intro and outro (drawn by bumpers.js) */
const baseName = (f) => (f || '').split(/[\\/]/).pop();
const bumpKindOf = (f) => (/^(intro|outro)-j[0-9a-f]+\.mp4$/i.exec(baseName(f)) || [])[1] || '';
function brand() {
  if (S.brand) return S.brand;
  let b = {}; try { b = JSON.parse(S.brandRaw || '{}') || {}; } catch (e) { b = {}; }
  return (S.brand = { name: '', tag: '', msg: T('شكراً للمشاهدة', 'Thanks for watching'), logo: '', round: true, c1: '#ff1f3d', c2: '#ffb347', font: EN ? 'Bangers' : 'Lalezar', handles: {}, icons: {}, intro: { id: 'slam', dur: 4, snd: 'tpl' }, outro: { id: 'endscreen', dur: 10, snd: 'tpl' }, made: {}, ...b });
}
const brandKeep = debounce(() => call('stBrand', JSON.stringify(S.brand)).catch(() => {}), 400);
const bumpMade = (f) => brand().made[baseName(f)] || null;
// what the drawings read; the example words show until the owner types his own
async function bumpCfg(b) {
  let logo = null;
  if (b.logo) {
    if (!S.urls[b.logo]) Object.assign(S.urls, await call('stURLs', [b.logo]).catch(() => ({})) || {});
    if (S.urls[b.logo]) { logo = new Image(); logo.crossOrigin = 'anonymous'; logo.src = S.urls[b.logo]; try { await logo.decode(); } catch (e) { logo = null; } }
  }
  await Promise.all([needFont(b.font), needFont('Lalezar'), document.fonts.load('900 40px Tektur').catch(() => {})]);
  return { name: b.name, tag: b.tag, msg: b.msg, logo, round: b.round, c1: b.c1, c2: b.c2, font: b.font, handles: await Promise.all(BUMP_PLACES.map(async ([k]) => ({ k, v: b.handles[k] || '', img: await bumpIcon(b.icons[k]) }))) };
}
// a platform's logo the owner added: its empty edges cut off, whether it has no background, and whether it is dark
const bumpIcons = {};
async function bumpIcon(f) {
  if (!f) return null; if (bumpIcons[f]) return bumpIcons[f];
  if (!S.urls[f]) Object.assign(S.urls, await call('stURLs', [f]).catch(() => ({})) || {});
  if (!S.urls[f]) return null;
  const im = new Image(); im.crossOrigin = 'anonymous'; im.src = S.urls[f]; try { await im.decode(); } catch (e) { return null; }
  const k = Math.min(1, 512 / Math.max(im.naturalWidth, im.naturalHeight)), w = Math.max(1, Math.round(im.naturalWidth * k)), h = Math.max(1, Math.round(im.naturalHeight * k)), c = document.createElement('canvas'); c.width = w; c.height = h;
  const x = c.getContext('2d', { willReadFrequently: true }); x.imageSmoothingQuality = 'high'; x.drawImage(im, 0, 0, w, h);
  const d = x.getImageData(0, 0, w, h).data; let x0 = w, y0 = h, x1 = -1, y1 = -1, clear = 0, lum = 0, n = 0;
  for (let j = 0; j < h; j++) for (let i = 0; i < w; i++) { const q = (j * w + i) * 4, a = d[q + 3]; if (a < 128) clear++; if (a > 16) { x0 = Math.min(x0, i); x1 = Math.max(x1, i); y0 = Math.min(y0, j); y1 = Math.max(y1, j); } if (a > 128) { lum += (d[q] * 0.299 + d[q + 1] * 0.587 + d[q + 2] * 0.114) / 255; n++; } }
  if (x1 < 0) return null;
  const pic = document.createElement('canvas'); pic.width = x1 - x0 + 1; pic.height = y1 - y0 + 1; pic.getContext('2d').drawImage(c, -x0, -y0);
  return (bumpIcons[f] = { key: f, pic, clear: clear / (w * h) > 0.02, dark: clear / (w * h) > 0.02 && lum / Math.max(1, n) < 0.22 });
}
const bumpDemo = (c) => ({ ...c, name: c.name || (c.logo ? '' : T('اسم قناتك', 'Your channel')), handles: c.handles.some((h) => h.v) ? c.handles : c.handles.filter((h) => h.img || ['youtube', 'twitch', 'tiktok'].includes(h.k)).slice(0, 6).map((h) => ({ ...h, v: h.k === 'twitch' ? 'channel' : '@channel' })) });
function bumpSize() {
  if (S.P.vertical.on) return { W: 1080, H: 1920 };
  const k = clamp(S.clip.h, 720, 1440) / S.clip.h;
  return { W: Math.round(S.clip.w * k / 2) * 2, H: Math.round(S.clip.h * k / 2) * 2 };
}
let bumpRun = null;
function renderBumperRail(body) {
  const kind = S.bumpKind = S.bumpKind || 'intro', b = brand(), vert = S.P.vertical.on, fav = new Set(b.favs || []), all = BUMPERS.filter((x) => x.kind === kind), cat = S.bumpCat || 'all';
  const L = [...all.filter((x) => fav.has(x.id)), ...all.filter((x) => !fav.has(x.id))].filter((x) => cat === 'all' || (cat === 'fav' ? fav.has(x.id) : x.cat === cat));
  body.innerHTML = `<h4>${T('وقف بالماوس على القالب تشوفه، واضغط عليه تعدّله وتحطه', 'Point at a template to see it; click to change it and add it')}</h4>${brandLogoCard()}
    <div class="chips">${BUMP_CATS.filter(([k]) => ['all', 'fav'].includes(k) || all.some((x) => x.cat === k)).map(([k, ar, en]) => `<button class="chip${cat === k ? ' on' : ''}" data-bcat="${k}">${T(ar, en)}</button>`).join('')}</div>
    <div class="bumps${vert ? ' v' : ''}">${L.map((x) => `<div class="bumpw"><button class="bump" data-bump="${x.id}"><canvas width="${vert ? 180 : 288}" height="${vert ? 320 : 162}"></canvas><span>${T(x.ar, x.en)}</span></button><button class="fstar${fav.has(x.id) ? ' on' : ''}" data-bfav="${x.id}" aria-pressed="${fav.has(x.id)}" title="${fav.has(x.id) ? T('شيله من المفضلة', 'Remove from favourites') : T('حطه بالمفضلة', 'Add to favourites')}">${fav.has(x.id) ? '★' : '☆'}</button></div>`).join('')}</div>
    ${L.length ? '' : `<div class="foot">${T('اضغط النجمة على القوالب اللي تعجبك وتطلع هني.', 'Press the star on templates you like and they show here.')}</div>`}
    <div class="foot" style="margin-top:10px">${T('اكتب اسم قناتك وشعارك وحساباتك مرة وحدة، وتنحفظ لكل فيديوهاتك.', 'Type your channel name, logo and accounts once; they are kept for all your videos.')}</div>`;
  $('blPick').onclick = async () => { if (await brandLogoPick()) renderRail(); };
  if (b.logo && !S.urls[b.logo]) call('stURLs', [b.logo]).then((u) => { if (u && u[b.logo]) { Object.assign(S.urls, u); const c = $('blPick'); if (c) { c.outerHTML = brandLogoCard(); $('blPick').onclick = async () => { if (await brandLogoPick()) renderRail(); }; } } }).catch(() => {});
  body.querySelectorAll('[data-bcat]').forEach((q) => { q.onclick = () => { S.bumpCat = q.dataset.bcat; renderRail(); }; });
  body.querySelectorAll('[data-bfav]').forEach((q) => { q.onclick = () => { const id = q.dataset.bfav; b.favs = fav.has(id) ? [...fav].filter((x) => x !== id) : [...fav, id]; brandKeep(); const y = body.scrollTop; renderRail(); body.scrollTop = y; }; });
  bumpCfg(b).then((c) => {
    const box = body.querySelector('.bumps'); if (!box) return; const demo = bumpDemo(c), rest = kind === 'intro' ? 2.3 : 3.9, todo = []; let busy = false;
    const run1 = () => { const q = todo.shift(); if (!q) { busy = false; return; } if (q.isConnected && !q.pen) { q.pen = bumperPen(q.querySelector('canvas'), BUMPERS.find((x) => x.id === q.dataset.bump && x.kind === kind), demo, kind === 'intro' ? 4 : 10); q.pen(rest); } requestAnimationFrame(run1); };
    const see = new IntersectionObserver((es) => { for (const e of es) if (e.isIntersecting) { see.unobserve(e.target); todo.push(e.target); } if (todo.length && !busy) { busy = true; run1(); } }, { root: body, rootMargin: '200px' });
    body.querySelectorAll('[data-bump]').forEach((q) => {
      const len = kind === 'intro' ? 4 : 10, cv = q.querySelector('canvas'); see.observe(q);
      q.onmouseenter = q.onfocus = () => { if (!q.pen) return; const run = bumpRun = {}, t0 = performance.now(); const step = () => { if (bumpRun !== run || !cv.isConnected) return; q.pen(((performance.now() - t0) / 1000) % len); requestAnimationFrame(step); }; step(); };
      q.onmouseleave = q.onblur = () => { bumpRun = null; if (q.pen) q.pen(rest); };
      q.onclick = () => { bumpRun = null; bumpOpen(kind, q.dataset.bump); };
    });
  });
}
async function bumpOpen(kind, id, made) {
  if (S.bump) { toast(T('فيه مقدمة أو خاتمة قاعدة تتجهز، انتظرها تخلص.', 'An intro or outro is being made; wait for it.')); return; }
  if (S.playing) pause();
  const b = brand();
  if (made) { kind = made.kind; Object.assign(b, JSON.parse(JSON.stringify({ ...made, kind: undefined }))); id = b[kind].id; }
  const o = b[kind]; o.id = id;
  const intro = kind === 'intro', { W, H } = bumpSize(), pk = Math.min(1, 960 / Math.max(W, H));
  if (!S.sfx) call('stSFX').then((l) => { S.sfx = l || []; S.sfx.forEach((s) => { S.urls[s.file] = s.url; }); }).catch(() => {});
  const inp = (k, ar, en, ph) => fld(T(ar, en), null, `<input type="text" data-bf="${k}" dir="auto" maxlength="60" value="${esc(b[k] || '')}" placeholder="${esc(ph)}">`);
  const fonts = [['ar', T('عربي', 'Arabic')], ['en', T('إنجليزي', 'English')], ['me', T('خطوطي', 'My fonts')]].map(([k, n]) => { const l = FONTS.filter((f) => f[2] === k); return l.length ? `<optgroup label="${n}">${l.map((f) => `<option value="${esc(f[0])}"${b.font === f[0] ? ' selected' : ''}>${esc(f[1])}</option>`).join('')}</optgroup>` : ''; }).join('');
  const snds = () => `<option value="tpl">${T('أصوات القالب', "The template's sounds")}</option><option value="">${T('بدون صوت', 'No sound')}</option>${(S.P.media || []).filter((m) => m.kind === 'audio').map((m) => `<option value="${esc(m.file)}">${esc(m.name)}</option>`).join('')}<option value="+">${T('صوت من جهازك...', 'A sound from your PC...')}</option>`;
  const html = `<div class="bump-ed${S.P.vertical.on ? ' v' : ''}"><div class="bump-view"><canvas id="bpCv" width="${Math.round(W * pk)}" height="${Math.round(H * pk)}"></canvas>
      <div class="row"><button class="btn small" id="bpPlay"><svg><use href="#i-play"/></svg>${T('شوفها بالصوت', 'Play it with sound')}</button><span class="dim" id="bpT" translate="no"></span></div></div>
    <div class="bump-f">
      ${fld(T('شعار قناتك', 'Your channel’s logo'), null, '<div id="bpLogo"></div>')}
      ${fld(T('القالب', 'Template'), null, `<select id="bpId">${BUMP_CATS.slice(2).map(([k, ar, en]) => { const l = BUMPERS.filter((x) => x.kind === kind && x.cat === k); return l.length ? `<optgroup label="${T(ar, en)}">${l.map((x) => `<option value="${x.id}"${x.id === o.id ? ' selected' : ''}>${T(x.ar, x.en)}</option>`).join('')}</optgroup>` : ''; }).join('')}</select>`)}
      ${intro ? '' : inp('msg', 'الكلام الكبير', 'Big words', T('شكراً للمشاهدة', 'Thanks for watching'))}
      ${inp('name', 'اسم القناة', 'Channel name', T('اسم قناتك', 'Your channel'))}
      <div id="bpTagBox">${inp('tag', 'سطر صغير (اختياري)', 'Small line (optional)', T('مثال: أقوى لحظات اللعب', 'e.g. Best gaming moments'))}</div>
      ${fld(T('الألوان', 'Colours'), null, `<div class="bump-cols">${BUMP_COLORS.map(([a, c]) => `<button data-bc="${a},${c}" style="background:linear-gradient(120deg,${a} 50%,${c} 50%)" aria-label="${T('لونين', 'Two colours')} ${a} ${c}"></button>`).join('')}</div><div class="row" style="margin-top:6px"><input type="color" id="bpC1" aria-label="${T('اللون الأول', 'First colour')}" value="${toHex(b.c1)}"><input type="color" id="bpC2" aria-label="${T('اللون الثاني', 'Second colour')}" value="${toHex(b.c2)}"></div>`)}
      ${fld(T('الخط', 'Font'), null, `<select id="bpFont">${fonts}</select>`)}
      ${intro ? '' : fld(T('حساباتك (اللي تتركه فاضي ما يطلع، لحد 6)', 'Your accounts (empty ones are left out, up to 6)'), null, `<div class="bump-note"><b>${T('شعارات المنصات', 'Platform logos')}</b>${T('اضغط المربع اللي جنب اسم المنصة وحط شعارها. لازم الصورة تكون مفرّغة من الخلفية وبصيغة:', 'Press the square beside a platform and add its logo. The picture must have no background and be a')}<span translate="no" dir="ltr">PNG</span></div><div class="foot c-warn" id="bpIconWarn" role="status" style="margin-bottom:8px" hidden></div><div class="bump-acc">${BUMP_PLACES.map(([k, n]) => `<div class="acc"><span data-bi="${k}"></span><span translate="no">${k === 'web' ? T('موقع', 'Website') : n}</span><input type="text" dir="ltr" maxlength="50" data-bh="${k}" aria-label="${n}" value="${esc(b.handles[k] || '')}"></div>`).join('')}</div>`)}
      ${fld(T('المدة', 'Length'), `${o.dur}s`, `<input type="range" id="bpDur" min="${intro ? 3 : 5}" max="${intro ? 8 : 20}" step="0.5" value="${o.dur}">`)}
      ${fld(T('الصوت', 'Sound'), null, `<select id="bpSnd">${snds()}</select>`)}
      <div class="foot" id="bpNote"></div></div></div>`;
  const p = modal(intro ? T('مقدمة للقناة', 'Channel intro') : T('خاتمة للقناة', 'Channel outro'), html, intro ? T('سوّها وحطها بأول الفيديو', 'Make it and put it first') : T('سوّها وحطها بآخر الفيديو', 'Make it and put it last'), { wide: true });
  const tpl = () => BUMPERS.find((x) => x.id === o.id && x.kind === kind) || BUMPERS.find((x) => x.kind === kind);
  if (o.snd && o.snd !== 'tpl' && !(S.P.media || []).some((m) => m.file === o.snd)) o.snd = 'tpl';
  $('bpSnd').value = o.snd;
  let pen = null, t0 = performance.now(), seq = 0, open = true, playing = [];
  const hush = () => { playing.forEach((x) => { clearTimeout(x.t); if (x.a) x.a.pause(); }); playing = []; };
  const note = () => { $('bpNote').textContent = tpl().end ? T('المربعات والدائرة أماكن شاشة النهاية باليوتيوب: لما ترفع الفيديو حط عليها الفيديوهات وزر الاشتراك من استوديو يوتيوب.', "The boxes and the circle are places for YouTube's end screen: when you upload, put videos and the subscribe button on them in YouTube Studio.") : ''; $('bpTagBox').hidden = !intro && !['credits', 'streamend'].includes(tpl().id); };
  const again = async (restart) => { const n = ++seq, c = await bumpCfg(b); if (n !== seq || !open) return; pen = bumperPen($('bpCv'), tpl(), bumpDemo(c), o.dur); if (restart) { hush(); t0 = performance.now(); } $('mOk').disabled = !b.name.trim() && !b.logo; };
  const soft = debounce(() => again(false), 160);
  const logoBox = () => {
    const cur = b.logo && S.urls[b.logo];
    $('bpLogo').innerHTML = `<button class="brand-logo10${b.logo ? '' : ' none'}" id="bpLogoAdd">${cur ? `<img alt="" src="${esc(cur)}" class="${b.round ? 'round' : ''}">` : '<svg><use href="#i-photo"/></svg>'}<span><b>${b.logo ? T('غيّر الشعار', 'Change the logo') : T('حط شعارك هني', 'Add your logo here')}</b><small>${T('صورة PNG بدون خلفية أحسن شي', 'A PNG with no background is best')}</small></span></button><div class="row wrap">${(S.mySt || []).filter((m) => !/\.gif$/i.test(m.file)).slice(0, 12).map((m) => `<button class="bump-logo${b.logo === m.file ? ' on' : ''}" data-bl="${esc(m.file)}" title="${esc(m.name)}"><img alt="${esc(m.name)}" src="${esc(m.url)}"></button>`).join('')}${b.logo ? `<button class="btn small ghost" id="bpLogoNo">${T('بدون شعار', 'No logo')}</button>` : ''}</div>${b.logo ? `<label class="chk"><input type="checkbox" id="bpRound" ${b.round ? 'checked' : ''}> ${T('قصه دائرة', 'Cut it round')}</label>` : `<div class="foot">${T('بدون شعار يطلع أول حرف من اسم قناتك.', 'With no logo, the first letter of your channel name shows.')}</div>`}`;
  };
  const iconBox = async (k) => {
    const el = box.querySelector(`[data-bi="${k}"]`); if (!el) return; const f = b.icons[k], n = (BUMP_PLACES.find((x) => x[0] === k) || [])[1], q = f ? await bumpIcon(f) : null; if (!open) return;
    el.innerHTML = `<button class="acc-i${q ? ' on' : ''}${q && !q.clear ? ' bad' : ''}" data-bia="${k}" title="${q ? T('بدّل الشعار', 'Change the logo') : T('حط شعار المنصة', 'Add the platform’s logo')}" aria-label="${T('شعار', 'Logo')} ${n}">${q ? `<img alt="" src="${esc(S.urls[f])}">` : '<svg><use href="#i-plus"/></svg>'}</button>${q ? `<button class="acc-x" data-bix="${k}" title="${T('شيل الشعار', 'Remove the logo')}" aria-label="${T('شيل الشعار', 'Remove the logo')} ${n}">×</button>` : ''}`;
  };
  const iconWarn = async () => {
    const w = $('bpIconWarn'); if (!w) return; const bad = []; for (const [k, n] of BUMP_PLACES) { const q = b.icons[k] && await bumpIcon(b.icons[k]); if (q && !q.clear) bad.push(k === 'web' ? T('موقع', 'Website') : n); } if (!open) return;
    w.hidden = !bad.length; w.innerHTML = bad.length ? `${T('هالشعار فيه خلفية وبيطلع كأنه مربع. حط نسخة مفرّغة من الخلفية:', 'This logo has a background and will show as a square. Use a version with no background:')} <b translate="no" dir="ltr">${bad.join(' · ')}</b>` : '';
  };
  const box = $('mBody').firstElementChild;
  logoBox(); note(); again(true); if (!intro) { BUMP_PLACES.forEach(([k]) => iconBox(k)); iconWarn(); }
  const loop = () => { if (!open || !$('bpCv')) return; const t = ((performance.now() - t0) / 1000) % o.dur; if (pen) pen(t); $('bpT').textContent = `${t.toFixed(1)} / ${o.dur}s`; requestAnimationFrame(loop); };
  requestAnimationFrame(loop);
  box.oninput = (e) => {
    const el = e.target, d = el.dataset;
    if (d.bf) { b[d.bf] = el.value; soft(); } else if (d.bh) { b.handles[d.bh] = el.value; soft(); } else if (el.id === 'bpC1' || el.id === 'bpC2') { b[el.id === 'bpC1' ? 'c1' : 'c2'] = el.value; soft(); }
    else if (el.id === 'bpDur') { o.dur = +el.value; el.closest('.fld').querySelector('label b').textContent = o.dur + 's'; soft(); }
    brandKeep();
  };
  box.onchange = async (e) => {
    const el = e.target;
    if (el.id === 'bpId') { o.id = el.value; note(); again(true); } else if (el.id === 'bpFont') { b.font = el.value; again(false); } else if (el.id === 'bpRound') { b.round = el.checked; again(false); }
    else if (el.id === 'bpSnd') {
      hush();
      if (el.value === '+') { const got = (await binKeep(await call('stMediaAdd').catch(() => []) || [])).filter((m) => m.kind === 'audio'); if (!open) return; el.innerHTML = snds(); if (got.length) o.snd = got[0].file; el.value = o.snd; } else o.snd = el.value;
    }
    brandKeep();
  };
  box.onclick = async (e) => {
    const q = (s) => e.target.closest(s); let x;
    if ((x = q('[data-bc]'))) { [b.c1, b.c2] = x.dataset.bc.split(','); $('bpC1').value = b.c1; $('bpC2').value = b.c2; again(false); }
    else if ((x = q('[data-bl]'))) { b.logo = x.dataset.bl; logoBox(); again(true); }
    else if ((x = q('[data-bix]'))) { const k = x.dataset.bix; delete b.icons[k]; iconBox(k); iconWarn(); again(false); }
    else if ((x = q('[data-bia]'))) {
      const k = x.dataset.bia, l = await call('stMineAdd', 'icon').catch(() => null); if (!l || !l.length || !open) return;
      S.urls[l[0].file] = l[0].url; delete bumpIcons[l[0].file];
      if (!await bumpIcon(l[0].file)) { toast(T('ما قدرنا نفتح هالصورة، أو إنها فاضية.', "We couldn't open this picture, or it is empty."), 'err'); return; }
      b.icons[k] = l[0].file; iconBox(k); iconWarn(); again(false);
    }
    else if (q('#bpLogoNo')) { b.logo = ''; logoBox(); again(true); }
    else if (q('#bpLogoAdd')) { const l = await call('stMineAdd', 'sticker').catch(() => null); if (l && l.length && open) { S.mySt = [...l, ...(S.mySt || []).filter((m) => !l.some((n) => n.file === m.file))]; b.logo = l[0].file; S.urls[b.logo] = l[0].url; logoBox(); again(true); } }
    else if (q('#bpPlay')) { hush(); t0 = performance.now(); for (const s of bumpSounds(tpl(), o)) { const it = { a: null }; it.t = setTimeout(() => { it.a = new Audio(S.urls[s.file]); it.a.volume = Math.min(1, s.vol); it.a.play().catch(() => {}); }, s.at * 1000); playing.push(it); } playing.push({ t: setTimeout(hush, o.dur * 1000) }); }
    else return;
    brandKeep();
  };
  const ok = await p; open = false; hush();
  if (S.rail === 'bumper') renderRail();
  if (ok) bumpMake(kind, tpl(), JSON.parse(JSON.stringify({ ...b, made: undefined })), W, H);
}
function bumpSounds(t, o) {
  if (!o.snd) return [];
  if (o.snd !== 'tpl') return [{ file: o.snd, at: 0, vol: 0.9 }];
  return t.cues.map(([id, at, vol]) => { const s = (S.sfx || []).find((x) => x.id === id); return s && at < o.dur ? { file: s.file, at, vol } : null; }).filter(Boolean);
}
// every frame is drawn here, sent over, and made into a video
async function bumpMake(kind, t, b, W, H, then) {
  const o = b[kind], fps = S.clip.fps >= 50 ? 60 : 30, n = Math.round(o.dur * fps), say = (p) => stageMsg((kind === 'intro' ? T('نجهّز المقدمة... ', 'Making the intro... ') : T('نجهّز الخاتمة... ', 'Making the outro... ')) + Math.round(p * 100) + '%');
  const job = S.bump = { kind, then, made: { ...b, kind }, vert: S.P.vertical.on, name: (kind === 'intro' ? T('مقدمة · ', 'Intro · ') : T('خاتمة · ', 'Outro · ')) + T(t.ar, t.en) }; say(0);
  try {
    const c = await bumpCfg(b), plan = await call('stExportPlan', 'copy', false); job.id = plan.job;
    const cv = document.createElement('canvas'); cv.width = W; cv.height = H; const pen = bumperPen(cv, t, c, o.dur), out = new Set();
    let bad = null;
    for (let f = 0; f < n; f++) {
      pen(f / fps); const blob = await new Promise((r) => cv.toBlob(r, 'image/jpeg', 0.96));
      const put = fetch(base() + 'up/' + job.id + '/b_' + String(f + 1).padStart(5, '0') + '.jpg', { method: 'PUT', body: blob }).then((r) => { if (!r.ok) throw new Error('upload ' + r.status); }).catch((e) => { bad = e; }).finally(() => out.delete(put));
      out.add(put); if (out.size >= 5) await Promise.race(out); if (bad) throw bad; if (f % 5 === 0) say(f / n * 0.75);
    }
    await Promise.all(out); if (bad) throw bad;
    await call('stBumper', job.id, { kind, fps, frames: n, h: H, sounds: bumpSounds(t, o) });
  } catch (e) { if (job.id) call('stJobEnd', job.id).catch(() => {}); onBumper({ job: job.id, error: true }); }
}
// puts a finished intro or outro at its end of the video, in place of the one there
function bumpPut(m, j) {
  const seg = { id: uid('s'), src: m.file, in: 0, out: m.len, speed: 1 }, intro = j.kind === 'intro'; let was = false;
  mediaFrom(m, j.name);
  const segs = S.P.segments, k = intro ? 0 : segs.length - 1, old = segs.length > 1 && bumpKindOf(segs[k].src) === j.kind ? segs[k] : null; was = !!old;
  if (old) S.P.overlays = S.P.overlays.filter((x) => !(x.kind === 'video' && x.src === old.src)); // its upright copy
  if (intro) { // everything after it moves on
    const from = old ? (old.gap || 0) + segDur(old) - 0.01 : -1, by = m.len - (old ? segDur(old) : 0), tr = old && segs[1] && segs[1].trans ? segs[1].trans : null;
    for (const x of S.P.overlays) if (x.start >= from) { x.start += by; x.end += by; }
    for (const a of S.P.audio) if (!(a.link && segs.some((g) => g.id === a.link)) && a.start >= from) a.start += by;
    for (const c of S.P.captions.lines || []) if (c.from >= from) { c.from += by; c.to += by; }
    S.P.markers = (S.P.markers || []).map((q) => (q >= from ? q + by : q));
    if (old) { if (old.gap) seg.gap = old.gap; segs[0] = seg; if (tr) segs[1].trans = tr; } else segs.unshift(seg);
  } else if (old) { if (old.gap) seg.gap = old.gap; if (old.trans) seg.trans = old.trans; segs[k] = seg; } else segs.push(seg);
  if (j.vert) { const a = starts()[S.P.segments.indexOf(seg)]; S.P.overlays.push({ id: uid('o'), kind: 'video', src: m.file, from: 0, speed: 1, start: a, end: a + m.len, x: 0.5, y: 0.5, w: 1, rot: 0, in: 'none', out: 'none', vol: 0, style: { shape: 'rect', bw: 0 } }); }
  normalize(); return { seg, was };
}
function onBumper(d) {
  const j = S.bump; if (!j || j.id !== d.job) return;
  if (d.pct != null) { stageMsg((j.kind === 'intro' ? T('نجهّز المقدمة... ', 'Making the intro... ') : T('نجهّز الخاتمة... ', 'Making the outro... ')) + Math.round(75 + d.pct * 25) + '%'); return; }
  S.bump = null; stageMsg('');
  if (j.then && (d.error || !d.media)) { j.then(null); return; }
  if (d.error || !d.media) { toast(T('ما قدرنا نجهّزها. جرّب مرة ثانية.', "Couldn't make it. Try again."), 'err'); return; }
  const m = d.media, B = brand(), keys = Object.keys(B.made); if (keys.length >= 20) delete B.made[keys[0]];
  B.made[baseName(m.file)] = j.made; brandKeep();
  if (j.then) { j.then(m, j); return; }
  const intro = j.kind === 'intro'; let r = null;
  commit(() => { r = bumpPut(m, j); }, intro ? T('حطيت مقدمة', 'Added an intro') : T('حطيت خاتمة', 'Added an outro'));
  const { seg, was } = r;
  select('seg', seg.id); seek(starts()[S.P.segments.indexOf(seg)] + 0.01);
  toast(was ? T('تبدلت بالجديدة ✓', 'Replaced with the new one ✓') : intro ? T('انحطت المقدمة بأول الفيديو ✓', 'The intro is at the start of the video ✓') : T('انحطت الخاتمة بآخر الفيديو ✓', 'The outro is at the end of the video ✓'));
}

/* ------------------------------------------------------------ project files: pictures and sounds kept with the project */
const binOf = (id) => (S.P.media || []).find((m) => m.id === id);
function renderBin(body) {
  const all = S.P.media || [];
  const list = all.filter((m) => S.binKind === 'all' || m.kind === S.binKind);
  const chips = [['all', T('الكل', 'All')], ['video', T('فيديو', 'Videos')], ['image', T('صور', 'Pictures')], ['audio', T('أصوات', 'Sounds')]];
  body.innerHTML = `<div class="bin-add"><button class="btn small primary" data-bin-add="1" title="Ctrl+I"><svg><use href="#i-plus"/></svg>${T('أضف ملفات من جهازك', 'Add files from your PC')}</button></div>` +
    (all.length ? `<div class="chips">${chips.map(([id, nm]) => `<button class="chip${S.binKind === id ? ' on' : ''}" data-bin-kind="${id}">${nm}</button>`).join('')}</div>
      <div class="bin-grid">${list.map(binItem).join('')}</div>
      <div class="foot" style="margin-top:10px">${T('اسحب الملف للخط الزمني وافلته بالمكان والتراك اللي تبيه، أو اضغط عليه مرتين عشان ينضاف عند المؤشر.', 'Drag a file to the timeline and drop it at the time and track you want, or double-click it to add it at the playhead.')}</div>`
      : `<div class="bin-drop" data-bin-add="1"><svg><use href="#i-bin"/></svg><b>${T('ما فيه ملفات للحين', 'No files yet')}</b>${T('اضغط هني، أو اسحب صور وأصوات من جهازك وافلتها على الاستوديو.', 'Click here, or drag pictures and sounds from your PC and drop them on the studio.')}</div>`) +
    `<div class="foot bin-empty">${T('الفيديوهات تنضاف من زر «أضف ملفات»، وتنستخدم من مكانها بجهازك بدون ما تنسخ.', 'Videos come in with "Add files" and are used from where they are on your PC, without copying.')}</div>`;
}
function binItem(m) {
  const url = S.urls[m.file] || '';
  const vt = m.kind === 'video' ? (askMediaLook(m), (mlookOf(m.file) || {}).thumb) : '';
  const thumb = m.kind === 'image' ? `<div class="bin-thumb" style="background-image:url('${esc(url)}')"></div>`
    : m.kind === 'video' ? (vt ? `<div class="bin-thumb vd pic" style="background-image:url('${esc(vt)}')"><svg><use href="#i-film"/></svg></div>` : '<div class="bin-thumb vd"><svg><use href="#i-film"/></svg></div>')
    : '<div class="bin-thumb au"><svg><use href="#i-music"/></svg></div>';
  return `<div class="bin-item" draggable="true" tabindex="0" data-media="${m.id}" title="${esc(m.name)}">${thumb}
    <div class="bin-txt"><div class="bin-name">${esc(m.name)}</div><div class="bin-meta">${m.kind === 'image' ? T('صورة', 'Picture') : m.kind === 'video' ? T('فيديو', 'Video') : T('صوت', 'Sound')}${m.len ? ` · <span translate="no">${fmt(m.len, m.len < 10)}</span>` : ''}${m.kind === 'video' && m.w ? ` · <span translate="no">${m.w}×${m.h}</span>` : ''}</div></div>
    <div class="bin-acts">${m.kind === 'video' ? `<button class="ibtn" data-bin-pip="${m.id}" title="${T('حطه فوق الفيديو (فيديو صغير)', 'Put it over the video (small)')}" aria-label="${T('حطه فوق الفيديو', 'Put it over the video')}"><svg><use href="#i-pip"/></svg></button>` : ''}${m.kind === 'audio' ? `<button class="ibtn" data-bin-play="${m.id}" title="${T('اسمع', 'Listen')}" aria-label="${T('اسمع', 'Listen')}"><svg><use href="#i-play"/></svg></button>` : ''}<button class="ibtn" data-bin-put="${m.id}" title="${T('أضف عند المؤشر', 'Add at the playhead')}" aria-label="${T('أضف عند المؤشر', 'Add at the playhead')}"><svg><use href="#i-plus"/></svg></button><button class="ibtn" data-bin-del="${m.id}" title="${T('شيله من ملفات المشروع', 'Remove from the project files')}" aria-label="${T('شيله من ملفات المشروع', 'Remove from the project files')}"><svg><use href="#i-x"/></svg></button></div></div>`;
}
// keep files in the project's list (the same file is kept once); says which items they are
async function binKeep(list) {
  const have = S.P.media || [], out = [], fresh = [];
  for (const r of list || []) {
    if (!r || !r.file) continue;
    S.urls[r.file] = r.url;
    const old = [...have, ...fresh].find((m) => m.file.toLowerCase() === r.file.toLowerCase());
    if (old) { out.push(old); continue; }
    const m = { id: uid('m'), kind: r.kind, file: r.file, name: r.name || r.file.split(/[\\/]/).pop() };
    if (m.kind === 'audio') m.len = Math.round((await audioLen(r.url)) * 100) / 100;
    if (m.kind === 'video') { Object.assign(m, { len: r.len, w: r.w, h: r.h, fps: r.fps, audio: r.audio || 0, codec: r.codec || '' }); if (m.codec && !canPlay(m.codec)) askMediaProxy(m.file); }
    fresh.push(m); out.push(m);
  }
  if (fresh.length) commit(() => { S.P.media = [...(S.P.media || []), ...fresh]; });
  if (S.rail === 'media') renderRail();
  return out;
}
function binAdd() {
  closeMenus();
  call('stMediaAdd').then(async (list) => {
    const got = await binKeep(list || []);
    if (got.length) { setRail('media'); toast(T(`انضافت الملفات لملفات المشروع ✓ (${got.length})`, `Files added to the project files ✓ (${got.length})`)); }
  }).catch(() => {});
}
// put a project file on the timeline: a picture over the video, a sound on a sound track
async function binPut(id, at, track, row, vt) {
  const m = binOf(id); if (!m) return;
  const od = outDur(), t = at != null ? at : S.t;
  if (m.kind === 'video') { if (vt) addVid(m, t, vt); else if (row === 'ov') addPip(m, t); else insertVideo(m, t); return; }
  if (m.kind === 'image') {
    const a = clamp(t, 0, Math.max(0, od - 0.5));
    const o = { id: uid('o'), kind: 'image', src: m.file, start: a, end: Math.min(od, a + 3), x: 0.5, y: 0.5, w: 0.3, rot: 0, in: 'fade', out: 'fade' };
    commit(() => S.P.overlays.push(o)); select('ov', o.id);
  } else await addAudio((m.len || 0) > 20 ? 'music' : 'sfx', m.file, m.name, m.len, { at: t, track });
}
function binInit() {
  const body = $('railBody');
  body.addEventListener('click', (e) => {
    const q = (sel) => e.target.closest(sel);
    let b;
    if (q('[data-bin-add]')) binAdd();
    else if ((b = q('[data-bin-kind]'))) { S.binKind = b.dataset.binKind; renderRail(); }
    else if ((b = q('[data-bin-play]'))) { const m = binOf(b.dataset.binPlay); if (m) previewSound(S.urls[m.file]); }
    else if ((b = q('[data-bin-pip]'))) { const m = binOf(b.dataset.binPip); if (m) addPip(m, S.t); }
    else if ((b = q('[data-bin-put]'))) binPut(b.dataset.binPut);
    else if ((b = q('[data-bin-del]'))) {
      const m = binOf(b.dataset.binDel); if (!m) return;
      if (m.kind === 'video' && [...S.P.segments, ...S.P.overlays].some((x) => x.src && x.src.toLowerCase() === m.file.toLowerCase())) {
        toast(T('هالفيديو مستخدم بالخط الزمني. احذف قطعه من هناك أول.', 'This video is used on the timeline. Delete its pieces there first.')); return;
      }
      commit(() => { S.P.media = S.P.media.filter((x) => x.id !== m.id); });
      renderRail();
      toast(T('انشال من ملفات المشروع. اللي على الخط الزمني يبقى مثل ما هو.', 'Removed from the project files. What is on the timeline stays.'));
    }
  });
  body.addEventListener('dblclick', (e) => { const it = e.target.closest('[data-media]'); if (it && !e.target.closest('button')) binPut(it.dataset.media); });
  body.addEventListener('keydown', (e) => { const it = e.target.closest('[data-media]'); if (it && e.target === it && e.key === 'Enter') binPut(it.dataset.media); });
  body.addEventListener('dragstart', (e) => {
    const it = e.target.closest('[data-media]'); if (!it) return;
    S.binDrag = it.dataset.media;
    e.dataTransfer.setData('text/x-sb-media', it.dataset.media); e.dataTransfer.effectAllowed = 'copy';
    it.classList.add('dragging');
  });
  body.addEventListener('dragend', (e) => { const it = e.target.closest('[data-media]'); if (it) it.classList.remove('dragging'); S.binDrag = null; dropMark(null); });
}

/* dropping files from Explorer, and project files on the timeline */
const hasFiles = (e) => !!e.dataTransfer && [...e.dataTransfer.types].includes('Files');
let dragDepth = 0;
function hideVeil() { dragDepth = 0; $('dropVeil').hidden = true; }
async function dropFiles(files) {
  const got = []; let video = 0, other = 0;
  for (const f of [...(files || [])]) {
    try {
      const res = await fetch(base() + 'media?name=' + encodeURIComponent(f.name), { method: 'PUT', body: f });
      if (!res.ok) { if (/video/.test(await res.text())) video++; else other++; continue; }
      got.push(await res.json());
    } catch { other++; }
  }
  if (video) toast(T('الفيديوهات تنضاف من زر «أضف ملفات» بتبويب «ملفات المشروع»، عشان تنستخدم من مكانها بدون ما تنسخ.', 'Add videos with "Add files" in "Project files": they are used from where they are, without copying.'));
  else if (other) toast(T('بعض الملفات ما انضافت. نقبل الصور (PNG وJPG وGIF وWEBP) والأصوات (MP3 وWAV وM4A وOGG وFLAC).', 'Some files were not added. Pictures (PNG, JPG, GIF, WEBP) and sounds (MP3, WAV, M4A, OGG, FLAC) work.'), 'err');
  return binKeep(got);
}
function dropTarget(e) {
  const row = e.target.closest ? e.target.closest('.tl-row') : null;
  return { t: clamp(tlTime(e), 0, row && row.dataset.vt ? 1e6 : outDur()), track: row && row.dataset.tk != null ? +row.dataset.tk : null, row };
}
function dropMark(d) {
  document.querySelectorAll('.drop-line').forEach((x) => x.remove());
  document.querySelectorAll('.tl-row.drop-on').forEach((x) => x.classList.remove('drop-on'));
  if (!d) return;
  const l = document.createElement('div'); l.className = 'drop-line'; l.style.left = d.t * S.px + 'px';
  $('tlInner').appendChild(l);
  if (d.row && (d.row.dataset.tk != null || d.row.dataset.vt)) d.row.classList.add('drop-on');
}
function dropInit() {
  binInit();
  // a file dropped anywhere becomes a project file (and never opens in place of the studio)
  window.addEventListener('dragenter', (e) => { if (!hasFiles(e) || S.trim) return; dragDepth++; $('dropVeil').hidden = false; });
  window.addEventListener('dragleave', (e) => { if (hasFiles(e) && --dragDepth <= 0) hideVeil(); });
  window.addEventListener('dragover', (e) => { if (hasFiles(e)) { e.preventDefault(); e.dataTransfer.dropEffect = S.trim ? 'none' : 'copy'; } });
  window.addEventListener('drop', async (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault(); hideVeil();
    if (S.trim) return;
    const got = await dropFiles(e.dataTransfer.files);
    if (got.length) { setRail('media'); toast(T(`انضافت الملفات لملفات المشروع ✓ (${got.length})`, `Files added to the project files ✓ (${got.length})`)); }
  });
  // on the timeline: it lands where it was dropped
  const sc = $('tlScroll');
  sc.addEventListener('dragover', (e) => {
    if (!S.binDrag && !hasFiles(e)) return;
    e.preventDefault(); e.dataTransfer.dropEffect = 'copy';
    dropMark(dropTarget(e));
  });
  sc.addEventListener('dragleave', (e) => { if (!sc.contains(e.relatedTarget)) dropMark(null); });
  sc.addEventListener('drop', async (e) => {
    const id = S.binDrag || e.dataTransfer.getData('text/x-sb-media');
    if (!id && !hasFiles(e)) return;
    e.preventDefault(); e.stopPropagation(); hideVeil();
    const d = dropTarget(e); dropMark(null); S.binDrag = null;
    if (id) { binPut(id, d.t, d.track, d.row && d.row.dataset.row, d.row && +d.row.dataset.vt); return; }
    let t = d.t;
    for (const m of await dropFiles(e.dataTransfer.files)) { await binPut(m.id, t, d.track); if (m.kind === 'audio') t += m.len || 0; }
  });
}

/* ------------------------------------------------------------ sound tracks */
// a sound track that was just added lights up for a moment
const flashOn = (k) => !!S.flashTk && S.flashTk.k === k && Date.now() < S.flashTk.until;
// scroll the timeline so a sound track can be seen (the timeline is short, new tracks start below it)
function showTrack(k, flash) {
  if (flash) {
    S.flashTk = { k, until: Date.now() + 1600 };
    renderTimeline();
    setTimeout(() => { if (S.flashTk && Date.now() >= S.flashTk.until) { S.flashTk = null; document.querySelectorAll('.tl-row.flash, .tl-head.flash').forEach((x) => x.classList.remove('flash')); } }, 1700);
  }
  const row = document.querySelector(`.tl-row[data-tk="${k}"]`), sc = $('tlScroll');
  if (!row) return;
  const r = row.getBoundingClientRect(), s = sc.getBoundingClientRect();
  const top = s.top + sc.clientTop + 26, bottom = s.top + sc.clientTop + sc.clientHeight; // under the ruler, above the scroll bar
  if (r.bottom > bottom) sc.scrollTop += r.bottom - bottom + 4;
  else if (r.top < top) sc.scrollTop -= top - r.top + 4;
}
function addTrack() {
  closeMenus();
  const n = S.P.audio_tracks || 1;
  if (n >= 8) { toast(T('وصلت لأكثر عدد من تراكات الصوت (8).', 'That is the most audio tracks (8).')); return; }
  commit(() => { S.P.audio_tracks = n + 1; });
  showTrack(n, true);
  toast(T(`انضاف «تراك صوت ${n + 1}». اسحب له أصوات من «ملفات المشروع».`, `“Audio track ${n + 1}” added. Drag sounds onto it from “Project files”.`));
}
function delTrack(k) {
  const n = S.P.audio_tracks || 1; if (n < 2) return;
  const had = S.P.audio.some((a) => (a.track || 0) === k);
  commit(() => {
    S.P.audio = S.P.audio.filter((a) => (a.track || 0) !== k);
    S.P.audio.forEach((a) => { if ((a.track || 0) > k) a.track--; });
    if (S.P.rows) S.P.rows.splice(k, 1); // its mixer channel goes with it
    S.P.audio_tracks = n - 1;
  });
  toast(had ? T('انحذف التراك مع أصواته (Ctrl+Z يرجّعه).', 'Track deleted with its sounds (Ctrl+Z brings it back).') : T('انحذف التراك.', 'Track deleted.'));
}
function pipPick() {
  closeMenus();
  if (!(S.P.media || []).some((m) => m.kind === 'video')) { binAdd(); return; }
  S.binKind = 'video'; setRail('media');
  toast(T('اسحب الفيديو على صف «نصوص وملصقات»، أو اضغط زر الفيديو الصغير اللي على الكرت.', 'Drag the video onto the "Text & stickers" row, or press the small-video button on its card.'));
}

/* ------------------------------------------------------------ the menu bar and the right-click menu */
const mi = (id, label, key = '', icon = '', more = {}) => ({ id, label, key, icon, ...more });
const MENUS = () => ({
  file: [
    mi('open', T('افتح مشروع...', 'Open a project...'), 'Ctrl+O', 'folder'),
    mi('save', T('احفظ المشروع', 'Save the project'), 'Ctrl+S', 'save'),
    mi('saveas', T('احفظ باسم...', 'Save as...'), 'Ctrl+Shift+S', 'save'),
    mi('versions', T('النسخ القديمة...', 'Old versions...'), '', 'history'),
    '-',
    mi('media', T('أضف ملفات للمشروع...', 'Add files to the project...'), 'Ctrl+I', 'bin'),
    '-',
    mi('export', T('احفظ الفيديو...', 'Save the video...'), 'Ctrl+E', 'export'),
    mi('cover', T('سوّ صورة غلاف...', 'Make a cover picture...'), '', 'photo'),
    '-',
    mi('shareout', T('احفظ إعداداتي بملف لربعي...', 'My settings as a file for friends...'), '', ''),
    mi('sharein', T('افتح إعدادات من صديق...', 'Open settings from a friend...'), '', ''),
    'recent',
  ],
  edit: [
    mi('undo', T('تراجع', 'Undo'), 'Ctrl+Z', 'undo', { off: () => !S.undo.length }),
    mi('redo', T('إعادة', 'Redo'), 'Ctrl+Y', 'redo', { off: () => !S.redo.length }),
    mi('history', T('سجل التعديلات...', 'Edit history...'), 'Ctrl+H', 'history'),
    '-',
    mi('cut', T('قص (انسخ واحذف)', 'Cut'), 'Ctrl+X', '', { off: () => !S.sel || !COPYABLE.includes(S.sel.kind) }),
    mi('copy', T('انسخ', 'Copy'), 'Ctrl+C', '', { off: () => !S.sel || !COPYABLE.includes(S.sel.kind) }),
    mi('paste', T('الصق عند المؤشر', 'Paste at the playhead'), 'Ctrl+V', '', { off: () => !S.copied }),
    mi('dup', T('كرّر', 'Duplicate'), 'Ctrl+D', '', { off: () => !S.sel || !COPYABLE.includes(S.sel.kind) }),
    mi('detach', T('افصل الصوت عن الفيديو', 'Detach the sound'), '', '', { off: () => !S.sel || S.sel.kind !== 'seg' }),
    mi('link', T('اربط الصوت بالفيديو', 'Link the sound to the video'), '', 'link', { off: () => !S.sel || !['seg', 'au'].includes(S.sel.kind) }),
    mi('unlink', T('فك ربط الصوت', 'Unlink the sound'), '', '', { off: () => !selLinked().length }),
    '-',
    mi('reverse', T('شغّل القطعة بالعكس (أو رجّعها)', 'Play the piece backwards (or forwards)'), '', 'reverse', { off: () => !S.sel || S.sel.kind !== 'seg' }),
    mi('freeze', T('جمّد اللقطة عند المؤشر', 'Freeze the frame at the playhead'), '', 'freeze'),
    '-',
    mi('del', T('احذف المحدد', 'Delete the selection'), 'Delete', 'del', { off: () => !S.sel }),
    '-',
    mi('split', T('قص عند المؤشر', 'Split at the playhead'), 'S', 'cut'),
    mi('in', T('بداية المنطقة هني', 'Range starts here'), 'I'),
    mi('out', T('نهاية المنطقة هني', 'Range ends here'), 'O'),
    mi('cutrange', T('قص المنطقة', 'Cut the range'), 'Delete', '', { off: () => S.markIn == null && S.markOut == null }),
    mi('clearrange', T('الغي المنطقة', 'Clear the range'), 'X', '', { off: () => S.markIn == null && S.markOut == null }),
    mi('marker', T('حط علامة (أو شيلها)', 'Add a marker (or remove it)'), 'M'),
    '-',
    mi('magnet', T('المغناطيس', 'Magnet'), 'N', 'magnet', { on: () => S.magnet }),
    mi('ripple', T('حذف بدون فراغ', 'Delete without gaps'), '', 'ripple', { on: () => S.ripple }),
    '-',
    mi('reset', T('ارجع للمقطع الأصلي...', 'Back to the original clip...')),
  ],
  view: [
    mi('zin', T('كبّر الخط الزمني', 'Zoom the timeline in'), '+', 'zoomin'),
    mi('zout', T('صغّر الخط الزمني', 'Zoom the timeline out'), '−', 'zoomout'),
    '-',
    mi('wide', T('فيديو عرضي 16:9', 'Wide video 16:9'), '', '', { on: () => !S.P.vertical.on }),
    mi('tall', T('فيديو طولي 9:16', 'Vertical video 9:16'), '', '', { on: () => !!S.P.vertical.on }),
    '-',
    mi('mixer', T('المكسر', 'Mixer'), '', '', { on: () => !S.mixerOff }),
    '-',
    mi('lockpanels', T('ثبّت عرض اللوحات', 'Lock the panel widths'), '', '', { on: () => !!panels().locked }),
    mi('allsel', T('حدد كل شي بالخط الزمني', 'Select everything on the timeline'), 'Ctrl+A'),
    mi('resetpanels', T('رجّع مقاسات اللوحات والتراكات', 'Reset the panel and track sizes'), '', ''),
    mi('slim', T('صغّر قائمة الأدوات', 'Shrink the tools list'), '', '', { on: () => !!panels().slim }),
    '-',
    mi('theme', T('ألوان الواجهة...', 'Interface colours...'), '', 'color'),
  ],
  insert: [
    mi('media', T('ملفات من جهازك...', 'Files from your PC...'), 'Ctrl+I', 'bin'),
    mi('text', T('نص...', 'Text...'), '', 'text'),
    mi('sticker', T('ملصق...', 'Sticker...'), '', 'sticker'),
    mi('sound', T('موسيقى أو مؤثر...', 'Music or an effect...'), '', 'music'),
    mi('voice', T('سجّل تعليق صوتي...', 'Record a voiceover...'), 'R', 'mic'),
    mi('trans', T('انتقال...', 'Transition...'), '', 'trans'),
    mi('color', T('ألوان...', 'Colours...'), '', 'color'),
    mi('intro', T('مقدمة للقناة...', 'Channel intro...'), '', 'film'),
    mi('outro', T('خاتمة للقناة...', 'Channel outro...'), '', 'film'),
    '-',
    mi('atrack', T('أضف تراك صوت', 'Add an audio track'), 'Ctrl+Q', 'track'),
    mi('vtrack', T('أضف تراك فيديو', 'Add a video track'), 'Ctrl+Shift+Q', 'film'),
    mi('pip', T('فيديو صغير فوق الفيديو...', 'A small video over the video...'), '', 'pip'),
  ],
  tools: [
    mi('silence', T('حذف الفراغات', 'Remove dead time'), '', 'silence'),
    mi('captions', T('ترجمة تلقائية للكلام', 'Automatic captions'), '', 'cc'),
    mi('vertical', T('نسخة طولية 9:16', 'Vertical 9:16'), '', 'phone'),
    mi('beat', T('قص على دقة الموسيقى', 'Cut to the beat'), '', 'music'),
    mi('shorts', T('مقاطع قصيرة تلقائية', 'Automatic short clips'), '', 'phone'),
    mi('zoom', T('تكبير يتبع الماوس', 'Zoom that follows the mouse'), '', 'mouse'),
  ],
  help: [
    mi('keys', T('كل الاختصارات', 'All shortcuts'), 'F1', 'keys'),
    mi('help', T('كيف أستخدم الاستوديو', 'How to use the studio'), '', 'help'),
  ],
});
// open a tool's card in the tools panel
function toolGo(n) { S.toolTab = n; setRail('tools'); $('railBody').scrollTop = 0; }
/* side panel widths: the user drags the borders, can lock them, and they are remembered */
function panels() { if (!S.panels || typeof S.panels !== 'object') S.panels = {}; return S.panels; }
function applyPanels() {
  const p = panels(), root = document.documentElement.style;
  ['rail', 'insp'].forEach((k) => { if (p[k] > 0) root.setProperty('--' + k + '-w', p[k] + 'px'); else root.removeProperty('--' + k + '-w'); });
  if (p.tl > 0) root.setProperty('--tl-h', p.tl + 'px'); else root.removeProperty('--tl-h');
  const app = document.querySelector('.app'); app.classList.toggle('locked', !!p.locked); app.classList.toggle('navw', p.nav > 0); if (p.nav > 0) root.setProperty('--nav-user', p.nav + 'px');
  document.querySelectorAll('.split, .nav-split').forEach((s) => { s.title = p.locked ? T('عرض اللوحات مثبّت. تفكه من قائمة «عرض».', 'Panel widths are locked. Unlock them from the View menu.') : T('اسحب عشان تغيّر العرض. ضغطتين ترجعه للأصلي.', 'Drag to change the width. Double-click to reset it.'); });
}
function savePanels() { const p = panels(); call('stPanels', { rail: Math.round(p.rail || 0), insp: Math.round(p.insp || 0), locked: !!p.locked, slim: !!p.slim, nav: Math.round(p.nav || 0), open: p.open || '', view: p.view || '', tl: Math.round(p.tl || 0), rows: p.rows || {} }).catch(() => {}); }
function lockPanels() {
  const p = panels();
  p.locked = !p.locked;
  applyPanels(); savePanels(); navRender();
  toast(p.locked ? T('ثبّتنا عرض اللوحات ✓', 'Panel widths locked ✓') : T('تقدر تسحب الحدود الحين.', 'You can drag the borders now.'));
}
function resetPanels() { const p = panels(); p.rail = 0; p.insp = 0; p.nav = 0; p.tl = 0; p.rows = {}; if (S.P) renderTimeline(); applyPanels(); savePanels(); afterPanels(); }
function afterPanels() { requestAnimationFrame(() => { window.dispatchEvent(new Event('resize')); }); }
function bindSplit(id, key) {
  const sp = $(id), side = $(key);
  sp.addEventListener('dblclick', () => { if (panels().locked) return; panels()[key] = 0; applyPanels(); savePanels(); afterPanels(); });
  sp.addEventListener('pointerdown', (e) => {
    if (panels().locked || e.button !== 0) return;
    e.preventDefault();
    sp.setPointerCapture(e.pointerId);
    const r = side.getBoundingClientRect(), onRight = r.left > window.innerWidth / 2;
    const other = $(key === 'rail' ? 'insp' : 'rail').getBoundingClientRect().width;
    const maxW = Math.max(240, Math.min(760, window.innerWidth - other - 420)); // the preview keeps at least 420px
    sp.classList.add('drag'); document.body.classList.add('resizing');
    const move = (ev) => {
      const w = Math.round(Math.min(maxW, Math.max(240, onRight ? r.right - ev.clientX : ev.clientX - r.left)));
      panels()[key] = w;
      document.documentElement.style.setProperty('--' + key + '-w', w + 'px');
      if (!sp._raf && typeof layoutStage === 'function') sp._raf = requestAnimationFrame(() => { sp._raf = 0; layoutStage(); });
    };
    const up = () => {
      sp.removeEventListener('pointermove', move); sp.removeEventListener('pointerup', up); sp.removeEventListener('pointercancel', up);
      sp.classList.remove('drag'); document.body.classList.remove('resizing');
      savePanels(); afterPanels();
    };
    sp.addEventListener('pointermove', move); sp.addEventListener('pointerup', up); sp.addEventListener('pointercancel', up);
  });
}
bindSplit('splitRail', 'rail');
bindSplit('splitInsp', 'insp');
bindRows();
navInit(); softInit();
window.addEventListener('themechange', () => { if (S.P) renderTimeline(); });
window.addEventListener('focus', () => { if (window.stThemeGet) call('stThemeGet').then((v) => { if (typeof v === 'string' && v && JSON.stringify(ThemeKit.get()) !== JSON.stringify(JSON.parse(v))) ThemeKit.set(v); }).catch(() => {}); });
function toggleMixer() { S.mixerOff = !S.mixerOff; $('mixer').hidden = S.mixerOff; renderTimeline(); if (!S.mixerOff) mixFit(); }
const ACTS = {
  open: () => projOpen(''), save: () => projSave(false), saveas: () => projSave(true), versions: () => projVersions(),
  media: () => binAdd(), export: () => openExport(), cover: () => openThumb(), shorts: () => setRail('shorts'),
  undo: () => undo(), redo: () => redo(), history: () => toggleHistory(true), cut: () => cutSel(), detach: () => detachAudio(S.sel && S.sel.kind === 'seg' ? selItem() : null), link: () => linkSel(), unlink: () => unlink(selLinked()), reverse: () => reverseSeg(S.sel && S.sel.kind === 'seg' ? selItem() : null), freeze: () => freezeHere(), color: () => setRail('color'), copy: () => { if (copySel()) toast(T('تم النسخ ✓', 'Copied ✓')); }, paste: () => pasteAt(S.t),
  dup: () => duplicateSel(), del: () => deleteSel(), split: () => splitHere(), in: () => markAt('in'), out: () => markAt('out'),
  cutrange: () => cutRange(), clearrange: () => clearRange(), marker: () => toggleMarker(), reset: () => resetProject(), magnet: () => toggleMagnet(), ripple: () => toggleRipple(), voice: () => recOpen(),
  zin: () => tlZoom(1), zout: () => tlZoom(-1), wide: () => setVertical(false), tall: () => setVertical(true), mixer: () => toggleMixer(), allsel: () => selectAll(), lockpanels: () => lockPanels(), resetpanels: () => resetPanels(),
  text: () => setRail('text'), sticker: () => setRail('stickers'), sound: () => setRail('audio'), trans: () => setRail('trans'),
  intro: () => { S.bumpKind = 'intro'; setRail('bumper'); }, outro: () => { S.bumpKind = 'outro'; setRail('bumper'); },
  atrack: () => addTrack(), vtrack: () => addVTrack(), pip: () => pipPick(), segup: () => { const g = selItem(); if (g && S.sel.kind === 'seg') moveUp(g); }, ovdown: () => { const o = selItem(); if (o) ovDown(o); },
  titles: () => openExport(true), silence: () => toolGo(0), captions: () => toolGo(1), vertical: () => toolGo(2), zoom: () => toolGo(3),
  theme: () => openTheme(), slim: () => { panels().slim = !panels().slim; savePanels(); navRender(); afterPanels(); }, beat: () => setRail('beat'),
  shareout: () => shareOut(), sharein: () => shareIn(), keys: () => keysAll(), help: () => studioHelp(),
};
// show a menu; in Arabic its right edge sits at x, in English its left edge
function popMenu(items, x, y, owner, acts = {}) {
  const m = $('popMenu');
  S.menuActs = acts; S.menuOwner = owner;
  const km = S.trim ? {} : keyMap(), kid = { media: 'files' };
  m.innerHTML = items.map((it) => {
    if (it === '-') return '<hr>';
    const own = km[kid[it.id] || it.id]; if (own != null && it.key !== undefined) it = { ...it, key: own ? keyShow(own).replace(/ \+ /g, '+') : '' };
    if (it === 'recent') return `<div class="menu-title">${T('المشاريع الأخيرة', 'Recent projects')}</div><div id="recentList"></div>`;
    const ic = it.on ? (it.on() ? '<svg class="tick"><use href="#i-check"/></svg>' : '<svg aria-hidden="true"></svg>') : it.icon ? `<svg><use href="#i-${it.icon}"/></svg>` : '<svg aria-hidden="true"></svg>';
    if (it.on) { const on = !!it.on(); return `<button role="menuitemcheckbox" aria-checked="${on}" data-act="${it.id}">${ic}<span>${esc(it.label)}</span>${it.key ? `<kbd translate="no">${esc(it.key)}</kbd>` : ''}</button>`; }
    return `<button role="menuitem" data-act="${it.id}"${it.off && it.off() ? ' disabled' : ''}>${ic}<span>${esc(it.label)}</span>${it.soon ? `<em class="soon">${T('بتحديث', 'in update')} <span translate="no">${it.soon}</span></em>` : ''}${it.key ? `<kbd translate="no">${esc(it.key)}</kbd>` : ''}</button>`;
  }).join('');
  m.hidden = false; m.style.left = '0px'; m.style.top = '0px';
  const r = m.getBoundingClientRect(), W = innerWidth, H = innerHeight;
  const left = clamp(EN ? x : x - r.width, 8, Math.max(8, W - 8 - r.width));
  const top = y + r.height > H - 8 ? Math.max(8, H - 8 - r.height) : y;
  m.style.left = left + 'px'; m.style.top = top + 'px';
}
function closeMenus() {
  $('popMenu').hidden = true; S.menuOwner = '';
  document.querySelectorAll('#menubar button.open').forEach((b) => b.classList.remove('open'));
}
function openBarMenu(btn, focus) {
  document.querySelectorAll('#menubar button').forEach((b) => b.classList.toggle('open', b === btn));
  const r = btn.getBoundingClientRect();
  popMenu(MENUS()[btn.dataset.menu], EN ? r.left : r.right, r.bottom + 4, 'bar', ACTS);
  if (btn.dataset.menu === 'file') renderRecent();
  if (focus) { const f = $('popMenu').querySelector('button:not(:disabled)'); if (f) f.focus(); }
}
// the arrows move in an open menu; Esc closes it. Says whether the key was used.
function menuKey(e) {
  const m = $('popMenu');
  if (e.key === 'Escape') { e.preventDefault(); closeMenus(); return true; }
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault();
    const list = [...m.querySelectorAll('button:not(:disabled)')], i = list.indexOf(document.activeElement), step = e.key === 'ArrowDown' ? 1 : -1;
    const n = i < 0 ? list[step > 0 ? 0 : list.length - 1] : list[(i + step + list.length) % list.length];
    if (n) n.focus();
    return true;
  }
  if (S.menuOwner === 'bar' && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) {
    e.preventDefault();
    const bar = [...document.querySelectorAll('#menubar button')], i = bar.findIndex((b) => b.classList.contains('open'));
    const fwd = (e.key === 'ArrowLeft') !== EN; // in Arabic the next menu is to the left
    openBarMenu(bar[(i + (fwd ? 1 : bar.length - 1)) % bar.length], true);
    return true;
  }
  if ((e.key === 'Enter' || e.key === ' ') && m.contains(document.activeElement)) return true; // the focused item does it
  closeMenus();
  return false;
}
function menuInit() {
  const bar = $('menubar');
  bar.addEventListener('click', (e) => { const b = e.target.closest('button'); if (!b) return; if (b.classList.contains('open')) closeMenus(); else openBarMenu(b); });
  bar.addEventListener('pointerover', (e) => { const b = e.target.closest('button'); if (b && S.menuOwner === 'bar' && !b.classList.contains('open')) openBarMenu(b); });
  bar.addEventListener('keydown', (e) => {
    const b = e.target.closest('button');
    if (!b || S.menuOwner) return; // an open menu takes the arrows itself
    if (e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); openBarMenu(b, true); }
  });
  $('popMenu').addEventListener('click', (e) => {
    const r = e.target.closest('[data-recent]');
    if (r) { if (!r.disabled) { closeMenus(); projOpen(r.dataset.recent); } return; }
    const b = e.target.closest('button[data-act]'); if (!b || b.disabled) return;
    const fn = S.menuActs[b.dataset.act];
    closeMenus();
    if (fn) fn();
  });
  document.addEventListener('pointerdown', (e) => { if (!$('popMenu').hidden && !e.target.closest('#popMenu, #menubar')) closeMenus(); });
  window.addEventListener('blur', closeMenus);
  window.addEventListener('resize', closeMenus);
}
// right click on the timeline: add tracks and files, paste, cut or mark right there
function tlMenu(e) {
  const t = clamp(tlTime(e), 0, outDur());
  const at = e.target.closest('[data-tk]'), tk = at ? +at.dataset.tk : null;
  const blk = e.target.closest('.blk');
  const kindOf = blk ? (blk.dataset.ov ? ['ov', blk.dataset.ov] : blk.dataset.au ? ['au', blk.dataset.au] : blk.dataset.seg ? ['seg', blk.dataset.seg] : blk.dataset.cap != null ? ['cap', null, +blk.dataset.cap] : null) : null;
  if (kindOf) select(...kindOf);
  const fromHeads = !!e.target.closest('#tlHeads');
  const items = [
    mi('atrack', T('أضف تراك صوت', 'Add an audio track'), 'Ctrl+Q', 'track'),
    mi('vtrack', T('أضف تراك فيديو', 'Add a video track'), 'Ctrl+Shift+Q', 'film'),
    '-',
    mi('media', T('أضف ملفات للمشروع...', 'Add files to the project...'), 'Ctrl+I', 'bin'),
  ];
  const acts = { ...ACTS };
  if (!fromHeads) {
    items.push(mi('pastehere', T('الصق هني', 'Paste here'), 'Ctrl+V', '', { off: () => !S.copied }));
    acts.pastehere = () => pasteAt(t, null, tk);
    if (kindOf) items.push(mi('cut', T('قص (انسخ واحذف)', 'Cut'), 'Ctrl+X'), mi('copy', T('انسخ', 'Copy'), 'Ctrl+C'), mi('dup', T('كرّر', 'Duplicate'), 'Ctrl+D'), mi('del', T('احذف', 'Delete'), 'Delete', 'del'));
    if (kindOf && kindOf[0] === 'seg') items.push('-', mi('detach', T('افصل الصوت عن الفيديو', 'Detach the sound')), mi('link', T('اربط الأصوات اللي تحتها', 'Link the sounds under it'), '', 'link'), ...(selLinked().length ? [mi('unlink', T('فك الربط', 'Unlink'))] : []),
      '-', mi('reverse', selItem().rev ? T('رجّعه للأمام', 'Play it forwards') : T('شغّله بالعكس', 'Play it backwards'), '', 'reverse'), mi('freezehere', T('جمّد اللقطة هني', 'Freeze the frame here'), '', 'freeze'), mi('color', T('الألوان...', 'Colours...'), '', 'color'), mi('segup', T('ارفعه لتراك فيديو فوق', 'Move up to a video track'), '', 'film'));
    if (kindOf && kindOf[0] === 'ov' && selItem().kind === 'video') items.push('-', mi('ovdown', T('نزّله للتراك الأساسي', 'Move to the main track'), '', 'film'), mi('color', T('الألوان...', 'Colours...'), '', 'color'));
    if (kindOf && kindOf[0] === 'au') items.push('-', selItem().link ? mi('unlink', T('فك الربط', 'Unlink'), '', 'link') : mi('link', T('اربطه بالفيديو اللي فوقه', 'Link it to the video above it'), '', 'link'));
    acts.freezehere = () => { seek(t); freezeHere(); };
    items.push('-', mi('splithere', T('قص هني', 'Split here'), 'S', 'cut'), mi('markhere', T('حط علامة هني', 'Add a marker here'), 'M'));
    acts.splithere = () => { seek(t); splitHere(); };
    acts.markhere = () => { seek(t); toggleMarker(); };
  }
  const vr = e.target.closest('[data-vt]');
  if (vr) { items.push('-', mi('delvt', T(`احذف «${vtName(+vr.dataset.vt)}»`, `Delete “${vtName(+vr.dataset.vt)}”`), '', 'del')); acts.delvt = () => delVTrack(+vr.dataset.vt); }
  if (tk != null && (S.P.audio_tracks || 1) > 1) {
    items.push('-', mi('deltrack', T(`احذف «تراك صوت ${tk + 1}»`, `Delete “Audio track ${tk + 1}”`), '', 'del'));
    acts.deltrack = () => delTrack(tk);
  }
  popMenu(items, e.clientX, e.clientY, 'ctx', acts);
}
function studioHelp() {
  modal(T('كيف أستخدم الاستوديو', 'How to use the studio'), `<ol class="help-list">
    <li>${T('<b>القائمة فوق</b> (ملف، تعديل، عرض، إدراج، أدوات، مساعدة) فيها كل الأوامر، وجنب كل أمر اختصاره.', '<b>The menu at the top</b> (File, Edit, View, Insert, Tools, Help) has every command, with its shortcut next to it.')}</li>
    <li>${T('<b>شريط الأدوات</b> تحتها يغيّر اللوحة الجانبية: ملفات المشروع، نصوص، ملصقات، أصوات، انتقالات، ألوان، أدوات.', '<b>The tools bar</b> under it changes the side panel: project files, text, stickers, sounds, transitions, colours, tools.')}</li>
    <li>${T('<b>ملفات المشروع</b>: أضف صورك وأصواتك (Ctrl+I أو اسحبها من جهازك)، بعدين اسحبها للخط الزمني.', '<b>Project files</b>: add your pictures and sounds (Ctrl+I or drag them from your PC), then drag them to the timeline.')}</li>
    <li>${T('<b>الزر اليمين على الخط الزمني</b> يضيف تراك صوت (Ctrl+Q)، ويلصق ويقص ويحط علامة بنفس المكان.', '<b>Right-click on the timeline</b> to add an audio track (Ctrl+Q), and to paste, split or add a marker right there.')}</li>
    <li>${T('<b>المكسر</b> تحت على الجنب: اسحب الشريط أو اكتب الرقم اللي فوقه عشان تغيّر الصوت.', '<b>The mixer</b> at the bottom side: drag a fader or type the number above it to change the volume.')}</li>
    <li>${T('<b>شورتس</b>: البرنامج يسمع المقطع ويطلع أحمى اللحظات، وتحفظها كلها مقاطع قصيرة مرة وحدة.', '<b>Shorts</b>: the program listens to the clip, finds the best moments, and saves them all as short clips at once.')}</li>
    <li>${T('<b>القص على الدقة</b>: اختار الموسيقى بالخط الزمني واضغط «طلّع دقات الموسيقى».', '<b>Cutting to the beat</b>: select the music on the timeline and press “Find the beat”.')}</li>
    <li>${T('<b>مقدمة وخاتمة</b>: قوالب جاهزة باسم قناتك وشعارك وألوانك وحساباتك. اختار قالب وعدّله، وينحط بأول الفيديو أو آخره.', '<b>Intro & outro</b>: ready templates with your channel name, logo, colours and accounts. Pick one, change it, and it goes at the start or the end.')}</li>
    <li>${T('<b>فلاتر الصوت</b>: زر «فلاتر» تحت كل قناة بالمكسر. فيها قوالب جاهزة مثل «صوت مايك واضح»، وزر «اسمع قبل وبعد».', '<b>Sound filters</b>: the “FX” button under each mixer channel. Ready-made sets like “Clear mic”, and a “Hear before and after” button.')}</li>
  </ol>`, T('تمام', 'OK'), { noCancel: true, wide: true });
}

/* ------------------------------------------------------------ keys and start */
// the key pressed, whatever the keyboard's language: with the Arabic keyboard
// the S key gives "س", so shortcuts go by the key itself (e.code)
function keyOf(e) {
  const c = e.code || '';
  if (/^Key[A-Z]$/.test(c)) return c.slice(3).toLowerCase();
  if (/^Digit[0-9]$/.test(c)) return c.slice(5);
  return { BracketLeft: '[', BracketRight: ']', Equal: '=', Minus: '-', NumpadAdd: '+', NumpadSubtract: '-' }[c] || (e.key || '').toLowerCase();
}
document.addEventListener('keydown', (e) => {
  if (S.rec) { if (e.key === ' ' || e.key === 'Escape' || e.key === 'Enter') { e.preventDefault(); recStop(true); } return; }
  if (S.empty) { if (e.ctrlKey && ['o', 'i'].includes(keyOf(e))) { e.preventDefault(); if (keyOf(e) === 'o') projOpen(''); else emptyStart(); } return; }
  const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement.tagName) && document.activeElement.type !== 'range';
  if (!$('popMenu').hidden && menuKey(e)) return;
  if (e.key === 'Escape') { if (S12.pick) { pickEnd(); return; } if (S.histOpen) { toggleHistory(false); return; } if ($('modal').classList.contains('on') && !S.exp.running) closeModal(false); else if (!typing) select(null); return; }
  if (typing || $('modal').classList.contains('on')) return;
  const k = keyOf(e);
  if (!S.trim) {
    if (e.key === 'F1') { e.preventDefault(); keysAll(); return; }
    if (e.ctrlKey && !e.shiftKey && !e.altKey) { // the same in every set
      if (k === 'a') { e.preventDefault(); selectAll(); return; }
      if (k === 'c') { e.preventDefault(); if (multiOn()) multiOnly(); else if (copySel()) toast(T('تم النسخ ✓', 'Copied ✓')); return; }
      if (k === 'x') { e.preventDefault(); cutSel(); return; }
      if (k === 'v') { e.preventDefault(); pasteAt(S.t); return; }
    }
    if (!e.ctrlKey && (e.key === 'Delete' || e.key === 'Backspace')) { if (hasRange()) cutRange(); else deleteSel(); return; }
    if (keyRun(e)) return;
    if (e.ctrlKey && e.shiftKey && k === 'z') { e.preventDefault(); redo(); return; }
    if (e.key === 'Alt' || (e.ctrlKey && /^[a-z]$/.test(k) && k !== 'a')) e.preventDefault(); // the browser's own shortcuts stay off
    return;
  }
  // quick trim
  if (e.ctrlKey) { if (/^[a-z]$/.test(k)) e.preventDefault(); return; }
  if (e.key === ' ') { e.preventDefault(); togglePlay(); }
  else if (e.key === 'ArrowLeft') { e.preventDefault(); if (e.shiftKey) seek(S.t - 1); else stepFrame(-1); }
  else if (e.key === 'ArrowRight') { e.preventDefault(); if (e.shiftKey) seek(S.t + 1); else stepFrame(1); }
  else if (k === 'k') { if (S.playing) pause(); }
  else if (k === 'j') seek(S.t - 5);
  else if (k === 'l') seek(S.t + 5);
  else if (e.key === 'Home') seek(0);
  else if (e.key === 'End') seek(outDur());
  else if (k === 'i') trimSet('in');
  else if (k === 'o') trimSet('out');
});
window.addEventListener('contextmenu', (e) => {
  if (e.target.closest('textarea, input')) return;
  e.preventDefault();
  if (!S.trim && e.target.closest('#tlScroll, #tlHeads')) tlMenu(e);
});
$('stage').addEventListener('pointerdown', (e) => {
  if (e.target.id !== 'view' && e.target.id !== 'stage') return;
  const g = S.sel && S.sel.kind === 'seg' ? S.P.segments.find((x) => x.id === S.sel.id) : null;
  if (!g || e.target.id !== 'view' || S.P.vertical.on) { select(null); return; }
  // the selected piece: drag its picture to move it (a click without moving still lets go)
  const r = $('view').getBoundingClientRect(), x0 = e.clientX, y0 = e.clientY, L0 = { ...pieceLook(g) };
  let moved = false;
  const mv = (ev) => {
    const dx = ev.clientX - x0, dy = ev.clientY - y0;
    if (!moved && Math.hypot(dx, dy) < 4) return;
    moved = true;
    lookEdit(g, (L) => { L.x = clamp((L0.x || 0) + dx / r.width, -1.5, 1.5); L.y = clamp((L0.y || 0) + dy / r.height, -1.5, 1.5); });
  };
  const up = () => { window.removeEventListener('pointermove', mv); window.removeEventListener('pointerup', up); if (moved) lookDone(); else select(null); };
  window.addEventListener('pointermove', mv); window.addEventListener('pointerup', up);
});

function renderAll() {
  if (S.batch) return;
  if (S.trim) { renderTrim(); requestDraw(); return; }
  renderTimeline(); renderInspector(); renderMixer();
  if (S.rail === 'tools' || S.rail === 'trans' || S.rail === 'color' || S.rail === 'hide' || S.rail === 'green' || (S.rail === 'shorts' && !S.sel)) renderRail();
  capShown = null;
  renderOverlaysAt(S.t); requestDraw();
}
function canPlay(codec) {
  const v = document.createElement('video');
  const types = { hevc: ['video/mp4; codecs="hvc1.1.6.L150.90"', 'video/mp4; codecs="hev1.1.6.L150.90"'], av1: ['video/mp4; codecs="av01.0.08M.08"'], h264: ['video/mp4; codecs="avc1.640033"'] }[codec] || [];
  return !types.length || types.some((t) => v.canPlayType(t) !== '');
}
// tell the program the page is still alive, and about script errors (they go to a small log)
function watchInit() {
  const beat = () => { if (window.stBeat) stBeat(document.visibilityState, innerWidth, innerHeight, window.devicePixelRatio || 1).catch(() => {}); };
  beat(); setInterval(beat, 1500);
  const log = (m) => { try { if (window.stLog) stLog(String(m)).catch(() => {}); } catch {} };
  window.addEventListener('error', (e) => log(`${e.message} @${(e.filename || '').split('/').pop()}:${e.lineno}:${e.colno}`));
  window.addEventListener('unhandledrejection', (e) => log('promise: ' + ((e.reason && (e.reason.stack || e.reason.message)) || e.reason)));
}
async function init() {
  watchInit();
  let d;
  try { d = await call('stInit'); } catch (e) { document.body.innerHTML = '<p style="padding:30px">' + esc(String(e)) + '</p>'; return; }
  const lb = $('langBtn'); if (lb) { lb.querySelector('span').textContent = EN ? 'عربي' : 'English'; lb.title = T('لغة الاستوديو بس (البرنامج يظل على لغته)', 'The studio’s language only (the program keeps its own)'); }
  togUI();
  S.init = d; S.clip = d.clip; S.P = d.project; S.urls = d.urls || {}; S.cursor = !!d.cursor; S.whisper = d.whisper || {}; S.capOpt = d.capOpt || {}; S.panels = d.panels || {}; navRender(); S.brandRaw = d.brand || ''; S9.fmRaw = d.formats || ''; S11.raw = d.styles || ''; S12.raw = d.titles || ''; applyPanels();
  const P = S.P;
  P.overlays = P.overlays || []; P.audio = P.audio || []; P.tracks = P.tracks || []; P.segments = P.segments || [];
  P.captions = P.captions || { on: false, lines: [] }; P.captions.lines = P.captions.lines || [];
  P.zoom = P.zoom || { level: 1.8, regions: [] }; P.zoom.regions = P.zoom.regions || [];
  P.vertical = P.vertical || { on: false, layout: 'blur' };
  projDefaults();
  S.projPath = d.projectPath || '';
  $('clipName').textContent = S.clip.title;
  S.empty = !!d.empty; S.fresh = !!d.fresh;
  if (S.empty) { emptyInit(); return; }
  if (S.fresh && !S.projPath && !(d.view || {}).t) setTimeout(() => toast(T('انحطت فيديوهاتك بالخط الزمني ✓ ابدأ قص وعدّل.', 'Your videos are on the timeline ✓ Start cutting.')), 900);
  if (canPlay(S.clip.codec)) setVideoSource(S.clip.src);
  else { S.mustLight = true; stageMsg(T('نجهّز نسخة معاينة خفيفة على كرت الشاشة...', 'Making a light preview copy on the graphics card...')); lightAsk(); }
  viewBtn();
  if (!S.trim) setTimeout(lightWanted, 1500); // the window first
  if (d.smart && !d.trim) S.rail = 'smart'; // opened from a moment's «smart edit»
  document.querySelectorAll('#aspectSeg button').forEach((b) => b.classList.toggle('on', (b.dataset.v === '9') === !!P.vertical.on));
  if (d.trim) { S.trim = true; setupTrim(); }
  else {
    mixInit(); menuInit(); dropInit();
    layoutStage(); renderRail(); renderAll(); refreshZoom();
    $('saveState').textContent = S.projPath ? projLabel() : S.fresh ? T('ما انحفظ كمشروع للحين. اضغط «احفظ المشروع»', 'Not saved as a project yet. Press “Save the project”') : T('التعديلات تنحفظ تلقائياً، والمقطع الأصلي ما يتغيّر', 'Edits save automatically; the original clip never changes');
  }
  rangeHint();
  textFontsReady(); mineLoad();
  window.addEventListener('resize', debounce(() => { layoutStage(); if (!S.trim) { renderTimeline(); mixFit(); } }, 120));
  seek(0); viewBack(d.view);
}
document.addEventListener('DOMContentLoaded', init);
