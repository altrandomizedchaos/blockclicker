import * as Blockly from 'blockly/core';
import 'blockly/blocks';
import * as En from 'blockly/msg/en';
import { label } from './keys.js';

Blockly.setLocale(En);
Object.assign(Blockly.Msg, { VARIABLES_SET: 'set %1 to %2', MATH_CHANGE_TITLE: 'change %1 by %2', NEW_VARIABLE: 'Make a variable' });

// Things blocks need from the app; main.js fills these in.
export const hooks = { chooseKey: null, dragSpot: null, choosePicture: null };

export class FieldKey extends Blockly.Field {
  constructor(value, allowNone) { super(Blockly.Field.SKIP_SETUP); this.SERIALIZABLE = true; this.allowNone = !!allowNone; this.setValue(value); }
  static fromJson(o) { return new FieldKey(o.key || 'Space', o.none); }
  getText_() { const v = this.getValue(); return v === 'none' ? 'nothing' : label(v); }
  showEditor_() { hooks.chooseKey(this.getValue(), { allowNone: this.allowNone }).then((k) => { if (k && this.getSourceBlock()) this.setValue(k); }); }
}
FieldKey.prototype.CURSOR = 'pointer';
Blockly.fieldRegistry.register('field_key', FieldKey);

export class FieldColour extends Blockly.Field {
  constructor(value) { super(Blockly.Field.SKIP_SETUP); this.SERIALIZABLE = true; this.setValue(value); }
  static fromJson(o) { return new FieldColour(o.colour || '#ff0000'); }
  doClassValidation_(v) { return /^#[0-9a-f]{6}$/i.test(v) ? v.toLowerCase() : null; }
  getText_() { return this.getValue(); }
  render_() {
    super.render_();
    const v = this.getValue(), n = parseInt(v.slice(1), 16);
    const light = ((n >> 16) * 299 + ((n >> 8) & 255) * 587 + (n & 255) * 114) / 1000 > 140;
    if (this.borderRect_) this.borderRect_.style.fill = v;
    if (this.textElement_) this.textElement_.style.fill = light ? '#1d2433' : '#fff';
  }
  showEditor_() {
    const i = document.getElementById('colour');
    i.value = this.getValue();
    i.oninput = () => this.setValue(i.value);
    const r = this.getClickTarget_().getBoundingClientRect();
    i.style.left = r.left + 'px'; i.style.top = r.bottom + 'px';
    i.click();
  }
}
FieldColour.prototype.CURSOR = 'pointer';
Blockly.fieldRegistry.register('field_colour_box', FieldColour);

const DOT = 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="11" fill="#fff"/><circle cx="12" cy="12" r="7.5" fill="#e5353a"/></svg>');
// A dot the person drags off the block and drops anywhere on the screen.
class FieldDot extends Blockly.FieldImage {
  constructor() { super(DOT, 26, 26, 'Drag this dot to a place on the screen'); }
  static fromJson() { return new FieldDot(); }
  initView() {
    super.initView();
    const g = this.getSvgRoot();
    g.classList.add('dot');
    g.addEventListener('pointerdown', (e) => {
      const block = this.getSourceBlock();
      if (block.isInFlyout || e.button !== 0) return; // in the drawer, dragging takes the whole block
      e.stopPropagation(); e.preventDefault();
      hooks.dragSpot(block);
    });
  }
}
Blockly.fieldRegistry.register('field_dot', FieldDot);

// The image an image block looks for, shown as a small preview.
export class FieldPicture extends Blockly.Field {
  constructor(value) { super(Blockly.Field.SKIP_SETUP); this.SERIALIZABLE = true; this.size_ = new Blockly.utils.Size(52, 36); this.setValue(value || ''); }
  static fromJson() { return new FieldPicture(''); }
  doClassValidation_(v) { return v === '' || /^data:image\/png;base64,/.test(v) ? v : null; }
  getText_() { return this.getValue() ? 'picture' : 'no picture'; }
  initView() {
    const mk = (tag, at) => Blockly.utils.dom.createSvgElement(tag, at, this.fieldGroup_);
    this.box = mk('rect', { width: 52, height: 36, rx: 6, fill: '#fff' });
    this.pic = mk('image', { x: 3, y: 3, width: 46, height: 30 });
    this.hint = mk('text', { x: 26, y: 22, 'text-anchor': 'middle', style: 'fill:#1d2433;font-size:12px' });
    this.hint.textContent = 'choose';
    this.fieldGroup_.style.cursor = 'pointer';
  }
  getClickTarget_() { return this.fieldGroup_; }
  render_() {
    const v = this.getValue();
    if (v) this.pic.setAttributeNS('http://www.w3.org/1999/xlink', 'xlink:href', v);
    this.pic.style.display = v ? '' : 'none';
    this.hint.style.display = v ? 'none' : '';
    this.size_ = new Blockly.utils.Size(52, 36);
  }
  showEditor_() { hooks.choosePicture(this.getValue()).then((v) => { if (v && this.getSourceBlock()) this.setValue(v); }); }
}
FieldPicture.prototype.CURSOR = 'pointer';
Blockly.fieldRegistry.register('field_picture', FieldPicture);

export const COLOURS = { events: '#d99a00', mouse: '#2f7de1', keys: '#8a55d7', control: '#e07a1f', sensing: '#1f93a8', ops: '#3f9b46', vars: '#d9572b' };
const BTN = { type: 'field_dropdown', name: 'BTN', options: [['left', 'left'], ['right', 'right'], ['middle', 'middle']] };
const KEY = { type: 'field_key', name: 'KEY', key: 'Space' };
const PINF = { type: 'field_dot', name: 'PIN' };
const POS = (name) => ({ type: 'input_value', name, check: 'Position' });
const PIC = { type: 'field_picture', name: 'IMG' };
const num = (name) => ({ type: 'input_value', name });
const bool = (name) => ({ type: 'input_value', name, check: 'Boolean' });
const DO = (name) => ({ type: 'input_statement', name });

const defs = [];
const stmt = (cat, type, message0, args0, extra = {}) => defs.push({ type, message0, args0, previousStatement: null, nextStatement: null, inputsInline: true, colour: COLOURS[cat], ...extra });
const expr = (cat, type, message0, args0, output, extra = {}) => defs.push({ type, message0, args0, output, inputsInline: true, colour: COLOURS[cat], ...extra });

defs.push({ type: 'on_start', message0: 'when script starts', nextStatement: null, colour: COLOURS.events, hat: 'cap', tooltip: 'Everything snapped below runs when you press Start.' });
defs.push({ type: 'on_key', message0: 'when %1 key pressed', args0: [KEY], nextStatement: null, colour: COLOURS.events, hat: 'cap', tooltip: 'While the script is running, everything below runs each time you press this key.' });

stmt('mouse', 'mouse_click', 'click %1 mouse button', [BTN], { tooltip: 'Clicks wherever the pointer is.' });
stmt('mouse', 'mouse_double', 'double-click %1 mouse button', [BTN]);
expr('mouse', 'position', 'position %1 x %2 y %3', [PINF, num('X'), num('Y')], 'Position', { tooltip: 'Drag the dot off the block and drop it anywhere on your screen.' });
stmt('mouse', 'click_pos', '%1 click at %2', [BTN, POS('POS')], { tooltip: 'Drag the dot to choose where, or put an image position here.' });
stmt('mouse', 'move_pos', 'move mouse to %1', [POS('POS')], { tooltip: 'Drag the dot to choose where, or put an image position here.' });
stmt('mouse', 'glide_pos', 'glide mouse %1 secs to %2', [num('SECS'), POS('POS')]);
// The next three are the first version's blocks. Older scripts still use them.
stmt('mouse', 'mouse_click_at', '%1 click at x %2 y %3 %4', [BTN, num('X'), num('Y'), PINF], { tooltip: 'Drag the dot to the spot on your screen.' });
stmt('mouse', 'mouse_move', 'move mouse to x %1 y %2 %3', [num('X'), num('Y'), PINF], { tooltip: 'Drag the dot to the spot on your screen.' });
stmt('mouse', 'mouse_glide', 'glide mouse %1 secs to x %2 y %3 %4', [num('SECS'), num('X'), num('Y'), PINF]);
stmt('mouse', 'mouse_move_by', 'move mouse by x %1 y %2', [num('X'), num('Y')], { tooltip: 'Moves from where the pointer is now. Positive y goes down.' });
stmt('mouse', 'mouse_hold', '%1 %2 mouse button', [{ type: 'field_dropdown', name: 'DIR', options: [['hold down', 'down'], ['let go of', 'up']] }, BTN]);
stmt('mouse', 'mouse_scroll', 'scroll %1 %2 steps', [{ type: 'field_dropdown', name: 'DIR', options: [['down', 'down'], ['up', 'up'], ['left', 'left'], ['right', 'right']] }, num('N')]);

stmt('keys', 'key_press', 'press %1 key', [KEY]);
stmt('keys', 'key_hold_for', 'hold %1 key for %2 secs', [KEY, num('SECS')]);
stmt('keys', 'key_combo', 'press %1 + %2 + %3', [
  { type: 'field_key', name: 'MOD', key: 'ControlLeft' }, { type: 'field_key', name: 'MOD2', key: 'none', none: true }, { type: 'field_key', name: 'KEY', key: 'KeyC' }], { tooltip: 'Presses keys together, like Ctrl + C.' });
stmt('keys', 'key_updown', '%1 %2 key', [{ type: 'field_dropdown', name: 'DIR', options: [['hold down', 'down'], ['let go of', 'up']] }, KEY]);
stmt('keys', 'type_text', 'type %1', [num('TEXT')]);

stmt('control', 'wait', 'wait %1 seconds', [num('SECS')]);
stmt('control', 'wait_random', 'wait between %1 and %2 seconds', [num('A'), num('B')]);
stmt('control', 'repeat', 'repeat %1 %2 %3', [num('TIMES'), { type: 'input_dummy' }, DO('DO')]);
stmt('control', 'forever', 'forever %1 %2', [{ type: 'input_dummy' }, DO('DO')], { nextStatement: undefined, tooltip: 'Repeats until you stop the script.' });
stmt('control', 'if', 'if %1 then %2 %3', [bool('COND'), { type: 'input_dummy' }, DO('DO')]);
stmt('control', 'if_else', 'if %1 then %2 %3 else %4 %5', [bool('COND'), { type: 'input_dummy' }, DO('DO'), { type: 'input_dummy' }, DO('ELSE')]);
stmt('control', 'wait_until', 'wait until %1', [bool('COND')]);
stmt('control', 'repeat_until', 'repeat until %1 %2 %3', [bool('COND'), { type: 'input_dummy' }, DO('DO')]);
stmt('control', 'stop', 'stop %1', [{ type: 'field_dropdown', name: 'WHAT', options: [['the whole script', 'all'], ['this stack', 'stack']] }], { nextStatement: undefined });

expr('sensing', 'find_image', 'position of image %1 at least %2 %% alike', [PIC, num('MIN')], 'Position', { tooltip: 'Finds the image on your screen and gives the position of its middle. A lower number accepts bigger differences.' });
expr('sensing', 'image_visible', 'image %1 is on screen? at least %2 %% alike', [PIC, num('MIN')], 'Boolean', { tooltip: 'True while the image can be seen on your screen.' });
expr('sensing', 'pos_found', 'found %1 ?', [POS('POS')], 'Boolean', { tooltip: 'Use this on a variable that holds an image position. False if the image was not on the screen.' });
expr('sensing', 'pos_axis', '%1 of %2', [{ type: 'field_dropdown', name: 'AXIS', options: [['x', 'x'], ['y', 'y']] }, POS('POS')], ['Number', 'String']);
expr('sensing', 'key_down', '%1 key held down?', [KEY], 'Boolean', { tooltip: 'True while you hold the key yourself. Presses made by the script do not count.' });
expr('sensing', 'pixel_is', 'color at x %1 y %2 is %3 ? %4', [num('X'), num('Y'), { type: 'field_colour_box', name: 'COLOR', colour: '#ff0000' }, PINF], 'Boolean', { tooltip: 'Drag the dot to pick a spot and its color together.' });
expr('sensing', 'mouse_pos', 'mouse %1', [{ type: 'field_dropdown', name: 'AXIS', options: [['x', 'x'], ['y', 'y']] }], ['Number', 'String']);
expr('sensing', 'timer', 'timer', [], ['Number', 'String'], { tooltip: 'Seconds since the script started, or since the timer was reset.' });
stmt('sensing', 'reset_timer', 'reset timer', []);
stmt('sensing', 'say', 'show message %1', [num('TEXT')], { tooltip: 'Shows text in the bar at the bottom of this window.' });

expr('ops', 'arith', '%1 %2 %3', [num('A'), { type: 'field_dropdown', name: 'OP', options: [['+', '+'], ['−', '-'], ['×', '*'], ['÷', '/'], ['mod', '%']] }, num('B')], ['Number', 'String']);
expr('ops', 'random', 'pick random %1 to %2', [num('A'), num('B')], ['Number', 'String']);
expr('ops', 'round', 'round %1', [num('A')], ['Number', 'String']);
expr('ops', 'compare', '%1 %2 %3', [num('A'), { type: 'field_dropdown', name: 'OP', options: [['=', '='], ['<', '<'], ['>', '>']] }, num('B')], 'Boolean');
expr('ops', 'logic', '%1 %2 %3', [bool('A'), { type: 'field_dropdown', name: 'OP', options: [['and', 'and'], ['or', 'or']] }, bool('B')], 'Boolean');
expr('ops', 'not', 'not %1', [bool('A')], 'Boolean');
expr('ops', 'join', 'join %1 %2', [num('A'), num('B')], 'String');

delete Blockly.Blocks.text;
expr('ops', 'text', '%1', [{ type: 'field_input', name: 'TEXT', text: '' }], 'String');
Blockly.defineBlocksWithJsonArray(defs.map((d) => { if (d.nextStatement === undefined) delete d.nextStatement; return d; }));

const N = (n) => ({ shadow: { type: 'math_number', fields: { NUM: n } } });
const T = (t) => ({ shadow: { type: 'text', fields: { TEXT: t } } });
const P = (x, y) => ({ shadow: { type: 'position', inputs: { X: N(x), Y: N(y) } } });
const b = (type, inputs, fields) => ({ kind: 'block', type, ...(inputs && { inputs }), ...(fields && { fields }) });
const cat = (name, key, contents) => ({ kind: 'category', name, colour: COLOURS[key], contents });
export const toolbox = {
  kind: 'categoryToolbox',
  contents: [
    cat('Events', 'events', [b('on_start'), b('on_key', null, { KEY: 'KeyE' })]),
    cat('Mouse', 'mouse', [b('mouse_click'), b('mouse_double'), b('position', { X: N(500), Y: N(300) }), b('click_pos', { POS: P(500, 300) }), b('move_pos', { POS: P(500, 300) }), b('glide_pos', { SECS: N(1), POS: P(500, 300) }), b('mouse_move_by', { X: N(10), Y: N(0) }), b('mouse_hold'), b('mouse_scroll', { N: N(3) })]),
    cat('Keyboard', 'keys', [b('key_press'), b('key_hold_for', { SECS: N(1) }), b('key_combo'), b('key_updown', null, { KEY: 'KeyW' }), b('type_text', { TEXT: T('hello') })]),
    cat('Control', 'control', [b('wait', { SECS: N(1) }), b('wait_random', { A: N(0.5), B: N(1.5) }), b('repeat', { TIMES: N(10) }), b('forever'), b('if'), b('if_else'), b('wait_until'), b('repeat_until'), b('stop')]),
    cat('Sensing', 'sensing', [b('find_image', { MIN: N(85) }), b('image_visible', { MIN: N(85) }), b('pos_axis', { POS: P(500, 300) }), b('pos_found'), b('key_down'), b('pixel_is', { X: N(500), Y: N(300) }), b('mouse_pos'), b('timer'), b('reset_timer'), b('say', { TEXT: T('hello!') })]),
    cat('Operators', 'ops', [b('arith', { A: N(1), B: N(1) }), b('random', { A: N(1), B: N(10) }), b('compare', { A: N(1), B: N(50) }, { OP: '<' }), b('logic'), b('not'), b('round', { A: N(1.5) }), b('join', { A: T('clicks: '), B: T('10') })]),
    { kind: 'category', name: 'Variables', colour: COLOURS.vars, custom: 'VARIABLE' },
  ],
};

const chain = (...list) => list.reduceRight((next, x) => ({ ...x, ...(next && { next: { block: next } }) }), null);
const x = (type, inputs, fields) => ({ type, ...(inputs && { inputs }), ...(fields && { fields }) });
const ws = (...blocks) => ({ blocks: { languageVersion: 0, blocks } });
export const templates = [
  { name: 'Autoclicker', about: 'Left-clicks about ten times a second wherever your pointer is.', ws: ws({ x: 60, y: 60, ...chain(x('on_start'), x('forever', { DO: { block: chain(x('mouse_click'), x('wait', { SECS: N(0.1) })) } })) }) },
  { name: 'Spacebar presser', about: 'Presses space once a second.', ws: ws({ x: 60, y: 60, ...chain(x('on_start'), x('forever', { DO: { block: chain(x('key_press', null, { KEY: 'Space' }), x('wait', { SECS: N(1) })) } })) }) },
  { name: 'Hold a key to click', about: 'Clicks quickly, but only while you hold E.', ws: ws({ x: 60, y: 60, ...chain(x('on_start'), x('forever', { DO: { block: x('if_else', { COND: { block: x('key_down', null, { KEY: 'KeyE' }) }, DO: { block: chain(x('mouse_click'), x('wait', { SECS: N(0.05) })) }, ELSE: { block: x('wait', { SECS: N(0.02) }) } }) } })) }) },
  { name: 'Click an image', about: 'Watches the screen and clicks a picture you choose whenever it shows up.', ws: ws({ x: 60, y: 60, ...chain(x('on_start'), x('forever', { DO: { block: chain(x('click_pos', { POS: { ...P(500, 300), block: x('find_image', { MIN: N(85) }) } }), x('wait', { SECS: N(1) })) } })) }) },
  { name: 'Blank', about: 'Just the starting block.', ws: ws({ x: 60, y: 60, ...x('on_start') }) },
];

// ---- turning blocks into the program the runner understands ----

function node(block) {
  const n = { op: block.type, id: block.id, f: {}, v: {}, s: {} };
  for (const inp of block.inputList) {
    for (const f of inp.fieldRow) if (f.name && f.name !== 'PIN') n.f[f.name] = String(f.getValue());
    const t = inp.connection && inp.connection.targetBlock();
    if (!t) continue;
    if (inp.type === Blockly.inputs.inputTypes.STATEMENT) n.s[inp.name] = list(t);
    else if (t.isEnabled()) n.v[inp.name] = node(t);
  }
  return n;
}
function list(block) {
  const out = [];
  for (; block; block = block.getNextBlock()) if (block.isEnabled()) out.push(node(block));
  return out;
}
export function compile(workspace) {
  const hats = [];
  for (const t of workspace.getTopBlocks(true)) {
    if (t.type !== 'on_start' && t.type !== 'on_key') continue;
    hats.push({ id: t.id, kind: t.type === 'on_key' ? 'key' : 'start', key: t.type === 'on_key' ? t.getFieldValue('KEY') : '', body: list(t.getNextBlock()) });
  }
  return { hats };
}

// ---- the same program as readable lines ----

export function toLines(program, varName) {
  const lines = [];
  const put = (depth, id, text) => lines.push({ depth, id, text });
  const V = (n, name) => (n.v[name] ? ex(n.v[name]) : '?');
  const K = (n, f = 'KEY') => label(n.f[f]);
  const ex = (n) => {
    const f = n.f;
    switch (n.op) {
      case 'math_number': return f.NUM;
      case 'text': return JSON.stringify(f.TEXT);
      case 'variables_get': return varName(f.VAR);
      case 'key_down': return `${K(n)} key is held`;
      case 'pixel_is': return `color at (${V(n, 'X')}, ${V(n, 'Y')}) is ${f.COLOR}`;
      case 'position': return `(${V(n, 'X')}, ${V(n, 'Y')})`;
      case 'find_image': return `position of ${n.f.IMG ? 'image' : 'image (none chosen)'} (${V(n, 'MIN')}%)`;
      case 'image_visible': return `${n.f.IMG ? 'image' : 'image (none chosen)'} is on screen (${V(n, 'MIN')}%)`;
      case 'pos_found': return `found ${V(n, 'POS')}`;
      case 'pos_axis': return `${f.AXIS} of ${V(n, 'POS')}`;
      case 'mouse_pos': return `mouse ${f.AXIS}`;
      case 'timer': return 'timer';
      case 'arith': case 'compare': case 'logic': return `(${V(n, 'A')} ${f.OP === '%' ? 'mod' : f.OP} ${V(n, 'B')})`;
      case 'random': return `random(${V(n, 'A')} to ${V(n, 'B')})`;
      case 'round': return `round(${V(n, 'A')})`;
      case 'not': return `not ${V(n, 'A')}`;
      case 'join': return `join(${V(n, 'A')}, ${V(n, 'B')})`;
    }
    return n.op;
  };
  const verb = (d) => (d === 'up' ? 'let go of' : 'hold down');
  const body = (nodes, d) => { if (!nodes || !nodes.length) put(d, null, '(nothing yet)'); else nodes.forEach((n) => st(n, d)); };
  const st = (n, d) => {
    const f = n.f, say = (t) => put(d, n.id, t);
    switch (n.op) {
      case 'mouse_click': return say(`click ${f.BTN} button`);
      case 'mouse_double': return say(`double-click ${f.BTN} button`);
      case 'mouse_click_at': return say(`${f.BTN} click at (${V(n, 'X')}, ${V(n, 'Y')})`);
      case 'click_pos': return say(`${f.BTN} click at ${V(n, 'POS')}`);
      case 'move_pos': return say(`move mouse to ${V(n, 'POS')}`);
      case 'glide_pos': return say(`glide mouse to ${V(n, 'POS')} in ${V(n, 'SECS')}s`);
      case 'mouse_move': return say(`move mouse to (${V(n, 'X')}, ${V(n, 'Y')})`);
      case 'mouse_glide': return say(`glide mouse to (${V(n, 'X')}, ${V(n, 'Y')}) in ${V(n, 'SECS')}s`);
      case 'mouse_move_by': return say(`move mouse by (${V(n, 'X')}, ${V(n, 'Y')})`);
      case 'mouse_hold': return say(`${verb(f.DIR)} ${f.BTN} button`);
      case 'mouse_scroll': return say(`scroll ${f.DIR} ${V(n, 'N')}`);
      case 'key_press': return say(`press ${K(n)}`);
      case 'key_hold_for': return say(`hold ${K(n)} for ${V(n, 'SECS')}s`);
      case 'key_combo': return say('press ' + ['MOD', 'MOD2', 'KEY'].filter((k) => f[k] !== 'none').map((k) => K(n, k)).join(' + '));
      case 'key_updown': return say(`${verb(f.DIR)} ${K(n)}`);
      case 'type_text': return say(`type ${V(n, 'TEXT')}`);
      case 'wait': return say(`wait ${V(n, 'SECS')}s`);
      case 'wait_random': return say(`wait ${V(n, 'A')} to ${V(n, 'B')}s`);
      case 'repeat': say(`repeat ${V(n, 'TIMES')} times:`); return body(n.s.DO, d + 1);
      case 'forever': say('forever:'); return body(n.s.DO, d + 1);
      case 'repeat_until': say(`repeat until ${V(n, 'COND')}:`); return body(n.s.DO, d + 1);
      case 'if': say(`if ${V(n, 'COND')}:`); return body(n.s.DO, d + 1);
      case 'if_else': say(`if ${V(n, 'COND')}:`); body(n.s.DO, d + 1); say('else:'); return body(n.s.ELSE, d + 1);
      case 'wait_until': return say(`wait until ${V(n, 'COND')}`);
      case 'stop': return say(f.WHAT === 'all' ? 'stop the whole script' : 'stop this stack');
      case 'reset_timer': return say('reset timer');
      case 'say': return say(`show ${V(n, 'TEXT')}`);
      case 'variables_set': return say(`${varName(f.VAR)} = ${V(n, 'VALUE')}`);
      case 'math_change': return say(`${varName(f.VAR)} += ${V(n, 'DELTA')}`);
    }
    say(n.op);
  };
  program.hats.forEach((h, i) => {
    if (i) put(0, null, '');
    put(0, h.id, h.kind === 'key' ? `when ${label(h.key)} is pressed:` : 'when script starts:');
    body(h.body, 1);
  });
  return lines;
}
export { Blockly };
