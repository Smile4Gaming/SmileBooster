/* The side list of tools with its search, ready-made and own ways of saving, and the beat's step by step page.
   It comes before studio.js: nothing here runs until the page is up. */

/* ------------------------------------------------------------ the tools list */
// [id, icon, ar, en, tab or what it does, other words people search for]
const NAV = [
  ['g', 'أساسي', 'Basics', 'base'],
  ['media', 'bin', 'الملفات', 'Files', { tab: 'media' }, 'مشروع صور فيديو اضافة استيراد files import'],
  ['text', 'text', 'نصوص', 'Text', { tab: 'text' }, 'كتابة خطوط عنوان خط font title'],
  ['stickers', 'sticker', 'ملصقات', 'Stickers', { tab: 'stickers' }, 'ايموجي اعلام اسهم اشكال فقاعات emoji flags arrows'],
  ['audio', 'music', 'أصوات', 'Sounds', { tab: 'audio' }, 'موسيقى مؤثرات اغنية صوت music effects'],
  ['trans', 'trans', 'انتقالات', 'Transitions', { tab: 'trans' }, 'انتقال بين القطع transition'],
  ['color', 'color', 'ألوان', 'Colours', { tab: 'color' }, 'فلتر اضاءة تباين lut فلاتر color filter'],
  ['hide', 'eyeoff', 'غطّ جزء', 'Hide a part', { tab: 'hide' }, 'تغطية اخفاء تمويه ضباب بلور بكسل اسم شات blur pixelate hide censor'],
  ['green', 'pip', 'شيل الخلفية', 'Remove background', { tab: 'green' }, 'خلفية خضرا كروما اخضر ازرق لون قماش chroma key green screen background'],
  ['g', 'تلقائي', 'Automatic', 'auto'],
  ['smart', 'magic', 'مونتاج ذكي', 'Smart edit', { tab: 'smart' }, 'تلقائي ذكاء منتج عني بضغطة لحظات auto edit ai'],
  ['captions', 'cc', 'ترجمة الكلام', 'Captions', { tool: 1 }, 'كلمة كلمة كابشن سبتايتل subtitles'],
  ['shorts', 'phone', 'شورتس', 'Shorts', { tab: 'shorts' }, 'مقاطع قصيرة تيك توك ريلز لحظات حماس tiktok reels'],
  ['beat', 'wave', 'قص على الدقة', 'Cut to the beat', { tab: 'beat' }, 'موسيقى دقات ايقاع مونتاج beat montage'],
  ['silence', 'silence', 'حذف الفراغات', 'Remove dead time', { tool: 0 }, 'سكوت صمت فراغ silence'],
  ['zoom', 'mouse', 'زوم مع الماوس', 'Zoom on the mouse', { tool: 3 }, 'تكبير زوم zoom'],
  ['vertical', 'phone', 'طولي للجوال', 'Vertical video', { tool: 2 }, '9:16 طولي كاميرا vertical'],
  ['g', 'قناتي', 'My channel', 'mine'],
  ['styles', 'save', 'قوالب المونتاج', 'My templates', { tab: 'styles' }, 'ستايل قالب حفظ نفس الشكل template style preset'],
  ['intro', 'film', 'مقدمة', 'Intro', { act: 'intro' }, 'انترو بداية قالب intro'],
  ['outro', 'film', 'خاتمة', 'Outro', { act: 'outro' }, 'نهاية اوترو حسابات end screen'],
  ['thumb', 'photo', 'صورة مصغرة', 'Thumbnail', { act: 'cover' }, 'غلاف ثمبنيل thumbnail cover'],
];
// things that are not in the list but can be searched for: [ar, en, action, other words, where the user finds it]
const NAV_MORE = [
  ['عناوين وهاشتاقات', 'Titles & hashtags', 'titles', 'عنوان هاشتاق تاقات وصف يوتيوب تيك توك ترند title tags hashtags description trends'],
  ['احفظ الفيديو', 'Save the video', 'export', 'تصدير رندر صيغة امتداد gif mp3 mov export render'], ['سجّل تعليق صوتي', 'Record a voiceover', 'voice', 'مايك صوتي voice'], ['جمّد اللقطة', 'Freeze the frame', 'freeze', 'ثبت صورة freeze'], ['شغّل القطعة بالعكس', 'Play backwards', 'reverse', 'عكس ريفيرس reverse'],
  ['افصل الصوت عن الفيديو', 'Detach the sound', 'detach', 'فصل'], ['اربط الصوت بالفيديو', 'Link sound to video', 'link', 'ربط'], ['قص هني', 'Split here', 'split', 'قص تقسيم cut'], ['أضف تراك فيديو', 'Add a video track', 'vtrack', 'تراك'], ['أضف تراك صوت', 'Add an audio track', 'atrack', 'تراك'], ['فيديو صغير فوق الفيديو', 'Picture in picture', 'pip', 'كاميرا pip'],
  ['حط علامة', 'Add a marker', 'marker', 'ماركر marker'], ['المكسر', 'Mixer', 'mixer', 'صوت مستوى'], ['سجل التعديلات', 'Edit history', 'history', 'تراجع history'], ['النسخ السابقة', 'Older versions', 'versions', 'نسخة قديمة'], ['احفظ المشروع', 'Save the project', 'save', 'مشروع'], ['افتح مشروع', 'Open a project', 'open', 'مشروع'], ['اختصارات الكيبورد', 'Keyboard shortcuts', 'keys', 'ازرار كيبورد'], ['ألوان الواجهة', 'Interface colours', 'theme', 'ثيم لون theme'], ['ثبّت عرض اللوحات', 'Lock the panel widths', 'lockpanels', 'تثبيت توسيع'],
];
// the parts of the list open and close with a press; only the basics are open until the user opens another ('-' = all closed)
const navOpen = () => { const o = panels().open || 'base'; return new Set(o.split(',').filter((x) => ['base', 'auto', 'mine'].includes(x))); };
function navToggle(id) { const o = navOpen(); if (o.has(id)) o.delete(id); else o.add(id); panels().open = [...o].join(',') || '-'; savePanels(); navRender(); const b = $('navList').querySelector(`[data-navg="${id}"]`); if (b) { b.focus({ preventScroll: true }); if (o.has(id)) { let n = b; while (n.nextElementSibling && !n.nextElementSibling.dataset.navg) n = n.nextElementSibling; n.scrollIntoView({ block: 'nearest' }); } } }
function navOn() { // which line is lit
  if (S.rail === 'tools') return (NAV.find((n) => n[4] && n[4].tool === (S.toolTab || 0)) || [])[0];
  if (S.rail === 'bumper') return S.bumpKind === 'outro' ? 'outro' : 'intro';
  return S.rail;
}
function navGo(id) { const n = NAV.find((x) => x[0] === id); if (!n) return; const d = n[4]; if (d.tab) setRail(d.tab); else if (d.tool != null) toolGo(d.tool); else ACTS[d.act](); if (id !== 'thumb') toolDrop(); }
function navRender() {
  const box = $('railTabs'), q = plain((S9.q || '').trim()), on = navOn(), slim = !!panels().slim;
  document.querySelector('.app').classList.toggle('slim', slim);
  const item = (n) => `<button data-nav="${n[0]}"${n[4].tab ? ` data-tab="${n[4].tab}"` : ''} class="${on === n[0] ? 'on' : ''}" title="${T(n[2], n[3])}"${on === n[0] ? ' aria-current="page"' : ''}><svg><use href="#i-${n[1]}"/></svg><span>${T(n[2], n[3])}</span></button>`;
  let list;
  if (q) {
    const hit = (t) => q.split(/\s+/).every((w) => plain(t).includes(w)), a = NAV.filter((n) => n[4] && hit(n[2] + ' ' + n[3] + ' ' + n[5])), b = NAV_MORE.filter((n) => hit(n[0] + ' ' + n[1] + ' ' + n[3]));
    list = a.map(item).join('') + b.map((n) => `<button data-navact="${n[2]}"><svg><use href="#i-search9"/></svg><span>${T(n[0], n[1])}</span></button>`).join('') || `<div class="nav-none">${T('ما لقينا أداة بهالاسم.', 'No tool with that name.')}</div>`;
  } else {
    const open = navOpen(); let g = '', has = {}; NAV.forEach((n) => { if (n[0] === 'g') g = n[3]; else if (n[0] === on) has[g] = true; });
    list = NAV.map((n) => { if (n[0] !== 'g') return open.has(g) ? item(n) : ''; g = n[3]; const o = open.has(g), t = T(n[1], n[2]); return `<button class="nav-g${o ? ' open' : ''}${!o && has[g] ? ' in' : ''}" data-navg="${g}" aria-expanded="${o}" title="${o ? T('سكّر', 'Close') : T('افتح', 'Open')}: ${t}"><span>${t}</span><i aria-hidden="true"></i></button>`; }).join('');
  }
  $('navList').innerHTML = list; box.classList.toggle('finding', !!q);
  const pin = $('navPin'); if (pin) { const L = !!panels().locked; pin.classList.toggle('on', L); pin.setAttribute('aria-pressed', L); pin.title = L ? T('العرض مثبّت. اضغط عشان تفكه', 'Widths are locked. Press to unlock') : T('ثبّت عرض اللوحات', 'Lock the panel widths'); }
  const f = $('navFold'); if (f) { f.title = slim ? T('وسّع القائمة', 'Widen the list') : T('صغّر القائمة', 'Shrink the list'); f.setAttribute('aria-label', f.title); }
}
// the list's own border: drag it to make the list wider, twice to put it back
function navSplit(sp, box) {
  sp.addEventListener('dblclick', () => { if (panels().locked) return; panels().nav = 0; applyPanels(); savePanels(); afterPanels(); });
  sp.addEventListener('pointerdown', (e) => {
    if (panels().locked || e.button !== 0) return; e.preventDefault(); sp.setPointerCapture(e.pointerId);
    const r = box.getBoundingClientRect(), right = r.left > window.innerWidth / 2, most = Math.max(140, Math.min(340, window.innerWidth - $('rail').getBoundingClientRect().width - $('insp').getBoundingClientRect().width - 420));
    sp.classList.add('drag'); document.body.classList.add('resizing');
    const move = (ev) => { const w = Math.round(right ? r.right - ev.clientX : ev.clientX - r.left); panels().nav = Math.max(130, Math.min(most, w)); applyPanels(); if (!sp._raf) sp._raf = requestAnimationFrame(() => { sp._raf = 0; layoutStage(); }); };
    const up = () => { ['pointermove', 'pointerup', 'pointercancel'].forEach((n, i) => sp.removeEventListener(n, i ? up : move)); sp.classList.remove('drag'); document.body.classList.remove('resizing'); savePanels(); afterPanels(); };
    sp.addEventListener('pointermove', move); sp.addEventListener('pointerup', up); sp.addEventListener('pointercancel', up);
  });
}
function navInit() {
  const box = $('railTabs');
  box.innerHTML = `<div class="nav-find"><svg><use href="#i-search9"/></svg><input type="search" id="navQ" placeholder="${T('دوّر على أداة...', 'Find a tool...')}" aria-label="${T('دوّر على أداة', 'Find a tool')}" autocomplete="off" spellcheck="false"></div><div class="nav-list" id="navList"></div>
    <div class="nav-foot"><button id="navFold"><svg><use href="#i-fold9"/></svg></button><button id="navPin" aria-label="${T('ثبّت عرض اللوحات', 'Lock the panel widths')}"><svg><use href="#i-pin9"/></svg><span>${T('تثبيت', 'Lock')}</span></button></div><div class="nav-split" id="navSplit"></div>`;
  navSplit($('navSplit'), box);
  $('navQ').oninput = (e) => { S9.q = e.target.value; navRender(); };
  $('navQ').onkeydown = (e) => { e.stopPropagation(); if (e.key === 'Enter') { const b = $('navList').querySelector('button'); if (b && S9.q) b.click(); } else if (e.key === 'Escape') { S9.q = ''; e.target.value = ''; navRender(); e.target.blur(); } };
  $('navFold').onclick = () => { panels().slim = !panels().slim; savePanels(); navRender(); afterPanels(); };
  $('navPin').onclick = () => { lockPanels(); navRender(); };
  box.addEventListener('click', (e) => {
    const g = e.target.closest('[data-navg]'); if (g) { navToggle(g.dataset.navg); return; }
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
  if (box.querySelector(':scope > .more9:not(.p9list)')) return;
  const kind = S.sel ? S.sel.kind : navOn() === 'captions' ? 'cap' : 'clip', d = document.createElement('details'); d.className = 'more9'; d.open = !!S9.more[kind]; d.innerHTML = `<summary>${T('خيارات أكثر', 'More options')}</summary>`; last.replaceWith(d); move.forEach((k) => d.append(k)); d.ontoggle = () => { S9.more[kind] = d.open; };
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
  FF('shorts', 'شورتس وريلز (إطار طولي)', 'Shorts & Reels (tall frame)', '1080×1920. مقطعك كامل بالنص وورا خلفية مضبّبة.', '1080×1920. Your whole video in the middle over a blurred copy.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', w: 1080, h: 1920, fit: 'blur' }),
  FF('insta', 'انستقرام (4:5)', 'Instagram (4:5)', '1080×1350، ياخذ أكبر مساحة بالصفحة.', '1080×1350, the most room in the feed.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', w: 1080, h: 1350, fit: 'blur', fps: 30 }),
  FF('square', 'مربع (1:1)', 'Square (1:1)', '1080×1080، للمنشورات والإعلانات.', '1080×1080, for posts and ads.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', w: 1080, h: 1080, fit: 'blur', fps: 30 }),
  FF('yt2k', 'يوتيوب 2K', 'YouTube 2K', '1440p. يوتيوب يعطيه جودة أوضح من 1080.', '1440p. YouTube gives it a clearer picture than 1080.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', height: 1440, akbps: 256 }),
  FF('mail', 'إيميل (أقل من 25 ميغا)', 'E-mail (under 25 MB)', 'يصغّر المقطع عشان ينرفق بالإيميل.', 'Shrinks the clip so it can be attached.', { ext: 'mp4', vcodec: 'h264', acodec: 'aac', height: 720, fps: 30, rate: 'size', mb: 24, akbps: 128 }),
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
  if (!['h264', 'hevc', 'av1', 'vp9', 'mpeg4'].includes(f.vcodec)) f.rate = 'quality'; if (f.ext === 'gif') { f.height = Math.min(f.height || 360, 720); f.fps = Math.min(f.fps || 15, 25); }
  if (f.w && f.vcodec) { const L = f.ext === 'gif' ? 1280 : 7680, e2 = (v) => Math.round(v / 2) * 2, k = Math.min(1, L / Math.max(f.w, f.h)); f.w = clamp(e2(f.w * k), f.ext === 'gif' ? 32 : 160, L); f.h = clamp(e2(f.h * k), f.ext === 'gif' ? 32 : 160, L); f.fit = f.fit || 'blur'; if (f.vcodec === 'h264' && Math.max(f.w, f.h) > 4096) { if (v.includes('hevc')) f.vcodec = 'hevc'; else { const q = 4096 / Math.max(f.w, f.h); f.w = e2(f.w * q); f.h = e2(f.h * q); } } }
  if (f.acodec === 'mp3') f.akbps = Math.min(f.akbps, 320); if (f.acodec === 'opus') f.arate = 48000; return f;
}
function fmtSize(f) { // [w, h, fps]
  if (f.w) return [f.w, f.h, f.fps || Math.max(24, S.clip.fps)];
  const V = S.P.vertical.on, h = f.height || (V ? 1080 : S.clip.h), fps = f.fps || Math.max(24, S.clip.fps); return V ? [h, Math.round(h * 16 / 9), fps] : [Math.round(h * S.clip.w / S.clip.h / 2) * 2, h, fps];
}
// about how big the file will be, in megabytes: worked out when the bit rate is known, else guessed until the test answers
function fmtMB(f) {
  const d = outDur(), [w, h, fps] = fmtSize(f), q = f.pct ? f.pct / 25 : f.quality - 1, px = w * h, at = (L) => { const i = Math.min(3, Math.floor(q)); return L[i] + (L[i + 1] - L[i]) * (q - i); }, near = Math.round(q); let v = 0;
  if (f.rate === 'size' && f.mb) return f.mb * 0.96; if (f.vcodec) { if (f.rate === 'kbps') v = f.kbps; else if (f.vcodec === 'prores') v = [45, 102, 147, 220, 330][near] * 1000 * px / 2073600 * fps / 30; else if (f.vcodec === 'dnxhr') v = [45, 45, 145, 220, 220][near] * 1000 * px / 2073600 * fps / 30; else if (f.vcodec === 'gif') v = px * fps * 2.2 / 1000; else if (f.vcodec === 'mjpeg') v = px * fps * at([0.6, 0.8, 1.2, 1.7, 2.4]) / 1000; else v = px * Math.pow(fps / 30, 0.7) * 30 * at([0.03, 0.05, 0.085, 0.14, 0.23]) * ({ hevc: 0.62, av1: 0.5, vp9: 0.65, mpeg4: 1.8 }[f.vcodec] || 1) / 1000; }
  const a = { none: 0, pcm16: f.arate * 32 / 1000, pcm24: f.arate * 48 / 1000, flac: 900 }[f.acodec]; return (v + (a == null ? f.akbps : a)) * 1000 / 8 * d * 1.002 / 1048576;
}
/* the exact size: the program saves short parts of this very video the same way and measures them */
const SZ = {}; let szTimer = 0;
const szKey = (way) => { const p = S.P; let h = 7; for (const c of way + JSON.stringify([p.segments.map((g) => [g.src || '', g.in, g.out, g.speed]), p.vertical])) h = (h * 31 + c.codePointAt(0)) | 0; return String(h); };
const szWay = (f) => 'fmt:' + JSON.stringify({ ...f, name: '' });
function szAsk(way) { // {mb} once known; asks for it when it isn't
  const k = szKey(way), had = SZ[k]; clearTimeout(szTimer); if (had) return had;
  if (!window.stSizeTest) return { error: true };
  szTimer = setTimeout(() => { if (!$('modal').classList.contains('on') || S.exp.running) return; SZ[k] = { busy: true }; for (const x in SZ) if (x !== k && SZ[x].busy) delete SZ[x]; call('stSizeTest', k, S.P, way).catch(() => { SZ[k] = { error: true }; szShow(k); }); }, 450);
  return { busy: true };
}
function onSizeTest(d) { SZ[d.key] = d.error ? { error: true } : { mb: d.mb }; szShow(d.key); }
function szShow(k) { const el = document.querySelector(`[data-sz="${k}"]`); if (el) el.outerHTML = szText(el.dataset.way, +el.dataset.guess, el.dataset.big === '1'); }
// the size as shown: big in the editor, in a line under the cards
function szText(way, guess, big, sure) {
  const r = sure ? { mb: guess } : szAsk(way), n = mbText(r.mb || guess), note = r.busy ? T('نقيس من مقطعك...', 'Measuring on your clip...') : r.mb ? (sure ? T('محسوب من المعدل', 'Worked out from the bit rate') : T('مقاس من مقطعك نفسه ✓', 'Measured on this very clip ✓')) : T('تقدير', 'A guess');
  return big ? `<div data-sz="${szKey(way)}" data-way="${esc(way)}" data-guess="${guess}" data-big="1"><b translate="no" dir="ltr">${r.busy ? '≈ ' : ''}${n}</b><small class="szn${r.busy ? ' busy' : ''}">${note}</small></div>`
    : `<span data-sz="${szKey(way)}" data-way="${esc(way)}" data-guess="${guess}"><b translate="no" dir="ltr">${r.busy ? '≈ ' : ''}${n}</b> <span class="szn${r.busy ? ' busy' : ''}">(${note})</span></span>`;
}
const mbText = (m) => (m >= 1024 ? (m / 1024).toFixed(2) + ' GB' : m >= 100 ? Math.round(m) + ' MB' : m.toFixed(1) + ' MB');
function fmtLine(f) { const [w9, h, fps] = fmtSize(f), P = [FMT_EXT[f.ext][0]]; if (f.vcodec && f.vcodec !== 'gif') P.push(FMT_V[f.vcodec][0]); if (f.vcodec && f.w) P.push(`${w9}×${h} ${fps}`); else if (f.vcodec) P.push(`${S.P.vertical.on ? h * 9 / 16 : h}p ${fps}`); else P.push(FMT_A[f.acodec][0]); return P.join(' · '); }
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
    <div class="foot" style="margin-top:12px">${szBase()}${cur && cur.f.w ? T('الفيديو بيطلع بالمقاس', 'The video comes out at') + ` <span translate="no" dir="ltr">${cur.f.w}×${cur.f.h}</span>.` : S.P.vertical.on ? T('الفيديو بيطلع طولي 9:16.', 'The video comes out vertical 9:16.') : T('الفيديو بيطلع عرضي مثل الأصلي.', 'The video comes out landscape like the original.')} ${T('المقطع الأصلي يبقى مثل ما هو.', 'The original clip stays as it is.')}</div>${saveBox()}`;
}
// the line with the size, for the way that is picked
function szBase() {
  if (S.exp.multi || S.exp.preset === 'copy') return ''; const x = fmtOf(S.exp.preset), id = S.exp.preset; let way, guess, sure = false, line = '';
  if (x) { way = szWay(x.f); guess = fmtMB(x.f); sure = !x.f.vcodec || x.f.rate !== 'quality'; line = ` · <span translate="no" dir="ltr">${fmtLine(x.f)}</span>`; }
  else { way = id; sure = id === 'light'; guess = sure ? 9.2 : fmtMB({ ext: 'mp4', vcodec: id === 'yt4k' ? 'hevc' : 'h264', acodec: 'aac', akbps: 192, arate: 48000, height: id === 'yt4k' ? 2160 : 1080, fps: Math.min(60, Math.max(24, S.clip.fps)), rate: 'quality', quality: id === 'social' ? 3 : 4 }); }
  return `${T('حجم الملف', 'File size')}: ${szText(way, guess, false, sure)}${line}<br>`;
}
/* the shape and the size of the picture */
const SHAPES = [['orig', 'مثل الأصلي', 'As the original', 0, 0], ['16:9', 'عرضي', 'Landscape', 16, 9], ['9:16', 'طولي', 'Vertical', 9, 16], ['4:5', 'انستقرام', 'Instagram', 4, 5], ['1:1', 'مربع', 'Square', 1, 1], ['21:9', 'سينمائي', 'Cinematic', 64, 27], ['4:3', 'قديم', 'Classic', 4, 3], ['own', 'على كيفك', 'Your own', 0, 0]];
const SIDES = [[2160, '4K'], [1440, '2K'], [1080, '1080'], [720, '720'], [480, '480'], [360, '360']];
const compSize = () => (S.P.vertical.on ? [1080, 1920] : [S.clip.w, S.clip.h]);
const shapeOf = (e) => { const f = e.f; if (e.own) return 'own'; if (!f.w) return 'orig'; const s = SHAPES.find((x) => x[3] && Math.abs(f.w / f.h / (x[3] / x[4]) - 1) < 0.006); return s ? s[0] : 'own'; };
const otherShape = (f) => { const [cw, ch] = compSize(); return !!f.w && Math.abs(f.w / f.h / (cw / ch) - 1) >= 0.012; };
function toShape(f, rw, rh, side) { const k = side / Math.min(rw, rh), e2 = (v) => Math.round(v / 2) * 2; f.w = e2(rw * k); f.h = e2(rh * k); f.height = 0; }
function shapePick(E, id) {
  const f = E.f, [w, h] = fmtSize(f), s = SHAPES.find((x) => x[0] === id); E.own = id === 'own';
  if (id === 'orig') { f.w = f.h = 0; f.height = 0; } else if (id === 'own') { f.w = w; f.h = h; } else { const m = Math.min(w, h); toShape(f, s[3], s[4], f.ext === 'gif' ? 360 : (SIDES.find((x) => Math.abs(x[0] - m) < 40) || [m > 1440 ? 2160 : 1080])[0]); }
}
function typeSize(E, k, v) { // one side typed; the other follows while the shape is held
  const f = E.f, [w, h] = fmtSize(f), r = w / h; if (!f.w) { f.w = w; f.h = h; f.height = 0; } f[k] = v; if (E.lock) f[k === 'w' ? 'h' : 'w'] = Math.round((k === 'w' ? v / r : v * r) / 2) * 2; else E.own = false;
}
// how it will look: the picture on the preview put in the chosen frame
function framePreview() {
  const cv = $('feCv'), v = $('view'); if (!cv || !S9.edit) return; const f = S9.edit.f, [w, h] = fmtSize(f), k = Math.min(230 / w, 150 / h), W = cv.width = Math.max(8, Math.round(w * k * 2)), H = cv.height = Math.max(8, Math.round(h * k * 2)), x = cv.getContext('2d'); cv.style.width = W / 2 + 'px';
  x.fillStyle = '#000'; x.fillRect(0, 0, W, H); if (!v.width) return; const a = v.width / v.height, big = (z) => { const s = Math.max(W / a, H) * (z || 1); return [a * s, s]; };
  if (f.w && f.fit === 'fill') { const [dw, dh] = big(), p = ((f.pos || 50) - 1) / 99, q = (f.pos || 50) === 50 ? 0.5 : p; x.drawImage(v, (W - dw) * q, (H - dh) * q, dw, dh); return; }
  if (f.w && f.fit !== 'bars') { const [dw, dh] = big(1.1); x.filter = 'blur(12px) brightness(.8)'; x.drawImage(v, (W - dw) / 2, (H - dh) / 2, dw, dh); x.filter = 'none'; }
  const s = Math.min(W / a, H); x.drawImage(v, (W - a * s) / 2, (H - s) / 2, a * s, s);
}
// changing a way of saving
function fmtEditor() {
  const e = S9.edit, f = fmtFix(e.f), [vs, as] = FMT_CAN[f.ext], seg = (id, cur, L) => `<div class="seg wrap" data-fs="${id}">${L.map(([v, n]) => `<button data-v="${v}" class="${String(cur) === String(v) ? 'on' : ''}">${n}</button>`).join('')}</div>`, canRate = ['h264', 'hevc', 'av1', 'vp9', 'mpeg4'].includes(f.vcodec);
  const gif = f.ext === 'gif', P = gif ? [10, 15, 20, 25] : [0, 24, 30, 60, 120], lossy = ['aac', 'mp3', 'opus'].includes(f.acodec), [w, h, fps] = fmtSize(f), shape = shapeOf(e), small = Math.min(w, h), sides = SIDES.filter(([v]) => !gif || v <= 720), fine = !['prores', 'dnxhr'].includes(f.vcodec);
  const ico = (rw, rh) => { const k = 20 / Math.max(rw, rh); return `<i style="width:${Math.max(7, rw * k)}px;height:${Math.max(7, rh * k)}px"></i>`; }, [cw, ch] = compSize(), sure = !f.vcodec || f.rate !== 'quality', pct = f.pct || [1, 25, 50, 75, 100][f.quality - 1];
  const picture = `${fld(T('شكل الفيديو', 'Shape'), null, `<div class="shapes" data-fs="shape">${SHAPES.map(([id, ar, en, rw, rh]) => `<button data-v="${id}" class="${shape === id ? 'on' : ''}">${id === 'orig' ? ico(cw, ch) : id === 'own' ? '<svg><use href="#i-gear9"/></svg>' : ico(rw, rh)}<span>${T(ar, en)}</span>${rw ? `<small translate="no" dir="ltr">${id}</small>` : ''}</button>`).join('')}</div>`)}
      ${fld(T('الوضوح', 'Resolution'), null, seg('side', shape === 'orig' && !f.height ? 0 : small, [...(shape === 'orig' ? [[0, T('مثل الأصلي', 'As the original')]] : []), ...sides]))}
      ${fld(T('المقاس بالضبط (تقدر تكتبه)', 'Exact size (you can type it)'), null, `<div class="wh"><label>${T('العرض', 'Width')}<input type="number" data-fe="w" min="160" max="7680" step="2" value="${w}"></label><button class="ibtn" id="feSwap" title="${T('اقلب: عرضي ↔ طولي', 'Swap: landscape ↔ vertical')}" aria-label="${T('اقلب العرض والطول', 'Swap width and height')}"><svg><use href="#i-swap9"/></svg></button><label>${T('الطول', 'Height')}<input type="number" data-fe="h" min="160" max="7680" step="2" value="${h}"></label></div><label class="chk" style="margin-top:6px"><input type="checkbox" id="feLock" ${e.lock ? 'checked' : ''}> ${T('حافظ على الشكل لما أغيّر رقم', 'Keep the shape when I change a number')}</label>`)}
      ${otherShape(f) ? fld(T('شلون يدخل الفيديو بهالشكل؟', 'How should the video fit this shape?'), null, seg('fit', f.fit, [['blur', T('كامل بخلفية مضبّبة', 'Whole, blurred behind')], ['fill', T('يعبّي الشاشة (ينقص الأطراف)', 'Fill (edges cut)')], ['bars', T('كامل بحواف سودا', 'Whole, black bars')]])) + (f.fit === 'fill' ? fld(w / h < cw / ch ? T('وين تبي القص: يسار أو يمين', 'What stays: left or right') : T('وين تبي القص: فوق أو تحت', 'What stays: top or bottom'), (f.pos || 50) + '%', `<input type="range" data-fe="pos" data-unit="%" min="1" max="100" step="1" value="${f.pos || 50}" dir="ltr">`) : '') : ''}
      ${otherShape(f) && h > w && !S.P.vertical.on ? `<div class="foot">${T('تبي الكاميرا فوق واللعب تحت؟ شغّل «طولي للجوال» من قائمة الأدوات، والحفظ يطلع مثلها.', 'Want the camera on top and the game below? Turn on “Vertical video” in the tools list and saving follows it.')}</div>` : ''}`;
  return `<div class="fed"><div>
      ${fld(T('اسم الإعداد', 'Name'), null, `<input type="text" id="feName" dir="auto" maxlength="40" value="${esc(e.name)}" placeholder="${T('مثال: يوتيوب حقي', 'e.g. My YouTube')}">`)}
      ${fld(T('نوع الملف', 'File type'), null, `<div class="exts" data-fs="ext">${Object.entries(FMT_EXT).map(([k, [n, ar, en]]) => `<button data-v="${k}" class="${f.ext === k ? 'on' : ''}" title="${T(ar, en)}"><b translate="no">${n}</b></button>`).join('')}</div>`)}<div class="foot" style="margin:-6px 0 10px">${T(FMT_EXT[f.ext][1], FMT_EXT[f.ext][2])}</div>
      ${vs.length ? picture : ''}
    </div><div>
      ${vs.length ? `<div class="fprev"><canvas id="feCv"></canvas></div>` : ''}
      ${vs.length > 1 ? fld(T('نوع الضغط', 'Compression'), null, `<select data-fe="vcodec">${vs.map((k) => `<option value="${k}"${f.vcodec === k ? ' selected' : ''}>${FMT_V[k][0]} — ${T(FMT_V[k][1], FMT_V[k][2])}</option>`).join('')}</select>`) : ''}
      ${vs.length ? fld(T('عدد الفريمات بالثانية', 'Frames per second'), null, `<div class="row wrap">${seg('fps', P.includes(f.fps) ? f.fps : 'x', P.map((v) => [v, v || T('مثل الأصلي', 'As the original')]))}<input type="number" data-fe="fps" min="5" max="${gif ? 25 : 240}" step="1" value="${fps}" style="width:76px" aria-label="${T('اكتب عدد الفريمات', 'Type the frames per second')}"></div>`) : ''}
      ${vs.length && !gif ? (canRate ? fld(T('الجودة تنحسب بـ', 'Set the quality by'), null, seg('rate', f.rate, [['quality', T('مستوى الجودة', 'Quality level')], ['kbps', T('معدل ثابت', 'Bit rate')], ['size', T('حجم الملف', 'File size')]])) : '') +
        (f.rate === 'kbps' ? fld(T('المعدل (ميغابت بالثانية)', 'Bit rate (Mbps)'), null, seg('kbps', f.kbps, [[5000, '5'], [8000, '8'], [12000, '12'], [20000, '20'], [40000, '40'], [80000, '80']]) + `<input type="number" data-fe="mbps" min="0.2" max="400" step="0.5" value="${(f.kbps || 12000) / 1000}" style="margin-top:6px;width:110px" aria-label="${T('اكتب المعدل', 'Type the bit rate')}">`)
          : f.rate === 'size' ? fld(T('أقصى حجم للملف (ميغا)', 'Largest file (MB)'), null, seg('mb', f.mb, [[10, '10'], [16, '16'], [25, '25'], [50, '50'], [100, '100'], [500, '500']]) + `<input type="number" data-fe="mb" min="1" max="100000" step="1" value="${f.mb || 25}" style="margin-top:6px;width:110px" aria-label="${T('اكتب الحجم', 'Type the size')}">${sizeWarn(f)}`)
            : '<div class="fq">' + fld(T('مستوى الجودة', 'Quality'), fine ? pct + '%' : null, seg('quality', fine && f.pct && ![1, 25, 50, 75, 100].includes(f.pct) ? 0 : f.pct ? Math.round(f.pct / 25) + 1 : f.quality, [[1, T('أصغر', 'Smallest')], [2, T('صغيرة', 'Small')], [3, T('متوسطة', 'Medium')], [4, T('عالية', 'High')], [5, T('الأعلى', 'Highest')]])) + (fine ? `<div class="fld"><input type="range" data-fe="pct" data-unit="%" min="1" max="100" step="1" value="${pct}" aria-label="${T('الجودة بالضبط', 'Exact quality')}"></div>` : '') + '</div>') : ''}
      ${['h264', 'hevc', 'av1', 'vp9'].includes(f.vcodec) ? fld(T('سرعة الحفظ', 'Saving speed'), null, seg('speed', f.speed || '', [['fast', T('أسرع', 'Faster')], ['', T('متوازن', 'Balanced')], ['best', T('أدق (أبطأ)', 'Finer (slower)')]])) : ''}
      ${gif ? '' : fld(T('الصوت', 'Sound'), null, `<select data-fe="acodec">${as.map((k) => `<option value="${k}"${f.acodec === k ? ' selected' : ''}>${k === 'none' ? T('بدون صوت', 'No sound') : `${FMT_A[k][0]} — ${T(FMT_A[k][1], FMT_A[k][2])}`}</option>`).join('')}</select>`) + (lossy ? fld(T('جودة الصوت', 'Sound quality'), null, seg('akbps', f.akbps, [96, 128, 192, 256, 320].map((v) => [v, v + 'k']))) : '') + (f.acodec !== 'none' && f.acodec !== 'opus' ? fld(T('تردد الصوت', 'Sample rate'), null, seg('arate', f.arate, [[44100, '44.1 kHz'], [48000, '48 kHz']])) : '')}
    </div></div>
    <div class="fbar"><div class="fsum"><div>${T('حجم الملف', 'File size')}</div>${szText(szWay(f), fmtMB(f), true, sure)}<small translate="no" dir="ltr">${f.vcodec ? `${w}×${h} · ${fps} fps · ` : ''}${fmt(outDur(), false)}</small></div><div class="row wrap fbtn"><button class="btn primary" id="feSave">${e.id ? T('احفظ التعديل', 'Save the changes') : T('احفظه بإعداداتي', 'Keep it')}</button><button class="btn ghost" id="feBack">${T('رجوع', 'Back')}</button>${e.id ? `<span class="spacer"></span><button class="btn small ghost" id="feDup">${T('نسخة ثانية', 'Duplicate')}</button><button class="btn small danger" id="feDel"><svg><use href="#i-del"/></svg>${T('احذفه', 'Delete')}</button>` : ''}</div></div>`;
}
// a size too small for the length: say so before it is saved
function sizeWarn(f) {
  const [w, h, fps] = fmtSize(f), k = f.mb * 0.96 * 8 * 1048576 / 1000 / outDur() - (f.acodec === 'none' ? 0 : f.akbps || 0), need = w * h * fps * 0.035 * ({ hevc: 0.62, av1: 0.5, vp9: 0.65, mpeg4: 1.8 }[f.vcodec] || 1) / 1000;
  return k < need ? `<div class="foot c-warn" style="margin-top:6px">${T('الحجم صغير على هالطول والوضوح، والصورة بتطلع مربعات. قلل الوضوح أو الفريمات، أو كبّر الحجم.', 'This is small for the length and resolution, so the picture will look blocky. Lower the resolution or the frames, or allow a bigger file.')}</div>` : '';
}
// the save window has two pages: how to save, and the titles and hashtags
function saveHead() {
  const own = S9.edit, b = (k, t) => `<button class="mtab${(S9.pub ? 'pub' : 'save') === k ? ' on' : ''}" data-mtab="${k}" aria-pressed="${(S9.pub ? 'pub' : 'save') === k}">${t}</button>`;
  $('mTitle').innerHTML = own ? T('إعداد حفظ خاص', 'Your own way of saving') : `<span class="mtabs">${b('save', T('احفظ الفيديو', 'Save the video'))}${b('pub', T('عناوين وهاشتاقات', 'Titles and hashtags'))}</span>`;
  $('mTitle').querySelectorAll('[data-mtab]').forEach((x) => { x.onclick = () => { const pub = x.dataset.mtab === 'pub'; if (pub === !!S9.pub) return; S9.pub = pub; if (pub && S10.note == null) S10.note = true; fmtDraw(); $('mBody').scrollTop = 0; $('mTitle').querySelector('.on').focus(); }; });
}
function fmtDraw() { const m = $('mBody'); if (S9.pub && !S9.edit) { m.innerHTML = pubHtml(true); saveHead(); $('mOk').style.display = ''; pubBind(true); return; } m.innerHTML = S9.edit ? fmtEditor() : presetCards(); if (!S9.edit) roomShow(); if (S9.edit) framePreview(); $('mOk').style.display = S9.edit ? 'none' : ''; saveHead(); }
function fmtBind() {
  const m = $('mBody'), F = fmts();
  m.oninput = (e) => { const el = e.target; if (S9.edit && el.id === 'feName') S9.edit.name = el.value; else if (S9.edit && el.type === 'range' && el.dataset.fe) { S9.edit.f[el.dataset.fe] = +el.value; const b = el.closest('.fld').querySelector('label b'); if (b) b.textContent = el.value + '%'; if (el.dataset.fe === 'pos') framePreview(); } };
  m.onchange = (e) => {
    const el = e.target;
    if (el.id === 'expMulti') { S.exp.multi = el.checked; if (S.exp.multi && !S.exp.picks.length) S.exp.picks = [S.exp.preset]; fmtDraw(); $('expMulti').focus(); }
    else if (el.id === 'feLock') S9.edit.lock = el.checked;
    else if (el.dataset.fe) {
      const k = el.dataset.fe, E = S9.edit, top = m.scrollTop; if (el.type === 'number' || el.type === 'range') { const v = clamp(+el.value || +el.min, +el.min, +el.max); if (k === 'w' || k === 'h') typeSize(E, k, Math.round(v / 2) * 2); else if (k === 'mbps') E.f.kbps = Math.round(v * 1000); else E.f[k] = v; } else E.f[k] = el.value;
      fmtDraw(); m.scrollTop = top; const same = m.querySelector(`[data-fe="${k}"]`); if (same && document.activeElement === document.body) same.focus({ preventScroll: true });
    }
  };
  m.onclick = (e) => {
    const q = (s) => e.target.closest(s); let b;
    if (S9.edit) {
      const E = S9.edit;
      if ((b = q('[data-fs] button'))) { const k = b.closest('[data-fs]').dataset.fs, v = b.dataset.v; const top = m.scrollTop;
        if (k === 'shape') shapePick(E, v); else if (k === 'side') { if (shapeOf(E) === 'orig') E.f.height = +v; else if (shapeOf(E) !== 'own') { const z = SHAPES.find((x) => x[0] === shapeOf(E)); toShape(E.f, z[3], z[4], +v); } else { const [w, h] = fmtSize(E.f), q = +v / Math.min(w, h); E.f.w = Math.round(w * q / 2) * 2; E.f.h = Math.round(h * q / 2) * 2; } }
        else if (k === 'ext' || k === 'rate' || k === 'fit' || k === 'speed') { E.f[k] = v; if (v === 'kbps' && !E.f.kbps) E.f.kbps = 12000; if (v === 'size' && !E.f.mb) E.f.mb = 25; } else if (k === 'quality') { E.f.quality = +v; delete E.f.pct; } else E.f[k] = +v;
        fmtDraw(); m.scrollTop = top; }
      else if (q('#feSwap')) { const [w, h] = fmtSize(E.f); E.f.w = h; E.f.h = w; E.f.height = 0; E.own = false; fmtDraw(); }
      else if (q('#feBack')) { S9.edit = null; fmtDraw(); }
      else if (q('#feDup')) { S9.edit = { name: E.name + ' 2', f: { ...E.f } }; fmtDraw(); $('feName').focus(); }
      else if (q('#feDel')) { F.own = F.own.filter((x) => x.id !== E.id); F.fav = F.fav.filter((x) => x !== E.id); S.exp.picks = S.exp.picks.filter((x) => x !== E.id); if (S.exp.preset === E.id) S.exp.preset = 'yt1080'; fmtKeep(); S9.edit = null; fmtDraw(); }
      else if (q('#feSave')) { const name = E.name.trim() || `${FMT_EXT[E.f.ext][0]} ${F.own.length + 1}`, x = F.own.find((z) => z.id === E.id); if (x) { x.name = name; x.f = fmtFix(E.f); } else { const id = uid('own'); F.own.unshift({ id, name, f: fmtFix(E.f) }); if (S.exp.multi) S.exp.picks.push(id); else S.exp.preset = id; } fmtKeep(); S9.edit = null; if (!['all', 'own'].includes(S9.fmtCat)) S9.fmtCat = 'own'; fmtDraw(); }
      return;
    }
    if ((b = q('[data-fav]'))) { const id = b.dataset.fav; F.fav = F.fav.includes(id) ? F.fav.filter((x) => x !== id) : [...F.fav, id]; fmtKeep(); fmtDraw(); }
    else if ((b = q('[data-fedit]'))) { const x = fmtOf(b.dataset.fedit); S9.edit = x.ready ? { name: fmtName(x) + T(' (حقي)', ' (mine)'), f: { ...x.f } } : { id: x.id, name: x.name, f: { ...x.f } }; fmtDraw(); }
    else if (q('#fNew')) { S9.edit = { name: '', f: { ...FMT_READY.find((x) => x.id === 'best').f, vcodec: 'h264', akbps: 192, quality: 4 } }; fmtDraw(); $('feName').focus(); }
    else if ((b = q('[data-fcat9]'))) { S9.fmtCat = b.dataset.fcat9; fmtDraw(); }
    else if ((b = q('[data-preset]')) && !b.disabled) { const id = b.dataset.preset; if (S.exp.multi) S.exp.picks = S.exp.picks.includes(id) ? S.exp.picks.filter((x) => x !== id) : [...S.exp.picks, id]; else S.exp.preset = id; const y = m.scrollTop; fmtDraw(); m.scrollTop = y; const z = [...m.querySelectorAll('[data-preset]')].find((k) => k.dataset.preset === id); if (z) z.focus({ preventScroll: true }); }
    else if ((b = q('[data-loud]'))) { S.exp.loud = b.dataset.loud; fmtDraw(); const z = m.querySelector(`[data-loud="${S.exp.loud}"]`); if (z) z.focus(); }
  };
}
// how Go is told which way: a ready preset by its name, one of these as its settings
function expWay(id) { const x = fmtOf(id); return x ? 'fmt:' + JSON.stringify({ ...fmtFix({ ...x.f }), name: fmtName(x) }) : id; }

/* ------------------------------------------------------------ the left panel follows the tool picked in the list
   With nothing selected on the timeline it shows what belongs to the open tool, and it stays there
   wherever the playhead is. For tools about one thing (a text, a sound, a piece) that thing is "soft"
   selected: its settings show at once, and it becomes the real selection when they are touched. */
const isSticker = (o) => ['emoji', 'sticker', 'image'].includes(o.kind);
const TOOL_OWN = { green: (s, i) => s.kind === 'seg' || (s.kind === 'ov' && i.kind === 'video'), hide: (s, i) => s.kind === 'ov' && isCover(i), text: (s, i) => s.kind === 'ov' && i.kind === 'text', stickers: (s, i) => s.kind === 'ov' && isSticker(i), audio: (s) => s.kind === 'au', beat: (s) => s.kind === 'au', trans: (s) => s.kind === 'trans', captions: (s) => s.kind === 'cap', color: (s, i) => s.kind === 'seg' || (s.kind === 'ov' && i.kind === 'video') };
function toolDrop() { // another tool was picked: what is selected stays only if it belongs to it
  $('insp').scrollTop = 0;
  const own = TOOL_OWN[navOn()], it = S.sel && S.sel.kind !== 'trans' ? selItem() : null;
  if (S.sel && !(own && (S.sel.kind === 'trans' || it) && own(S.sel, it || {}))) select(null); else renderInspector();
}
// the one at the playhead, else the one that was open, else the nearest
function nearOne(list, a, b, keep) {
  const at = list.filter((x) => S.t >= a(x) && S.t < b(x)); if (at.length) return at.find((x) => x.id === keep) || at[at.length - 1];
  return list.find((x) => x.id === keep) || list.slice().sort((x, y) => Math.min(Math.abs(a(x) - S.t), Math.abs(b(x) - S.t)) - Math.min(Math.abs(a(y) - S.t), Math.abs(b(y) - S.t)))[0];
}
const softIs = (k) => (S9.soft && S9.soft.kind === k ? S9.soft.id : '');
function cutNear() { // the piece whose start (its transition) is nearest the playhead
  if (S.sel && S.sel.kind === 'trans') return S.P.segments.find((x) => x.id === S.sel.id);
  const st = starts(), L = S.P.segments.slice(1).map((g, i) => ({ g, d: Math.abs(st[i + 1] - S.t) })).sort((a, b) => a.d - b.d); return L.length ? L[0].g : null;
}
function softFor(on) {
  const ov = (f) => { const o = nearOne(S.P.overlays.filter(f), (x) => x.start, (x) => x.end, softIs('ov')); return o ? { kind: 'ov', id: o.id } : null; };
  if (on === 'text') return ov((o) => o.kind === 'text'); if (on === 'stickers') return ov(isSticker); if (on === 'hide') return ov(isCover);
  if (on === 'audio') { const a = nearOne(S.P.audio, (x) => x.start, (x) => x.start + x.len, softIs('au')); return a ? { kind: 'au', id: a.id } : null; }
  if (on === 'beat') { const a = S.P.audio.find((x) => x.id === S9.beatId) || S.P.audio.find((x) => x.kind === 'music'); return a ? { kind: 'au', id: a.id } : null; }
  if (on === 'color' || on === 'green') { const L = locate(S.t), g = !L.gap && S.P.segments[L.i]; return g ? { kind: 'seg', id: g.id } : null; }
  return null;
}
const p9Head = (t, sub) => `<h3>${t}</h3><div class="sub">${sub}</div>`;
const p9Add = (act, t) => `<button class="btn small" style="margin-bottom:10px" data-p9="${act}"><svg><use href="#i-plus"/></svg>${t}</button>`;
// the others of the same kind, to go from one to the next
function p9List(on, cur) {
  const row = (kind, x, name, from) => `<button class="p9row${cur && cur.id === x.id ? ' on' : ''}" data-p9pick="${kind},${x.id}"><span dir="auto">${esc(name)}</span><i dir="ltr" translate="no">${fmt(from, false)}</i></button>`;
  let L = [];
  if (on === 'text') L = S.P.overlays.filter((o) => o.kind === 'text').sort((a, b) => a.start - b.start).map((o) => row('ov', o, (o.text || '').split('\n')[0] || T('نص', 'Text'), o.start));
  else if (on === 'stickers') L = S.P.overlays.filter(isSticker).sort((a, b) => a.start - b.start).map((o) => row('ov', o, o.kind === 'emoji' ? o.src : o.kind === 'image' ? baseName(o.src) : (() => { const s = stickerById(o.src) || {}; return T(s.ar, s.en) || T('ملصق', 'Sticker'); })(), o.start));
  else if (on === 'audio') L = S.P.audio.slice().sort((a, b) => a.start - b.start).map((a) => row('au', a, a.name, a.start));
  return L.length ? `<details class="more9 p9list"${S9.more.list ? ' open' : ''}><summary>${T('كل اللي بالفيديو', 'All of them in the video')} (${L.length})</summary>${L.join('')}</details>` : '';
}
const p9Num = (k, v) => `<input type="text" class="cap-t" data-p9z="${k}" value="${fmt(v)}" aria-label="${k.endsWith('from') ? T('وقت البداية', 'Start time') : T('وقت النهاية', 'End time')}">`;
function inspTool(box) {
  const on = navOn(), soft = S9.soft = softFor(on);
  if (on === 'captions') { box.innerHTML = inspCaptions(); bindCaptions(box); return; }
  if (soft) {
    S.sel = soft; // only while its settings are drawn
    try { const it = selItem(); if (soft.kind === 'ov' && isCover(it)) { box.innerHTML = inspCover(it); bindCover(box, it); } else if (soft.kind === 'ov') { box.innerHTML = inspOv(it); bindOv(box, it); } else if (soft.kind === 'au') { box.innerHTML = inspAu(it); bindAu(box, it); } else { box.innerHTML = inspSeg(it); bindSeg(box, it); } foldInsp(box); } finally { S.sel = null; }
    const top = document.createElement('div'); top.innerHTML = (on === 'text' ? p9Add('text', T('أضف نص عند المؤشر', 'Add text at the playhead')) : '') + p9List(on, soft); box.prepend(top);
  } else if (on === 'text') box.innerHTML = p9Head(T('نصوص', 'Text'), T('ما فيه نص بالفيديو للحين. أضف واحد وتطلع إعداداته هني.', 'No text in the video yet. Add one and its settings show here.')) + p9Add('text', T('أضف نص عند المؤشر', 'Add text at the playhead'));
  else if (on === 'stickers') box.innerHTML = p9Head(T('ملصقات', 'Stickers'), T('اضغط على ملصق من القائمة، وتطلع إعداداته هني: الحجم والميلان والحركة والوقت.', 'Click a sticker in the list and its settings show here: size, rotation, movement and time.')) + p9Add('image', T('أضف صورة من جهازك', 'Add a picture from your PC'));
  else if (on === 'audio' || on === 'beat') box.innerHTML = p9Head(T('أصوات', 'Sounds'), T('أضف موسيقى أو مؤثر، وتطلع إعداداته هني: مستوى الصوت والتدريج والوقت.', 'Add music or an effect and its settings show here: volume, fades and time.'));
  else if (on === 'color' || on === 'green') box.innerHTML = p9Head(T('ألوان', 'Colours'), T('المؤشر على فراغ. حطه على فيديو.', 'The playhead is on a gap. Put it on a video.'));
  else if (on === 'trans') p9Trans(box);
  else if (on === 'silence') p9Silence(box);
  else if (on === 'zoom') p9Zoom(box);
  else if (on === 'vertical') p9Vert(box);
  else if (on === 'shorts') { box.innerHTML = p9Head(T('اللحظات اللي لقيناها', 'The moments we found'), T('اختار اللي تبيه، وعدّل بدايته ونهايته وعنوانه، واحفظه.', 'Pick the ones you want, change their start, end and title, and save them.')) + '<div id="shSide"></div>'; shortsSide(); }
  else if (on === 'intro' || on === 'outro') p9Brand(box, on);
  else { box.innerHTML = inspProject(); bindProject(box); }
}
function p9Trans(box) {
  const st = starts(), cur = cutNear(), L = S.P.segments.slice(1);
  if (!L.length) { box.innerHTML = p9Head(T('انتقالات', 'Transitions'), T('الانتقالات تنحط بين قطعتين. قص الفيديو أول («قص هني» تحت).', 'Transitions go between two pieces. Split the video first (“Split here” below).')); return; }
  const c = cur.trans, name = (g) => { const t = g.trans && TRANS.find((x) => x[0] === g.trans.type); return t ? T(t[1], t[2]) : T('بدون انتقال', 'No transition'); };
  box.innerHTML = p9Head(T('الانتقالات', 'Transitions'), T('اختار القص، بعدين اضغط الانتقال من القائمة.', 'Pick the cut, then click a transition in the list.')) +
    L.map((g, i) => `<button class="p9row${g === cur ? ' on' : ''}" data-p9pick="trans,${g.id}"><span>${T('بين', 'Between')} <b translate="no">${i + 1}</b> ${T('و', 'and')} <b translate="no">${i + 2}</b> · ${name(g)}</span><i dir="ltr" translate="no">${fmt(st[i + 1], false)}</i></button>`).join('') +
    (c ? `<div class="hr"></div>${fld(T('المدة', 'Length'), c.dur.toFixed(2) + 's', `<input type="range" id="p9Dur" data-unit="s" min="0.2" max="2" step="0.05" value="${c.dur}">`)}<div class="row wrap"><button class="btn small" data-p9="transall">${T('نفس الانتقال لكل القطع', 'Same transition everywhere')}</button><button class="btn small ghost" data-p9="transno">${T('شيل الانتقال', 'Remove the transition')}</button></div>` : '');
  if (c) $('p9Dur').onchange = (e) => commit(() => { cur.trans.dur = +e.target.value; });
}
function p9Silence(box) {
  const L = S.cuts || [];
  box.innerHTML = p9Head(T('الفراغات', 'Dead time'), L.length ? T('هذي الأماكن اللي بتنحذف. اضغط على الوقت تشوفها، والعلامة × تخليها بالفيديو.', 'These places will be removed. Click a time to see it; × keeps it in the video.') : T('اضغط «حلّل المقطع»، وتطلع الفراغات هني وحدة وحدة.', 'Press “Analyse the clip” and the gaps show here one by one.')) +
    L.map((c, i) => `<div class="list-item"><button class="ibtn" data-p9go="${c.from}" title="${T('روح له', 'Go there')}"><svg><use href="#i-play"/></svg></button><span class="nm" dir="ltr" translate="no">${fmt(c.from)} → ${fmt(c.to)}</span><span class="dim" translate="no">${(c.to - c.from).toFixed(1)}s</span><button class="ibtn" data-p9keep="${i}" title="${T('خله بالفيديو', 'Keep it')}"><svg><use href="#i-x"/></svg></button></div>`).join('') +
    (L.length ? `<button class="btn small primary" data-p9="cut">${T('احذفها', 'Remove them')}</button>` : `<div class="foot">${T('الطول الحين', 'Length now')}: <b translate="no">${fmt(outDur(), false)}</b></div>`);
}
function p9Zoom(box) {
  const Z = S.P.zoom.regions;
  box.innerHTML = p9Head(T('أماكن التكبير', 'Zoom places'), T('كل مكان له بداية ونهاية من وقت المقطع الأصلي، تكتبها بنفسك.', 'Each place has a start and an end in the original clip’s time; type them yourself.')) + p9Add('zoom', T('كبّر هني', 'Zoom here')) +
    (Z.length ? Z.map((r, i) => `<div class="list-item"><button class="ibtn" data-p9go="${r.from}" title="${T('روح له', 'Go there')}"><svg><use href="#i-play"/></svg></button><span class="cap-times" dir="ltr" translate="no">${p9Num(i + ',from', r.from)} → ${p9Num(i + ',to', r.to)}</span><span class="spacer"></span><button class="ibtn" data-p9zdel="${i}" title="${T('احذف', 'Delete')}"><svg><use href="#i-x"/></svg></button></div>`).join('') : `<div class="foot">${T('ما فيه تكبير للحين.', 'No zoom yet.')}</div>`);
  box.querySelectorAll('[data-p9z]').forEach((q) => {
    q.onkeydown = (e) => { if (e.key === 'Enter') q.blur(); e.stopPropagation(); };
    q.onchange = () => { const [i, k] = q.dataset.p9z.split(','), r = Z[+i], t = parseTime(q.value); if (!r || !isFinite(t)) { if (r) q.value = fmt(r[k]); return; } commit(() => { r[k] = k === 'from' ? clamp(t, 0, r.to - 0.3) : clamp(t, r.from + 0.3, S.clip.duration); }); refreshZoom(); };
  });
}
function p9Vert(box) {
  const V = S.P.vertical, W = S.clip.w, H = S.clip.h;
  const part = (k, t) => { const r = V[k]; return `<div class="hr"></div><div class="lbl">${t}</div>` + (r ? [['x', T('يمين ويسار', 'Left and right'), Math.max(0, W - r.w)], ['y', T('فوق وتحت', 'Up and down'), Math.max(0, H - r.h)], ['w', T('العرض', 'Width'), W - r.x], ['h', T('الارتفاع', 'Height'), H - r.y]].map(([p, n, max]) => fld(n, r[p], `<input type="range" data-p9v="${k},${p}" min="${p === 'w' || p === 'h' ? 40 : 0}" max="${Math.max(p === 'w' || p === 'h' ? 40 : 0, max)}" step="1" value="${r[p]}">`)).join('') : '') + `<button class="btn small" data-p9="rect${k}">${r ? T('حرّكها بالماوس على الفيديو', 'Move it with the mouse on the video') : T('حددها على الفيديو', 'Mark it on the video')}</button>`; };
  box.innerHTML = p9Head(T('نسخة طولية', 'Vertical version'), T('مكان الكاميرا ووسط اللعب بالمقطع الأصلي.', 'Where the camera and the middle of the game are in the original clip.')) + part('cam', T('الكاميرا', 'Camera')) + part('game', T('وسط اللعب', 'Game'));
  box.querySelectorAll('[data-p9v]').forEach((q) => { q.onchange = () => { const [k, p] = q.dataset.p9v.split(','); commit(() => { V[k][p] = Math.round(+q.value); }); if (S.rectMode) editRects(S.rectMode); }; });
}
// the found moments sit in the left panel, their options stay on the right
function shortsSide() {
  const to = $('shSide'), body = $('railBody'); if (!to) return;
  const list = body.querySelector('.sh-list'), save = body.querySelector('#shSave');
  if (list) { const y = $('insp').scrollTop; to.replaceChildren(list, save); $('insp').scrollTop = y; } else to.innerHTML = `<div class="foot">${T('اضغط «دوّر اللحظات» وتطلع هني.', 'Press “Find the moments” and they show here.')}</div>`;
}
function p9Brand(box, kind) {
  const b = brand(), made = S.P.segments.filter((g) => g.src && (bumpMade(g.src) || {}).kind === kind), inp = (k, t, ph) => fld(t, null, `<input type="text" data-p9b="${k}" dir="auto" maxlength="60" value="${esc(b[k] || '')}" placeholder="${esc(ph)}">`);
  box.innerHTML = p9Head(kind === 'intro' ? T('المقدمة', 'Intro') : T('الخاتمة', 'Outro'), T('اكتب معلومات قناتك مرة وحدة، وتطلع بكل القوالب.', 'Type your channel’s details once; they show in every template.')) +
    (made.length ? made.map((g) => `<button class="btn small" style="margin-bottom:10px" data-p9made="${esc(g.src)}"><svg><use href="#i-film"/></svg>${kind === 'intro' ? T('عدّل المقدمة اللي بالفيديو', 'Edit the intro in the video') : T('عدّل الخاتمة اللي بالفيديو', 'Edit the outro in the video')}</button>`).join('') : '') +
    (kind === 'outro' ? inp('msg', T('الكلام الكبير', 'Big words'), T('شكراً للمشاهدة', 'Thanks for watching')) : '') + inp('name', T('اسم القناة', 'Channel name'), T('اسم قناتك', 'Your channel')) + inp('tag', T('سطر صغير (اختياري)', 'Small line (optional)'), T('مثال: أقوى لحظات اللعب', 'e.g. Best gaming moments')) +
    fld(T('الألوان', 'Colours'), null, `<div class="row"><input type="color" data-p9b="c1" aria-label="${T('اللون الأول', 'First colour')}" value="${toHex(b.c1)}"><input type="color" data-p9b="c2" aria-label="${T('اللون الثاني', 'Second colour')}" value="${toHex(b.c2)}"></div>`) +
    (kind === 'outro' ? `<div class="lbl">${T('حساباتك', 'Your accounts')}</div>` + BUMP_PLACES.map(([k, n]) => fld(k === 'web' ? T('موقع', 'Website') : n, null, `<input type="text" data-p9h="${k}" dir="ltr" maxlength="60" value="${esc(b.handles[k] || '')}">`)).join('') : '') +
    `<div class="foot">${T('الخط والصوت والمدة تلقاها لما تفتح القالب.', 'The font, sound and length are inside the template’s window.')}</div>`;
  box.querySelectorAll('[data-p9b], [data-p9h]').forEach((q) => { q.oninput = () => { if (q.dataset.p9h) b.handles[q.dataset.p9h] = q.value; else b[q.dataset.p9b] = q.value; brandKeep(); }; q.onchange = () => { const y = $('railBody').scrollTop; renderRail(); $('railBody').scrollTop = y; }; });
}
function softInit() {
  const box = $('insp');
  // touching the shown settings makes it the real selection, so every button works on it
  const real = (e) => { if (S.sel || !S9.soft || e.target.closest('.p9list, [data-p9], [data-p9pick]') || !selItem(S9.soft)) return; S.sel = { ...S9.soft }; renderTimeline(); renderOverlaysAt(S.t); };
  box.addEventListener('pointerdown', real, true); box.addEventListener('focusin', real, true); box.addEventListener('click', real, true);
  box.addEventListener('toggle', (e) => { if (e.target.classList.contains('p9list')) S9.more.list = e.target.open; }, true);
  box.addEventListener('click', (e) => {
    const b = e.target.closest('[data-p9], [data-p9pick], [data-p9go], [data-p9keep], [data-p9zdel], [data-p9made]'); if (!b) return; const d = b.dataset, g = d.p9 && d.p9.startsWith('trans') ? cutNear() : null;
    if (d.p9pick) { const [k, id] = d.p9pick.split(','), it = k === 'trans' ? null : selItem({ kind: k, id }); if (S.playing) pause(); if (it) { if (S.t < it.start || S.t >= (it.end || it.start + it.len)) seek(it.start + 0.01); select(k, id); } else { const i = S.P.segments.findIndex((x) => x.id === id); if (i > 0) { seek(Math.max(0, starts()[i])); select('trans', id); } } }
    else if (d.p9go) seekSrc(+d.p9go);
    else if (d.p9keep) { S.cuts.splice(+d.p9keep, 1); if (!S.cuts.length) S.cuts = null; S.silence.msg = S.cuts ? T(`باقي ${S.cuts.length} مكان بينحذف.`, `${S.cuts.length} places will be removed.`) : ''; renderAll(); }
    else if (d.p9zdel) delZoom(+d.p9zdel);
    else if (d.p9made) bumpOpen(null, null, bumpMade(d.p9made));
    else if (d.p9 === 'text') addText(); else if (d.p9 === 'image') importImage(); else if (d.p9 === 'zoom') addZoomHere(); else if (d.p9 === 'cut') applyCuts();
    else if (d.p9 === 'transall') commit(() => S.P.segments.forEach((x, i) => { if (i > 0) x.trans = { ...g.trans }; })); else if (d.p9 === 'transno') commit(() => { delete g.trans; });
    else if (d.p9 === 'rectcam') editRects('cam'); else if (d.p9 === 'rectgame') editRects('game');
  });
}
