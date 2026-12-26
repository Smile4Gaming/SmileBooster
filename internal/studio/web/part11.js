/* Hiding a part of the picture, editing templates, and the smart edit.
   It comes before studio.js: nothing here runs until the page is up. */

var S11 = { styles: null, smart: { len: 60, dead: true, caps: true, look: 'yellow', mood: '', trans: 'fade', intro: false, outro: false, style: '' } };
// runs f with another project as the one being edited (nothing may wait inside f)
function withP(P, f) { const keep = S.P; S.P = P; try { return f(); } finally { S.P = keep; } }

/* ------------------------------------------------------------ hiding a part of the picture (cover.go does the same when saving) */
const COVERS = [['blur', 'ضبابي', 'Blur'], ['pixel', 'مربعات', 'Squares'], ['solid', 'لون سادة', 'One colour']];
const COVER_SPOTS = [['free', 'بالنص', 'Middle', 0.5, 0.5, 0.3, 0.16], ['tl', 'فوق يسار', 'Top left', 0, 0, 0.3, 0.3], ['tr', 'فوق يمين', 'Top right', 1, 0, 0.3, 0.3], ['bl', 'تحت يسار', 'Bottom left', 0, 1, 0.3, 0.3], ['br', 'تحت يمين', 'Bottom right', 1, 1, 0.3, 0.3], ['bar', 'شريط تحت', 'Bottom bar', 0.5, 1, 1, 0.1]];
const isCover = (o) => o.kind === 'cover';
const inCover = (o, t) => t >= o.start && t < o.end;
const coverIn = (v, size) => clamp(v, size / 2, 1 - size / 2);
// "all the time" is the video itself, not the channel's intro and outro
function coverSpan() {
  const segs = S.P.segments, st = starts(), n = segs.length - 1; if (n < 0) return [0, 0];
  const a = n > 0 && bumpKindOf(segs[0].src) === 'intro' ? st[1] : 0, b = n > 0 && bumpKindOf(segs[n].src) === 'outro' ? st[n] : outDur(); return b > a ? [a, b] : [0, outDur()];
}
function coverNorm(o) {
  o.w = clamp(+o.w || 0.3, 0.02, 1); o.h = clamp(+o.h || 0.2, 0.02, 1); o.x = coverIn(+o.x || 0, o.w); o.y = coverIn(+o.y || 0, o.h);
  o.rot = 0; o.in = o.out = 'none'; delete o.loop; o.style = o.style || {}; if (!COVERS.some((c) => c[0] === o.style.mode)) o.style.mode = 'blur';
  o.style.amt = Math.round(clamp(o.style.amt == null ? 50 : +o.style.amt || 0, 0, 100));
  for (const k of o.keys || []) { k.x = coverIn(k.x, o.w); k.y = coverIn(k.y, o.h); k.scale = 1; k.rot = 0; }
  if (o.style.all) [o.start, o.end] = coverSpan();
}
const cvA = document.createElement('canvas'), cvB = document.createElement('canvas');
// what is under the cover, taken from the preview (the videos on top of the main one too)
function coverPaint(o, cv, t) {
  const v = $('view'), k = v.width / S.view.w, q = ovNow(o, t), st = o.style || {}, W = v.width, H = v.height;
  const w = Math.min(W, Math.max(4, Math.round(o.w * W))), h = Math.min(H, Math.max(4, Math.round(o.h * H))), x = clamp(Math.round(q.x * W - w / 2), 0, W - w), y = clamp(Math.round(q.y * H - h / 2), 0, H - h);
  if (cv.width !== w || cv.height !== h) { cv.width = w; cv.height = h; }
  const c = cv.getContext('2d');
  if (st.mode === 'solid') { c.fillStyle = st.color || '#000000'; c.fillRect(0, 0, w, h); return; }
  cvA.width = w; cvA.height = h; const a = cvA.getContext('2d'); a.drawImage(v, x, y, w, h, 0, 0, w, h);
  for (const p of S.P.overlays) { // small videos sit in the page, not in the picture
    const e = OV.els[p.id]; if (p.kind !== 'video' || !e || !p.vt) continue; const s = e.el.style, pw = parseFloat(s.width) * k, ph = parseFloat(s.height) * k, m = new DOMMatrix(s.transform || 'none');
    a.save(); a.globalAlpha = +s.opacity || 0; a.translate(parseFloat(s.left) * k + pw / 2 + m.e * k - x, parseFloat(s.top) * k + ph / 2 + m.f * k - y); a.transform(m.a, m.b, m.c, m.d, 0, 0); a.drawImage(e.el.querySelector('canvas'), -pw / 2, -ph / 2, pw, ph); a.restore();
  }
  const cell = Math.min(W, H) * (0.014 + 0.046 * st.amt / 100), per = st.mode === 'pixel' ? 1 : 2, n = (z) => Math.max(2, Math.round(z * per / cell)), nw = n(w), nh = n(h), pad = st.mode === 'pixel' ? 0 : 5;
  // made small in halves, so every point of the picture counts
  let src = cvA, sw = w, sh = h; const half = document.createElement('canvas'), hc = half.getContext('2d');
  while (sw / 2 > nw && sh / 2 > nh) { const x2 = Math.round(sw / 2), y2 = Math.round(sh / 2), tmp = document.createElement('canvas'); tmp.width = x2; tmp.height = y2; tmp.getContext('2d').drawImage(src, 0, 0, sw, sh, 0, 0, x2, y2); src = tmp; sw = x2; sh = y2; }
  half.width = nw + pad * 2; half.height = nh + pad * 2; hc.imageSmoothingQuality = 'high'; if (pad) hc.drawImage(src, 0, 0, sw, sh, 0, 0, half.width, half.height); hc.drawImage(src, 0, 0, sw, sh, pad, pad, nw, nh);
  if (st.mode === 'pixel') { c.imageSmoothingEnabled = false; c.drawImage(half, 0, 0, nw, nh, 0, 0, w, h); return; }
  cvB.width = half.width; cvB.height = half.height; const b = cvB.getContext('2d'); b.filter = 'blur(1.6px)'; b.drawImage(half, 0, 0); b.filter = 'none';
  c.imageSmoothingEnabled = true; c.imageSmoothingQuality = 'high'; c.drawImage(cvB, pad, pad, nw, nh, 0, 0, w, h);
}
// dragging moves it; the corner makes it wider or taller
function coverDrag(o, ev, el) {
  const before = JSON.stringify(S.P), size = ev.target.classList.contains('scale'), r = $('ovLayer').getBoundingClientRect(), q = ovNow(o), w0 = o.w, h0 = o.h, x0 = q.x, y0 = q.y, sx = ev.clientX, sy = ev.clientY;
  el.setPointerCapture(ev.pointerId);
  const mv = (e) => {
    const dx = (e.clientX - sx) / r.width, dy = (e.clientY - sy) / r.height; let x = x0 + dx, y = y0 + dy;
    if (size) { const l = x0 - w0 / 2, t = y0 - h0 / 2; o.w = clamp(w0 + dx, 0.03, 1 - l); o.h = clamp(h0 + dy, 0.03, 1 - t); x = l + o.w / 2; y = t + o.h / 2; }
    x = coverIn(x, o.w); y = coverIn(y, o.h);
    if (hasKeys(o)) { keyUpsert(o, keyTime(o, 'ov'), { x, y, scale: 1, rot: 0 }); } else { o.x = x; o.y = y; }
    renderOverlaysAt(S.t); renderInspector(true);
  };
  const up = () => { el.removeEventListener('pointermove', mv); el.removeEventListener('pointerup', up); normalize(); if (JSON.stringify(S.P) !== before) { pushUndo(before, size ? T('غيرت حجم التغطية', 'Resized a cover') : T('حركت التغطية', 'Moved a cover')); saveSoon(); } renderAll(); };
  el.addEventListener('pointermove', mv); el.addEventListener('pointerup', up);
}
function coverAdd(spot, mode) {
  const s = COVER_SPOTS.find((x) => x[0] === spot) || COVER_SPOTS[0], last = [...S.P.overlays].reverse().find(isCover), [, , , x, y, w, h] = s;
  const o = { id: uid('o'), kind: 'cover', start: 0, end: outDur(), x, y, w, h, rot: 0, in: 'none', out: 'none', style: { mode: mode || (last ? last.style.mode : 'blur'), amt: last ? last.style.amt : 50, color: last ? last.style.color || '#000000' : '#000000', all: true } };
  commit(() => S.P.overlays.push(o), T('أضفت تغطية', 'Added a cover')); select('ov', o.id);
}
const coverSeg = (cur) => `<div class="seg" data-cvm>${COVERS.map(([v, ar, en]) => `<button data-v="${v}" class="${cur === v ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`;
function renderHide(body) {
  const L = S.P.overlays.filter(isCover);
  body.innerHTML = `<h4>${T('تخفي اسم أو شات أو أي شي بالشاشة. اختار مكان، وبعدها حرّكه على المعاينة.', 'Hide a name, the chat or anything on screen. Pick a place, then move it on the preview.')}</h4>
    <div class="spots11">${COVER_SPOTS.map(([id, ar, en, x, y, w, h]) => `<button data-spot="${id}"><i><u style="left:${(coverIn(x, w) - w / 2) * 100}%;top:${(coverIn(y, h) - h / 2) * 100}%;width:${w * 100}%;height:${h * 100}%"></u></i><span>${T(ar, en)}</span></button>`).join('')}</div>
    ${L.length ? `<h4>${T('التغطيات اللي بالفيديو', 'Covers in the video')}</h4>${L.map((o, i) => `<div class="list-item"><span class="nm">${T('تغطية', 'Cover')} <b translate="no">${i + 1}</b> <span class="dim">${T(...COVERS.find((c) => c[0] === o.style.mode).slice(1))}</span></span><button class="ibtn" data-cvgo="${o.id}" title="${T('عدّلها', 'Edit it')}"><svg><use href="#i-gear9"/></svg></button><button class="ibtn" data-cvdel="${o.id}" title="${T('احذف', 'Delete')}"><svg><use href="#i-x"/></svg></button></div>`).join('')}` : ''}
    <div class="foot">${T('الصورة المصغرة تنأخذ من المقطع الأصلي، فشيّك عليها إذا تبي تخفي شي.', 'The thumbnail is taken from the original clip, so check it if you are hiding something.')}</div>`;
  body.querySelectorAll('[data-spot]').forEach((b) => { b.onclick = () => { coverAdd(b.dataset.spot); renderRail(); }; });
  body.querySelectorAll('[data-cvgo]').forEach((b) => { b.onclick = () => { const o = L.find((x) => x.id === b.dataset.cvgo); if (S.t < o.start || S.t >= o.end) seek(o.start); select('ov', o.id); }; });
  body.querySelectorAll('[data-cvdel]').forEach((b) => { b.onclick = () => { S.sel = null; commit(() => { S.P.overlays = S.P.overlays.filter((x) => x.id !== b.dataset.cvdel); }, T('حذفت تغطية', 'Deleted a cover')); renderRail(); }; });
}
function inspCover(o) {
  const st = o.style;
  return `<h3>${T('تغطية', 'Cover')}</h3><div class="sub" translate="no" dir="ltr">${fmt(o.start)} → ${fmt(o.end)}</div>
    ${fld(T('الشكل', 'Look'), null, coverSeg(st.mode))}
    ${st.mode === 'solid' ? fld(T('اللون', 'Colour'), null, `<input type="color" id="cvColor" value="${toHex(st.color || '#000000')}">`) : fld(T('القوة', 'Strength'), st.amt + '%', `<input type="range" id="cvAmt" data-unit="%" min="0" max="100" step="1" value="${st.amt}">`)}
    ${fld(T('العرض', 'Width'), Math.round(o.w * 100) + '%', `<input type="range" id="cvW" data-show="100" data-unit="%" min="0.03" max="1" step="0.01" value="${o.w}">`)}${fld(T('الطول', 'Height'), Math.round(o.h * 100) + '%', `<input type="range" id="cvH" data-show="100" data-unit="%" min="0.03" max="1" step="0.01" value="${o.h}">`)}
    <label class="chk"><input type="checkbox" id="cvAll" ${st.all ? 'checked' : ''}> ${T('طول الفيديو', 'All through the video')}</label>
    ${st.all ? '' : `<div class="grid2">${fld(T('يبدأ', 'Starts'), null, `<input type="number" id="cvS" step="0.1" min="0" value="${o.start.toFixed(2)}">`)}${fld(T('ينتهي', 'Ends'), null, `<input type="number" id="cvE" step="0.1" min="0" value="${o.end.toFixed(2)}">`)}</div>`}
    <!--more-->${keysSection(o, 'ov')}<!--/more-->
    <div class="foot">${T('التغطية ثابتة بمكانها على الشاشة. إذا عندك زوم أو كبّرت الفيديو، شيّك إن الشي لسا تحتها.', 'The cover stays at its place on the screen. If you zoom or enlarge the video, check the thing is still under it.')}</div>
    <div class="hr"></div><div class="row wrap"><button class="btn small" onclick="dupOv()">${T('نسخة ثانية', 'Duplicate')}</button><button class="btn small danger" onclick="deleteSel()"><svg><use href="#i-del"/></svg>${T('احذف', 'Delete')}</button></div>`;
}
function bindCover(box, o) {
  const q = (id) => box.querySelector('#' + id), look = T('غيرت شكل التغطية', 'Changed a cover');
  const live = (id, f) => { const e = q(id); if (!e) return; e.oninput = () => { if (!S.liveBefore) S.liveBefore = JSON.stringify(S.P); f(+e.value); coverNorm(o); renderOverlaysAt(S.t); }; e.onchange = () => { const b = S.liveBefore; S.liveBefore = null; normalize(); if (b && JSON.stringify(S.P) !== b) { pushUndo(b, look); saveSoon(); } renderAll(); }; };
  box.querySelector('[data-cvm]').onclick = (e) => { const b = e.target.closest('button'); if (b) commit(() => { o.style.mode = b.dataset.v; }, look); };
  live('cvAmt', (v) => { o.style.amt = v; }); live('cvW', (v) => { o.w = v; }); live('cvH', (v) => { o.h = v; });
  if (q('cvColor')) q('cvColor').onchange = () => commit(() => { o.style.color = q('cvColor').value; }, look);
  q('cvAll').onchange = () => commit(() => { if (q('cvAll').checked) o.style.all = true; else { delete o.style.all; const len = o.end - o.start; o.start = clamp(S.t, 0, Math.max(0, outDur() - 1)); o.end = Math.min(outDur(), o.start + Math.min(len, 5)); } }, T('غيرت وقت التغطية', 'Changed when a cover shows'));
  if (q('cvS')) { q('cvS').onchange = () => commit(() => { o.start = clamp(+q('cvS').value || 0, 0, o.end - 0.1); }); q('cvE').onchange = () => commit(() => { o.end = Math.max(o.start + 0.1, +q('cvE').value || 0); }); }
  bindKeys(box, o, 'ov');
}
// the covers on one moment of the clip, for a short: over the same thing when the picture is turned upright
function coversFor(m, P, wasTall) {
  const D = m.to - m.from, whole = S.P.segments.some((s) => !s.src && s.in <= m.from + 0.01 && s.out >= m.to - 0.01 && s.speed === 1), a0 = whole ? toOutput(m.from + 0.001) : -1, out = [];
  for (const c of S.P.overlays.filter(isCover)) {
    const o = JSON.parse(JSON.stringify(c)); delete o.style.all;
    if (a0 >= 0 && !c.style.all) { const s0 = c.start - a0; o.start = Math.max(0, s0); o.end = Math.min(D, c.end - a0); if (o.end - o.start < 0.1) continue; if (o.keys) for (const k of o.keys) k.at = Math.max(0, k.at + s0 - o.start); } else { if (a0 >= 0 && o.keys) for (const k of o.keys) k.at = Math.max(0, k.at - a0 + c.start); o.start = 0; o.end = D; }
    if (!P.vertical.on || wasTall) { o.id = uid('o'); out.push(o); continue; }
    for (const [sx, sy, sw, sh, dx, dy, dw, dh] of tallParts(P.vertical)) { // this part of the wide picture goes there
      const l = (o.x - o.w / 2) * S.clip.w, t = (o.y - o.h / 2) * S.clip.h, x0 = Math.max(l, sx), y0 = Math.max(t, sy), x1 = Math.min(l + o.w * S.clip.w, sx + sw), y1 = Math.min(t + o.h * S.clip.h, sy + sh);
      if (o.keys && o.keys.length) { // it moves: its middle is carried over
        const f = (x, y) => [dx + (x * S.clip.w - sx) / sw * dw, dy + (y * S.clip.h - sy) / sh * dh], n = { ...o, id: uid('o'), w: o.w * S.clip.w / sw * dw, h: o.h * S.clip.h / sh * dh, keys: o.keys.map((k) => { const [x, y] = f(k.x, k.y); return { ...k, x, y }; }) }; out.push(n); continue;
      }
      if (x1 - x0 < 2 || y1 - y0 < 2) continue;
      const X0 = dx + (x0 - sx) / sw * dw, Y0 = dy + (y0 - sy) / sh * dh, w = (x1 - x0) / sw * dw, h = (y1 - y0) / sh * dh; out.push({ ...o, id: uid('o'), x: X0 + w / 2, y: Y0 + h / 2, w, h });
    }
  }
  return out;
}
// where each part of the wide picture lands on the upright one: [source x, y, w, h, place x, y, w, h (0..1)], as in drawSource
function tallParts(V) {
  const W = S.clip.w, H = S.clip.h, g = V.game || { x: W / 4, y: 0, w: W / 2, h: H }, cx = g.x + g.w / 2, cy = g.y + g.h / 2, FW = 1080, FH = 1920;
  const around = (r) => { let h = H, w = h * r; if (w > W) { w = W; h = w / r; } return [clamp(cx - w / 2, 0, W - w), clamp(cy - h / 2, 0, H - h), w, h]; };
  if (V.layout === 'split' && V.cam) { const c = V.cam, ch = Math.min(FW * c.h / c.w, FH * 0.42) / FH; return [[c.x, c.y, c.w, c.h, 0, 0, 1, ch], [...around(FW / (FH * (1 - ch))), 0, ch, 1, 1 - ch]]; }
  if (V.layout === 'crop') return [[...around(FW / FH), 0, 0, 1, 1]];
  const h = FW * H / W / FH; return [[0, 0, W, H, 0, (1 - h) / 2, 1, h]];
}

/* ------------------------------------------------------------ editing templates: the owner's style, saved to use on another video */
const STYLE_PARTS = [['cap', 'شكل الترجمة', 'Caption look'], ['texts', 'النصوص والملصقات والشعار', 'Texts, stickers and logo'], ['covers', 'التغطيات', 'Covers'], ['color', 'الألوان', 'Colours'], ['trans', 'الانتقالات', 'Transitions'], ['music', 'الموسيقى', 'Music'], ['bump', 'المقدمة والخاتمة', 'Intro and outro'], ['fade', 'ظهور واختفاء الفيديو', 'Fade in and out'], ['shape', 'الشكل (عرضي أو طولي)', 'Shape (wide or upright)']];
function styles11() { if (!S11.styles) { let l = null; try { l = JSON.parse(S11.raw || '[]'); } catch (e) { l = null; } S11.styles = Array.isArray(l) ? l.filter((x) => x && x.id && x.p) : []; } return S11.styles; }
async function styleKeep() { if (!await call('stStyles', JSON.stringify(styles11())).catch(() => false)) toast(T('ما انحفظ القالب، يمكن القوالب صارت وايد. احذف واحد قديم.', "The template wasn't saved; there may be too many. Delete an old one."), 'err'); }
const copyOf = (x) => JSON.parse(JSON.stringify(x));
const mostOf = (l) => { const n = new Map(); for (const x of l) { const k = JSON.stringify(x); n.set(k, (n.get(k) || 0) + 1); } const b = [...n].sort((a, c) => c[1] - a[1])[0]; return b ? JSON.parse(b[0]) : null; };
// what of this project makes up its style
function styleRead() {
  const P = S.P, [a, b] = coverSpan(), D = Math.max(0.1, b - a), main = P.segments.filter((s) => !bumpKindOf(s.src)), p = {}, cs = P.captions.style;
  if (cs && Object.keys(cs).length) p.cap = copyOf(cs);
  // where each one sits: all through, from the start, or from the end
  const place = (o) => { const n = copyOf(o), s = o.start - a, e = b - o.end; delete n.id; n.style = { ...(n.style || {}) }; delete n.style.tpl; const at = s < 0.6 && e < 0.6 ? 'all' : s <= e ? 'start' : 'end'; return { o: n, at, off: Math.max(0, at === 'end' ? e : s), len: o.end - o.start }; };
  const T0 = P.overlays.filter((o) => ['text', 'sticker', 'emoji', 'image'].includes(o.kind)).slice(0, 40).map(place), C = P.overlays.filter(isCover).map(place);
  if (T0.length) p.texts = T0; if (C.length) p.covers = C;
  const col = mostOf(main.map((s) => s.color || null)); if (col) p.color = col;
  const tr = mostOf(main.filter((s) => s.trans).map((s) => s.trans)); if (tr) p.trans = tr;
  const mu = P.audio.find((x) => x.kind === 'music'); if (mu) p.music = { file: mu.file, name: mu.name, volume: mu.volume, duck: P.duck };
  const bump = {}; for (const k of ['intro', 'outro']) { const s = P.segments.find((x) => bumpKindOf(x.src) === k), made = s && bumpMade(s.src); if (made) bump[k] = copyOf(made); } if (Object.keys(bump).length) p.bump = bump;
  if (P.fade && (P.fade.in || P.fade.out)) p.fade = copyOf(P.fade);
  const V = P.vertical; p.shape = { on: !!V.on, layout: V.layout, cam: V.cam || null, game: V.game || null, w: S.clip.w, h: S.clip.h };
  return p;
}
const styleHas = (p) => STYLE_PARTS.filter(([k]) => p[k]);
const partChecks = (p, off) => styleHas(p).map(([k, ar, en]) => `<label class="chk"><input type="checkbox" data-sp="${k}" ${off.includes(k) ? '' : 'checked'}> ${T(ar, en)}${k === 'music' ? ` <span class="dim" dir="auto">${esc(p.music.name || '')}</span>` : k === 'texts' || k === 'covers' ? ` <span class="dim" translate="no">${p[k].length}</span>` : ''}</label>`).join('');
async function styleSave() {
  const p = styleRead(), L = styles11(), name = T('ستايلي', 'My style') + ' ' + (L.length + 1);
  const pr = modal(T('احفظ ستايلك قالب', 'Save your style as a template'), `${fld(T('اسم القالب', 'Template name'), null, `<input type="text" id="syName" maxlength="40" dir="auto" value="${esc(name)}">`)}<div class="lbl" style="color:var(--muted);margin-bottom:4px">${T('شنو ينحفظ بالقالب', 'What to keep in it')}</div>${partChecks(p, [])}<div class="foot">${T('النصوص تنحفظ مع أوقاتها: اللي بأول الفيديو يظل بأوله، واللي بآخره يظل بآخره.', 'Texts keep their timing: what is at the start stays at the start, and what is at the end stays at the end.')}</div>`, T('احفظ القالب', 'Save the template'));
  let nm = name; const box = $('mBody'), off = new Set(); $('syName').oninput = (e) => { nm = e.target.value; }; box.querySelectorAll('[data-sp]').forEach((c) => { c.onchange = () => { if (c.checked) off.delete(c.dataset.sp); else off.add(c.dataset.sp); $('mOk').disabled = !styleHas(p).some(([k]) => !off.has(k)); }; });
  if (!await pr) return; off.forEach((k) => { delete p[k]; });
  L.unshift({ id: uid('st'), name: nm.trim() || name, at: Date.now(), p }); await styleKeep(); if (S.rail === 'styles') renderRail(); toast(T('انحفظ القالب ✓ تلقاه بأي فيديو تفتحه.', 'Template saved ✓ You will find it in any video you open.'));
}
// the parts of a template that need nothing made first. only: the pieces that may get the transition (none: all)
function stylePut(p, sel, id, urls, only) {
  const P = S.P, has = (k) => p[k] && sel.has(k), main = P.segments.filter((s) => !bumpKindOf(s.src)); let gone = 0;
  if (has('shape')) { const V = P.vertical, q = p.shape, kx = S.clip.w / (q.w || S.clip.w), ky = S.clip.h / (q.h || S.clip.h), r = (z) => (z ? { x: Math.round(z.x * kx), y: Math.round(z.y * ky), w: Math.round(z.w * kx), h: Math.round(z.h * ky) } : null); V.on = q.on; V.layout = q.layout || V.layout; if (q.cam) V.cam = r(q.cam); if (q.game) V.game = r(q.game); if (V.on && !V.game) V.game = { x: Math.round(S.clip.w / 4), y: 0, w: Math.round(S.clip.w / 2), h: S.clip.h }; }
  if (has('cap')) P.captions.style = copyOf(p.cap);
  if (has('color')) for (const s of main) s.color = copyOf(p.color);
  if (has('trans')) P.segments.forEach((s, i) => { if (i && !s.gap && main.includes(s) && main.includes(P.segments[i - 1]) && (!only || only.has(s.id))) s.trans = copyOf(p.trans); });
  if (has('fade')) P.fade = copyOf(p.fade);
  normalize();
  const [a, b] = coverSpan(), D = b - a;
  for (const k of ['texts', 'covers']) if (has(k)) {
    P.overlays = P.overlays.filter((o) => !(o.style && o.style.tpl && isCover(o) === (k === 'covers'))); // from the template used before
    for (const x of p[k]) {
      if (x.o.kind === 'image' && !urls[x.o.src]) { gone++; continue; }
      const n = copyOf(x.o), len = x.at === 'all' ? D : Math.min(x.len, D), s = x.at === 'all' ? a : x.at === 'end' ? Math.max(a, b - x.off - len) : Math.min(a + x.off, Math.max(a, b - len));
      n.id = uid('o'); n.start = s; n.end = s + len; n.style = { ...(n.style || {}), tpl: id }; P.overlays.push(n); if (n.style.font) needFont(n.style.font);
    }
  }
  normalize(); return gone;
}
// music under the whole video, from the start again when it is shorter
function musicPut(m, len) {
  const P = S.P, D = outDur(); if (!(len > 1)) return false; P.audio = P.audio.filter((x) => x.kind !== 'music');
  let k = 0; while (k < (P.audio_tracks || 1) && P.audio.some((x) => (x.track || 0) === k)) k++; if (k >= 8) k = 7; P.audio_tracks = Math.max(P.audio_tracks || 1, k + 1);
  for (let t = 0, i = 0; t < D - 0.3 && i < 60; i++) { const n = Math.min(len, D - t); P.audio.push({ id: uid('a'), kind: 'music', file: m.file, name: m.name, start: t, in: 0, len: n, volume: m.volume, fade_in: i ? 0 : Math.min(1, n / 4), fade_out: t + n >= D - 0.3 ? Math.min(2, n / 3) : 0, track: k }); t += n; }
  if (m.duck != null) P.duck = m.duck; normalize(); return true;
}
// makes the channel's intro or outro and gives its file (null: it couldn't)
function bumpFor(kind, made) {
  const b = copyOf(made), t = BUMPERS.find((x) => x.kind === kind && x.id === (b[kind] || {}).id) || BUMPERS.find((x) => x.kind === kind), { W, H } = bumpSize();
  return new Promise((res) => { bumpMake(kind, t, b, W, H, (m, j) => res(m ? { m, j } : null)); });
}
const brandReady = () => !!(brand().name.trim() || brand().logo);
async function styleUrls(p) { const need = [...(p.texts || []).filter((x) => x.o.kind === 'image').map((x) => x.o.src), ...(p.music ? [p.music.file] : [])]; const u = need.length ? await call('stURLs', [...new Set(need)]).catch(() => ({})) || {} : {}; Object.assign(S.urls, u); return u; }
async function styleUse(id) {
  const s = styles11().find((x) => x.id === id); if (!s) return; if (S.bump) { toast(T('فيه مقدمة أو خاتمة قاعدة تتجهز، انتظرها تخلص.', 'An intro or outro is being made; wait for it.')); return; } if (S.playing) pause();
  const same = !!(s.p.shape && s.p.shape.on) === !!S.P.vertical.on, off = same ? ['shape'] : [];
  const pr = modal(T('استخدم القالب', 'Use the template') + ': ' + s.name, `<p class="muted" style="margin:0 0 8px">${T('اختار اللي تبيه ينحط على هالفيديو. زر التراجع يرجّع كل شي.', 'Pick what goes onto this video. Undo brings everything back.')}</p>${partChecks(s.p, off)}`, T('حطه على الفيديو', 'Put it on the video'));
  const sel = new Set(styleHas(s.p).map(([k]) => k).filter((k) => !off.includes(k))); $('mBody').querySelectorAll('[data-sp]').forEach((c) => { c.onchange = () => { if (c.checked) sel.add(c.dataset.sp); else sel.delete(c.dataset.sp); }; });
  if (!await pr) return;
  await working(T('نحط القالب', 'Applying the template'), async (say, run) => {
    const P = copyOf(S.P), notes = []; await styleAll(P, s, sel, say, run, notes); if (run.stop) return null; return { P, label: T('استخدمت قالب', 'Used a template'), notes, done: T('انحط القالب على الفيديو ✓', 'The template is on the video ✓') };
  });
}
async function styleAll(P, s, sel, say, run, notes, only) {
  const u = await styleUrls(s.p), gone = withP(P, () => stylePut(s.p, sel, s.id, u, only)); if (gone) notes.push(T(`${gone} صورة بالقالب ما لقيناها بجهازك.`, `${gone} pictures of the template are not on your PC any more.`));
  if (s.p.music && sel.has('music')) { const len = u[s.p.music.file] ? await audioLen(u[s.p.music.file]) : 0; if (!withP(P, () => musicPut(s.p.music, len))) notes.push(T('موسيقى القالب ما لقيناها بجهازك.', "The template's music is not on your PC any more.")); }
  if (s.p.bump && sel.has('bump')) for (const k of ['intro', 'outro']) if (s.p.bump[k] && !run.stop) await bumpInto(P, k, s.p.bump[k], say, notes);
}
async function bumpInto(P, kind, made, say, notes) {
  say(kind === 'intro' ? T('نجهّز المقدمة...', 'Making the intro...') : T('نجهّز الخاتمة...', 'Making the outro...'), null); if (!S.sfx) { S.sfx = await call('stSFX').catch(() => []) || []; S.sfx.forEach((x) => { S.urls[x.file] = x.url; }); }
  const r = await withP(P, () => bumpFor(kind, made)); if (r) withP(P, () => bumpPut(r.m, r.j)); else notes.push(kind === 'intro' ? T('المقدمة ما تجهزت.', "The intro couldn't be made.") : T('الخاتمة ما تجهزت.', "The outro couldn't be made."));
}
function renderStyles(body) {
  const L = styles11();
  body.innerHTML = `<h4>${T('منتج فيديو مرة وحدة، واحفظ ستايله، واستخدمه على باقي فيديوهاتك', 'Edit one video, save its style, and use it on the others')}</h4><button class="btn primary wide" id="syNew"><svg><use href="#i-save"/></svg>${T('احفظ ستايل هالفيديو', "Save this video's style")}</button>
    ${L.length ? L.map((s) => `<div class="style11"><b dir="auto">${esc(s.name)}</b><div class="row wrap">${styleHas(s.p).filter(([k]) => k !== 'shape' || s.p.shape.on).map(([k, ar, en]) => `<span class="tag">${k === 'shape' ? T('طولي', 'Upright') : T(ar, en)}</span>`).join('')}</div><div class="row"><button class="btn small primary" data-syuse="${s.id}">${T('استخدمه', 'Use it')}</button><button class="btn small" data-syname="${s.id}">${T('غيّر الاسم', 'Rename')}</button><button class="btn small ghost" data-sydel="${s.id}">${T('احذف', 'Delete')}</button></div></div>`).join('') : `<div class="foot" style="margin-top:12px">${T('ما عندك قوالب للحين. ضبّط الترجمة والنصوص والموسيقى على فيديو، وبعدها اضغط الزر اللي فوق.', 'No templates yet. Set up the captions, texts and music on a video, then press the button above.')}</div>`}`;
  $('syNew').onclick = styleSave;
  body.querySelectorAll('[data-syuse]').forEach((b) => { b.onclick = () => styleUse(b.dataset.syuse); });
  body.querySelectorAll('[data-syname]').forEach((b) => { b.onclick = async () => { const s = L.find((x) => x.id === b.dataset.syname); let v = s.name; const pr = modal(T('غيّر الاسم', 'Rename'), `<input type="text" id="syRen" maxlength="40" dir="auto" style="width:100%" value="${esc(s.name)}">`, T('احفظ', 'Save')); $('syRen').oninput = (e) => { v = e.target.value; }; $('syRen').focus(); if (await pr && v.trim()) { s.name = v.trim(); await styleKeep(); renderRail(); } }; });
  body.querySelectorAll('[data-sydel]').forEach((b) => { b.onclick = async () => { const s = L.find((x) => x.id === b.dataset.sydel); if (!await modal(T('احذف القالب', 'Delete the template'), `<p>${T('ينحذف القالب بس، وفيديوهاتك ما تتغير:', 'Only the template goes; your videos stay as they are:')} <b dir="auto">${esc(s.name)}</b></p>`, T('احذف', 'Delete'))) return; S11.styles = L.filter((x) => x !== s); await styleKeep(); renderRail(); }; });
}

/* ------------------------------------------------------------ long work with a window that can be stopped; the project changes once, at the end */
async function working(title, f) {
  const run = S11.run = { stop: false, done: false, wait: null };
  const pr = modal(title, `<div class="work11"><b id="wkMsg" role="status">${T('نبدأ...', 'Starting...')}</b><div class="prog"><i id="wkBar"></i></div><div class="foot">${T('ما يتغير شي بالفيديو لين يخلص. تقدر توقف بأي وقت.', 'Nothing in the video changes until it is finished. You can stop at any time.')}</div></div>`, '', { noOk: true, cancelText: T('وقّف', 'Stop') });
  pr.then(() => { if (!run.done) { run.stop = true; call('stCancel').catch(() => {}); if (run.wait) run.wait({ cancelled: true }); } });
  const say = (m, p) => { if ($('wkMsg')) { $('wkMsg').textContent = m; if (p != null) $('wkBar').style.width = Math.round(clamp(p, 0, 1) * 100) + '%'; } };
  let r = null; try { r = await f(say, run); } catch (e) { r = { error: e.message || String(e) }; }
  const stopped = run.stop; run.done = true; S11.run = null; if (!stopped) closeModal(true);
  if (stopped) { toast(T('وقفنا، والفيديو مثل ما هو.', 'Stopped; the video is as it was.')); return; }
  if (!r || r.error) { toast((r && r.error) || T('ما كمل الشغل. جرّب مرة ثانية.', "It didn't finish. Try again."), 'err'); return; }
  commit(() => { S.P = r.P; }, r.label); document.querySelectorAll('#aspectSeg button').forEach((b) => b.classList.toggle('on', (b.dataset.v === '9') === !!S.P.vertical.on)); layoutStage(); refreshZoom(); S.sel = null; seek(0); renderAll(); renderRail();
  toast(r.done); if (r.notes.length) setTimeout(() => toast(r.notes.join(' ')), 1800);
}
// asks the program for something and waits for its answer; true from here means the event was for the smart edit
function ask11(run, name, f, tick) { return new Promise((res) => { run.want = name; run.wait = (d) => { run.want = ''; run.wait = null; res(d); }; run.tick = tick; f().catch((e) => run.wait && run.wait({ error: e.message })); }); }
function event11(name, d) {
  const run = S11.run; if (!run || run.want !== name || !run.wait) return false;
  if (d.done || d.error || d.cancelled || d.need) run.wait(d); else if (run.tick) run.tick(d); return true;
}

/* ------------------------------------------------------------ the smart edit */
const SMART_LEN = [[30, '30 ثانية', '30s'], [60, 'دقيقة', '1 min'], [180, '3 دقايق', '3 min'], [480, '8 دقايق', '8 min'], [0, 'الفيديو كله', 'Whole video']];
// quiet stretches: nobody talks and the game is calmer than it usually is. Times in the opened clip.
function calmParts(min) {
  const D = S.clip.duration, n = Math.floor(D * 10), hot = new Uint8Array(n); let any = false;
  S.P.tracks.forEach((t, k) => {
    const w = S.waves[k]; if (!w || !w.length || t.mute) return; const voice = t.kind === 'mic' || t.kind === 'voice', L = new Uint8Array(n);
    for (let i = 0; i < n; i++) for (let j = i * 5; j < i * 5 + 5; j++) L[i] = Math.max(L[i], w[j] || 0);
    if (!voice) { const raw = L.slice(); let s = 0; for (let i = -7; i < n; i++) { s += (raw[i + 7] || 0) - (raw[i - 8] || 0); if (i >= 0) L[i] = s / 15; } } // the game goes up and down all the time: its level over a second and a half counts
    const s = [...L].sort((a, b) => a - b), at = (q) => s[Math.floor((n - 1) * q)] || 0; if (at(0.98) < 14) return; any = true; // an empty track says nothing
    const lim = voice ? clamp(at(0.15) * 1.7 + 6, 26, 80) : Math.max(20, at(0.5) * 1.08); for (let i = 0; i < n; i++) if (L[i] > lim) hot[i] = 1;
  });
  if (!any) return []; const marks = S.clip.markers || [], out = []; let a = -1;
  for (let i = 0; i <= n; i++) { const quiet = i < n && !hot[i] && !marks.some((m) => Math.abs(m - i / 10) < 4); if (quiet && a < 0) a = i; if (!quiet && a >= 0) { const x = a / 10 + (a ? 0.3 : 0), y = i / 10 - (i < n ? 0.3 : 0); if (y - x >= min) out.push({ from: x, to: y }); a = -1; } }
  return out;
}
// leaves these times (on the final video) out: what is over them goes with them
function dropAll(ranges) { const L = ranges.filter((r) => r[1] - r[0] > 0.02).sort((a, b) => b[0] - a[0]); for (const [a, b] of L) dropRange(a, b); normalize(); }
// leaves only the best moments of the project (n: how many; short: there were no more)
function pickBest(want) {
  const [a, b] = coverSpan(), one = want <= 30 ? 7 : want <= 60 ? 10 : want <= 180 ? 14 : 20, need = Math.ceil(want / one);
  const M = findMoments({ len: one, count: need * 4, pad: 0.5 }).filter((m) => toOutput(m.peak) >= 0).slice(0, need); if (!M.length) return null;
  const R = []; for (const m of M.map(softEnds)) for (const [x, y] of srcRangeToOut(m.from, m.to)) if (y - x > 1) R.push([Math.max(a, x), Math.min(b, y)]); R.sort((p, q) => p[0] - q[0]);
  const keep = []; for (const r of R) { const l = keep[keep.length - 1]; if (l && r[0] < l[1] + 0.8) l[1] = Math.max(l[1], r[1]); else keep.push(r); } if (!keep.length) return null;
  const drop = []; let at = a; for (const [x, y] of keep) { drop.push([at, x]); at = y; } drop.push([at, b]);
  dropAll(drop); return { n: keep.length, short: M.length < need };
}
function smartWaves() { return S.P.tracks.length && S.P.tracks.every((t, k) => (S.waves[k] || []).length); }
async function smartGo() {
  const o = { ...S11.smart }; if (S.bump) { toast(T('فيه مقدمة أو خاتمة قاعدة تتجهز، انتظرها تخلص.', 'An intro or outro is being made; wait for it.')); return; } if (S.playing) pause();
  const sty = styles11().find((x) => x.id === o.style);
  await working(T('المونتاج الذكي', 'Smart edit'), async (say, run) => {
    const P = copyOf(S.P), notes = []; let heads = null, said = ''; const L0 = outDur();
    say(T('نسمع صوت المقطع...', 'Listening to the clip...'), 0.03);
    for (let i = 0; i < 240 && !smartWaves() && !run.stop; i++) await new Promise((r) => setTimeout(r, 250)); if (run.stop) return null;
    const span = withP(P, () => { const [a, b] = coverSpan(); return b - a; }), whole = JSON.stringify(P), calm = () => { const [a, b] = coverSpan(), R = calmParts(o.len ? 2 : 3).flatMap((c) => srcRangeToOut(c.from, c.to)).map(([x, y]) => [Math.max(a, x), Math.min(b, y)]).filter(([x, y]) => y - x >= 0.6), sum = R.reduce((q, r) => q + r[1] - r[0], 0); if (sum < (b - a) * 0.75) dropAll(R); };
    if (o.len && span > o.len * 1.15) {
      say(T('ندوّر على أحلى اللحظات...', 'Looking for the best moments...'), 0.1); let r = null;
      for (let want = o.len, i = 0; i < 4; i++) { // the dead time inside the moments goes too, so more of them are taken to reach the length
        Object.assign(P, JSON.parse(whole)); r = withP(P, () => pickBest(want)); if (!r) return { error: T('ما لقينا لحظات حماسية: الصوت هادي طول المقطع. جرّب «الفيديو كله».', 'No exciting moments found: the sound is calm all through. Try “Whole video”.') };
        if (o.dead) withP(P, calm); const got = withP(P, () => { const [a, b] = coverSpan(); return b - a; }); if (got > o.len * 0.85 || r.short) break; want *= clamp(o.len / Math.max(1, got), 1.1, 2);
      }
      heads = withP(P, () => new Set(S.P.segments.filter((g, i, l) => i && !g.src && !l[i - 1].src && (g.in < l[i - 1].out || g.in - l[i - 1].out > 5)).map((g) => g.id)));
      said = T(r.n === 1 ? 'لقطة وحدة' : r.n === 2 ? 'لقطتين' : `${r.n} ${r.n > 10 ? 'لقطة' : 'لقطات'} من أحلى اللحظات`, r.n === 1 ? '1 of the best moments' : `${r.n} of the best moments`);
    } else if (o.dead) { say(T('نشيل الأوقات الميتة...', 'Taking out the dead time...'), 0.16); withP(P, calm); }
    if (heads && !(sty && sty.p.trans) && o.trans) withP(P, () => { S.P.segments.forEach((s) => { if (heads.has(s.id) && !s.gap && !s.trans) s.trans = { type: o.trans, dur: 0.35 }; }); normalize(); });
    if (sty) await withPrep(P, sty, say, run, notes, heads); if (run.stop) return null;
    if (o.caps) {
      if ((P.captions.lines || []).length) P.captions.on = true;
      else {
        say(T('نكتب الكلام...', 'Writing the words...'), 0.25); const k = S.capTrack != null ? S.capTrack : Math.max(P.tracks.findIndex((t) => t.kind === 'mic'), 0), c = capOpt();
        const d = await ask11(run, 'st_captions', () => call('stCaptions', P, k, P.captions.lang || 'ar', { model: c.model, words: c.words, all: !!c.all }), (q) => say(q.step === 'words' ? T('نكتب الكلام... ', 'Writing the words... ') + Math.round((q.pct || 0) * 100) + '%' : q.step === 'gulf' ? T('ننزّل نموذج اللهجة (مرة وحدة)...', 'Downloading the dialect model (once)...') : T('نجهّز الصوت...', 'Preparing the sound...'), 0.25 + 0.45 * (q.step === 'words' ? q.pct || 0 : 0)));
        if (run.stop || d.cancelled) { run.stop = true; return null; }
        if (d.need) { if (d.state) S.whisper = d.state; notes.push(T('الترجمة ما انحطت: تحتاج تنزّل أداة الكتابة مرة وحدة من «ترجمة الكلام».', 'No captions: the writing tool has to be downloaded once, from “Captions”.')); }
        else if (d.error) notes.push(T('الترجمة ما كملت: ', "The captions didn't finish: ") + d.error);
        else { S8.capSrc = (d.source || []).filter((l) => l.text); applyCapFixes(S8.capSrc); applyCapFixes(d.lines || []); P.captions.lines = (d.lines || []).filter((l) => l.text); P.captions.track = k; P.captions.on = true; if (!P.captions.lines.length) notes.push(d.left ? T('الكلام مو واضح، فما كتبناه.', "The talking isn't clear, so it wasn't written.") : T('ما سمعنا كلام بالمقطع.', "We didn't hear any talking.")); else if (d.left) notes.push(capLeft(d).trim()); }
      }
      if (!(sty && sty.p.cap)) { const l = CAP_LOOKS.find((x) => x.id === o.look); if (l) { const s0 = P.captions.style || {}; P.captions.style = { ...CAP_STYLE, ...l.style, size: l.style.size || (P.vertical.on ? 0.034 : 0.055), pos: s0.pos || (P.vertical.on ? 0.72 : 0.84) }; needFont(l.style.font); } }
    }
    if (o.mood && !(sty && sty.p.music)) {
      say(T('نحط الموسيقى...', 'Adding the music...'), 0.74); const list = ((S.music || {})[o.mood] || []).slice(); let ok = false;
      while (list.length && !ok) { const m = list.splice(Math.floor(Math.random() * list.length), 1)[0], len = await audioLen(m.url); ok = withP(P, () => musicPut({ file: m.file, name: m.name, volume: 28, duck: S.P.duck || 70 }, len)); }
      if (!ok) notes.push(T('ما قدرنا نشغل الموسيقى.', "The music couldn't be used."));
    }
    const made = { ...copyOf(brand()), made: undefined }, SB = sty && sty.p.bump || {};
    for (const k of ['intro', 'outro']) if (o[k] && (SB[k] || brandReady()) && !run.stop) await bumpInto(P, k, SB[k] || made, (m) => say(m, k === 'intro' ? 0.8 : 0.9), notes);
    if (run.stop) return null; withP(P, normalize); const L1 = withP(P, outDur);
    return { P, label: T('المونتاج الذكي', 'Smart edit'), notes, done: T(`خلص المونتاج ✓ ${said ? said + '، و' : ''}الطول صار ${fmt(L1, false)} بدل ${fmt(L0, false)}. شوفه، وزر التراجع يرجّع كل شي.`, `The edit is ready ✓ ${said ? said + '; ' : ''}it is now ${fmt(L1, false)} instead of ${fmt(L0, false)}. Watch it; Undo brings everything back.`) };
  });
}
// a template inside the smart edit: everything but its intro and outro, which come last
async function withPrep(P, s, say, run, notes, heads) { say(T('نحط قالبك...', 'Applying your template...'), 0.2); const sel = new Set(STYLE_PARTS.map(([k]) => k)); sel.delete('bump'); await styleAll(P, s, sel, say, run, notes, heads); }
function renderSmart(body) {
  const o = S11.smart, L = styles11(), W = S.whisper || {}, seg = (id, cur, l) => `<div class="seg wrap" data-sm="${id}">${l.map(([v, ar, en]) => `<button data-v="${v}" class="${String(cur) === String(v) ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`;
  if (!S.music) call('stMusic').then((m) => { S.music = m || {}; setMusicUrls(); if (S.rail === 'smart') renderRail(); }).catch(() => {});
  const moods = MOODS.filter(([k]) => ((S.music || {})[k] || []).length), sty = L.find((x) => x.id === o.style), sp = sty ? sty.p : {}, ready = brandReady(), chk = (k, t, dis) => `<label class="chk${dis ? ' off' : ''}"><input type="checkbox" data-smc="${k}" ${o[k] && !dis ? 'checked' : ''} ${dis ? 'disabled' : ''}> ${t}</label>`;
  if (o.mood && !moods.some((m) => m[0] === o.mood)) o.mood = '';
  // what it needs once, with a way to each; a tick when it is there
  const need = [[moods.length, 'audio', T('الموسيقى: ضيفها من خانة «أصوات».', 'Music: add it under “Sounds”.'), T('الموسيقى جاهزة', 'Music is ready')], [ready, 'intro', T('المقدمة والخاتمة: اكتب اسم قناتك أو حط شعارك مرة وحدة.', 'Intro and outro: type your channel name or add your logo once.'), T('المقدمة والخاتمة جاهزة', 'Intro and outro are ready')], [W.ready, 'captions', T('الترجمة: نزّل أداة الكتابة مرة وحدة.', 'Captions: download the writing tool once.'), T('الترجمة جاهزة', 'Captions are ready')]];
  const needBox = `<div class="need11"><b>${T('قبل لا تبدأ', 'Before you start')}</b>${need.map(([ok, go, t, done]) => `<div class="${ok ? 'ok' : ''}"><svg><use href="#${ok ? 'i-check' : 'i-help'}"/></svg><span>${ok ? done : t}</span>${ok ? '' : `<button class="btn small" data-smgo="${go}">${T('افتحها', 'Open')}</button>`}</div>`).join('')}</div>`;
  body.innerHTML = `<h4>${T('اختار اللي تبيه واضغط الزر، والبرنامج يمنتج عنك. بعدها تعدّل اللي ما عجبك.', 'Pick what you want and press the button; the program edits for you. Then change what you don’t like.')}</h4>
    ${needBox}
    ${fld(T('طول الفيديو', 'Video length'), null, seg('len', o.len, SMART_LEN))}
    ${L.length ? fld(T('قالب من قوالبك', 'One of your templates'), null, `<select data-sms="style"><option value="">${T('بدون قالب', 'No template')}</option>${L.map((s) => `<option value="${s.id}"${s.id === o.style ? ' selected' : ''}>${esc(s.name)}</option>`).join('')}</select>`) : ''}
    ${chk('dead', T('شيل الأوقات الميتة (ما فيه كلام واللعب هادي)', 'Take out dead time (no talking and a calm game)'))}
    ${chk('caps', T('اكتب الكلام على الفيديو', 'Write the words on the video'))}
    ${o.caps && !sp.cap ? `<div style="margin-top:8px">${fld(T('شكل الترجمة', 'Caption look'), null, `<select data-sms="look">${CAP_LOOKS.map((c) => `<option value="${c.id}"${c.id === o.look ? ' selected' : ''}>${T(c.ar, c.en)}</option>`).join('')}</select>`)}</div>` : ''}
    ${sp.music || !moods.length ? '' : fld(T('موسيقى خفيفة وراك', 'Quiet music behind you'), null, seg('mood', o.mood, [['', 'بدون', 'None'], ...moods]))}
    ${chk('intro', T('مقدمة قناتي بأول الفيديو', 'My channel’s intro at the start'), !ready && !(sp.bump || {}).intro)}${chk('outro', T('خاتمة قناتي بآخر الفيديو', 'My channel’s outro at the end'), !ready && !(sp.bump || {}).outro)}
    <button class="btn primary wide" id="smGo" style="margin-top:12px"><svg><use href="#i-magic"/></svg>${T('منتجه عني', 'Edit it for me')}</button><div class="foot">${T('المقطع الأصلي ما يتغير، وزر التراجع يرجّع كل شي بضغطة.', 'The original clip never changes, and Undo brings everything back in one press.')}</div>`;
  body.querySelectorAll('[data-sm]').forEach((g) => { g.onclick = (e) => { const b = e.target.closest('button'); if (!b) return; const k = g.dataset.sm; o[k] = k === 'len' ? +b.dataset.v : b.dataset.v; renderRail(); }; });
  body.querySelectorAll('[data-smc]').forEach((c) => { c.onchange = () => { o[c.dataset.smc] = c.checked; renderRail(); }; });
  body.querySelectorAll('[data-sms]').forEach((c) => { c.onchange = () => { o[c.dataset.sms] = c.value; if (c.dataset.sms === 'style') { const b = (L.find((x) => x.id === c.value) || { p: {} }).p.bump || {}; if (b.intro) o.intro = true; if (b.outro) o.outro = true; } renderRail(); }; });
  body.querySelectorAll('[data-smgo]').forEach((b) => { b.onclick = () => navGo(b.dataset.smgo); });
  $('smGo').onclick = smartGo;
}
