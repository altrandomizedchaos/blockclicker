// Skins change only how blocks look. Backgrounds sit behind them.
import { Blockly } from './blocks.js';
import { PREMADE } from './more.js';
import { ALIVE } from './alive.js';
import { SCENES } from './motion.js';
import { MOVING } from './moving.js';

export { ALIVE, SCENES };

const BASE = { events: '#d99a00', mouse: '#2f7de1', keys: '#8a55d7', control: '#e07a1f', sensing: '#1f93a8', ops: '#3f9b46', vars: '#d9572b', lists: '#a8443a', screen: '#566480', looks: '#87761a', sound: '#c43f85', lab: '#0f8a7e' };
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
// The moving originals use the colors of the skins they come from.
for (const id in ALIVE) if (id.startsWith('m_')) ALIVE[id].colors ||= SKINS[id.slice(2)].make;
for (const id in ALIVE) SKINS[id] = { name: ALIVE[id].name, make: ALIVE[id].colors };
export const COLORS = Object.values(BASE), SAMPLE = ['mouse', 'control', 'keys'].map((k) => BASE[k]);

export function theme(skin) {
  const s = SKINS[skin] || SKINS.classic, blockStyles = {}, categoryStyles = {};
  Object.entries(BASE).forEach(([k, c], i) => {
    const [colourPrimary, colourSecondary, colourTertiary] = s.make(c, i);
    blockStyles[k + '_blocks'] = { colourPrimary, colourSecondary, colourTertiary, hat: k === 'events' ? 'cap' : '' };
    categoryStyles[k + '_cat'] = { colour: ['neon', 'paper', 'pulse', 'galaxy', 'm_neon', 'm_paper'].includes(skin) ? colourTertiary : colourPrimary };
  });
  blockStyles.math_blocks = blockStyles.text_blocks = blockStyles.ops_blocks;
  blockStyles.variable_blocks = blockStyles.vars_blocks;
  return Blockly.Theme.defineTheme('bc_' + skin, {
    base: Blockly.Themes.Zelos, name: 'bc_' + skin, blockStyles, categoryStyles,
    fontStyle: { family: '"Segoe UI",system-ui,sans-serif', weight: '600', size: 11 },
  });
}

export const swatch = (skin) => ['mouse', 'control', 'keys'].map((k, i) => { const [fill, , line] = SKINS[skin].make(BASE[k], i * 2); return { fill, line }; });

// The premade backgrounds are painted by the app, sharp at any size.
const LIGHT = ['dots', 'paper', 'marble'];
export const BACKDROPS = Object.fromEntries(PREMADE.map(([name, id]) => [id, { name: name[0].toUpperCase() + name.slice(1), dark: !LIGHT.includes(id) }]));
for (const [name, id] of PREMADE) if (MOVING[id]) { MOVING[id].name = name[0].toUpperCase() + name.slice(1); MOVING[id].base = id; MOVING[id].light = LIGHT.includes(id); }
const rest = { ...SCENES };
for (const id in rest) delete SCENES[id];
for (const [, id] of PREMADE) SCENES['m_' + id] = MOVING[id]; // the moving originals come first
Object.assign(SCENES, rest);
for (const id in SCENES) BACKDROPS[id] = { name: SCENES[id].name, dark: !SCENES[id].light };
