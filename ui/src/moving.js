// Moving versions of the premade backgrounds. They are put together from pieces that the app paints with the
// same formulas as the still pictures (back_parts.go), or drawn from the same numbers.
import { TAU, R, wrap, dot, glow, meteors } from './motion.js';

const { sin, cos, abs, min, max, hypot, floor, round, sqrt, pow, imul } = Math;

// The same random numbers and soft noise as in backs.go, so things land where they are in the still picture.
function H(x, y, seed) {
  let h = imul(x, 374761393) + imul(y, 668265263) + imul(seed, 2246822519 | 0) | 0;
  h = imul(h ^ h >>> 13, 1274126177); h = imul(h ^ h >>> 16, 2654435761 | 0);
  return ((h ^ h >>> 15) & 0xffffff) / 0x1000000;
}
function noise(x, y, seed) {
  const i = floor(x), j = floor(y); let u = x - i, v = y - j;
  u = u * u * (3 - 2 * u); v = v * v * (3 - 2 * v);
  const a = H(i, j, seed), b = H(i + 1, j, seed), c = H(i, j + 1, seed), d = H(i + 1, j + 1, seed);
  return (a + (b - a) * u) * (1 - v) + (c + (d - c) * u) * v;
}
function clouds(x, y, seed, detail) {
  let s = 0, k = 0.5, t = 0;
  for (let i = 0; i < detail; i++) { s += noise(x, y, seed + i * 17) * k; t += k; k *= 0.5; x = x * 2.03 + 7.1; y = y * 2.03 + 3.7; }
  return s / t;
}
const smooth = (a, b, x) => { const t = max(0, min(1, (x - a) / (b - a))); return t * t * (3 - 2 * t); };
const once = (memo, key, make) => (key in memo ? memo[key] : (memo[key] = make()));
const sheet = (w, h) => { const c = document.createElement('canvas'); c.width = max(1, round(w)); c.height = max(1, round(h)); return c; };
const add = (c, f) => { c.globalCompositeOperation = 'lighter'; f(); c.globalCompositeOperation = 'source-over'; c.globalAlpha = 1; };

// twinkle lets the brightest stars of a sky flicker. size and seed are those of the still sky.
function twinkle(c, w, h, t, memo, size, seed, low = 1) {
  const list = once(memo, 'stars' + seed, () => {
    const out = [];
    for (let j = 0; j * size < h * low; j++) for (let i = 0; i * size < w; i++) {
      const b = H(i, j, seed);
      if (b > 0.86) out.push([(i + H(i, j, seed + 1)) * size, (j + H(i, j, seed + 2)) * size, 2.5 + 18 * (b - 0.86) * size / 34, i * 7 + j]);
    }
    return out;
  });
  add(c, () => { for (const [x, y, r, k] of list) { const a = sin(t * (0.9 + 1.6 * R(k)) + k); if (a > 0) glow(c, x, y, r * (1 + a), '215,228,255', a * 0.95 * (1 - 0.6 * y / h)); } });
}

// drift lets a picture move sideways forever: two copies take turns, each invisible when it jumps back.
function drift(c, pic, w, h, t, secs, far) {
  const D = w * far;
  for (const k of [0, 0.5]) { const f = wrap(t / secs + k, 1); c.globalAlpha = 1 - abs(2 * f - 1); c.drawImage(pic, (f - 1) * D, 0, w + D, h); }
  c.globalAlpha = 1;
}

// reveal shows a picture only where light() has painted.
function reveal(c, pic, w, h, memo, light, sharp = 1) {
  const o = once(memo, 'veil', () => sheet(w * sharp, h * sharp)), q = o.getContext('2d');
  q.globalCompositeOperation = 'source-over'; q.setTransform(1, 0, 0, 1, 0, 0); q.clearRect(0, 0, o.width, o.height); q.setTransform(sharp, 0, 0, sharp, 0, 0);
  light(q); q.globalAlpha = 1; q.globalCompositeOperation = 'source-in'; q.drawImage(pic, 0, 0, w, h);
  c.drawImage(o, 0, 0, w, h);
}

// glide moves the layers of a landscape past each other, as if walking along. between(i, shift) draws in front of layer i.
const WIDE = 1.3;
function glide(c, w, h, t, pics, n, between = () => {}) {
  const pan = 0.5 - 0.5 * cos(t * 0.05);
  c.drawImage(pics.sky, 0, 0, w, h); between(-1, 0);
  for (let i = 0; i < n; i++) { const x = -pan * w * (WIDE - 1) * pow((i + 1) / n, 1.4); c.drawImage(pics['l' + i], x, 0, pics['l' + i].naturalWidth, h); between(i, x); }
}
const land = (name, n, more = {}) => ({ sky: [name + '-sky'], ...Object.fromEntries(Array.from({ length: n }, (_, i) => ['l' + i, [`${name}-${i}`, WIDE]])), ...more });

function birds(c, w, h, t, color, n) {
  c.strokeStyle = color; c.lineCap = 'round'; c.lineJoin = 'round';
  for (let i = 0; i < n; i++) {
    const s = h * (0.007 + 0.004 * R(i, 2)), x = wrap(t * h * 0.03 + i * s * 4.2 + R(i) * h * 0.05, w * 1.5) - w * 0.2, y = h * (0.15 + 0.012 * abs(i - n / 2)) + R(i, 1) * h * 0.04 + sin(t * 0.5 + i) * h * 0.008, f = sin(t * 7 + i * 1.3) * s * 0.7;
    c.lineWidth = max(0.8, s * 0.22); c.beginPath(); c.moveTo(x - s, y - f); c.quadraticCurveTo(x - s * 0.4, y - s * 0.35, x, y); c.quadraticCurveTo(x + s * 0.4, y - s * 0.35, x + s, y - f); c.stroke();
  }
}

export const MOVING = {
  // A wave runs through the dots.
  dots: { draw(c, w, h, t) {
    const g = c.createLinearGradient(0, 0, w, h); g.addColorStop(0, '#ffffff'); g.addColorStop(1, '#f1f4fb'); c.fillStyle = g; c.fillRect(0, 0, w, h);
    const rows = [[], [], [], []];
    for (let y = 0; y <= h + 12; y += 24) for (let x = 0; x <= w + 12; x += 24) {
      const a = sin(hypot(x - w * 0.3, y - h * 0.4) / 95 - t * 1.5) * 0.6 + sin((x + y * 0.6) / 170 + t * 0.7) * 0.4, k = max(0, a);
      rows[min(3, floor(k * 4))].push(x, y - k * 5, 1.4 + k * 2.6);
    }
    rows.forEach((r, i) => { c.fillStyle = ['#b4bfd4', '#a3b4d6', '#8ba6dc', '#6f97e4'][i]; c.beginPath(); for (let k = 0; k < r.length; k += 3) { c.moveTo(r[k] + r[k + 2], r[k + 1]); c.arc(r[k], r[k + 1], r[k + 2], 0, TAU); } c.fill(); });
  } },
  // Someone keeps writing on it.
  paper: { pics: { all: ['paper'] }, draw(c, w, h, t, p) {
    c.drawImage(p.all, 0, 0, w, h); c.lineCap = 'round'; c.lineJoin = 'round'; c.lineWidth = 1.7;
    const lines = max(1, floor((h - 60) / 28)), n = max(2, round(lines / 3.2)), secs = 13;
    for (let i = 0; i < n; i++) {
      const q = t / secs + i / n, k = floor(q), f = wrap(q, 1), line = floor((i + R(k, i)) / n * lines), y = 62 + line * 28, x0 = 74 + R(k, i + 5) * w * 0.4, len = min(w - x0 - 30, w * (0.22 + 0.26 * R(k, i + 9)));
      const end = len * min(1, f / 0.6), ink = f < 0.75 ? 1 : 1 - (f - 0.75) / 0.25;
      c.strokeStyle = `rgba(62,82,140,${0.62 * ink})`; c.beginPath(); let up = true, x = 0, y1 = 0;
      for (let d = 0; d < end; d += 1.6) {
        const word = noise(d / 34, k * 3 + i, 9);
        if (word < 0.36) { up = true; continue; }
        const tall = noise(d / 7, k + i * 5, 4) > 0.68 ? 2.1 : 1;
        x = x0 + d + 2.2 * cos(d * 0.75); y1 = y - 4 - 3.6 * tall * sin(d * 0.75) * (0.7 + 0.5 * noise(d / 5, i, 2));
        if (up) c.moveTo(x, y1); else c.lineTo(x, y1); up = false;
      }
      c.stroke();
      if (f < 0.6) { c.save(); c.translate(x0 + end, y - 4 + 3 * sin(end * 0.75)); c.rotate(-0.95); c.fillStyle = '#f3c14b'; c.fillRect(9, -3.5, 46, 7); c.fillStyle = '#e59aa0'; c.fillRect(55, -3.5, 7, 7); c.fillStyle = '#f2dcb6'; c.beginPath(); c.moveTo(0, 0); c.lineTo(9, -3.5); c.lineTo(9, 3.5); c.fill(); c.fillStyle = '#3e528c'; c.beginPath(); c.moveTo(0, 0); c.lineTo(3.4, -1.3); c.lineTo(3.4, 1.3); c.fill(); c.restore(); }
    }
  } },
  // Light runs along the gold.
  marble: { pics: { all: ['marble'], gold: ['marble-gold'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.all, 0, 0, w, h);
    reveal(c, p.gold, w, h, memo, (q) => { for (let i = 0; i < 7; i++) glow(q, w * (0.5 + 0.55 * sin(t * (0.21 + i * 0.03) + i * 2.3)), h * (0.5 + 0.55 * cos(t * (0.17 + i * 0.04) + i * 1.7)), h * 0.36, '255,255,255', 1); });
    for (let i = 0; i < 4; i++) glow(c, w * (0.5 + 0.6 * sin(t * 0.09 + i * 1.6)), h * (0.5 + 0.6 * cos(t * 0.11 + i * 2.2)), h * 0.55, '120,130,160', 0.26);
  } },
  // Signals travel along the lines.
  grid: { pics: { all: ['grid'] }, draw(c, w, h, t, p) {
    c.drawImage(p.all, 0, 0, w, h); c.lineCap = 'round';
    for (let i = 0; i < 26; i++) {
      const secs = 4 + 5 * R(i, 1), q = t / secs + R(i), k = floor(q), f = wrap(q, 1), flat = R(i, 2) > 0.45, long = flat ? w : h, wide = flat ? h : w;
      const at = round(R(k, i + 3) * wide / 24) * 24, back = R(k, i + 8) > 0.5, len = 150, a = f * (long + len), e = back ? long - a : a, s = back ? e + len : e - len;
      const g = flat ? c.createLinearGradient(s, 0, e, 0) : c.createLinearGradient(0, s, 0, e); g.addColorStop(0, 'rgba(150,215,255,0)'); g.addColorStop(1, 'rgba(225,245,255,.95)');
      c.strokeStyle = g; c.lineWidth = at % 120 ? 1.2 : 2; c.beginPath(); if (flat) { c.moveTo(s, at); c.lineTo(e, at); } else { c.moveTo(at, s); c.lineTo(at, e); } c.stroke();
      glow(c, flat ? e : at, flat ? at : e, 11, '170,225,255', 0.9);
    }
    for (let i = 0; i < 9; i++) { const q = t / 3.5 + i / 9, k = floor(q), f = wrap(q, 1); c.strokeStyle = `rgba(200,232,255,${0.5 * (1 - f)})`; c.lineWidth = 1.2; c.beginPath(); c.arc(round(R(k, i) * w / 120) * 120, round(R(k, i + 4) * h / 120) * 120, 4 + f * 26, 0, TAU); c.stroke(); }
  } },
  // The shine sweeps across.
  carbon: { pics: { flat: ['carbon-flat'], lit: ['carbon-lit'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.flat, 0, 0, w, h);
    reveal(c, p.lit, w, h, memo, (q) => {
      for (const [secs, k, a] of [[11, 0, 1], [17, 0.4, 0.55]]) {
        const u = wrap(t / secs + k, 1) * 2.6 - 0.8, g = q.createLinearGradient(w * (u - 0.3), h * (u - 0.3) * 0.6, w * (u + 0.3), h * (u + 0.3) * 0.6 + h * 0.2);
        for (let i = 0; i <= 8; i++) g.addColorStop(i / 8, `rgba(255,255,255,${(a * pow(sin(i / 8 * Math.PI), 2)).toFixed(3)})`);
        q.fillStyle = g; q.fillRect(0, 0, w, h);
      }
    });
  } },
  // The lit cells wander.
  hex: { pics: { plain: ['hex-plain'] }, draw(c, w, h, t, p) {
    c.drawImage(p.plain, 0, 0, w, h);
    const r = 26, path = (x, y, s) => { c.beginPath(); for (let k = 0; k < 6; k++) c.lineTo(x + cos(k * TAU / 6) * s, y + sin(k * TAU / 6) * s); c.closePath(); };
    for (let i = 0; i <= w / (r * 1.5) + 1; i++) for (let j = -Math.ceil(i / 2) - 1; r * sqrt(3) * (j + i / 2) < h + r; j++) {
      const x = r * 1.5 * i, y = r * sqrt(3) * (j + i / 2), k = i * 91 + j;
      let a = smooth(0.6, 0.8, clouds(x / 260 + t * 0.09, y / 260 - t * 0.05, 6, 3)) + pow(max(0, sin(t * (0.3 + 0.5 * R(k)) + R(k, 1) * 60)), 12) * 0.8;
      if (a < 0.03) continue; a = min(1, a);
      c.fillStyle = `rgba(31,182,255,${0.42 * a})`; path(x, y, r * 0.86); c.fill(); c.strokeStyle = `rgba(110,215,255,${0.6 * a})`; c.lineWidth = 1.3; c.stroke();
    }
  } },
  // The land slowly rises and the lines follow.
  topo: { pics: { plain: ['topo-plain'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.plain, 0, 0, w, h);
    const s = max(4, h / 90), nx = Math.ceil(w / s) + 1, ny = Math.ceil(h / s) + 1;
    const z = once(memo, 'land', () => { const f = new Float32Array(nx * ny); for (let y = 0; y < ny; y++) for (let x = 0; x < nx; x++) f[y * nx + x] = clouds(x * s / h * 1.7, y * s / h * 1.7, 31, 4) * 22; return f; });
    const off = t * 0.22, thin = new Path2D(), thick = new Path2D();
    for (let y = 0; y < ny - 1; y++) for (let x = 0; x < nx - 1; x++) {
      const i = y * nx + x, a = z[i], b = z[i + 1], d = z[i + nx], e = z[i + nx + 1], lo = min(a, b, d, e), hi = max(a, b, d, e);
      for (let k = Math.ceil(lo - off); k + off < hi; k++) {
        const v = k + off, q = [];
        if (a < v !== b < v) q.push(x + (v - a) / (b - a), y);
        if (b < v !== e < v) q.push(x + 1, y + (v - b) / (e - b));
        if (d < v !== e < v) q.push(x + (v - d) / (e - d), y + 1);
        if (a < v !== d < v) q.push(x, y + (v - a) / (d - a));
        const l = k % 5 ? thin : thick;
        for (let m = 0; m + 3 < q.length; m += 4) { l.moveTo(q[m] * s, q[m + 1] * s); l.lineTo(q[m + 2] * s, q[m + 3] * s); }
      }
    }
    c.lineCap = 'round'; c.strokeStyle = 'rgba(217,232,191,.36)'; c.lineWidth = 1.1; c.stroke(thin); c.strokeStyle = 'rgba(217,232,191,.68)'; c.lineWidth = 2; c.stroke(thick);
  } },
  night: { pics: { all: ['night'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.all, 0, 0, w, h); twinkle(c, w, h, t, memo, 34, 1, 0.78);
    add(c, () => { glow(c, w * 0.8, h * 0.2, h * (0.22 + 0.03 * sin(t * 0.8)), '185,196,255', 0.28 + 0.1 * sin(t * 0.8)); for (let i = 0; i < 7; i++) glow(c, w * (i + 0.5) / 7 + sin(t * 0.1 + i) * h * 0.1, h * (0.75 - i * 0.075), h * 0.26, '130,130,215', 0.12 + 0.1 * sin(t * 0.4 + i * 2)); });
    meteors(c, w, h, t * 0.6, 1);
  } },
  // The gas billows outward while the stars stay.
  nebula: { pics: { gas: ['nebula-gas'], stars: ['nebula-stars'] }, draw(c, w, h, t, p, memo) {
    const f = wrap(t / 36, 1);
    [f, wrap(f + 0.5, 1)].forEach((u, i) => { const z = 1 + 0.32 * u, a = smooth(0.1, 0.4, u) * smooth(0.9, 0.6, u), r = 0.05 * (u - 0.5); c.globalAlpha = i ? a : 1; c.save(); c.translate(w / 2, h / 2); c.rotate(r); c.scale(z * 1.06, z * 1.06); c.drawImage(p.gas, -w / 2, -h / 2, w, h); c.restore(); }); c.globalAlpha = 1;
    add(c, () => c.drawImage(p.stars, 0, 0, w, h)); twinkle(c, w, h, t, memo, 40, 3);
  } },
  // The planet turns and a moon goes around it.
  planet: { pics: { sky: ['planet-sky'], ring: ['planet-ring'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.sky, 0, 0, w, h); twinkle(c, w, h, t, memo, 36, 4);
    const r = h * 0.34, cx = w * 0.7, cy = h * 0.56, n = min(440, Math.ceil(r * 2.04)), TW = 720, TH = 200;
    const skin = once(memo, 'skin', () => { // the whole surface, laid out flat
      const f = new Float32Array(TW * TH);
      for (let y = 0; y < TH; y++) for (let x = 0; x < TW; x++) {
        const lat = y / TH * 2 - 1, at = (u) => clouds(u * 5, lat * 6, 8, 4), k = x / TW, bend = at(k) * (1 - k) + at(k + 1) * k;
        let v = clouds((lat + 0.13 * bend) * 5 + 3, 0.5, 12, 4) * 1.3 - 0.15 + 0.16 * (bend - 0.5);
        for (const [sx, sy, sr] of [[0.2, 0.32, 0.11], [0.62, -0.3, 0.07], [0.85, 0.12, 0.05]]) { const d = hypot((k - sx) * 6.3, (lat - sy) * 1.9) / sr / 2; if (d < 1) v += (0.55 + 0.25 * sin(d * 9)) * (1 - d) * (1 - d * 0.4); }
        f[y * TW + x] = v;
      }
      return f;
    });
    const ball = once(memo, 'ball', () => { // for each pixel of the disc: where on the surface it is and how much light it gets
      const cv = sheet(n, n), q = cv.getContext('2d'), img = q.createImageData(n, n), row = new Int32Array(n * n).fill(-1), lon = new Float32Array(n * n), sun = new Float32Array(n * n);
      for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) {
        const a = (x + 0.5 - n / 2) / (n / 2.04), b = (y + 0.5 - n / 2) / (n / 2.04), d = sqrt(a * a + b * b), i = y * n + x; if (d > 1.015) continue;
        const z = sqrt(max(0, 1 - d * d)), lat = max(-0.999, min(0.999, b * 0.94 - a * 0.34)), e = a * 0.94 + b * 0.34;
        row[i] = floor((lat + 1) / 2 * TH) * TW; lon[i] = (Math.atan2(e, z) / TAU + 1) * TW; sun[i] = 0.05 + 1.05 * max(0, min(1, -a * 0.62 - b * 0.45 + z * 0.65)); img.data[i * 4 + 3] = 255 * smooth(1.015, 0.985, d);
      }
      return { cv, q, img, row, lon, sun };
    });
    const { img, row, lon, sun } = ball, px = img.data, turn = wrap(-t * 0.018, 1) * TW, C = [[138, 75, 45], [217, 139, 78], [242, 207, 154], [176, 96, 60]];
    for (let i = 0; i < row.length; i++) {
      if (row[i] < 0) continue;
      const at = lon[i] + turn, x = floor(at), u = at - x, v = max(0, min(0.9999, skin[row[i] + x % TW] * (1 - u) + skin[row[i] + (x + 1) % TW] * u)) * 3, k = floor(v), m = v - k, s = sun[i], A = C[k], B = C[k + 1];
      px[i * 4] = (A[0] + (B[0] - A[0]) * m) * s; px[i * 4 + 1] = (A[1] + (B[1] - A[1]) * m) * s; px[i * 4 + 2] = (A[2] + (B[2] - A[2]) * m) * s;
    }
    ball.q.putImageData(img, 0, 0);
    const a = t * 0.22, mx = cx + cos(a) * r * 2.5 * 0.94 - sin(a) * r * 0.5 * 0.34, my = cy + cos(a) * r * 2.5 * 0.34 + sin(a) * r * 0.5 * 0.94, moon = () => { const m = h * 0.022, g = c.createRadialGradient(mx - m * 0.5, my - m * 0.4, 0, mx, my, m * 1.25); g.addColorStop(0, '#e8e4dc'); g.addColorStop(0.6, '#9c978f'); g.addColorStop(1, '#2a2933'); c.fillStyle = g; dot(c, mx, my, m); };
    if (sin(a) < 0) moon();
    c.drawImage(ball.cv, cx - r * 1.02, cy - r * 1.02, r * 2.04, r * 2.04); c.drawImage(p.ring, 0, 0, w, h);
    if (sin(a) >= 0) moon();
  } },
  // The same three curtains, waving.
  aurora: { pics: { sky: ['aurora-sky'], hills: ['aurora-hills'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.sky, 0, 0, w, h); twinkle(c, w, h, t, memo, 30, 6, 0.7);
    const strip = once(memo, 'strip', () => {
      const s = sheet(1, 224), q = s.getContext('2d'), C = [[77, 255, 176], [36, 201, 160], [122, 82, 224], [192, 72, 200]];
      for (let y = 0; y < 224; y++) { const u = 1 - y / 200, v = max(0, min(0.999, max(0, u) * 1.25)) * 3, k = floor(v), m = v - k; q.fillStyle = `rgba(${C[k].map((a, i) => round(a + (C[k + 1][i] - a) * m))},${smooth(-0.1, 0.06, u) * pow(1 - max(0, u), 1.7)})`; q.fillRect(0, y, 1, 1); }
      return s;
    });
    add(c, () => { for (let f = 0; f < 3; f++) { const step = max(1, round(w / 320)), n = Math.ceil(w / step), len = 0.34 - 0.04 * f; for (let i = 0; i < n; i++) {
      const q = (i + 0.5) * step / h, base = 0.3 + 0.13 * f + 0.32 * (clouds(q * 1.1 + f * 5 + t * 0.03, f + t * 0.045, 60 + f, 3) - 0.5);
      c.globalAlpha = min(1, (0.3 + 0.75 * clouds(q * 16 + f * 3 - t * 0.35, t * 0.3, 70 + f, 3)) * (1 - 0.22 * f)); c.drawImage(strip, i * step, (base - len) * h, step, len * 1.12 * h);
    } } });
    c.drawImage(p.hills, 0, 0, w, h);
  } },
  // Clouds pass and the sea glitters.
  sunset: { pics: { clear: ['sunset-clear'], clouds: ['sunset-clouds'] }, draw(c, w, h, t, p) {
    const sea = round(h * 0.7), m = h * 0.03, s = max(2, round(h / 260)); c.drawImage(p.clear, 0, 0, w, h);
    c.save(); c.beginPath(); c.rect(0, 0, w, sea); c.clip(); drift(c, p.clouds, w, h, t, 110, 0.3); c.restore();
    for (let y = sea; y < h; y += s) { const d = (y - sea) / (h - sea), k = 1 / (d + 0.18), dx = h * (0.0035 + 0.013 * d) * (sin(d * 26 * k * 0.5 + t * 1.5) + 0.6 * sin(d * 61 * k * 0.4 - t * 2.1)), n = min(s, h - y); c.drawImage(p.clear, 0, min(h - n, max(sea, y + sin(d * 40 + t * 1.7) * s * 1.4)), w, n, dx - m, y, w + 2 * m, n); }
    add(c, () => { for (let i = 0; i < 90; i++) { const q = t * (0.5 + 0.5 * R(i, 2)) + R(i), k = floor(q), f = wrap(q, 1), z = pow(R(k, i), 0.8), half = h * (0.03 + 0.1 * z), x = w / 2 + (R(k, i + 7) + R(k, i + 8) - 1) * half * 1.6, l = h * (0.006 + 0.03 * z) * (0.5 + R(i, 4)); c.fillStyle = `rgba(255,220,150,${0.75 * sin(f * Math.PI)})`; c.fillRect(x - l, sea + z * (h - sea), l * 2, max(1, h * 0.0012 + h * 0.002 * z)); } glow(c, w / 2, h * 0.58, h * (0.3 + 0.012 * sin(t * 0.9)), '255,190,110', 0.22 + 0.06 * sin(t * 0.9)); });
  } },
  // The rays sway and the ripples of light swim.
  ocean: { pics: { deep: ['ocean-deep'], rays: ['ocean-rays'], web: ['ocean-web'] }, draw(c, w, h, t, p) {
    c.drawImage(p.deep, 0, 0, w, h);
    add(c, () => {
      for (const k of [0, 1, 2]) { c.save(); c.translate(w * 0.35, -h * 0.45); c.rotate(0.05 * sin(t * (0.16 + k * 0.05) + k * 2.1)); c.scale(1.12, 1); c.globalAlpha = 0.42 + 0.2 * sin(t * 0.5 + k * 2.1); c.drawImage(p.rays, -w * 0.35, h * 0.37, w, h * 1.1); c.restore(); }
      const s = max(3, round(h / 130)); c.globalAlpha = 0.8;
      for (let y = 0; y < h * 0.8; y += s) c.drawImage(p.web, 0, y, w, s, -h * 0.04 + h * 0.018 * sin(y / h * 14 + t * 1.1) + h * 0.012 * sin(y / h * 31 - t * 0.8), y, w + h * 0.08, s);
    });
    for (let i = 0; i < 46; i++) { const f = wrap(R(i, 1) + t * (0.02 + 0.03 * R(i, 2)), 1), r = h * (0.0016 + 0.0055 * pow(R(i, 3), 3)), x = R(i) * w + sin(t * (0.7 + R(i, 4)) + i) * h * 0.012; c.fillStyle = `rgba(200,242,255,${0.45 * smooth(0, 0.1, f) * smooth(1, 0.85, f)})`; dot(c, x, h * (1.02 - f), r); }
    for (let i = 0; i < 9; i++) { // a small school of fish
      const x = wrap(t * h * 0.035 + (i % 3) * h * 0.05 + R(i) * h * 0.04, w * 1.6) - w * 0.25, y = h * (0.62 + 0.035 * (i / 3 | 0) + 0.02 * R(i, 1)) + sin(t * 0.8 + i) * h * 0.006, s = h * 0.011 * (0.8 + 0.5 * R(i, 2)), f = sin(t * 8 + i) * s * 0.3;
      c.fillStyle = 'rgba(4,38,72,.75)'; c.beginPath(); c.ellipse(x, y, s, s * 0.42, 0, 0, TAU); c.moveTo(x - s * 0.8, y); c.lineTo(x - s * 1.6, y - s * 0.45 + f); c.lineTo(x - s * 1.6, y + s * 0.45 + f); c.fill();
    }
  } },
  forest: { pics: land('forest', 5), draw(c, w, h, t, p) {
    glide(c, w, h, t, p, 5, (i) => {
      if (i < 0) { glow(c, w * 0.66, h * 0.22, h * (0.4 + 0.02 * sin(t * 0.6)), '255,240,190', 0.35 + 0.1 * sin(t * 0.6)); birds(c, w, h, t, 'rgba(70,100,90,.75)', 7); }
      if (i >= 0 && i < 4) for (let k = 0; k < 6; k++) glow(c, wrap(R(k, i) * w * 1.5 + t * h * (0.012 + 0.006 * i), w * 1.5) - w * 0.25, h * (0.55 + 0.13 * i), h * 0.2, '232,240,215', 0.3 - 0.03 * i); // mist
    });
  } },
  mountains: { pics: land('mountains', 5, { clouds: ['mountains-clouds'] }), draw(c, w, h, t, p) {
    glide(c, w, h, t, p, 5, (i) => {
      if (i < 0) { c.globalCompositeOperation = 'lighter'; drift(c, p.clouds, w, h, t, 80, 0.4); drift(c, p.clouds, w, h, t + 33, 80, 0.4); c.globalCompositeOperation = 'source-over'; }
      if (i === 1) birds(c, w, h * 1.4, t, 'rgba(35,45,85,.8)', 5);
      if (i === 2 || i === 3) for (let k = 0; k < 6; k++) glow(c, wrap(R(k, i) * w * 1.6 + t * h * 0.014 * (i - 1), w * 1.6) - w * 0.3, h * (0.72 + 0.12 * (i - 2)), h * 0.2, '214,205,226', 0.3);
    });
  } },
  // Sand blows over the dunes.
  desert: { pics: land('desert', 4), draw(c, w, h, t, p) {
    glide(c, w, h, t, p, 4, (i) => {
      if (i < 0) { glow(c, w * 0.24, h * 0.2, h * (0.26 + 0.02 * sin(t)), '255,246,214', 0.35 + 0.1 * sin(t)); return; }
      c.lineCap = 'round'; c.lineWidth = max(0.7, h * 0.0013 * (1 + i * 0.3)); c.strokeStyle = `rgba(255,232,186,${0.3 + 0.07 * i})`; c.beginPath();
      for (let k = 0; k < 34; k++) { const v = h * (0.16 + 0.12 * R(k, i)) * (1 + 0.25 * i), gust = 0.5 + 0.5 * sin(t * 0.35 + k * 0.2 + i), x = wrap(R(k, i + 3) * w + t * v, w * 1.2) - w * 0.1, y = h * (0.42 + 0.14 * i + 0.13 * R(k, i + 6)) + sin(x / h * 6 + k) * h * 0.012, l = h * 0.035 * gust; c.moveTo(x, y); c.lineTo(x + l, y - l * 0.08); }
      c.stroke();
    });
  } },
  snow: { pics: land('snow', 4), draw(c, w, h, t, p) {
    const flakes = (a, b) => { for (let i = a; i < b; i++) { const z = i / 440, r = h * (0.0018 + 0.0058 * z * z * z), x = wrap(R(i) * w + sin(t * (0.5 + R(i, 3)) + i) * h * 0.02 + t * h * 0.02 * (0.5 + z), w * 1.04) - w * 0.02, y = wrap(R(i, 1) * h + t * h * (0.03 + 0.1 * z), h * 1.03) - h * 0.015; dot(c, x, y, r); } };
    glide(c, w, h, t, p, 4, (i) => { c.fillStyle = 'rgba(255,255,255,.9)'; flakes([0, 170, 250, 320, 380][i + 1], [170, 250, 320, 380, 440][i + 1]); });
  } },
  // Windows go on and off.
  city: { pics: land('city', 3), draw(c, w, h, t, p, memo) {
    const list = once(memo, 'windows', () => [0, 1, 2].map((f) => {
      const out = [], bw = 0.05 + 0.022 * f, ww = 0.0082 + 0.002 * f, wh = 0.0135 + 0.003 * f;
      for (let b = floor(f * 0.37 / bw); b * bw - f * 0.37 < w * WIDE / h; b++) {
        const x0 = b * bw - f * 0.37, full = 0.72 - 0.34 * H(b, f, 170) * (1 - 0.16 * f) + 0.1 * f, thin = H(b, f, 171) > 0.6;
        if (H(b, f, 172) > 0.75) out.push([(x0 + bw / 2) * h, (full - 0.1 - (thin ? 0.035 : 0)) * h, 0, 0, b, 2]);
        for (let ix = 0; ix * ww < bw; ix++) {
          const l = (ix + 0.56) * ww; if (l - ww * 0.3 < 0.004 || l + ww * 0.3 > bw - 0.004) continue;
          const top = thin && l > bw * 0.25 && l < bw * 0.75 ? full - 0.035 : full;
          for (let iy = 1; top + iy * wh < 1; iy++) { const k = b * 977 + ix * 31 + iy * 7 + f; if (R(k, 5) < 0.16) out.push([(x0 + (ix + 0.3) * ww) * h, (top + (iy + 0.3) * wh) * h, 0.52 * ww * h, 0.5 * wh * h, k, H(ix + b * 31, iy + f * 97, 173) > 0.55 ? 1 : 0]); }
        }
      }
      return out;
    }));
    glide(c, w, h, t, p, 3, (i, shift) => {
      if (i < 0) { twinkle(c, w, h, t, memo, 34, 2, 0.4); meteors(c, w, h, t * 0.5, 1); return; }
      for (const [x, y, a, b, k, kind] of list[i]) {
        const X = x + shift; if (X < -20 || X > w) continue;
        if (kind === 2) { glow(c, X, y, h * 0.016, '255,70,70', max(0, sin(t * 2.2 + k)) * (0.4 + 0.3 * i)); continue; }
        const q = t / (5 + 14 * R(k, 1)) + R(k, 2) * 9, on = R(floor(q), k % 1000) > 0.5; if (!on) continue;
        c.globalAlpha = kind ? 1 : 0.35 + 0.3 * i; c.fillStyle = kind ? ['#4a3a72', '#241f4a', '#0c0e25'][i] : '#ffd98a'; c.fillRect(X - (kind ? 0.5 : 0), y - (kind ? 0.5 : 0), a + (kind ? 1 : 0), b + (kind ? 1 : 0));
      }
      c.globalAlpha = 1;
    });
  } },
  // The floor rushes by.
  synthwave: { pics: { plain: ['synthwave-plain'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.plain, 0, 0, w, h); twinkle(c, w, h, t, memo, 30, 8, 0.2);
    const hz = 0.6, y0 = h * hz, q = (n) => (hz - 0.012 + 0.55 / n) * h;
    c.save(); c.beginPath(); c.rect(0, y0, w, h - y0); c.clip();
    add(c, () => {
      for (const [wide, a] of [[h * 0.007, 0.16], [h * 0.0022, 0.8]]) {
        const g = c.createLinearGradient(0, y0, 0, h); g.addColorStop(0, `rgba(255,63,208,${a * 0.25})`); g.addColorStop(0.25, `rgba(255,63,208,${a})`); g.addColorStop(1, `rgba(255,63,208,${a})`); c.strokeStyle = g; c.lineWidth = max(0.8, wide); c.beginPath();
        const e = 1 - hz + 0.012, n = Math.ceil(w / h / 2 / 0.011 * 1.1); // the lines meet a little above the horizon
        for (let k = -min(90, n); k <= min(90, n); k++) { const x = k / 1.1; c.moveTo(w / 2 + x * 0.012 * h, y0); c.lineTo(w / 2 + x * e * h, h); }
        for (let i = 0; i < 24; i++) { const y = q(i + 1.3 - wrap(t * 1.1, 1)); if (y < h && y > y0) { c.moveTo(0, y); c.lineTo(w, y); } }
        c.stroke();
      }
    });
    c.restore(); add(c, () => { glow(c, w / 2, h * 0.4, h * (0.42 + 0.02 * sin(t * 1.4)), '255,80,160', 0.16 + 0.1 * sin(t * 1.4)); });
  } },
  // Heat moves through the cracks.
  lava: { pics: { cool: ['lava-cool'], hot: ['lava-hot'] }, draw(c, w, h, t, p, memo) {
    c.drawImage(p.cool, 0, 0, w, h);
    reveal(c, p.hot, w, h, memo, (q) => { for (let i = 0; i < 15; i++) glow(q, w * (0.5 + 0.6 * sin(t * (0.16 + 0.05 * R(i)) + i * 2.4)), h * (0.5 + 0.62 * cos(t * (0.19 + 0.06 * R(i, 1)) + i * 1.5)), h * (0.42 + 0.1 * sin(t * 0.9 + i)), '255,255,255', 0.95); }, 0.75);
    add(c, () => { for (let i = 0; i < 46; i++) { const f = wrap(R(i, 1) + t * (0.08 + 0.1 * R(i, 2)), 1), x = R(floor(R(i, 1) + t * (0.08 + 0.1 * R(i, 2))), i) * w + sin(t * 1.4 + i) * h * 0.02; glow(c, x, h * (R(i, 6) * 0.9 + 0.2 - f * 0.25), h * 0.0075, '255,170,70', sin(f * Math.PI)); } });
  } },
  // The lights float.
  bokeh: { pics: { plain: ['bokeh-plain'] }, draw(c, w, h, t, p) {
    c.drawImage(p.plain, 0, 0, w, h);
    const C = [[255, 200, 107], [255, 111, 168], [143, 123, 255], [87, 213, 255]];
    add(c, () => { for (let i = 0; i < 34; i++) {
      const r = (0.025 + 0.085 * pow(H(i, 1, 201), 1.6)) * h, x = wrap(H(i, 2, 201) * w + sin(t * (0.13 + 0.1 * R(i)) + i) * h * 0.09 - sin(i) * h * 0.09, w + 2 * r) , y = wrap(H(i, 3, 201) * h - (t - 40) * h * (0.006 + 0.012 * R(i, 1)) + r, h + 2 * r) - r;
      const v = H(i, 4, 201) * 3, k = min(2, floor(v)), rgb = C[k].map((a, j) => round(a + (C[k + 1][j] - a) * (v - k))), a = (0.2 + 0.4 * H(i, 5, 201)) * (0.75 + 0.35 * sin(t * (0.5 + R(i, 2)) + i * 2));
      c.fillStyle = `rgba(${rgb},${a * 0.68})`; dot(c, x, y, r); c.strokeStyle = `rgba(${rgb},${a * 0.45})`; c.lineWidth = r * 0.12; c.beginPath(); c.arc(x, y, r * 0.93, 0, TAU); c.stroke();
    } });
  } },
};
