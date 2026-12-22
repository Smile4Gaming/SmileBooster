/* The side list of tools with its search, ready-made and own ways of saving, and the beat's step by step page.
   It comes before studio.js: nothing here runs until the page is up. */

/* ------------------------------------------------------------ the tools list */
// [id, icon, ar, en, tab or what it does, other words people search for]
const NAV = [
  ['g', 'أساسي', 'Basics'],
  ['media', 'bin', 'الملفات', 'Files', { tab: 'media' }, 'مشروع صور فيديو اضافة استيراد files import'],
  ['text', 'text', 'نصوص', 'Text', { tab: 'text' }, 'كتابة خطوط عنوان خط font title'],
  ['stickers', 'sticker', 'ملصقات', 'Stickers', { tab: 'stickers' }, 'ايموجي اعلام اسهم اشكال فقاعات emoji flags arrows'],
  ['audio', 'music', 'أصوات', 'Sounds', { tab: 'audio' }, 'موسيقى مؤثرات اغنية صوت music effects'],
  ['trans', 'trans', 'انتقالات', 'Transitions', { tab: 'trans' }, 'انتقال بين القطع transition'],
  ['color', 'color', 'ألوان', 'Colours', { tab: 'color' }, 'فلتر اضاءة تباين lut فلاتر color filter'],
  ['g', 'تلقائي', 'Automatic'],
  ['captions', 'cc', 'ترجمة الكلام', 'Captions', { tool: 1 }, 'كلمة كلمة كابشن سبتايتل subtitles'],
  ['shorts', 'phone', 'شورتس', 'Shorts', { tab: 'shorts' }, 'مقاطع قصيرة تيك توك ريلز لحظات حماس tiktok reels'],
  ['beat', 'wave', 'قص على الدقة', 'Cut to the beat', { tab: 'beat' }, 'موسيقى دقات ايقاع مونتاج beat montage'],
  ['silence', 'silence', 'حذف الفراغات', 'Remove dead time', { tool: 0 }, 'سكوت صمت فراغ silence'],
  ['zoom', 'mouse', 'زوم مع الماوس', 'Zoom on the mouse', { tool: 3 }, 'تكبير زوم zoom'],
  ['vertical', 'phone', 'طولي للجوال', 'Vertical video', { tool: 2 }, '9:16 طولي كاميرا vertical'],
  ['g', 'قناتي', 'My channel'],
  ['intro', 'film', 'مقدمة', 'Intro', { act: 'intro' }, 'انترو بداية قالب intro'],
  ['outro', 'film', 'خاتمة', 'Outro', { act: 'outro' }, 'نهاية اوترو حسابات end screen'],
  ['thumb', 'photo', 'صورة مصغرة', 'Thumbnail', { act: 'cover' }, 'غلاف ثمبنيل thumbnail cover'],
];
// things that are not in the list but can be searched for: [ar, en, action, other words, where the user finds it]
const NAV_MORE = [
  ['احفظ الفيديو', 'Save the video', 'export', 'تصدير رندر صيغة امتداد gif mp3 mov export render'], ['سجّل تعليق صوتي', 'Record a voiceover', 'voice', 'مايك صوتي voice'], ['جمّد اللقطة', 'Freeze the frame', 'freeze', 'ثبت صورة freeze'], ['شغّل القطعة بالعكس', 'Play backwards', 'reverse', 'عكس ريفيرس reverse'],
  ['افصل الصوت عن الفيديو', 'Detach the sound', 'detach', 'فصل'], ['اربط الصوت بالفيديو', 'Link sound to video', 'link', 'ربط'], ['قص هني', 'Split here', 'split', 'قص تقسيم cut'], ['أضف تراك فيديو', 'Add a video track', 'vtrack', 'تراك'], ['أضف تراك صوت', 'Add an audio track', 'atrack', 'تراك'], ['فيديو صغير فوق الفيديو', 'Picture in picture', 'pip', 'كاميرا pip'],
  ['حط علامة', 'Add a marker', 'marker', 'ماركر marker'], ['المكسر', 'Mixer', 'mixer', 'صوت مستوى'], ['سجل التعديلات', 'Edit history', 'history', 'تراجع history'], ['النسخ السابقة', 'Older versions', 'versions', 'نسخة قديمة'], ['احفظ المشروع', 'Save the project', 'save', 'مشروع'], ['افتح مشروع', 'Open a project', 'open', 'مشروع'], ['اختصارات الكيبورد', 'Keyboard shortcuts', 'keys', 'ازرار كيبورد'], ['ألوان الواجهة', 'Interface colours', 'theme', 'ثيم لون theme'], ['ثبّت عرض اللوحات', 'Lock the panel widths', 'lockpanels', 'تثبيت توسيع'],
];
function navOn() { // which line is lit
  if (S.rail === 'tools') return (NAV.find((n) => n[4] && n[4].tool === (S.toolTab || 0)) || [])[0];
  if (S.rail === 'bumper') return S.bumpKind === 'outro' ? 'outro' : 'intro';
  return S.rail;
}
function navGo(id) { const n = NAV.find((x) => x[0] === id); if (!n) return; const d = n[4]; if (d.tab) setRail(d.tab); else if (d.tool != null) toolGo(d.tool); else ACTS[d.act](); }
function navRender() {
  const box = $('railTabs'), q = plain((S9.q || '').trim()), on = navOn(), slim = !!panels().slim;
  document.querySelector('.app').classList.toggle('slim', slim);
  const item = (n) => `<button data-nav="${n[0]}"${n[4].tab ? ` data-tab="${n[4].tab}"` : ''} class="${on === n[0] ? 'on' : ''}" title="${T(n[2], n[3])}"${on === n[0] ? ' aria-current="page"' : ''}><svg><use href="#i-${n[1]}"/></svg><span>${T(n[2], n[3])}</span></button>`;
  let list;
  if (q) {
    const hit = (t) => q.split(/\s+/).every((w) => plain(t).includes(w)), a = NAV.filter((n) => n[4] && hit(n[2] + ' ' + n[3] + ' ' + n[5])), b = NAV_MORE.filter((n) => hit(n[0] + ' ' + n[1] + ' ' + n[3]));
    list = a.map(item).join('') + b.map((n) => `<button data-navact="${n[2]}"><svg><use href="#i-search9"/></svg><span>${T(n[0], n[1])}</span></button>`).join('') || `<div class="nav-none">${T('ما لقينا أداة بهالاسم.', 'No tool with that name.')}</div>`;
  } else list = NAV.map((n) => (n[0] === 'g' ? `<h6>${T(n[1], n[2])}</h6>` : item(n))).join('');
  $('navList').innerHTML = list; box.classList.toggle('finding', !!q);
  const pin = $('navPin'); if (pin) { const L = !!panels().locked; pin.classList.toggle('on', L); pin.setAttribute('aria-pressed', L); pin.title = L ? T('العرض مثبّت. اضغط عشان تفكه', 'Widths are locked. Press to unlock') : T('ثبّت عرض اللوحات', 'Lock the panel widths'); }
  const f = $('navFold'); if (f) { f.title = slim ? T('وسّع القائمة', 'Widen the list') : T('صغّر القائمة', 'Shrink the list'); f.setAttribute('aria-label', f.title); }
}
function navInit() {
  const box = $('railTabs');
  box.innerHTML = `<div class="nav-find"><svg><use href="#i-search9"/></svg><input type="search" id="navQ" placeholder="${T('دوّر على أداة...', 'Find a tool...')}" aria-label="${T('دوّر على أداة', 'Find a tool')}" autocomplete="off" spellcheck="false"></div><div class="nav-list" id="navList"></div>
    <div class="nav-foot"><button id="navFold"><svg><use href="#i-fold9"/></svg></button><button id="navPin" aria-label="${T('ثبّت عرض اللوحات', 'Lock the panel widths')}"><svg><use href="#i-pin9"/></svg><span>${T('تثبيت', 'Lock')}</span></button></div>`;
  $('navQ').oninput = (e) => { S9.q = e.target.value; navRender(); };
  $('navQ').onkeydown = (e) => { e.stopPropagation(); if (e.key === 'Enter') { const b = $('navList').querySelector('button'); if (b && S9.q) b.click(); } else if (e.key === 'Escape') { S9.q = ''; e.target.value = ''; navRender(); e.target.blur(); } };
  $('navFold').onclick = () => { panels().slim = !panels().slim; savePanels(); navRender(); afterPanels(); };
  $('navPin').onclick = () => { lockPanels(); navRender(); };
  box.addEventListener('click', (e) => {
    const b = e.target.closest('[data-nav], [data-navact]'); if (!b) { if (e.target.closest('.nav-find') && panels().slim) { panels().slim = false; savePanels(); navRender(); afterPanels(); $('navQ').focus(); } return; }
    const { nav, navact } = b.dataset; if (S9.q) { S9.q = ''; $('navQ').value = ''; } if (nav) navGo(nav); else ACTS[navact](); navRender();
  });
  navRender();
}
var S9 = { q: '', beatId: '', fmtCat: 'all', edit: null, more: {} };
function openTheme() { modal(T('ألوان الواجهة', 'Interface colours'), `<p class="muted" style="margin:0 0 12px">${T('اختار لون، ويتغير بالاستوديو والبرنامج مع بعض.', 'Pick a colour; it changes in the studio and the program together.')}</p><div id="thBox9"></div>`, T('تمام', 'Done'), { noCancel: true }); themePicker($('thBox9'), (v) => call('stTheme', v).catch(() => {})); }

/* what is used less in a side panel goes under "More options" */
function foldInsp(box) {
  const kids = [...box.childNodes], move = []; let on = false, last = null;
  for (const k of kids) { if (k.nodeType === 8) { const t = k.textContent.trim(); if (t === 'more') { on = true; continue; } if (t === '/more') { on = false; last = k; continue; } } if (on) move.push(k); }
  if (!last || !move.some((k) => k.nodeType === 1)) return;
  const kind = S.sel ? S.sel.kind : 'clip', d = document.createElement('details'); d.className = 'more9'; d.open = !!S9.more[kind]; d.innerHTML = `<summary>${T('خيارات أكثر', 'More options')}</summary>`; last.replaceWith(d); move.forEach((k) => d.append(k)); d.ontoggle = () => { S9.more[kind] = d.open; };
}

/* ------------------------------------------------------------ cutting to the beat, step by step */
function renderBeat9(body) {
  const songs = S.P.audio.filter((a) => a.len > 4 && a.kind !== 'voice'), a = songs.find((x) => x.id === S9.beatId) || songs.find((x) => x.kind === 'music') || songs[0]; if (a) S9.beatId = a.id;
  const B = a && S8.beats[a.file.toLowerCase()], ready = a && a.beat && B && B.beats;
  const step = (n, t, done, inner, off) => `<div class="step9${done ? ' done' : ''}${off ? ' off' : ''}"><b class="n">${done ? '✓' : n}</b><div><h5>${t}</h5>${off ? '' : inner}</div></div>`;
  body.innerHTML = `<h4>${T('خل الفيديو يمشي مع الموسيقى', 'Make the video follow the music')}</h4>` +
    step(1, T('حط الموسيقى', 'Add the music'), !!a, (songs.length ? `<select id="b9Song" aria-label="${T('الموسيقى', 'Music')}">${songs.map((x) => `<option value="${x.id}"${x === a ? ' selected' : ''}>${esc(x.name)}</option>`).join('')}</select>` : '') + `<button class="btn small${songs.length ? ' ghost' : ' primary'}" id="b9Add" style="margin-top:6px"><svg><use href="#i-plus"/></svg>${songs.length ? T('أغنية ثانية من جهازك', 'Another song from your PC') : T('اختار أغنية من جهازك', 'Pick a song from your PC')}</button>`) +
    step(2, T('طلّع الدقات', 'Find the beat'), !!ready, ready ? `<div class="foot">${T('لقينا الدقات', 'Found it')}: <b translate="no">${Math.round(B.bpm * a.beat)} BPM</b></div><div class="seg wrap" id="b9Mul">${[[0.5, 'أبطأ', 'Slower'], [1, 'عادي', 'Normal'], [2, 'أسرع', 'Faster']].map(([v, ar, en]) => `<button data-v="${v}" class="${a.beat === v ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div>` : `<button class="btn small primary" id="b9Find" ${a && a.beat ? 'disabled' : ''}>${a && a.beat ? T('نسمع الموسيقى...', 'Listening...') : T('طلّع الدقات', 'Find the beat')}</button>`, !a) +
    step(3, T('كل كم دقة يصير قص؟', 'How often to cut?'), !!ready, `<div class="seg wrap" id="b9Every">${[[1, 'دقة', '1 beat'], [2, 'دقتين', '2 beats'], [4, '4 دقات', '4 beats'], [8, '8 دقات', '8 beats']].map(([v, ar, en]) => `<button data-v="${v}" class="${S8.every === v ? 'on' : ''}">${T(ar, en)}</button>`).join('')}</div><div class="foot">${T('كل ما زاد الرقم صار أهدى.', 'A higher number is calmer.')}</div>`, !ready) +
    step(4, T('اختار النتيجة', 'Pick the result'), false, `<button class="pick9" id="b9Mont"><b>${T('مونتاج جاهز', 'Ready montage')}</b><span>${T('ياخذ أحمى لقطات المقطع ويركبها على الأغنية. يبدّل اللي بالخط الزمني.', 'Takes the best shots and sets them to the song. It replaces the timeline.')}</span></button>
      ${fld(T('طول المونتاج', 'Montage length'), S8.montage + 's', `<input type="range" id="b9Len" data-unit="s" min="10" max="120" step="5" value="${S8.montage}">`)}
      <button class="pick9" id="b9Zoom"><b>${T('زوم مع الدقات', 'Zoom on the beats')}</b><span>${T('الفيديو يبقى مثل ما هو، بس يقرّب ويبعد مع الموسيقى.', 'The video stays as it is, but moves closer and back with the music.')}</span></button>
      <button class="pick9" id="b9Fit"><b>${T('رتّب قطعي على الدقات', 'Fit my pieces')}</b><span>${T('عندك قطع مقصوصة: يخلي كل قص يطيح على دقة.', 'You already have pieces: makes every cut land on a beat.')}</span></button>
      <div class="foot">${T('ما عجبتك النتيجة؟ زر التراجع يرجّع كل شي.', "Don't like it? Undo brings everything back.")}</div>`, !ready);
  const q = (id) => body.querySelector('#' + id), seg = (id, f) => { if (q(id)) q(id).onclick = (e) => { const b = e.target.closest('button'); if (b) { f(+b.dataset.v); renderRail(); } }; };
  if (q('b9Song')) q('b9Song').onchange = (e) => { S9.beatId = e.target.value; renderRail(); };
  if (q('b9Add')) q('b9Add').onclick = async () => { const got = (await binKeep(await call('stMediaAdd').catch(() => []) || [])).filter((m) => m.kind === 'audio'); if (!got.length) return; await addAudio('music', got[0].file, got[0].name, got[0].len, { at: 0 }); const n = S.P.audio[S.P.audio.length - 1]; if (n) S9.beatId = n.id; setRail('beat'); };
  if (q('b9Find')) q('b9Find').onclick = () => { commit(() => { a.beat = 1; }, T('طلعت دقات الموسيقى', 'Found the beat')); askBeats(a); renderRail(); };
  seg('b9Mul', (v) => commit(() => { a.beat = v; })); seg('b9Every', (v) => { S8.every = v; });
  if (q('b9Len')) q('b9Len').onchange = () => { S8.montage = +q('b9Len').value; renderRail(); };
  if (q('b9Mont')) q('b9Mont').onclick = () => beatMontage(a); if (q('b9Zoom')) q('b9Zoom').onclick = () => beatZoom(a); if (q('b9Fit')) q('b9Fit').onclick = () => beatFit(a);
}

/* ------------------------------------------------------------ ways of saving: ready ones, the owner's own, favourites */
const FMT_EXT = { mp4: ['MP4', 'يشتغل بكل مكان', 'Works everywhere'], mov: ['MOV', 'لبرامج المونتاج والآيفون', 'For editing programs and iPhone'], mkv: ['MKV', 'يقبل كل أنواع الضغط', 'Takes every codec'], webm: ['WebM', 'للمواقع، حجمه صغير', 'For websites, small'], avi: ['AVI', 'للأجهزة والبرامج القديمة', 'For old devices and programs'], gif: ['GIF', 'صورة متحركة بدون صوت', 'A moving picture, no sound'], mp3: ['MP3', 'صوت بس، حجم صغير', 'Sound only, small'], m4a: ['M4A', 'صوت بس، أوضح من MP3', 'Sound only, clearer than MP3'], wav: ['WAV', 'صوت بس بدون ضغط', 'Sound only, not compressed'], flac: ['FLAC', 'صوت بس كامل الجودة ومضغوط', 'Sound only, lossless'], opus: ['OPUS', 'صوت بس، أصغر حجم', 'Sound only, smallest'] };
const FMT_CAN = { mp4: [['h264', 'hevc', 'av1'], ['aac', 'mp3', 'none']], mov: [['h264', 'hevc', 'prores', 'dnxhr'], ['aac', 'pcm16', 'pcm24', 'none']], mkv: [['h264', 'hevc', 'av1', 'vp9'], ['aac', 'mp3', 'opus', 'flac', 'pcm16', 'none']], webm: [['vp9', 'av1'], ['opus', 'none']], avi: [['mpeg4', 'h264', 'mjpeg'], ['mp3', 'pcm16', 'none']], gif: [['gif'], ['none']], mp3: [[], ['mp3']], m4a: [[], ['aac']], wav: [[], ['pcm16', 'pcm24']], flac: [[], ['flac']], opus: [[], ['opus']] };
const FMT_V = { h264: ['H.264', 'يشتغل بكل مكان، سريع', 'Plays everywhere, fast'], hevc: ['H.265', 'نفس الجودة بحجم أصغر', 'Same quality, smaller'], av1: ['AV1', 'أصغر حجم، أبطأ على الكروت القديمة', 'Smallest, slower on older cards'], vp9: ['VP9', 'للمواقع، أبطأ', 'For websites, slower'], prores: ['ProRes', 'للمونتاج، حجمه كبير', 'For editing, big'], dnxhr: ['DNxHR', 'للمونتاج، حجمه كبير', 'For editing, big'], mpeg4: ['MPEG-4', 'للأجهزة القديمة', 'For old devices'], mjpeg: ['MJPEG', 'للأجهزة القديمة، حجمه كبير', 'For old devices, big'], gif: ['GIF', '', ''] };
const FMT_A = { aac: ['AAC', 'عادي', 'Usual'], mp3: ['MP3', 'يشتغل بكل مكان', 'Plays everywhere'], opus: ['Opus', 'صغير وواضح', 'Small and clear'], flac: ['FLAC', 'كامل الجودة', 'Lossless'], pcm16: ['PCM 16', 'بدون ضغط', 'Not compressed'], pcm24: ['PCM 24', 'بدون ضغط، للاستوديوهات', 'Not compressed, for studios'], none: ['', 'بدون صوت', 'No sound'] };
const FF = (id, ar, en, dar, den, f) => ({ id, ready: true, ar, en, dar, den, f: { height: 0, fps: 0, rate: 'quality', quality: 4, akbps: 192, arate: 48000, ...f } });
const FMT_READY = [
  FF('whatsapp', 'واتساب', 'WhatsApp', 'أقل من 16 ميغا.', 'Under 16 MB.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', height: 720, fps: 30, rate: 'size', mb: 15, akbps: 96 }),
  FF('snap', 'سناب شات', 'Snapchat', '1080، 30 فريم. خله طولي من فوق.', '1080, 30 fps. Switch to vertical at the top.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', height: 1080, fps: 30, akbps: 128 }),
  FF('x', 'منصة X', 'X (Twitter)', '1080، 60 فريم، صوت واضح.', '1080, 60 fps, clear sound.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', height: 1080, fps: 60, rate: 'kbps', kbps: 12000 }),
  FF('small', 'حجم صغير', 'Small file', 'H.265 بحجم صغير وجودة زينة.', 'H.265, small with good quality.', { ext: 'mp4', vcodec: 'hevc', acodec: 'aac', quality: 2, akbps: 128 }),
  FF('best', 'أعلى جودة', 'Best quality', 'مثل المقطع الأصلي تقريباً، حجمه كبير.', 'Almost like the original, big.', { ext: 'mp4', vcodec: 'hevc', acodec: 'aac', quality: 5, akbps: 320 }),
  FF('edit', 'للمونتاج (ProRes)', 'For editing (ProRes)', 'تفتحه بسوني فيقاس أو بريمير بدون ما تنزل جودته.', 'Opens in Vegas or Premiere without losing quality.', { ext: 'mov', vcodec: 'prores', acodec: 'pcm16', quality: 4 }),
  FF('web', 'للمواقع (WebM)', 'For websites (WebM)', 'حجم صغير يفتح بالمتصفح.', 'Small, opens in a browser.', { ext: 'webm', vcodec: 'vp9', acodec: 'opus', height: 1080, akbps: 128, quality: 3 }),
  FF('old', 'أجهزة قديمة (AVI)', 'Old devices (AVI)', 'للتلفزيونات والبرامج القديمة.', 'For old TVs and programs.', { ext: 'avi', vcodec: 'mpeg4', acodec: 'mp3', height: 720, fps: 30 }),
  FF('gif', 'صورة متحركة (GIF)', 'Moving picture (GIF)', 'بدون صوت، لحد دقيقة.', 'No sound, up to a minute.', { ext: 'gif', vcodec: 'gif', acodec: 'none', height: 360, fps: 15 }),
  FF('mp3', 'الصوت بس (MP3)', 'Sound only (MP3)', 'يطلع صوت الفيديو ملف بروحه.', "The video's sound as its own file.", { ext: 'mp3', acodec: 'mp3', akbps: 320 }),
  FF('wav', 'الصوت بس (WAV)', 'Sound only (WAV)', 'صوت بدون ضغط للمونتاج.', 'Uncompressed sound for editing.', { ext: 'wav', acodec: 'pcm16' }),
];
function fmts() { if (S9.fm) return S9.fm; let f = {}; try { f = JSON.parse(S9.fmRaw || '{}') || {}; } catch (e) { f = {}; } return (S9.fm = { own: Array.isArray(f.own) ? f.own.filter((x) => x && x.id && x.f && FMT_CAN[x.f.ext]) : [], fav: Array.isArray(f.fav) ? f.fav : [] }); }
const fmtKeep = () => call('stFormats', JSON.stringify(fmts())).catch(() => {});
const fmtOf = (id) => FMT_READY.find((x) => x.id === id) || fmts().own.find((x) => x.id === id);
const fmtName = (x) => (x.ready ? T(x.ar, x.en) : x.name);
// what is not possible together becomes the nearest that is
function fmtFix(f) {
  const [v, a] = FMT_CAN[f.ext]; if (v.length) { if (!v.includes(f.vcodec)) f.vcodec = v[0]; } else delete f.vcodec; if (!a.includes(f.acodec)) f.acodec = a[0];
  if (!['h264', 'hevc', 'av1', 'vp9', 'mpeg4'].includes(f.vcodec)) f.rate = 'quality'; if (f.ext === 'gif') { f.height = Math.min(f.height || 360, 720); f.fps = Math.min(f.fps || 15, 25); } if (f.acodec === 'mp3') f.akbps = Math.min(f.akbps, 320); if (f.acodec === 'opus') f.arate = 48000; return f;
}
function fmtSize(f) { // [w, h, fps]
  const V = S.P.vertical.on, h = f.height || (V ? 1080 : S.clip.h), fps = f.fps || Math.max(24, S.clip.fps); return V ? [h, Math.round(h * 16 / 9), fps] : [Math.round(h * S.clip.w / S.clip.h / 2) * 2, h, fps];
}
// about how big the file will be, in megabytes
function fmtMB(f) {
  const d = outDur(), [w, h, fps] = fmtSize(f), q = f.quality - 1, px = w * h; let v = 0;
  if (f.rate === 'size' && f.mb) return f.mb * 0.95; if (f.vcodec) { if (f.rate === 'kbps') v = f.kbps; else if (f.vcodec === 'prores') v = [45, 102, 147, 220, 330][q] * 1000 * px / 2073600 * fps / 30; else if (f.vcodec === 'dnxhr') v = [45, 45, 145, 220, 220][q] * 1000 * px / 2073600 * fps / 30; else if (f.vcodec === 'gif') v = px * fps * 2.2 / 1000; else if (f.vcodec === 'mjpeg') v = px * fps * [0.6, 0.8, 1.2, 1.7, 2.4][q] / 1000; else v = px * Math.pow(fps / 30, 0.7) * 30 * [0.03, 0.05, 0.085, 0.14, 0.23][q] * ({ hevc: 0.62, av1: 0.5, vp9: 0.65, mpeg4: 1.8 }[f.vcodec] || 1) / 1000; }
  const a = { none: 0, pcm16: 1536, pcm24: 2304, flac: 900 }[f.acodec]; return (v + (a == null ? f.akbps : a)) * d / 8 / 1024;
}
const mbText = (m) => (m >= 1024 ? (m / 1024).toFixed(1) + ' GB' : m >= 10 ? Math.round(m) + ' MB' : m.toFixed(1) + ' MB');
function fmtLine(f) { const [, h, fps] = fmtSize(f), P = [FMT_EXT[f.ext][0]]; if (f.vcodec && f.vcodec !== 'gif') P.push(FMT_V[f.vcodec][0]); if (f.vcodec) P.push(`${S.P.vertical.on ? h * 9 / 16 : h}p ${fps}`); else P.push(FMT_A[f.acodec][0]); return P.join(' · '); }
// the cards in the save window
function presetCards() {
  const only = onlyCuts(), multi = S.exp.multi, F = fmts(), cat = S9.fmtCat, isOn = (id) => (multi ? S.exp.picks.includes(id) : S.exp.preset === id);
  const base = PRESETS.map(([id, ar, en, dar, den]) => ({ id, base: true, name: T(ar, en), text: T(dar, den), kind: 'video' }));
  const more = [...F.own, ...FMT_READY].map((x) => ({ id: x.id, own: !x.ready, name: fmtName(x), text: x.ready ? T(x.dar, x.den) : fmtLine(x.f), f: x.f, kind: !x.f.vcodec ? 'audio' : x.f.ext === 'gif' ? 'gif' : 'video' }));
  let all = [...more.filter((x) => x.own), ...base, ...more.filter((x) => !x.own)]; const fav = (x) => F.fav.includes(x.id);
  if (cat === 'fav') all = all.filter(fav); else if (cat === 'own') all = all.filter((x) => x.own); else if (cat === 'audio') all = all.filter((x) => x.kind !== 'video'); else if (cat === 'video') all = all.filter((x) => x.kind === 'video');
  all = [...all.filter(fav), ...all.filter((x) => !fav(x))]; const n = S.exp.picks.filter((id) => (id !== 'copy' || only) && (PRESETS.some((p) => p[0] === id) || fmtOf(id))).length;
  const card = (x) => { const off = x.id === 'copy' && !only; return `<div class="fcard${isOn(x.id) ? ' on' : ''}${off ? ' off' : ''}"><button class="preset${isOn(x.id) ? ' on' : ''}" data-preset="${esc(x.id)}" ${off ? 'disabled' : ''} ${multi ? `role="checkbox" aria-checked="${isOn(x.id)}"` : `aria-pressed="${isOn(x.id)}"`}>${multi ? '<i class="pick"></i>' : ''}<b dir="auto">${esc(x.name)}</b><span>${off ? T('ينفع بس لما يكون التعديل قص بدون نصوص أو أصوات أو سرعة.', 'Only when the edit is just cuts, without text, sounds or speed.') : x.own ? `<span translate="no" dir="ltr">${esc(x.text)}</span>` : esc(x.text)}</span></button>
    <div class="fbtns"><button class="fstar${fav(x) ? ' on' : ''}" data-fav="${esc(x.id)}" aria-pressed="${fav(x)}" title="${fav(x) ? T('شيله من المفضلة', 'Remove from favourites') : T('حطه بالمفضلة', 'Add to favourites')}">${fav(x) ? '★' : '☆'}</button>${x.f ? `<button data-fedit="${esc(x.id)}" title="${x.own ? T('عدّله', 'Change it') : T('سوّ نسخة وعدّلها', 'Make a copy and change it')}">${T('عدّل', 'Edit')}</button>` : ''}</div></div>`; };
  const cats = [['all', 'الكل', 'All'], ['fav', 'المفضلة', 'Favourites'], ['own', 'إعداداتي', 'My own'], ['video', 'فيديو', 'Video'], ['audio', 'صوت و GIF', 'Sound & GIF']], cur = !multi && fmtOf(S.exp.preset);
  return `<div class="row wrap" style="margin-bottom:10px"><div class="chips" style="margin:0">${cats.map(([k, ar, en]) => `<button class="chip${cat === k ? ' on' : ''}" data-fcat9="${k}">${T(ar, en)}</button>`).join('')}</div><span class="spacer"></span><button class="btn small" id="fNew"><svg><use href="#i-plus"/></svg>${T('سوّ إعداد خاص', 'Make your own')}</button></div>
    <div class="presets f9${multi ? ' multi' : ''}">${all.map(card).join('') || `<div class="foot">${cat === 'fav' ? T('اضغط النجمة على أي إعداد ويطلع هني.', 'Press the star on any setting and it shows here.') : T('ما عندك إعدادات خاصة للحين. اضغط «سوّ إعداد خاص».', 'You have no settings of your own yet. Press “Make your own”.')}</div>`}</div>
    <label class="chk exp-multi" style="margin-top:10px"><input type="checkbox" id="expMulti" ${multi ? 'checked' : ''}> ${T('احفظ أكثر من نسخة مرة وحدة', 'Save more than one version at once')}</label>
    ${multi ? `<div class="foot">${n > 1 ? T(`بيحفظ ${copiesAr(n)} ورا بعض، كل وحدة باسم يوضح نوعها.`, `Saves ${n} versions one after another, each named for its kind.`) : T('اختار نسختين أو أكثر.', 'Pick two or more versions.')}</div>` : ''}
    ${loudRow()}
    <div class="foot" style="margin-top:12px">${cur ? `${T('الحجم التقريبي', 'About')}: <b translate="no" dir="ltr">${mbText(fmtMB(cur.f))}</b> · <span translate="no" dir="ltr">${fmtLine(cur.f)}</span><br>` : ''}${S.P.vertical.on ? T('الفيديو بيطلع طولي 9:16.', 'The video comes out vertical 9:16.') : T('الفيديو بيطلع عرضي مثل الأصلي.', 'The video comes out landscape like the original.')} ${T('المقطع الأصلي يبقى مثل ما هو.', 'The original clip stays as it is.')}<br>${T('يحفظ في', 'Saves to')}: <span translate="no" dir="ltr">${esc(S.init.folder)}</span></div>`;
}
// changing a way of saving
function fmtEditor() {
  const e = S9.edit, f = fmtFix(e.f), [vs, as] = FMT_CAN[f.ext], seg = (id, cur, L) => `<div class="seg wrap" data-fs="${id}">${L.map(([v, n]) => `<button data-v="${v}" class="${String(cur) === String(v) ? 'on' : ''}">${n}</button>`).join('')}</div>`, canRate = ['h264', 'hevc', 'av1', 'vp9', 'mpeg4'].includes(f.vcodec);
  const H = f.ext === 'gif' ? [240, 360, 480, 720] : [0, 2160, 1440, 1080, 720, 480], P = f.ext === 'gif' ? [10, 15, 20, 25] : [0, 24, 25, 30, 50, 60, 120], lossy = ['aac', 'mp3', 'opus'].includes(f.acodec), [w, h, fps] = fmtSize(f);
  return `<div class="fed"><div>
      ${fld(T('اسم الإعداد', 'Name'), null, `<input type="text" id="feName" dir="auto" maxlength="40" value="${esc(e.name)}" placeholder="${T('مثال: يوتيوب حقي', 'e.g. My YouTube')}">`)}
      ${fld(T('نوع الملف', 'File type'), null, `<div class="exts" data-fs="ext">${Object.entries(FMT_EXT).map(([k, [n, ar, en]]) => `<button data-v="${k}" class="${f.ext === k ? 'on' : ''}" title="${T(ar, en)}"><b translate="no">${n}</b></button>`).join('')}</div>`)}<div class="foot" style="margin:-6px 0 10px">${T(FMT_EXT[f.ext][1], FMT_EXT[f.ext][2])}</div>
      ${vs.length > 1 ? fld(T('نوع الضغط', 'Compression'), null, `<select data-fe="vcodec">${vs.map((k) => `<option value="${k}"${f.vcodec === k ? ' selected' : ''}>${FMT_V[k][0]} — ${T(FMT_V[k][1], FMT_V[k][2])}</option>`).join('')}</select>`) : ''}
      ${vs.length ? fld(T('المقاس', 'Size'), null, seg('height', H.includes(f.height) ? f.height : 'own', [...H.map((v) => [v, v ? v + 'p' : T('مثل الأصلي', 'As the original')]), ['own', T('غيره', 'Other')]]) + (H.includes(f.height) && !e.ownH ? '' : `<input type="number" data-fe="height" min="120" max="4320" step="2" value="${f.height || S.clip.h}" style="margin-top:6px;width:120px" aria-label="${T('الارتفاع', 'Height')}">`)) + fld(T('عدد الفريمات بالثانية', 'Frames per second'), null, seg('fps', f.fps, P.map((v) => [v, v || T('مثل الأصلي', 'As the original')]))) : ''}
    </div><div>
      ${vs.length && f.ext !== 'gif' ? (canRate ? fld(T('الجودة تنحسب بـ', 'Set the quality by'), null, seg('rate', f.rate, [['quality', T('مستوى الجودة', 'Quality level')], ['kbps', T('معدل ثابت', 'Bit rate')], ['size', T('حجم الملف', 'File size')]])) : '') +
        (f.rate === 'kbps' ? fld(T('المعدل (كيلوبت بالثانية)', 'Bit rate (kbps)'), null, `<input type="number" data-fe="kbps" min="200" max="400000" step="500" value="${f.kbps || 12000}">`) : f.rate === 'size' ? fld(T('أقصى حجم للملف (ميغا)', 'Largest file (MB)'), null, `<input type="number" data-fe="mb" min="1" max="100000" step="1" value="${f.mb || 25}">`) : fld(T('مستوى الجودة', 'Quality'), null, seg('quality', f.quality, [[1, T('أصغر', 'Smallest')], [2, T('صغيرة', 'Small')], [3, T('متوسطة', 'Medium')], [4, T('عالية', 'High')], [5, T('الأعلى', 'Highest')]]))) : ''}
      ${f.ext === 'gif' ? '' : fld(T('الصوت', 'Sound'), null, `<select data-fe="acodec">${as.map((k) => `<option value="${k}"${f.acodec === k ? ' selected' : ''}>${k === 'none' ? T('بدون صوت', 'No sound') : `${FMT_A[k][0]} — ${T(FMT_A[k][1], FMT_A[k][2])}`}</option>`).join('')}</select>`) + (lossy ? fld(T('جودة الصوت', 'Sound quality'), null, seg('akbps', f.akbps, [96, 128, 192, 256, 320].map((v) => [v, v + 'k']))) : '') + (f.acodec !== 'none' && f.acodec !== 'opus' ? fld(T('تردد الصوت', 'Sample rate'), null, seg('arate', f.arate, [[44100, '44.1 kHz'], [48000, '48 kHz']])) : '')}
      <div class="fsum"><div>${T('بيطلع تقريباً', 'It will be about')}</div><b translate="no" dir="ltr">${mbText(fmtMB(f))}</b><small translate="no" dir="ltr">${f.vcodec ? `${w}×${h} · ${fps} fps · ` : ''}${fmt(outDur(), false)}</small></div>
      <div class="row wrap"><button class="btn primary" id="feSave">${e.id ? T('احفظ التعديل', 'Save the changes') : T('احفظه بإعداداتي', 'Keep it')}</button><button class="btn ghost" id="feBack">${T('رجوع', 'Back')}</button>${e.id ? `<span class="spacer"></span><button class="btn small ghost" id="feDup">${T('نسخة ثانية', 'Duplicate')}</button><button class="btn small danger" id="feDel"><svg><use href="#i-del"/></svg>${T('احذفه', 'Delete')}</button>` : ''}</div>
    </div></div>`;
}
function fmtDraw() { const m = $('mBody'); m.innerHTML = S9.edit ? fmtEditor() : presetCards(); $('mOk').style.display = S9.edit ? 'none' : ''; $('mTitle').textContent = S9.edit ? T('إعداد حفظ خاص', 'Your own way of saving') : T('احفظ الفيديو', 'Save the video'); }
function fmtBind() {
  const m = $('mBody'), F = fmts();
  m.oninput = (e) => { const el = e.target; if (S9.edit && el.id === 'feName') S9.edit.name = el.value; };
  m.onchange = (e) => {
    const el = e.target;
    if (el.id === 'expMulti') { S.exp.multi = el.checked; if (S.exp.multi && !S.exp.picks.length) S.exp.picks = [S.exp.preset]; fmtDraw(); $('expMulti').focus(); }
    else if (el.dataset.fe) { const k = el.dataset.fe; if (el.type === 'number') { const v = clamp(+el.value || +el.min, +el.min, +el.max); S9.edit.f[k] = k === 'height' ? Math.round(v / 2) * 2 : v; } else S9.edit.f[k] = el.value; fmtDraw(); }
  };
  m.onclick = (e) => {
    const q = (s) => e.target.closest(s); let b;
    if (S9.edit) {
      const E = S9.edit;
      if ((b = q('[data-fs] button'))) { const k = b.closest('[data-fs]').dataset.fs, v = b.dataset.v; if (k === 'ext' || k === 'rate') { E.f[k] = v; if (v === 'kbps' && !E.f.kbps) E.f.kbps = 12000; if (v === 'size' && !E.f.mb) E.f.mb = 25; if (k === 'ext') E.ownH = false; } else if (k === 'height' && v === 'own') { E.ownH = true; E.f.height = E.f.height || S.clip.h; } else { if (k === 'height') E.ownH = false; E.f[k] = +v; } fmtDraw(); }
      else if (q('#feBack')) { S9.edit = null; fmtDraw(); }
      else if (q('#feDup')) { S9.edit = { name: E.name + ' 2', f: { ...E.f } }; fmtDraw(); $('feName').focus(); }
      else if (q('#feDel')) { F.own = F.own.filter((x) => x.id !== E.id); F.fav = F.fav.filter((x) => x !== E.id); S.exp.picks = S.exp.picks.filter((x) => x !== E.id); if (S.exp.preset === E.id) S.exp.preset = 'yt1080'; fmtKeep(); S9.edit = null; fmtDraw(); }
      else if (q('#feSave')) { const name = E.name.trim() || `${FMT_EXT[E.f.ext][0]} ${F.own.length + 1}`, x = F.own.find((z) => z.id === E.id); if (x) { x.name = name; x.f = fmtFix(E.f); } else { const id = uid('own'); F.own.unshift({ id, name, f: fmtFix(E.f) }); if (S.exp.multi) S.exp.picks.push(id); else S.exp.preset = id; } fmtKeep(); S9.edit = null; if (!['all', 'own'].includes(S9.fmtCat)) S9.fmtCat = 'own'; fmtDraw(); }
      return;
    }
    if ((b = q('[data-fav]'))) { const id = b.dataset.fav; F.fav = F.fav.includes(id) ? F.fav.filter((x) => x !== id) : [...F.fav, id]; fmtKeep(); fmtDraw(); }
    else if ((b = q('[data-fedit]'))) { const x = fmtOf(b.dataset.fedit); S9.edit = x.ready ? { name: fmtName(x) + T(' (حقي)', ' (mine)'), f: { ...x.f } } : { id: x.id, name: x.name, f: { ...x.f } }; fmtDraw(); }
    else if (q('#fNew')) { S9.edit = { name: '', f: { ...FMT_READY[2].f, rate: 'quality', quality: 4, height: 0, fps: 0 } }; fmtDraw(); $('feName').focus(); }
    else if ((b = q('[data-fcat9]'))) { S9.fmtCat = b.dataset.fcat9; fmtDraw(); }
    else if ((b = q('[data-preset]')) && !b.disabled) { const id = b.dataset.preset; if (S.exp.multi) S.exp.picks = S.exp.picks.includes(id) ? S.exp.picks.filter((x) => x !== id) : [...S.exp.picks, id]; else S.exp.preset = id; const y = m.scrollTop; fmtDraw(); m.scrollTop = y; const z = [...m.querySelectorAll('[data-preset]')].find((k) => k.dataset.preset === id); if (z) z.focus({ preventScroll: true }); }
    else if ((b = q('[data-loud]'))) { S.exp.loud = b.dataset.loud; fmtDraw(); const z = m.querySelector(`[data-loud="${S.exp.loud}"]`); if (z) z.focus(); }
  };
}
// how Go is told which way: a ready preset by its name, one of these as its settings
function expWay(id) { const x = fmtOf(id); return x ? 'fmt:' + JSON.stringify({ ...fmtFix({ ...x.f }), name: fmtName(x) }) : id; }
