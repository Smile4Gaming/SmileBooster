'use strict';
/* Intros and outros for the channel: each one is drawn from the owner's name,
   logo, colours and accounts, one frame at a time, for any size. A drawing only
   depends on the time, so the preview and the saved video are the same. */
(function () {
  const TAU = Math.PI * 2;
  const cl = (v, a = 0, b = 1) => Math.max(a, Math.min(b, v));
  const ramp = (t, a, b) => cl((t - a) / (b - a));
  const mix = (a, b, p) => a + (b - a) * p;
  const eo = (p) => 1 - Math.pow(1 - p, 3), ei = (p) => p * p * p, ex = (p) => (p >= 1 ? 1 : 1 - Math.pow(2, -10 * p));
  const io = (p) => (p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2);
  const back = (p) => { const c = 1.9; return 1 + (c + 1) * Math.pow(p - 1, 3) + c * Math.pow(p - 1, 2); };
  // the same "random" numbers every time
  const rnd = (i, s = 1) => { const v = Math.sin(i * 127.1 + s * 311.7) * 43758.5453; return v - Math.floor(v); };
  const AR = (s) => /[\u0600-\u06ff]/.test(s || '');
  const rgb = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
  const rgba = (h, a) => { const [r, g, b] = rgb(h); return `rgba(${r},${g},${b},${a})`; };
  const blend = (h, k, p) => { const a = rgb(h), b = rgb(k); return '#' + a.map((v, i) => Math.round(mix(v, b[i], p)).toString(16).padStart(2, '0')).join(''); };
  const lum = (h) => { const [r, g, b] = rgb(h); return (r * 0.299 + g * 0.587 + b * 0.114) / 255; };
  const ink = (h) => (lum(h) > 0.6 ? '#0a0a0a' : '#ffffff'); // what is readable on that colour
  const cv = (w, h) => { const c = document.createElement('canvas'); c.width = Math.max(1, Math.ceil(w)); c.height = Math.max(1, Math.ceil(h)); return c; };

  // what one frame is drawn with. c: {name, tag, msg, logo, round, c1, c2, font, handles}
  class Pen {
    constructor(x, W, H, c, D, cache) { Object.assign(this, { x, W, H, c, D, cache, V: H > W, u: Math.min(W, H) / 1080, cx: W / 2, cy: H / 2 }); }
    at(t) { this.t = t; return this; }
    keep(key, make) { const k = key + '|' + this.W + 'x' + this.H; if (!this.cache[k]) this.cache[k] = make(); return this.cache[k]; }
    save(fn) { this.x.save(); try { fn(this.x); } finally { this.x.restore(); } }
    fill(col) { this.x.fillStyle = col; this.x.fillRect(0, 0, this.W, this.H); }
    fnt(size, font) { return `900 ${size}px "${font || this.c.font}", Lalezar, Cairo, "Segoe UI", sans-serif`; }
    // a line of text made once: fits maxW. o: size, maxW, color, color2, stroke, sw, glow, font, skew
    word(s, o) {
      s = String(s || '').trim(); if (!s) return null;
      return this.keep('w' + JSON.stringify([s, o, this.c.font]), () => {
        const m = cv(8, 8).getContext('2d'); let size = o.size * this.u; m.font = this.fnt(size, o.font); m.textBaseline = 'middle';
        let q = m.measureText(s); const max = (o.maxW || 0.86) * this.W;
        if (q.width > max) { size *= max / q.width; m.font = this.fnt(size, o.font); q = m.measureText(s); }
        const sw = (o.sw || 0) * size, pad = Math.ceil(sw + (o.glow ? size * 0.55 : size * 0.12) + size * 0.1);
        const up = Math.max(size * 0.62, q.actualBoundingBoxAscent), dn = Math.max(size * 0.62, q.actualBoundingBoxDescent), half = Math.max(up, dn);
        const c = cv(q.width + pad * 2, half * 2 + pad * 2), x = c.getContext('2d');
        x.font = m.font; x.textBaseline = 'middle'; x.textAlign = 'center'; x.lineJoin = 'round'; x.direction = AR(s) ? 'rtl' : 'ltr';
        const px = c.width / 2, py = c.height / 2 + (AR(s) ? 0 : size * 0.04);
        if (o.glow) { x.save(); x.shadowColor = o.glow; x.fillStyle = o.glow; for (const b of [0.5, 0.22]) { x.shadowBlur = size * b; x.fillText(s, px, py); } x.restore(); }
        if (sw) { x.strokeStyle = o.stroke || '#000'; x.lineWidth = sw * 2; x.strokeText(s, px, py); }
        if (o.color2) { const g = x.createLinearGradient(0, py - half * 0.7, 0, py + half * 0.7); g.addColorStop(0, o.color); g.addColorStop(1, o.color2); x.fillStyle = g; } else x.fillStyle = o.color || '#fff';
        x.fillText(s, px, py);
        c.tw = q.width; c.size = size; c.ar = AR(s); c.pad = pad; return c;
      });
    }
    // put a picture with its middle at (px, py). o: a, s, sx, r, show (0..1, uncovered in reading direction)
    put(c, px, py, o = {}) {
      if (!c) return; const a = o.a == null ? 1 : o.a; if (a <= 0) return;
      this.save((x) => {
        x.globalAlpha *= cl(a); if (o.mode) x.globalCompositeOperation = o.mode;
        x.translate(px, py); if (o.r) x.rotate(o.r); if (o.k) x.transform(1, 0, o.k, 1, 0, 0);
        const s = o.s == null ? 1 : o.s; x.scale(s * (o.sx || 1), s * (o.sy || 1));
        if (o.show != null && o.show < 1) { x.beginPath(); const w = c.width * o.show; x.rect(c.ar ? c.width / 2 - w : -c.width / 2, -c.height / 2, w, c.height); x.clip(); }
        x.drawImage(c, -c.width / 2, -c.height / 2);
      });
    }
    // the channel's logo (its first letter when there is none), r = half its size
    logo(r) {
      return this.keep('logo' + Math.round(r) + (this.c.logo ? this.c.logo.src.slice(-60) : '-' + (this.c.name || '')) + this.c.round + this.c.c1 + this.c.c2 + this.c.font, () => {
        const c = cv(r * 2, r * 2), x = c.getContext('2d'), im = this.c.logo;
        x.imageSmoothingQuality = 'high';
        if (im && im.naturalWidth) {
          const w = im.naturalWidth, h = im.naturalHeight;
          if (this.c.round) { x.beginPath(); x.arc(r, r, r - 1, 0, TAU); x.clip(); const k = Math.max(2 * r / w, 2 * r / h); x.drawImage(im, r - w * k / 2, r - h * k / 2, w * k, h * k); }
          else { const k = Math.min(2 * r / w, 2 * r / h); x.drawImage(im, r - w * k / 2, r - h * k / 2, w * k, h * k); }
          return c;
        }
        const g = x.createLinearGradient(0, 0, 2 * r, 2 * r); g.addColorStop(0, this.c.c1); g.addColorStop(1, this.c.c2);
        x.beginPath(); for (let i = 0; i < 6; i++) { const a = -Math.PI / 2 + i * TAU / 6; x.lineTo(r + Math.cos(a) * r * 0.94, r + Math.sin(a) * r * 0.94); } x.closePath();
        x.lineJoin = 'round'; x.lineWidth = r * 0.1; x.strokeStyle = g; x.fillStyle = blend(this.c.c1, '#000000', 0.78); x.fill(); x.stroke();
        const ch = [...(this.c.name || 'S').trim()][0] || 'S';
        x.font = this.fnt(r * 1.05); x.textAlign = 'center'; x.textBaseline = 'middle'; x.fillStyle = '#fff';
        const q = x.measureText(ch); x.fillText(ch, r, r + (q.actualBoundingBoxAscent - q.actualBoundingBoxDescent) / 2);
        return c;
      });
    }
    glowDot(px, py, r, col, a = 1) {
      const s = this.keep('dot' + col, () => { const c = cv(256, 256), x = c.getContext('2d'), g = x.createRadialGradient(128, 128, 0, 128, 128, 128); g.addColorStop(0, rgba(col, 1)); g.addColorStop(0.35, rgba(col, 0.42)); g.addColorStop(1, rgba(col, 0)); x.fillStyle = g; x.fillRect(0, 0, 256, 256); return c; });
      this.save((x) => { x.globalAlpha *= cl(a); x.globalCompositeOperation = 'lighter'; x.drawImage(s, px - r, py - r, r * 2, r * 2); });
    }
    ring(px, py, r, w, col, a = 1, from = 0, to = TAU) { if (r <= 0 || a <= 0) return; this.save((x) => { x.globalAlpha *= cl(a); x.strokeStyle = col; x.lineWidth = w; x.beginPath(); x.arc(px, py, r, from, to); x.stroke(); }); }
    poly(pts, col, a = 1) { this.save((x) => { x.globalAlpha *= cl(a); x.fillStyle = col; x.beginPath(); pts.forEach(([a1, b1]) => x.lineTo(a1, b1)); x.closePath(); x.fill(); }); }
    box(px, py, w, h, r, col, a = 1, stroke, lw) { this.save((x) => { x.globalAlpha *= cl(a); x.beginPath(); x.roundRect(px, py, w, h, Math.min(r, h / 2, w / 2)); if (col) { x.fillStyle = col; x.fill(); } if (stroke) { x.strokeStyle = stroke; x.lineWidth = lw; x.stroke(); } }); }
    // the whole last moment goes to black
    leave(d = 0.35) { const p = ramp(this.t, this.D - d, this.D - 0.04); if (p > 0) this.save((x) => { x.globalAlpha = p; this.fill('#000'); }); }
    vignette(a = 0.7) { this.x.drawImage(this.keep('vig' + a, () => { const c = cv(this.W, this.H), x = c.getContext('2d'), g = x.createRadialGradient(this.cx, this.cy, Math.min(this.W, this.H) * 0.3, this.cx, this.cy, Math.hypot(this.cx, this.cy)); g.addColorStop(0, 'rgba(0,0,0,0)'); g.addColorStop(1, `rgba(0,0,0,${a})`); x.fillStyle = g; x.fillRect(0, 0, c.width, c.height); return c; }), 0, 0); }
    scene(col, col2) { this.x.drawImage(this.keep('sc' + col + col2, () => { const c = cv(this.W, this.H), x = c.getContext('2d'), g = x.createRadialGradient(this.cx, this.cy * 0.9, 0, this.cx, this.cy, Math.hypot(this.cx, this.cy)); g.addColorStop(0, col); g.addColorStop(1, col2); x.fillStyle = g; x.fillRect(0, 0, c.width, c.height); return c; }), 0, 0); }
    get dark() { return blend(this.c.c1, '#000000', 0.86); }
    get deep() { return blend(this.c.c1, '#000000', 0.955); }
  }

  /* ---- shared pieces ---- */
  // where the logo, the name and the line under it sit
  function spots(g, o = {}) {
    const has = !!String(g.c.tag || '').trim(), r = (o.r || 190) * g.u * (g.V ? 1.15 : 1), nm = (o.name || 150) * g.u, tg = has ? 62 * g.u : 0, gap = 46 * g.u;
    const h = r * 2 + gap + nm + (has ? tg + 26 * g.u : 0), top = g.cy - h / 2;
    return { r, ly: top + r, ny: top + r * 2 + gap + nm / 2, ty: top + r * 2 + gap + nm + 26 * g.u + tg / 2 };
  }
  const name = (g, o = {}) => g.word(g.c.name, { size: 150, color: '#ffffff', ...o });
  const tag = (g, o = {}) => g.word(g.c.tag, { size: 54, color: blend(g.c.c2, '#ffffff', 0.35), maxW: 0.8, ...o });
  // logo + name + line as one picture (for the moves that work on all of it)
  function lockup(g, o = {}) {
    return g.keep('lock' + JSON.stringify([o, g.c.name, g.c.tag, g.c.c1, g.c.c2, g.c.font, g.c.logo ? g.c.logo.src.slice(-60) : '', g.c.round]), () => {
      const c = cv(g.W, g.H), p = new Pen(c.getContext('2d'), g.W, g.H, g.c, g.D, g.cache).at(0), s = spots(p, o);
      p.put(p.logo(s.r), p.cx, s.ly); p.put(name(p, o.nameStyle), p.cx, s.ny); p.put(tag(p, o.tagStyle), p.cx, s.ty); return c;
    });
  }
  function embers(g, n, t, a = 1) {
    for (let i = 0; i < n; i++) {
      const sp = 0.12 + rnd(i, 3) * 0.3, y = 1.08 - ((rnd(i, 1) + t * sp) % 1.2), x = rnd(i, 2) + 0.03 * Math.sin(t * (1 + rnd(i, 4) * 2) + i);
      const r = (4 + rnd(i, 5) * 13) * g.u, f = 0.45 + 0.55 * Math.abs(Math.sin(t * (3 + rnd(i, 6) * 5) + i));
      g.glowDot(x * g.W, y * g.H, r * 2.2, i % 3 ? g.c.c1 : g.c.c2, a * f * cl(y * 1.6));
    }
  }
  function grid80(g, t) { // the sun and the floor of lines
    const hz = g.H * 0.6, sun = Math.min(g.W, g.H) * 0.3;
    g.x.drawImage(g.keep('sky80' + g.c.c1 + g.c.c2, () => {
      const c = cv(g.W, g.H), x = c.getContext('2d'), s = x.createLinearGradient(0, 0, 0, hz); s.addColorStop(0, blend(g.c.c2, '#05010f', 0.93)); s.addColorStop(1, blend(g.c.c1, '#12021f', 0.6)); x.fillStyle = s; x.fillRect(0, 0, g.W, hz);
      for (let i = 0; i < 130; i++) { x.fillStyle = `rgba(255,255,255,${0.2 + rnd(i, 9) * 0.7})`; const q = (1 + rnd(i, 8) * 2.4) * g.u; x.fillRect(rnd(i, 1) * g.W, rnd(i, 2) * hz * 0.8, q, q); }
      const y = hz - sun * 0.72, gr = x.createLinearGradient(0, y - sun, 0, y + sun); gr.addColorStop(0, blend(g.c.c2, '#fff3a0', 0.45)); gr.addColorStop(0.75, g.c.c1);
      const d = cv(sun * 2, sun * 2), q = d.getContext('2d'); q.fillStyle = gr; q.translate(-g.cx + sun, -y + sun); q.beginPath(); q.arc(g.cx, y, sun, 0, TAU); q.fill(); q.globalCompositeOperation = 'destination-out';
      for (let i = 0; i < 7; i++) q.fillRect(0, y + sun * (0.02 + i * 0.145), g.W, sun * (0.018 + i * 0.012));
      x.save(); x.beginPath(); x.rect(0, 0, g.W, hz); x.clip(); x.drawImage(d, g.cx - sun, y - sun); x.restore();
      const f = x.createLinearGradient(0, hz, 0, g.H); f.addColorStop(0, blend(g.c.c1, '#0a0118', 0.7)); f.addColorStop(1, '#05010c'); x.fillStyle = f; x.fillRect(0, hz, g.W, g.H - hz); return c;
    }), 0, 0);
    g.save((x) => {
      x.strokeStyle = g.c.c2; x.lineWidth = 3 * g.u; x.globalAlpha = 0.85; x.beginPath();
      for (let i = -16; i <= 16; i++) { x.moveTo(g.cx + i * g.W * 0.035, hz); x.lineTo(g.cx + i * g.W * 0.32, g.H); }
      for (let i = 0; i < 14; i++) { const z = (i + (t * 1.6) % 1) / 14, y = hz + (g.H - hz) * z * z; x.moveTo(0, y); x.lineTo(g.W, y); }
      x.stroke();
    });
    g.glowDot(g.cx, hz, g.W * 0.5, g.c.c1, 0.35);
  }
  function rays(g, t, n, col, a, inner = 0.2) { // comic speed lines, drawn new 12 times a second
    const k = Math.floor(t * 12), R = Math.hypot(g.W, g.H) * 0.6;
    g.save((x) => {
      x.fillStyle = col; x.globalAlpha *= a; x.beginPath();
      for (let i = 0; i < n; i++) { const an = (i + rnd(i, k) * 0.9) / n * TAU, w = (0.004 + rnd(i, k + 7) * 0.014), r0 = R * (inner + rnd(i, k + 3) * 0.28); x.moveTo(g.cx + Math.cos(an) * r0, g.cy + Math.sin(an) * r0); x.lineTo(g.cx + Math.cos(an - w) * R * 1.2, g.cy + Math.sin(an - w) * R * 1.2); x.lineTo(g.cx + Math.cos(an + w) * R * 1.2, g.cy + Math.sin(an + w) * R * 1.2); }
      x.fill();
    });
  }
  const dots = (g, col) => g.keep('half' + col, () => { const c = cv(g.W, g.H), x = c.getContext('2d'), s = 26 * g.u; x.fillStyle = col; for (let j = 0; j * s < g.H + s; j++) for (let i = 0; i * s < g.W + s; i++) { const d = Math.abs(j * s - g.cy) / g.cy; x.beginPath(); x.arc((i + (j % 2) / 2) * s, j * s, s * 0.46 * d, 0, TAU); x.fill(); } return c; });
  function bricks(g) {
    g.x.drawImage(g.keep('brick' + g.c.c1, () => { const c = cv(g.W, g.H), x = c.getContext('2d'); x.fillStyle = '#07060a'; x.fillRect(0, 0, g.W, g.H); const h = 54 * g.u, w = 150 * g.u; for (let j = 0; j * h < g.H; j++) for (let i = -1; i * w < g.W; i++) { x.fillStyle = blend(g.c.c1, '#0e0c12', 0.93 + rnd(i, j) * 0.06); x.fillRect(i * w + (j % 2) * w / 2 + 2, j * h + 2, w - 4 * g.u, h - 4 * g.u); } return c; }), 0, 0);
  }
  // a neon tube that flickers on at time a
  const flick = (t, a) => (t < a ? 0 : t > a + 0.7 ? 0.93 + 0.07 * Math.sin(t * 47) : [1, 0.1, 0.8, 0.05, 0.15, 1, 0.4, 1][Math.min(7, Math.floor((t - a) / 0.0875))]);
  function glitch(g, pic, t, amt) { // the picture torn in slices with its colours apart
    if (amt <= 0.01) { g.x.drawImage(pic, 0, 0); return; }
    const k = Math.floor(t * 18), tint = (col, n) => g.keep('tint' + n + col + pic.id, () => { const c = cv(g.W, g.H), x = c.getContext('2d'); x.drawImage(pic, 0, 0); x.globalCompositeOperation = 'source-in'; x.fillStyle = col; x.fillRect(0, 0, g.W, g.H); return c; });
    const d = amt * 34 * g.u;
    g.save((x) => { x.globalCompositeOperation = 'lighter'; x.drawImage(tint(g.c.c1, 1), -d * (0.4 + rnd(k, 1)), 0); x.drawImage(tint(g.c.c2, 2), d * (0.4 + rnd(k, 2)), 0); });
    const n = 14; let y = 0;
    for (let i = 0; i < n && y < g.H; i++) { const h = Math.ceil(g.H / n * (0.4 + rnd(i, k) * 1.4)), off = rnd(i, k + 5) < 0.5 * amt + 0.1 ? (rnd(i, k + 9) - 0.5) * 260 * g.u * amt : 0; g.x.drawImage(pic, 0, y, g.W, Math.min(h, g.H - y), off, y, g.W, Math.min(h, g.H - y)); y += h; }
  }
  let picN = 0; const mark = (c) => { if (!c.id) c.id = 'p' + (++picN); return c; };

  /* ---- the accounts (their names as text, with plain icons) ---- */
  const PLACES = [['youtube', 'YouTube', 'play'], ['twitch', 'Twitch', 'cast'], ['tiktok', 'TikTok', 'note'], ['instagram', 'Instagram', 'photo'], ['x', 'X', 'chat'], ['kick', 'Kick', 'cast'], ['discord', 'Discord', 'people'], ['snapchat', 'Snapchat', 'photo'], ['web', 'Web', 'link']];
  function icon(x, k, s, col) { // drawn in a square of side s around (0, 0)
    x.save(); x.scale(s / 24, s / 24); x.translate(-12, -12); x.fillStyle = x.strokeStyle = col; x.lineWidth = 2.2; x.lineCap = x.lineJoin = 'round';
    const P = (d, f) => { const p = new Path2D(d); if (f) x.fill(p); else x.stroke(p); };
    if (k === 'play') P('M7 4.5v15l12.5-7.5z', 1);
    else if (k === 'cast') { P('M12 13.6a1.8 1.8 0 1 0 0-3.6 1.8 1.8 0 0 0 0 3.6z', 1); P('M7.8 16a6 6 0 0 1 0-8.4M16.2 7.6a6 6 0 0 1 0 8.4M4.8 19a10.2 10.2 0 0 1 0-14.4M19.2 4.6a10.2 10.2 0 0 1 0 14.4'); }
    else if (k === 'note') { P('M10 17V5l9-1.6v11.2'); P('M10 17.2a2.8 2.8 0 1 1-5.6 0 2.8 2.8 0 0 1 5.6 0zM19 15a2.8 2.8 0 1 1-5.6 0A2.8 2.8 0 0 1 19 15z', 1); }
    else if (k === 'photo') { P('M3.5 8h4l1.6-2.6h5.8L16.500 8h4v11h-17z'); P('M12 16.4a3.300 3.300 0 1 0 0-6.600 3.300 3.300 0 0 0 0 6.600z'); }
    else if (k === 'chat') { P('M4 5h16v11h-9l-4.500 3.800V16H4z'); P('M8 9.300h8M8 12.300h5'); }
    else if (k === 'people') { P('M9 11a3.200 3.200 0 1 0 0-6.400A3.200 3.200 0 0 0 9 11zM3 19.500c.4-3.600 2.800-5.500 6-5.500s5.600 1.900 6 5.500zM16 11.200a2.600 2.600 0 1 0 0-5.200 2.600 2.600 0 0 0 0 5.200zM16.600 13.700c2.500.2 4.100 1.900 4.500 5.100h-3.200', 1); }
    else P('M10 14a4 4 0 0 0 5.700 0l3-3A4 4 0 0 0 13 5.300l-1.200 1.200M14 10a4 4 0 0 0-5.700 0l-3 3A4 4 0 0 0 11 18.700l1.200-1.200');
    x.restore();
  }
  const accounts = (g) => (g.c.handles || []).filter((h) => h.v && h.v.trim()).map((h) => { const p = PLACES.find((q) => q[0] === h.k) || PLACES[8]; return { t: h.v.trim(), n: p[1], i: p[2], img: h.img ? h.img.key : '' }; }).slice(0, 6);
  // one account card, made once. o: w, h, bg, line, fg
  function card(g, a, o) {
    return g.keep('card' + JSON.stringify([a, o, g.c.c1, g.c.c2, g.c.font]), () => {
      const w = o.w, h = o.h, c = cv(w + 8, h + 8), p = new Pen(c.getContext('2d'), g.W, g.H, g.c, g.D, g.cache), x = p.x; x.translate(4, 4);
      p.box(0, 0, w, h, o.rad == null ? h * 0.24 : o.rad, o.bg || 'rgba(255,255,255,0.08)', 1, o.line || rgba(g.c.c1, 0.75), 3 * g.u);
      const s = h * 0.68, pad = h * 0.16, own = a.img && (g.c.handles.find((q) => q.img && q.img.key === a.img) || {}).img;
      if (own) { // the owner's own logo for this place; a dark one gets a light plate so it can be seen
        if (own.dark) p.box(pad, pad, s, s, s * 0.26, '#ffffff');
        const m = s * (own.dark ? 0.76 : 1), k = Math.min(m / own.pic.width, m / own.pic.height), w1 = own.pic.width * k, h1 = own.pic.height * k;
        x.imageSmoothingQuality = 'high'; x.drawImage(own.pic, pad + (s - w1) / 2, (h - h1) / 2, w1, h1);
      } else {
        p.box(pad, pad, s, s, s * 0.26, o.chip || g.c.c1);
        x.save(); x.translate(pad + s / 2, h / 2); icon(x, a.i, s * 0.62, o.chipInk || ink(o.chip || g.c.c1)); x.restore();
      }
      const left = pad * 2 + s, room = w - left - pad; x.textAlign = 'left'; x.textBaseline = 'middle'; x.direction = 'ltr';
      let f = h * 0.36; const ff = '"Segoe UI", Cairo, sans-serif'; x.font = `800 ${f}px ${ff}`; const q = x.measureText(a.t).width; if (q > room) { f *= room / q; x.font = `800 ${f}px ${ff}`; }
      x.fillStyle = o.fg || '#fff'; x.fillText(a.t, left, h * 0.63);
      x.font = `600 ${h * 0.2}px ${ff}`; x.fillStyle = o.sub || blend(g.c.c2, '#ffffff', 0.45); x.fillText(a.n, left, h * 0.29); return c;
    });
  }
  // the cards in rows inside a box; each comes in after the one before it
  function cards(g, bx, by, bw, bh, t0, o = {}) {
    const L = accounts(g); if (!L.length) return;
    const cols = o.cols || (g.V ? 1 : L.length > 3 ? 2 : 1), rows = Math.ceil(L.length / cols), gap = 22 * g.u, h = Math.min((bh - gap * (rows - 1)) / rows, 124 * g.u), w = Math.min((bw - gap * (cols - 1)) / cols, 640 * g.u);
    const tw = w * cols + gap * (cols - 1), th = h * rows + gap * (rows - 1), x0 = bx + (bw - tw) / 2, y0 = by + (bh - th) / 2;
    L.forEach((a, i) => {
      const r = Math.floor(i / cols), k = i % cols, inRow = r === rows - 1 && L.length % cols ? L.length % cols : cols, shift = (cols - inRow) * (w + gap) / 2;
      const p = ramp(g.t, t0 + i * 0.13, t0 + i * 0.13 + 0.5), c = card(g, a, { w, h, ...o.look }), dir = o.dir == null ? (i % 2 ? 1 : -1) : o.dir;
      g.put(c, x0 + shift + k * (w + gap) + w / 2 + (1 - eo(p)) * dir * g.W * 0.25, y0 + r * (h + gap) + h / 2 + (o.up ? (1 - back(p)) * 90 * g.u : 0), { a: p * 1.6, s: o.up ? 1 : 1 });
    });
  }
  const msg = (g, o = {}) => g.word(g.c.msg, { size: 140, color: '#ffffff', maxW: 0.88, ...o });
  // logo and channel name side by side, for the top of an outro
  function head(g, y, t0, o = {}) {
    const r = (o.r || 74) * g.u, n = name(g, { size: o.size || 74, maxW: g.V ? 0.66 : 0.5, ...o.style }), w = r * 2 + 26 * g.u + (n ? n.tw : 0), p = ramp(g.t, t0, t0 + 0.5), rt = AR(g.c.name);
    const lx = rt ? g.cx + w / 2 - r : g.cx - w / 2 + r, nx = rt ? g.cx - w / 2 + (n ? n.tw : 0) / 2 : g.cx + w / 2 - (n ? n.tw : 0) / 2;
    g.put(g.logo(r), lx, y, { s: Math.max(0.01, back(p)), a: p * 3 }); g.put(n, nx, y, { show: eo(ramp(g.t, t0 + 0.2, t0 + 0.75)) });
  }

  /* ---- intros ---- */
  const I = [], O = [];
  const intro = (id, ar, en, cues, draw) => I.push({ id, kind: 'intro', ar, en, dur: 4, cues, draw });
  const outro = (id, ar, en, cues, draw) => O.push({ id, kind: 'outro', ar, en, dur: 10, cues, draw });

  intro('slam', 'ضربة', 'Slam', [['whoosh', 0, 0.7], ['impact', 0.36, 1], ['swish', 0.75, 0.6]], (g) => {
    const t = g.t, s = spots(g), hit = 0.4, p = ei(ramp(t, 0.05, hit)), sh = t > hit ? Math.exp(-(t - hit) * 7) * 26 * g.u : 0;
    g.scene(g.dark, '#000000');
    g.save((x) => {
      x.translate(Math.sin(t * 91) * sh, Math.cos(t * 77) * sh);
      g.glowDot(g.cx, s.ly, 620 * g.u, g.c.c1, t > hit ? 0.35 + 0.65 * Math.exp(-(t - hit) * 3) : 0);
      for (let i = 0; i < 3; i++) { const q = ramp(t, hit + i * 0.1, hit + 0.8 + i * 0.12); g.ring(g.cx, s.ly, s.r * (0.9 + eo(q) * (2.6 + i)), (1 - q) * 26 * g.u, i % 2 ? g.c.c2 : g.c.c1, q > 0 ? 1 - q : 0); }
      if (t > hit) for (let i = 0; i < 46; i++) { const q = ramp(t, hit, hit + 0.7 + rnd(i, 3) * 0.7), a = rnd(i, 1) * TAU, d = s.r * (0.8 + eo(q) * (1.2 + rnd(i, 2) * 4.5)), z = (6 + rnd(i, 4) * 20) * g.u * (1 - q); g.save((y) => { y.translate(g.cx + Math.cos(a) * d, s.ly + Math.sin(a) * d + q * q * 160 * g.u); y.rotate(a + t * 6); y.fillStyle = i % 3 ? g.c.c1 : g.c.c2; y.fillRect(-z / 2, -z / 4, z, z / 2); }); }
      const im = g.logo(s.r), z = mix(5, 1, p);
      if (p < 1) for (let i = 3; i > 0; i--) g.put(im, g.cx, s.ly, { s: z * (1 + i * 0.12), a: p * 0.2 });
      g.put(im, g.cx, s.ly, { s: t < hit ? z : 1 + 0.12 * Math.exp(-(t - hit) * 9) * Math.cos((t - hit) * 30) + (t - hit) * 0.012, a: p * 2 });
      const n = ramp(t, 0.7, 1.15); g.save((y) => { y.beginPath(); y.rect(0, s.ny - 100 * g.u, g.W, 200 * g.u); y.clip(); g.put(name(g), g.cx, s.ny + (1 - ex(n)) * 190 * g.u, {}); });
      const w = name(g) ? name(g).tw : 300, q = ex(ramp(t, 0.95, 1.5)); if (!g.c.tag) g.box(g.cx - w * q / 2, s.ny + 92 * g.u, w * q, 9 * g.u, 5, g.c.c1);
      g.put(tag(g), g.cx, s.ty, { a: ramp(t, 1.15, 1.5) });
    });
    if (t > hit && t < hit + 0.2) g.save((x) => { x.globalAlpha = 1 - (t - hit) / 0.2; g.fill('#ffffff'); });
    g.leave();
  });

  intro('glitch', 'قلتش', 'Glitch', [['glitch', 0.1, 0.9], ['glitch', 1.5, 0.5], ['impact', 0.75, 0.6]], (g) => {
    const t = g.t; g.fill('#050507');
    g.x.drawImage(g.keep('noise' + g.c.c1, () => { const c = cv(g.W, g.H), x = c.getContext('2d'); for (let i = 0; i < 260; i++) { x.fillStyle = i % 2 ? rgba(g.c.c1, 0.16) : rgba(g.c.c2, 0.12); x.fillRect(rnd(i, 1) * g.W, rnd(i, 2) * g.H, rnd(i, 3) * 190 * g.u, (2 + rnd(i, 4) * 7) * g.u); } return c; }), Math.floor(rnd(Math.floor(t * 14), 1) * 60 - 30) * g.u, 0);
    const pic = mark(lockup(g)), on = t > 0.16 && !(t > 0.3 && t < 0.38) && !(t > 0.52 && t < 0.57);
    const amt = Math.max(1 - ramp(t, 0.15, 0.95), t > 1.5 && t < 1.75 ? 0.6 : 0, t > g.D - 0.4 ? 1 : 0, (t * 0.8) % 1 > 0.94 ? 0.25 : 0);
    if (on) { g.glowDot(g.cx, g.cy, 800 * g.u, g.c.c1, 0.22); glitch(g, pic, t, amt); }
    g.x.drawImage(g.keep('lines', () => { const c = cv(g.W, g.H), x = c.getContext('2d'); x.fillStyle = 'rgba(0,0,0,0.28)'; for (let y = 0; y < g.H; y += 5 * g.u) x.fillRect(0, y, g.W, 2.2 * g.u); return c; }), 0, 0);
    const b = ((t * 0.55) % 1.3) * g.H; g.save((x) => { x.globalAlpha = 0.09; x.fillStyle = '#fff'; x.fillRect(0, b, g.W, 60 * g.u); });
    if (t > g.D - 0.09) g.fill('#000');
  });

  intro('neon', 'نيون', 'Neon', [['glitch', 0.2, 0.35], ['laser', 0.85, 0.3], ['riser', 0, 0.25]], (g) => {
    const t = g.t, s = spots(g, { r: 180 }), a = flick(t, 0.25), b = flick(t, 0.9), d = flick(t, 1.5); bricks(g);
    g.glowDot(g.cx, s.ly, 900 * g.u, g.c.c1, 0.5 * a); g.glowDot(g.cx, s.ny, 1000 * g.u, g.c.c2, 0.42 * b);
    const R = s.r * 1.12, ring = g.keep('nring' + g.c.c1 + R, () => { const c = cv(R * 3, R * 3), x = c.getContext('2d'); x.translate(R * 1.5, R * 1.5); x.strokeStyle = g.c.c1; x.shadowColor = g.c.c1; x.lineWidth = 15 * g.u; for (const q of [70, 30]) { x.shadowBlur = q * g.u; x.beginPath(); x.arc(0, 0, R, 0, TAU); x.stroke(); } x.shadowBlur = 0; x.strokeStyle = blend(g.c.c1, '#ffffff', 0.8); x.lineWidth = 6 * g.u; x.beginPath(); x.arc(0, 0, R, 0, TAU); x.stroke(); return c; });
    g.put(ring, g.cx, s.ly, { a: 0.12 + a }); g.put(g.logo(s.r * 0.9), g.cx, s.ly, { a: 0.1 + a * 0.95 });
    const st = { color: blend(g.c.c2, '#ffffff', 0.86), glow: g.c.c2 };
    g.put(name(g, { color: 'rgba(255,255,255,0.1)' }), g.cx, s.ny); g.put(name(g, st), g.cx, s.ny, { a: b }); g.put(tag(g, { color: blend(g.c.c1, '#ffffff', 0.75), glow: g.c.c1 }), g.cx, s.ty, { a: d });
    g.vignette(0.8); if (t > g.D - 0.42) g.save((x) => { x.globalAlpha = 1 - [1, 0.2, 0.7, 0.1, 0][Math.min(4, Math.floor((t - g.D + 0.42) / 0.075))]; g.fill('#000'); });
  });

  intro('aim', 'تصويب', 'Scope', [['swish', 0.05, 0.6], ['click', 0.62, 0.8], ['impact', 0.95, 0.85]], (g) => {
    const t = g.t, s = spots(g, { r: 165 }), shot = 0.95, w = 1 - eo(ramp(t, 0, 0.8)); g.scene(g.dark, '#020203');
    g.save((x) => { x.strokeStyle = rgba(g.c.c1, 0.13); x.lineWidth = 1.5 * g.u; x.beginPath(); const q = 90 * g.u; for (let i = g.cx % q; i < g.W; i += q) { x.moveTo(i, 0); x.lineTo(i, g.H); } for (let j = s.ly % q; j < g.H; j += q) { x.moveTo(0, j); x.lineTo(g.W, j); } x.stroke(); });
    const ax = g.cx + Math.sin(t * 9) * 330 * g.u * w, ay = s.ly + Math.cos(t * 7) * 210 * g.u * w, R = s.r * mix(1.16, 2.1, w), c = t > shot ? g.c.c1 : '#ffffff', kick = t > shot ? Math.exp(-(t - shot) * 9) : 0;
    g.save((x) => {
      x.translate(ax, ay); x.scale(1 + kick * 0.25, 1 + kick * 0.25); x.strokeStyle = c; x.lineWidth = 5 * g.u; x.beginPath(); x.arc(0, 0, R, 0, TAU); x.stroke();
      x.save(); x.rotate(t * 0.6); x.lineWidth = 12 * g.u; for (let i = 0; i < 4; i++) { x.beginPath(); x.arc(0, 0, R * 1.13, i * TAU / 4 + 0.35, i * TAU / 4 + 1.2); x.stroke(); } x.restore();
      x.lineWidth = 4 * g.u; x.beginPath(); for (let i = 0; i < 60; i++) { const a = i * TAU / 60, l = i % 5 ? 0.95 : 0.89; x.moveTo(Math.cos(a) * R, Math.sin(a) * R); x.lineTo(Math.cos(a) * R * l, Math.sin(a) * R * l); } x.stroke();
      x.lineWidth = 4 * g.u; x.beginPath(); const k = t > shot ? 1 : 0; for (const [a, b] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) { x.moveTo(a * R * mix(0.12, 1.02, k), b * R * mix(0.12, 1.02, k)); x.lineTo(a * R * (b > 0 && k ? 1.1 : 1.42), b * R * (b > 0 && k ? 1.1 : 1.42)); } x.stroke();
    });
    if (t < shot) { g.glowDot(ax, ay, 26 * g.u, g.c.c1, 1); }
    else {
      g.glowDot(g.cx, s.ly, 560 * g.u, g.c.c1, 0.25 + kick * 0.7); g.put(g.logo(s.r), g.cx, s.ly, { s: 1 + kick * 0.3 });
      const m = ramp(t, shot, shot + 0.5); if (m < 1) g.save((x) => { x.translate(g.cx, s.ly); x.rotate(Math.PI / 4); x.fillStyle = '#fff'; x.globalAlpha = 1 - m; for (let i = 0; i < 4; i++) { x.rotate(TAU / 4); x.fillRect(s.r * 0.5, -6 * g.u, s.r * 0.75, 12 * g.u); } });
    }
    g.put(name(g), g.cx, s.ny, { show: io(ramp(t, shot + 0.1, shot + 0.7)) }); g.put(tag(g), g.cx, s.ty, { show: io(ramp(t, shot + 0.4, shot + 0.95)) });
    const e = 1 - eo(ramp(t, 0, 0.7)), m = 60 * g.u + e * 220 * g.u, l = 120 * g.u; g.save((x) => { x.strokeStyle = g.c.c2; x.lineWidth = 7 * g.u; x.globalAlpha = 1 - e; x.beginPath(); for (const [a, b] of [[0, 0], [1, 0], [0, 1], [1, 1]]) { const px = a ? g.W - m : m, py = b ? g.H - m : m; x.moveTo(px + (a ? -l : l), py); x.lineTo(px, py); x.lineTo(px, py + (b ? -l : l)); } x.stroke(); });
    if (kick > 0.4) g.save((x) => { x.globalAlpha = (kick - 0.4) * 0.8; g.fill('#fff'); }); g.leave();
  });

  intro('stripes', 'شرايط', 'Stripes', [['swish', 0, 0.8], ['whoosh', 0.35, 0.7], ['pop', 0.8, 0.7]], (g) => {
    const t = g.t, s = spots(g), cols = [g.c.c2, '#ffffff', blend(g.c.c1, '#000000', 0.35), g.c.c1], sk = g.H * 0.35, bar = (p0, p1, col) => { const a = mix(-sk - 20, g.W + sk, p0), b = mix(-sk - 20, g.W + sk, p1); if (b > a) g.poly([[a + sk, 0], [b + sk, 0], [b, g.H], [a, g.H]].map(([x, y]) => [x - sk * 0.5, y]), col); };
    g.fill('#060608'); if (t > 0.45) { g.fill(g.c.c1); g.save((x) => { x.globalAlpha = 0.16; for (let i = -2; i < 12; i++) { const a = (i / 10 + (t * 0.03) % 0.1) * (g.W + sk * 2) - sk; g.poly([[a + sk, 0], [a + sk + g.W * 0.05, 0], [a + g.W * 0.05, g.H], [a, g.H]], '#000'); } }); }
    cols.forEach((c, i) => { const a = i * 0.09; bar(io(ramp(t, a + 0.34, a + 0.86)), io(ramp(t, a, a + 0.5)), c); });
    const col = ink(g.c.c1), p = ramp(t, 0.72, 1.15);
    g.save((x) => { x.translate(g.cx, s.ly); g.box(-s.r * 1.25 * back(p), -s.r * 1.25 * back(p), s.r * 2.5 * back(p), s.r * 2.5 * back(p), s.r * 0.4, p > 0 ? '#0b0b0e' : null, p * 3); });
    g.put(g.logo(s.r), g.cx, s.ly, { s: Math.max(0.01, back(ramp(t, 0.8, 1.3))), a: p * 3 });
    const n = name(g, { color: col }), q = 1 - ex(ramp(t, 0.9, 1.5)); g.put(n, g.cx + q * g.W, s.ny + 34 * g.u, {}); g.put(tag(g, { color: col }), g.cx - (1 - ex(ramp(t, 1.05, 1.65))) * g.W, s.ty + 34 * g.u, {});
    cols.forEach((c, i) => { const a = g.D - 0.62 + i * 0.07; bar(io(ramp(t, a + 0.5, a + 0.9)), io(ramp(t, a, a + 0.4)), i === 3 ? '#000' : c); });
  });

  intro('gather', 'تجميع', 'Gather', [['riser', 0, 0.55], ['levelup', 1.35, 0.5], ['boom', 1.4, 0.45]], (g) => {
    const t = g.t, pic = mark(lockup(g)), done = 1.5; g.scene(g.deep, '#000000');
    const P = g.keep('pts' + pic.id, () => { const w = Math.round(g.W / g.u / 6), h = Math.round(g.H / g.u / 6), c = cv(w, h), x = c.getContext('2d', { willReadFrequently: true }); x.drawImage(pic, 0, 0, w, h); const d = x.getImageData(0, 0, w, h).data, L = []; for (let j = 0; j < h; j++) for (let i = 0; i < w; i++) { const k = (j * w + i) * 4; if (d[k + 3] > 110) L.push([i / w, j / h, `rgb(${d[k]},${d[k + 1]},${d[k + 2]})`]); } const st = Math.max(1, L.length / 5200); return Array.from({ length: Math.floor(L.length / st) }, (_, i) => L[Math.floor(i * st)]); });
    const f = ramp(t, done - 0.12, done + 0.25), z = 6.4 * g.u;
    g.glowDot(g.cx, g.cy, 900 * g.u, g.c.c1, 0.12 + 0.3 * ramp(t, 0, done) + 0.5 * Math.exp(-Math.abs(t - done) * 6));
    if (f < 1) g.save((x) => { P.forEach(([a, b, col], i) => { const p = io(ramp(t, rnd(i, 1) * 0.55, done - 0.25 + rnd(i, 2) * 0.2)), an = rnd(i, 3) * TAU, R = (1 - p) * g.W * (0.25 + rnd(i, 4) * 0.55), tw = (1 - p) * 2.6, px = a * g.W + Math.cos(an + tw) * R, py = b * g.H + Math.sin(an + tw) * R * 0.8; x.globalAlpha = (0.25 + 0.75 * p) * (1 - f); x.fillStyle = p < 0.6 ? (i % 2 ? g.c.c1 : g.c.c2) : col; const q = z * mix(0.7, 1, p); x.fillRect(px - q / 2, py - q / 2, q, q); }); });
    g.save((x) => { x.globalAlpha = f; x.drawImage(pic, 0, 0); }); const q = ramp(t, done, done + 0.8); g.ring(g.cx, g.cy, eo(q) * g.W * 0.6, 18 * g.u * (1 - q), g.c.c2, q > 0 ? 1 - q : 0); sweep(g, pic, ramp(t, done + 0.4, done + 1.1)); g.leave();
  });
  // a light that passes over a picture
  function sweep(g, pic, p) {
    if (p <= 0 || p >= 1) return; const c = g.keep('sweep', () => cv(g.W, g.H)), x = c.getContext('2d'); x.globalCompositeOperation = 'source-over'; x.clearRect(0, 0, g.W, g.H); x.drawImage(pic, 0, 0); x.globalCompositeOperation = 'source-in';
    const a = mix(-0.2, 1.2, p) * g.W, w = 150 * g.u, l = x.createLinearGradient(a - w, 0, a + w, w * 0.6); l.addColorStop(0, 'rgba(255,255,255,0)'); l.addColorStop(0.5, 'rgba(255,255,255,0.85)'); l.addColorStop(1, 'rgba(255,255,255,0)'); x.fillStyle = l; x.fillRect(0, 0, g.W, g.H); g.x.drawImage(c, 0, 0);
  }

  intro('shards', 'تكسير', 'Shatter', [['whoosh', 0, 0.6], ['shutter', 0.75, 0.5], ['impact', 0.85, 0.9]], (g) => {
    const t = g.t, pic = mark(lockup(g)), hit = 0.95; g.scene(blend(g.c.c2, '#000000', 0.84), '#000000'); g.glowDot(g.cx, g.cy, 900 * g.u, g.c.c1, 0.2 + 0.7 * Math.exp(-Math.abs(t - hit) * 5));
    if (t >= hit) { g.x.drawImage(pic, 0, 0); const f = Math.exp(-(t - hit) * 6); if (f > 0.03) g.save((x) => { x.globalAlpha = f * 0.8; g.fill('#fff'); }); sweep(g, pic, ramp(t, hit + 0.5, hit + 1.2)); }
    else {
      const nx = g.V ? 6 : 10, ny = g.V ? 10 : 6, pt = (i, j) => [(i + (i > 0 && i < nx ? (rnd(i, j) - 0.5) * 0.7 : 0)) / nx * g.W, (j + (j > 0 && j < ny ? (rnd(i, j + 40) - 0.5) * 0.7 : 0)) / ny * g.H];
      for (let j = 0; j < ny; j++) for (let i = 0; i < nx; i++) for (const tri of [[pt(i, j), pt(i + 1, j), pt(i, j + 1)], [pt(i + 1, j), pt(i + 1, j + 1), pt(i, j + 1)]]) {
        const mx = (tri[0][0] + tri[1][0] + tri[2][0]) / 3, my = (tri[0][1] + tri[1][1] + tri[2][1]) / 3, k = i * 31 + j * 7 + (tri[0] === tri[1] ? 0 : mx % 7), p = 1 - eo(ramp(t, 0.02 + rnd(k, 1) * 0.25, hit - 0.02)); 
        g.save((x) => { x.globalAlpha = 1 - p * 0.6; x.translate(mx + (mx - g.cx) * p * 2.4 + (rnd(k, 2) - 0.5) * 500 * g.u * p, my + (my - g.cy) * p * 2.4 + (rnd(k, 3) - 0.5) * 500 * g.u * p); x.rotate((rnd(k, 4) - 0.5) * 5 * p); x.scale(1 + p, 1 + p); x.beginPath(); tri.forEach(([a, b]) => x.lineTo(a - mx, b - my)); x.closePath(); x.save(); x.clip(); x.fillStyle = rgba(rnd(k, 5) < 0.5 ? g.c.c1 : g.c.c2, 0.2 * Math.min(1, p * 3)); x.fillRect(-g.W, -g.H, g.W * 2, g.H * 2); x.drawImage(pic, -mx, -my); x.restore(); x.strokeStyle = `rgba(255,255,255,${0.45 * Math.min(1, p * 4)})`; x.lineWidth = 2 * g.u; x.stroke(); });
      }
    } g.leave();
  });

  intro('cinema', 'سينمائي', 'Cinematic', [['drop', 0.1, 0.55], ['boom', 0.7, 0.6], ['whoosh', 1.7, 0.25]], (g) => {
    const t = g.t, s = spots(g, { r: 150, name: 170 }), z = 0.94 + 0.09 * (t / g.D); g.scene(blend(g.c.c1, '#000000', 0.8), '#000000');
    for (let i = 0; i < 50; i++) g.glowDot((rnd(i, 1) + t * 0.012 * (rnd(i, 3) - 0.3)) * g.W, (rnd(i, 2) - t * 0.012) * g.H, (3 + rnd(i, 4) * 9) * g.u, '#ffffff', 0.1 + 0.3 * rnd(i, 5) * Math.abs(Math.sin(t + i)));
    const st = { color: '#ffffff', color2: blend(g.c.c2, '#ffffff', 0.35), size: 170 };
    g.save((x) => { x.translate(g.cx, g.cy); x.scale(z, z); x.translate(-g.cx, -g.cy); const pic = mark(g.keep('cine' + g.c.name + g.c.tag + g.c.c2 + g.c.font + (g.c.logo ? g.c.logo.src.slice(-60) : ''), () => { const c = cv(g.W, g.H), p = new Pen(c.getContext('2d'), g.W, g.H, g.c, g.D, g.cache); p.put(name(p, st), p.cx, s.ny); return c; }));
      g.put(g.logo(s.r), g.cx, s.ly, { a: ramp(t, 0.35, 1.1) }); x.globalAlpha = ramp(t, 0.8, 1.6); x.drawImage(pic, 0, 0); x.globalAlpha = 1; sweep(g, pic, ramp(t, 1.5, 2.6)); g.put(tag(g, { color: '#d9d4cc', size: 46 }), g.cx, s.ty, { a: ramp(t, 1.4, 2) }); });
    const f = Math.exp(-Math.abs(t - 0.85) * 3.2); g.save((x) => { x.globalCompositeOperation = 'lighter'; const l = x.createLinearGradient(0, 0, g.W, 0); l.addColorStop(0, rgba(g.c.c1, 0)); l.addColorStop(0.5, rgba(blend(g.c.c1, '#ffffff', 0.5), f)); l.addColorStop(1, rgba(g.c.c1, 0)); x.fillStyle = l; x.fillRect(0, s.ny - 4 * g.u, g.W, 8 * g.u); x.fillRect(0, s.ny - 1.5 * g.u, g.W, 3 * g.u); }); g.glowDot(g.cx, s.ny, 700 * g.u, g.c.c1, f * 0.6);
    const b = g.H * (g.V ? 0.09 : 0.115) * eo(ramp(t, 0, 0.7)); g.save((x) => { x.fillStyle = '#000'; x.fillRect(0, 0, g.W, b); x.fillRect(0, g.H - b, g.W, b); }); g.leave(0.6);
  });

  intro('anime', 'أنمي', 'Anime', [['whoosh', 0, 0.8], ['impact', 0.3, 0.9], ['impact', 0.8, 0.9]], (g) => {
    const t = g.t, s = spots(g, { r: 215, name: 190 }), a = ramp(t, 0.12, 0.34), b = ramp(t, 0.68, 0.84), flip = (t > 0.3 && t < 0.37) || (t > 0.8 && t < 0.86); g.fill(flip ? '#ffffff' : g.c.c1);
    if (!flip) { g.save((x) => { x.globalAlpha = 0.28; x.drawImage(dots(g, blend(g.c.c1, '#000000', 0.55)), 0, 0); }); } rays(g, t, 90, flip ? '#000' : '#ffffff', flip ? 1 : 0.92, t < 0.8 ? 0.12 : 0.4);
    const sh = (t > 0.34 ? Math.exp(-(t - 0.34) * 9) : 0) + (t > 0.84 ? Math.exp(-(t - 0.84) * 9) : 0);
    g.save((x) => {
      x.translate(Math.sin(t * 120) * sh * 30 * g.u, Math.cos(t * 97) * sh * 30 * g.u); const R = s.r * 1.12; g.save((y) => { y.globalAlpha = a > 0 ? 1 : 0; y.translate(g.cx, s.ly); y.scale(mix(4, 1, ei(a)), mix(4, 1, ei(a))); y.rotate(-0.09); y.fillStyle = '#000'; y.beginPath(); for (let i = 0; i < 28; i++) { const an = i / 28 * TAU, q = R * (i % 2 ? 1.02 : 1.3 + 0.12 * rnd(i, Math.floor(t * 8))); y.lineTo(Math.cos(an) * q, Math.sin(an) * q); } y.fill(); y.fillStyle = '#fff'; y.beginPath(); y.arc(0, 0, R, 0, TAU); y.fill(); });
      g.put(g.logo(s.r), g.cx, s.ly, { a: a * 3, s: mix(4, 1, ei(a)) + 0.02 * Math.sin(t * 5), r: -0.09 });
      if (b > 0) { const k = mix(3, 1, ei(b)), n = name(g, { size: 190, color: '#ffffff', color2: blend(g.c.c2, '#ffffff', 0.2), stroke: '#000000', sw: 0.1 }), w = n ? n.tw / 2 + 80 * g.u : 0, h = 112 * g.u; x.translate(g.cx, s.ny + 6 * g.u); x.scale(k, k); x.rotate(-0.055); g.poly([[-w - 26 * g.u, h + 14 * g.u], [w - 40 * g.u, h + 14 * g.u], [w + 40 * g.u, -h + 14 * g.u], [-w + 40 * g.u, -h + 14 * g.u]], g.c.c2); g.poly([[-w - 40 * g.u, h], [w - 40 * g.u, h], [w + 26 * g.u, -h], [-w + 26 * g.u, -h]], '#0a0a0c'); g.put(n, 0, 0); const tp = ramp(t, 1.05, 1.3); g.put(tag(g, { color: '#ffffff', stroke: '#000000', sw: 0.16, size: 64 }), 0, h + 62 * g.u, { a: tp * 2, s: mix(1.8, 1, eo(tp)) }); }
    }); if (t > g.D - 0.16) g.fill(t > g.D - 0.08 ? '#000' : '#fff');
  });

  intro('embers', 'شرار ونار', 'Embers', [['riser', 0, 0.5], ['boom', 0.9, 0.8], ['heartbeat', 0, 0.35]], (g) => {
    const t = g.t, s = spots(g), hit = 1; g.x.drawImage(g.keep('emb' + g.c.c1, () => { const c = cv(g.W, g.H), x = c.getContext('2d'), l = x.createLinearGradient(0, 0, 0, g.H); l.addColorStop(0, '#000'); l.addColorStop(0.55, blend(g.c.c1, '#000000', 0.93)); l.addColorStop(1, blend(g.c.c1, '#000000', 0.55)); x.fillStyle = l; x.fillRect(0, 0, g.W, g.H); return c; }), 0, 0);
    for (let i = 0; i < 7; i++) g.glowDot((i + 0.5) / 7 * g.W + Math.sin(t * 1.3 + i * 2) * 60 * g.u, g.H * 1.02, (330 + 90 * Math.sin(t * 2.1 + i * 1.7)) * g.u, i % 2 ? g.c.c1 : g.c.c2, 0.38);
    const f = t > hit ? Math.exp(-(t - hit) * 2.6) : 0, p = ramp(t, hit - 0.55, hit); g.glowDot(g.cx, s.ly, (420 + 500 * f) * g.u, g.c.c1, 0.55 * p + 0.45 * f);
    g.put(g.logo(s.r), g.cx, s.ly, { a: p, s: mix(0.72, 1, eo(p)) + f * 0.1 }); if (t > hit) for (let i = 0; i < 70; i++) { const q = ramp(t, hit, hit + 0.8 + rnd(i, 3) * 1.1), an = rnd(i, 1) * TAU, d = s.r + eo(q) * (200 + rnd(i, 2) * 900) * g.u; g.glowDot(g.cx + Math.cos(an) * d, s.ly + Math.sin(an) * d * 0.7 + q * q * 220 * g.u, (9 + rnd(i, 4) * 16) * g.u, i % 2 ? g.c.c1 : g.c.c2, 1 - q); }
    g.put(name(g, { color: '#ffffff', color2: blend(g.c.c2, '#ffd9a0', 0.35), glow: rgba(g.c.c1, 1) }), g.cx, s.ny, { a: ramp(t, hit, hit + 0.45), s: mix(1.22, 1, eo(ramp(t, hit, hit + 0.55))) }); g.put(tag(g), g.cx, s.ty, { a: ramp(t, hit + 0.4, hit + 0.85) }); embers(g, 70, t); g.vignette(0.6); g.leave();
  });

  intro('gate', 'بوابة', 'Gate', [['click', 0.35, 0.8], ['alarm', 0, 0.25], ['drop', 0.7, 0.6], ['impact', 1.15, 0.6]], (g) => {
    const t = g.t, s = spots(g), op = io(ramp(t, 0.75, 1.35)), turn = io(ramp(t, 0.25, 0.7)); g.scene(blend(g.c.c1, '#000000', 0.72), '#000000'); g.glowDot(g.cx, g.cy, 1100 * g.u, g.c.c1, 0.65 * op); if (op > 0) rays(g, Math.floor(t) * 0, 40, blend(g.c.c2, '#ffffff', 0.4), 0.08 * op, 0.05);
    g.put(g.logo(s.r), g.cx, s.ly, { s: mix(0.6, 1, eo(ramp(t, 0.85, 1.5))), a: op * 2 }); g.put(name(g), g.cx, s.ny, { s: mix(0.7, 1, eo(ramp(t, 0.95, 1.6))), a: ramp(t, 0.95, 1.2) }); g.put(tag(g), g.cx, s.ty, { a: ramp(t, 1.4, 1.8) });
    if (op < 1) {
      const door = g.keep('door' + g.c.c1 + g.c.c2, () => { const w = g.W / 2, c = cv(w, g.H), x = c.getContext('2d'), l = x.createLinearGradient(0, 0, w, 0); l.addColorStop(0, '#15161b'); l.addColorStop(0.7, '#2b2d36'); l.addColorStop(1, '#3a3d49'); x.fillStyle = l; x.fillRect(0, 0, w, g.H); x.strokeStyle = 'rgba(0,0,0,0.6)'; x.lineWidth = 6 * g.u; for (let i = 1; i < 5; i++) { x.beginPath(); x.moveTo(0, g.H * i / 5); x.lineTo(w, g.H * i / 5); x.stroke(); } const e = 74 * g.u; x.save(); x.beginPath(); x.rect(w - e, 0, e, g.H); x.clip(); x.fillStyle = '#0c0c0f'; x.fillRect(w - e, 0, e, g.H); x.fillStyle = g.c.c1; for (let y = -e; y < g.H + e; y += e * 1.3) { x.beginPath(); x.moveTo(w - e, y + e); x.lineTo(w, y); x.lineTo(w, y + e * 0.62); x.lineTo(w - e, y + e * 1.62); x.fill(); } x.restore(); x.fillStyle = 'rgba(255,255,255,0.16)'; for (let j = 0; j < 5; j++) for (const q of [0.12, 0.8]) { x.beginPath(); x.arc(w * q, g.H * (j + 0.5) / 5, 9 * g.u, 0, TAU); x.fill(); } return c; });
      const d = op * g.W * 0.52; g.x.drawImage(door, -d, 0); g.save((x) => { x.translate(g.W + d, 0); x.scale(-1, 1); x.drawImage(door, 0, 0); });
      for (const side of [-1, 1]) g.save((x) => { x.beginPath(); if (side < 0) x.rect(-g.W, 0, g.W + g.cx - d, g.H); else x.rect(g.cx + d, 0, g.W * 2, g.H); x.clip(); x.translate(g.cx + side * d, g.cy); x.fillStyle = '#101116'; x.beginPath(); x.arc(0, 0, 215 * g.u, 0, TAU); x.fill(); x.rotate(turn * Math.PI / 2); x.strokeStyle = turn >= 1 ? g.c.c2 : g.c.c1; x.lineWidth = 16 * g.u; for (let i = 0; i < 3; i++) { x.beginPath(); x.arc(0, 0, 178 * g.u, i * TAU / 3 + 0.2, i * TAU / 3 + 1.8); x.stroke(); } x.fillStyle = '#3a3d49'; for (let i = 0; i < 3; i++) { x.rotate(TAU / 3); x.fillRect(-22 * g.u, 0, 44 * g.u, 150 * g.u); } x.beginPath(); x.arc(0, 0, 62 * g.u, 0, TAU); x.fill(); x.fillStyle = turn >= 1 ? g.c.c2 : g.c.c1; x.beginPath(); x.arc(0, 0, 30 * g.u, 0, TAU); x.fill(); });
    } g.leave();
  });

  intro('burst', 'دوائر', 'Bubbles', [['pop', 0.1, 0.8], ['pop', 0.3, 0.8], ['pop', 0.5, 0.8], ['success', 0.9, 0.45]], (g) => {
    const t = g.t, s = spots(g), R = Math.hypot(g.W, g.H) * 0.56; g.fill('#101014'); [[g.c.c2, 0], ['#ffffff', 0.13], [g.c.c1, 0.26], [blend(g.c.c1, '#ffffff', 0.9), 0.42]].forEach(([c, a]) => { const r = R * eo(ramp(t, a, a + 0.6)); if (r > 0) g.save((x) => { x.fillStyle = c; x.beginPath(); x.arc(g.cx, g.cy, r, 0, TAU); x.fill(); }); });
    if (t > 0.6) for (let i = 0; i < 26; i++) { const p = back(ramp(t, 0.6 + rnd(i, 1) * 0.6, 1.1 + rnd(i, 1) * 0.6)), a = rnd(i, 2) * TAU, d = 0.62 + rnd(i, 3) * 0.5, r = (14 + rnd(i, 4) * 46) * g.u * p; const px = g.cx + Math.cos(a) * d * g.cx * 1.02, py = g.cy + Math.sin(a) * d * g.cy + Math.sin(t * 2 + i) * 14 * g.u; if (Math.abs(px - g.cx) < g.W * (g.V ? 0.44 : 0.3) && Math.abs(py - g.cy) < g.H * (g.V ? 0.24 : 0.42)) continue; if (i % 3 === 0) g.ring(px, py, Math.max(0, r), 9 * g.u, g.c.c1, p > 0 ? 1 : 0); else g.save((x) => { x.fillStyle = i % 2 ? g.c.c2 : g.c.c1; x.beginPath(); x.arc(px, py, Math.max(0, r), 0, TAU); x.fill(); }); }
    const p = ramp(t, 0.75, 1.25); g.save((x) => { x.fillStyle = g.c.c1; x.beginPath(); x.arc(g.cx, s.ly, Math.max(0, s.r * 1.16 * back(p)), 0, TAU); x.fill(); }); g.put(g.logo(s.r), g.cx, s.ly, { s: Math.max(0.01, back(ramp(t, 0.82, 1.35))), a: p * 3 }); const q = ramp(t, 1, 1.5); g.put(name(g, { color: '#15151b' }), g.cx, s.ny, { s: Math.max(0.01, back(q)), a: q * 3 }); g.put(tag(g, { color: blend(g.c.c1, '#000000', 0.25) }), g.cx, s.ty, { s: Math.max(0.01, back(ramp(t, 1.2, 1.7))), a: ramp(t, 1.2, 1.3) });
    const e = ei(ramp(t, g.D - 0.45, g.D - 0.05)); if (e > 0) g.save((x) => { x.fillStyle = '#000'; x.beginPath(); x.rect(0, 0, g.W, g.H); x.arc(g.cx, g.cy, Math.max(0, R * (1 - e)), 0, TAU, true); x.fill(); });
  });

  intro('retro', 'ريترو', 'Retro', [['riser', 0, 0.4], ['laser', 0.7, 0.45], ['levelup', 1.1, 0.5]], (g) => {
    const t = g.t, s = spots(g, { r: 170, name: 180 }); grid80(g, t); const p = ramp(t, 0.35, 0.9), q = ramp(t, 0.8, 1.35); g.put(g.logo(s.r), g.cx, s.ly, { a: p * 2, s: mix(0.2, 1, back(p)) });
    const n = name(g, { size: 180, color: '#ffffff', color2: g.c.c2, stroke: blend(g.c.c1, '#000000', 0.6), sw: 0.07, glow: g.c.c1 }); for (let i = 3; i > 0 && q < 1; i--) g.put(n, g.cx, s.ny, { a: 0.2 * q, s: mix(0.05, 1, eo(q)) * (1 - i * 0.09) }); g.put(n, g.cx, s.ny, { a: q * 2, s: Math.max(0.02, mix(0.05, 1, eo(q))) });
    g.put(tag(g, { color: '#ffffff', glow: g.c.c2 }), g.cx, s.ty, { show: ramp(t, 1.3, 1.9) }); g.leave();
  });

  intro('loading', 'تحميل', 'Loading', [['beep', 0.05, 0.15], ['click', 0.4, 0.6], ['click', 0.8, 0.6], ['levelup', 1.45, 0.7], ['whoosh', 1.4, 0.5]], (g) => {
    const t = g.t, s = spots(g), full = 1.4, p = [0, 0.18, 0.24, 0.62, 0.7, 1][Math.min(5, Math.floor(ramp(t, 0.1, full - 0.1) * 5.01))], q = mix(p, ramp(t, 0.1, full - 0.1), 0.45); g.scene(g.dark, '#030304');
    if (t < full) {
      const w = (g.V ? 0.74 : 0.5) * g.W, h = 58 * g.u, x0 = g.cx - w / 2, y0 = g.cy - h / 2; g.box(x0 - 12 * g.u, y0 - 12 * g.u, w + 24 * g.u, h + 24 * g.u, 10 * g.u, null, 1, '#ffffff', 6 * g.u); const n = 20; for (let i = 0; i < n; i++) if (i / n < q) g.box(x0 + i * w / n + 3 * g.u, y0, w / n - 6 * g.u, h, 4 * g.u, blend(g.c.c1, g.c.c2, i / n));
      const f = 'Tektur'; g.put(g.word('LOADING' + '.'.repeat(1 + Math.floor(t * 6) % 3), { size: 66, font: f, color: '#ffffff' }), g.cx, y0 - 92 * g.u); g.put(g.word(Math.round(q * 100) + '%', { size: 74, font: f, color: g.c.c2 }), g.cx, y0 + h + 96 * g.u);
    } else {
      const k = t - full, e = Math.exp(-k * 5); g.glowDot(g.cx, s.ly, (520 + e * 700) * g.u, g.c.c1, 0.3 + e * 0.7); for (let i = 0; i < 40; i++) { const z = ramp(k, 0, 0.6 + rnd(i, 2) * 0.6), a = Math.floor(rnd(i, 1) * 16) / 16 * TAU, d = eo(z) * (300 + rnd(i, 3) * 800) * g.u, b = 26 * g.u * (1 - z); g.save((x) => { x.fillStyle = i % 2 ? g.c.c1 : g.c.c2; x.fillRect(g.cx + Math.cos(a) * d - b / 2, s.ly + Math.sin(a) * d - b / 2, b, b); }); }
      g.put(g.logo(s.r), g.cx, s.ly, { s: Math.max(0.01, back(ramp(k, 0, 0.45))) }); g.put(name(g), g.cx, s.ny, { a: ramp(k, 0.15, 0.3), s: 1 + 0.5 * (1 - eo(ramp(k, 0.15, 0.5))) }); g.put(tag(g), g.cx, s.ty, { show: ramp(k, 0.5, 1) }); if (k < 0.18) g.save((x) => { x.globalAlpha = 1 - k / 0.18; g.fill('#fff'); });
    } g.leave();
  });

  /* ---- outros ---- */
  // two places for videos and one for the subscribe button, where YouTube's own end screen goes on top
  outro('endscreen', 'شاشة النهاية', 'End screen', [['whoosh', 0, 0.6], ['pop', 0.5, 0.7], ['pop', 0.7, 0.7]], (g) => {
    const t = g.t; g.scene(g.dark, '#000'); g.save((x) => { x.globalAlpha = 0.12; for (let i = -3; i < 14; i++) { const a = (i / 11 + (t * 0.012) % (1 / 11)) * g.W * 1.4; g.poly([[a, 0], [a + 60 * g.u, 0], [a - g.H * 0.4 + 60 * g.u, g.H], [a - g.H * 0.4, g.H]], g.c.c1); } }); g.glowDot(g.cx, g.H * 0.5, 1000 * g.u, g.c.c1, 0.16);
    const frame = (x0, y0, w, lab, t0) => { const h = w * 9 / 16, p = back(ramp(t, t0, t0 + 0.5)); if (p <= 0) return; g.save((x) => { x.translate(x0 + w / 2, y0 + h / 2); x.scale(p, p); g.box(-w / 2, -h / 2, w, h, 18 * g.u, 'rgba(0,0,0,0.55)', 1, g.c.c1, 7 * g.u); x.save(); x.translate(0, 0); icon(x, 'play', h * 0.26, 'rgba(255,255,255,0.35)'); x.restore(); g.put(g.word(lab, { size: 44, color: '#ffffff', maxW: 0.4 }), 0, -h / 2 - 44 * g.u); }); };
    const ar = AR(g.c.msg + g.c.name), l1 = ar ? 'شوف بعد' : 'Watch next', l2 = ar ? 'آخر فيديو' : 'Latest video';
    if (g.V) { g.put(msg(g, { size: 120 }), g.cx, g.H * 0.09, { a: ramp(t, 0.1, 0.5) }); frame(g.W * 0.12, g.H * 0.2, g.W * 0.76, l1, 0.45); frame(g.W * 0.12, g.H * 0.49, g.W * 0.76, l2, 0.65); sub(g, g.cx, g.H * 0.79, 96 * g.u, 0.9); g.put(name(g, { size: 64 }), g.cx, g.H * 0.875, { a: ramp(t, 1.1, 1.5) }); return void strip(g, g.H * 0.94, 1.2); }
    g.put(msg(g, { size: 104 }), g.cx, g.H * 0.105, { a: ramp(t, 0.1, 0.5), s: mix(1.3, 1, eo(ramp(t, 0.1, 0.6))) }); const w = g.W * 0.335; frame(g.W * 0.045, g.H * 0.3, w, l1, 0.45); frame(g.W * 0.955 - w, g.H * 0.3, w, l2, 0.65); sub(g, g.cx, g.H * 0.445, 118 * g.u, 0.9); g.put(name(g, { size: 56, maxW: 0.2 }), g.cx, g.H * 0.6, { a: ramp(t, 1.1, 1.5) }); strip(g, g.H * 0.86, 1.2);
  });
  function sub(g, px, py, r, t0) { const p = back(ramp(g.t, t0, t0 + 0.5)), k = 1 + 0.03 * Math.sin(g.t * 4); if (p <= 0) return; g.ring(px, py, r * 1.14 * p * k, 9 * g.u, g.c.c2, 1); g.put(g.logo(r), px, py, { s: Math.max(0.01, p) }); }
  // the accounts in one line (two when they don't fit)
  function strip(g, y, t0) {
    const L = accounts(g); if (!L.length) return; const per = g.V ? 2 : Math.min(4, L.length), rows = Math.ceil(L.length / per), h = (g.V ? 84 : 92) * g.u, gap = 18 * g.u, w = Math.min((g.W * 0.92 - gap * (per - 1)) / per, 430 * g.u);
    L.forEach((a, i) => { const r = Math.floor(i / per), n = Math.min(per, L.length - r * per), k = i - r * per, p = ramp(g.t, t0 + i * 0.1, t0 + 0.45 + i * 0.1); g.put(card(g, a, { w, h }), g.cx + (k - (n - 1) / 2) * (w + gap), y + (r - (rows - 1) / 2) * (h + 14 * g.u) + (1 - eo(p)) * 120 * g.u, { a: p * 1.5 }); });
  }

  outro('cards', 'بطاقات الحسابات', 'Account cards', [['whoosh', 0, 0.6], ['swish', 0.7, 0.5], ['swish', 0.95, 0.5], ['swish', 1.2, 0.5]], (g) => {
    const t = g.t; g.scene(blend(g.c.c1, '#000000', 0.78), '#050506'); g.glowDot(g.W * (0.2 + 0.05 * Math.sin(t * 0.7)), g.H * 0.2, 800 * g.u, g.c.c1, 0.3); g.glowDot(g.W * (0.85 + 0.04 * Math.cos(t * 0.6)), g.H * 0.85, 800 * g.u, g.c.c2, 0.24);
    head(g, g.H * (g.V ? 0.12 : 0.15), 0.1); g.put(msg(g, { size: g.V ? 130 : 128 }), g.cx, g.H * (g.V ? 0.25 : 0.34), { s: mix(1.35, 1, eo(ramp(t, 0.45, 0.95))), a: ramp(t, 0.45, 0.75) }); cards(g, g.W * 0.07, g.H * (g.V ? 0.34 : 0.45), g.W * 0.86, g.H * (g.V ? 0.5 : 0.46), 0.8); g.leave(0.5);
  });

  outro('subscribe', 'لايك واشترك', 'Like & subscribe', [['pop', 0.4, 0.8], ['click', 1.75, 1], ['ding', 1.85, 0.6], ['click', 2.75, 1], ['success', 2.85, 0.5]], (g) => {
    const t = g.t, ar = AR(g.c.msg + g.c.name); g.scene(blend(g.c.c2, '#000000', 0.8), '#040405'); g.save((x) => { x.globalAlpha = 0.2; x.drawImage(dots(g, g.c.c1), 0, Math.sin(t) * 6 * g.u); });
    const y0 = g.H * (g.V ? 0.17 : 0.2), r = (g.V ? 150 : 128) * g.u; g.put(g.logo(r), g.cx, y0, { s: Math.max(0.01, back(ramp(t, 0.05, 0.55))) }); g.put(msg(g, { size: 120 }), g.cx, y0 + r + 100 * g.u, { a: ramp(t, 0.3, 0.7) });
    const by = g.H * (g.V ? 0.47 : 0.585), h = 118 * g.u, wS = 440 * g.u, wL = 250 * g.u, gap = 34 * g.u, tot = wS + gap + wL, dir = ar ? -1 : 1, xL = g.cx - dir * (tot - wL) / 2, xS = g.cx + dir * (tot - wS) / 2, c1 = 1.8, c2 = 2.8;
    const btn = (px, w, on, lab, t0, press) => { const p = back(ramp(t, t0, t0 + 0.5)), k = 1 - 0.1 * Math.exp(-Math.abs(t - press) * 16); if (p <= 0) return; g.save((x) => { x.translate(px, by); x.scale(p * k, p * k); g.box(-w / 2, -h / 2, w, h, h / 2, on ? '#2a2c33' : g.c.c1, 1, on ? g.c.c1 : null, 5 * g.u); g.put(g.word(lab, { size: 58, color: on ? '#ffffff' : ink(g.c.c1), maxW: w * 0.8 / g.W }), 0, 0); }); };
    btn(xL, wL, t > c1, (ar ? 'لايك' : 'Like') + (t > c1 ? ' ✓' : ''), 0.55, c1); btn(xS, wS, t > c2, t > c2 ? (ar ? 'مشترك ✓' : 'Subscribed ✓') : (ar ? 'اشترك' : 'Subscribe'), 0.7, c2);
    for (const [px, at] of [[xL, c1], [xS, c2]]) if (t > at && t < at + 0.9) for (let i = 0; i < 22; i++) { const q = ramp(t, at, at + 0.5 + rnd(i, 3) * 0.4), a = i / 22 * TAU; g.save((x) => { x.globalAlpha = 1 - q; x.fillStyle = i % 2 ? g.c.c1 : g.c.c2; x.beginPath(); x.arc(px + Math.cos(a) * eo(q) * 300 * g.u, by + Math.sin(a) * eo(q) * 170 * g.u, 9 * g.u * (1 - q * 0.6), 0, TAU); x.fill(); }); }
    const m1 = io(ramp(t, 1, 1.65)), m2 = io(ramp(t, 2.1, 2.65)), m3 = io(ramp(t, 3.2, 3.8)), mx = mix(mix(mix(g.W * 1.05, xL, m1), xS, m2), g.W * 1.1, m3), my = mix(mix(mix(g.H * 1.05, by + 20 * g.u, m1), by + 20 * g.u, m2), g.H * 1.1, m3), kk = 1 - 0.2 * (Math.exp(-Math.abs(t - c1) * 14) + Math.exp(-Math.abs(t - c2) * 14));
    g.save((x) => { x.translate(mx, my); x.scale(5 * g.u * kk, 5 * g.u * kk); const p = new Path2D('M0 0v17l4.200-3.800 2.800 6.300 3-1.300-2.800-6.200H13z'); x.fillStyle = '#fff'; x.strokeStyle = '#000'; x.lineWidth = 1.500; x.stroke(p); x.fill(p); }); strip(g, g.H * (g.V ? 0.68 : 0.83), 3.1); g.leave(0.5);
  });

  outro('neonout', 'نيون', 'Neon', [['glitch', 0.2, 0.35], ['laser', 0.8, 0.25]], (g) => {
    const t = g.t; bricks(g); const a = flick(t, 0.3), b = flick(t, 0.9), y = g.H * (g.V ? 0.3 : 0.32); g.glowDot(g.cx, y, 1100 * g.u, g.c.c1, 0.5 * a); g.put(msg(g, { size: 170, color: 'rgba(255,255,255,0.09)' }), g.cx, y); g.put(msg(g, { size: 170, color: blend(g.c.c1, '#ffffff', 0.85), glow: g.c.c1 }), g.cx, y, { a });
    const n = name(g, { size: 78, color: blend(g.c.c2, '#ffffff', 0.85), glow: g.c.c2 }); g.put(n, g.cx, y + 160 * g.u, { a: b }); g.put(g.logo(84 * g.u), g.cx, y - 185 * g.u, { a: 0.15 + a * 0.85 }); cards(g, g.W * 0.08, g.H * (g.V ? 0.47 : 0.6), g.W * 0.84, g.H * (g.V ? 0.4 : 0.33), 1.2, { up: true, dir: 0, look: { bg: 'rgba(0,0,0,0.6)', line: g.c.c2 } }); g.vignette(0.7); g.leave(0.6);
  });

  outro('retroout', 'ريترو', 'Retro', [['riser', 0, 0.35], ['laser', 0.6, 0.4], ['levelup', 0.9, 0.45]], (g) => {
    const t = g.t, p = ramp(t, 0.3, 0.9); grid80(g, t); g.put(msg(g, { size: 180, color: '#ffffff', color2: g.c.c2, stroke: blend(g.c.c1, '#000000', 0.6), sw: 0.07, glow: g.c.c1 }), g.cx, g.H * (g.V ? 0.24 : 0.3), { s: Math.max(0.02, eo(p)), a: p * 2 }); head(g, g.H * (g.V ? 0.12 : 0.105), 0.8, { r: 62, size: 64, style: { stroke: blend(g.c.c1, '#000000', 0.75), sw: 0.13 } }); cards(g, g.W * 0.08, g.H * (g.V ? 0.5 : 0.52), g.W * 0.84, g.H * (g.V ? 0.4 : 0.42), 1.1, { up: true, dir: 0, look: { bg: 'rgba(8,2,20,0.82)', line: g.c.c2 } }); g.leave(0.5);
  });

  outro('embersout', 'شرار ونار', 'Embers', [['boom', 0.3, 0.6], ['riser', 0, 0.3]], (g) => {
    const t = g.t; g.scene(blend(g.c.c1, '#000000', 0.88), '#000'); for (let i = 0; i < 7; i++) g.glowDot((i + 0.5) / 7 * g.W, g.H * 1.02, (330 + 90 * Math.sin(t * 2.1 + i * 1.7)) * g.u, i % 2 ? g.c.c1 : g.c.c2, 0.34);
    const L = accounts(g).length, y = g.H * (g.V ? 0.17 : L ? 0.2 : 0.36), r = 140 * g.u, p = ramp(t, 0.1, 0.8); g.glowDot(g.cx, y, 460 * g.u, g.c.c1, 0.5 * p); g.put(g.logo(r), g.cx, y, { a: p, s: mix(0.8, 1, eo(p)) }); g.put(msg(g, { color: '#fff', color2: blend(g.c.c2, '#ffd9a0', 0.35), glow: g.c.c1 }), g.cx, y + r + 112 * g.u, { a: ramp(t, 0.5, 1.1), s: mix(1.2, 1, eo(ramp(t, 0.5, 1.2))) }); g.put(name(g, { size: 60, color: blend(g.c.c2, '#ffffff', 0.5) }), g.cx, y + r + 222 * g.u, { a: ramp(t, 0.9, 1.4) });
    cards(g, g.W * 0.08, g.H * (g.V ? 0.45 : 0.58), g.W * 0.84, g.H * (g.V ? 0.42 : 0.36), 1.2, { up: true, dir: 0, look: { bg: 'rgba(0,0,0,0.55)' } }); embers(g, 60, t, 0.9); g.leave(0.6);
  });

  outro('animeout', 'أنمي', 'Anime', [['impact', 0.25, 0.9], ['impact', 0.65, 0.8], ['swish', 1, 0.6]], (g) => {
    const t = g.t, a = ramp(t, 0.05, 0.25), b = ramp(t, 0.5, 0.66); g.fill(g.c.c1); g.save((x) => { x.globalAlpha = 0.28; x.drawImage(dots(g, blend(g.c.c1, '#000000', 0.55)), 0, 0); }); rays(g, t, 70, '#ffffff', 0.8, 0.52);
    const y = g.H * (g.V ? 0.17 : 0.24), r = 150 * g.u, lx = g.V ? g.cx : g.W * (AR(g.c.msg) ? 0.84 : 0.16), my = g.V ? g.H * 0.31 : y, mxx = g.V ? g.cx : g.W * (AR(g.c.msg) ? 0.42 : 0.58);
    if (b > 0) g.save((x) => { const n = msg(g, { size: 150, stroke: '#000000', sw: 0.1, maxW: g.V ? 0.84 : 0.6, color2: blend(g.c.c2, '#ffffff', 0.2) }), w = n ? n.tw / 2 + 70 * g.u : 0, h = 100 * g.u, k = mix(2.5, 1, ei(b)); x.translate(mxx, my); x.scale(k, k); x.rotate(-0.04); g.poly([[-w - 20 * g.u, h + 14 * g.u], [w - 30 * g.u, h + 14 * g.u], [w + 40 * g.u, -h + 14 * g.u], [-w + 40 * g.u, -h + 14 * g.u]], g.c.c2); g.poly([[-w - 34 * g.u, h], [w - 34 * g.u, h], [w + 26 * g.u, -h], [-w + 26 * g.u, -h]], '#0a0a0c'); g.put(n, 0, 0); });
    g.save((x) => { x.translate(lx, y); const k = mix(4, 1, ei(a)); x.scale(k, k); x.globalAlpha = a > 0 ? 1 : 0; x.fillStyle = '#000'; x.beginPath(); for (let i = 0; i < 24; i++) { const an = i / 24 * TAU, q = r * (i % 2 ? 1.1 : 1.36 + 0.1 * rnd(i, Math.floor(t * 6))); x.lineTo(Math.cos(an) * q, Math.sin(an) * q); } x.fill(); x.fillStyle = '#fff'; x.beginPath(); x.arc(0, 0, r * 1.1, 0, TAU); x.fill(); g.put(g.logo(r), 0, 0, { r: -0.06 }); });
    g.put(name(g, { size: 66, stroke: '#000000', sw: 0.12, maxW: g.V ? 0.8 : 0.55 }), mxx, my + 168 * g.u, { a: ramp(t, 0.75, 0.9) });
    cards(g, g.W * 0.07, g.H * (g.V ? 0.42 : 0.47), g.W * 0.86, g.H * (g.V ? 0.46 : 0.45), 0.95, { look: { bg: '#0a0a0c', line: '#ffffff', chip: g.c.c2, rad: 6 * g.u } }); if (t > g.D - 0.2) g.fill(t > g.D - 0.1 ? '#000' : '#fff');
  });

  outro('credits', 'أسماء تطلع', 'Rolling credits', [['drop', 0, 0.35]], (g) => {
    const t = g.t; g.scene(blend(g.c.c1, '#000000', 0.9), '#000'); for (let i = 0; i < 40; i++) g.glowDot(rnd(i, 1) * g.W, ((rnd(i, 2) - t * 0.01 + 1) % 1) * g.H, (3 + rnd(i, 4) * 7) * g.u, '#ffffff', 0.25 * rnd(i, 5));
    const L = accounts(g), ar = AR(g.c.msg + g.c.name), rows = [[g.logo(150 * g.u), 340], [name(g, { size: 120 }), 170], [tag(g), g.c.tag ? 110 : 0], [g.word(ar ? 'تلقاني هني' : 'Find me here', { size: 48, color: g.c.c2 }), L.length ? 130 : 0]]; for (const a of L) rows.push([card(g, a, { w: 640 * g.u, h: 120 * g.u, bg: 'rgba(255,255,255,0.05)' }), 150]);
    const tot = rows.reduce((n, r) => n + r[1], 0) * g.u, end = msg(g, { size: 150, color2: blend(g.c.c2, '#ffffff', 0.3) }), stop = g.D * 0.74, p = ramp(t, 0, stop); let y = mix(g.H * 0.62, -tot - 60 * g.u, p); for (const [c, h] of rows) { if (h && y > -400 * g.u && y < g.H + 400 * g.u) g.put(c, g.cx, y + h * g.u / 2, { a: cl((y + h * g.u / 2) / (g.H * 0.18)) * cl((g.H - y - h * g.u / 2) / (g.H * 0.12) + (t < 0.01 ? 0 : 0)) * ramp(t, 0, 0.6) }); y += h * g.u; }
    const q = ramp(t, stop - 1.5, stop - 0.6); g.put(end, g.cx, g.cy, { a: q, s: mix(0.88, 1, eo(q)) + 0.02 * ramp(t, stop, g.D) }); g.leave(0.7);
  });

  outro('calm', 'هادي', 'Calm', [['ding', 0.4, 0.35]], (g) => {
    const t = g.t, L = accounts(g).length; g.fill(blend(g.c.c1, '#0b0c10', 0.88)); g.save((x) => { x.globalAlpha = 0.5; for (let k = 0; k < 3; k++) { x.fillStyle = rgba(k % 2 ? g.c.c2 : g.c.c1, 0.16); x.beginPath(); x.moveTo(0, g.H); for (let i = 0; i <= 40; i++) x.lineTo(i / 40 * g.W, g.H * (0.7 + k * 0.08) + Math.sin(i / 40 * TAU * (1 + k * 0.4) + t * (0.7 + k * 0.25) + k) * 50 * g.u); x.lineTo(g.W, g.H); x.fill(); } });
    const y = g.H * (g.V ? 0.2 : L ? 0.22 : 0.38), p = (a) => eo(ramp(t, a, a + 0.9)); g.put(g.logo(120 * g.u), g.cx, y - (1 - p(0.1)) * 40 * g.u, { a: p(0.1) }); g.put(msg(g, { size: 116 }), g.cx, y + 215 * g.u + (1 - p(0.4)) * 40 * g.u, { a: p(0.4) }); g.put(name(g, { size: 58, color: blend(g.c.c2, '#ffffff', 0.5) }), g.cx, y + 315 * g.u, { a: p(0.7) }); cards(g, g.W * 0.08, g.H * (g.V ? 0.47 : 0.6), g.W * 0.84, g.H * (g.V ? 0.36 : 0.32), 1.1, { dir: 0, up: true, look: { line: 'rgba(255,255,255,0.18)' } }); g.leave(0.7);
  });

  outro('streamend', 'انتهى البث', 'Stream ended', [['glitch', 0.1, 0.7], ['glitch', 3, 0.35]], (g) => {
    const t = g.t; g.fill('#060608'); g.save((x) => { x.strokeStyle = rgba(g.c.c1, 0.16); x.lineWidth = 2 * g.u; x.beginPath(); const q = 100 * g.u, o = (t * 20 * g.u) % q; for (let i = -q + o; i < g.W + g.H; i += q) { x.moveTo(i, 0); x.lineTo(i - g.H, g.H); } x.stroke(); });
    const y = g.H * (g.V ? 0.25 : 0.3), pic = mark(g.keep('se' + JSON.stringify([g.c.msg, g.c.tag, g.c.c1, g.c.c2, g.c.font]), () => { const c = cv(g.W, g.H), p = new Pen(c.getContext('2d'), g.W, g.H, g.c, g.D, g.cache); p.put(msg(p, { size: 180 }), p.cx, y); p.put(tag(p, { size: 60 }), p.cx, y + 150 * p.u); return c; })), amt = Math.max(1 - ramp(t, 0.1, 0.8), (t % 3) > 2.8 ? 0.6 : 0); if (t > 0.1) glitch(g, pic, t, amt);
    const bw = g.W * 0.3; g.box(g.cx - bw / 2, y - 158 * g.u, bw, 8 * g.u, 4, '#24242b'); g.box(g.cx - bw / 2, y - 158 * g.u, bw * (1 - t / g.D), 8 * g.u, 4, g.c.c1); head(g, g.H * (g.V ? 0.41 : 0.525), 0.5, { r: 56, size: 58 }); cards(g, g.W * 0.08, g.H * (g.V ? 0.49 : 0.61), g.W * 0.84, g.H * (g.V ? 0.4 : 0.33), 0.9, { look: { rad: 4 * g.u, bg: 'rgba(0,0,0,0.65)' } }); g.leave(0.4);
  });

  // what kind each one is (for the list)
  const CAT = { slam: 'game', glitch: 'game', neon: 'neon', aim: 'game', stripes: 'sport', gather: 'game', shards: 'game', cinema: 'cine', anime: 'anime', embers: 'horror', gate: 'game', burst: 'fun', retro: 'neon', loading: 'game', endscreen: 'game', cards: 'calm', subscribe: 'fun', neonout: 'neon', retroout: 'neon', embersout: 'horror', animeout: 'anime', credits: 'cine', calm: 'calm', streamend: 'game' };
  for (const b of [...I, ...O]) b.cat = CAT[b.id];
  window.BUMP_KIT = { TAU, cl, ramp, mix, eo, ei, ex, io, back, rnd, AR, rgba, blend, lum, ink, cv, Pen, spots, name, tag, lockup, embers, rays, dots, flick, glitch, sweep, mark, icon, accounts, card, cards, msg, head, strip, sub };
  window.BUMPERS = [...I, ...O];
  window.BUMP_PLACES = PLACES;
  window.BUMP_COLORS = [['#ff1f3d', '#ffb347'], ['#8b3dff', '#18e0ff'], ['#ff2bd6', '#2be8ff'], ['#00c46a', '#d8ff3e'], ['#1e7bff', '#8fe3ff'], ['#ff7a00', '#ffe14d'], ['#e8b84a', '#fff3cf'], ['#e11d74', '#ffd1e8'], ['#12b8a6', '#f7ffb0'], ['#d9d9e0', '#8d93a6']];
  // a pen that draws template b with settings c on a canvas, dur seconds long
  window.bumperPen = (canvas, b, c, dur) => { const cache = {}, p = new Pen(canvas.getContext('2d'), canvas.width, canvas.height, c, dur, cache); return (t) => { p.at(Math.min(t, dur)); p.x.setTransform(1, 0, 0, 1, 0, 0); p.x.globalAlpha = 1; p.x.globalCompositeOperation = 'source-over'; p.x.clearRect(0, 0, p.W, p.H); p.x.imageSmoothingQuality = 'high'; b.draw(p); }; };
})();
