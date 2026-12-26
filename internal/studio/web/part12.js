/* Taking a green (or blue) background away, and titles, hashtags and tags for a video.
   It comes before studio.js: nothing here runs until the page is up. */

var S12 = { used: null, plat: 'yt', lang: 'ar', mood: 'any', what: '', game: null, kind: '', geo: 'KW', trends: null, took: new Set(), turn: 0, ask: 0, lists: null, state: '', titles: [] };

/* ------------------------------------------------------------ taking a background of one colour away: a table says how much of each colour stays, the same one when saving (pip.go, key.go) */
const keyRaw = (o) => (o ? o.key || (o.style && o.style.key) || null : null); // a piece has it on itself, a video on top in its style
const bgKeyOf = (o) => { const k = keyRaw(o); return k && /^#[0-9a-f]{6}$/i.test(k.c || '') ? { c: k.c.toLowerCase(), t: clamp(k.t == null ? 50 : +k.t || 0, 0, 100), s: clamp(k.s == null ? 35 : +k.s || 0, 0, 100) } : null; };
const hexRGB = (h) => [1, 3, 5].map((i) => parseInt(h.substr(i, 2), 16) / 255), rgbHex = (l) => '#' + l.map((n) => Math.round(clamp(n, 0, 255)).toString(16).padStart(2, '0')).join('');
// only green and blue leave their light on the edges without being a colour of skin
function keyColor(o) { const k = keyRaw(o), c = { amount: 100, ...(o.color || {}) }; if (!bgKeyOf(o) || k.keep) return c; const [r, g, b] = hexRGB(k.c); if (g > r + 0.12 && g >= b) c.spill = 'g'; else if (b > r + 0.12 && b > g) c.spill = 'b'; return c; }
const chromaOf = (r, g, b) => { const y = 0.2126 * r + 0.7152 * g + 0.0722 * b; return [(b - y) / 1.8556, (r - y) / 1.5748, y]; };
const MATTES = new Map();
function matteFor(k) {
  const id = JSON.stringify(k), had = MATTES.get(id); if (had) return had;
  const N = LUT_N, out = new Uint8Array(N * N * N * 3), q = chromaOf(...hexRGB(k.c)), full = Math.hypot(q[0], q[1]), grey = full < 0.075, len = Math.max(0.02, full), u = [q[0] / len, q[1] / len], hi = 0.82 - k.t * 0.0068, lo = hi - (0.03 + k.s * 0.0045) * (hi + 0.25), r0 = 0.03 + k.t * 0.0042, r1 = r0 + 0.02 + k.s * 0.003;
  let i = 0;
  for (let z = 0; z < N; z++) for (let y = 0; y < N; y++) for (let x = 0; x < N; x++, i += 3) {
    const c = chromaOf(x / (N - 1), y / (N - 1), z / (N - 1)); let e;
    if (grey) e = clamp((Math.hypot((c[0] - q[0]) * 2, (c[1] - q[1]) * 2, c[2] - q[2]) - r0) / (r1 - r0), 0, 1); // white, black or grey: how near it is, light and all
    else { const along = (c[0] * u[0] + c[1] * u[1]) / len, off = Math.abs(c[0] * u[1] - c[1] * u[0]) / len; e = clamp((hi - (along - off * 0.75)) / Math.max(0.01, hi - lo), 0, 1); } // how far towards the colour, in light and shadow, and beside it
    e = e * e * (3 - 2 * e); out[i] = out[i + 1] = out[i + 2] = Math.round(e * 255);
  }
  if (MATTES.size > 30) MATTES.delete(MATTES.keys().next().value); MATTES.set(id, out); return out;
}
const KEYLUTS = new WeakMap(); // colours and what stays of them, together for the preview
function keyLut(lut, k) {
  const m = matteFor(k); let by = KEYLUTS.get(lut); if (!by) KEYLUTS.set(lut, by = new Map()); let t = by.get(m); if (t) return t;
  t = new Uint8Array(LUT_N ** 3 * 4); for (let i = 0, a = 0; i < t.length; i += 4, a += 3) { t[i] = lut[a]; t[i + 1] = lut[a + 1]; t[i + 2] = lut[a + 2]; t[i + 3] = m[a]; }
  if (by.size > 6) by.clear(); by.set(m, t); return t;
}
// what shows behind a piece of the timeline: a colour, or a picture that fills the frame
function keyBehind(c, k, W, H) {
  c.fillStyle = k.bgc || '#000000'; c.fillRect(0, 0, W, H); const im = k.bgf && S.urls[k.bgf] ? loadImg(S.urls[k.bgf]) : null; if (!im || !im.complete || !im.naturalWidth) return;
  const f = Math.max(W / im.naturalWidth, H / im.naturalHeight), w = im.naturalWidth * f, h = im.naturalHeight * f; c.imageSmoothingQuality = 'high'; c.drawImage(im, (W - w) / 2, (H - h) / 2, w, h);
}
async function backsForExport(media, tasks, job) {
  media.backs = {}; const made = {};
  for (const s of S.P.segments) {
    const f = s.key && s.key.bgf; if (!f) continue; if (!S.urls[f]) Object.assign(S.urls, await call('stURLs', [f]).catch(() => ({})) || {}); if (!S.urls[f]) continue;
    if (!made[f]) { const im = loadImg(S.urls[f]); try { await im.decode(); } catch (e) { continue; } const cv = document.createElement('canvas'); cv.width = S.clip.w; cv.height = S.clip.h; keyBehind(cv.getContext('2d'), s.key, cv.width, cv.height); const n = made[f] = 'back_' + Object.keys(made).length + '.png'; tasks.push(() => upload(job, n, cv)); }
    media.backs[s.id] = made[f];
  }
}
const isPiece = (o) => !!o && !o.kind;
function keyPlayer(o) { if (!isPiece(o)) return (pipPlayer(o) || {}).el; const L = locate(S.t); return S.P.segments[L.i] === o && !L.gap ? V.vids[L.i % 2] : null; }
// the background's own colour: what most of the picture's edge is, green and blue before others
function keyGuess(o) {
  const v = keyPlayer(o); if (!v || v.readyState < 2 || v.seeking || !v.videoWidth) return '';
  const c = document.createElement('canvas'); c.width = 64; c.height = 36; const x = c.getContext('2d', { willReadFrequently: true }); x.drawImage(v, 0, 0, 64, 36); let d; try { d = x.getImageData(0, 0, 64, 36).data; } catch (e) { return ''; }
  const box = new Map(); let n = 0; for (let j = 0; j < 36; j++) for (let i = 0; i < 64; i++) { if (i > 5 && i < 58 && j > 4) continue; n++; const q = (j * 64 + i) * 4, r = d[q], g = d[q + 1], b = d[q + 2], k = (r >> 5) + ',' + (g >> 5) + ',' + (b >> 5), e = box.get(k) || [0, 0, 0, 0, Math.max(g, b) - r > 35 && Math.max(g, b) > 60 && Math.abs(g - b) > 20]; e[0]++; e[1] += r; e[2] += g; e[3] += b; box.set(k, e); }
  const L = [...box.values()].sort((a, b) => b[0] - a[0]), e = L.find((q) => q[4] && q[0] > 20) || (L[0] && L[0][0] > n * 0.35 ? L[0] : null); return e ? rgbHex(e.slice(1, 4).map((q) => q / e[0])) : '';
}
function keyPut(o, k) { if (isPiece(o)) o.key = k; else { o.style = o.style || {}; o.style.key = k; o.style.shape = 'rect'; o.style.bw = 0; } }
function keySet(o, on, c) {
  if (!on) { commit(() => { if (isPiece(o)) delete o.key; else delete o.style.key; }, T('رجعت الخلفية', 'Brought the background back')); return; }
  const had = keyRaw(o); c = c || keyGuess(o); if (!c && !had) { toast(T('ما عرفنا لون الخلفية بروحنا. اضغط «خذ اللون من الفيديو» واضغط عليه.', "We couldn't tell the background's colour. Press “Take the colour from the video” and click it.")); pickStart(o); return; }
  commit(() => { if (had) had.c = c; else keyPut(o, { c, t: 50, s: 35 }); }, T('شلت الخلفية', 'Took the background away'));
}
/* taking the colour from the picture itself: the video shows as it is while choosing */
function pickStart(o) {
  if (S.playing) pause(); pickEnd(); if (isPiece(o)) { const a = starts()[S.P.segments.indexOf(o)]; if (S.t < a || S.t > a + segDur(o)) seek(a + 0.05); } else if (S.t < o.start || S.t >= o.end) seek(o.start + 0.05);
  S12.pick = o.id; requestDraw(); const v = $('view').getBoundingClientRect(), p = $('stage').getBoundingClientRect(), box = document.createElement('div'); box.className = 'pick12'; box.id = 'pick12'; Object.assign(box.style, { left: v.left - p.left + 'px', top: v.top - p.top + 'px', width: v.width + 'px', height: v.height + 'px' });
  box.innerHTML = `<b>${T('اضغط على اللون اللي تبيه يختفي', 'Click the colour you want gone')}</b><i></i>`; $('stage').appendChild(box); const dot = box.querySelector('i'); let last = '';
  box.onpointermove = (e) => { const r = box.getBoundingClientRect(), x = (e.clientX - r.left) / r.width, y = (e.clientY - r.top) / r.height; last = pickAt(x, y); dot.style.display = 'block'; dot.style.left = e.clientX - r.left + 'px'; dot.style.top = e.clientY - r.top + 'px'; dot.style.background = last || 'transparent'; };
  box.onpointerdown = (e) => { e.stopPropagation(); e.preventDefault(); box.onpointermove(e); const c = last, it = S.P.segments.find((q) => q.id === S12.pick) || S.P.overlays.find((q) => q.id === S12.pick); pickEnd(); if (it && c) keySet(it, true, c); };
}
function pickEnd() { const had = S12.pick; S12.pick = ''; const b = $('pick12'); if (b) b.remove(); if (had) requestDraw(); }
// the colour seen at a place of the preview (0..1), a few points together
function pickAt(x, y) {
  const v = $('view'), k = v.width / S.view.w, px = x * v.width, py = y * v.height, c = document.createElement('canvas'); c.width = c.height = 5; const a = c.getContext('2d', { willReadFrequently: true }); a.translate(2.5 - px, 2.5 - py); a.drawImage(v, 0, 0);
  for (const p of S.P.overlays) { const e = OV.els[p.id]; if (p.kind !== 'video' || !e) continue; const s = e.el.style, pw = parseFloat(s.width) * k, ph = parseFloat(s.height) * k, m = new DOMMatrix(s.transform || 'none'); a.save(); a.globalAlpha = s.opacity === '' ? 1 : +s.opacity; a.translate(parseFloat(s.left) * k + pw / 2 + m.e * k, parseFloat(s.top) * k + ph / 2 + m.f * k); a.transform(m.a, m.b, m.c, m.d, 0, 0); a.drawImage(e.el.querySelector('canvas'), -pw / 2, -ph / 2, pw, ph); a.restore(); }
  let d; try { d = a.getImageData(0, 0, 5, 5).data; } catch (e) { return ''; } const s = [0, 0, 0]; for (let i = 0; i < 100; i += 4) for (let q = 0; q < 3; q++) s[q] += d[i + q]; return rgbHex(s.map((q) => q / 25));
}
function keyFields(o) {
  const k = bgKeyOf(o), raw = keyRaw(o) || {};
  return `<div class="key12"><label class="chk"><input type="checkbox" id="kbOn" ${k ? 'checked' : ''}> <b>${T('شيل الخلفية', 'Remove the background')}</b></label>${k ? `
    ${fld(T('اللون اللي ينشال', 'The colour that goes'), null, `<div class="row"><input type="color" id="kbC" value="${k.c}" aria-label="${T('لون الخلفية', 'Background colour')}"><button class="btn small" id="kbPick">${T('خذ اللون من الفيديو', 'Take the colour from the video')}</button></div>`)}
    ${fld(T('القوة', 'Strength'), k.t + '%', `<input type="range" id="kbT" data-unit="%" min="0" max="100" step="1" value="${k.t}">`)}${fld(T('نعومة الأطراف', 'Soft edges'), k.s + '%', `<input type="range" id="kbS" data-unit="%" min="0" max="100" step="1" value="${k.s}">`)}
    <label class="chk"><input type="checkbox" id="kbFix" ${raw.keep ? '' : 'checked'}> ${T('شيل انعكاس اللون من الأطراف', 'Take its colour off the edges')}</label><div class="foot">${T('إذا باقي من اللون زوّد القوة، وإذا انمسح جزء منك نقّصها.', 'If some of the colour is left, raise the strength; if a part of you is gone, lower it.')}</div>` : `<div class="foot">${T('أي لون: أخضر، أزرق، أو غيره. لازم يكون لون واحد ورا الشخص أو الشي.', 'Any colour: green, blue or another. It has to be one colour behind the subject.')}</div><button class="btn small" id="kbPick" style="margin-top:6px">${T('خذ اللون من الفيديو', 'Take the colour from the video')}</button>`}</div>`;
}
function bindKeyBg(box, o, liveU, done) {
  const q = (id) => box.querySelector('#' + id); if (!q('kbOn')) return; q('kbOn').onchange = () => { keySet(o, q('kbOn').checked); if (q('kbOn')) q('kbOn').checked = !!bgKeyOf(o); }; q('kbPick').onclick = () => pickStart(o); if (!q('kbC')) return;
  q('kbC').onchange = () => commit(() => { keyRaw(o).c = q('kbC').value; }); q('kbFix').onchange = () => commit(() => { if (q('kbFix').checked) delete keyRaw(o).keep; else keyRaw(o).keep = true; });
  for (const [id, k] of [['kbT', 't'], ['kbS', 's']]) { q(id).oninput = liveU(() => { keyRaw(o)[k] = +q(id).value; requestDraw(); const b = q(id).closest('.fld').querySelector('label b'); if (b) b.textContent = q(id).value + '%'; }); q(id).onchange = done; }
}
function greenTarget() { const it = S.sel && ['seg', 'ov'].includes(S.sel.kind) ? selItem() : null; if (it && (S.sel.kind === 'seg' || it.kind === 'video')) return it; const L = locate(S.t); return L.gap ? null : S.P.segments[L.i]; }
function greenFollow() { const g = greenTarget(); if ((g ? g.id : '') !== S12.greenOn && !S12.pick) renderRail(); }
const greenName = (g) => (isPiece(g) ? (g.src ? (mediaOf(g.src) || {}).name : '') || T('قطعة فيديو', 'Video piece') + ' ' + (S.P.segments.indexOf(g) + 1) : (mediaOf(g.src) || {}).name || T('فيديو فوق الفيديو', 'Video on top'));
function renderGreen(body) {
  const g = greenTarget(), k = g && bgKeyOf(g), piece = isPiece(g), raw = k ? keyRaw(g) : {}, how = raw.bgf ? 'img' : 'col', L = S.P.segments.filter((s) => s !== g && !bumpKindOf(s.src) && (s.src || '') === ((g || {}).src || '')); S12.greenOn = g ? g.id : '';
  body.innerHTML = `<h4>${T('اختار القطعة من التايم لاين، واضغط «شيل الخلفية»', 'Pick the piece on the timeline and press “Remove the background”')}</h4>
    ${g ? `<div class="green-on"><svg><use href="#i-film"/></svg><bdi>${esc(greenName(g))}</bdi></div>${keyFields(g)}` : `<div class="foot">${T('المؤشر على فراغ. حطه على فيديو.', 'The playhead is on a gap. Put it on a video.')}</div>`}
    ${k && piece ? `<div class="key12"><b>${T('شنو يطلع مكان الخلفية؟', 'What shows in its place?')}</b><div class="seg" id="gnHow" style="margin:8px 0"><button data-v="col" class="${how === 'col' ? 'on' : ''}">${T('لون', 'Colour')}</button><button data-v="img" class="${how === 'img' ? 'on' : ''}">${T('صورة', 'Picture')}</button><button data-v="vid">${T('فيديو', 'Video')}</button></div>
      ${how === 'col' ? `<div class="row"><input type="color" id="gnC" value="${raw.bgc || '#000000'}" aria-label="${T('لون الخلفية الجديدة', 'New background colour')}"></div>` : `<div class="row"><span class="dim" dir="auto">${esc(baseName(raw.bgf))}</span><button class="btn small" id="gnImg">${T('بدّل الصورة', 'Change')}</button></div>`}</div>
      ${L.length ? `<button class="btn small" id="gnAll">${T('نفس الشي لكل القطع من هالفيديو', 'The same for every piece of this video')}</button>` : ''}` : ''}
    <div class="hr"></div><h4>${T('أو حط فيديو من جهازك فوق فيديوك', 'Or put a video from your PC over yours')}</h4><button class="btn small" id="gnAdd"><svg><use href="#i-plus"/></svg>${T('اختار فيديو', 'Pick a video')}</button>`;
  const q = (id) => body.querySelector('#' + id), redo = () => { S.liveBefore = S.liveBefore || JSON.stringify(S.P); }, liveU = (fn) => () => { redo(); fn(); renderOverlaysAt(S.t); }, done = () => { const b = S.liveBefore; S.liveBefore = null; normalize(); if (b && JSON.stringify(S.P) !== b) { pushUndo(b, T('عدلت إزالة الخلفية', 'Changed the background removal')); saveSoon(); } renderAll(); };
  if (g) bindKeyBg(body, g, liveU, done);
  if (q('gnC')) q('gnC').onchange = () => commit(() => { g.key.bgc = q('gnC').value; }, T('غيرت الخلفية', 'Changed the background'));
  if (q('gnImg')) q('gnImg').onclick = () => greenPicture(g);
  if (q('gnHow')) q('gnHow').onclick = (e) => { const b = e.target.closest('button'); if (!b) return; if (b.dataset.v === 'vid') greenUnder(g); else if (b.dataset.v === 'img') greenPicture(g); else commit(() => { delete g.key.bgf; }, T('غيرت الخلفية', 'Changed the background')); };
  if (q('gnAll')) q('gnAll').onclick = () => { commit(() => { for (const s of L) s.key = { ...g.key }; }, T('شلت الخلفية من كل القطع', 'Took the background off every piece')); toast(T('صار على كل القطع ✓', 'Done on every piece ✓')); };
  q('gnAdd').onclick = async () => { const got = (await binKeep(await call('stMediaAdd').catch(() => []) || [])).filter((m) => m.kind === 'video'); if (!got.length) return; addPip(got[0], S.t); keyWhenReady(S.sel.id); setRail('green'); };
}
async function greenPicture(g) {
  const r = await call('stImport', 'image').catch(() => null); if (!r || !r.ok) return; S.urls[r.file] = r.url; await binKeep([{ file: r.file, url: r.url, name: r.name, kind: 'image' }]);
  commit(() => { g.key.bgf = r.file; }, T('حطيت صورة ورا', 'Put a picture behind'));
}
// another video behind it: the piece goes to the track above, and the other one takes its place under it
async function greenUnder(g) {
  const list = (S.P.media || []).filter((m) => m.kind === 'video' && m.len > 0.2 && !bumpKindOf(m.file) && m.file.toLowerCase() !== (g.src || S.clip.file || '').toLowerCase()); let m = null;
  if (list.length) {
    let v = list[0].id; const p = modal(T('أي فيديو يطلع ورا؟', 'Which video goes behind?'), `<select id="guSel" style="width:100%">${list.map((x) => `<option value="${x.id}">${esc(x.name)}</option>`).join('')}<option value="+">${T('فيديو من جهازك...', 'A video from your PC...')}</option></select>`, T('حطه ورا', 'Put it behind')); $('guSel').onchange = (e) => { v = e.target.value; }; if (!await p) return; m = list.find((x) => x.id === v) || null;
  }
  if (!m) m = (await binKeep(await call('stMediaAdd').catch(() => []) || [])).find((x) => x.kind === 'video'); if (!m) return;
  if (!S.P.segments.includes(g)) g = S.P.segments.find((x) => x.id === g.id); if (!g) return;
  const before = JSON.stringify(S.P), rip = S.ripple, i = S.P.segments.indexOf(g), at = starts()[i], len = segDur(g), put = []; let left = len;
  while (left > 0.001 && put.length < 200) { let n = Math.min(m.len, left); if (left - n > 0.001 && left - n < 0.15) n -= 0.15; put.push({ id: uid('s'), src: m.file, in: 0, out: n, speed: 1, look: { fit: 'fill' }, mute: S.P.tracks.map((t, k) => k) }); left -= n; }
  if (!S.P.vtracks.length) S.P.vtracks.push({}); S.P.segments.splice(i + 1, 0, ...put); S.ripple = true; let ok = false; try { ok = segUp(g, S.P.vtracks.length, at); } finally { S.ripple = rip; }
  if (!ok) { S.P = JSON.parse(before); renderAll(); return; }
  normalize(); pushUndo(before, T('حطيت فيديو ورا', 'Put a video behind')); saveSoon(); if (m.codec && !canPlay(m.codec)) askMediaProxy(m.file); renderAll(); seek(S.t); toast(T('صار الفيديو الثاني وراه ✓ وتلقاه بالتراك اللي تحت.', 'The other video is behind it ✓ You will find it on the track below.'));
}
// the picture has to be there before its background's colour can be told
function keyWhenReady(id, n = 0) {
  const o = S.P.overlays.find((x) => x.id === id); if (!o) return; if (n < 25 && !keyGuess(o)) { setTimeout(() => keyWhenReady(id, n + 1), 200); return; } keySet(o, true); if (S.rail === 'green') renderRail();
}

/* ------------------------------------------------------------ titles, hashtags and tags */
// [what the clip's game name looks like, English, Arabic]
const PUB_GAMES = [[/tarkov/i, 'Escape from Tarkov', 'تاركوف'], [/rainbow|r6|siege/i, 'Rainbow Six Siege', 'رينبو سكس'], [/minecraft|javaw/i, 'Minecraft', 'ماين كرافت'], [/dayz/i, 'DayZ', 'داي زد'], [/warzone|cod|call.?of.?duty/i, 'Call of Duty', 'كول اوف ديوتي'], [/fortnite/i, 'Fortnite', 'فورتنايت'], [/valorant/i, 'Valorant', 'فالورانت'], [/gta|fivem/i, 'GTA', 'قراند'], [/apex|r5apex/i, 'Apex Legends', 'ابكس'], [/cs2|counter/i, 'Counter-Strike 2', 'كاونتر سترايك'], [/pubg|tslgame/i, 'PUBG', 'ببجي'], [/rust/i, 'Rust', 'رست'], [/league/i, 'League of Legends', 'ليق اوف ليجندز'], [/rocket/i, 'Rocket League', 'روكيت ليق'], [/roblox/i, 'Roblox', 'روبلوكس'], [/overwatch/i, 'Overwatch 2', 'اوفر واتش'], [/elden/i, 'Elden Ring', 'الدن رينق'], [/(ea.?sports|fifa|fc2\d)/i, 'EA FC', 'فيفا'], [/phasmo/i, 'Phasmophobia', 'فازموفوبيا'], [/lethal/i, 'Lethal Company', 'ليثل كومباني'], [/among/i, 'Among Us', 'امونق اس'], [/battlefield|bf\d/i, 'Battlefield', 'باتلفيلد'], [/arc.?raiders/i, 'ARC Raiders', 'ارك ريدرز'], [/red.?dead|rdr/i, 'Red Dead Redemption 2', 'ريد ديد'], [/dead.?by/i, 'Dead by Daylight', 'ديد باي ديلايت'], [/the.?forest|sons.?of/i, 'Sons of the Forest', 'سونز اوف ذا فورست']];
const PUB_MOODS = [['any', 'عام', 'General'], ['hype', 'حماس وفوز', 'Hype'], ['fun', 'ضحك', 'Funny'], ['scary', 'رعب وتوتر', 'Tense'], ['fail', 'فشل', 'Fails'], ['how', 'شرح', 'Guide'], ['first', 'أول تجربة', 'First try'], ['live', 'مقتطف بث', 'Stream clip']];
// {g} is the game. Nothing here claims what the program can't know (a record, a number, the best in the world).
const PUB_LINES = {
  ar: {
    any: ['يوم عادي ب{g}.. أو جذي كنت أحسب', 'هاللحظة ما توقعتها أبد | {g}', 'شنو قاعد يصير هني؟ | {g}', 'خلوكم معاي للنهاية | {g}', 'لو كنت مكاني شنو بتسوي؟ | {g}', 'دخلت {g} وطلعت بقصة', '{g} ما ترحم أحد', 'كنت أقول هذا آخر قيم.. | {g}', 'صار اللي ما كان بالحسبان | {g}', 'قلت أجرب.. وندمت؟ | {g}', '{g} بس كل شي يخترب', 'خطة بسيطة.. شنو ممكن يخترب؟ | {g}', 'اللعبة هذي بتجنني | {g}', 'من الهدوء للفوضى بثواني | {g}', 'شوفوا شلون انتهت | {g}', 'ما كنت مستعد لهذا | {g}', 'صدفة ولا حظ؟ | {g}', 'هذا اللي يصير لما تلعب {g}', 'ارجعوا وشوفوها مرة ثانية | {g}', 'بديت القيم وأنا مرتاح | {g}', 'قرار واحد غير القيم كله | {g}', 'ليش أحب {g}؟ شوف هذا', 'ما راح تتوقع النهاية | {g}', 'يا ليتني سجلت من البداية | {g}', 'اللي صار بعدها ما يتصدق | {g}', 'لعبت بهدوء وما نفع | {g}', 'تتوقعون شنو بيصير؟ | {g}', 'جولة ما تنتسى | {g}', 'هذي ليش صارت لي أنا؟ | {g}', 'لحظات من {g} تستاهل المشاهدة', 'ما توقعت توصل لهني | {g}', 'خلوني أوريكم شنو صار | {g}', 'هذا الفيديو يستاهل تكمله | {g}', 'أول مرة يصير لي هالشي | {g}', 'كنت ناوي أسوي شي ثاني | {g}', 'النهاية غير عن اللي ببالكم | {g}', 'صار معاي اليوم | {g}', 'لازم تشوفون هذا | {g}', 'ما كنت ناوي أصور بس.. | {g}', 'هذا اللي كنت خايف منه | {g}', 'ركزوا بآخر الفيديو | {g}', 'سؤال: شنو كنت بتسوي؟ | {g}', 'من بدايتها وهي غريبة | {g}', 'قولوا لي رأيكم | {g}', 'الموضوع كبر فجأة | {g}', 'محد قال لي إنها بتصير جذي | {g}', 'دقيقة وحدة تكفي | {g}', 'كملوه وبتفهمون | {g}', 'شي بسيط غير يومي | {g}', 'كل شي كان طبيعي لين هني | {g}', 'هل أنا الغلطان؟ | {g}', 'شكلي ما راح أنسى هاليوم | {g}', 'جربتها عشانكم | {g}'],
    hype: ['قلبت القيم وهو خسران | {g}', 'آخر واحد حي.. والباقي عليّ | {g}', 'ما صدقت إني طلعت منها | {g}', 'كلهم عليّ وأنا بروحي | {g}', 'هدوء.. وبعدها هجوم | {g}', 'دقيقة وحدة غيرت كل شي | {g}', 'إيدي ترجف من الحماس | {g}', 'لا تستسلم لين آخر ثانية | {g}', 'هاللقطة تستاهل تنشاف مرتين | {g}', 'دخلت عليهم بدون خطة | {g}', 'فزت بآخر ثانية | {g}', 'ما أحد كان يتوقع نفوز | {g}', 'اليوم كان يومي | {g}', 'رجعنا من بعيد | {g}', 'القيم انقلب بلحظة | {g}', 'كنت أحسبها راحت علينا | {g}', 'سكت الكل وركزت | {g}'],
    fun: ['ما قدرت أكمل من الضحك | {g}', 'الشباب خربوها كالعادة | {g}', 'ليش لازم نلعب مع هذيل | {g}', 'خطة غبية.. بس نجحت! | {g}', 'منو علمهم يلعبون؟ | {g}', 'سوالفنا أحلى من القيم نفسه | {g}', 'محد يعرف يفسر اللي صار | {g}', 'حاولت أكون جدي وما قدرت | {g}', 'خيانة من أقرب الناس | {g}', 'القيم كله صراخ وضحك | {g}', 'سوينا كل شي إلا اللعب | {g}', 'اعتذر لفريقي عن هذا | {g}', 'خطتنا كانت حلوة.. على الورق بس | {g}', 'منو قال نسمع كلامه؟ | {g}', 'حاولنا نلعب جد وما ضبطت | {g}', 'ضاعت هيبتي | {g}'],
    scary: ['سمعت خطوات وما كان فيه أحد | {g}', 'لا تلتفت وراك | {g}', 'قلبي وقف بهاللحظة | {g}', 'كنت أحسب إني بروحي | {g}', 'أطول دقيقة بحياتي | {g}', 'طفوا الأنوار وشوفوا هذا | {g}', 'كل باب وراه مصيبة | {g}', 'ما أبي أكمل بس لازم | {g}', 'الصمت أخوف من الصوت | {g}', 'حسيت إن فيه أحد يراقبني | {g}', 'لا تفتح الباب | {g}', 'رجعت خطوة ولقيته وراي | {g}', 'ما أحد قال لي إنها جذي | {g}', 'النور طفى.. وبعدها | {g}', 'كنت أمشي على أطراف أصابعي | {g}', 'لا تلعبها بروحك بالليل | {g}'],
    fail: ['كان كل شي ماشي تمام.. لين صار هذا | {g}', 'غلطة وحدة وراح كل شي | {g}', 'خسرت كل اللي جمعته بلحظة | {g}', 'لا تسوون مثلي | {g}', 'كنت قريب من الفوز.. وخسرت | {g}', 'قالوا لي سهلة.. وطلعت العكس | {g}', 'درس تعلمته بالطريقة الصعبة | {g}', 'ثقة زايدة وهذي النتيجة | {g}', 'ثقتي الزايدة خربتها | {g}', 'راح التعب كله بلحظة | {g}', 'باقي خطوة وحدة.. وخسرت | {g}', 'ليش استعجلت؟ | {g}', 'اليوم مو يومي | {g}', 'أسوأ توقيت ممكن | {g}', 'قولوا لي إنها مو غلطتي | {g}'],
    how: ['شي كنت أتمنى أعرفه من أول | {g}', 'قبل لا تبدأ {g} شوف هذا', 'الطريقة اللي سهلت علي {g}', 'غلط يسويه وايد ناس ب{g}', 'شرح بسيط بدون تعقيد | {g}', 'خطوة خطوة | {g}', 'كيف تتحسن ب{g}', 'إعدادات أستخدمها ب{g}', 'للي توه بادي {g}', 'سويتها بنفسي.. وهذي الطريقة | {g}', 'أسهل مما تتوقع | {g}', 'كل اللي تحتاج تعرفه | {g}', 'شرح من البداية للنهاية | {g}', 'جربت أكثر من طريقة وهذي أحسنها | {g}', 'أسهل بداية ب{g}', 'أشياء تفرق معاك ب{g}', 'ليش تخسر ب{g}؟', 'وفر على نفسك وقت ب{g}', 'قبل لا تدخل القيم الياي | {g}', 'عادة صغيرة طورت لعبي ب{g}', 'إذا علقت ب{g} شوف هذا'],
    first: ['أول مرة ألعب {g}', 'جربت {g} وهذا رأيي', 'دخلت {g} وأنا ما أعرف شي', 'أول ساعة ب{g}', 'ليش الكل يلعب {g}؟', 'توني أبدأ {g}.. دعواتكم', 'هل تستاهل؟ | {g}', 'بداية رحلتي ب{g}', 'نزلت {g} وبدت المغامرة', 'ما أعرف الأزرار للحين | {g}', '{g} من الصفر', 'يقولون {g} صعبة.. خل نشوف', 'انطباعي الأول عن {g}', 'ليش ما لعبتها من قبل؟ | {g}'],
    live: ['صارت على الهوا | {g}', 'الشات ما صدق اللي صار | {g}', 'لقطة من البث | {g}', 'البث كان هادي لين صار هذا | {g}', 'قالوا بالشات لا تدخل.. ودخلت | {g}', 'لحظة خلت الشات ينفجر | {g}', 'من بث اليوم | {g}', 'لازم أقص هاللحظة من البث | {g}', 'كنا نسولف وفجأة | {g}', 'هذا اللي فاتك بالبث | {g}', 'صارت قدام الكل | {g}', 'الشات طلب هاللقطة | {g}', 'البث ما خلص على خير | {g}'],
  },
  en: {
    any: ['Just a normal day in {g}... or so I thought', "I didn't see this coming | {g}", 'What is even happening here? | {g}', 'Wait for the end | {g}', 'What would you have done? | {g}', 'I came for one game and left with a story | {g}', '{g} shows no mercy', 'One last game, I said | {g}', 'A simple plan. What could go wrong? | {g}', 'From calm to chaos in seconds | {g}', '{g}, but everything goes wrong', 'One decision changed the whole game | {g}', "You won't guess the ending | {g}", 'I should have stayed home | {g}', 'This is what happens when you play {g}', 'Luck or skill? | {g}', 'I was not ready for this | {g}', 'Never say you are safe in {g}', 'Playing it safe did not help | {g}', 'A round I will not forget | {g}', 'What do you think happens next? | {g}', 'It was normal until this | {g}', 'This changed my day | {g}', 'I had to show you this | {g}', 'Nobody told me about this | {g}', 'I tried it for you | {g}', 'Was I wrong? | {g}', 'One minute is enough | {g}', 'It got bigger than I thought | {g}', 'Tell me what you think | {g}', 'The end is not what you expect | {g}'],
    hype: ['Last one alive | {g}', "I can't believe I got out of that | {g}", 'All of them against me | {g}', 'One minute changed everything | {g}', 'My hands were shaking | {g}', 'Never give up until the last second | {g}', 'You will want to watch this twice | {g}', 'I went in with no plan | {g}', 'We came back from nothing | {g}', 'Down to the last second | {g}', 'Nobody thought we would win | {g}', 'The game turned in a moment | {g}'],
    fun: ["I couldn't stop laughing | {g}", 'My friends ruined it as usual | {g}', 'The dumbest plan that worked | {g}', 'Who taught them to play? | {g}', 'I tried to be serious | {g}', 'Betrayed by my own team | {g}', 'There is no explanation for this | {g}', 'Sorry to my team for this | {g}', 'Our plan looked great on paper | {g}', 'Serious game? No way | {g}', 'Why are you running? | {g}'],
    scary: ['I heard footsteps. Nobody was there | {g}', "Don't look behind you | {g}", 'My heart stopped here | {g}', 'I thought I was alone | {g}', 'The longest minute of my life | {g}', 'Lights off for this one | {g}', 'Silence is worse than noise | {g}', 'Something is watching me | {g}', "Don't open that door | {g}", 'I took a step back and there it was | {g}'],
    fail: ['It was all going so well... | {g}', 'One mistake and it was gone | {g}', 'I lost everything I had | {g}', "Don't do what I did | {g}", 'I was so close | {g}', 'They said it was easy | {g}', 'Five seconds of overconfidence | {g}', 'Why did I rush? | {g}', 'Worst possible timing | {g}', 'Tell me it was not my fault | {g}'],
    how: ['I wish I knew this earlier | {g}', 'Watch this before you start {g}', 'What made {g} easier for me', 'A mistake many people make in {g}', 'A simple guide | {g}', 'Step by step | {g}', 'How to get better at {g}', 'The settings I use in {g}', 'Stuck in {g}? Watch this', 'Small habits that helped me in {g}', 'Save yourself some time in {g}'],
    first: ['Playing {g} for the first time', 'I tried {g}. Here is what I think', 'I knew nothing about {g}', 'My first hour in {g}', 'Why is everyone playing {g}?', 'Is it worth it? | {g}', 'Starting {g} from zero', 'They say {g} is hard. Let us see', 'My first impressions of {g}'],
    live: ['It happened live | {g}', "Chat couldn't believe it | {g}", 'A moment from the stream | {g}', 'The stream was calm until this | {g}', 'Chat said no. I went in anyway | {g}', "From today's stream | {g}", 'You missed this on stream | {g}', 'We were just talking, then this | {g}'],
  },
};
// lines that only fit a game
const PUB_GAMEY = /قيم|جولة|فريق|لعب|اللعبة|الأزرار|البداية ب|نفوز|فزت|الفوز|عليهم|كلهم عليّ|آخر واحد|هجوم|\bgame\b|round|team|play|lost everything|alive|against me|went in/i;
const PUB_TAIL = { ar: ['', '', ' 😳', ' 🔥', ' (للنهاية)', ' 💀', ' 😂', ' 👀'], en: ['', '', ' 😳', ' 🔥', ' (watch to the end)', ' 💀', ' 😂', ' 👀'] };
const PUB_TAIL_OK = { fun: [0, 1, 6, 4, 5], how: [0, 1, 7], first: [0, 1, 7, 6], scary: [0, 1, 2, 5, 4], hype: [0, 1, 3, 2, 4], fail: [0, 1, 5, 6], live: [0, 1, 2, 3, 6], any: [0, 1, 2, 4, 7] };
const PUB_BAD = /hack|cheat|aimbot|wallhack|crack|apk|\bmod\b|free download|download|leak|nude|sex|porn|18\+|هاك|تهكير|مهكر|تحميل|كراك|سكس/i;
// words that say what a video is about. People also search for other channels' names with a game: those are left out, YouTube counts them as misleading
const pubWords = () => S12.words || (S12.words = new Set(('gameplay game games gaming guide guides tips tricks tip tutorial beginner beginners for how to in the a of and best top new update patch season event live stream funny moments moment highlights highlight clips clip fails fail wins win clutch clutches ace montage edit edits meme memes trailer review story ending boss fight fights pvp pve solo duo squad team ranked rank raid raids loot quest quests mission missions map maps weapon weapons gun guns loadout loadouts class build builds base house farm survival hardcore creative horror scary challenge days day mod mods shaders music song soundtrack settings sensitivity fps pc ps5 ps4 xbox mobile console controller keyboard mouse aim training cheap money level levels leveling xp skin skins crosshair server servers co-op coop multiplayer campaign walkthrough part full episode first time playthrough no commentary 2024 2025 2026 2027 easter eggs secrets secret hidden locations location keys key traders wipe extraction extracts armor ammo operator operators attack defense strats castle city village seed seeds redstone tutorials ideas speedrun world record vs shorts tiktok strategy tier list beta alpha demo dlc zombies battle royale '
  + 'شرح شروحات طريقة كيف كيفية تعلم للمبتدئين المبتدئين احترف احتراف بث مباشر بثوث مقاطع مقطع مضحك مضحكة لحظات لحظة ضحك طقطقه طقطقة تحدي تحديات رعب مرعب قصة قصه نهاية بداية البداية حلقة الحلقة جزء الجزء الاول الأول يوم ايام أيام هاردكور سرفايفل بناء بيت بيوت قلعة مدينة قرية خريطة ماب مابات سلاح اسلحة أسلحة افضل أفضل اقوى أقوى احسن أحسن اسرع أسرع اعدادات إعدادات حساسية تحديث التحديث الجديد جديد جديدة موسم الموسم رانك تصنيف سولو سكواد فريق ثنائي مهمة مهمات المهمات رشات كلاش كلتش قتال فوز خسارة لعب العاب ألعاب لعبة نصايح نصائح اسرار أسرار حيل مزرعة ذهب فلوس لفل مستوى جوال موبايل كمبيوتر بي سي بلايستيشن اكسبوكس سوني عربي بالعربي مترجم اونلاين تجربة تجميع زومبي وحوش زعيم الزعيم باتل رويال').split(' ').map((w) => plain(w))));
const strHash = (s) => { let h = 5381; for (let i = 0; i < s.length; i++) h = (h * 33 ^ s.charCodeAt(i)) >>> 0; return h; };
function pubUsed() { if (!S12.used) { let l = null; try { l = JSON.parse(S12.raw || '[]'); } catch (e) { l = null; } S12.used = Array.isArray(l) ? l.filter(Number.isFinite) : []; } return S12.used; }
const pick = (l) => l[Math.floor(Math.random() * l.length)];
const pubIsGame = () => S12.kind === 'game';
function pubGame() {
  const raw = S12.game == null ? (S.clip.game || '').replace(/\.exe$/i, '').trim() : S12.game.trim(); if (S12.kind === 'other') return { en: raw, ar: raw };
  const g = PUB_GAMES.find((x) => x[0].test(raw) || x[1].toLowerCase() === raw.toLowerCase() || plain(x[2]) === plain(raw)), nice = raw.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/[_-]+/g, ' ').replace(/\b(win64|shipping|client|launcher)\b/gi, '').trim();
  return g ? { en: g[1], ar: g[2] } : { en: nice, ar: nice };
}
// a line fits: what is not a game gets no game's words, and a line built on the name needs one
const pubLineOk = (f, name) => { const tail = /\|\s*\{g\}\s*$/.test(f); return pubIsGame() ? !!name || tail : tail && !PUB_GAMEY.test(f); };
// every title that can be made now; the ones already given are left out until all have been
function pubTitles(n) {
  const g = pubGame(), L = S12.lang, used = pubUsed(), at = new Map(used.map((h, i) => [h, i])), moods = (S12.mood === 'any' ? ['any'] : S12.mood === 'live' ? ['live'] : [S12.mood, 'any']), name = L === 'ar' ? g.ar : g.en, out = [];
  const put = (f, tail = '') => { const fill = (x) => x.replace(/\{g\}/g, name || (L === 'ar' ? 'اللعبة' : 'the game')).replace(/\s+/g, ' ').trim(), t = fill((name ? f : f.replace(/\s*\|\s*\{g\}/, '')) + tail), k = strHash(fill(f)); // the same line with another ending counts as given
    if (t.length <= 95) { return { t, k, old: at.has(k) ? at.get(k) + 1 : 0 }; } return null; };
  const own = [], w = S12.what.trim().replace(/\s+/g, ' ').slice(0, 60);
  if (w) for (const f of L === 'ar' ? ['{w} | {g}', '{w}.. وشوفوا اللي صار | {g}', '{w} 😳 | {g}', '{w} (للنهاية) | {g}', '{w}! | {g}', 'قصة: {w} | {g}'] : ['{w} | {g}', '{w}... and then this | {g}', '{w} 😳 | {g}', '{w} (watch to the end) | {g}', '{w}. I still can’t believe it | {g}']) own.push(put(f.replace('{w}', () => w)));
  const rest = []; for (const m of new Set(moods)) for (const f of PUB_LINES[L][m]) if (pubLineOk(f, name)) for (const i of new Set(PUB_TAIL_OK[m])) { const x = put(f, PUB_TAIL[L][i]); if (x) rest.push({ ...x, f, m }); }
  const sort = (l) => l.filter((x) => x && x.t).map((x) => ({ ...x, r: Math.random() })).sort((a, b) => a.old - b.old || (a.m === 'any') - (b.m === 'any') || a.r - b.r), had = new Set();
  for (const x of sort(own)) if (!x.old && !had.has(x.k) && out.length < Math.ceil(n / (w ? 2 : 3))) { had.add(x.k); out.push(x); }
  for (const x of sort(rest)) { if (out.length >= n) break; if (had.has(x.f)) continue; had.add(x.f); out.push(x); } // one of each line, not the same with another ending
  S12.used = used.filter((h) => !out.some((x) => x.k === h)).concat(out.map((x) => x.k)).slice(-3000); call('stTitles', JSON.stringify(S12.used)).catch(() => {});
  return out.sort(() => Math.random() - 0.5).map((x) => x.t);
}
// what people search for, most asked first
function pubRank() {
  const g = pubGame(), score = new Map(), names = [g.en, g.ar].filter(Boolean).map(plain), parts = [...new Set(names.flatMap((x) => x.split(' ')).filter((x) => x.length > 3))];
  (S12.lists || []).forEach((l, k) => (l || []).forEach((s, i) => { const t = s.toLowerCase().trim(), p = plain(t); if (PUB_BAD.test(t) || t.length > 45 || !(names.some((x) => p.includes(x)) || parts.some((x) => p.includes(x)))) return; const own = new Set(names.flatMap((x) => x.split(' '))); if (pubIsGame() && !p.split(/[\s:،,.\-]+/).every((w) => !w || own.has(w) || pubWords().has(w) || /^\d{1,4}$/.test(w))) return; score.set(t, (score.get(t) || 0) + 12 - i + (k < 2 ? 6 : 0)); }));
  return [...score].sort((a, b) => b[1] - a[1]).map((x) => x[0]);
}
const hashOf = (s) => { const w = s.replace(/[^\p{L}\p{N}\s]/gu, ' ').trim().split(/\s+/).filter(Boolean); return w.length && w.length < 4 ? '#' + w.join(hasArabic(s) ? '_' : '') : ''; };
// the first ones stay (they are the most used); the others change with every press
function turned(list, fixed, n, turn) { const a = list.slice(0, fixed), b = list.slice(fixed), k = Math.max(0, n - a.length); return b.length <= k ? list.slice(0, n) : [...a, ...Array.from({ length: k }, (_, i) => b[(turn * k + i) % b.length])]; }
function pubHashes() {
  const g = pubGame(), p = S12.plat, R = pubRank(), G = pubIsGame(), took = [...S12.took], base = [...new Set([hashOf(g.en.replace(/\s\d$/, '')) || '#' + g.en.replace(/[^\p{L}\p{N}]/gu, ''), hashOf(g.ar)])].filter((x) => x.length > 1);
  const top = p === 'tt' ? (G ? ['#fyp', '#gaming', '#اكسبلور', '#foryou', '#gamingontiktok'] : ['#fyp', '#اكسبلور', '#foryou', '#ترند']) : p === 'sh' ? (G ? ['#shorts', '#gaming', '#قيمنق'] : ['#shorts', '#ترند']) : G ? ['#gaming', '#gameplay', '#قيمنق'] : [], more = R.map(hashOf).filter((x) => x.length > 3 && x.length < 26);
  const all = [...new Map([...(p === 'yt' ? base : top.slice(0, 1)), ...(p === 'yt' ? top.slice(0, 1) : base), ...more, ...top.slice(1)].map((x) => [x.toLowerCase(), x])).values()]; return [...took, ...turned(all, 3, Math.max(3, (p === 'tt' ? 6 : 8) - took.length), S12.turn).filter((x) => !took.includes(x))];
}
function pubTags() {
  const g = pubGame(), R = pubRank(), add = !g.en || !pubIsGame() || (S12.lists && R.length > 9) ? [] : ['gameplay', 'highlights', 'funny moments', 'tips', 'live'].map((x) => g.en.toLowerCase() + ' ' + x).concat(['شرح', 'لحظات', 'للمبتدئين', 'بث', 'مقاطع'].map((x) => g.ar + ' ' + x));
  const all = [...new Set([g.en.toLowerCase(), g.ar, ...R, ...add, ...(pubIsGame() ? ['gaming', 'قيمنق', 'العاب'] : [])].filter((x) => x && x.length <= 30))], out = []; let n = 0;
  for (const t of turned(all, 8, 40, S12.turn)) { const c = t.length + 3; if (n + c > 480) continue; n += c; out.push(t); } return out; // YouTube takes 500 letters in all
}
function pubAsk() {
  const g = pubGame(); if (!g.en) { S12.state = 'nogame'; return; } const m = { any: ['', ''], hype: ['highlights', 'لحظات'], fun: ['funny', 'مضحك'], scary: ['scary', 'رعب'], fail: ['fails', 'مقالب'], how: ['tips', 'شرح'], first: ['for beginners', 'للمبتدئين'], live: ['live', 'بث'] }[S12.mood];
  const q = [...new Set(pubIsGame() ? [g.en, g.ar, `${g.en} ${m[0] || 'gameplay'}`, `${g.ar} ${m[1] || 'مقاطع'}`, `${g.en} best`, `${g.ar} افضل`] : [g.ar, `${g.ar} ${m[1] || 'شرح'}`, `${g.ar} طريقة`])], key = q.join('|'); if (S12.key === key && S12.state === 'live') return;
  S12.key = key; S12.lists = null; S12.state = 'busy'; call('stSuggest', ++S12.ask, q).catch(() => onSuggest({ id: S12.ask, lists: [] }));
}
function onSuggest(d) { if (d.id !== S12.ask) return; S12.lists = d.lists || []; S12.state = pubRank().length ? 'live' : 'off'; pubDraw(false); }
const PUB_LANDS = [['KW', 'الكويت', 'Kuwait'], ['SA', 'السعودية', 'Saudi Arabia'], ['AE', 'الإمارات', 'UAE'], ['QA', 'قطر', 'Qatar'], ['BH', 'البحرين', 'Bahrain'], ['OM', 'عمان', 'Oman'], ['EG', 'مصر', 'Egypt'], ['IQ', 'العراق', 'Iraq'], ['US', 'أمريكا', 'USA']];
const trendTag = (q) => { const w = q.replace(/[^\p{L}\p{N}\s]/gu, ' ').trim().split(/\s+/).filter(Boolean); return w.length && w.length < 5 ? '#' + w.join(hasArabic(q) ? '_' : '') : ''; };
function trendAsk() { S12.trends = null; trendDraw(); call('stTrends', ++S12.trendAsk0, S12.geo).catch(() => onTrends({ id: S12.trendAsk0, list: null })); }
S12.trendAsk0 = 0;
function onTrends(d) { if (d.id !== S12.trendAsk0) return; S12.trends = d.list || []; trendDraw(); }
function trendDraw() {
  const b = $('pubN'); if (!b) return; const l = (S12.trends || []).map((t) => ({ ...t, h: trendTag(t.q) })).filter((t) => t.h && !PUB_BAD.test(t.q));
  b.innerHTML = !S12.trends ? `<span class="dim">${T('نجيب الترند...', 'Getting the trends...')}</span>` : l.length ? l.map((t) => `<button class="chip${S12.took.has(t.h) ? ' on' : ''}" data-tn="${esc(t.h)}" aria-pressed="${S12.took.has(t.h)}" title="${esc(t.news || t.q)}"><bdi>${esc(t.h)}</bdi></button>`).join('') : `<span class="dim">${T('ما وصلنا للترند الحين. تأكد من النت وجرّب بعد شوي.', "Couldn't get the trends now. Check the internet and try again shortly.")}</span>`;
}
async function pubCopy(t, b) { let ok = false; try { await navigator.clipboard.writeText(t); ok = true; } catch (e) { const a = document.createElement('textarea'); a.value = t; document.body.appendChild(a); a.select(); try { ok = document.execCommand('copy'); } catch (e2) { ok = false; } a.remove(); } if (ok && b.isConnected) { const s = b.textContent; b.textContent = T('انتسخ ✓', 'Copied ✓'); setTimeout(() => { if (b.isConnected) b.textContent = s; }, 1300); } }
function pubDraw(fresh) {
  const box = $('pub12'); if (!box) return; if (fresh) S12.titles = pubTitles(6);
  const H = pubHashes(), G = pubTags(), st = { busy: T('نشوف شنو يبحث عنه الناس الحين...', 'Checking what people search for now...'), live: T('من بحث الناس باليوتيوب الحين، والأكثر أول.', 'From what people search for on YouTube now, most asked first.'), off: T('ما وصلنا لبحث الناس الحين، فهذي قائمة عامة. تأكد من النت واضغط «غيّرها».', "We couldn't reach YouTube's searches now, so this is a general list. Check the internet and press “Change”."), nogame: pubIsGame() ? T('اكتب اسم اللعبة فوق عشان نجيب هاشتاقاتها.', 'Type the game above to get its hashtags.') : T('اكتب موضوع الفيديو فوق عشان نجيب هاشتاقاته.', 'Type what the video is about above to get its hashtags.') }[S12.state] || '';
  $('pubT').innerHTML = S12.titles.map((t, i) => `<div class="pub-row"><span dir="auto">${esc(t)}</span><button class="btn small" data-pc="${i}">${T('انسخ', 'Copy')}</button></div>`).join('');
  $('pubH').textContent = H.join(' ') || '–'; $('pubG').textContent = G.join('، '); $('pubS').textContent = st; $('pubTagBox').hidden = S12.plat === 'tt';
}
function pubOpen() {
  if (S.playing) pause(); if (!S12.langSet) S12.lang = S12.langSet = EN ? 'en' : 'ar'; if (!S12.kind) S12.kind = pubGame().en ? 'game' : 'other'; if (S12.game == null) S12.game = pubGame()[EN ? 'en' : 'ar']; if (S.P.vertical.on && S12.plat === 'yt') S12.plat = 'sh';
  const seg = (k, cur, l) => `<div class="seg wrap" data-pk="${k}">${l.map(([v, ar, en]) => `<button data-v="${v}" class="${cur === v ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`;
  modal(T('عناوين وهاشتاقات', 'Titles and hashtags'), `<div class="pub12" id="pub12"><div class="grid2">${fld(S12.kind === 'game' ? T('اسم اللعبة', 'Game') : T('موضوع الفيديو', 'What the video is about'), null, `<input type="text" id="pubGame" dir="auto" maxlength="40" value="${esc(S12.game)}">`)}${fld(T('شنو صار بالفيديو؟ (اختياري)', 'What happens in it? (optional)'), null, `<input type="text" id="pubWhat" dir="auto" maxlength="60" value="${esc(S12.what)}" placeholder="${T('مثال: خسرت كل أغراضي', 'e.g. I lost all my gear')}">`)}</div>
    <div class="pub-segs">${seg('kind', S12.kind, [['game', 'فيديو لعبة', 'A game'], ['other', 'شي ثاني', 'Something else']])}${seg('plat', S12.plat, [['yt', 'يوتيوب', 'YouTube'], ['sh', 'شورتس', 'Shorts'], ['tt', 'تيك توك', 'TikTok']])}${seg('lang', S12.lang, [['ar', 'عناوين عربي', 'Arabic titles'], ['en', 'عناوين إنجليزي', 'English titles']])}</div>${seg('mood', S12.mood, PUB_MOODS)}
    <div class="pub-h"><b>${T('عناوين', 'Titles')}</b><button class="btn small" id="pubMore"><svg><use href="#i-magic"/></svg>${T('عناوين غيرها', 'Other titles')}</button></div><div id="pubT"></div>
    <div class="pub-h"><b>${T('هاشتاقات', 'Hashtags')}</b><button class="btn small ghost" id="pubTurn">${T('غيّرها', 'Change')}</button><button class="btn small" id="pubCH">${T('انسخ', 'Copy')}</button></div><p class="pub-txt" id="pubH" dir="auto"></p>
    <div class="pub-h"><b>${T('ترند اليوم', "Today's trends")}</b><select id="pubGeo" aria-label="${T('البلد', 'Country')}">${PUB_LANDS.map(([v, ar, en]) => `<option value="${v}"${v === S12.geo ? ' selected' : ''}>${T(ar, en)}</option>`).join('')}</select></div><div class="chips" id="pubN"></div><div class="foot">${T('هذا أكثر شي يبحث عنه الناس بقوقل اليوم. اضغط على اللي له علاقة بفيديوك وينضاف لهاشتاقاتك. إذا ما له علاقة لا تحطه، لأنه ممكن يضر فيديوك.', 'What people search for most on Google today. Press one that fits your video to add it. Leave out what has nothing to do with it: that can hurt your video.')}</div>
    <div id="pubTagBox"><div class="pub-h"><b>${T('تاقات اليوتيوب', 'YouTube tags')}</b><button class="btn small" id="pubCG">${T('انسخ', 'Copy')}</button></div><p class="pub-txt" id="pubG" dir="auto"></p></div><div class="foot" id="pubS" role="status"></div></div>`, T('تمام', 'Done'), { noCancel: true, wide: true });
  const box = $('pub12'), later = debounce(() => { pubAsk(); pubDraw(true); }, 500);
  $('pubGame').oninput = (e) => { S12.game = e.target.value; later(); }; $('pubWhat').oninput = (e) => { S12.what = e.target.value; later(); };
  box.querySelectorAll('[data-pk]').forEach((g) => { g.onclick = (e) => { const b = e.target.closest('button'); if (!b) return; const k = g.dataset.pk; S12[k] = b.dataset.v; g.querySelectorAll('button').forEach((x) => x.classList.toggle('on', x === b)); if (k === 'kind') { closeModal(true); setTimeout(pubOpen); return; } if (k === 'mood') pubAsk(); pubDraw(k !== 'plat'); }; });
  $('pubMore').onclick = () => pubDraw(true); $('pubTurn').onclick = () => { S12.turn++; if (S12.state === 'off') { S12.key = ''; pubAsk(); } pubDraw(false); };
  $('pubT').onclick = (e) => { const b = e.target.closest('[data-pc]'); if (b) pubCopy(S12.titles[+b.dataset.pc], b); }; $('pubCH').onclick = (e) => pubCopy(pubHashes().join(' '), e.currentTarget); $('pubCG').onclick = (e) => pubCopy(pubTags().join(', '), e.currentTarget);
  $('pubGeo').onchange = (e) => { S12.geo = e.target.value; trendAsk(); }; $('pubN').onclick = (e) => { const b = e.target.closest('[data-tn]'); if (!b) return; const h = b.dataset.tn; if (S12.took.has(h)) S12.took.delete(h); else S12.took.add(h); trendDraw(); pubDraw(false); };
  pubAsk(); pubDraw(true); if (S12.trends && S12.trends.length) trendDraw(); else trendAsk();
}
