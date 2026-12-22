/* The program's colours. The pages are drawn in reds; a theme turns every red of
   the style sheet into the chosen colour with the same brightness, so what is
   readable in red stays readable in any colour. */
const THEMES = [
  ['red', 'أحمر (الأصلي)', 'Red (original)', '#e01426'], ['orange', 'برتقالي', 'Orange', '#ff6a00'], ['gold', 'ذهبي', 'Gold', '#e0a800'], ['green', 'أخضر', 'Green', '#12b34a'],
  ['teal', 'تركواز', 'Teal', '#00a89a'], ['blue', 'أزرق', 'Blue', '#1e7bff'], ['indigo', 'نيلي', 'Indigo', '#4b4dff'], ['purple', 'بنفسجي', 'Purple', '#8b3dff'], ['pink', 'وردي', 'Pink', '#ff2f92'], ['grey', 'رمادي', 'Grey', '#8c8f99'],
];
const ThemeKit = (() => {
  const css = {}, memo = {}; let now = null; // {h, s} of the chosen colour; null = red
  const lin = (v) => { v /= 255; return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); };
  const lum = (r, g, b) => 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
  const hsl = (r, g, b) => { r /= 255; g /= 255; b /= 255; const x = Math.max(r, g, b), n = Math.min(r, g, b), d = x - n, l = (x + n) / 2; if (!d) return [0, 0, l]; const s = d / (1 - Math.abs(2 * l - 1)), h = x === r ? ((g - b) / d + 6) % 6 : x === g ? (b - r) / d + 2 : (r - g) / d + 4; return [h * 60, s, l]; };
  const rgb = (h, s, l) => { const a = s * Math.min(l, 1 - l), f = (n) => { const k = (n + h / 30) % 12; return Math.round(255 * (l - a * Math.max(-1, Math.min(k - 3, 9 - k, 1)))); }; return [f(0), f(8), f(4)]; };
  // one colour: only reds change
  const turn = (r, g, b) => {
    if (!now) return [r, g, b];
    const key = r + ',' + g + ',' + b; if (memo[key]) return memo[key];
    const [h, s, l] = hsl(r, g, b); let out = [r, g, b];
    if (s > 0.06 && (h >= 325 || h <= 14)) {
      const want = lum(r, g, b), nh = (now.h + (h > 180 ? h - 360 : h) + 6 + 360) % 360, ns = Math.min(1, s * now.s); let a = 0, z = 1;
      for (let i = 0; i < 16; i++) { const m = (a + z) / 2; if (lum(...rgb(nh, ns, m)) < want) a = m; else z = m; }
      out = rgb(nh, ns, (a + z) / 2);
    }
    return (memo[key] = out);
  };
  const hex2 = (v) => v.toString(16).padStart(2, '0');
  const one = (h) => { const q = h.length === 4 ? '#' + [...h.slice(1)].map((c) => c + c).join('') : h, n = parseInt(q.slice(1, 7), 16); return '#' + turn(n >> 16, (n >> 8) & 255, n & 255).map(hex2).join('') + q.slice(7); };
  const all = (t) => t.replace(/url\([^)]*\)|#[0-9a-f]{8}\b|#[0-9a-f]{6}\b|#[0-9a-f]{3}\b|rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/gi, (m, r, g, b) => { if (m[0] === 'u') return m; if (m[0] === '#') return one(m); const c = turn(+r, +g, +b); return `${m.slice(0, m.indexOf('('))}(${c.join(', ')}`; });
  const parse = (v) => { try { const t = typeof v === 'string' ? JSON.parse(v || '{}') : v || {}; return /^#[0-9a-f]{6}$/i.test(t.c || '') ? { id: String(t.id || 'own'), c: t.c.toLowerCase() } : { id: 'red', c: '#e01426' }; } catch (e) { return { id: 'red', c: '#e01426' }; } };
  let cur = parse('');
  function set(v) {
    cur = parse(v); for (const k in memo) delete memo[k];
    if (cur.id === 'red') now = null; else { const n = parseInt(cur.c.slice(1), 16), [h, s] = hsl(n >> 16, (n >> 8) & 255, n & 255); now = { h, s: Math.min(1.05, s / 0.84) }; }
    document.querySelectorAll('style').forEach((el, i) => { if (!el.dataset.th) { el.dataset.th = String(i); css[i] = el.textContent; } const t = now ? all(css[el.dataset.th]) : css[el.dataset.th]; if (el.textContent !== t) el.textContent = t; });
    window.dispatchEvent(new Event('themechange'));
  }
  return { set, get: () => cur, color: one };
})();
// the choices, as buttons; pick is called with what to keep
function themePicker(box, pick) {
  const cur = ThemeKit.get();
  box.innerHTML = `<div class="th-dots" data-keepcolor="1">${THEMES.map(([id, ar, en, c]) => `<button type="button" data-th="${id}" class="${cur.id === id ? 'on' : ''}" aria-pressed="${cur.id === id}"><i></i><span>${T(ar, en)}</span></button>`).join('')}<label class="th-own${cur.id === 'own' ? ' on' : ''}"><input type="color" value="${cur.c}"><span>${T('لون من عندك', 'Your own colour')}</span></label></div>`;
  box.querySelectorAll('[data-th]').forEach((b) => { const t = THEMES.find((x) => x[0] === b.dataset.th); b.querySelector('i').style.background = t[3]; b.onclick = () => { const v = { id: t[0], c: t[3] }; ThemeKit.set(v); pick(JSON.stringify(v)); themePicker(box, pick); }; });
  const own = box.querySelector('input'); own.oninput = () => ThemeKit.set({ id: 'own', c: own.value }); own.onchange = () => { const v = { id: 'own', c: own.value }; ThemeKit.set(v); pick(JSON.stringify(v)); themePicker(box, pick); };
}
if (window.THEME) ThemeKit.set(window.THEME);
