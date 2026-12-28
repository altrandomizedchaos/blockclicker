// 3D tracking: recording a walk, looking at the world it found, and keeping it only if the person wants to.
const el = (tag, props = {}, ...kids) => { const n = Object.assign(document.createElement(tag), props); n.append(...kids); return n; };
const btn = (text, cls, onclick) => el('button', { textContent: text, className: cls, type: 'button', onclick });
const row = (...b) => el('div', { className: 'row' }, ...b);
const small = (text) => el('small', { textContent: text });
const meters = (v) => (Math.abs(v) < 10 ? v.toFixed(1) : Math.round(v)) + ' m';

// viewer draws a world's points on a canvas. Drag to turn it, use the wheel to come closer.
export function viewer(world) {
  const W = 640, H = 400, cv = el('canvas', { width: W, height: H, className: 'world', tabIndex: 0, ariaLabel: 'The 3D world. Drag to turn it.' }), g = cv.getContext('2d');
  const pts = world.points || [], path = world.path || [];
  const mid = (k, l, a = 0.02) => { const v = l.map((p) => p[k]).sort((x, y) => x - y); return v.length ? [v[Math.floor(v.length * a)], v[Math.ceil(v.length * (1 - a)) - 1]] : [0, 0]; };
  const [y0, y1] = mid(1, pts), span = (k, i) => { const [a, b] = mid(k, pts), w = path.map((p) => p[i]); return [Math.min(a, ...w), Math.max(b, ...w)]; };
  const [x0, x1] = span(0, 1), [z0, z1] = span(2, 3);
  const c = [(x0 + x1) / 2, (y0 + y1) / 2, (z0 + z1) / 2], size = Math.max(4, Math.hypot(x1 - x0, z1 - z0));
  const floor = -world.floor;
  let yaw = -0.6, pitch = 0.7, dist = size * 1.15, colour = 'real', cut = true, raf = 0, top = false;
  const heat = (t) => { const h = (1 - Math.max(0, Math.min(1, t))) * 4.2; return [0, 1, 2].map((i) => Math.round(255 * Math.max(0, Math.min(1, Math.abs(((h + [0, 4, 2][i]) % 6) - 3) - 1)))); };
  function draw() {
    raf = 0;
    const img = g.createImageData(W, H), d = new Uint32Array(img.data.buffer), deep = new Float32Array(W * H).fill(1e9);
    d.fill(0xff1c120e);
    const pi = top ? Math.PI / 2 : pitch, sy = Math.sin(yaw), cy = Math.cos(yaw), sp = Math.sin(pi), cp = Math.cos(pi), f = H * 1.1;
    const put = (x, y, z, r, gr, b, big, over) => {
      const a = x - c[0], h = y - c[1], q = z - c[2];
      const u = a * cy + q * sy, w = -a * sy + q * cy;
      const v = h * cp + w * sp, e = dist + w * cp - h * sp; // looked at from above and behind
      if (e < 0.2) return;
      const X = Math.round(W / 2 + (f * u) / e), Y = Math.round(H / 2 - (f * v) / e), s = Math.max(0, Math.min(3, Math.round(big / e)));
      const col = (0xff << 24) | (b << 16) | (gr << 8) | r;
      for (let j = Y - s; j <= Y + s; j++) for (let i = X - s; i <= X + s; i++) {
        if (i < 0 || j < 0 || i >= W || j >= H) continue;
        const k = j * W + i, near = over ? e - 1000 : e;
        if (near < deep[k]) { deep[k] = near; d[k] = col; }
      }
    };
    for (let x = Math.ceil(x0); x <= x1; x++) for (let z = z0; z <= z1; z += 0.15) put(x, floor, z, 45, 58, 82, 0);
    for (let z = Math.ceil(z0); z <= z1; z++) for (let x = x0; x <= x1; x += 0.15) put(x, floor, z, 45, 58, 82, 0);
    for (const p of pts) {
      if (cut && p[1] > floor + 2.6) continue; // the ceiling would hide everything
      const q = colour === 'real' ? [3, 4, 5].map((i) => Math.min(255, 40 + p[i] * 1.1)) : heat((p[1] - floor) / 3);
      put(p[0], p[1], p[2], q[0], q[1], q[2], dist * 1.7);
    }
    for (let i = 1; i < path.length; i++) {
      const a = path[i - 1], b = path[i], n = Math.max(1, Math.ceil(Math.hypot(b[1] - a[1], b[3] - a[3]) / 0.05));
      for (let k = 0; k < n; k++) put(a[1] + ((b[1] - a[1]) * k) / n, floor + 0.1, a[3] + ((b[3] - a[3]) * k) / n, 90, 210, 255, 4, true);
    }
    if (path.length) { const a = path[0], b = path[path.length - 1]; put(a[1], floor + 0.1, a[3], 90, 230, 130, dist * 3, true); put(b[1], floor + 0.1, b[3], 255, 210, 60, dist * 3, true); }
    g.putImageData(img, 0, 0);
  }
  const redraw = () => { if (!raf) raf = requestAnimationFrame(draw); };
  let from = null;
  cv.onpointerdown = (e) => { from = [e.clientX, e.clientY]; cv.setPointerCapture(e.pointerId); };
  cv.onpointermove = (e) => { if (!from) return; yaw += (e.clientX - from[0]) / 160; if (!top) pitch = Math.max(0, Math.min(1.57, pitch + (e.clientY - from[1]) / 200)); from = [e.clientX, e.clientY]; redraw(); };
  cv.onpointerup = cv.onpointercancel = () => { from = null; };
  cv.onwheel = (e) => { e.preventDefault(); dist = Math.max(1, Math.min(size * 5, dist * Math.exp(e.deltaY / 900))); redraw(); };
  cv.onkeydown = (e) => { const m = { ArrowLeft: [-0.1, 0], ArrowRight: [0.1, 0], ArrowUp: [0, 0.1], ArrowDown: [0, -0.1] }[e.key]; if (!m) return; e.preventDefault(); yaw += m[0]; pitch = Math.max(0, Math.min(1.57, pitch + m[1])); redraw(); };
  const tog = (on, off, start, set) => { let v = start; const b = btn(v ? on : off, 'ghost', () => { v = !v; b.textContent = v ? on : off; set(v); redraw(); }); return b; };
  const bar = el('div', { className: 'viewbar' }, tog('Look from the side', 'Look from above', false, (v) => { top = v; if (v) yaw = 0; }), tog('Show real colors', 'Color by height', false, (v) => { colour = v ? 'height' : 'real'; }), tog('Show the ceiling', 'Hide the ceiling', true, (v) => { cut = v; }));
  const facts = [['Walked', meters(world.walked)], ['Time', Math.round(world.secs) + ' s'], ['Area', `${meters(x1 - x0)} by ${meters(z1 - z0)}`], ['Points', (world.count || pts.length).toLocaleString('en')], ['How sure', Math.round(world.trust * 100) + '%']];
  redraw();
  return el('div', { className: 'worldbox' }, cv, el('dl', { className: 'facts' }, ...facts.map(([k, v]) => el('div', {}, el('dt', { textContent: k }), el('dd', { textContent: v })))),
    small('Green is where you started, yellow is where you stopped, and blue is your path. Drag to turn it.'), bar);
}

export function createTracking({ api, openDialog, message, oops, confirmBox, ask, getSettings, saveSettings }) {
  let live = null, asking = false;

  // review shows a new recording. It is thrown away unless the person saves it.
  async function review() {
    if (asking) return;
    asking = true;
    try {
      const world = await api('GET', 'worlds/fresh');
      for (;;) {
        const name = el('input', { type: 'text', maxLength: 60, value: 'My 3D world', ariaLabel: 'Name' });
        const act = await openDialog((done, dlg) => {
          dlg.className = 'wide';
          return [el('h3', { textContent: 'Save this 3D world?' }), el('p', { textContent: 'This is what the app thinks you walked through. It has not been saved. If you save it, it stays on this computer.' }), viewer(world),
            el('label', { className: 'opt' }, el('span', { textContent: 'Name' }), name), row(btn("Don't save", 'ghost', () => done('drop')), btn('Save', 'solid', () => done('keep')))];
        });
        if (act === 'keep') { try { await api('POST', 'track/keep', { name: name.value }); message('3D world saved.'); } catch (e) { oops(e); continue; } return; }
        if (act === 'drop' || await confirmBox('Throw this recording away?', 'It has not been saved.', "Don't save")) { await api('POST', 'track/drop'); message('The recording was not saved.'); return; }
      }
    } catch (e) { oops(e); } finally { asking = false; }
  }

  async function show(id) {
    try {
      const w = await api('GET', 'worlds/' + id);
      return await openDialog((done, dlg) => { dlg.className = 'wide'; return [el('h3', { textContent: w.name }), viewer(w), row(btn('Back', 'solid', () => done(null)))]; });
    } catch (e) { oops(e); }
  }

  async function record() {
    const s = getSettings(), o = { fov: s.fov || 90, speed: s.speed || 4.3, window: true, keys: 'both' };
    const yes = await openDialog((done) => {
      const pick = (...list) => { const i = el('select'); for (const [t, v] of list) i.append(el('option', { textContent: t, value: v })); return i; };
      const area = pick(['The window in front', '1'], ['My whole main screen', '']), keys = pick(['W A S D or arrow keys', 'both'], ['Only W A S D', 'wasd'], ['Only arrow keys', 'arrows']);
      const num = (v, min, max, step) => el('input', { type: 'number', value: v, min, max, step });
      const fov = num(o.fov, 30, 150, 1), speed = num(o.speed, 0.1, 100, 0.1);
      const f = (t, d, i) => el('label', { className: 'field' }, el('div', {}, t, small(d)), i);
      return [el('h3', { textContent: 'Record a 3D world' }),
        el('p', { textContent: 'Walk through a 3D game or program, and the app estimates the world and your path.' }),
        el('div', { className: 'notes' }, 'While it records, the app looks at the picture and at these keys only: the movement keys, Space, Shift and Ctrl. No pictures or video are kept, nothing leaves this computer, and at the end you choose whether to save the result.'),
        f('What to watch', 'Whatever is in front four seconds after you start.', area), f('Keys you walk with', '', keys), f('How wide the view is', 'In degrees. Many games call this FOV.', fov), f('Walking speed', 'Meters per second. 4.3 suits many games, 1.4 is a real walk.', speed),
        small('It works best when you walk and look around calmly, and not right up against walls.'),
        row(btn('Cancel', 'ghost', () => done(null)), btn('Start recording', 'solid', () => { Object.assign(o, { window: !!area.value, keys: keys.value, fov: +fov.value || 90, speed: +speed.value || 4.3 }); done(true); }))];
    });
    if (!yes) return;
    if (o.fov !== s.fov || o.speed !== s.speed) saveSettings({ fov: o.fov, speed: o.speed });
    message('Switch to your 3D game now.');
    try { await api('POST', 'track/start', o); recording(); message('Recording.'); } catch (e) { oops(e); }
  }
  function recording() {
    openDialog((done, dlg) => {
      dlg.dataset.locked = '1';
      const p = el('div', { className: 'press', textContent: 'Starting…' });
      live = { p, done };
      return [el('h3', { textContent: 'Recording' }), el('p', { textContent: `Walk around in your game. Press ${getSettings().keyName} to stop.` }), p, row(btn('Stop recording', 'solid', () => api('POST', 'track/stop').catch(oops)))];
    });
  }
  function handle(d) {
    if (d.left) return message(`Recording starts in ${d.left}… switch to your 3D game.`);
    if (d.on) {
      const text = `${Math.round(d.secs || 0)} s · ${meters(d.walked || 0)} walked · ${(d.points || 0).toLocaleString('en')} points · ${d.trust < 0.35 && d.secs > 2 ? 'lost, look at something with detail' : 'tracking'}`;
      if (live) live.p.textContent = text; else if (d.script) message('3D tracking: ' + text);
      return;
    }
    if (live) { const l = live; live = null; delete document.getElementById('dlg').dataset.locked; l.done(null); }
    if (d.fresh) review(); else if (!d.script) message('The recording was too short to find a 3D world. Walk around a little longer.', true);
  }

  // open lists the saved worlds. With pick it is used to choose one for a block.
  async function open(pick, now) {
    for (;;) {
      const { worlds } = await api('GET', 'track');
      const act = await openDialog((done) => {
        const list = el('div', { className: 'worlds' }, ...worlds.map((w) => {
          const main = btn('', 'tile', () => done([pick ? 'use' : 'show', w])); main.append(el('b', { textContent: w.name }), small(`${new Date(w.made).toLocaleDateString()} · ${meters(w.walked)} walked · ${w.count.toLocaleString('en')} points`));
          main.classList.toggle('on', !!now && now.startsWith(w.id));
          return el('div', { className: 'worldrow' }, main, btn('View', 'ghost', () => done(['show', w])), btn('Delete', 'ghost', () => done(['delete', w])));
        }));
        return [el('h3', { textContent: pick ? 'Choose a 3D world' : '3D worlds' }), el('p', { textContent: worlds.length ? 'Only worlds you chose to save are here.' : 'You have not saved any 3D worlds yet.' }), list,
          row(btn('Close', 'ghost', () => done(null)), btn('Record a 3D world', 'solid', () => done(['record'])))];
      });
      if (!act) return null;
      const [what, w] = act;
      if (what === 'record') { record(); return null; }
      if (what === 'use') return `${w.id}|${w.name.replace(/\|/g, ' ')}`;
      if (what === 'show') await show(w.id);
      if (what === 'delete' && await confirmBox(`Delete “${w.name}”?`, 'Blocks that use it will stop working.', 'Delete')) await api('DELETE', 'worlds/' + w.id).catch(oops);
    }
  }
  return { open, handle, review };
}
