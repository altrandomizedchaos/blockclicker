// Animated block skins. The blocks keep their shape and text; only what they are filled or outlined with moves.
import { motion } from './motion.js';

const NS = 'http://www.w3.org/2000/svg';
const svg = (tag, attrs = {}, ...kids) => { const n = document.createElementNS(NS, tag); for (const k in attrs) n.setAttribute(k, attrs[k]); n.append(...kids); return n; };
const rgb = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
const mix = (a, b, t) => { const x = rgb(a), y = rgb(b); return '#' + x.map((v, i) => Math.round(v + (y[i] - v) * t).toString(16).padStart(2, '0')).join(''); };
const dark = (c, t) => mix(c, '#000000', t), pale = (c, t) => mix(c, '#ffffff', t);

const flow = (id, len, stops, tilt = 0.5) => svg('linearGradient', { id, gradientUnits: 'userSpaceOnUse', x1: 0, y1: 0, x2: len, y2: len * tilt, spreadMethod: 'repeat' }, ...stops.map(([offset, color]) => svg('stop', { offset, 'stop-color': color })));
const tile = (id, w, h, ...kids) => svg('pattern', { id, patternUnits: 'userSpaceOnUse', width: w, height: h }, ...kids);
const slide = (n, x, y = 0, more = '') => n.setAttribute(n.tagName === 'pattern' ? 'patternTransform' : 'gradientTransform', `translate(${x.toFixed(1)} ${y.toFixed(1)}) ${more}`);
const wave = (w, y, a) => `M0 ${y}Q${w / 4} ${y - a} ${w / 2} ${y}T${w} ${y}V80H0Z`;

// paint(id, color, i) makes the filling for one kind of block. move(node, time, i) moves it.
// edge(id, color, i) makes a moving outline instead. css is added for the blocks.
// colors(c, i) are the flat colors that everything else on the block uses. line(time) can move the outline.
const keep = (c) => [c, dark(c, 0.18), dark(c, 0.25)];
export const ALIVE = {
  // Moving versions of the normal skins. looks.js gives them the colors of the originals.
  m_classic: { name: 'Classic', paint: (id, c) => flow(id, 260, [[0, dark(c, 0.07)], [0.5, pale(c, 0.13)], [1, dark(c, 0.07)]], 0.9), move: (n, t) => slide(n, (t * 32) % 260, ((t * 32) % 260) * 0.9) },
  m_pastel: { name: 'Pastel', paint: (id, c) => { const p = pale(c, 0.62); return flow(id, 340, [[0, p], [0.25, mix(p, '#ffd6ec', 0.55)], [0.5, p], [0.75, mix(p, '#cdf3ff', 0.6)], [1, p]], 0.4); }, move: (n, t, i) => slide(n, (t * 28 + i * 30) % 340, ((t * 28 + i * 30) % 340) * 0.4) },
  m_neon: { name: 'Neon', edge: (id, c) => flow(id, 240, [[0, pale(c, 0.12)], [0.36, pale(c, 0.3)], [0.5, '#ffffff'], [0.64, pale(c, 0.3)], [1, pale(c, 0.12)]], 0.35), move: (n, t) => slide(n, (t * 95) % 240, ((t * 95) % 240) * 0.35), css: 'stroke-width:2.6px' },
  m_glass: { name: 'Glass', paint: (id, c) => { const g = pale(c, 0.08), s = pale(c, 0.27); return flow(id, 300, [[0, g], [0.4, g], [0.43, s], [0.49, s], [0.5, g], [0.53, g], [0.54, s], [0.56, s], [0.57, g], [1, g]], 0.6); }, move: (n, t, i) => slide(n, (t * 46 + i * 40) % 300, ((t * 46 + i * 40) % 300) * 0.6), css: 'fill-opacity:.72;stroke-width:1.5px' },
  m_comic: { name: 'Comic', paint: (id, c) => tile(id, 12, 12, svg('rect', { width: 12, height: 12, fill: pale(c, 0.12) }), ...[[3, 3], [9, 9]].map(([cx, cy]) => svg('circle', { cx, cy, r: 2.1, fill: dark(c, 0.12) }))), move: (n, t) => { slide(n, (t * 9) % 12, (t * 9) % 12); for (const s of n.querySelectorAll('circle')) s.setAttribute('r', (2.1 + 0.8 * Math.sin(t * 2.2)).toFixed(2)); }, css: 'stroke-width:2.6px;stroke-linejoin:round' },
  // Drawn again a few times a second, like a hand-drawn cartoon. Every kind of block needs its own shade of white to be told apart.
  m_paper: { name: 'Paper', colors: (c) => [mix('#fffdf6', c, 0.04), mix(c, '#fffdf6', 0.82), c], paint: (id, c) => tile(id, 90, 60, svg('rect', { width: 90, height: 60, fill: '#fffdf6' }), ...[0, 1, 2, 3, 4, 5, 6, 7].map((k) => svg('path', { d: `M${k * 11 + 2} 0q3 15 -1 30t2 30`, stroke: mix('#fffdf6', c, 0.3), 'stroke-width': 2.4, fill: 'none' }))), move: (n, t) => { const k = Math.floor(t * 5) % 4; slide(n, [0, 31, 57, 12][k], [0, 17, 6, 41][k], `rotate(${[24, 27, 22, 25][k]})`); }, css: 'stroke-width:2px' },
  m_ink: { name: 'Ink', paint: (id, c, i) => { const g = mix('#2a3040', '#6a7488', (i % 6) / 5); return tile(id, 160, 90, svg('rect', { width: 160, height: 90, fill: g }), ...[[-80, 26, 0.3], [0, 26, 0.3], [80, 26, 0.3], [160, 26, 0.3], [-60, 66, 0.16], [40, 66, 0.16], [140, 66, 0.16]].map(([x, y, a], k) => svg('path', { d: `M${x} ${y}c20 -${24 + k % 2 * 8} 50 -10 62 2s-14 26 -34 20s-40 2 -28 -22Z`, fill: k < 4 ? '#0b0e16' : '#ffffff', opacity: a }))); }, move: (n, t, i) => slide(n, (t * 15 + i * 23) % 160, 7 * Math.sin(t * 0.7 + i)) },
  shine: { name: 'Shine', colors: keep, paint: (id, c) => flow(id, 420, [[0, c], [0.38, c], [0.47, pale(c, 0.34)], [0.53, pale(c, 0.34)], [0.62, c], [1, c]]), move: (n, t) => slide(n, (t * 130) % 420) },
  rainbow: { name: 'Rainbow', colors: (c) => [c, dark(c, 0.35), dark(c, 0.5)], paint: (id) => flow(id, 520, ['#c62f4b', '#b85a10', '#7d7a0c', '#1e8a45', '#127f95', '#3a62d0', '#8a45cc', '#c62f4b'].map((k, i) => [i / 7, k]), 0.25), move: (n, t, i) => slide(n, (t * 70 + i * 45) % 520) },
  stripes: { name: 'Candy stripes', colors: keep, paint: (id, c) => tile(id, 28, 28, svg('rect', { width: 28, height: 28, fill: c }), svg('rect', { width: 14, height: 28, fill: dark(c, 0.16) })), move: (n, t) => slide(n, (t * 18) % 28 * 1.41421, 0, 'rotate(45)') },
  water: { name: 'Water', colors: keep, paint: (id, c) => tile(id, 80, 48, svg('rect', { width: 80, height: 48, fill: c }), svg('path', { d: wave(80, 17, 12), fill: dark(c, 0.12) }), svg('path', { d: wave(80, 33, 9), fill: dark(c, 0.24) })), move: (n, t, i) => slide(n, (t * 26 + i * 13) % 80, 3 * Math.sin(t * 1.3 + i)) },
  molten: { name: 'Molten', colors: (c) => [mix(c, '#7a1206', 0.45), dark(mix(c, '#7a1206', 0.45), 0.25), '#ffb347'], paint: (id, c) => { const m = mix(c, '#7a1206', 0.45); return flow(id, 300, [[0, m], [0.3, mix(m, '#d9480f', 0.55)], [0.5, dark(m, 0.3)], [0.75, mix(m, '#c2570c', 0.7)], [1, m]], 0.8); }, move: (n, t, i) => slide(n, (t * 34) % 300, 14 * Math.sin(t * 0.8 + i)) },
  galaxy: { name: 'Galaxy', colors: (c) => [dark(c, 0.62), dark(c, 0.45), pale(c, 0.25)], paint: (id, c) => {
    const p = tile(id, 130, 90, svg('rect', { width: 130, height: 90, fill: dark(c, 0.62) }));
    for (let i = 0; i < 17; i++) p.append(svg('circle', { cx: (i * 47 + 9) % 126 + 2, cy: (i * 29 + 5) % 86 + 2, r: [0.8, 1.1, 1.7][i % 3], fill: i % 4 ? '#ffffff' : pale(c, 0.6) }));
    return p;
  }, move: (n, t, k) => { slide(n, (t * 9) % 130, 0); const s = n.children; for (let i = 1; i < s.length; i++) s[i].setAttribute('opacity', (0.45 + 0.4 * Math.sin(t * (1.2 + i % 5 * 0.5) + i * 2 + k)).toFixed(2)); } },
  pulse: { name: 'Neon pulse', colors: (c) => [mix(c, '#0a0d18', 0.8), mix(c, '#0a0d18', 0.66), pale(c, 0.3)], line: (t) => ({ 'stroke-width': (2.1 + 1.3 * Math.sin(t * 2.6)).toFixed(2) + 'px', 'stroke-opacity': (0.78 + 0.22 * Math.sin(t * 2.6)).toFixed(2) }) },
  lights: { name: 'Running lights', colors: (c) => [dark(c, 0.3), dark(c, 0.45), '#ffe08a'], line: (t) => ({ 'stroke-width': '3px', 'stroke-linecap': 'round', 'stroke-dasharray': '1 9', 'stroke-dashoffset': (-(t * 16) % 10).toFixed(1) }) },
  breathe: { name: 'Breathing', colors: keep, paint: (id, c) => { const g = flow(id, 10, [[0, c], [1, c]]); g.colors = [dark(c, 0.22), pale(c, 0.1)]; return g; }, move: (n, t, i) => { const c = mix(n.colors[0], n.colors[1], 0.5 + 0.5 * Math.sin(t * 1.6 + i * 0.5)); for (const s of n.children) s.setAttribute('stop-color', c); } },
};

const ref = (skin, i) => `alive-${skin}-${i}`;
const defs = svg('defs'), holder = svg('svg', { width: 0, height: 0, 'aria-hidden': 'true', style: 'position:absolute' }, defs), sheet = document.createElement('style');
document.body.append(holder); document.head.append(sheet);

// build makes the fillings of one skin and returns what moves them.
function build(skin, colors) {
  const s = ALIVE[skin];
  if (!s.paint && !s.edge) return { nodes: [], move() {} };
  const nodes = colors.map((c, i) => (s.paint || s.edge)(ref(skin, i), c, i));
  defs.append(...nodes);
  return { nodes, move: (t) => nodes.forEach((n, i) => s.move(n, t, i)) };
}

let stop = null, now = '';
// wear puts an animated skin on every block, or takes it off when skin is not an animated one.
export function wear(skin, colors, still) {
  if (now === skin) return;
  now = skin;
  if (stop) { stop(); stop = null; }
  sheet.textContent = '';
  const s = ALIVE[skin];
  if (!s) return;
  const made = build(skin, colors), own = ':not(.blocklyInsertionMarker)>.blocklyPath';
  const outlined = `.blocklyDraggable:not(.blocklyInsertionMarker):not(.blocklyShadow)>.blocklyPath{}`; // not the small boxes people type in
  sheet.textContent = colors.map((c, i) => (s.paint || s.edge ? `.blocklyDraggable${own}[fill="${s.colors(c, i)[0]}"]{${s.paint ? 'fill' : 'stroke'}:url(#${ref(skin, i)})}` : '')).join('') + (s.css ? `.blocklyDraggable${own}{${s.css}}` : '') + (s.line ? outlined : '');
  const line = s.line && sheet.sheet.cssRules[sheet.sheet.cssRules.length - 1].style;
  const off = motion.add((t) => {
    if (still()) return; // blocks hold still while one is being dragged, so dragging stays smooth
    made.move(t);
    if (line) for (const [k, v] of Object.entries(s.line(t))) line.setProperty(k, v);
  });
  stop = () => { off(); made.nodes.forEach((n) => n.remove()); };
}

// sample is a small moving picture of a skin. Its second part stops it.
export function sample(skin, colors) {
  const s = ALIVE[skin], id = (i) => `${ref(skin, i)}-s`, pic = svg('svg', { viewBox: '0 0 96 26', class: 'chips live', 'aria-hidden': 'true' });
  const inks = s.paint || s.edge ? colors.map((c, i) => (s.paint || s.edge)(id(i), c, i)) : [];
  pic.append(svg('defs', {}, ...inks));
  const shapes = colors.map((c, i) => { const [fill, , stroke] = s.colors(c, i * 2); return svg('rect', { x: 4 + i * 31, y: 4, width: 26, height: 18, rx: 4, fill: s.paint ? `url(#${id(i)})` : fill, stroke: s.edge ? `url(#${id(i)})` : stroke, 'stroke-width': s.edge ? 2.4 : 1.5 }); });
  pic.append(...shapes);
  return [pic, motion.add((t) => { inks.forEach((n, i) => s.move(n, t, i)); if (s.line) for (const r of shapes) for (const [k, v] of Object.entries(s.line(t))) r.style.setProperty(k, v); })];
}
