// Animated backgrounds. Every scene is a function of time, so it never needs to remember or load anything.
// `base` is what lies under the moving part: a premade picture by name, or a CSS background.
export const TAU = Math.PI * 2, { sin, cos, abs, min, max, hypot, floor, pow } = Math;
export const wrap = (v, n) => ((v % n) + n) % n;
// The same number from 0 to 1 every time for the same i and k.
export const R = (i, k = 0) => { const v = sin(i * 127.1 + k * 311.7 + 17.3) * 43758.5453; return v - floor(v); };
export const dot = (c, x, y, r) => { c.beginPath(); c.arc(x, y, r, 0, TAU); c.fill(); };

// Soft glowing dots are drawn once per color and then stamped.
const glows = new Map();
export function glow(c, x, y, r, rgb, a = 1) {
  let g = glows.get(rgb);
  if (!g) {
    g = document.createElement('canvas'); g.width = g.height = 64;
    const q = g.getContext('2d'), f = q.createRadialGradient(32, 32, 0, 32, 32, 32);
    [[0, 1], [0.25, 0.6], [0.55, 0.18], [1, 0]].forEach(([p, o]) => f.addColorStop(p, `rgba(${rgb},${o})`));
    q.fillStyle = f; q.fillRect(0, 0, 64, 64); glows.set(rgb, g);
  }
  c.globalAlpha = max(0, min(1, a)); c.drawImage(g, x - r, y - r, r * 2, r * 2); c.globalAlpha = 1;
}
export function band(c, w, h, top, fill) { // everything under a line
  c.beginPath(); c.moveTo(0, h);
  for (let x = 0; x <= w + 1; x += w / 60) c.lineTo(x, top(x / w));
  c.lineTo(w, h); c.closePath(); c.fillStyle = fill; c.fill();
}

export function meteors(c, w, h, t, n) {
  for (let i = 0; i < n; i++) {
    const every = 5 + i * 2.3, k = floor(t / every + R(i, 5)), f = wrap(t / every + R(i, 5), 1) * every / 1.1;
    if (f > 1) continue;
    const x = (0.25 + 0.75 * R(k, i + 6)) * w - f * w * 0.35, y = R(k, i + 9) * h * 0.4 + f * h * 0.32, l = h * 0.2 * sin(f * Math.PI);
    const g = c.createLinearGradient(x, y, x + l * 1.1, y - l * 0.57); g.addColorStop(0, '#fff'); g.addColorStop(1, 'rgba(170,200,255,0)');
    c.strokeStyle = g; c.lineWidth = max(1, h / 420); c.lineCap = 'round'; c.beginPath(); c.moveTo(x, y); c.lineTo(x + l * 1.1, y - l * 0.57); c.stroke();
    glow(c, x, y, h * 0.018, '255,255,255', sin(f * Math.PI));
  }
}

export const SCENES = {
  a_warp: { name: 'Star flight', base: 'radial-gradient(circle at 50% 50%,#1b2350,#070a1a 70%)', draw(c, w, h, t) {
    const s = max(w, h) * 0.6, z = h / 900 + 0.35;
    c.lineCap = 'round';
    for (let i = 0; i < 260; i++) {
      const d = 1 - wrap(R(i) + t * 0.09, 1), a = R(i, 1) * TAU, r = 0.06 + R(i, 2) * 0.5, p = (e) => s * r * (1 / e - 0.9) * 0.5;
      const near = max(d, 0.03), x = p(near), y = p(min(1, near + 0.025));
      if (y > s * 1.3) continue;
      c.globalAlpha = min(1, (1 - d) * 1.6); c.lineWidth = z * (0.6 + (1 - d) * 2.2);
      c.strokeStyle = ['#ffffff', '#bcd2ff', '#ffe3c2'][i % 3];
      c.beginPath(); c.moveTo(w / 2 + cos(a) * y, h / 2 + sin(a) * y); c.lineTo(w / 2 + cos(a) * x, h / 2 + sin(a) * x + 0.01); c.stroke();
    }
    c.globalAlpha = 1;
  } },
  a_meteors: { name: 'Shooting stars', base: 'night', draw(c, w, h, t) {
    for (let i = 0; i < 70; i++) glow(c, R(i) * w, R(i, 1) * h * 0.75, h * (0.004 + 0.007 * R(i, 2)), '225,235,255', 0.5 + 0.5 * sin(t * (0.8 + 2 * R(i, 3)) + i));
    meteors(c, w, h, t, 4);
  } },
  a_aurora: { name: 'Northern lights', base: 'linear-gradient(#050a1f,#0b1f3a 55%,#123a4a)', draw(c, w, h, t) {
    for (let i = 0; i < 80; i++) { c.fillStyle = `rgba(255,255,255,${0.25 + 0.5 * R(i, 3)})`; dot(c, R(i) * w, R(i, 1) * h * 0.8, h * 0.0006 + h * 0.0014 * R(i, 2)); }
    c.globalCompositeOperation = 'lighter';
    [['64,255,170', 0.5, 0.36], ['60,190,255', 0.42, 0.3], ['190,90,255', 0.34, 0.26]].forEach(([rgb, y0, len], k) => {
      const g = c.createLinearGradient(0, 0, 0, 1); g.addColorStop(0, `rgba(${rgb},0)`); g.addColorStop(0.72, `rgba(${rgb},.55)`); g.addColorStop(1, `rgba(${rgb},0)`);
      c.fillStyle = g; const n = 110;
      for (let i = 0; i < n; i++) {
        const u = i / n, y = h * (y0 + 0.07 * sin(u * 5 + t * 0.25 + k * 2) + 0.045 * sin(u * 12 - t * 0.38 + k)), l = h * len * (0.75 + 0.35 * sin(u * 9 + t * 0.5 + k * 4));
        c.globalAlpha = 0.3 + 0.28 * sin(u * 23 + t * 0.9 + k * 3) + 0.14 * sin(u * 61 - t * 1.3);
        if (c.globalAlpha > 0.99) c.globalAlpha = 0;
        c.setTransform(1, 0, 0, l, u * w, y - l * 0.75); c.fillRect(0, 0, w / n + 1, 1);
      }
      c.setTransform(1, 0, 0, 1, 0, 0);
    });
    c.globalAlpha = 1; c.globalCompositeOperation = 'source-over';
    band(c, w, h, (u) => h * (0.86 - 0.05 * sin(u * 7 + 1) - 0.03 * sin(u * 17)), '#071521');
    band(c, w, h, (u) => h * (0.93 - 0.03 * sin(u * 9 + 4) - 0.012 * sin(u * 31)), '#040c14');
  } },
  a_snow: { name: 'Falling snow', base: 'mountains', draw(c, w, h, t) {
    c.fillStyle = '#fff';
    for (let i = 0; i < 230; i++) {
      const z = 0.25 + 0.75 * pow(R(i, 2), 2), x = wrap(R(i) * w + sin(t * (0.4 + R(i, 4)) + i) * h * 0.03 * z + t * h * 0.02 * z, w * 1.04) - w * 0.02, y = wrap(R(i, 1) * h + t * h * 0.13 * z, h * 1.04) - h * 0.02;
      c.globalAlpha = 0.35 + 0.6 * z; dot(c, x, y, h * 0.0062 * z);
    }
    c.globalAlpha = 1;
  } },
  a_rain: { name: 'City rain', base: 'city', draw(c, w, h, t) {
    c.fillStyle = 'rgba(8,14,32,.38)'; c.fillRect(0, 0, w, h); c.lineCap = 'round';
    for (let layer = 0; layer < 3; layer++) {
      const z = 0.45 + layer * 0.3; c.strokeStyle = `rgba(190,215,255,${0.16 + layer * 0.12})`; c.lineWidth = max(0.6, h * 0.0014 * z); c.beginPath();
      for (let i = 0; i < 90; i++) {
        const v = z * (1.1 + 0.3 * R(i, layer + 3)), y = wrap(R(i, layer) + t * v, 1.15) * h - h * 0.1, l = h * 0.06 * z, x = wrap(R(i, layer + 7) * w - y * 0.12, w);
        c.moveTo(x, y); c.lineTo(x - l * 0.12, y + l);
      }
      c.stroke();
    }
    for (let i = 0; i < 26; i++) {
      const p = t * 0.9 + R(i), f = wrap(p, 1), n = floor(p);
      c.strokeStyle = `rgba(200,225,255,${0.45 * (1 - f)})`; c.lineWidth = max(0.6, h * 0.0013); c.beginPath();
      c.ellipse(R(n, i) * w, h * (0.92 + 0.07 * R(n, i + 40)), h * 0.03 * f, h * 0.009 * f, 0, 0, TAU); c.stroke();
    }
  } },
  a_waves: { name: 'Rolling waves', base: 'linear-gradient(#ffd9a0,#ff9e7d 34%,#6d6aa8 60%)', draw(c, w, h, t) {
    glow(c, w * 0.68, h * 0.4, h * 0.36, '255,240,200', 0.85); c.fillStyle = '#fff3d2'; dot(c, w * 0.68, h * 0.4, h * 0.075);
    ['#4f6fb0', '#3b62a8', '#2b559b', '#1e468a', '#143673', '#0c2759'].forEach((col, k) => {
      const v = (k % 2 ? -1 : 1) * (0.25 + k * 0.07), a = h * (0.008 + k * 0.006), y = h * (0.47 + k * 0.085);
      const top = (u) => y + a * sin(u * (17 - k * 1.7) + t * v * 3 + k * 2) + a * 0.6 * sin(u * (29 - k * 2) - t * v * 2 + k);
      band(c, w, h, top, col);
      c.strokeStyle = `rgba(255,235,215,${0.34 - k * 0.04})`; c.lineWidth = max(0.7, h * 0.0022); c.beginPath();
      for (let x = 0; x <= w + 1; x += w / 60) c.lineTo(x, top(x / w));
      c.stroke();
    });
  } },
  a_lamp: { name: 'Lava lamp', base: 'linear-gradient(#2a0b45,#5a1248 60%,#8c1d3f)', draw(c, w, h, t) {
    for (let i = 0; i < 16; i++) {
      const r = h * (0.07 + 0.13 * R(i, 2)), v = 0.028 + 0.04 * R(i, 3), y = h * (0.5 + 0.62 * sin(t * v * 4 + R(i, 1) * TAU)), x = w * (0.04 + 0.92 * (i + 0.5) / 16) + sin(t * 0.21 + i * 2) * h * 0.09;
      const s = 1 + 0.12 * sin(t * 0.7 + i), g = c.createRadialGradient(x - r * 0.3, y - r * 0.4, r * 0.05, x, y, r * 1.1);
      g.addColorStop(0, ['#ffd27a', '#ff9ccb', '#ffb36b'][i % 3]); g.addColorStop(0.55, ['#ff6a3d', '#e8397d', '#ff4d5a'][i % 3]); g.addColorStop(1, ['#c22a4a', '#8e1f7a', '#a81c5c'][i % 3]);
      glow(c, x, y, r * 2, ['255,110,60', '235,60,140', '255,80,90'][i % 3], 0.4); c.fillStyle = g; c.beginPath(); c.ellipse(x, y, r / s, r * s, 0, 0, TAU); c.fill();
    }
  } },
  a_bubbles: { name: 'Bubbles', base: 'linear-gradient(#0fa3c7,#07628f 55%,#053a63)', draw(c, w, h, t) {
    c.globalCompositeOperation = 'lighter';
    for (let i = 0; i < 6; i++) {
      const x = w * (0.08 + i * 0.17) + sin(t * 0.18 + i * 2) * w * 0.04, a = 0.055 + 0.035 * sin(t * 0.5 + i * 1.7), g = c.createLinearGradient(0, 0, 0, h * 0.85);
      g.addColorStop(0, `rgba(200,250,255,${a * 2})`); g.addColorStop(1, 'rgba(200,250,255,0)'); c.fillStyle = g;
      c.beginPath(); c.moveTo(x, 0); c.lineTo(x + w * 0.05, 0); c.lineTo(x - w * 0.04, h * 0.85); c.lineTo(x - w * 0.17, h * 0.85); c.fill();
    }
    c.globalCompositeOperation = 'source-over';
    for (let i = 0; i < 55; i++) {
      const q = pow(R(i, 2), 3), r = h * (0.005 + 0.034 * q), y = h * 1.06 - wrap(R(i, 1) + t * (0.03 + 0.035 * R(i, 4)), 1) * h * 1.12, x = R(i) * w + sin(t * (0.6 + R(i, 5)) + i) * h * 0.018;
      c.fillStyle = 'rgba(200,245,255,.13)'; dot(c, x, y, r); c.strokeStyle = 'rgba(225,250,255,.6)'; c.lineWidth = max(0.6, r * 0.08); c.stroke();
      c.fillStyle = 'rgba(255,255,255,.8)'; dot(c, x - r * 0.38, y - r * 0.4, r * 0.17);
    }
  } },
  a_fireflies: { name: 'Fireflies', base: 'forest', draw(c, w, h, t) {
    c.fillStyle = 'rgba(3,10,20,.66)'; c.fillRect(0, 0, w, h);
    for (let i = 0; i < 48; i++) {
      const x = (R(i) + 0.05 * sin(t * 0.23 * (1 + R(i, 3)) + i) + 0.02 * sin(t * 0.7 + i * 3)) * w, y = (0.3 + 0.66 * R(i, 1) + 0.05 * cos(t * 0.31 * (1 + R(i, 4)) + i * 2)) * h, a = pow(max(0, sin(t * (0.5 + 0.8 * R(i, 5)) + i * 1.9)), 1.5);
      glow(c, x, y, h * 0.035, '190,255,90', a * 0.75); glow(c, x, y, h * 0.009, '250,255,200', a);
    }
  } },
  a_petals: { name: 'Cherry blossoms', base: 'linear-gradient(#cfe9ff,#ffe7f1 60%,#ffd0e2)', light: true, draw(c, w, h, t) {
    band(c, w, h, (u) => h * (0.8 - 0.09 * sin(u * 5 + 0.6)), '#f7bcd4'); band(c, w, h, (u) => h * (0.89 - 0.05 * sin(u * 7 + 3)), '#ee9dbf');
    for (let i = 0; i < 80; i++) {
      const z = 0.4 + 0.6 * R(i, 2), y = wrap(R(i, 1) * h + t * h * 0.055 * z, h * 1.1) - h * 0.05, x = wrap(R(i) * w + t * h * 0.045 * z + sin(t * 0.8 + i) * h * 0.03, w * 1.1) - w * 0.05, a = t * (0.5 + R(i, 3)) + i, f = 0.35 + 0.65 * abs(cos(t * 1.1 + i)), s = h * 0.014 * z;
      c.save(); c.translate(x, y); c.rotate(a); c.scale(s, s * f); c.fillStyle = ['#ff9ec4', '#ffb9d5', '#f77fb0'][i % 3];
      c.beginPath(); c.moveTo(0, 1.1); c.bezierCurveTo(-1.2, 0.4, -0.9, -1, -0.2, -1); c.lineTo(0, -0.72); c.lineTo(0.2, -1); c.bezierCurveTo(0.9, -1, 1.2, 0.4, 0, 1.1); c.fill(); c.restore();
    }
  } },
  a_code: { name: 'Falling code', base: '#020a06', draw(c, w, h, t) {
    const s = max(9, h / 42), n = Math.ceil(w / s), rows = Math.ceil(h / s) + 1;
    c.font = `600 ${s * 0.92}px Consolas,"Cascadia Mono",monospace`; c.textAlign = 'center'; c.textBaseline = 'top';
    for (let i = 0; i < n; i++) {
      const len = 9 + floor(R(i, 1) * 16), at = floor(wrap(R(i, 2) * 90 + t * (4 + 7 * R(i, 3)), rows + len + 8));
      for (let j = 0; j < len; j++) {
        const y = at - j; if (y < 0 || y >= rows) continue;
        const ch = '01{}<>+=;/*#ABCDEF$%&?'[floor(R(i * 97 + y, floor(t * 0.7 + R(y, i) * 5)) * 22)];
        c.fillStyle = j ? `rgba(40,230,120,${0.85 * (1 - j / len)})` : '#d6ffe6'; c.fillText(ch, (i + 0.5) * s, y * s);
      }
    }
  } },
  a_drive: { name: 'Neon drive', base: 'linear-gradient(#12062e,#4a1168 34%,#ff4f8b 55%,#0b0420 55.2%)', draw(c, w, h, t) {
    const y0 = h * 0.55, r = h * 0.2, g = c.createLinearGradient(0, y0 - r * 1.7, 0, y0);
    glow(c, w / 2, y0 - r * 0.6, r * 2.3, '255,90,160', 0.6);
    c.save(); c.beginPath(); c.rect(0, 0, w, y0); c.clip(); g.addColorStop(0, '#ffe66b'); g.addColorStop(1, '#ff3d8f'); c.fillStyle = g; dot(c, w / 2, y0 - r * 0.7, r);
    c.fillStyle = '#7a1c74'; for (let i = 0; i < 7; i++) { const f = wrap(i / 7 + t * 0.03, 1); c.fillRect(w / 2 - r, y0 - r * 0.85 + f * r * 0.85, r * 2, r * 0.075 * f); }
    c.restore();
    for (let i = 0; i < 50; i++) { c.fillStyle = `rgba(255,255,255,${0.3 + 0.4 * sin(t + i * 2)})`; dot(c, R(i) * w, R(i, 1) * h * 0.33, h * 0.0016); }
    band(c, w, y0, (u) => y0 - h * 0.13 * abs(sin(u * 9 + 1)) * pow(abs(u - 0.5) * 2, 1.4) - h * 0.05 * abs(sin(u * 23)) * abs(u - 0.5), '#1a0838');
    c.strokeStyle = 'rgba(64,230,255,.75)'; c.lineWidth = max(0.7, h * 0.0018); c.beginPath();
    for (let i = -24; i <= 24; i++) { c.moveTo(w / 2 + i * w * 0.028, y0); c.lineTo(w / 2 + i * w * 0.24, h); }
    for (let i = 0; i < 16; i++) { const z = i + 1 - wrap(t * 0.9, 1), y = y0 + (h - y0) / max(0.4, z) * 0.9; if (y < h) { c.moveTo(0, y); c.lineTo(w, y); } }
    c.stroke(); c.fillStyle = 'rgba(64,230,255,.9)'; c.fillRect(0, y0 - h * 0.0015, w, h * 0.003);
  } },
  a_sky: { name: 'Drifting clouds', base: 'linear-gradient(#4d9fe8,#a9d8fb 70%,#e4f4ff)', light: true, draw(c, w, h, t) {
    glow(c, w * 0.82, h * 0.18, h * 0.32, '255,250,210', 0.9);
    for (let i = 0; i < 11; i++) {
      const z = 0.45 + i * 0.07, x = wrap(R(i) * w * 1.6 + t * h * 0.016 * z, w + h * 0.9) - h * 0.45, y = h * (0.1 + 0.72 * R(i, 1)), s = h * 0.13 * z;
      for (let j = 0; j < 13; j++) { const u = (j / 12 - 0.5) * 2, b = 1 - u * u; glow(c, x + u * s * 2.2 + sin(t * 0.12 + j) * s * 0.06, y - R(i, j + 5) * s * 0.7 * b, s * (0.65 + 0.75 * b), '255,255,255', 0.72); }
    }
  } },
  a_embers: { name: 'Campfire embers', base: 'radial-gradient(ellipse at 50% 112%,#d8501a,#5a1a10 38%,#140a0c 75%)', draw(c, w, h, t) {
    c.globalCompositeOperation = 'lighter';
    for (let i = 0; i < 9; i++) glow(c, w * (0.18 + i * 0.08), h * (1.04 - 0.04 * sin(t * 2.1 + i)), h * (0.24 + 0.05 * sin(t * (2.5 + R(i) * 2) + i * 3)), '255,110,30', 0.32);
    for (let i = 0; i < 130; i++) {
      const f = wrap(R(i, 1) + t * (0.05 + 0.09 * R(i, 2)), 1), x = w * (0.5 + (R(i) - 0.5) * (0.6 + 0.7 * f)) + sin(t * (1 + R(i, 3)) + i * 5 + f * 6) * h * 0.035, a = (1 - f) * (0.65 + 0.35 * sin(t * 7 + i));
      glow(c, x, h * (1.03 - f * 1.05), h * (0.006 + 0.012 * R(i, 4)), f < 0.35 ? '255,215,120' : '255,120,40', a);
    }
    c.globalCompositeOperation = 'source-over';
  } },
  a_web: { name: 'Connected dots', base: 'linear-gradient(135deg,#0d1b33,#15314f)', draw(c, w, h, t) {
    const n = 64, q = [], far = hypot(w, h) * 0.12;
    for (let i = 0; i < n; i++) q.push([(R(i) + 0.07 * sin(t * 0.17 * (1 + R(i, 2)) + i)) * w, (R(i, 1) + 0.09 * cos(t * 0.14 * (1 + R(i, 3)) + i * 2)) * h]);
    c.lineWidth = max(0.6, h * 0.0014); c.strokeStyle = '#6fc3ff';
    for (let i = 0; i < n; i++) for (let j = 0; j < i; j++) { const d = hypot(q[i][0] - q[j][0], q[i][1] - q[j][1]); if (d < far) { c.globalAlpha = 0.6 * (1 - d / far); c.beginPath(); c.moveTo(...q[i]); c.lineTo(...q[j]); c.stroke(); } }
    c.globalAlpha = 1; q.forEach(([x, y], i) => { glow(c, x, y, h * 0.014, '120,200,255', 0.7); c.fillStyle = '#d9f0ff'; dot(c, x, y, h * (0.002 + 0.0016 * R(i, 4))); });
  } },
  a_flow: { name: 'Color flow', base: '#3d2c8d', draw(c, w, h, t) {
    ['255,80,140', '60,140,255', '255,170,60', '120,70,255', '40,220,190', '230,60,220'].forEach((rgb, i) => glow(c, w * (0.5 + 0.48 * sin(t * (0.11 + i * 0.017) + i * 2.1)), h * (0.5 + 0.48 * cos(t * (0.13 + i * 0.013) + i * 1.4)), max(w, h) * 0.62, rgb, 0.85));
  } },
  a_fireworks: { name: 'Fireworks', base: 'linear-gradient(#060818,#141a3c 75%,#2a2550)', draw(c, w, h, t) {
    c.globalCompositeOperation = 'lighter';
    for (let i = 0; i < 6; i++) {
      const every = 3.6 + i * 0.35, p = t / every + i / 6, n = floor(p), f = wrap(p, 1) * every, x = w * (0.1 + 0.8 * R(n, i)), y = h * (0.15 + 0.35 * R(n, i + 9)), rgb = ['255,110,120', '110,200,255', '255,215,110', '150,255,160', '215,140,255'][floor(R(n, i + 20) * 5)];
      if (f < 0.9) { const u = f / 0.9; for (let j = 0; j < 6; j++) glow(c, x, h - (h - y) * (1 - (1 - u) * (1 - u)) + j * h * 0.012, h * 0.013, '255,225,170', (1 - u * 0.6) * (1 - j / 6)); continue; }
      const u = (f - 0.9) / 2.2; if (u > 1) continue;
      glow(c, x, y, h * 0.3, rgb, max(0, 0.6 - u * 4));
      for (let j = 0; j < 64; j++) {
        const a = j / 64 * TAU + R(n, i), v = h * 0.25 * (j % 2 ? 1 : 0.62) * (0.9 + 0.2 * R(j, n));
        for (let k = 0; k < 3; k++) { const e = max(0, u - k * 0.03), d = 1 - pow(1 - e, 3); glow(c, x + cos(a) * v * d, y + sin(a) * v * d + h * 0.13 * e * e, h * 0.018 * (1 - k * 0.2), rgb, 1.3 * (1 - u * u) * (1 - k * 0.3) * (u > 0.6 ? 0.6 + 0.4 * sin(t * 30 + j * 3) : 1)); }
      }
    }
    c.globalCompositeOperation = 'source-over';
  } },
};

// ---- one clock moves everything ----
// It runs at 30 pictures a second, slower when you are in another program, and not at all when the window
// is hidden or a script is running in the background.
const FAST = 1000 / 30, SLOW = 1000 / 8, movers = new Set();
let going = 0, last = 0, time = 40, speed = 1, busy = () => false;
export const motion = {
  get time() { return time; },
  // mover(time) draws one picture; the returned function removes it.
  add(mover) { movers.add(mover); mover(time); this.wake(); return () => movers.delete(mover); },
  speed(v) { speed = v; this.wake(); },
  busy(f) { busy = f; },
  // refresh draws one picture even when everything holds still, for when something was opened or resized.
  refresh() { for (const m of movers) m(time); },
  wake() { if (!going && movers.size && speed > 0 && !document.hidden) { last = performance.now(); going = requestAnimationFrame(tick); } },
};
function tick(now) {
  going = 0;
  if (!movers.size || !speed || document.hidden) return;
  const away = !document.hasFocus(), gap = now - last;
  if (away && busy()) { setTimeout(() => motion.wake(), 400); return; }
  if (gap >= (away ? SLOW : FAST) - 3) {
    last = now; time += min(gap, 200) / 1000 * speed;
    for (const m of movers) m(time);
  }
  going = requestAnimationFrame(tick);
}
addEventListener('resize', () => { motion.refresh(); setTimeout(() => motion.refresh(), 500); });
document.addEventListener('visibilitychange', () => motion.wake());

// play shows a scene on a canvas until the returned function is called.
// Some scenes are put together from pictures that the app paints. url(name, w, h) says where to get one.
export function play(canvas, scene, size, url) {
  const c = canvas.getContext('2d');
  let slow = 0, shrink = 1, pics = null, memo = {}, want = '', since = 0, gone = false;
  if (scene.pics) canvas.style.opacity = 0; // it fades in once its pictures are here
  const load = async (w, h) => {
    const key = want, made = {};
    const wait = Object.entries(scene.pics).map(async ([k, [name, wide = 1]]) => { const i = new Image(); i.src = url(name, Math.min(2560, Math.round(w * wide)), h); made[k] = i; await i.decode(); });
    try { await Promise.all(wait); } catch { return; } // the still picture underneath stays
    if (gone || key !== want) return;
    pics = made; memo = {}; canvas.width = w; canvas.height = h; canvas.style.opacity = 1; frame(motion.time);
  };
  const frame = (t) => {
    const [w, h] = size().map((v) => max(1, Math.round(v * shrink))), now = performance.now();
    if (w < 2 || h < 2) return;
    if (canvas.width !== w || canvas.height !== h || (scene.pics && !want)) {
      if (!scene.pics) { canvas.width = w; canvas.height = h; memo = {}; } else if (want !== w + 'x' + h) {
        if (!want || now - since > 400) { want = w + 'x' + h; load(w, h); } // not at every step while the window is being resized
      }
    } else since = now;
    if (scene.pics && !pics) return;
    c.clearRect(0, 0, canvas.width, canvas.height); scene.draw(c, canvas.width, canvas.height, t, pics, memo);
    // On a slow computer it uses fewer pixels rather than holding up the editor.
    slow = slow * 0.9 + (performance.now() - now) * 0.1;
    if (slow > 9 && shrink > 0.4) { shrink *= 0.75; slow = 0; }
  };
  const stop = motion.add(frame);
  return () => { gone = true; stop(); };
}
