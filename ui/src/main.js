import { Blockly, hooks, toolbox, templates, compile, toLines, listDrawer, varDrawer, valueBox, PREMADE } from './blocks.js';
import { SKINS, BACKDROPS, ALIVE, SCENES, COLORS, SAMPLE, theme, swatch } from './looks.js';
import { motion, play } from './motion.js';
import { wear, sample } from './alive.js';
import * as sound from './sound.js';
import { createPreview } from './preview.js';
import { createTracking } from './track.js';
import { FONTS, SHAPES, BORDERS, GRADS, FITS } from './more.js';
import { GROUPS, label, fromEvent } from './keys.js';

const $ = (id) => document.getElementById(id);
const token = new URLSearchParams(location.search).get('t') || '';
const el = (tag, props = {}, ...kids) => { const n = Object.assign(document.createElement(tag), props); n.append(...kids); return n; };

async function api(method, path, body, opt = {}) {
  const r = await fetch('/api/' + path, { method, headers: { 'X-Token': token }, body: body === undefined ? undefined : JSON.stringify(body), ...opt });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || 'The app did not answer.');
  return j;
}

let settings, current = null, state = 'idle', scripts = [], loading = false, dirty = false, timer = 0, seq = 0, opening = 0;

// ---- messages ----
let msgTimer;
function message(text, warn) {
  $('msg').textContent = text;
  $('msg').title = text;
  $('foot').classList.toggle('warn', !!warn);
  clearTimeout(msgTimer);
  if (warn) msgTimer = setTimeout(() => $('foot').classList.remove('warn'), 9000);
}
const oops = (e) => message(e.message.charAt(0).toUpperCase() + e.message.slice(1), true);

// ---- dialogs ----
const dlg = $('dlg');
let dlgDone = null;
function openDialog(build) {
  if (dlgDone) dlgDone(null);
  return new Promise((resolve) => {
    dlgDone = (v) => { dlgDone = null; dlg.onkeydown = null; if (dlg.open) dlg.close(); resolve(v); };
    dlg.className = '';
    dlg.replaceChildren(...build(dlgDone, dlg));
    dlg.showModal();
  });
}
dlg.addEventListener('cancel', (e) => { e.preventDefault(); if (dlgDone && !dlg.dataset.locked) dlgDone(null); });
dlg.addEventListener('click', (e) => { if (e.target === dlg && dlgDone && !dlg.dataset.locked) dlgDone(null); });
const row = (...b) => el('div', { className: 'row' }, ...b);
const btn = (text, cls, onclick) => el('button', { textContent: text, className: cls, type: 'button', onclick });

const ask = (title, value, action = 'OK') => openDialog((done) => {
  const i = el('input', { type: 'text', value, maxLength: 60, ariaLabel: title });
  i.onkeydown = (e) => { if (e.key === 'Enter') done(i.value.trim() || null); };
  setTimeout(() => i.select());
  return [el('h3', { textContent: title }), i, row(btn('Cancel', 'ghost', () => done(null)), btn(action, 'solid', () => done(i.value.trim() || null)))];
});
const confirmBox = (title, text, action, cls = 'danger') => openDialog((done) => [
  el('h3', { textContent: title }), el('p', { textContent: text }), row(btn('Cancel', 'ghost', () => done(false)), btn(action, cls, () => done(true)))]);

Blockly.dialog.setPrompt((m, d, cb) => { ask(m, d).then(cb); });
Blockly.dialog.setConfirm((m, cb) => { confirmBox('Are you sure?', m, 'Yes').then((v) => cb(!!v)); });
Blockly.dialog.setAlert((m, cb) => { message(m, true); if (cb) cb(); });

async function chooseKey(now, { allowNone, title = 'Press the key you want' } = {}) {
  await api('POST', 'capture?on=1').catch(() => {});
  try {
    return await openDialog((done) => {
      dlg.onkeydown = (e) => { // Esc and Tab are real choices here, so they are captured too
        e.preventDefault(); e.stopPropagation();
        const k = fromEvent(e);
        if (k) done(k);
      };
      const wrap = el('div', { className: 'keys' });
      for (const [name, ids] of GROUPS) {
        wrap.append(el('h4', { textContent: name }), el('div', {}, ...ids.map((id) => btn(label(id), id === now ? 'on' : '', () => done(id)))));
      }
      return [el('h3', { textContent: title }), el('p', { textContent: 'Or click one below.' }),
        el('div', { className: 'press', textContent: 'Now: ' + (now === 'none' ? 'nothing' : label(now)) }), wrap,
        row(...(allowNone ? [btn('Use nothing', 'ghost', () => done('none'))] : []), btn('Cancel', 'ghost', () => done(null)))];
    });
  } finally { api('POST', 'capture?on=0').catch(() => {}); }
}
hooks.chooseKey = chooseKey;

const small = (text) => el('small', { textContent: text });
function applySpot(block, p) {
  if (p.cancelled || block.isDisposed()) return message('No spot picked.');
  Blockly.Events.setGroup(true);
  for (const [n, v] of [['X', p.x], ['Y', p.y]]) {
    let t = block.getInputTargetBlock(n);
    if (!t) { t = block.workspace.newBlock('math_number'); t.initSvg(); t.render(); block.getInput(n).connection.connect(t.outputConnection); }
    t.setFieldValue(v, 'NUM');
  }
  if (block.getField('COLOR')) block.setFieldValue(p.color, 'COLOR');
  Blockly.Events.setGroup(false);
  message(`Position set to x ${p.x}, y ${p.y}.`);
}
// Dragging the dot is followed by the app itself, since the pointer leaves this window.
hooks.dragSpot = async (block) => {
  Blockly.hideChaff();
  if (state !== 'idle') return message('Stop the script before moving the dot.', true);
  if (['X', 'Y'].some((n) => { const t = block.getInputTargetBlock(n); return t && t.type !== 'math_number'; })) return message('Take the blocks out of x and y first, then drag the dot.', true);
  document.body.classList.add('dragdot');
  try {
    let p = await api('POST', 'drag');
    if (p.click) { // a plain click gets the keyboard way, which suits menus that close when you click
      const go = await openDialog((done) => [el('h3', { textContent: 'Set the position' }), el('p', { textContent: 'Hold the mouse button on the dot and drag it to any place on your screen. Or pick with the keyboard: point at the place and press F8 (Esc cancels).' }),
        row(btn('Cancel', 'ghost', () => done(false)), btn('Pick with F8', 'solid', () => done(true)))]);
      if (!go) return;
      waiting('Point at the place you want and press F8. Press Esc to cancel.');
      p = await api('POST', 'pick');
    }
    applySpot(block, p);
  } catch (e) { oops(e); } finally { document.body.classList.remove('dragdot'); if (dlgDone) dlgDone(null); }
};
const waiting = (text) => { openDialog(() => [el('h3', { textContent: 'Waiting for F8' }), el('p', { textContent: text })]); };

// ---- choosing the image to look for ----
const loadImage = (src) => new Promise((ok, no) => { const i = new Image(); i.onload = () => ok(i); i.onerror = () => no(new Error('That file is not a picture this app can open.')); i.src = src; });
function cutOut(img, x, y, w, h) {
  const c = el('canvas', { width: w, height: h }), g = c.getContext('2d');
  g.fillStyle = '#fff'; g.fillRect(0, 0, w, h);
  g.drawImage(img, x, y, w, h, 0, 0, w, h);
  return c.toDataURL('image/png');
}
const crop = (img) => openDialog((done) => {
  dlg.className = 'wide';
  const k = Math.min((innerWidth * 0.94 - 44) / img.width, (innerHeight * 0.9 - 190) / img.height, 1);
  const shot = el('div', { className: 'shot' }), box = el('div', { className: 'box', hidden: true });
  img.draggable = false; img.style.width = img.width * k + 'px';
  shot.append(img, box);
  const prev = el('img', { className: 'prev', hidden: true, alt: 'Selected piece' }), note = small('Drag a box around the thing to look for. A tight box works best.');
  const use = btn('Use this piece', 'solid', () => done(cut)); use.disabled = true;
  let cut = null, from = null, r = null;
  const at = (e) => { const b = shot.getBoundingClientRect(); return [Math.max(0, Math.min(img.naturalWidth, (e.clientX - b.left) / k)), Math.max(0, Math.min(img.naturalHeight, (e.clientY - b.top) / k))]; };
  shot.onpointerdown = (e) => { e.preventDefault(); shot.setPointerCapture(e.pointerId); from = at(e); };
  shot.onpointermove = (e) => {
    if (!from) return;
    const [x, y] = at(e);
    r = [Math.min(x, from[0]), Math.min(y, from[1]), Math.abs(x - from[0]), Math.abs(y - from[1])].map(Math.round);
    box.hidden = false;
    Object.assign(box.style, { left: r[0] * k + 'px', top: r[1] * k + 'px', width: r[2] * k + 'px', height: r[3] * k + 'px' });
  };
  shot.onpointerup = shot.onpointercancel = () => {
    from = null;
    cut = null;
    if (r) {
      const w = Math.min(r[2], img.naturalWidth - r[0]), h = Math.min(r[3], img.naturalHeight - r[1]);
      if (w >= 8 && h >= 8) cut = cutOut(img, r[0], r[1], w, h);
      note.textContent = cut ? `${w} by ${h} pixels` : 'That box is too small. Drag a bigger one.';
    }
    use.disabled = !cut; prev.hidden = !cut; if (cut) prev.src = cut;
  };
  return [el('h3', { textContent: 'Select the image to find' }), shot, el('div', { className: 'cropfoot' }, prev, note, row(btn('Cancel', 'ghost', () => done(null)), use))];
});
hooks.choosePicture = async (now) => {
  if (state !== 'idle') { message('Stop the script before changing the image.', true); return null; }
  let pic = now, result = '';
  for (;;) {
    const act = await openDialog((done) => [el('h3', { textContent: 'Image to find' }),
      el('div', { className: 'picbox' }, pic ? el('img', { src: pic, alt: 'The image to find' }) : small('No image yet')),
      ...(result ? [el('p', { textContent: result, className: 'result' })] : []),
      el('div', { className: 'tpl' }, ...[['snap', 'Take it from the screen', 'Get your screen ready, press F8, then select the piece you want. Works best.'], ['file', 'Choose a picture file', 'It must be the same size as it appears on the screen.'], ...(pic ? [['try', 'Try finding it now', 'Checks your screen once and shows how alike the best match is.']] : [])]
        .map(([id, t, d]) => { const b = btn('', '', () => done(id)); b.append(el('b', { textContent: t }), small(d)); return b; })),
      row(btn('Cancel', 'ghost', () => done(null)), ...(pic ? [btn('Done', 'solid', () => done('ok'))] : []))]);
    if (!act) return null;
    if (act === 'ok') return pic;
    result = '';
    try {
      if (act === 'snap') {
        waiting('Get your screen ready and press F8. Press Esc to cancel.');
        const s = await api('POST', 'snap');
        if (!s.cancelled) pic = (await crop(await loadImage(s.image))) || pic;
      } else if (act === 'file') {
        const f = await new Promise((ok) => { const i = el('input', { type: 'file', accept: 'image/*' }); i.onchange = () => ok(i.files[0]); i.oncancel = () => ok(null); i.click(); });
        if (f) {
          const url = URL.createObjectURL(f);
          try {
            const i = await loadImage(url);
            if (i.width > 1000 || i.height > 1000) pic = (await crop(i)) || pic;
            else if (i.width < 8 || i.height < 8) result = 'That picture is too small to recognize.';
            else pic = cutOut(i, 0, 0, i.width, i.height);
          } finally { URL.revokeObjectURL(url); }
        }
      } else {
        const m = await api('POST', 'tryimage', { image: pic });
        result = m.found ? `Best match: ${m.score}% alike, at x ${m.x}, y ${m.y}.` : 'Nothing on the screen looks like it.';
      }
    } catch (e) { result = e.message; }
  }
};

// ---- the block editor ----
// Blockly lets nothing be dropped into a placeholder block, such as the position inside "click at".
// Allow it, and turn the placeholder into a normal block once something sits in it.
class Checker extends Blockly.ConnectionChecker {
  canConnectWithReason(a, b, dragging, distance) {
    const why = super.canConnectWithReason(a, b, dragging, distance);
    if (why !== Blockly.Connection.REASON_SHADOW_PARENT) return why;
    if (!this.doTypeChecks(a, b)) return Blockly.Connection.REASON_CHECKS_FAILED;
    return dragging && !this.doDragChecks(a, b, distance || 0) ? Blockly.Connection.REASON_DRAG_CHECKS_FAILED : Blockly.Connection.CAN_CONNECT;
  }
}
const ws = Blockly.inject('editor', {
  plugins: { connectionChecker: Checker },
  toolbox: toolbox(false), theme: theme('classic'), renderer: 'zelos', media: 'media/', trashcan: true, sounds: false,
  zoom: { controls: true, wheel: false, startScale: 0.85, maxScale: 1.6, minScale: 0.4 },
  move: { scrollbars: true, drag: true, wheel: true },
});
ws.addChangeListener((e) => {
  if (e.type !== Blockly.Events.BLOCK_MOVE || !e.newParentId) return;
  const b = ws.getBlockById(e.blockId);
  if (!b || b.isShadow()) return;
  for (let p = b.getParent(); p && p.isShadow(); p = p.getParent()) p.setShadow(false);
});
ws.registerToolboxCategoryCallback('LISTS', listDrawer);
ws.registerToolboxCategoryCallback('VARS', varDrawer);
const reopen = (name) => { const box = ws.getToolbox(); setTimeout(() => { box.clearSelection(); box.setSelectedItem(box.getToolboxItems().find((i) => i.getName && i.getName() === name)); }, 50); };
ws.registerButtonCallback('newvar', () => Blockly.Variables.createVariableButtonHandler(ws, (name) => { if (name) reopen('Variables'); }, ''));
ws.registerButtonCallback('newlist', () => Blockly.Variables.createVariableButtonHandler(ws, (name) => {
  if (!name) return;
  reopen('Lists'); // show the new list's blocks right away
}, 'list'));
ws.registerButtonCallback('design', () => designer().catch(oops));
ws.registerButtonCallback('track', () => (state === 'idle' ? tracking.open().catch(oops) : message('Stop the script first.', true)));
ws.addChangeListener((e) => { // two new blocks shouldn't draw over each other just because their names match
  if (loading || e.type !== Blockly.Events.BLOCK_CREATE || !e.recordUndo) return;
  for (const id of e.ids) {
    const blk = ws.getBlockById(id), t = blk && /^scr_(text|bar|shape|pic|button)$/.test(blk.type) && blk.getInputTargetBlock('NAME');
    const m = t && t.isShadow() && /^(.*?)(\d+)$/.exec(t.getFieldValue('TEXT'));
    if (!m) continue;
    const used = new Set(ws.getBlocksByType(blk.type).filter((o) => o !== blk).map((o) => { const x = o.getInputTargetBlock('NAME'); return x && x.type === 'text' ? x.getFieldValue('TEXT') : ''; }));
    let k = +m[2];
    while (used.has(m[1] + k)) k++;
    if (k !== +m[2]) { Blockly.Events.setGroup(e.group); t.setFieldValue(m[1] + k, 'TEXT'); Blockly.Events.setGroup(false); }
  }
});
ws.addChangeListener(Blockly.Events.disableOrphans); // loose blocks look faded, because they don't run
ws.addChangeListener((e) => {
  if (loading || !current || e.isUiEvent || e.type === Blockly.Events.FINISHED_LOADING) return;
  touch();
});
function touch() {
  dirty = true;
  $('saved').textContent = 'Saving…';
  clearTimeout(timer);
  timer = setTimeout(() => save().catch(() => {}), 250);
  refresh();
}

const build = () => ({ ...compile(ws), screens: current ? current.screens : [], script: current ? current.id : '', labs: !!settings.labs });
let program = { hats: [] }, sentProgram = '';
let lastSync = Promise.resolve();
function sync() {
  const p = JSON.stringify(program);
  if (p === sentProgram) return lastSync;
  sentProgram = p;
  // One after another, so an older program can never land on top of a newer one.
  lastSync = lastSync.catch(() => {}).then(() => api('PUT', 'program', JSON.parse(p))).catch((e) => { sentProgram = ''; throw e; });
  return lastSync;
}
function refresh() {
  program = build();
  sync().catch(oops);
  const lines = toLines(program, (id) => { const v = ws.getVariableMap().getVariableById(id); return v ? v.getName() : '?'; });
  $('lines').replaceChildren(...lines.map((l) => {
    const li = el('li', {}, el('span', { textContent: '    '.repeat(l.depth) + l.text }));
    if (l.id) { li.dataset.id = l.id; li.onclick = () => { const b = ws.getBlockById(l.id); if (b) { ws.centerOnBlock(l.id); Blockly.common.setSelected(b); } }; }
    return li;
  }));
  mark(active);
}
let active = [];
function mark(ids) {
  for (const id of active) if (!ids.includes(id)) ws.highlightBlock(id, false);
  for (const id of ids) if (ws.getBlockById(id)) ws.highlightBlock(id, true);
  active = ids;
  for (const li of $('lines').children) li.classList.toggle('on', ids.includes(li.dataset.id));
}

// ---- saving ----
let writing = Promise.resolve();
function save(opt) {
  clearTimeout(timer);
  if (!current || !dirty) return writing;
  dirty = false;
  const mine = ++seq, { id, name } = current;
  const body = { name, workspace: Blockly.serialization.workspaces.save(ws), screens: current.screens };
  const put = () => api('PUT', 'scripts/' + id, body, opt);
  writing = (opt ? put() : writing.catch(() => {}).then(put)).then(() => {
    if (mine === seq && !dirty) { $('saved').textContent = 'Saved'; $('saved').className = ''; }
  }, (e) => {
    if (current && current.id === id) dirty = true;
    $('saved').textContent = 'Not saved'; $('saved').className = 'bad';
    message('Could not save this script: ' + e.message, true);
    clearTimeout(timer);
    timer = setTimeout(() => save().catch(() => {}), 3000);
    throw e;
  });
  return writing;
}
window.flushSave = () => { save({ keepalive: true }).catch(() => {}); };
addEventListener('pagehide', window.flushSave);

const byName = (a, b) => a.name.localeCompare(b.name);
function drawList() {
  scripts.sort(byName);
  $('list').replaceChildren(...scripts.map((s) => {
    const open = btn(s.name, 'open', () => openScript(s.id).catch(oops)); open.title = s.name;
    const more = btn('⋯', 'more', () => scriptMenu(s)); more.ariaLabel = 'Options for ' + s.name;
    const li = el('li', { className: current && s.id === current.id ? 'on' : '' }, open, more);
    return li;
  }));
}

// Older scripts have "set" blocks without a box to type in.
function addBoxes() {
  for (const b of ws.getBlocksByType('variables_set')) {
    const c = b.getInput('VALUE').connection;
    if (!c.getShadowState()) c.setShadowState(valueBox);
  }
}

async function openScript(id) {
  if (current && current.id === id) return;
  const mine = ++opening;
  if (current) await save();
  if (state !== 'idle') await api('POST', 'stop');
  await preview.stop();
  const s = await api('GET', 'scripts/' + id);
  if (mine !== opening) return; // another script was clicked meanwhile
  if (dirty) await save();
  loading = true;
  Blockly.Events.disable();
  try {
    ws.clear();
    Blockly.serialization.workspaces.load(s.workspace || {}, ws);
    addBoxes();
  } catch (e) {
    current = null; ws.clear(); program = { hats: [] };
    throw new Error(`“${s.name}” could not be opened, so it was left as it is on disk. ${e.message}`);
  } finally { Blockly.Events.enable(); loading = false; }
  current = { id, name: s.name, screens: s.screens || [] };
  dirty = false;
  ws.clearUndo();
  $('name').value = s.name;
  $('saved').textContent = 'Saved'; $('saved').className = '';
  for (const b of ws.getTopBlocks(false)) if (!/^on_/.test(b.type)) for (const d of b.getDescendants(false)) d.setDisabledReason(true, 'ORPHANED_BLOCK');
  ws.scrollCenter();
  // Clear of the open block drawer when there's room, but never cutting off wide blocks.
  ws.scroll(Math.max(20, Math.min(280, ws.getMetrics().viewWidth - 80 - ws.getBlocksBoundingBox().right * ws.scale)), 20);
  refresh();
  drawList();
  settings.last = id;
  api('PUT', 'settings', settings).catch(() => {});
}

function freeName(base) {
  const taken = new Set(scripts.map((s) => s.name.toLowerCase()));
  let n = base;
  for (let i = 2; taken.has(n.toLowerCase()); i++) n = `${base} ${i}`;
  return n;
}
async function create(name, workspace, open = true, screens = []) {
  const s = await api('POST', 'scripts', { name: freeName(name), workspace, screens });
  scripts.push({ id: s.id, name: s.name });
  drawList();
  if (open) await openScript(s.id);
}
$('new').onclick = async () => {
  const t = await openDialog((done) => [el('h3', { textContent: 'New script' }), el('p', { textContent: 'Start from an example or from scratch.' }),
    el('div', { className: 'tpl' }, ...templates.map((x) => { const b = btn('', '', () => done(x)); b.append(el('b', { textContent: x.name }), el('small', { textContent: x.about })); return b; })),
    row(btn('Cancel', 'ghost', () => done(null)))]);
  if (t) create(t.name === 'Blank' ? 'My script' : t.name, t.ws).catch(oops);
};

async function scriptMenu(s) {
  const pick = await openDialog((done) => [el('h3', { textContent: s.name }), el('div', { className: 'menu' },
    btn('Rename', '', () => done('rename')), btn('Make a copy', '', () => done('copy')), btn('Save to a file', '', () => done('export')), btn('Delete', 'del', () => done('delete'))),
    row(btn('Cancel', 'ghost', () => done(null)))]);
  try {
    if (current && current.id === s.id) await save();
    if (pick === 'rename') { const n = await ask('Rename script', s.name, 'Rename'); if (n) await rename(s, n); }
    if (pick === 'copy') { const o = await api('GET', 'scripts/' + s.id); await create(s.name + ' copy', o.workspace, true, o.screens || []); }
    if (pick === 'export') {
      const full = await api('GET', 'scripts/' + s.id);
      const url = URL.createObjectURL(new Blob([JSON.stringify({ blockclicker: 1, name: full.name, workspace: full.workspace, screens: full.screens || [], files: await packFiles(full) }, null, 1)], { type: 'application/json' }));
      el('a', { href: url, download: s.name.replace(/[\\/:*?"<>|]/g, '_') + '.json' }).click();
      setTimeout(() => URL.revokeObjectURL(url), 5000);
    }
    if (pick === 'delete' && await confirmBox(`Delete “${s.name}”?`, 'It will disappear from your list.', 'Delete')) {
      if (state !== 'idle') await api('POST', 'stop');
      await api('DELETE', 'scripts/' + s.id);
      scripts = scripts.filter((x) => x.id !== s.id);
      if (current && current.id === s.id) {
        current = null; dirty = false;
        if (scripts.length) await openScript(scripts[0].id); else await create('My script', templates[templates.length - 1].ws);
      }
      drawList();
    }
  } catch (e) { oops(e); }
}
async function rename(s, name) {
  if (current && current.id === s.id) {
    current.name = name; $('name').value = name; dirty = true; await save();
  } else {
    const full = await api('GET', 'scripts/' + s.id);
    await api('PUT', 'scripts/' + s.id, { name, workspace: full.workspace, screens: full.screens || [] });
  }
  s.name = name;
  drawList();
}
$('name').onchange = () => {
  const s = current && scripts.find((x) => x.id === current.id);
  if (!s) return;
  const n = $('name').value.trim();
  if (n) rename(s, n).catch(oops); else $('name').value = current.name;
};
$('name').onkeydown = (e) => { if (e.key === 'Enter') e.target.blur(); };

$('import').onclick = () => $('file').click();
$('file').onchange = async () => {
  const f = $('file').files[0];
  $('file').value = '';
  if (!f) return;
  try {
    let j;
    try { j = JSON.parse(await f.text()); } catch { throw new Error('That file is not a script.'); }
    if (!j || !j.workspace || !j.workspace.blocks) throw new Error('That file is not a script.');
    const probe = new Blockly.Workspace(); // try it out of sight before adding it
    try { Blockly.serialization.workspaces.load(j.workspace, probe); } catch { throw new Error('That script uses blocks this app does not have.'); } finally { probe.dispose(); }
    for (const [id, data] of Object.entries(j.files || {})) await addFile(await (await fetch(data)).blob(), id.split('.').pop());
    await create(String(j.name || f.name.replace(/\.json$/i, '')).slice(0, 60), j.workspace, true, Array.isArray(j.screens) ? j.screens : []);
  } catch (e) { oops(e); }
};

// ---- pictures and sounds the person adds ----
const assetUrl = (id) => `/api/assets/${id.split('|')[0]}?t=${token}`;
const KINDS = { 'image/png': 'png', 'image/jpeg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp', 'image/bmp': 'bmp' };
async function addFile(blob, ext) {
  const r = await fetch('/api/assets?ext=' + encodeURIComponent(ext), { method: 'POST', headers: { 'X-Token': token }, body: blob });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || 'That file could not be added.');
  return j.id;
}
async function packFiles(script) {
  const out = {};
  for (const id of new Set(JSON.stringify([script.workspace, script.screens]).match(/[0-9a-f]{20}\.[a-z0-9]{3,4}/g) || [])) {
    const r = await fetch(assetUrl(id));
    if (!r.ok) continue;
    const blob = await r.blob();
    out[id] = await new Promise((ok) => { const f = new FileReader(); f.onload = () => ok(f.result); f.readAsDataURL(blob); });
  }
  return out;
}
const pickFile = (accept) => new Promise((ok) => { const i = el('input', { type: 'file', accept, id: 'assetfile', hidden: true }); i.onchange = () => { ok(i.files[0]); i.remove(); }; i.oncancel = () => { ok(null); i.remove(); }; document.body.append(i); i.click(); });
async function uploadPicture() {
  const f = await pickFile('image/png,image/jpeg,image/gif,image/webp,image/bmp');
  if (!f) return null;
  if (!KINDS[f.type]) throw new Error('Choose a PNG, JPG, GIF, WebP or BMP picture.');
  const url = URL.createObjectURL(f);
  try { await loadImage(url); } finally { URL.revokeObjectURL(url); }
  return (await addFile(f, KINDS[f.type])) + '|' + f.name.replace(/\|/g, ' ').slice(0, 80);
}
hooks.chooseAsset = async (kind, now) => {
  let v = now, note = '';
  for (;;) {
    const act = await openDialog((done) => {
      const parts = [el('h3', { textContent: kind === 'image' ? 'Choose a picture' : 'Choose a sound' })];
      if (note) parts.push(el('p', { className: 'result', textContent: note }));
      if (kind === 'image') {
        parts.push(el('div', { className: 'picbox' }, v ? el('img', { src: assetUrl(v), alt: 'The picture' }) : small('No picture yet')));
      } else {
        const list = el('div', { className: 'sounds' });
        const mine = v && !sound.BUILTIN[v] ? [[v, [v.split('|')[1] || 'Your file']]] : [];
        for (const [id, [name]] of [...mine, ...Object.entries(sound.BUILTIN)]) {
          list.append(btn(name, id === v ? 'on' : '', (e) => {
            v = id;
            for (const x of list.children) x.classList.toggle('on', x === e.currentTarget);
            sound.stopAll(); sound.play(id, assetUrl).catch(oops);
          }));
        }
        parts.push(el('p', { textContent: 'Click one to hear it.' }), list);
      }
      parts.push(row(btn(kind === 'image' ? 'Choose a file…' : 'Add your own…', 'ghost', () => done('file')), btn('Cancel', 'ghost', () => done(null)), btn('Done', 'solid', () => done('ok'))));
      return parts;
    });
    if (!act) return null;
    if (act === 'ok') return v;
    note = '';
    try {
      if (kind === 'image') v = (await uploadPicture()) || v;
      else {
        const f = await pickFile('.mp3,.wav,.ogg,.m4a,.flac');
        if (f) {
          v = (await addFile(f, f.name.split('.').pop().toLowerCase())) + '|' + f.name.replace(/\|/g, ' ').slice(0, 80);
          sound.stopAll(); sound.play(v, assetUrl).catch(oops);
        }
      }
    } catch (e) { note = e.message; }
  }
};

// ---- the mini screen designer ----
const newScreen = (n) => ({ n, x: 40 + 30 * (n - 1), y: 40 + 30 * (n - 1), w: 320, h: 200, color: '#1d2433', back: '', pic: '', opacity: 100, round: 14, border: 2, borderColor: '#4b5873', textColor: '#ffffff', textSize: 18, drag: true, through: false, auto: true });
const EXTRA = { color2: '#e0567f', grad: '', shape: '', borderStyle: '', title: '', titleColor: '#2f7de1', close: false, fit: '', dim: 0, blur: 0, pad: 0 };
let placed = null; // the design being dragged around on the real screen
async function designer() {
  if (state !== 'idle') return message('Stop the script before designing mini screens.', true);
  const all = JSON.parse(JSON.stringify(current.screens)).map((d) => ({ ...EXTRA, ...d, style: { ...d.style } }));
  let n = 1, showing = false, shot = 0;
  const get = () => all.find((s) => s.n === n);
  const saved = await openDialog((done) => {
    dlg.className = 'wide';
    const tabs = el('div', { className: 'tabs' }), form = el('div', { className: 'form' }), pic = el('img', { alt: 'Preview of the mini screen' }), stage = el('div', { className: 'stage' }, pic);
    const place = btn('Place it on my screen', 'ghost', async () => {
      try {
        showing = !showing;
        await api('POST', 'screens/preview?on=' + (showing ? 1 : 0), get());
      } catch (e) { showing = false; oops(e); }
      place.textContent = showing ? 'Hide it again' : 'Place it on my screen';
    });
    const update = () => {
      placed = get();
      clearTimeout(shot);
      shot = setTimeout(async () => {
        const d = get();
        if (!d) return;
        try { pic.src = (await api('POST', 'screens/picture', d)).image; if (showing) await api('POST', 'screens/preview?on=1', d); } catch (e) { oops(e); }
      }, 90);
    };
    const draw = () => {
      tabs.replaceChildren(...[1, 2, 3, 4].map((k) => { const t = btn('Screen ' + k, k === n ? 'on' : '', () => { n = k; draw(); }); if (all.some((s) => s.n === k)) t.classList.add('set'); return t; }));
      const d = get();
      stage.hidden = !d; place.hidden = !d;
      if (!d) {
        form.replaceChildren(el('p', { textContent: `Screen ${n} isn't set up yet. Blocks can still use it with the standard look.` }), btn('Set up screen ' + n, 'solid', () => { all.push({ ...newScreen(n), ...EXTRA, style: {} }); draw(); }));
        placed = null;
        if (showing) { showing = false; place.textContent = 'Place it on my screen'; api('POST', 'screens/preview?on=0', newScreen(n)).catch(() => {}); }
        return;
      }
      const field = (name, ...c) => el('label', { className: 'opt' }, el('span', { textContent: name }), ...c);
      const number = (key, min, max) => { const i = el('input', { type: 'number', min, max, value: d[key] }); i.dataset.key = key; i.oninput = () => { if (i.value !== '') { d[key] = Math.max(min, Math.min(max, Math.round(+i.value) || 0)); update(); } }; return i; };
      const slide = (key, max) => { const i = el('input', { type: 'range', min: 0, max, value: d[key] }); i.oninput = () => { d[key] = +i.value; update(); }; return i; };
      const colour = (key) => { const i = el('input', { type: 'color', value: d[key] }); i.oninput = () => { d[key] = i.value; if (key === 'color' && !d.grad) { d.back = d.pic = ''; sel.value = ''; } update(); }; return i; };
      const check = (key, text) => { const i = el('input', { type: 'checkbox', checked: d[key] }); i.onchange = () => { d[key] = i.checked; update(); }; return el('label', { className: 'chk' }, i, text); };
      const sel = el('select', {}, el('option', { value: '', textContent: 'plain color' }), ...PREMADE.map(([t, v]) => el('option', { value: v, textContent: t })), ...(d.pic ? [el('option', { value: 'pic', textContent: d.pic.split('|')[1] || 'your picture' })] : []), el('option', { value: 'file', textContent: 'your own picture or GIF…' }));
      sel.append(el('option', { value: 'grad', textContent: 'two colors fading' }));
      const choose = (list, now, set) => { const i = el('select', {}, ...list.map(([t, v]) => el('option', { value: v, textContent: t }))); i.value = now; i.onchange = () => { set(i.value); update(); }; return i; };
      const plain = (list, first) => list.map(([t, v]) => [t, v === first ? '' : v]);
      const line = (key, max) => { const i = el('input', { type: 'text', maxLength: max, value: d[key] }); i.oninput = () => { d[key] = i.value; update(); }; return i; };
      const st = d.style;
      const sslide = (key, max, min = 0) => { const i = el('input', { type: 'range', min, max, value: st[key] || 0 }); i.oninput = () => { st[key] = +i.value; update(); }; return i; };
      const scolour = (key, start) => { const i = el('input', { type: 'color', value: st[key] || start }); i.oninput = () => { st[key] = i.value; update(); }; return i; };
      const turn = (key, text) => { const i = btn(text, 'ghost' + (st[key] ? ' on' : ''), () => { st[key] = !st[key]; i.classList.toggle('on', st[key]); update(); }); i.ariaPressed = !!st[key]; return i; };
      const part = (name, ...c) => { const p = el('details', { open: designer.open === name }, el('summary', { textContent: name }), el('div', { className: 'form' }, ...c)); p.ontoggle = () => { if (p.open) { designer.open = name; for (const o of form.querySelectorAll('details')) if (o !== p) o.open = false; } }; return p; };
      const second = scolour('color2', d.textColor), tint = el('input', { type: 'checkbox', checked: !!st.color2 });
      tint.onchange = () => { st.color2 = tint.checked ? second.value : ''; update(); };
      second.oninput = () => { tint.checked = true; st.color2 = second.value; update(); };
      sel.value = d.pic ? 'pic' : d.back || (d.grad ? 'grad' : '');
      sel.onchange = async () => {
        if (sel.value === 'file') {
          try { const p = await uploadPicture(); if (p) { d.pic = p; d.back = d.grad = ''; } } catch (e) { oops(e); }
          draw();
        } else if (sel.value === 'grad') { d.grad = 'down'; d.back = d.pic = ''; draw(); } else if (sel.value !== 'pic') { d.back = sel.value; d.pic = d.grad = ''; draw(); }
      };
      if (!designer.open) designer.open = 'Place and size';
      form.replaceChildren(
        part('Place and size', field('Position', number('x', -20000, 20000), number('y', -20000, 20000)), field('Size', number('w', 20, 4000), number('h', 20, 4000)), field('Shape', choose(plain(SHAPES, 'round'), d.shape, (v) => { d.shape = v; })), ...(d.shape ? [] : [field('Corner roundness', slide('round', 100))]), field('Opacity', slide('opacity', 100))),
        part('Background', field('Background', sel), field(d.grad ? 'Colors' : 'Background color', colour('color'), ...(d.grad ? [colour('color2')] : [])), ...(d.grad ? [field('Fades', choose(GRADS, d.grad, (v) => { d.grad = v; }))] : []), ...(d.pic ? [field('Fit', choose(plain(FITS, 'cover'), d.fit, (v) => { d.fit = v; }))] : []), field('Darker', slide('dim', 90)), field('Blur', slide('blur', 30))),
        part('Border and title', field('Border', slide('border', 30), colour('borderColor')), field('Border style', choose(plain(BORDERS, 'solid'), d.borderStyle, (v) => { d.borderStyle = v; })), field('Title bar', line('title', 60), colour('titleColor'))),
        part('Text', field('Font', choose(plain(FONTS, 'segoe'), st.font || '', (v) => { st.font = v; })), field('Printed text', number('textSize', 5, 400), colour('textColor')), el('div', { className: 'turns' }, turn('bold', 'Bold'), turn('italic', 'Italic'), turn('under', 'Underline')),
          field('Line up', choose([['left', ''], ['center', 'center'], ['right', 'right']], st.align || '', (v) => { st.align = v; })), field('Outline', sslide('outline', 12), scolour('outlineColor', '#000000')), field('Shadow', sslide('shadow', 20), scolour('shadowColor', '#000000')), field('Glow', sslide('glow', 20)), field('Fade into another color', tint, second), field('Space between letters', sslide('spacing', 20)), field('Space around', slide('pad', 80))),
        part('What it does', check('auto', 'Show it when the script starts'), check('drag', 'I can drag it with the mouse'), check('close', 'It has a close button'), check('through', 'Clicks go through it')),
        btn('Remove this screen', 'ghost', () => { all.splice(all.indexOf(d), 1); draw(); }));
      update();
    };
    draw();
    designer.moved = (m) => { const d = all.find((s) => s.n === m.n); if (d) { d.x = m.x; d.y = m.y; for (const k of ['x', 'y']) { const i = form.querySelector(`[data-key=${k}]`); if (i && m.n === n) i.value = m[k]; } } };
    return [el('h3', { textContent: 'Mini screens' }), el('p', { textContent: 'Small windows that float over your other programs. Blocks in the Mini screen drawer write and draw on them.' }), tabs,
      el('div', { className: 'design' }, form, el('div', {}, stage, el('div', { className: 'row' }, place))), row(btn('Cancel', 'ghost', () => done(false)), btn('Save', 'solid', () => done(true)))];
  });
  clearTimeout(shot);
  placed = null; designer.moved = null;
  if (showing) api('POST', 'screens/preview?on=0', newScreen(1)).catch(() => {});
  if (saved) { current.screens = all.sort((a, b) => a.n - b.n); touch(); message('Mini screens saved.'); }
}
$('screens').onclick = () => designer().catch(oops);
function screenMoved(m) {
  if (designer.moved) return designer.moved(m);
  const d = current && current.screens.find((s) => s.n === m.n);
  if (d) { d.x = m.x; d.y = m.y; touch(); } // it opens where the person left it
}

// ---- skins and backgrounds ----
const backUrl = (name, w, h) => `/api/back/${name}?w=${w}&h=${h}&t=${token}`;
const isGif = (id) => /\.gif$/i.test((id || '').split('|')[0]);
const kind = (id) => (id.startsWith('m_') ? 'Moving versions of the normal ones' : 'More');
const SPEEDS = [['Slow', 'slow', 0.45], ['Normal', '', 1], ['Fast', 'fast', 2], ['Hold still', 'still', 0]];
const under = (id, w, h) => { const b = SCENES[id] ? SCENES[id].base : id; return PREMADE.some((x) => x[1] === b) ? `url("${backUrl(b, w, h)}") center/cover` : b; };
motion.busy(() => state !== 'idle');
function applyLook(l = settings) {
  const skin = SKINS[l.skin] ? l.skin : 'classic', own = l.backdrop === 'custom' && l.picture, id = BACKDROPS[l.backdrop] ? l.backdrop : 'dots', box = $('backdrop');
  if (ws.getTheme().name !== 'bc_' + skin) ws.setTheme(theme(skin));
  document.body.className = document.body.className.replace(/\bskin-\w+/g, '').trim() + ' skin-' + skin;
  wear(skin, COLORS, () => ws.isDragging());
  motion.speed((SPEEDS.find((x) => x[1] === (l.motion || '')) || SPEEDS[1])[2]);
  const css = own ? `url("${assetUrl(l.picture)}") center/cover` : under(id, Math.min(2560, Math.round(screen.width * devicePixelRatio) || 1600), Math.min(1600, Math.round(screen.height * devicePixelRatio) || 900));
  if (applyLook.css !== css) { applyLook.css = css; box.style.background = css; }
  const scene = own ? '' : SCENES[id] ? id : '';
  if (applyLook.scene !== scene) {
    if (applyLook.stop) applyLook.stop();
    applyLook.scene = scene; applyLook.stop = null; box.replaceChildren();
    if (scene) {
      const c = el('canvas'); box.append(c);
      applyLook.stop = play(c, SCENES[scene], () => { const w = box.clientWidth, h = box.clientHeight, k = Math.min(1, 1600 / w || 1); return [w * k, h * k]; }, backUrl);
    }
  }
  box.style.setProperty('--dim', own || BACKDROPS[id].dark ? (l.dim || 0) / 100 : 0);
}
$('look').onclick = async () => {
  const was = { ...settings }, l = { ...settings, skin: settings.skin || 'classic', backdrop: settings.backdrop || 'dots' };
  let note = '', stops = [];
  for (;;) {
    const act = await openDialog((done, box) => {
      box.className = 'lookbox';
      // Two sections, one shown at a time. It opens on the one that holds the current choice.
      const sections = (title, cls, items, now, choose) => {
        const boxes = [false, true].map(() => el('div', { className: 'looks ' + cls })), tabs = el('div', { className: 'turns', role: 'group', ariaLabel: title });
        const show = (k) => { boxes.forEach((b, i) => { b.hidden = i !== k; tabs.children[i].classList.toggle('on', i === k); tabs.children[i].setAttribute('aria-pressed', i === k); }); motion.refresh(); };
        ['Normal', 'Animated'].forEach((name, i) => tabs.append(btn(name, 'ghost', () => show(i))));
        let group = '';
        for (const it of items) {
          const t = btn('', 'tile' + (it.id === now ? ' on' : ''), () => { for (const b of boxes) for (const x of b.children) x.classList.toggle('on', x === t); choose(it.id); applyLook(l); });
          t.append(it.pic, it.name);
          if (it.group && it.group !== group) boxes[1].append(el('h5', { textContent: group = it.group }));
          boxes[+it.moves].append(t);
        }
        show(+items.some((it) => it.id === now && it.moves));
        return [el('div', { className: 'sect' }, el('h4', { textContent: title }), tabs), ...boxes];
      };
      const skins = Object.entries(SKINS).map(([id, s]) => {
        let pic;
        if (ALIVE[id]) { const [p, stop] = sample(id, SAMPLE); pic = p; stops.push(stop); } else pic = el('span', { className: 'chips' }, ...swatch(id).map((c) => { const i = el('i'); i.style.cssText = `background:${c.fill};border-color:${c.line}`; return i; }));
        return { id, name: s.name, pic, moves: !!ALIVE[id], group: ALIVE[id] && kind(id) };
      });
      const scene = (css) => { const i = el('span', { className: 'scene' }); i.style.background = css; return i; };
      const backs = Object.entries(BACKDROPS).map(([id, b]) => {
        const pic = scene(under(id, 240, 100));
        if (SCENES[id]) { const c = el('canvas'); pic.append(c); stops.push(play(c, SCENES[id], () => (c.offsetParent ? [240, 100] : [0, 0]), backUrl)); }
        return { id, name: b.name, pic, moves: !!SCENES[id], group: SCENES[id] && kind(id) };
      });
      if (l.picture) backs.unshift({ id: 'custom', name: 'Yours', pic: scene(`url("${assetUrl(l.picture)}") center/cover`), moves: isGif(l.picture) });
      const dim = el('input', { type: 'range', min: 0, max: 80, value: l.dim || 0, ariaLabel: 'Darken the background' });
      dim.oninput = () => { l.dim = +dim.value; applyLook(l); };
      const pace = el('select', { id: 'motion', ariaLabel: 'Animation speed' }, ...SPEEDS.map(([t, v]) => el('option', { value: v, textContent: t })));
      pace.value = l.motion || ''; pace.onchange = () => { l.motion = pace.value; applyLook(l); };
      return [el('h3', { textContent: 'Look' }), el('p', { textContent: note || 'This only changes how things look. Your scripts work the same.' }),
        ...sections('Block skins', 'skins', skins, l.skin, (id) => { l.skin = id; }), ...sections('Backgrounds', 'backs', backs, l.backdrop, (id) => { l.backdrop = id; }),
        el('div', { className: 'field' }, el('div', {}, 'Your own background', small('Any picture or GIF.')), btn('Choose a file…', 'ghost', () => done('file'))),
        el('div', { className: 'field' }, el('div', {}, 'Darken background', small('Makes blocks easier to see on a busy picture.')), dim),
        el('div', { className: 'field' }, el('div', {}, 'Animation speed', small('Animations pause while a script runs in another program. Your own GIFs keep their speed.')), pace),
        row(btn('Cancel', 'ghost', () => done(null)), btn('Save', 'solid', () => done('save')))];
    });
    stops.forEach((f) => f()); stops = [];
    if (act === 'file') {
      note = '';
      try { const p = await uploadPicture(); if (p) { l.picture = p; l.backdrop = 'custom'; applyLook(l); } } catch (e) { note = e.message; }
      continue;
    }
    if (act === 'save') { Object.assign(settings, { skin: l.skin, backdrop: l.backdrop, picture: l.picture || '', dim: l.dim || 0, motion: l.motion || '' }); api('PUT', 'settings', settings).catch(oops); } else applyLook(was);
    return;
  }
};

// ---- run, settings, code pane ----
$('run').onclick = async () => {
  $('run').blur();
  try {
    if (state !== 'idle') return await api('POST', 'stop');
    Blockly.hideChaff();
    program = build();
    await sync();
    await api('POST', 'run');
  } catch (e) { oops(e); }
};
$('undo').onclick = () => ws.undo(false);
$('redo').onclick = () => ws.undo(true);
function showCode() { $('codepane').hidden = !settings.showCode; $('code').ariaPressed = String(settings.showCode); Blockly.svgResize(ws); }
$('code').onclick = () => { settings.showCode = !settings.showCode; showCode(); api('PUT', 'settings', settings).catch(oops); };
$('settings').onclick = async () => {
  let key = settings.startKey, secs = settings.countdown, note = '', labs = !!settings.labs;
  for (;;) {
    const r = await openDialog((done) => {
      const c = el('input', { type: 'number', min: 0, max: 30, value: secs, ariaLabel: 'Countdown in seconds' });
      c.oninput = () => { secs = Math.max(0, Math.min(30, Math.round(+c.value || 0))); };
      const lab = el('input', { type: 'checkbox', checked: labs, id: 'labs' });
      lab.onchange = () => { labs = lab.checked; };
      return [el('h3', { textContent: 'Settings' }),
        el('div', { className: 'field' }, el('div', {}, 'Start and stop key', el('small', { textContent: 'Works in any program, even when this window is hidden.' })), btn(label(key), 'ghost', () => done('key'))),
        el('div', { className: 'field' }, el('div', {}, 'Countdown after pressing Start', el('small', { textContent: 'Seconds to switch to another window. The key above starts at once.' })), c),
        el('label', { className: 'field' }, el('div', {}, 'Experimental blocks', el('small', { textContent: 'Adds the 3D tracking drawer. These blocks make guesses and can be wrong. When this is off, scripts skip them.' })), lab),
        el('div', { className: 'field' }, el('div', {}, 'Version ' + myVersion, el('small', { textContent: note || 'The app looks for updates by itself.' })), btn('Check for updates', 'ghost', () => done('check'))),
        row(btn('Cancel', 'ghost', () => done(null)), btn('Save', 'solid', () => done('save')))];
    });
    if (r === 'check') {
      try {
        const u = await api('POST', 'update/check');
        if (u.found) { update = u.found; $('update').hidden = false; return askUpdate(); }
        note = 'You have the newest version.';
      } catch (e) { note = e.message.charAt(0).toUpperCase() + e.message.slice(1) + '.'; }
      continue;
    }
    if (r === 'key') {
      const k = await chooseKey(key, { title: 'Press the new start and stop key' });
      if (k === 'F8') message('F8 is used for picking spots. Choose another key.', true); else if (k) key = k;
      continue;
    }
    if (r === 'save') {
      settings.startKey = key; settings.countdown = secs;
      if (labs !== !!settings.labs) { settings.labs = labs; showLabs(); refresh(); message(labs ? 'Experimental blocks are on. Look for the 3D tracking drawer.' : 'Experimental blocks are off.'); }
      $('runkey').textContent = label(key);
      api('PUT', 'settings', settings).catch(oops);
    }
    return;
  }
};

function showLabs() { ws.updateToolbox(toolbox(settings.labs)); }
const tracking = createTracking({ api, openDialog, message, oops, confirmBox, ask,
  getSettings: () => ({ ...settings, keyName: label(settings.startKey) }),
  saveSettings: (o) => { Object.assign(settings, o); api('PUT', 'settings', settings).catch(oops); } });
hooks.chooseWorld = (now) => (state === 'idle' ? tracking.open(true, now) : null);

function setState(d) {
  const was = state;
  state = d.state;
  document.body.classList.toggle('live', state !== 'idle');
  $('runlabel').textContent = state === 'idle' ? 'Start' : 'Stop';
  if (state === 'countdown') message(`Starting in ${d.left}… switch to the window you want to control.`);
  if (state === 'idle') setTimeout(offerUpdate, 400);
  if (state === 'running' && was !== 'running') message(`Running. Press ${label(settings.startKey)} to stop.`);
  if (state === 'idle' && was !== 'idle') { mark([]); if (!$('foot').classList.contains('warn')) message('Stopped.'); }
}

// ---- updates ----
let update = null, asked = '', myVersion = '';
function offerUpdate() {
  if (!update) return;
  $('update').hidden = false;
  // Never interrupt a running script or something the person is in the middle of.
  if (asked === update.version || state !== 'idle' || preview.running || dlgDone || ws.isDragging() || !document.body.dataset.ready) return;
  askUpdate();
}
async function askUpdate() {
  asked = update.version;
  const yes = await openDialog((done) => [el('h3', { textContent: `Update to version ${update.version}?` }),
    el('p', { textContent: `You have version ${myVersion}. The app will close and reopen by itself, and your scripts stay as they are.` }),
    ...(update.notes ? [el('div', { className: 'notes', textContent: update.notes })] : []),
    row(btn('Later', 'ghost', () => done(false)), btn('Update now', 'solid', () => done(true)))]);
  if (!yes) return;
  if (state !== 'idle') return message('Stop the script before updating.', true);
  try {
    await save();
    dlg.dataset.locked = '1';
    openDialog(() => [el('h3', { textContent: 'Updating' }), el('p', { id: 'updpct', textContent: 'Downloading…' })]);
    await api('POST', 'update/install');
    $('updpct').textContent = 'Done. Reopening…';
    setTimeout(() => window.close(), 1500); // only matters when the editor runs in a browser window
  } catch (e) {
    delete dlg.dataset.locked;
    if (dlgDone) dlgDone(null);
    oops(e);
  }
}
$('update').onclick = askUpdate;

// ---- preview ----
const LOOKS = /"op":"(pixel_is|color_at|find_image|image_visible|scr_view)"/;
const preview = createPreview({ api, onError: oops, onMark: mark,
  async start() {
    if (state !== 'idle') throw new Error('stop the script first');
    Blockly.hideChaff();
    program = build();
    await sync();
    return LOOKS.test(JSON.stringify(program));
  } });

function listen() {
  const es = new EventSource('/api/events?t=' + token);
  es.onmessage = (m) => {
    const { type, data } = JSON.parse(m.data);
    if (type === 'sim') preview.handle(data);
    if (type === 'state') setState(data);
    if (type === 'active') mark(data);
    if (type === 'track') tracking.handle(data);
    if (type === 'update') { update = data; offerUpdate(); }
    if (type === 'updating') { const n = $('updpct'); if (n) n.textContent = `Downloading… ${data}%`; }
    if (type === 'audio') sound.handle(data, assetUrl).catch(oops).finally(() => { if (data.id) api('POST', 'audio/done?id=' + data.id).catch(() => {}); });
    if (type === 'screenmoved') screenMoved(data);
    if (type === 'log') message(data.text, data.level === 'warn');
  };
}

(async () => {
  settings = await api('GET', 'settings');
  $('runkey').textContent = label(settings.startKey);
  showCode();
  if (settings.labs) showLabs();
  applyLook();
  scripts = await api('GET', 'scripts');
  if (!scripts.length) for (const t of templates.slice(0, 2)) await create(t.name, t.ws, false);
  drawList();
  listen();
  let first = scripts.find((s) => s.id === settings.last) || scripts[0];
  try { await openScript(first.id); } catch (e) { oops(e); }
  document.body.dataset.ready = '1';
  const u = await api('GET', 'update');
  myVersion = u.version;
  if (u.updated) message(`Updated to version ${u.version}.`);
  if (u.found) { update = u.found; offerUpdate(); }
})().catch(oops);
