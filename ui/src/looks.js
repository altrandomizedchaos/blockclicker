// Skins change only how blocks look. Backgrounds sit behind them.
import { Blockly } from './blocks.js';

const BASE = { events: '#d99a00', mouse: '#2f7de1', keys: '#8a55d7', control: '#e07a1f', sensing: '#1f93a8', ops: '#3f9b46', vars: '#d9572b', lists: '#a8443a', screen: '#566480', looks: '#87761a', sound: '#c43f85' };
const rgb = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
const mix = (a, b, t) => { const x = rgb(a), y = rgb(b); return '#' + x.map((v, i) => Math.round(v + (y[i] - v) * t).toString(16).padStart(2, '0')).join(''); };

// Each skin turns a category color into fill, shadow-block fill and outline.
export const SKINS = {
  classic: { name: 'Classic', make: (c) => [c, mix(c, '#000000', 0.18), mix(c, '#000000', 0.25)] },
  pastel: { name: 'Pastel', make: (c) => [mix(c, '#ffffff', 0.62), mix(c, '#ffffff', 0.78), mix(c, '#ffffff', 0.25)] },
  neon: { name: 'Neon', make: (c) => [mix(c, '#0a0d18', 0.8), mix(c, '#0a0d18', 0.66), mix(c, '#ffffff', 0.3)] },
  glass: { name: 'Glass', make: (c) => [mix(c, '#ffffff', 0.08), mix(c, '#000000', 0.1), mix(c, '#ffffff', 0.55)] },
  comic: { name: 'Comic', make: (c) => [mix(c, '#ffffff', 0.12), mix(c, '#000000', 0.12), '#14161f'] },
  paper: { name: 'Paper', make: (c) => ['#fffdf6', mix(c, '#fffdf6', 0.82), c] },
  ink: { name: 'Ink', make: (c, i) => { const g = mix('#2a3040', '#6a7488', (i % 6) / 5); return [g, mix(g, '#000000', 0.25), mix(g, '#ffffff', 0.35)]; } },
};

export function theme(skin) {
  const s = SKINS[skin] || SKINS.classic, blockStyles = {}, categoryStyles = {};
  Object.entries(BASE).forEach(([k, c], i) => {
    const [colourPrimary, colourSecondary, colourTertiary] = s.make(c, i);
    blockStyles[k + '_blocks'] = { colourPrimary, colourSecondary, colourTertiary, hat: k === 'events' ? 'cap' : '' };
    categoryStyles[k + '_cat'] = { colour: skin === 'neon' || skin === 'paper' ? colourTertiary : colourPrimary };
  });
  blockStyles.math_blocks = blockStyles.text_blocks = blockStyles.ops_blocks;
  blockStyles.variable_blocks = blockStyles.vars_blocks;
  return Blockly.Theme.defineTheme('bc_' + skin, {
    base: Blockly.Themes.Zelos, name: 'bc_' + skin, blockStyles, categoryStyles,
    fontStyle: { family: '"Segoe UI",system-ui,sans-serif', weight: '600', size: 11 },
  });
}

export const swatch = (skin) => ['mouse', 'control', 'keys'].map((k, i) => { const [fill, , line] = SKINS[skin].make(BASE[k], i * 2); return { fill, line }; });

const svg = (w, h, body) => `url("data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" preserveAspectRatio="none">${body}</svg>`)}")`;
function stars() {
  let v = 7, s = '';
  for (let i = 0; i < 90; i++) { v = (Math.imul(v, 1664525) + 1013904223) >>> 0; s += `<circle cx="${(v >>> 8) % 600}" cy="${(v >>> 20) % 400}" r="${0.6 + (v >>> 30) / 2.5}" fill="#fff" opacity="${(0.3 + (v >>> 28) / 26).toFixed(2)}"/>`; }
  return svg(600, 400, s);
}
const waves = (c, amp) => svg(1200, 600, [0, 1, 2].map((i) => {
  let d = 'M0 600';
  for (let x = 0; x <= 1200; x += 20) d += `L${x} ${(600 * (0.5 + 0.17 * i + amp * Math.sin((x / 1200) * Math.PI * (3 + 2 * i) + i * 1.7))).toFixed(1)}`;
  return `<path d="${d}L1200 600Z" fill="${c}" opacity=".28"/>`;
}).join(''));

export const BACKDROPS = {
  dots: { name: 'Dots', css: 'radial-gradient(#c3cad8 1.2px,transparent 1.4px) 0 0/24px 24px,#ffffff' },
  grid: { name: 'Blueprint', dark: true, css: 'linear-gradient(#ffffff26 1px,transparent 1px) 0 0/24px 24px,linear-gradient(90deg,#ffffff26 1px,transparent 1px) 0 0/24px 24px,linear-gradient(#1b4b8f,#163d75)' },
  night: { name: 'Night sky', dark: true, css: `${stars()} 0 0/600px 400px,linear-gradient(#0b1030,#1c2352,#3a2f63)` },
  sunset: { name: 'Sunset', dark: true, css: 'linear-gradient(#3b2a63,#c8506a,#f7a35c)' },
  ocean: { name: 'Ocean', dark: true, css: `${waves('#0d3557', 0.035)} 0 0/100% 100%,linear-gradient(#7fd1e6,#2a8fbd,#12466f)` },
  forest: { name: 'Forest', dark: true, css: `${waves('#16382a', 0.09)} 0 0/100% 100%,linear-gradient(#cfe5cf,#6fa57a,#254f3b)` },
  aurora: { name: 'Aurora', dark: true, css: `${stars()} 0 0/600px 400px,linear-gradient(#0a1c2e,#127369,#4bc58c,#5a3f8f)` },
};
