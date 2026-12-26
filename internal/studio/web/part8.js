/* Captions word by word, cutting to the beat, the thumbnail maker and short clips from the best moments.
   It comes before studio.js in the page: nothing here runs until the page is up. */

var S8 = {};

/* ------------------------------------------------------------ captions: the words light up as they are said */
// looks: each one sets the font, colours and what happens to the word being said; size and place stay the user's
const CAP_LOOKS = [
  { id: 'plain', ar: 'عادي', en: 'Plain', style: { font: 'Segoe UI Black', color: '#ffffff', stroke: '#000000', sw: 0.18, box: '', word: '', chunk: 0 } },
  { id: 'yellow', ar: 'كلمة صفرا', en: 'Yellow word', style: { font: 'Cairo', color: '#ffffff', stroke: '#000000', sw: 0.2, box: '', word: 'color', hi: '#ffe11a', chunk: 4 } },
  { id: 'box', ar: 'مربع يمشي', en: 'Moving box', style: { font: 'Alexandria', color: '#ffffff', stroke: '#000000', sw: 0.14, box: '', word: 'box', hi: '#e01426', chunk: 4 } },
  { id: 'pop', ar: 'تنط', en: 'Pop', style: { font: 'Lalezar', color: '#ffffff', stroke: '#000000', sw: 0.2, box: '', word: 'pop', hi: '#7dff3a', chunk: 3 } },
  { id: 'one', ar: 'كلمة كلمة', en: 'One by one', style: { font: 'Lalezar', color: '#ffffff', stroke: '#000000', sw: 0.2, box: '', word: 'pop', hi: '#ffffff', chunk: 1, size: 0.085 } },
  { id: 'karaoke', ar: 'كاريوكي', en: 'Karaoke', style: { font: 'Changa', color: '#ffffff', stroke: '#101030', sw: 0.18, box: '', word: 'fill', hi: '#ffb347', chunk: 5 } },
  { id: 'show', ar: 'تطلع مع الكلام', en: 'As you talk', style: { font: 'Tajawal', color: '#ffffff', stroke: '#000000', sw: 0.18, box: '', word: 'show', hi: '#ffffff', chunk: 5 } },
  { id: 'glow', ar: 'مضيئة', en: 'Glow', style: { font: 'Almarai', color: '#dfe6ff', stroke: '#10061f', sw: 0.12, box: '', word: 'glow', hi: '#ff5cf0', chunk: 4 } },
  { id: 'line', ar: 'خط تحتها', en: 'Underline', style: { font: 'Readex Pro', color: '#ffffff', stroke: '#000000', sw: 0.16, box: '', word: 'line', hi: '#ff2b3f', chunk: 4 } },
  { id: 'dim', ar: 'الباقي خافت', en: 'Others dim', style: { font: 'Cairo', color: '#ffffff', stroke: '#000000', sw: 0.16, box: '', word: 'dim', hi: '#ffffff', chunk: 4 } },
  { id: 'card', ar: 'كرت أسود', en: 'Black card', style: { font: 'IBM Plex Sans Arabic', color: '#ffffff', stroke: '', sw: 0, box: 'rgba(0,0,0,0.78)', word: 'color', hi: '#3fe0ff', chunk: 5 } },
  { id: 'white', ar: 'كرت أبيض', en: 'White card', style: { font: 'Alexandria', color: '#15151b', stroke: '', sw: 0, box: 'rgba(255,255,255,0.94)', word: 'box', hi: '#ffd21a', chunk: 4 } },
  { id: 'comic', ar: 'كوميك', en: 'Comic', style: { font: 'Baloo Bhaijaan 2', color: '#ffe11a', stroke: '#1a0a00', sw: 0.24, box: '', word: 'pop', hi: '#ff3b3b', chunk: 3 } },
  { id: 'purple', ar: 'مربع بنفسجي', en: 'Purple box', style: { font: 'Fustat', color: '#ffffff', stroke: '#120022', sw: 0.14, box: '', word: 'box', hi: '#8b3dff', chunk: 3 } },
];
const CAP_WORDS = [['', 'بدون', 'None'], ['color', 'تتلون', 'Changes colour'], ['box', 'مربع وراها', 'Box behind it'], ['pop', 'تكبر وتنط', 'Pops'], ['fill', 'تتعبى (كاريوكي)', 'Fills up (karaoke)'], ['show', 'تطلع وقت ما تنقال', 'Appears when said'], ['glow', 'تضوي', 'Glows'], ['line', 'خط تحتها', 'Underline'], ['dim', 'الباقي يخفت', 'Others dim']];
const CAP_STAGE = 1 / 30;

const wordsOf = (t) => (t || '').trim().split(/\s+/).filter(Boolean);
// each word of a line with the moment it starts; when that is not known the line's time is shared by length
function capWords(l) {
  const w = wordsOf(l.text), len = l.to - l.from;
  if (l.w && l.w.length === w.length) return w.map((t, i) => ({ t, a: l.from + clamp(l.w[i], 0, len) }));
  const k = w.map((t) => [...t].length + 1.5), tot = k.reduce((a, b) => a + b, 0) || 1; let s = 0;
  return w.map((t, i) => { const a = l.from + s / tot * len * 0.96; s += k[i]; return { t, a }; });
}
// what a line shows over its time: [{from, to, words, wi (the word being said, -1 = none), stage}]
function capStates(l, st) {
  const all = capWords(l), n = st.chunk > 0 ? st.chunk : all.length || 1, out = [];
  if (!all.length) return out;
  const parts = []; for (let i = 0; i < all.length; i += n) parts.push(all.slice(i, i + n));
  if (n > 2 && parts.length > 1 && parts[parts.length - 1].length === 1) { const x = parts.pop(); parts[parts.length - 1].push(...x); } // no word alone at the end
  parts.forEach((p, i) => {
    const from = i ? p[0].a : l.from, to = i < parts.length - 1 ? parts[i + 1][0].a : l.to, words = p.map((x) => x.t);
    if (to - from < 0.005) return;
    if (!st.word) { out.push({ from, to, words, wi: -1, stage: 2 }); return; }
    p.forEach((x, k) => {
      const a = k ? Math.max(from, x.a) : from, b = k < p.length - 1 ? Math.max(a, Math.min(to, p[k + 1].a)) : to;
      if (b - a < 0.005) return;
      if (st.word === 'pop' && b - a > CAP_STAGE * 3) { out.push({ from: a, to: a + CAP_STAGE, words, wi: k, stage: 0 }, { from: a + CAP_STAGE, to: a + CAP_STAGE * 2, words, wi: k, stage: 1 }, { from: a + CAP_STAGE * 2, to: b, words, wi: k, stage: 2 }); }
      else out.push({ from: a, to: b, words, wi: k, stage: 2 });
    });
  });
  return out;
}
const capKey = (s) => s.words.join(' ') + '|' + s.wi + '|' + s.stage;
const inkOn = (h) => { const n = parseInt((h || '#000000').slice(1), 16); return ((n >> 16) * 0.299 + ((n >> 8) & 255) * 0.587 + (n & 255) * 0.114) > 150 ? '#101010' : '#ffffff'; };
// one picture of the captions, OW wide
function drawCaption(state, st, OW, OH, boxH) {
  const size = st.size * OH, c = document.createElement('canvas'); c.width = OW; c.height = boxH;
  const x = c.getContext('2d'), rtl = hasArabic(state.words.join(' ')); needFont(st.font);
  x.font = `800 ${size}px "${st.font}", "Segoe UI", Tahoma, sans-serif`; x.textAlign = 'center'; x.textBaseline = 'middle'; x.lineJoin = 'round'; x.direction = rtl ? 'rtl' : 'ltr';
  const sp = Math.max(x.measureText(' ').width, size * 0.2) * (st.word === 'box' ? 1.35 : 1), W = state.words.map((t) => x.measureText(t).width), rows = [[]]; let w = 0;
  W.forEach((q, i) => { if (rows[rows.length - 1].length && w + sp + q > OW * 0.86 && rows.length < 2) { rows.push([]); w = 0; } rows[rows.length - 1].push(i); w += (w ? sp : 0) + q; });
  const wide = rows.map((r) => r.reduce((n, i) => n + W[i], 0) + sp * (r.length - 1)), k = Math.min(1, OW * 0.96 / Math.max(...wide)), lh = size * 1.25, y0 = boxH / 2 - (rows.length - 1) * lh / 2;
  x.translate(OW / 2, 0); if (k < 1) { x.translate(0, boxH / 2); x.scale(k, k); x.translate(0, -boxH / 2); }
  if (st.box) { const m = Math.max(...wide); x.fillStyle = st.box; roundRect(x, -m / 2 - size * 0.4, y0 - lh / 2 - size * 0.15, m + size * 0.8, lh * rows.length + size * 0.3, size * 0.25); x.fill(); }
  const spots = [];
  rows.forEach((r, j) => { let p = (rtl ? 1 : -1) * wide[j] / 2; for (const i of r) { const d = (rtl ? -1 : 1) * W[i]; spots[i] = [p + d / 2, y0 + j * lh]; p += d + (rtl ? -sp : sp); } });
  const mode = st.word || '', hi = st.hi || '#ffe11a';
  const word = (i) => {
    const on = i === state.wi, said = state.wi >= 0 && i <= state.wi, [px, py] = spots[i];
    if (mode === 'show' && !said) return;
    x.save(); x.translate(px, py);
    if (mode === 'dim' && state.wi >= 0 && !on) x.globalAlpha = 0.42;
    if (mode === 'pop' && on) { const s = [0.86, 1.2, 1.12][state.stage]; x.scale(s, s); }
    if (mode === 'box' && on) { x.fillStyle = hi; roundRect(x, -W[i] / 2 - size * 0.17, -size * 0.6, W[i] + size * 0.34, size * 1.2, size * 0.22); x.fill(); }
    if (mode === 'line' && on) { x.fillStyle = hi; roundRect(x, -W[i] / 2, size * 0.47, W[i], size * 0.13, size * 0.06); x.fill(); }
    const lit = (on && ['color', 'pop', 'glow'].includes(mode)) || (mode === 'fill' && said) || (mode === 'show' && on), boxed = mode === 'box' && on;
    if (mode === 'glow' && on) { x.save(); x.shadowColor = hi; x.shadowBlur = size * 0.5; x.fillStyle = hi; x.fillText(state.words[i], 0, 0); x.fillText(state.words[i], 0, 0); x.restore(); }
    if (st.sw && st.stroke && !boxed) { x.lineWidth = st.sw * size; x.strokeStyle = st.stroke; x.strokeText(state.words[i], 0, 0); }
    x.fillStyle = boxed ? inkOn(hi) : lit ? hi : st.color; x.fillText(state.words[i], 0, 0);
    x.restore();
  };
  state.words.forEach((_, i) => { if (i !== state.wi) word(i); }); if (state.wi >= 0) word(state.wi); // the word being said goes on top
  return c;
}
// a line's times changed: the words stay at their moments when its start moves
function capSetFrom(l, from, w0, from0) { if (w0) l.w = w0.map((v) => Math.round(Math.max(0, v + from0 - from) * 1000) / 1000); l.from = from; }
function capSetText(l, text) { if (wordsOf(text).length !== wordsOf(l.text).length) delete l.w; l.text = text; }
function capAddLine() {
  const L = S.P.captions.lines, a = Math.round(S.t * 100) / 100;
  if (L.some((l) => a >= l.from - 0.05 && a < l.to)) { toast(T('فيه سطر هني. حرّك المؤشر لمكان فاضي.', 'There is a line here. Move the playhead to an empty place.')); return; }
  const nx = L.find((l) => l.from > a), to = Math.min(outDur(), nx ? nx.from : Infinity, a + 2.5);
  if (to - a < 0.3) { toast(T('المكان ضيق هني. حرّك المؤشر.', 'There is too little room here. Move the playhead.')); return; }
  const l = { from: a, to: Math.round(to * 100) / 100, text: T('اكتب الكلام هني', 'Type the words here') };
  commit(() => { L.push(l); L.sort((p, q) => p.from - q.from); S.P.captions.on = true; }); const i = S.P.captions.lines.findIndex((p) => p.from === l.from); select('cap', null, i);
  setTimeout(() => { const ta = $('insp').querySelector(`[data-cline="${i}"]`); if (ta) { ta.scrollIntoView({ block: 'center' }); ta.focus(); ta.select(); } }, 30);
}
// the cards with the looks: they play while the mouse is on them
function capLookCards() {
  const cur = capStyle();
  const same = (s) => ['font', 'color', 'word', 'hi', 'box', 'chunk'].every((k) => (cur[k] || '') === (s[k] || ''));
  return `<div class="cap-looks">${CAP_LOOKS.map((q) => `<button data-caplook="${q.id}" class="${same(q.style) ? 'on' : ''}"><canvas width="264" height="96"></canvas><span>${T(q.ar, q.en)}</span></button>`).join('')}</div>`;
}
let capRun = null;
function bindCapLooks(box) {
  const text = T('هذا شكل الكلام', 'This is the look');
  box.querySelectorAll('[data-caplook]').forEach((b) => {
    const q = CAP_LOOKS.find((z) => z.id === b.dataset.caplook), cv = b.querySelector('canvas'), st = { ...CAP_STYLE, ...q.style, size: q.style.chunk === 1 ? 0.42 : q.style.word === 'box' ? 0.25 : 0.29 };
    const list = capStates({ from: 0, to: 2, text }, st), show = (t) => { const s = list.find((z) => t >= z.from && t < z.to) || list[0], x = cv.getContext('2d'); x.clearRect(0, 0, 264, 96); x.drawImage(drawCaption(s, st, 264, 96, 96), 0, 0); };
    show(0.9); needFont(q.style.font).then(() => { if (cv.isConnected && !(capRun && capRun.cv === cv)) show(0.9); });
    b.onmouseenter = b.onfocus = () => { const run = capRun = { cv }, t0 = performance.now(), step = () => { if (capRun !== run || !cv.isConnected) return; show(((performance.now() - t0) / 1000) % 2); requestAnimationFrame(step); }; step(); };
    b.onmouseleave = b.onblur = () => { capRun = null; show(0.9); };
    b.onclick = () => commit(() => { const c = capStyle(), size = q.style.size || (c.size > 0.08 && c.chunk === 1 ? CAP_STYLE.size : c.size); S.P.captions.style = { ...CAP_STYLE, ...q.style, size, pos: c.pos }; S.P.captions.on = true; }, T('غيرت شكل الترجمة', 'Changed the captions look'));
  });
}

/* ------------------------------------------------------------ the beat of a song */
S8.beats = {};
function askBeats(a) {
  const k = a.file.toLowerCase(); if (S8.beats[k]) return;
  S8.beats[k] = { busy: true }; call('stBeats', a.file).catch(() => onBeats({ file: a.file, error: true }));
}
function onBeats(d) {
  const k = d.file.toLowerCase(), ok = d.info && (d.info.beats || []).length > 3; S8.beats[k] = ok ? d.info : { none: true };
  if (!ok) { commit(() => S.P.audio.forEach((a) => { if (a.file.toLowerCase() === k) delete a.beat; })); toast(T('ما لقينا دقة واضحة بهالصوت. جرّب موسيقى فيها إيقاع.', "We didn't find a clear beat in this sound. Try music with a rhythm."), 'err'); return; }
  renderTimeline(); renderInspector();
}
// a song's beats on the final video: [{t, strong}]
function beatsOf(a) {
  if (a.beat) askBeats(a);
  const B = S8.beats[(a.file || '').toLowerCase()]; if (!a.beat || !B || !B.beats) return [];
  let L = B.beats.map((t, i) => ({ t, s: (i - B.down + 400) % 4 === 0 }));
  if (a.beat === 2) L = L.flatMap((b, i) => (i + 1 < L.length ? [b, { t: (b.t + L[i + 1].t) / 2, s: false }] : [b]));
  if (a.beat === 0.5) L = L.filter((_, i) => (i - B.down + 400) % 2 === 0).map((b, i, all) => ({ t: b.t, s: (i - all.findIndex((z) => z.s) + 400) % 4 === 0 }));
  return L.filter((b) => b.t >= a.in - 0.005 && b.t <= a.in + a.len).map((b) => ({ t: a.start + b.t - a.in, s: b.s }));
}
// every nth beat, counted from a strong one
function beatSteps(a, n) { const L = beatsOf(a), k = Math.max(0, L.findIndex((b) => b.s)); return L.filter((_, i) => (i - k + 4000) % n === 0).map((b) => b.t); }
const beatMarks = (a) => { const L = beatsOf(a), few = L.length > 1 && (L[1].t - L[0].t) * S.px < 6; return L.filter((b) => b.s || !few).map((b) => `<i class="bt${b.s ? ' s' : ''}" style="left:${(b.t - a.start) * S.px}px"></i>`).join(''); };
S8.every = 2; S8.montage = 30;
function beatPanel(a) {
  const B = S8.beats[(a.file || '').toLowerCase()] || {};
  if (!a.beat) return `<div class="hr"></div><div class="lbl">${T('القص على دقة الموسيقى', 'Cutting to the beat')}</div><button class="btn small" id="btFind"><svg><use href="#i-music"/></svg>${T('طلّع دقات الموسيقى', 'Find the beat')}</button><div class="foot">${T('تطلع الدقات على الصوت، والقطع تلزق عليها لما تحركها.', 'The beats show on the sound, and pieces stick to them when you move them.')}</div>`;
  if (!B.beats) return `<div class="hr"></div><div class="foot">${T('نسمع الموسيقى...', 'Listening to the music...')}</div>`;
  return `<div class="hr"></div><div class="lbl">${T('القص على دقة الموسيقى', 'Cutting to the beat')} <span class="dim" translate="no">${Math.round(B.bpm * a.beat)} BPM</span></div>
    ${fld(T('سرعة الدقات', 'Beat speed'), null, `<div class="seg" id="btMul">${[[0.5, 'أبطأ', 'Slower'], [1, 'عادي', 'Normal'], [2, 'أسرع', 'Faster']].map(([v, ar, en]) => `<button data-v="${v}" class="${a.beat === v ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`)}
    ${fld(T('يقص كل', 'A cut every'), null, `<div class="seg" id="btEvery">${[[1, 'دقة', '1 beat'], [2, 'دقتين', '2 beats'], [4, '4 دقات', '4 beats'], [8, '8 دقات', '8 beats']].map(([v, ar, en]) => `<button data-v="${v}" class="${S8.every === v ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`)}
    <button class="btn small wide" id="btFit">${T('رتّب القطع على الدقات', 'Fit the pieces to the beats')}</button><div class="foot">${T('يمد أو يقصر نهاية كل قطعة شوي عشان القص يطيح على الدقة.', 'Makes the end of each piece a little longer or shorter so the cuts land on beats.')}</div>
    <button class="btn small wide" id="btZoom">${T('زوم مع الدقات', 'Zoom on the beats')}</button><div class="foot">${T('يقص الفيديو على الدقات، قطعة قريبة وقطعة عادية.', 'Cuts the video on the beats: one piece closer, one normal.')}</div>
    <button class="btn small wide" id="btMont">${T('سوّ مونتاج من أحمى اللحظات', 'Make a montage of the best moments')}</button>
    ${fld(T('طول المونتاج', 'Montage length'), S8.montage + 's', `<input type="range" id="btLen" data-unit="s" min="10" max="120" step="5" value="${S8.montage}">`)}
    <button class="btn small ghost" id="btOff">${T('اخف الدقات', 'Hide the beats')}</button>`;
}
function bindBeat(box, a) {
  const q = (id) => box.querySelector('#' + id), seg = (id, f) => { if (q(id)) q(id).onclick = (e) => { const b = e.target.closest('button'); if (b) f(+b.dataset.v); }; };
  if (q('btFind')) q('btFind').onclick = () => { commit(() => { a.beat = 1; }, T('طلعت دقات الموسيقى', 'Found the beat')); askBeats(a); };
  seg('btMul', (v) => commit(() => { a.beat = v; })); seg('btEvery', (v) => { S8.every = v; renderInspector(); });
  if (q('btLen')) q('btLen').onchange = () => { S8.montage = +q('btLen').value; q('btLen').closest('.fld').querySelector('label b').textContent = S8.montage + 's'; };
  if (q('btFit')) q('btFit').onclick = () => beatFit(a); if (q('btZoom')) q('btZoom').onclick = () => beatZoom(a); if (q('btMont')) q('btMont').onclick = () => beatMontage(a);
  if (q('btOff')) q('btOff').onclick = () => commit(() => { delete a.beat; });
}
const srcLen = (s) => (s.src ? (mediaOf(s.src) || {}).len || 0 : S.clip.duration);
function beatFit(a) {
  const T0 = beatSteps(a, S8.every), segs = S.P.segments; let n = 0;
  if (segs.length < 2) { toast(T('الفيديو قطعة وحدة. قصه أول، أو جرّب «زوم مع الدقات».', 'The video is one piece. Split it first, or try “Zoom on the beats”.')); return; }
  commit(() => {
    let at = 0;
    segs.forEach((s, i) => {
      at += s.gap || 0; if (i && s.trans) at -= s.trans.dur;
      const end = at + segDur(s), max = at + (srcLen(s) - s.in) / s.speed;
      let best = null; for (const t of T0) if (t > at + 0.3 && t <= max + 1e-6 && (best == null || Math.abs(t - end) < Math.abs(best - end))) best = t;
      if (best != null && Math.abs(best - end) < 4) { if (Math.abs(best - end) > 0.005) n++; s.out = s.in + (best - at) * s.speed; }
      at += segDur(s);
    });
  }, T('رتبت القطع على الدقات', 'Fitted the pieces to the beats'));
  toast(n ? T(`تعدلت ${n} قطعة على الدقات ✓`, `${n} pieces now end on a beat ✓`) : T('القطع أصلاً على الدقات ✓', 'The pieces are already on the beats ✓'));
}
function beatZoom(a) {
  const pts = beatSteps(a, S8.every).filter((t) => t < outDur() - 0.1); let n = 0;
  if (pts.length > 160) { toast(T('الدقات وايد. اختار «كل 4 دقات» أو أكثر.', 'Too many beats. Pick “every 4 beats” or more.')); return; }
  commit(() => {
    for (const t of pts) {
      const L = locate(t), s = S.P.segments[L.i]; if (!s || L.gap || hasKeys(s)) continue;
      const nx = S.P.segments[L.i + 1]; if (nx && nx.trans && t >= starts()[L.i + 1]) continue;
      if (L.src - s.in >= 0.12 * s.speed && s.out - L.src >= 0.12 * s.speed) splitSeg(s, L.src);
    }
    const st = starts(), lo = pts[0] - 0.02, hi = pts[pts.length - 1] + 0.02; let k = 0;
    S.P.segments.forEach((s, i) => { if (st[i] < lo || st[i] > hi || hasKeys(s)) return; if (k++ % 2 === 0) { s.look = { ...(s.look || {}) }; s.look.scale = Math.min(5, (s.look.scale || 1) * 1.16); n++; } });
  }, T('حطيت زوم مع الدقات', 'Added zoom on the beats'));
  toast(n ? T(`صار الزوم مع ${pts.length} دقة ✓`, `Zoom on ${pts.length} beats ✓`) : T('ما فيه فيديو تحت الموسيقى.', 'There is no video under the music.'));
}
function beatMontage(a) {
  const B = S8.beats[a.file.toLowerCase()], keepA = { ...a, start: 0, len: Math.max(0, B.len - a.in) }, P0 = S.P; let pts;
  { const real = { ...keepA }; pts = [0, ...beatSteps(real, S8.every).filter((t) => t > 0.35)]; }
  const stop = pts.findIndex((t) => t >= S8.montage); if (stop > 0) pts = pts.slice(0, stop + 1);
  const lens = pts.slice(1).map((t, i) => t - pts[i]), big = Math.max(...lens, 0.4);
  const M = findMoments({ len: big, count: lens.length, pad: 0.15 });
  if (!lens.length || !M.length) { toast(T('المقطع قصير أو صوته ما وصل بعد. جرّب بعد شوي.', 'The clip is short, or its sound is not ready yet. Try again shortly.')); return; }
  M.sort((p, q) => p.from - q.from); const caps = capSource();
  commit(() => {
    S.P.segments = M.slice(0, lens.length).map((m, i) => { const f = clamp(m.peak - lens[i] * 0.55, 0, S.clip.duration - lens[i]); return { id: uid('s'), in: f, out: f + lens[i], speed: 1 }; });
    const tot = lens.slice(0, S.P.segments.length).reduce((x, y) => x + y, 0), me = S.P.audio.find((x) => x.id === a.id);
    me.start = 0; me.len = Math.min(keepA.len, tot); me.fade_in = 0; me.fade_out = Math.min(1.5, tot / 4); delete me.link; if (me.volume < 60) me.volume = 80;
    S.P.audio = S.P.audio.filter((x) => x.id === a.id || !x.link);
    S.P.captions.lines = capsFor(caps);
  }, T('سويت مونتاج على الدقة', 'Made a montage to the beat'));
  seek(0); toast(T(`مونتاج من ${S.P.segments.length} لقطة على الدقة ✓ إذا ما عجبك اضغط تراجع.`, `A montage of ${S.P.segments.length} shots on the beat ✓ Undo if you don't like it.`));
}

/* ------------------------------------------------------------ the best moments, from the sound and the owner's markers */
// o: len (seconds), count, pad (space between two). Gives [{from, to, peak, score 0-100, why}]
function findMoments(o) {
  const D = S.clip.duration, hop = 0.5, n = Math.floor(D / hop); if (n < 2) return [];
  const sc = new Float64Array(n), parts = {}; let any = false;
  S.P.tracks.forEach((t, k) => {
    const w = S.waves[k]; if (!w || !w.length) return; any = true;
    const kind = ['mic', 'game', 'voice'].includes(t.kind) ? t.kind : 'game', L = new Float64Array(n);
    for (let i = 0; i < n; i++) { let m = 0, s = 0, c = 0; for (let j = Math.floor(i * hop * 50); j < (i + 1) * hop * 50; j++) { const v = Math.pow((w[j] || 0) / 255, 2); m = Math.max(m, v); s += v; c++; } L[i] = 20 * Math.log10(Math.max(1e-3, m * 0.5 + s / Math.max(1, c) * 1.2)); }
    const sorted = [...L].sort((a, b) => a - b), p50 = Math.max(-50, sorted[Math.floor(n * 0.5)]), p97 = sorted[Math.floor(n * 0.97)], span = Math.max(6, p97 - p50), wt = { mic: 1.3, game: 0.9, voice: 0.9 }[kind], me = parts[kind] = parts[kind] || new Float64Array(n);
    if (p97 < -42) return; // an empty track
    for (let i = 0; i < n; i++) { const z = clamp((L[i] - p50) / span, 0, 1.4); let b = 0, c = 0; for (let j = Math.max(0, i - 8); j < i; j++) { b += clamp((L[j] - p50) / span, 0, 1.4); c++; } const v = wt * (z * z + 0.6 * Math.max(0, z - (c ? b / c : z))); sc[i] += v; me[i] += v; }
  });
  const marks = [...new Set([...(S.clip.markers || [])])];
  for (const m of marks) for (let i = Math.max(0, Math.floor((m - 7) / hop)); i < Math.min(n, (m + 1) / hop); i++) { const v = 2.6 * Math.exp(-Math.pow((i * hop - (m - 2)) / 2.5, 2)); sc[i] += v; (parts.mark = parts.mark || new Float64Array(n))[i] += v; }
  if (!any && !marks.length) return [];
  const sm = sc.map((_, i) => { let s = 0, c = 0; for (let j = Math.max(0, i - 2); j <= Math.min(n - 1, i + 2); j++) { const q = 3 - Math.abs(i - j); s += sc[j] * q; c += q; } return s / c; });
  const len = Math.min(o.len, D), free = [...sm.keys()].sort((a, b) => sm[b] - sm[a]), out = [], top = sm[free[0]] || 1;
  for (const i of free) {
    if (out.length >= o.count) break; if (sm[i] <= 0.02) break;
    const peak = (i + 0.5) * hop, from = clamp(peak - len * 0.62, 0, D - len), to = from + len;
    if (out.some((m) => from < m.to + (o.pad || 0) && to > m.from - (o.pad || 0))) continue;
    const at = (k) => (parts[k] ? parts[k][i] : 0), why = ['mark', 'mic', 'voice', 'game'].filter((k) => at(k) > 0.35 && at(k) >= sm[i] * 0.22);
    out.push({ from, to, peak, score: Math.round(clamp(sm[i] / top, 0, 1) * 100), why });
  }
  return out;
}
// moves a moment's ends to where nobody is in the middle of a word
function softEnds(m) {
  const k = S.P.tracks.findIndex((t) => t.kind === 'mic'), w = S.waves[k]; if (!w) return m;
  const quiet = (t, r) => { let best = t, bv = Infinity; for (let q = Math.max(0, t - r); q <= Math.min(S.clip.duration, t + r); q += 0.05) { let v = 0; for (let j = Math.floor((q - 0.12) * 50); j <= (q + 0.12) * 50; j++) v = Math.max(v, w[j] || 0); v += Math.abs(q - t) * 6; if (v < bv) { bv = v; best = q; } } return best; };
  const a = quiet(m.from, 1.2), b = quiet(m.to, 1.4); if (b - a > 3 && a < m.peak && b > m.peak) { m.from = Math.round(a * 100) / 100; m.to = Math.round(b * 100) / 100; } return m;
}
// the captions in the opened clip's own time
function capSource() {
  const L0 = (S.P.captions.lines || []).map((l) => { const L = locate(l.from + 0.001), s = S.P.segments[L.i]; if (!s || s.src || L.gap) return null; const o = { from: L.src, to: L.src + (l.to - l.from) * s.speed, text: l.text }; if (l.w) o.w = l.w.map((v) => v * s.speed); return o; }).filter(Boolean);
  // what was said in parts that are not on the timeline comes from the last writing
  const more = (S8.capSrc || []).filter((l) => !L0.length || toOutput((l.from + l.to) / 2) < 0);
  return [...L0, ...more].sort((p, q) => p.from - q.from);
}
// those captions on the pieces of the project as it is now
function capsFor(src, P = S.P) {
  const keepP = S.P, out = []; S.P = P;
  try {
    const st = starts();
    S.P.segments.forEach((s, i) => { if (s.src) return; for (const l of src) { const a = Math.max(l.from, s.in), b = Math.min(l.to, s.out); if (b - a < 0.25 || (b - a) < (l.to - l.from) * 0.4) continue; const at = (t) => st[i] + (t - s.in) / s.speed, c = { from: at(a), to: at(b), text: l.text }; if (l.w) c.w = l.w.map((v) => Math.max(0, (l.from + v - a) / s.speed)); out.push(c); } });
  } finally { S.P = keepP; }
  out.sort((a, b) => a.from - b.from); out.forEach((c, i) => { if (i && c.from < out[i - 1].to) out[i - 1].to = c.from; }); return out.filter((c) => c.to - c.from > 0.1);
}

/* ------------------------------------------------------------ short clips */
S8.sh = { len: 30, count: 5, tall: true, caps: true, list: null, sel: new Set(), play: null, look: 'beast' };
const WHY = { mark: ['علّمتها أنت', 'You marked it'], mic: ['حماس بصوتك', 'You got loud'], voice: ['حماس الشباب', 'Friends got loud'], game: ['صوت اللعبة قوي', 'Loud game'] };
function renderShorts(body) { renderShorts0(body); shortsSide(); }
function renderShorts0(body) {
  const q = S8.sh, V = S.P.vertical, n = q.list ? q.list.filter((m) => q.sel.has(m.id)).length : 0;
  const seg = (id, cur, L) => `<div class="seg wrap" id="${id}">${L.map(([v, ar, en]) => `<button data-v="${v}" class="${String(cur) === String(v) ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`;
  body.innerHTML = `<h4>${T('البرنامج يسمع المقطع ويطلع أحمى اللحظات، وتحفظها مقاطع قصيرة', 'The program listens to the clip, finds the best moments, and saves them as short clips')}</h4>
    ${fld(T('طول كل مقطع', 'Length of each'), null, seg('shLen', q.len, [[15, '15 ثانية', '15s'], [30, '30 ثانية', '30s'], [45, '45 ثانية', '45s'], [60, 'دقيقة', '60s']]))}
    ${fld(T('كم مقطع', 'How many'), null, seg('shN', q.count, [[3, '3', '3'], [5, '5', '5'], [8, '8', '8'], [12, '12', '12']]))}
    ${fld(T('الشكل', 'Shape'), null, seg('shTall', q.tall ? 1 : 0, [[1, 'طولي للجوال', 'Upright for phones'], [0, 'عرضي', 'Wide']]))}
    ${q.tall ? fld(T('ترتيب الشاشة', 'Layout'), null, seg('shLay', V.layout === 'split' && !V.cam ? 'blur' : V.layout, [['split', 'الكاميرا فوق', 'Camera on top'], ['crop', 'اللعب بس', 'Game only'], ['blur', 'كامل بخلفية', 'Whole picture']])) : ''}
    <label class="chk"><input type="checkbox" id="shCaps" ${q.caps ? 'checked' : ''}> ${T('اكتب الكلام عليها (ترجمة كلمة كلمة)', 'Put the words on them (word by word)')}</label>
    <button class="btn primary" id="shFind" style="width:100%;margin:8px 0 10px"><svg><use href="#i-magic"/></svg>${q.list ? T('دوّر من جديد', 'Look again') : T('دوّر اللحظات', 'Find the moments')}</button>
    ${q.list ? (q.list.length ? `<div class="sh-list">${q.list.map((m, i) => `<div class="sh${q.sel.has(m.id) ? ' on' : ''}" data-sh="${m.id}">
      <div class="row"><input type="checkbox" data-shon="${m.id}" ${q.sel.has(m.id) ? 'checked' : ''} aria-label="${T('احفظه', 'Save it')}"><b>${T('لحظة', 'Moment')} <span translate="no">${i + 1}</span></b><span class="dim" dir="ltr" translate="no">${fmt(m.from, false)} → ${fmt(m.to, false)}</span><span class="spacer"></span><span class="sh-sc" title="${T('قوة اللحظة', 'How strong it is')}" translate="no">${m.score}</span></div>
      <div class="row wrap">${m.why.map((w) => `<span class="tag">${T(...WHY[w])}</span>`).join('')}</div>
      <input type="text" data-shtitle="${m.id}" dir="auto" maxlength="60" value="${esc(m.title || '')}" placeholder="${T('عنوان يطلع فوق (اختياري)', 'A title at the top (optional)')}">
      <div class="row wrap"><button class="btn small" data-shplay="${m.id}"><svg><use href="#i-play"/></svg>${T('شوفها', 'Watch')}</button>
        <span class="sh-nudge" dir="ltr"><button data-shn="${m.id},from,-1" title="${T('ابدأ قبل بثانية', 'Start 1s earlier')}">−</button><i>${T('البداية', 'Start')}</i><button data-shn="${m.id},from,1" title="${T('ابدأ بعد بثانية', 'Start 1s later')}">+</button></span>
        <span class="sh-nudge" dir="ltr"><button data-shn="${m.id},to,-1" title="${T('اخلص قبل بثانية', 'End 1s earlier')}">−</button><i>${T('النهاية', 'End')}</i><button data-shn="${m.id},to,1" title="${T('اخلص بعد بثانية', 'End 1s later')}">+</button></span>
        <button class="btn small ghost" data-shopen="${m.id}">${T('عدّلها بالمونتاج', 'Edit it in the studio')}</button></div></div>`).join('')}</div>
      <button class="btn primary" id="shSave" style="width:100%" ${n ? '' : 'disabled'}>${n ? T(`احفظ ${n === 1 ? 'مقطع واحد' : n === 2 ? 'مقطعين' : n + ' مقاطع'}`, `Save ${n} clip${n > 1 ? 's' : ''}`) : T('اختار مقطع واحد على الأقل', 'Pick at least one')}</button>`
      : `<div class="foot">${T('ما لقينا لحظات حماسية: الصوت هادي طول المقطع، أو لسا ما تجهز. جرّب بعد شوي.', 'No exciting moments found: the sound is calm all through, or is not ready yet. Try again shortly.')}</div>`) : ''}`;
  const el = (id) => body.querySelector('#' + id), pick = (id, f) => { if (el(id)) el(id).onclick = (e) => { const b = e.target.closest('button'); if (b) { f(b.dataset.v); renderShorts(body); } }; };
  pick('shLen', (v) => { q.len = +v; q.list = null; }); pick('shN', (v) => { q.count = +v; q.list = null; }); pick('shTall', (v) => { q.tall = v === '1'; });
  pick('shLay', (v) => { if (v === 'split' && !V.cam) { toast(T('حدد مكان الكاميرا أول: من «أدوات» ثم «حدد الكاميرا».', 'Mark the camera first: “Tools”, then “Mark the camera”.')); return; } commit(() => { V.layout = v; if (!V.game) V.game = { x: Math.round(S.clip.w / 4), y: 0, w: Math.round(S.clip.w / 2), h: S.clip.h }; }); });
  el('shCaps').onchange = (e) => { q.caps = e.target.checked; };
  el('shFind').onclick = () => { q.list = findMoments({ len: q.len, count: q.count, pad: 1 }).map(softEnds).map((m) => ({ ...m, id: uid('m') })); q.sel = new Set(q.list.map((m) => m.id)); renderShorts(body); };
  if (el('shSave')) el('shSave').onclick = () => shortsSave();
  const of = (id) => q.list.find((m) => m.id === id);
  body.querySelectorAll('[data-shon]').forEach((b) => { b.onchange = () => { if (b.checked) q.sel.add(b.dataset.shon); else q.sel.delete(b.dataset.shon); renderShorts(body); }; });
  body.querySelectorAll('[data-shtitle]').forEach((b) => { b.oninput = () => { of(b.dataset.shtitle).title = b.value; }; });
  body.querySelectorAll('[data-shplay]').forEach((b) => { b.onclick = () => shortPlay(of(b.dataset.shplay)); });
  body.querySelectorAll('[data-shn]').forEach((b) => { b.onclick = () => { const [id, k, d] = b.dataset.shn.split(','), m = of(id), v = clamp(m[k] + +d, 0, S.clip.duration); if (k === 'from' ? m.to - v < 2 : v - m.from < 2) return; m[k] = v; const y = body.scrollTop; renderShorts(body); body.scrollTop = y; const o = toOutput(k === 'from' ? v : v - 0.05); if (o >= 0) seek(o); }; });
  body.querySelectorAll('[data-shopen]').forEach((b) => { b.onclick = () => shortOpen(of(b.dataset.shopen)); });
}
function shortPlay(m) {
  const a = toOutput(m.from), b = toOutput(m.to - 0.02); if (a < 0) { toast(T('هاللحظة مقصوصة من الخط الزمني، بس تنحفظ عادي.', 'This moment is cut from the timeline, but it can still be saved.')); return; }
  if (S.playing) pause(); seek(a); play(); const run = S8.sh.play = {};
  const step = () => { if (S8.sh.play !== run || !S.playing) return; if (S.t >= (b >= 0 ? b : outDur()) || S.t < a - 0.5) { pause(); return; } requestAnimationFrame(step); }; requestAnimationFrame(step);
}
// a project with just one moment
function shortProject(m) {
  const q = S8.sh, P = JSON.parse(JSON.stringify(S.P)), first = S.P.segments.find((s) => !s.src && m.peak >= s.in && m.peak < s.out) || {}, d = m.to - m.from;
  const seg = { id: uid('s'), in: m.from, out: m.to, speed: 1 }; if (first.color) seg.color = JSON.parse(JSON.stringify(first.color)); if (first.key) seg.key = { ...first.key };
  P.segments = [seg]; P.audio = []; P.markers = []; P.vtracks = []; P.fade = { in: 0, out: 0 }; P.overlays = []; delete P.thumb;
  P.zoom.regions = P.zoom.regions.filter((r) => r.to > m.from && r.from < m.to); P.vertical.on = q.tall; if (P.vertical.layout === 'split' && !P.vertical.cam) P.vertical.layout = 'blur';
  if (q.tall && !P.vertical.game) P.vertical.game = { x: Math.round(S.clip.w / 4), y: 0, w: Math.round(S.clip.w / 2), h: S.clip.h };
  P.overlays = coversFor(m, P, !!S.P.vertical.on); // what is hidden stays hidden
  if ((m.title || '').trim()) { const t = TEMPLATES.find((x) => x.id === q.look) || TEMPLATES[0]; P.overlays.push({ id: uid('o'), kind: 'text', text: titleLines(m.title.trim(), q.tall ? 16 : 30), start: 0, end: Math.min(d, 4), x: 0.5, y: q.tall ? 0.15 : 0.14, rot: 0, in: 'pop', out: 'fade', style: { ...t.style, size: q.tall ? 0.042 : 0.085 } }); }
  const st = P.captions.style || {}; if (!P.captions.lines.length && !st.word) P.captions.style = { ...CAP_STYLE, ...CAP_LOOKS[2].style, size: q.tall ? 0.034 : 0.055, pos: q.tall ? 0.72 : 0.84 };
  else if (q.tall && !S.P.vertical.on) P.captions.style = { ...CAP_STYLE, ...st, size: (st.size || CAP_STYLE.size) * 0.62, pos: 0.72 };
  P.captions.on = q.caps; P.captions.lines = q.caps ? capsFor(capSource(), P) : []; return P;
}
function titleLines(t, n) { const L = ['']; for (const w of wordsOf(t)) { const c = L[L.length - 1]; if (c && (c + ' ' + w).length > n) L.push(w); else L[L.length - 1] = c ? c + ' ' + w : w; } return L.join('\n'); }
function shortOpen(m) {
  const P = shortProject(m); commit(() => { P.media = S.P.media; P.audio_tracks = S.P.audio_tracks; P.rows = S.P.rows; P.thumb = S.P.thumb; S.P = P; if (!P.thumb) delete P.thumb; }, T('فتحت لحظة بالمونتاج', 'Opened a moment in the studio'));
  document.querySelectorAll('#aspectSeg button').forEach((b) => b.classList.toggle('on', (b.dataset.v === '9') === !!S.P.vertical.on)); layoutStage(); refreshZoom(); seek(0);
  toast(T('هذي اللحظة صارت هي الفيديو. عدّلها واحفظها، وزر التراجع يرجّع الفيديو الأصلي.', 'This moment is now the video. Change it and save it; Undo brings the whole video back.'));
}
async function shortsSave() {
  const q = S8.sh, list = q.list.filter((m) => q.sel.has(m.id)); if (!list.length || S.exp.running) return;
  if (S.playing) pause();
  if (q.caps && !capSource().length && !S8.capNone) { S8.shWait = true; toast(T('نكتب الكلام أول، وبعدها نحفظ المقاطع.', 'Writing the words first, then saving the clips.')); runCaptions(); return; }
  S.exp.preset0 = S.exp.preset; S.exp.queue = list.slice(1).map((m) => ({ short: m })); S.exp.results = []; S.exp.total = list.length; S.exp.shorts = true; runExport({ short: list[0] });
}
// the words are written: go on with the short clips
function shortsCaps(d) {
  if (!S8.shWait) return false; S8.shWait = false;
  if (d.done) { S8.capSrc = (d.source || []).filter((l) => l.text); applyCapFixes(S8.capSrc); S8.capNone = !S8.capSrc.length; } else S8.capNone = false;
  S.capJob = { busy: false, msg: d.error || '', pct: 0 };
  if (d.done) shortsSave(); else if (d.error) toast(d.error, 'err'); return true;
}

/* ------------------------------------------------------------ the thumbnail maker */
const TH_LOOKS = [
  { id: 'bold', ar: 'قوي', en: 'Bold', img: { sat: 1.3, con: 1.12, br: 0.95 }, els: [['لا تفوتك', 'DON\'T MISS', 'beast', 0.34, 0.63, 0.26, -4], ['اللقطة الأخيرة', 'THE LAST SHOT', 'title', 0.34, 0.86, 0.15, -4]], deco: 'grad' },
  { id: 'side', ar: 'لوحة جنب', en: 'Side panel', img: { sat: 1.2, x: 0.14 }, els: [['أصعب', 'HARDEST', 'title', 0.2, 0.3, 0.17, 0], ['مهمة', 'MISSION', 'beast', 0.2, 0.53, 0.2, 0], ['باللعبة', 'EVER', 'title', 0.2, 0.75, 0.14, 0]], deco: 'side' },
  { id: 'versus', ar: 'ضد', en: 'Versus', img: { sat: 1.25, con: 1.1 }, els: [['أنا', 'ME', 'beast', 0.2, 0.83, 0.2, -3], ['هم', 'THEM', 'beast', 0.8, 0.83, 0.2, 3], ['VS', 'VS', 'fire', 0.5, 0.45, 0.32, -6]], deco: 'versus' },
  { id: 'shock', ar: 'صدمة', en: 'Shock', img: { sat: 1.35, con: 1.18, zoom: 1.15 }, els: [['مستحيل!', 'NO WAY!', 'redbig', 0.5, 0.17, 0.24, -3], ['@a-bend-gold', 0.55, 0.45, 0.17, 0]], deco: 'red' },
  { id: 'number', ar: 'رقم كبير', en: 'Big number', img: { br: 0.8, sat: 1.15 }, els: [['10', '10', 'gold', 0.23, 0.45, 0.48, 0], ['أخطاء لا تسويها', 'MISTAKES TO AVOID', 'title', 0.5, 0.87, 0.125, 0]], deco: 'grad' },
  { id: 'focus', ar: 'دائرة تركيز', en: 'Spotlight', img: { br: 1 }, els: [['شوف هني', 'LOOK HERE', 'beast', 0.26, 0.2, 0.17, -5], ['@a-sketch-red', 0.38, 0.42, 0.17, 25]], deco: 'focus' },
  { id: 'news', ar: 'خبر عاجل', en: 'Breaking', img: { sat: 1.1, br: 0.95 }, els: [['عاجل', 'BREAKING', 'news', 0.15, 0.72, 0.1, 0], ['تحديث غيّر كل شي', 'THIS CHANGES EVERYTHING', 'title', 0.5, 0.875, 0.12, 0]], deco: 'news' },
  { id: 'frame', ar: 'إطار', en: 'Frame', img: { sat: 1.25, con: 1.08 }, els: [['وصلت النهاية', 'I REACHED THE END', 'tiktok', 0.5, 0.84, 0.17, -2]], deco: 'frame' },
  { id: 'rays', ar: 'أنمي', en: 'Anime', img: { sat: 1.4, con: 1.15 }, els: [['قتال نهائي', 'FINAL FIGHT', 'comic', 0.5, 0.82, 0.21, -5]], deco: 'rays' },
  { id: 'split', ar: 'قبل وبعد', en: 'Before & after', img: { sat: 1.3 }, els: [['قبل', 'BEFORE', 'boxed', 0.25, 0.12, 0.12, 0], ['بعد', 'AFTER', 'greenbox', 0.75, 0.12, 0.12, 0], ['@a-fat-white', 0.5, 0.55, 0.15, 0]], deco: 'split' },
  { id: 'cine', ar: 'سينمائي', en: 'Cinematic', img: { br: 0.72, sat: 0.9, con: 1.1 }, els: [['النهاية', 'THE END', 'silver', 0.5, 0.47, 0.25, 0], ['الحلقة الأولى', 'EPISODE ONE', 'title', 0.5, 0.67, 0.08, 0]], deco: 'cine' },
  { id: 'clean', ar: 'بسيط', en: 'Clean', img: { sat: 1.15 }, els: [['أفضل لقطة', 'BEST PLAY', 'title', 0.5, 0.84, 0.19, 0]], deco: '' },
];
const TH_IMG = { zoom: 1, x: 0, y: 0, br: 1, con: 1, sat: 1, blur: 0, flip: false };
const thSize = (h) => (h.tall ? [1080, 1920] : [1280, 720]);
function thLook(h, L, keepText) {
  const old = (h.els || []).filter((e) => e.kind === 'text').map((e) => e.text), mine = keepText ? old : []; let k = 0;
  h.look = L.id; h.img = { ...TH_IMG, ...L.img }; h.deco = L.deco; h.focus = [0.66, 0.5, 0.2];
  h.els = L.els.map((e) => {
    if (e[0][0] === '@') return { id: uid('t'), kind: 'sticker', src: e[0].slice(1), x: e[1], y: e[2], w: h.tall ? e[3] * 1.5 : e[3], rot: e[4] };
    const t = TEMPLATES.find((q) => q.id === e[2]) || TEMPLATES[0];
    return { id: uid('t'), kind: 'text', text: mine[k++] || T(e[0], e[1]), tpl: t.id, style: { ...t.style, size: h.tall ? e[5] * 0.5 : e[5] }, x: e[3], y: e[4], rot: e[6], max: L.deco === 'side' ? 0.37 : L.deco === 'versus' || L.deco === 'split' ? 0.45 : 0.94 };
  });
}
function thDeco(x, W, H, h, pic) {
  const c1 = h.c1, c2 = h.c2, A = (hex, a) => { const n = parseInt(hex.slice(1), 16); return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${a})`; }, grad = (x0, y0, x1, y1, L) => { const g = x.createLinearGradient(x0, y0, x1, y1); L.forEach(([p, c]) => g.addColorStop(p, c)); x.fillStyle = g; x.fillRect(0, 0, W, H); }, poly = (P, c) => { x.fillStyle = c; x.beginPath(); P.forEach(([a, b]) => x.lineTo(a * W, b * H)); x.closePath(); x.fill(); };
  const u = Math.min(W, H) / 720, vig = (c, a) => { const g = x.createRadialGradient(W / 2, H / 2, Math.min(W, H) * 0.35, W / 2, H / 2, Math.hypot(W, H) / 2); g.addColorStop(0, A(c, 0)); g.addColorStop(1, A(c, a)); x.fillStyle = g; x.fillRect(0, 0, W, H); };
  switch (h.deco) {
    case 'grad': grad(0, H, 0, H * 0.35, [[0, 'rgba(0,0,0,0.88)'], [1, 'rgba(0,0,0,0)']]); x.fillStyle = c1; x.fillRect(0, H - 12 * u, W, 12 * u); break;
    case 'side': poly([[0, 0], [0.47, 0], [0.36, 1], [0, 1]], c2); poly([[0, 0], [0.45, 0], [0.34, 1], [0, 1]], '#0b0b10'); x.save(); x.beginPath(); [[0, 0], [0.45, 0], [0.34, 1], [0, 1]].forEach(([a, b]) => x.lineTo(a * W, b * H)); x.clip(); grad(0, 0, W * 0.4, H, [[0, A(c1, 0.95)], [1, A(c1, 0.15)]]); x.restore(); break;
    case 'versus': x.save(); x.beginPath(); [[0, 0], [0.56, 0], [0.44, 1], [0, 1]].forEach(([a, b]) => x.lineTo(a * W, b * H)); x.clip(); x.fillStyle = A(c1, 0.34); x.fillRect(0, 0, W, H); x.restore(); x.save(); x.beginPath(); [[0.56, 0], [1, 0], [1, 1], [0.44, 1]].forEach(([a, b]) => x.lineTo(a * W, b * H)); x.clip(); x.fillStyle = A(c2, 0.34); x.fillRect(0, 0, W, H); x.restore(); poly([[0.55, 0], [0.57, 0], [0.45, 1], [0.43, 1]], '#ffffff'); grad(0, H, 0, H * 0.55, [[0, 'rgba(0,0,0,0.75)'], [1, 'rgba(0,0,0,0)']]); break;
    case 'red': vig(c1, 0.85); grad(0, 0, 0, H * 0.45, [[0, 'rgba(0,0,0,0.7)'], [1, 'rgba(0,0,0,0)']]); break;
    case 'focus': { const [fx, fy, fr] = h.focus, X = fx * W, Y = fy * H, R = fr * W; x.fillStyle = 'rgba(0,0,0,0.6)'; x.fillRect(0, 0, W, H); x.save(); x.beginPath(); x.arc(X, Y, R, 0, 7); x.clip(); x.translate(X, Y); x.scale(1.45, 1.45); x.translate(-X, -Y); pic(); x.restore(); x.strokeStyle = c1; x.lineWidth = 14 * u; x.beginPath(); x.arc(X, Y, R, 0, 7); x.stroke(); x.strokeStyle = '#fff'; x.lineWidth = 4 * u; x.beginPath(); x.arc(X, Y, R + 9 * u, 0, 7); x.stroke(); break; }
    case 'news': poly([[0, 0.78], [1, 0.78], [1, 0.97], [0, 0.97]], '#0c0c12'); poly([[0, 0.775], [1, 0.775], [1, 0.79], [0, 0.79]], c1); poly([[0, 0.96], [1, 0.96], [1, 0.975], [0, 0.975]], c1); vig('#000000', 0.5); break;
    case 'frame': vig('#000000', 0.55); grad(0, H, 0, H * 0.5, [[0, A(c1, 0.8)], [1, A(c1, 0)]]); { const g = x.createLinearGradient(0, 0, W, H); g.addColorStop(0, c1); g.addColorStop(1, c2); x.strokeStyle = g; x.lineWidth = 34 * u; x.strokeRect(0, 0, W, H); } break;
    case 'rays': x.save(); x.fillStyle = A('#ffffff', 0.85); for (let i = 0; i < 90; i++) { const r = Math.sin(i * 91.7) * 43758.5, q = r - Math.floor(r), a = (i + q) / 90 * Math.PI * 2, R = Math.hypot(W, H) * 0.6, r0 = R * (0.62 + q * 0.24), w = 0.006 + q * 0.012; x.beginPath(); x.moveTo(W / 2 + Math.cos(a) * r0, H / 2 + Math.sin(a) * r0); x.lineTo(W / 2 + Math.cos(a - w) * R, H / 2 + Math.sin(a - w) * R); x.lineTo(W / 2 + Math.cos(a + w) * R, H / 2 + Math.sin(a + w) * R); x.fill(); } x.restore(); vig(c1, 0.55); break;
    case 'split': x.save(); x.beginPath(); x.rect(0, 0, W / 2, H); x.clip(); x.filter = 'grayscale(1) brightness(0.75)'; pic(true); x.filter = 'none'; x.restore(); x.fillStyle = '#fff'; x.fillRect(W / 2 - 6 * u, 0, 12 * u, H); break;
    case 'cine': vig('#000000', 0.8); x.fillStyle = '#000'; x.fillRect(0, 0, W, H * 0.1); x.fillRect(0, H * 0.9, W, H * 0.1); break;
    default: grad(0, H, 0, H * 0.6, [[0, 'rgba(0,0,0,0.55)'], [1, 'rgba(0,0,0,0)']]);
  }
}
function thEl(e, W, H) { const c = renderOverlay(e, W, H), k = e.max && c.width > e.max * W ? e.max * W / c.width : 1; return { c, w: c.width * k, h: c.height * k }; }
function thDraw(cv, h, img, sel) {
  const W = cv.width, H = cv.height, x = cv.getContext('2d'), I = h.img; x.setTransform(1, 0, 0, 1, 0, 0); x.filter = 'none'; x.fillStyle = '#101014'; x.fillRect(0, 0, W, H);
  const pic = (own) => { if (!img || !img.naturalWidth) return; const k = Math.max(W / img.naturalWidth, H / img.naturalHeight) * I.zoom, w = img.naturalWidth * k, ht = img.naturalHeight * k; x.save(); if (!own) x.filter = `brightness(${I.br}) contrast(${I.con}) saturate(${I.sat})${I.blur ? ` blur(${I.blur * W / 1280}px)` : ''}`; x.translate(W / 2 + I.x * W, H / 2 + I.y * H); if (I.flip) x.scale(-1, 1); x.drawImage(img, -w / 2, -ht / 2, w, ht); x.restore(); };
  pic(); thDeco(x, W, H, h, pic);
  for (const e of h.els) { const q = thEl(e, W, H); x.save(); x.translate(e.x * W, e.y * H); x.rotate((e.rot || 0) * Math.PI / 180); x.imageSmoothingQuality = 'high'; x.drawImage(q.c, -q.w / 2, -q.h / 2, q.w, q.h); if (sel === e.id) { x.strokeStyle = '#ff2b3f'; x.lineWidth = W / 420; x.setLineDash([W / 90, W / 140]); x.strokeRect(-q.w / 2, -q.h / 2, q.w, q.h); x.setLineDash([]); x.fillStyle = '#ff2b3f'; x.beginPath(); x.arc(q.w / 2, q.h / 2, W / 75, 0, 7); x.fill(); x.fillStyle = '#fff'; x.beginPath(); x.arc(0, -q.h / 2 - W / 34, W / 85, 0, 7); x.fill(); } x.restore(); }
}
async function openThumb() {
  if (S.playing) pause();
  const h = JSON.parse(JSON.stringify(S.P.thumb || { tall: false, c1: brand().c1, c2: brand().c2 })), src = locate(S.t), seg = S.P.segments[src.i];
  if (h.t == null) h.t = seg && !seg.src ? Math.round(src.src * 100) / 100 : 0; if (!h.els) thLook(h, TH_LOOKS[0]);
  const range = (id, ar, en, v, a, b, s, show) => fld(T(ar, en), null, `<input type="range" id="${id}" data-show="${show || 100}" data-unit="${show ? 's' : '%'}" min="${a}" max="${b}" step="${s}" value="${v}">`);
  const html = `<div class="th-ed${h.tall ? ' v' : ''}"><div class="th-view"><canvas id="thCv"></canvas>
      <div class="th-sug" id="thSug"></div>
      ${range('thT', 'لقطة من الفيديو', 'Frame from the video', h.t, 0, Math.max(0.1, S.clip.duration - 0.1).toFixed(2), 0.05, 1)}
      <div class="foot">${T('اسحب أي كلمة أو ملصق بالماوس. الدائرة الحمرا تكبّره والبيضا تلفه.', 'Drag any words or sticker with the mouse. The red dot resizes it, the white one turns it.')}</div></div>
    <div class="bump-f">
      ${fld(T('الشكل', 'Shape'), null, `<div class="seg" id="thTall"><button data-v="0" class="${h.tall ? '' : 'on'}">${T('يوتيوب (عرضي)', 'YouTube (wide)')}</button><button data-v="1" class="${h.tall ? 'on' : ''}">${T('طولي', 'Upright')}</button></div>`)}
      <div class="lbl">${T('القالب', 'Template')}</div><div class="th-looks" id="thLooks">${TH_LOOKS.map((l) => `<button data-thl="${l.id}"><canvas width="160" height="90"></canvas><span>${T(l.ar, l.en)}</span></button>`).join('')}</div>
      <div class="lbl">${T('الألوان', 'Colours')}</div><div class="bump-cols">${BUMP_COLORS.map(([a, c]) => `<button data-bc="${a},${c}" style="background:linear-gradient(120deg,${a} 50%,${c} 50%)" aria-label="${T('لونين', 'Two colours')} ${a} ${c}"></button>`).join('')}<input type="color" id="thC1" value="${toHex(h.c1)}" aria-label="${T('اللون الأول', 'First colour')}"><input type="color" id="thC2" value="${toHex(h.c2)}" aria-label="${T('اللون الثاني', 'Second colour')}"></div>
      <div class="lbl">${T('أضف', 'Add')}</div><div class="row wrap"><button class="btn small" data-tha="text"><svg><use href="#i-text"/></svg>${T('كلام', 'Words')}</button><button class="btn small" data-tha="sticker"><svg><use href="#i-sticker"/></svg>${T('ملصق أو إيموجي', 'Sticker or emoji')}</button><button class="btn small" data-tha="image"><svg><use href="#i-photo"/></svg>${T('صورة من جهازك', 'Your picture')}</button>${brand().logo ? `<button class="btn small" data-tha="logo">${T('شعار قناتي', 'My logo')}</button>` : ''}</div><div id="thPick"></div>
      <div id="thSel"></div>
      <details><summary>${T('عدّل الصورة نفسها', 'Adjust the picture itself')}</summary><div id="thImg"></div></details></div></div>`;
  const p = modal(T('صانع الصور المصغرة', 'Thumbnail maker'), html, T('احفظ الصورة', 'Save the picture'), { wide: true });
  const cv = $('thCv'), box = $('mBody').firstElementChild, find = (id) => box.querySelector('#' + id); let img = null, sel = null, open = true, seq = 0, minis = 0;
  document.querySelector('#modal .modal').classList.add('huge');
  const size = () => { [cv.width, cv.height] = thSize(h); box.classList.toggle('v', !!h.tall); };
  const draw = () => { if (open) thDraw(cv, h, img, sel); };
  const small = debounce(() => { if (!open) return; const my = ++minis; box.querySelectorAll('[data-thl]').forEach((b) => { if (my !== minis) return; const L = TH_LOOKS.find((l) => l.id === b.dataset.thl), q = { ...h, tall: false, els: null }; thLook(q, L); thDraw(b.querySelector('canvas'), q, img, null); b.classList.toggle('on', h.look === L.id); }); }, 120);
  const again = () => { draw(); };
  const grab = async (t) => { const my = ++seq, i = new Image(); i.crossOrigin = 'anonymous'; i.src = base() + 'frame?t=' + (+t).toFixed(3) + '&n=' + my; try { await i.decode(); } catch (e) { return; } if (my !== seq || !open) return; img = i; draw(); small(); };
  const grabSoon = debounce(() => grab(h.t), 180);
  const imgPanel = () => { const I = h.img; find('thImg').innerHTML = [['zoom', 'تكبير', 'Zoom', 1, 3, 0.02], ['x', 'يمين ويسار', 'Left and right', -0.6, 0.6, 0.01], ['y', 'فوق وتحت', 'Up and down', -0.6, 0.6, 0.01], ['br', 'الإضاءة', 'Brightness', 0.3, 1.8, 0.01], ['con', 'التباين', 'Contrast', 0.5, 1.8, 0.01], ['sat', 'قوة الألوان', 'Colour strength', 0, 2.5, 0.01], ['blur', 'ضباب', 'Blur', 0, 30, 0.5]].map(([k, ar, en, a, b, s]) => fld(T(ar, en), null, `<input type="range" data-thi="${k}" data-show="${k === 'blur' ? 1 : 100}" min="${a}" max="${b}" step="${s}" value="${I[k]}">`)).join('') + `<label class="chk"><input type="checkbox" id="thFlip" ${I.flip ? 'checked' : ''}> ${T('اقلب الصورة', 'Flip the picture')}</label>`; };
  const selPanel = () => {
    const e = h.els.find((q) => q.id === sel), d = find('thSel'); if (!e) { d.innerHTML = ''; return; }
    d.innerHTML = `<div class="hr"></div><div class="lbl">${e.kind === 'text' ? T('الكلام المختار', 'Selected words') : T('المختار', 'Selected')}</div>` + (e.kind === 'text' ? `<textarea id="teT" dir="auto" style="width:100%;min-height:44px">${esc(e.text)}</textarea>
      <div class="grid2">${fld(T('شكل الكلام', 'Look'), null, `<select id="teL">${TEMPLATES.map((t) => `<option value="${t.id}"${e.tpl === t.id ? ' selected' : ''}>${T(t.ar, t.en)}</option>`).join('')}</select>`)}${fld(T('الخط', 'Font'), null, `<select id="teF">${FONTS.map((f) => `<option value="${esc(f[0])}"${(e.style || {}).font === f[0] ? ' selected' : ''}>${esc(f[1])}</option>`).join('')}</select>`)}</div>
      ${fld(T('لون الكلام والحدود', 'Colour and outline'), null, `<div class="row"><input type="color" id="teC" value="${toHex(e.style.color === 'none' ? '#ffffff' : e.style.color || '#ffffff')}"><input type="color" id="teS" value="${toHex(e.style.stroke || '#000000')}"></div>`)}` : '') +
      `<div class="row wrap"><button class="btn small" data-the="up">${T('قدّمه', 'Bring forward')}</button><button class="btn small" data-the="dup">${T('نسخة ثانية', 'Duplicate')}</button><button class="btn small danger" data-the="del"><svg><use href="#i-del"/></svg>${T('احذف', 'Delete')}</button></div>`;
  };
  const pickEl = (id) => { sel = id; selPanel(); draw(); };
  const add = (e) => { h.els.push({ id: uid('t'), x: 0.5, y: 0.5, rot: 0, ...e }); pickEl(h.els[h.els.length - 1].id); find('thPick').innerHTML = ''; [80, 400].forEach((ms) => setTimeout(draw, ms)); };
  const stPick = (q = '') => {
    const k = plain(q), L = (window.STICKERS || []).filter((s) => ['arrows', 'shapes', 'bursts', 'words', 'bubbles', 'flags'].includes(s.cat) && (k ? plain(s.name).includes(k) : s.cat === 'arrows' || s.cat === 'bursts' || s.cat === 'shapes') && (s.cat !== 'flags' || s.form === 'r')).slice(0, 60), E = (window.EMOJI_PACK || []).flat().filter((e) => (k ? plain(e).includes(k) : true)).slice(0, 30);
    const d = find('thPick'), had = d.querySelector('input'); if (!had) d.innerHTML = `<input type="search" placeholder="${T('دوّر: نار، سهم، الكويت...', 'Search: fire, arrow, Kuwait...')}" style="width:100%;margin:8px 0"><div class="tiles th-t"></div>`;
    d.querySelector('.th-t').innerHTML = E.map((e) => { const [c, n] = e.split('|'); return `<button class="tile emo" data-the-em="${c}" title="${esc((n || '').split(' ')[0])}">${c}</button>`; }).join('') + L.map((s) => `<button class="tile" data-the-st="${esc(s.id)}" title="${esc(s.name)}"><img alt="" src="data:image/svg+xml;charset=utf-8,${encodeURIComponent(s.svg)}"></button>`).join('');
    if (!had) { const i = d.querySelector('input'); i.oninput = () => stPick(i.value.trim()); i.focus(); }
  };
  size(); imgPanel(); draw(); grab(h.t); Promise.all(TEMPLATES.map((t) => needFont(t.style.font))).then(() => { draw(); small(); });
  // frames worth using: the best moments
  (async () => { const L = findMoments({ len: 4, count: 6, pad: 2 }).sort((a, b) => a.from - b.from).map((m) => m.peak); if (!L.length) for (let i = 1; i < 6; i++) L.push(S.clip.duration * i / 6); for (const t of L) { const b = document.createElement('button'); b.dataset.tht = t.toFixed(2); b.title = fmt(t, false); const i = new Image(); i.crossOrigin = 'anonymous'; i.src = base() + 'frame?t=' + t.toFixed(3) + '&s=1'; try { await i.decode(); } catch (e) { continue; } if (!open) return; const c = document.createElement('canvas'); c.width = 128; c.height = 72; c.getContext('2d').drawImage(i, 0, 0, 128, 72); b.append(c); find('thSug').append(b); } })();
  box.addEventListener('input', (ev) => {
    const el = ev.target, e = h.els.find((q) => q.id === sel);
    if (el.id === 'thT') { h.t = +el.value; grabSoon(); } else if (el.dataset.thi) { h.img[el.dataset.thi] = +el.value; again(); }
    else if (el.id === 'thC1' || el.id === 'thC2') { h[el.id === 'thC1' ? 'c1' : 'c2'] = el.value; draw(); small(); } else if (el.id === 'thFlip') { h.img.flip = el.checked; draw(); }
    else if (e && el.id === 'teT') { e.text = el.value; draw(); } else if (e && el.id === 'teC') { e.style.color = el.value; delete e.style.grad; draw(); } else if (e && el.id === 'teS') { e.style.stroke = el.value; if (!e.style.sw) e.style.sw = 0.12; draw(); }
  });
  box.addEventListener('change', (ev) => { const el = ev.target, e = h.els.find((q) => q.id === sel); if (e && el.id === 'teL') { const t = TEMPLATES.find((q) => q.id === el.value); e.tpl = t.id; e.style = { ...t.style, size: e.style.size }; needFont(e.style.font).then(draw); selPanel(); draw(); } else if (e && el.id === 'teF') { e.style.font = el.value; needFont(el.value).then(draw); } });
  box.addEventListener('click', async (ev) => {
    const q = (s) => ev.target.closest(s); let b;
    if ((b = q('#thTall button'))) { if (h.tall !== (b.dataset.v === '1')) { h.tall = b.dataset.v === '1'; box.querySelectorAll('#thTall button').forEach((z) => z.classList.toggle('on', z === b)); size(); thLook(h, TH_LOOKS.find((l) => l.id === h.look) || TH_LOOKS[0], true); sel = null; selPanel(); imgPanel(); draw(); } }
    else if ((b = q('[data-thl]'))) { const own = (h.els || []).some((e) => e.edited); thLook(h, TH_LOOKS.find((l) => l.id === b.dataset.thl), own); sel = null; selPanel(); imgPanel(); draw(); box.querySelectorAll('[data-thl]').forEach((z) => z.classList.toggle('on', z === b)); }
    else if ((b = q('[data-bc]'))) { [h.c1, h.c2] = b.dataset.bc.split(','); find('thC1').value = h.c1; find('thC2').value = h.c2; draw(); small(); }
    else if ((b = q('[data-tht]'))) { h.t = +b.dataset.tht; find('thT').value = h.t; grab(h.t); }
    else if ((b = q('[data-tha]'))) {
      const k = b.dataset.tha;
      if (k === 'text') { const t = TEMPLATES.find((z) => z.id === 'beast'); add({ kind: 'text', text: T('اكتب هني', 'TYPE HERE'), tpl: t.id, style: { ...t.style, size: h.tall ? 0.07 : 0.16 }, max: 0.94 }); const z = find('teT'); if (z) { z.focus(); z.select(); } }
      else if (k === 'sticker') { if (find('thPick').innerHTML) find('thPick').innerHTML = ''; else stPick(); }
      else if (k === 'logo') { const u = brand().logo; if (!S.urls[u]) Object.assign(S.urls, await call('stURLs', [u]).catch(() => ({})) || {}); add({ kind: 'image', src: u, w: 0.14, x: 0.9, y: 0.16 }); }
      else { const l = await call('stMineAdd', 'sticker').catch(() => null); if (l && l.length && open) { S.mySt = [...l, ...(S.mySt || []).filter((m) => !l.some((n) => n.file === m.file))]; S.urls[l[0].file] = l[0].url; add({ kind: 'image', src: l[0].file, w: 0.35 }); } }
    } else if ((b = q('[data-the-em]'))) add({ kind: 'emoji', src: b.dataset.theEm, w: h.tall ? 0.24 : 0.15 });
    else if ((b = q('[data-the-st]'))) add({ kind: 'sticker', src: b.dataset.theSt, w: h.tall ? 0.36 : 0.22 });
    else if ((b = q('[data-the]'))) { const i = h.els.findIndex((e) => e.id === sel); if (i < 0) return; const e = h.els[i]; if (b.dataset.the === 'del') { h.els.splice(i, 1); pickEl(null); } else if (b.dataset.the === 'up') { h.els.splice(i, 1); h.els.push(e); draw(); } else add({ ...JSON.parse(JSON.stringify(e)), id: uid('t'), x: Math.min(1, e.x + 0.05), y: Math.min(1, e.y + 0.06) }); }
  });
  // the mouse on the picture
  const at = (ev) => { const r = cv.getBoundingClientRect(); return [(ev.clientX - r.left) / r.width * cv.width, (ev.clientY - r.top) / r.height * cv.height]; };
  const hit = (e, X, Y) => { const q = thEl(e, cv.width, cv.height), a = -(e.rot || 0) * Math.PI / 180, dx = X - e.x * cv.width, dy = Y - e.y * cv.height, lx = dx * Math.cos(a) - dy * Math.sin(a), ly = dx * Math.sin(a) + dy * Math.cos(a), R = cv.width / 45; return { q, scale: Math.hypot(lx - q.w / 2, ly - q.h / 2) < R, turn: Math.hypot(lx, ly + q.h / 2 + cv.width / 34) < R, in: Math.abs(lx) < q.w / 2 && Math.abs(ly) < q.h / 2 }; };
  cv.onpointerdown = (ev) => {
    const [X, Y] = at(ev), cur = h.els.find((e) => e.id === sel), hc = cur && hit(cur, X, Y); let mode = '', e = cur;
    if (hc && hc.scale) mode = 'scale'; else if (hc && hc.turn) mode = 'turn'; else { e = [...h.els].reverse().find((z) => hit(z, X, Y).in); mode = 'move'; }
    const ring = h.deco === 'focus' && !e && Math.hypot(X - h.focus[0] * cv.width, Y - h.focus[1] * cv.height) < h.focus[2] * cv.width;
    if (!e && !ring) { pickEl(null); return; } if (e && e.id !== sel) pickEl(e.id);
    cv.setPointerCapture(ev.pointerId); const o = e ? JSON.parse(JSON.stringify(e)) : null, f0 = h.focus && [...h.focus], cx = e ? e.x * cv.width : 0, cy = e ? e.y * cv.height : 0, d0 = Math.hypot(X - cx, Y - cy) || 1;
    cv.onpointermove = (m) => { const [x, y] = at(m); if (!e) { h.focus[0] = clamp(f0[0] + (x - X) / cv.width, 0, 1); h.focus[1] = clamp(f0[1] + (y - Y) / cv.height, 0, 1); } else if (mode === 'move') { e.x = clamp(o.x + (x - X) / cv.width, 0, 1); e.y = clamp(o.y + (y - Y) / cv.height, 0, 1); if (Math.abs(e.x - 0.5) < 0.008) e.x = 0.5; } else if (mode === 'scale') { const k = clamp(Math.hypot(x - cx, y - cy) / d0, 0.1, 8); if (e.kind === 'text') { e.style.size = clamp(o.style.size * k, 0.02, 0.9); delete e.max; const now = thEl(e, cv.width, cv.height); if (o.max && now.w > cv.width * 1.6) e.max = 1.6; } else e.w = clamp(o.w * k, 0.02, 2); } else { e.rot = Math.round(Math.atan2(y - cy, x - cx) * 180 / Math.PI + 90); if (Math.abs(e.rot) < 4) e.rot = 0; } draw(); };
    if (e && e.kind === 'text' && mode === 'scale' && e.max) { const c = renderOverlay(e, cv.width, cv.height); if (c.width > e.max * cv.width) { o.style.size *= e.max * cv.width / c.width; } }
    cv.onpointerup = () => { cv.onpointermove = cv.onpointerup = null; };
  };
  box.addEventListener('input', (ev) => { if (ev.target.id === 'teT') { const e = h.els.find((q) => q.id === sel); if (e) e.edited = true; } });
  const ok = await p; open = false; sel = null; document.querySelector('#modal .modal').classList.remove('huge');
  commit(() => { S.P.thumb = h; }, T('عدلت الصورة المصغرة', 'Changed the thumbnail'));
  if (!ok) return;
  try {
    const out = document.createElement('canvas'); [out.width, out.height] = thSize(h); await Promise.all(h.els.filter((e) => e.kind === 'text').map((e) => needFont(e.style.font))); thDraw(out, h, img, null);
    let blob = null; for (const q of [0.95, 0.9, 0.84, 0.75]) { blob = await new Promise((r) => out.toBlob(r, 'image/jpeg', q)); if (blob.size < 1.95 * 1048576) break; } // YouTube takes up to 2 MB
    const plan = await call('stExportPlan', 'copy', false), res = await fetch(base() + 'up/' + plan.job + '/cover.jpg', { method: 'PUT', body: blob }); if (!res.ok) throw new Error('upload');
    const r = await call('stCoverSave', plan.job, ''); if (r && r.ok) toast(T('انحفظت الصورة المصغرة ✓', 'Thumbnail saved ✓')); else throw new Error('save');
  } catch (e) { toast(T('ما قدرنا نحفظ الصورة.', "Couldn't save the picture."), 'err'); }
}
