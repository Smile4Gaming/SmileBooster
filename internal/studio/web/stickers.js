'use strict';
/* Smile Booster studio: the built-in stickers. Every one is an original drawing
   made here as SVG (no outside artwork), in the program's red and black style,
   plus Windows' own colour emoji (drawn by the system font, nothing downloaded).
   SVG pictures can only use fonts installed in Windows, so the words use
   Arial Black / Impact / Segoe UI. */
(function () {
  const RED = '#e01426', HOT = '#ff2b3f', INK = '#0a0306', WHITE = '#ffffff', GOLD = '#ffc83d';
  const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  const ar = (s) => /[؀-ۿ]/.test(s);
  const svg = (w, h, body) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}">${body}</svg>`;
  const font = (s) => (ar(s) ? "'Segoe UI', Tahoma, Arial, sans-serif" : "'Arial Black', Impact, 'Segoe UI Black', sans-serif");
  // a rough text width so the badge fits the word
  const textW = (s, size) => [...s].reduce((n, c) => n + (c === ' ' ? 0.35 : /[A-Z0-9]/.test(c) ? 0.74 : ar(c) ? 0.55 : 0.62), 0) * size;

  const list = [];
  const add = (cat, name, w, h, body) => list.push({ id: 'st' + list.length, cat, name, w, h, svg: svg(w, h, body) });

  // ---- words: three looks each
  const words = ['GG', 'WOW', 'LOL', 'EZ', 'CLUTCH', 'ACE', 'HEADSHOT', 'NOOB', 'OMG', 'RIP', "LET'S GO", 'POG', 'HYPE', 'WIN',
    'LAG', 'BRUH', 'NICE', 'GOAT', 'MVP', '1v1', '1v5', 'LOOT', 'NO WAY', 'OOPS', 'SHEESH', 'W', 'L', 'CRINGE', 'GOOD GAME', 'TOO EASY',
    'يا سلام', 'هههههه', 'لا لا لا', 'وناسة', 'خطير', 'يا ويلي', 'أسطورة', 'فزعة', 'ما توقعتها', 'صدمة', 'حماس', 'كفو', 'أوووف', 'يا حظي', 'طاح', 'شنو صار؟', 'برو', 'لعبتها صح'];
  for (const wd of words) {
    const size = ar(wd) ? 62 : 58;
    const tw = Math.max(textW(wd, size), size * 1.2);
    const W = Math.round(tw + 70), H = 110;
    const t = (fill, extra = '') => `<text x="${W / 2}" y="${H / 2 + size * 0.34}" text-anchor="middle" font-family="${font(wd)}" font-weight="900" font-size="${size}" fill="${fill}" ${extra}>${esc(wd)}</text>`;
    // red badge, slightly tilted, white word
    add('words', wd, W, H, `<g transform="rotate(-4 ${W / 2} ${H / 2})"><rect x="8" y="10" width="${W - 16}" height="${H - 20}" rx="16" fill="${INK}"/><rect x="4" y="6" width="${W - 16}" height="${H - 20}" rx="16" fill="${RED}" stroke="${WHITE}" stroke-width="4"/>${t(WHITE).replace(`y="${H / 2 + size * 0.34}"`, `y="${H / 2 + size * 0.34 - 4}"`).replace(`x="${W / 2}"`, `x="${W / 2 - 4}"`)}</g>`);
    // white word with a thick black outline and red shadow
    add('words', wd, W, H, `${t(HOT, `stroke="${INK}" stroke-width="16" stroke-linejoin="round" transform="translate(5 5)"`)}${t(WHITE, `stroke="${INK}" stroke-width="12" stroke-linejoin="round" paint-order="stroke"`)}`);
    // black tag with a red edge
    add('words', wd, W, H, `<rect x="6" y="12" width="${W - 12}" height="${H - 24}" rx="${(H - 24) / 2}" fill="${INK}" stroke="${HOT}" stroke-width="5"/>${t(WHITE)}`);
  }

  // ---- arrows
  const arrowPath = 'M10 50 H120 V20 L190 70 L120 120 V90 H10 Z';
  const dirs = [0, 45, 90, 135, 180, 225, 270, 315];
  for (const d of dirs) {
    add('arrows', `→ ${d}°`, 200, 200, `<g transform="rotate(${d} 100 100) translate(0 30)"><path d="${arrowPath}" fill="${RED}" stroke="${WHITE}" stroke-width="8" stroke-linejoin="round"/></g>`);
    add('arrows', `→ ${d}°`, 200, 200, `<g transform="rotate(${d} 100 100) translate(0 30)"><path d="${arrowPath}" fill="${WHITE}" stroke="${INK}" stroke-width="10" stroke-linejoin="round"/></g>`);
  }
  add('arrows', 'curve', 220, 180, `<path d="M20 150 C40 40 150 30 180 90" fill="none" stroke="${INK}" stroke-width="22" stroke-linecap="round"/><path d="M20 150 C40 40 150 30 180 90" fill="none" stroke="${RED}" stroke-width="12" stroke-linecap="round"/><path d="M150 70 L190 100 L200 50 Z" fill="${RED}" stroke="${INK}" stroke-width="6" stroke-linejoin="round"/>`);
  add('arrows', 'hand-drawn', 240, 120, `<path d="M15 70 Q80 40 150 62 T200 58" fill="none" stroke="${WHITE}" stroke-width="10" stroke-linecap="round"/><path d="M178 36 L214 60 L176 84" fill="none" stroke="${WHITE}" stroke-width="10" stroke-linecap="round" stroke-linejoin="round"/>`);

  // ---- shapes and marks
  const shapes = [
    ['circle', 220, 160, (c) => `<ellipse cx="110" cy="80" rx="98" ry="66" fill="none" stroke="${c}" stroke-width="12" transform="rotate(-6 110 80)"/><path d="M30 60 Q20 20 80 16" fill="none" stroke="${c}" stroke-width="10" stroke-linecap="round"/>`],
    ['underline', 260, 60, (c) => `<path d="M10 38 Q80 18 140 34 T250 26" fill="none" stroke="${c}" stroke-width="14" stroke-linecap="round"/>`],
    ['X', 160, 160, (c) => `<path d="M30 30 L130 130 M130 30 L30 130" stroke="${INK}" stroke-width="34" stroke-linecap="round"/><path d="M30 30 L130 130 M130 30 L30 130" stroke="${c}" stroke-width="22" stroke-linecap="round"/>`],
    ['check', 170, 150, (c) => `<path d="M20 80 L65 125 L150 25" fill="none" stroke="${INK}" stroke-width="34" stroke-linecap="round" stroke-linejoin="round"/><path d="M20 80 L65 125 L150 25" fill="none" stroke="${c}" stroke-width="22" stroke-linecap="round" stroke-linejoin="round"/>`],
    ['!', 90, 200, (c) => `<rect x="24" y="10" width="42" height="120" rx="20" fill="${c}" stroke="${INK}" stroke-width="7"/><circle cx="45" cy="168" r="24" fill="${c}" stroke="${INK}" stroke-width="7"/>`],
    ['?', 150, 210, (c) => `<path d="M30 60 Q30 15 75 15 Q125 15 125 60 Q125 95 80 110 V135" fill="none" stroke="${INK}" stroke-width="40" stroke-linecap="round"/><path d="M30 60 Q30 15 75 15 Q125 15 125 60 Q125 95 80 110 V135" fill="none" stroke="${c}" stroke-width="26" stroke-linecap="round"/><circle cx="80" cy="182" r="22" fill="${c}" stroke="${INK}" stroke-width="7"/>`],
    ['star', 200, 190, (c) => `<path d="M100 10 L124 72 L190 74 L138 114 L156 178 L100 140 L44 178 L62 114 L10 74 L76 72 Z" fill="${c}" stroke="${INK}" stroke-width="9" stroke-linejoin="round"/>`],
    ['heart', 200, 180, (c) => `<path d="M100 168 C20 110 6 70 22 40 C40 8 86 10 100 46 C114 10 160 8 178 40 C194 70 180 110 100 168 Z" fill="${c}" stroke="${INK}" stroke-width="9"/>`],
    ['bolt', 150, 220, (c) => `<path d="M90 8 L20 125 H70 L50 212 L132 88 H84 Z" fill="${c}" stroke="${INK}" stroke-width="9" stroke-linejoin="round"/>`],
    ['crosshair', 200, 200, (c) => `<circle cx="100" cy="100" r="70" fill="none" stroke="${INK}" stroke-width="16"/><circle cx="100" cy="100" r="70" fill="none" stroke="${c}" stroke-width="8"/><path d="M100 8 V70 M100 130 V192 M8 100 H70 M130 100 H192" stroke="${INK}" stroke-width="16" stroke-linecap="round"/><path d="M100 8 V70 M100 130 V192 M8 100 H70 M130 100 H192" stroke="${c}" stroke-width="8" stroke-linecap="round"/><circle cx="100" cy="100" r="7" fill="${c}"/>`],
    ['crown', 220, 160, (c) => `<path d="M20 140 L10 40 L65 85 L110 15 L155 85 L210 40 L200 140 Z" fill="${c}" stroke="${INK}" stroke-width="9" stroke-linejoin="round"/><circle cx="110" cy="105" r="13" fill="${INK}"/>`],
    ['fire', 170, 220, (c) => `<path d="M85 210 C30 210 15 160 30 120 C40 92 62 80 60 40 C95 60 108 92 104 120 C118 108 122 90 118 70 C150 100 158 140 150 165 C140 195 115 210 85 210 Z" fill="${c}" stroke="${INK}" stroke-width="9" stroke-linejoin="round"/><path d="M85 200 C60 200 52 175 62 155 C70 140 82 135 84 118 C100 135 104 150 100 165 C110 160 114 150 114 140 C126 160 124 180 112 192 C104 198 96 200 85 200 Z" fill="${GOLD}"/>`],
    ['skull', 190, 200, (c) => `<path d="M95 10 C40 10 15 50 18 90 C20 118 34 132 46 140 V178 H144 V140 C156 132 170 118 172 90 C175 50 150 10 95 10 Z" fill="${c}" stroke="${INK}" stroke-width="9"/><circle cx="64" cy="92" r="20" fill="${INK}"/><circle cx="126" cy="92" r="20" fill="${INK}"/><path d="M95 112 L84 132 H106 Z" fill="${INK}"/><path d="M70 178 V156 M95 178 V156 M120 178 V156" stroke="${INK}" stroke-width="7"/>`],
  ];
  for (const [name, w, h, draw] of shapes) {
    add('shapes', name, w, h, draw(RED));
    add('shapes', name, w, h, draw(name === 'fire' || name === 'star' || name === 'crown' ? GOLD : WHITE));
  }

  // ---- speech bubbles (the word can be changed after placing as text)
  const bubble = (name, text, path, tx, ty, W, H) => add('bubbles', name, W, H,
    `<path d="${path}" fill="${WHITE}" stroke="${INK}" stroke-width="8" stroke-linejoin="round"/><text x="${tx}" y="${ty}" text-anchor="middle" font-family="${font(text)}" font-weight="900" font-size="44" fill="${INK}">${esc(text)}</text>`);
  bubble('speech', 'WHAT?!', 'M30 20 H330 Q350 20 350 40 V140 Q350 160 330 160 H120 L70 205 L80 160 H30 Q10 160 10 140 V40 Q10 20 30 20 Z', 180, 105, 360, 215);
  bubble('speech ar', 'شنو؟!', 'M30 20 H330 Q350 20 350 40 V140 Q350 160 330 160 H280 L290 205 L240 160 H30 Q10 160 10 140 V40 Q10 20 30 20 Z', 180, 108, 360, 215);
  bubble('thought', 'HMM...', 'M60 30 Q90 5 130 22 Q170 0 210 22 Q260 8 285 45 Q330 60 312 100 Q330 140 280 150 Q250 178 200 160 Q160 182 120 160 Q70 175 52 140 Q8 128 25 90 Q5 55 60 30 Z M70 185 a12 12 0 1 0 0.1 0 M40 210 a8 8 0 1 0 0.1 0', 170, 105, 340, 225);
  bubble('shout', 'NO!!', 'M20 100 L60 80 L40 40 L100 55 L120 10 L160 50 L210 15 L225 60 L290 45 L270 95 L330 110 L275 135 L300 185 L230 165 L200 210 L165 170 L110 205 L100 160 L40 175 L60 130 Z', 175, 128, 340, 220);
  bubble('shout ar', 'لاااا', 'M20 100 L60 80 L40 40 L100 55 L120 10 L160 50 L210 15 L225 60 L290 45 L270 95 L330 110 L275 135 L300 185 L230 165 L200 210 L165 170 L110 205 L100 160 L40 175 L60 130 Z', 175, 128, 340, 220);

  // ---- comic bursts
  for (const word of ['BOOM', 'POW', 'BAM', 'ZAP', 'K.O.', 'بوووم']) {
    let pts = '';
    for (let i = 0; i < 24; i++) {
      const r = i % 2 ? 78 : 125, a = (Math.PI * 2 * i) / 24;
      pts += `${(170 + Math.cos(a) * r * 1.25).toFixed(1)},${(135 + Math.sin(a) * r).toFixed(1)} `;
    }
    add('bursts', word, 340, 270, `<polygon points="${pts}" fill="${GOLD}" stroke="${INK}" stroke-width="9" stroke-linejoin="round"/><polygon points="${pts}" fill="${RED}" transform="translate(170 135) scale(0.72) translate(-170 -135)"/><text x="170" y="${ar(word) ? 152 : 158}" text-anchor="middle" font-family="${font(word)}" font-weight="900" font-size="${ar(word) ? 58 : 66}" fill="${WHITE}" stroke="${INK}" stroke-width="10" paint-order="stroke" stroke-linejoin="round">${esc(word)}</text>`);
  }

  // ---- channel buttons (follow, subscribe, like, live)
  const pill = (name, text, icon) => {
    const size = 46, tw = textW(text, size), W = Math.round(tw + 150), H = 104;
    add('social', name, W, H, `<rect x="6" y="6" width="${W - 12}" height="${H - 12}" rx="${(H - 12) / 2}" fill="${RED}" stroke="${WHITE}" stroke-width="5"/><g transform="translate(30 ${H / 2 - 22})">${icon}</g><text x="${(W + 64) / 2}" y="${H / 2 + 16}" text-anchor="middle" font-family="${font(text)}" font-weight="900" font-size="${size}" fill="${WHITE}">${esc(text)}</text>`);
  };
  const iPlay = `<circle cx="22" cy="22" r="22" fill="${WHITE}"/><path d="M16 11 L34 22 L16 33 Z" fill="${RED}"/>`;
  const iHeart = `<path d="M22 42 C4 28 0 18 4 11 C9 3 19 4 22 12 C25 4 35 3 40 11 C44 18 40 28 22 42 Z" fill="${WHITE}"/>`;
  const iBell = `<path d="M22 4 C12 4 8 12 8 20 V30 L3 36 H41 L36 30 V20 C36 12 32 4 22 4 Z" fill="${WHITE}"/><circle cx="22" cy="40" r="5" fill="${WHITE}"/>`;
  const iThumb = `<path d="M4 20 H12 V42 H4 Z M15 42 V20 L24 4 C30 4 31 10 29 16 H40 C44 16 45 21 43 24 L38 39 C37 41 35 42 33 42 Z" fill="${WHITE}"/>`;
  const iLive = `<circle cx="22" cy="22" r="10" fill="${WHITE}"/><path d="M8 8 A20 20 0 0 0 8 36 M36 8 A20 20 0 0 1 36 36" fill="none" stroke="${WHITE}" stroke-width="5" stroke-linecap="round"/>`;
  pill('subscribe', 'SUBSCRIBE', iPlay); pill('اشترك', 'اشترك', iPlay);
  pill('follow', 'FOLLOW', iHeart); pill('تابعني', 'تابعني', iHeart);
  pill('like', 'LIKE', iThumb); pill('لايك', 'لايك', iThumb);
  pill('bell', 'فعّل الجرس', iBell); pill('live', 'LIVE', iLive);

  // ---- frames and corner marks
  add('shapes', 'frame', 320, 180, `<rect x="8" y="8" width="304" height="164" rx="14" fill="none" stroke="${RED}" stroke-width="10" stroke-dasharray="40 16"/>`);
  add('shapes', 'corners', 320, 180, `<path d="M10 60 V10 H60 M260 10 H310 V60 M310 120 V170 H260 M60 170 H10 V120" fill="none" stroke="${WHITE}" stroke-width="12" stroke-linecap="round"/>`);
  add('shapes', 'red flash', 260, 260, `<g fill="${RED}">${[...Array(12)].map((_, i) => `<path d="M130 130 L${130 + Math.cos(i * Math.PI / 6) * 125} ${130 + Math.sin(i * Math.PI / 6) * 125} L${130 + Math.cos(i * Math.PI / 6 + 0.12) * 125} ${130 + Math.sin(i * Math.PI / 6 + 0.12) * 125} Z"/>`).join('')}</g><circle cx="130" cy="130" r="26" fill="${WHITE}"/>`);

  // ---- Windows colour emoji (drawn by Windows' own font)
  const emoji = ('😂 🤣 😭 😱 😡 🤯 😎 🥶 🥵 😈 💀 👻 🤡 🤔 🙄 😏 😬 🫡 🫠 😴 🤫 🥳 😍 🥺 😤 🤬 ' +
    '🔥 💯 ⚡ 💥 ✨ ⭐ 🌟 💫 💢 💣 🎯 🏆 🥇 👑 💎 💰 🎮 🕹️ 🎧 🖥️ ⌨️ 🖱️ 📸 🎬 📢 🔔 ⏰ ⌛ ' +
    '❤️ 🖤 💔 ❤️‍🔥 💪 👊 👏 🙏 👀 👍 👎 👌 ✌️ 🤝 🫶 🙌 ☝️ 👉 👈 👆 👇 ✅ ❌ ⛔ ⚠️ ❓ ❗ ‼️ ⁉️ ' +
    '🚀 🚨 🎉 🎊 🍿 🧠 🐐 🦁 🐍 🐺 🦅 🐒 🙈 🦈 🐉 🍕 ☕ 🥤 🌙 ☀️ 🌧️ ❄️ 🌊 🎵 🎶 🔊 🔇 🆗 🆒 🆕 🔝 💤 ' +
    '🇰🇼 🏳️ 🎁 🧨 🪦 ⚰️ 🔫 🗡️ 🛡️ 🏹 🪖 🎒 🧰 💊 🩹 🚑 🚓 🚗 🏎️ ✈️ 🚁').split(/\s+/).filter(Boolean);
  const stickers = list.concat(emoji.map((e, i) => ({ id: 'em' + i, cat: 'emoji', name: e, emoji: e })));
  window.STICKERS = stickers;
})();
