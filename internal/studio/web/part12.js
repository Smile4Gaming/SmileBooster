/* Taking a green (or blue) background away, and titles, hashtags and tags for a video.
   It comes before studio.js: nothing here runs until the page is up. */

var S12 = { used: null, plat: 'yt', lang: 'ar', mood: 'any', what: '', game: '', turn: 0, ask: 0, lists: null, state: '', titles: [] };

/* ------------------------------------------------------------ a green background: a table says how much of each colour stays, the same one when saving (pip.go) */
const bgKeyOf = (o) => { const k = o && o.style && o.style.key; return k && /^#[0-9a-f]{6}$/i.test(k.c || '') ? { c: k.c.toLowerCase(), t: clamp(k.t == null ? 50 : +k.t || 0, 0, 100), s: clamp(k.s == null ? 35 : +k.s || 0, 0, 100) } : null; };
const hexRGB = (h) => [1, 3, 5].map((i) => parseInt(h.substr(i, 2), 16) / 255);
const keyColor = (o) => (bgKeyOf(o) && !o.style.key.keep ? { amount: 100, ...(o.color || {}), spill: hexRGB(o.style.key.c)[2] > hexRGB(o.style.key.c)[1] ? 'b' : 'g' } : o.color || { amount: 100 });
const chromaOf = (r, g, b) => { const y = 0.2126 * r + 0.7152 * g + 0.0722 * b; return [(b - y) / 1.8556, (r - y) / 1.5748]; };
const MATTES = new Map();
function matteFor(k) {
  const id = JSON.stringify(k), had = MATTES.get(id); if (had) return had;
  const N = LUT_N, out = new Uint8Array(N * N * N * 3), q = chromaOf(...hexRGB(k.c)), len = Math.max(0.02, Math.hypot(...q)), u = [q[0] / len, q[1] / len], hi = 0.82 - k.t * 0.0068, lo = hi - (0.03 + k.s * 0.0045) * (hi + 0.25);
  let i = 0;
  for (let z = 0; z < N; z++) for (let y = 0; y < N; y++) for (let x = 0; x < N; x++, i += 3) {
    const c = chromaOf(x / (N - 1), y / (N - 1), z / (N - 1)), along = (c[0] * u[0] + c[1] * u[1]) / len, off = Math.abs(c[0] * u[1] - c[1] * u[0]) / len; // how far towards the background's colour, and beside it
    let e = clamp((hi - (along - off * 0.75)) / Math.max(0.01, hi - lo), 0, 1); e = e * e * (3 - 2 * e); out[i] = out[i + 1] = out[i + 2] = Math.round(e * 255);
  }
  if (MATTES.size > 30) MATTES.delete(MATTES.keys().next().value); MATTES.set(id, out); return out;
}
const KEYLUTS = new WeakMap(); // colours and what stays of them, together for the preview
function keyLut(lut, k) {
  const m = matteFor(k); let by = KEYLUTS.get(lut); if (!by) KEYLUTS.set(lut, by = new Map()); let t = by.get(m); if (t) return t;
  t = new Uint8Array(LUT_N ** 3 * 4); for (let i = 0, a = 0, b = 0; i < t.length; i += 4, a += 3) { t[i] = lut[a]; t[i + 1] = lut[a + 1]; t[i + 2] = lut[a + 2]; t[i + 3] = m[b]; b += 3; }
  if (by.size > 6) by.clear(); by.set(m, t); return t;
}
// the background's own colour: what most of the picture's edge is
function keyGuess(o) {
  const p = pipPlayer(o), v = p && p.el; if (!v || v.readyState < 2 || !v.videoWidth) return '';
  const c = document.createElement('canvas'); c.width = 64; c.height = 36; const x = c.getContext('2d', { willReadFrequently: true }); x.drawImage(v, 0, 0, 64, 36); let d; try { d = x.getImageData(0, 0, 64, 36).data; } catch (e) { return ''; }
  const box = new Map(); for (let j = 0; j < 36; j++) for (let i = 0; i < 64; i++) { if (i > 5 && i < 58 && j > 4) continue; const q = (j * 64 + i) * 4, r = d[q], g = d[q + 1], b = d[q + 2]; if (Math.max(g, b) < 50 || Math.max(g, b) - r < 25 || Math.abs(g - b) < 20) continue; const k = (r >> 5) + ',' + (g >> 5) + ',' + (b >> 5), e = box.get(k) || [0, 0, 0, 0]; e[0]++; e[1] += r; e[2] += g; e[3] += b; box.set(k, e); }
  const e = [...box.values()].sort((a, b) => b[0] - a[0])[0]; return e && e[0] > 20 ? '#' + e.slice(1).map((n) => Math.round(n / e[0]).toString(16).padStart(2, '0')).join('') : '';
}
function keySet(o, on) {
  if (!on) { commit(() => { delete o.style.key; }, T('رجعت الخلفية', 'Brought the background back')); return; }
  const c = keyGuess(o);
  commit(() => { o.style = o.style || {}; o.style.key = { c: c || '#00b140', t: 50, s: 35 }; o.style.shape = 'rect'; o.style.bw = 0; }, T('شلت الخلفية', 'Took the background away'));
  if (!c) toast(T('ما عرفنا لون الخلفية بروحنا. اختاره من مربع اللون.', "We couldn't tell the background's colour. Pick it in the colour box."));
}
function keyFields(o) {
  const k = bgKeyOf(o), st = o.style || {};
  return `<div class="key12"><label class="chk"><input type="checkbox" id="kbOn" ${k ? 'checked' : ''}> ${T('شيل الخلفية الخضرا أو الزرقا', 'Take the green or blue background away')}</label>${k ? `<div class="row"><input type="color" id="kbC" value="${k.c}" aria-label="${T('لون الخلفية', 'Background colour')}"><button class="btn small" id="kbAuto">${T('اعرف اللون بروحك', 'Find the colour')}</button></div>
    ${fld(T('القوة', 'Strength'), k.t + '%', `<input type="range" id="kbT" data-unit="%" min="0" max="100" step="1" value="${k.t}">`)}${fld(T('نعومة الأطراف', 'Soft edges'), k.s + '%', `<input type="range" id="kbS" data-unit="%" min="0" max="100" step="1" value="${k.s}">`)}
    <label class="chk"><input type="checkbox" id="kbFix" ${st.key.keep ? '' : 'checked'}> ${T('شيل انعكاس اللون من الأطراف', 'Take its colour off the edges')}</label><div class="foot">${T('إذا باقي أخضر زوّد القوة، وإذا انمسح جزء منك نقّصها.', 'If green is left, raise the strength; if a part of you is gone, lower it.')}</div>` : ''}</div>`;
}
function bindKeyBg(box, o, liveU, done) {
  const q = (id) => box.querySelector('#' + id); if (!q('kbOn')) return; q('kbOn').onchange = () => keySet(o, q('kbOn').checked); if (!q('kbC')) return;
  q('kbC').onchange = () => commit(() => { o.style.key.c = q('kbC').value; }); q('kbFix').onchange = () => commit(() => { if (q('kbFix').checked) delete o.style.key.keep; else o.style.key.keep = true; });
  q('kbAuto').onclick = () => { const c = keyGuess(o); if (c) commit(() => { o.style.key.c = c; }); else toast(T('ما لقينا خلفية خضرا أو زرقا بهاللقطة.', 'No green or blue background in this frame.')); };
  for (const [id, k] of [['kbT', 't'], ['kbS', 's']]) { q(id).oninput = liveU(() => { o.style.key[k] = +q(id).value; const b = q(id).closest('.fld').querySelector('label b'); if (b) b.textContent = q(id).value + '%'; }); q(id).onchange = done; }
}
function renderGreen(body) {
  const L = S.P.overlays.filter((o) => o.kind === 'video' && !bumpKindOf(o.src));
  body.innerHTML = `<h4>${T('عندك فيديو خلفيته خضرا؟ حطه فوق فيديوك، والخلفية تروح وتبقى الصورة بس.', 'Have a video with a green background? Put it over yours: the background goes and only the subject stays.')}</h4><button class="btn primary wide" id="gnAdd"><svg><use href="#i-plus"/></svg>${T('اختار الفيديو الأخضر', 'Pick the green video')}</button>
    ${L.length ? `<h4 style="margin-top:14px">${T('الفيديوهات اللي فوق', 'Videos on top')}</h4>${L.map((o) => `<div class="list-item"><span class="nm" dir="auto">${esc((mediaOf(o.src) || {}).name || '')}</span><button class="btn small${bgKeyOf(o) ? ' on' : ''}" data-gn="${o.id}" aria-pressed="${!!bgKeyOf(o)}">${bgKeyOf(o) ? T('انشالت ✓', 'Gone ✓') : T('شيل الخلفية', 'Take it away')}</button></div>`).join('')}` : `<div class="foot" style="margin-top:12px">${T('مثال: لقطة ضحك خلفيتها خضرا، أو كاميرتك إذا وراك قماش أخضر.', 'For example a funny clip with a green background, or your camera with a green cloth behind you.')}</div>`}`;
  $('gnAdd').onclick = async () => { const got = (await binKeep(await call('stMediaAdd').catch(() => []) || [])).filter((m) => m.kind === 'video'); if (!got.length) return; addPip(got[0], S.t); keyWhenReady(S.sel.id); setRail('green'); };
  body.querySelectorAll('[data-gn]').forEach((b) => { b.onclick = () => { const o = L.find((x) => x.id === b.dataset.gn), off = !!bgKeyOf(o); if (!off && (S.t < o.start || S.t >= o.end)) seek(o.start + 0.1); select('ov', o.id); if (off) keySet(o, false); else keyWhenReady(o.id); }; });
}
// the picture has to be there before its background's colour can be told
function keyWhenReady(id, n = 0) {
  const o = S.P.overlays.find((x) => x.id === id); if (!o) return; const v = (pipPlayer(o) || {}).el;
  if (n < 25 && !(v && v.readyState >= 2 && !v.seeking && keyGuess(o))) { setTimeout(() => keyWhenReady(id, n + 1), 200); return; } keySet(o, true); if (S.rail === 'green') renderRail();
}

/* ------------------------------------------------------------ titles, hashtags and tags */
// [what the clip's game name looks like, English, Arabic]
const PUB_GAMES = [[/tarkov/i, 'Escape from Tarkov', 'تاركوف'], [/rainbow|r6|siege/i, 'Rainbow Six Siege', 'رينبو سكس'], [/minecraft|javaw/i, 'Minecraft', 'ماين كرافت'], [/dayz/i, 'DayZ', 'داي زد'], [/warzone|cod|call.?of.?duty/i, 'Call of Duty', 'كول اوف ديوتي'], [/fortnite/i, 'Fortnite', 'فورتنايت'], [/valorant/i, 'Valorant', 'فالورانت'], [/gta|fivem/i, 'GTA', 'قراند'], [/apex|r5apex/i, 'Apex Legends', 'ابكس'], [/cs2|counter/i, 'Counter-Strike 2', 'كاونتر سترايك'], [/pubg|tslgame/i, 'PUBG', 'ببجي'], [/rust/i, 'Rust', 'رست'], [/league/i, 'League of Legends', 'ليق اوف ليجندز'], [/rocket/i, 'Rocket League', 'روكيت ليق'], [/roblox/i, 'Roblox', 'روبلوكس'], [/overwatch/i, 'Overwatch 2', 'اوفر واتش'], [/elden/i, 'Elden Ring', 'الدن رينق'], [/(ea.?sports|fifa|fc2\d)/i, 'EA FC', 'فيفا'], [/phasmo/i, 'Phasmophobia', 'فازموفوبيا'], [/lethal/i, 'Lethal Company', 'ليثل كومباني'], [/among/i, 'Among Us', 'امونق اس'], [/battlefield|bf\d/i, 'Battlefield', 'باتلفيلد'], [/arc.?raiders/i, 'ARC Raiders', 'ارك ريدرز'], [/red.?dead|rdr/i, 'Red Dead Redemption 2', 'ريد ديد'], [/dead.?by/i, 'Dead by Daylight', 'ديد باي ديلايت'], [/the.?forest|sons.?of/i, 'Sons of the Forest', 'سونز اوف ذا فورست']];
const PUB_MOODS = [['any', 'عام', 'General'], ['hype', 'حماس وفوز', 'Hype'], ['fun', 'ضحك', 'Funny'], ['scary', 'رعب وتوتر', 'Tense'], ['fail', 'فشل', 'Fails'], ['how', 'شرح', 'Guide'], ['first', 'أول تجربة', 'First try'], ['live', 'مقتطف بث', 'Stream clip']];
// {g} is the game. Nothing here claims what the program can't know (a record, a number, the best in the world).
const PUB_LINES = {
  ar: {
    any: ['يوم عادي ب{g}.. أو جذي كنت أحسب', 'هاللحظة ما توقعتها أبد | {g}', 'شنو قاعد يصير هني؟ | {g}', 'خلوكم معاي للنهاية | {g}', 'لو كنت مكاني شنو بتسوي؟ | {g}', 'دخلت {g} وطلعت بقصة', '{g} ما ترحم أحد', 'كل ما أقول بس آخر قيم | {g}', 'صار اللي ما كان بالحسبان | {g}', 'قلت أجرب.. وندمت؟ | {g}', '{g} بس كل شي يخترب', 'خطة بسيطة وش ممكن يصير | {g}', 'اللعبة هذي بتجنني | {g}', 'من الهدوء للفوضى بثواني | {g}', 'شوفوا شلون انتهت | {g}', 'ما كنت مستعد لهذا | {g}', 'كل ثانية لها حساب ب{g}', 'صدفة ولا حظ؟ | {g}', 'هذا اللي يصير لما تلعب {g}', 'ارجعوا وشوفوها مرة ثانية | {g}', 'بديت القيم وأنا مرتاح | {g}', 'قرار واحد غير القيم كله | {g}', 'ليش أحب {g}؟ شوف هذا', 'ما راح تتوقع النهاية | {g}', 'يا ليتني سجلت من البداية | {g}', '{g} بأغرب حالاتها', 'اللي صار بعدها ما يتصدق | {g}', 'لعبت بهدوء وما نفع | {g}', 'تتوقعون شنو بيصير؟ | {g}', 'خطوة وحدة زيادة وكان خلصنا | {g}', 'جولة ما تنتسى | {g}', 'مع {g} لا تقول ضمنت', 'هذي ليش صارت لي أنا؟ | {g}', 'لحظات من {g} تستاهل'],
    hype: ['قلبت القيم وهو خسران | {g}', 'آخر واحد حي.. والباقي عليّ | {g}', 'ما صدقت إني طلعت منها | {g}', 'كلهم عليّ وأنا بروحي | {g}', 'هدوء.. وبعدها هجوم | {g}', 'دقيقة وحدة غيرت كل شي | {g}', 'إيدي ترجف من الحماس | {g}', 'لا تستسلم لين آخر ثانية | {g}', 'هاللقطة تستاهل تنشاف مرتين | {g}', 'دخلت عليهم بدون خطة | {g}', 'لحقتها بآخر ثانية | {g}', 'ما أحد كان يتوقع نفوز | {g}', 'اليوم كان يومي | {g}', 'رجعنا من بعيد | {g}', 'القيم انقلب بلحظة | {g}', 'كنت أحسبها راحت علينا | {g}', 'خلص الذخيرة وبدا الحماس | {g}', 'سكت الكل وركزت | {g}'],
    fun: ['ما قدرت أكمل من الضحك | {g}', 'الشباب خربوها كالعادة | {g}', 'ليش لازم نلعب مع هذيل | {g}', 'أغبى خطة ومشت معانا | {g}', 'منو علمهم يلعبون | {g}', 'سوالفنا أهم من القيم | {g}', 'صار شي ما له تفسير | {g}', 'حاولت أكون جدي وما قدرت | {g}', 'خيانة من أقرب الناس | {g}', 'القيم كله صراخ وضحك | {g}', 'سوينا كل شي إلا اللعب | {g}', 'ليش قاعد تركض وين رايح؟ | {g}', 'اعتذر لفريقي عن هذا | {g}', 'خطتنا كانت على الورق حلوة | {g}', 'اللعبة تطقطق علينا | {g}', 'منو قال نسمع كلامه؟ | {g}', 'قيم جدي؟ لا والله | {g}', 'ضاعت هيبتي | {g}'],
    scary: ['سمعت خطوات وما كان فيه أحد | {g}', 'لا تلتفت وراك | {g}', 'قلبي وقف بهاللحظة | {g}', 'كنت أحسب إني بروحي | {g}', 'أطول دقيقة بحياتي | {g}', 'طفوا الأنوار وشوفوا هذا | {g}', 'كل باب وراه مصيبة | {g}', 'ما أبي أكمل بس لازم | {g}', 'الصمت أخوف من الصوت | {g}', 'حسيت إن فيه أحد يراقبني | {g}', 'لا تفتح الباب | {g}', 'رجعت خطوة ولقيته وراي | {g}', 'ما أحد قال لي إنها جذي | {g}', 'النور طفى.. وبعدها | {g}', 'كنت أمشي على أطراف أصابعي | {g}', 'لا تلعبها بروحك بالليل | {g}'],
    fail: ['كان كل شي ماشي تمام.. لين | {g}', 'غلطة وحدة وراح كل شي | {g}', 'خسرت كل اللي جمعته | {g}', 'لا تسوون مثلي | {g}', 'كنت قريب وايد | {g}', 'قالوا سهلة | {g}', 'درس تعلمته بالطريقة الصعبة | {g}', 'خمس ثواني ثقة زايدة | {g}', 'ثقتي الزايدة خربتها | {g}', 'راح التعب كله بلحظة | {g}', 'مرحلة وحدة وتخلص.. وخسرت | {g}', 'ليش استعجلت؟ | {g}', 'اليوم مو يومي | {g}', 'أسوأ توقيت ممكن | {g}', 'أقنعوني إنها مو غلطتي | {g}'],
    how: ['شي كنت أتمنى أعرفه من أول | {g}', 'قبل لا تبدأ {g} شوف هذا', 'الطريقة اللي سهلت علي {g}', 'غلط يسويه وايد ناس ب{g}', 'شرح بسيط بدون تعقيد | {g}', 'خطوة خطوة | {g}', 'كيف تتحسن ب{g}', 'إعدادات أستخدمها ب{g}', 'للي توه بادي {g}', 'أسهل بداية ب{g}', 'أشياء تفرق معاك ب{g}', 'ليش تخسر ب{g}؟', 'وفر على نفسك وقت ب{g}', 'قبل لا تدخل القيم الياي | {g}', 'عادة صغيرة طورت لعبي ب{g}', 'إذا علقت ب{g} شوف هذا'],
    first: ['أول مرة ألعب {g}', 'جربت {g} وهذا رأيي', 'دخلت {g} وأنا ما أعرف شي', 'أول ساعة ب{g}', 'ليش الكل يلعب {g}؟', 'توني أبدأ {g}.. دعواتكم', 'هل تستاهل؟ | {g}', 'بداية رحلتي ب{g}', 'نزلت {g} وبدت المغامرة', 'ما أعرف الأزرار للحين | {g}', '{g} من الصفر', 'يقولون {g} صعبة.. خل نشوف', 'انطباعي الأول عن {g}', 'ليش ما لعبتها من قبل؟ | {g}'],
    live: ['صارت على الهوا | {g}', 'الشات ما صدق اللي صار | {g}', 'لقطة من البث | {g}', 'البث كان هادي لين صار هذا | {g}', 'قالوا بالشات لا تدخل.. ودخلت | {g}', 'لحظة خلت الشات ينفجر | {g}', 'من بث اليوم | {g}', 'لازم أقص هاللحظة من البث | {g}', 'كنا نسولف وفجأة | {g}', 'هذا اللي فاتك بالبث | {g}', 'صارت قدام الكل | {g}', 'لقطة طلبها الشات | {g}', 'البث ما خلص على خير | {g}'],
  },
  en: {
    any: ['Just a normal day in {g}... or so I thought', "I didn't see this coming | {g}", 'What is even happening here? | {g}', 'Wait for the end | {g}', 'What would you have done? | {g}', 'I came for one game and left with a story | {g}', '{g} shows no mercy', 'One last game, I said | {g}', 'A simple plan. What could go wrong? | {g}', 'From calm to chaos in seconds | {g}', '{g}, but everything goes wrong', 'One decision changed the whole game | {g}', "You won't guess the ending | {g}", 'I should have stayed home | {g}', 'This is what happens when you play {g}', 'Luck or skill? | {g}', 'I was not ready for this | {g}', 'Never say you are safe in {g}', 'Playing it safe did not help | {g}', 'A round I will not forget | {g}', 'What do you think happens next? | {g}'],
    hype: ['Last one alive | {g}', "I can't believe I got out of that | {g}", 'All of them against me | {g}', 'One minute changed everything | {g}', 'My hands were shaking | {g}', 'Never give up until the last second | {g}', 'You will want to watch this twice | {g}', 'I went in with no plan | {g}', 'We came back from nothing | {g}', 'Down to the last second | {g}', 'Nobody thought we would win | {g}', 'The game turned in a moment | {g}'],
    fun: ["I couldn't stop laughing | {g}", 'My friends ruined it as usual | {g}', 'The dumbest plan that worked | {g}', 'Who taught them to play? | {g}', 'I tried to be serious | {g}', 'Betrayed by my own team | {g}', 'There is no explanation for this | {g}', 'Sorry to my team for this | {g}', 'Our plan looked great on paper | {g}', 'Serious game? No way | {g}', 'Why are you running? | {g}'],
    scary: ['I heard footsteps. Nobody was there | {g}', "Don't look behind you | {g}", 'My heart stopped here | {g}', 'I thought I was alone | {g}', 'The longest minute of my life | {g}', 'Lights off for this one | {g}', 'Silence is worse than noise | {g}', 'Something is watching me | {g}', "Don't open that door | {g}", 'I took a step back and there it was | {g}'],
    fail: ['It was all going so well... | {g}', 'One mistake and it was gone | {g}', 'I lost everything I had | {g}', "Don't do what I did | {g}", 'I was so close | {g}', 'They said it was easy | {g}', 'Five seconds of overconfidence | {g}', 'Why did I rush? | {g}', 'Worst possible timing | {g}', 'Tell me it was not my fault | {g}'],
    how: ['I wish I knew this earlier | {g}', 'Watch this before you start {g}', 'What made {g} easier for me', 'A mistake many people make in {g}', 'A simple guide | {g}', 'Step by step | {g}', 'How to get better at {g}', 'The settings I use in {g}', 'Stuck in {g}? Watch this', 'Small habits that helped me in {g}', 'Save yourself some time in {g}'],
    first: ['Playing {g} for the first time', 'I tried {g}. Here is what I think', 'I knew nothing about {g}', 'My first hour in {g}', 'Why is everyone playing {g}?', 'Is it worth it? | {g}', 'Starting {g} from zero', 'They say {g} is hard. Let us see', 'My first impressions of {g}'],
    live: ['It happened live | {g}', "Chat couldn't believe it | {g}", 'A moment from the stream | {g}', 'The stream was calm until this | {g}', 'Chat said no. I went in anyway | {g}', "From today's stream | {g}", 'You missed this on stream | {g}', 'We were just talking, then this | {g}'],
  },
};
const PUB_TAIL = { ar: ['', '', ' 😳', ' 🔥', ' (للنهاية)', ' 💀', ' 😂', ' 👀'], en: ['', '', ' 😳', ' 🔥', ' (watch to the end)', ' 💀', ' 😂', ' 👀'] };
const PUB_TAIL_OK = { fun: [0, 1, 6, 4, 5], how: [0, 1, 7], first: [0, 1, 7, 6], scary: [0, 1, 2, 5, 4], hype: [0, 1, 3, 2, 4], fail: [0, 1, 5, 6], live: [0, 1, 2, 3, 6], any: [0, 1, 2, 4, 7] };
const PUB_BAD = /hack|cheat|aimbot|wallhack|crack|apk|\bmod\b|free download|download|leak|nude|sex|porn|18\+|هاك|تهكير|مهكر|تحميل|كراك|سكس/i;
// words that say what a video is about. People also search for other channels' names with a game: those are left out, YouTube counts them as misleading
const pubWords = () => S12.words || (S12.words = new Set(('gameplay game games gaming guide guides tips tricks tip tutorial beginner beginners for how to in the a of and best top new update patch season event live stream funny moments moment highlights highlight clips clip fails fail wins win clutch clutches ace montage edit edits meme memes trailer review story ending boss fight fights pvp pve solo duo squad team ranked rank raid raids loot quest quests mission missions map maps weapon weapons gun guns loadout loadouts class build builds base house farm survival hardcore creative horror scary challenge days day mod mods shaders music song soundtrack settings sensitivity fps pc ps5 ps4 xbox mobile console controller keyboard mouse aim training cheap money level levels leveling xp skin skins crosshair server servers co-op coop multiplayer campaign walkthrough part full episode first time playthrough no commentary 2024 2025 2026 2027 easter eggs secrets secret hidden locations location keys key traders wipe extraction extracts armor ammo operator operators attack defense strats castle city village seed seeds redstone tutorials ideas speedrun world record vs shorts tiktok strategy tier list beta alpha demo dlc zombies battle royale '
  + 'شرح شروحات طريقة كيف كيفية تعلم للمبتدئين المبتدئين احترف احتراف بث مباشر بثوث مقاطع مقطع مضحك مضحكة لحظات لحظة ضحك طقطقه طقطقة تحدي تحديات رعب مرعب قصة قصه نهاية بداية البداية حلقة الحلقة جزء الجزء الاول الأول يوم ايام أيام هاردكور سرفايفل بناء بيت بيوت قلعة مدينة قرية خريطة ماب مابات سلاح اسلحة أسلحة افضل أفضل اقوى أقوى احسن أحسن اسرع أسرع اعدادات إعدادات حساسية تحديث التحديث الجديد جديد جديدة موسم الموسم رانك تصنيف سولو سكواد فريق ثنائي مهمة مهمات المهمات رشات كلاش كلتش قتال فوز خسارة لعب العاب ألعاب لعبة نصايح نصائح اسرار أسرار حيل مزرعة ذهب فلوس لفل مستوى جوال موبايل كمبيوتر بي سي بلايستيشن اكسبوكس سوني عربي بالعربي مترجم اونلاين تجربة تجميع زومبي وحوش زعيم الزعيم باتل رويال').split(' ').map((w) => plain(w))));
const strHash = (s) => { let h = 5381; for (let i = 0; i < s.length; i++) h = (h * 33 ^ s.charCodeAt(i)) >>> 0; return h; };
function pubUsed() { if (!S12.used) { let l = null; try { l = JSON.parse(S12.raw || '[]'); } catch (e) { l = null; } S12.used = Array.isArray(l) ? l.filter(Number.isFinite) : []; } return S12.used; }
const pick = (l) => l[Math.floor(Math.random() * l.length)];
function pubGame() {
  const raw = S12.game.trim() || (S.clip.game || '').replace(/\.exe$/i, '').trim(), g = PUB_GAMES.find((x) => x[0].test(raw) || x[1].toLowerCase() === raw.toLowerCase() || plain(x[2]) === plain(raw)), nice = raw.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/[_-]+/g, ' ').replace(/\b(win64|shipping|client|launcher)\b/gi, '').trim();
  return g ? { en: g[1], ar: g[2] } : { en: nice, ar: nice };
}
// every title that can be made now; the ones already given are left out until all have been
function pubTitles(n) {
  const g = pubGame(), L = S12.lang, used = pubUsed(), at = new Map(used.map((h, i) => [h, i])), moods = [S12.mood, 'any'], name = L === 'ar' ? g.ar : g.en, out = [];
  const put = (f, tail = '') => { const fill = (x) => x.replace(/\{g\}/g, name || (L === 'ar' ? 'اللعبة' : 'the game')).replace(/\s+/g, ' ').trim(), t = fill(f + tail), k = strHash(fill(f)); // the same line with another ending counts as given
    if (t.length <= 95) { return { t, k, old: at.has(k) ? at.get(k) + 1 : 0 }; } return null; };
  const own = [], w = S12.what.trim().replace(/\s+/g, ' ').slice(0, 60);
  if (w) for (const f of L === 'ar' ? ['{w} | {g}', '{w}.. وشوفوا اللي صار | {g}', '{w} 😳 | {g}', '{w} (للنهاية) | {g}', '{g}: {w}', '{w}.. ما أصدق | {g}'] : ['{w} | {g}', '{w}... and then this | {g}', '{w} 😳 | {g}', '{w} (watch to the end) | {g}', '{g}: {w}', '{w}. I still can’t believe it | {g}']) own.push(put(f.replace('{w}', () => w)));
  // what was said in this very video
  const said = (S.P.captions.lines || []).map((l) => l.text.trim()).filter((t) => { const c = wordsOf(t).length; return c >= 2 && c <= 7 && t.length < 45 && hasArabic(t) === (L === 'ar'); });
  for (let i = 0; i < 12 && said.length; i++) own.push(put(`«${pick(said)}» | {g}`, pick(['', ' 😂', ' 😳'])));
  const rest = []; for (const m of new Set(moods)) for (const f of PUB_LINES[L][m]) for (const i of new Set(PUB_TAIL_OK[m])) { const x = put(f, PUB_TAIL[L][i]); if (x) rest.push({ ...x, f, m }); }
  const sort = (l) => l.filter((x) => x && x.t).map((x) => ({ ...x, r: Math.random() })).sort((a, b) => a.old - b.old || (a.m === 'any') - (b.m === 'any') || a.r - b.r), had = new Set();
  for (const x of sort(own)) if (!x.old && !had.has(x.k) && out.length < Math.ceil(n / (w ? 2 : 3))) { had.add(x.k); out.push(x); }
  for (const x of sort(rest)) { if (out.length >= n) break; if (had.has(x.f)) continue; had.add(x.f); out.push(x); } // one of each line, not the same with another ending
  S12.used = used.filter((h) => !out.some((x) => x.k === h)).concat(out.map((x) => x.k)).slice(-3000); call('stTitles', JSON.stringify(S12.used)).catch(() => {});
  return out.sort(() => Math.random() - 0.5).map((x) => x.t);
}
// what people search for, most asked first
function pubRank() {
  const g = pubGame(), score = new Map(), names = [g.en, g.ar].filter(Boolean).map(plain), parts = [...new Set(names.flatMap((x) => x.split(' ')).filter((x) => x.length > 3))];
  (S12.lists || []).forEach((l, k) => (l || []).forEach((s, i) => { const t = s.toLowerCase().trim(), p = plain(t); if (PUB_BAD.test(t) || t.length > 45 || !(names.some((x) => p.includes(x)) || parts.some((x) => p.includes(x)))) return; const own = new Set(names.flatMap((x) => x.split(' '))); if (!p.split(/[\s:،,.\-]+/).every((w) => !w || own.has(w) || pubWords().has(w) || /^\d{1,4}$/.test(w))) return; score.set(t, (score.get(t) || 0) + 12 - i + (k < 2 ? 6 : 0)); }));
  return [...score].sort((a, b) => b[1] - a[1]).map((x) => x[0]);
}
const hashOf = (s) => { const w = s.replace(/[^\p{L}\p{N}\s]/gu, ' ').trim().split(/\s+/).filter(Boolean); return w.length && w.length < 4 ? '#' + w.join(hasArabic(s) ? '_' : '') : ''; };
// the first ones stay (they are the most used); the others change with every press
function turned(list, fixed, n, turn) { const a = list.slice(0, fixed), b = list.slice(fixed), k = Math.max(0, n - a.length); return b.length <= k ? list.slice(0, n) : [...a, ...Array.from({ length: k }, (_, i) => b[(turn * k + i) % b.length])]; }
function pubHashes() {
  const g = pubGame(), p = S12.plat, R = pubRank(), base = [hashOf(g.en.replace(/\s\d$/, '')) || '#' + g.en.replace(/[^\p{L}\p{N}]/gu, ''), hashOf(g.ar)].filter((x) => x.length > 1);
  const top = p === 'tt' ? ['#fyp', '#gaming', '#اكسبلور', '#foryou', '#gamingontiktok'] : p === 'sh' ? ['#shorts', '#gaming', '#قيمنق'] : ['#gaming', '#gameplay', '#قيمنق'], more = R.map(hashOf).filter((x) => x.length > 3 && x.length < 26);
  const all = [...new Map([...(p === 'yt' ? base : top.slice(0, 1)), ...(p === 'yt' ? top.slice(0, 1) : base), ...more, ...top.slice(1)].map((x) => [x.toLowerCase(), x])).values()]; return turned(all, 3, p === 'tt' ? 6 : 8, S12.turn);
}
function pubTags() {
  const g = pubGame(), R = pubRank(), add = S12.lists && R.length > 9 ? [] : ['gameplay', 'highlights', 'funny moments', 'tips', 'live'].map((x) => g.en.toLowerCase() + ' ' + x).concat(['شرح', 'لحظات', 'للمبتدئين', 'بث', 'مقاطع'].map((x) => g.ar + ' ' + x));
  const all = [...new Set([g.en.toLowerCase(), g.ar, ...R, ...add, 'gaming', 'قيمنق', 'العاب'].filter((x) => x && x.length <= 30))], out = []; let n = 0;
  for (const t of turned(all, 8, 40, S12.turn)) { const c = t.length + 3; if (n + c > 480) continue; n += c; out.push(t); } return out; // YouTube takes 500 letters in all
}
function pubAsk() {
  const g = pubGame(); if (!g.en) { S12.state = 'nogame'; return; } const m = { any: ['', ''], hype: ['highlights', 'لحظات'], fun: ['funny', 'مضحك'], scary: ['scary', 'رعب'], fail: ['fails', 'مقالب'], how: ['tips', 'شرح'], first: ['for beginners', 'للمبتدئين'], live: ['live', 'بث'] }[S12.mood];
  const q = [...new Set([g.en, g.ar, `${g.en} ${m[0] || 'gameplay'}`, `${g.ar} ${m[1] || 'مقاطع'}`, `${g.en} best`, `${g.ar} افضل`])], key = q.join('|'); if (S12.key === key && S12.state === 'live') return;
  S12.key = key; S12.lists = null; S12.state = 'busy'; call('stSuggest', ++S12.ask, q).catch(() => onSuggest({ id: S12.ask, lists: [] }));
}
function onSuggest(d) { if (d.id !== S12.ask) return; S12.lists = d.lists || []; S12.state = pubRank().length ? 'live' : 'off'; pubDraw(false); }
async function pubCopy(t, b) { let ok = false; try { await navigator.clipboard.writeText(t); ok = true; } catch (e) { const a = document.createElement('textarea'); a.value = t; document.body.appendChild(a); a.select(); try { ok = document.execCommand('copy'); } catch (e2) { ok = false; } a.remove(); } if (ok && b.isConnected) { const s = b.textContent; b.textContent = T('انتسخ ✓', 'Copied ✓'); setTimeout(() => { if (b.isConnected) b.textContent = s; }, 1300); } }
function pubDraw(fresh) {
  const box = $('pub12'); if (!box) return; if (fresh) S12.titles = pubTitles(6);
  const H = pubHashes(), G = pubTags(), st = { busy: T('نشوف شنو يبحث عنه الناس الحين...', 'Checking what people search for now...'), live: T('من بحث الناس باليوتيوب الحين، والأكثر أول.', 'From what people search for on YouTube now, most asked first.'), off: T('ما وصلنا لبحث الناس الحين، فهذي قائمة عامة. تأكد من النت واضغط «غيّرها».', "We couldn't reach YouTube's searches now, so this is a general list. Check the internet and press “Change”."), nogame: T('اكتب اسم اللعبة فوق عشان نجيب هاشتاقاتها.', 'Type the game above to get its hashtags.') }[S12.state] || '';
  $('pubT').innerHTML = S12.titles.map((t, i) => `<div class="pub-row"><span dir="auto">${esc(t)}</span><button class="btn small" data-pc="${i}">${T('انسخ', 'Copy')}</button></div>`).join('');
  $('pubH').textContent = H.join(' '); $('pubG').textContent = G.join('، '); $('pubS').textContent = st; $('pubTagBox').hidden = S12.plat === 'tt';
}
function pubOpen() {
  if (S.playing) pause(); if (!S12.langSet) S12.lang = S12.langSet = EN ? 'en' : 'ar'; if (!S12.game) S12.game = pubGame()[EN ? 'en' : 'ar']; if (S.P.vertical.on && S12.plat === 'yt') S12.plat = 'sh';
  const seg = (k, cur, l) => `<div class="seg wrap" data-pk="${k}">${l.map(([v, ar, en]) => `<button data-v="${v}" class="${cur === v ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>`;
  modal(T('عناوين وهاشتاقات', 'Titles and hashtags'), `<div class="pub12" id="pub12"><div class="grid2">${fld(T('اللعبة', 'Game'), null, `<input type="text" id="pubGame" dir="auto" maxlength="40" value="${esc(S12.game)}">`)}${fld(T('شنو صار بالفيديو؟ (اختياري)', 'What happens in it? (optional)'), null, `<input type="text" id="pubWhat" dir="auto" maxlength="60" value="${esc(S12.what)}" placeholder="${T('مثال: خسرت كل أغراضي', 'e.g. I lost all my gear')}">`)}</div>
    <div class="pub-segs">${seg('plat', S12.plat, [['yt', 'يوتيوب', 'YouTube'], ['sh', 'شورتس', 'Shorts'], ['tt', 'تيك توك', 'TikTok']])}${seg('lang', S12.lang, [['ar', 'عناوين عربي', 'Arabic titles'], ['en', 'عناوين إنجليزي', 'English titles']])}</div>${seg('mood', S12.mood, PUB_MOODS)}
    <div class="pub-h"><b>${T('عناوين', 'Titles')}</b><button class="btn small" id="pubMore"><svg><use href="#i-magic"/></svg>${T('عناوين غيرها', 'Other titles')}</button></div><div id="pubT"></div>
    <div class="pub-h"><b>${T('هاشتاقات', 'Hashtags')}</b><button class="btn small ghost" id="pubTurn">${T('غيّرها', 'Change')}</button><button class="btn small" id="pubCH">${T('انسخ', 'Copy')}</button></div><p class="pub-txt" id="pubH" dir="auto"></p>
    <div id="pubTagBox"><div class="pub-h"><b>${T('تاقات اليوتيوب', 'YouTube tags')}</b><button class="btn small" id="pubCG">${T('انسخ', 'Copy')}</button></div><p class="pub-txt" id="pubG" dir="auto"></p></div><div class="foot" id="pubS" role="status"></div></div>`, T('تمام', 'Done'), { noCancel: true, wide: true });
  const box = $('pub12'), later = debounce(() => { pubAsk(); pubDraw(true); }, 500);
  $('pubGame').oninput = (e) => { S12.game = e.target.value; later(); }; $('pubWhat').oninput = (e) => { S12.what = e.target.value; later(); };
  box.querySelectorAll('[data-pk]').forEach((g) => { g.onclick = (e) => { const b = e.target.closest('button'); if (!b) return; const k = g.dataset.pk; S12[k] = b.dataset.v; g.querySelectorAll('button').forEach((x) => x.classList.toggle('on', x === b)); if (k === 'mood') pubAsk(); pubDraw(k !== 'plat'); }; });
  $('pubMore').onclick = () => pubDraw(true); $('pubTurn').onclick = () => { S12.turn++; if (S12.state === 'off') { S12.key = ''; pubAsk(); } pubDraw(false); };
  $('pubT').onclick = (e) => { const b = e.target.closest('[data-pc]'); if (b) pubCopy(S12.titles[+b.dataset.pc], b); }; $('pubCH').onclick = (e) => pubCopy(pubHashes().join(' '), e.currentTarget); $('pubCG').onclick = (e) => pubCopy(pubTags().join(', '), e.currentTarget);
  pubAsk(); pubDraw(true);
}
