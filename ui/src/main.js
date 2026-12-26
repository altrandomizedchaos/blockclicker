import { Blockly, hooks, toolbox, templates, compile, toLines } from './blocks.js';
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
    dlg.replaceChildren(...build(dlgDone));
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
const theme = Blockly.Theme.defineTheme('bc', {
  base: Blockly.Themes.Zelos, name: 'bc',
  blockStyles: { math_blocks: { colourPrimary: '#3f9b46', colourSecondary: '#5bb262', colourTertiary: '#2f7a35' }, text_blocks: { colourPrimary: '#3f9b46', colourSecondary: '#5bb262', colourTertiary: '#2f7a35' }, variable_blocks: { colourPrimary: '#d9572b', colourSecondary: '#e47c58', colourTertiary: '#ad4320' } },
  fontStyle: { family: '"Segoe UI",system-ui,sans-serif', weight: '600', size: 11 },
});
const ws = Blockly.inject('editor', {
  toolbox, theme, renderer: 'zelos', media: 'media/', trashcan: true, sounds: false,
  zoom: { controls: true, wheel: false, startScale: 0.85, maxScale: 1.6, minScale: 0.4 },
  grid: { spacing: 28, length: 2, colour: '#cfd5e1', snap: false }, move: { scrollbars: true, drag: true, wheel: true },
});
ws.addChangeListener(Blockly.Events.disableOrphans); // loose blocks look faded, because they don't run
ws.addChangeListener((e) => {
  if (loading || !current || e.isUiEvent || e.type === Blockly.Events.FINISHED_LOADING) return;
  dirty = true;
  $('saved').textContent = 'Saving…';
  clearTimeout(timer);
  timer = setTimeout(() => save().catch(() => {}), 250);
  refresh();
});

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
  program = compile(ws);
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
  const body = { name, workspace: Blockly.serialization.workspaces.save(ws) };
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

async function openScript(id) {
  if (current && current.id === id) return;
  const mine = ++opening;
  if (current) await save();
  if (state !== 'idle') await api('POST', 'stop');
  const s = await api('GET', 'scripts/' + id);
  if (mine !== opening) return; // another script was clicked meanwhile
  if (dirty) await save();
  loading = true;
  Blockly.Events.disable();
  try {
    ws.clear();
    Blockly.serialization.workspaces.load(s.workspace || {}, ws);
  } catch (e) {
    current = null; ws.clear(); program = { hats: [] };
    throw new Error(`“${s.name}” could not be opened, so it was left as it is on disk. ${e.message}`);
  } finally { Blockly.Events.enable(); loading = false; }
  current = { id, name: s.name };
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
async function create(name, workspace, open = true) {
  const s = await api('POST', 'scripts', { name: freeName(name), workspace });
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
    if (pick === 'copy') await create(s.name + ' copy', (await api('GET', 'scripts/' + s.id)).workspace);
    if (pick === 'export') {
      const full = await api('GET', 'scripts/' + s.id);
      const url = URL.createObjectURL(new Blob([JSON.stringify({ blockclicker: 1, name: full.name, workspace: full.workspace }, null, 1)], { type: 'application/json' }));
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
    await api('PUT', 'scripts/' + s.id, { name, workspace: full.workspace });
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
    await create(String(j.name || f.name.replace(/\.json$/i, '')).slice(0, 60), j.workspace);
  } catch (e) { oops(e); }
};

// ---- run, settings, code pane ----
$('run').onclick = async () => {
  $('run').blur();
  try {
    if (state !== 'idle') return await api('POST', 'stop');
    Blockly.hideChaff();
    program = compile(ws);
    await sync();
    await api('POST', 'run');
  } catch (e) { oops(e); }
};
$('undo').onclick = () => ws.undo(false);
$('redo').onclick = () => ws.undo(true);
function showCode() { $('codepane').hidden = !settings.showCode; $('code').ariaPressed = String(settings.showCode); Blockly.svgResize(ws); }
$('code').onclick = () => { settings.showCode = !settings.showCode; showCode(); api('PUT', 'settings', settings).catch(oops); };
$('settings').onclick = async () => {
  let key = settings.startKey, secs = settings.countdown, note = '';
  for (;;) {
    const r = await openDialog((done) => {
      const c = el('input', { type: 'number', min: 0, max: 30, value: secs, ariaLabel: 'Countdown in seconds' });
      c.oninput = () => { secs = Math.max(0, Math.min(30, Math.round(+c.value || 0))); };
      return [el('h3', { textContent: 'Settings' }),
        el('div', { className: 'field' }, el('div', {}, 'Start and stop key', el('small', { textContent: 'Works in any program, even when this window is hidden.' })), btn(label(key), 'ghost', () => done('key'))),
        el('div', { className: 'field' }, el('div', {}, 'Countdown after pressing Start', el('small', { textContent: 'Seconds to switch to another window. The key above starts at once.' })), c),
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
      $('runkey').textContent = label(key);
      api('PUT', 'settings', settings).catch(oops);
    }
    return;
  }
};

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
  if (asked === update.version || state !== 'idle' || dlgDone || ws.isDragging() || !document.body.dataset.ready) return;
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

function listen() {
  const es = new EventSource('/api/events?t=' + token);
  es.onmessage = (m) => {
    const { type, data } = JSON.parse(m.data);
    if (type === 'state') setState(data);
    if (type === 'active') mark(data);
    if (type === 'update') { update = data; offerUpdate(); }
    if (type === 'updating') { const n = $('updpct'); if (n) n.textContent = `Downloading… ${data}%`; }
    if (type === 'log') message(data.text, data.level === 'warn');
  };
}

(async () => {
  settings = await api('GET', 'settings');
  $('runkey').textContent = label(settings.startKey);
  showCode();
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
