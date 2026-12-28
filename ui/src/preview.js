// The preview: a small pretend desktop that shows what a script would do.
import { label } from './keys.js';

const $ = (id) => document.getElementById(id);
const BTN = { left: 'Left', right: 'Right', middle: 'Middle', back: 'Back', forward: 'Forward' };
const HUE = { left: '#ffd23f', right: '#ff7a59', middle: '#6ee7ff', back: '#b9a5ff', forward: '#9be88a' };
const LIFE = 700; // how long a click stays visible, in ms

export function createPreview({ api, start, onMark, onError }) {
  const box = $('preview'), desk = $('simdesk'), cv = $('simink'), g = cv.getContext('2d'), log = $('simlog');
  let area = null, running = false, pos = { x: 0, y: 0 }, press = {}, keys = new Set(), clicks = [], trail = [], rows = [], raf = 0, typed = '', run = 0;

  // ---- what it did, as readable lines ----
  function line(kind, text, t) {
    const last = rows[rows.length - 1];
    if (last && last.kind === kind && (kind === 'glide' || last.text === text)) {
      last.text = text;
      if (kind !== 'glide') last.n++;
      last.li.lastChild.textContent = text + (last.n > 1 ? `  ×${last.n}` : '');
    } else {
      const li = document.createElement('li'), time = document.createElement('time'), span = document.createElement('span');
      time.textContent = t.toFixed(1) + 's'; span.textContent = text;
      li.append(time, span); log.append(li);
      rows.push({ kind, text, n: 1, li });
      if (rows.length > 60) rows.shift().li.remove();
    }
  }
  // The small steps of a glide make one line. Separate moves get their own.
  let step = null;
  function move(a, text) {
    const last = rows[rows.length - 1], near = step && last && last.kind === 'glide' && a.t - step.t < 0.06 && Math.hypot(a.x - step.x, a.y - step.y) < area.w * 0.12;
    if (near) { line('glide', text, a.t); last.steps++; } else { if (last && last.kind === 'glide') last.kind = 'moved'; line('glide', text, a.t); rows[rows.length - 1].steps = 1; }
    step = a;
  }
  // "Click at" jumps and then clicks; the click's own line already says where.
  function hop(a) {
    const last = rows[rows.length - 1];
    if (last && last.kind === 'glide' && last.steps === 1 && step.x === a.x && step.y === a.y) { rows.pop(); last.li.remove(); }
  }
  function show(a) {
    const at = `${a.x}, ${a.y}`;
    if (a.k !== 'text') typed = '';
    if (a.k === 'move') { trail.push({ x: a.x, y: a.y, at: performance.now() }); if (!Object.keys(press).length) move(a, `Move to ${at}`); }
    if (a.k === 'down') { hop(a); step = null; press[a.w] = a; clicks.push({ x: a.x, y: a.y, b: a.w, at: performance.now() }); }
    if (a.k === 'up') {
      const d = press[a.w]; delete press[a.w];
      if (!d) return;
      if (d.x === a.x && d.y === a.y) line('click', `${BTN[a.w] || a.w} click at ${at}`, d.t);
      else line('drag', `${BTN[a.w] || a.w} drag from ${d.x}, ${d.y} to ${at}`, d.t);
    }
    if (a.k === 'scroll') line('scroll', `Scroll ${a.w}`, a.t);
    if (a.k === 'keydown') { if (!keys.has(a.w)) line('key', `Press ${label(a.w)}`, a.t); keys.add(a.w); }
    if (a.k === 'keyup') keys.delete(a.w);
    if (a.k === 'say') line('say', `Message: ${a.w}`, a.t);
    if (a.k === 'info' || a.k === 'warn') line('note', a.w, a.t);
    if (a.k === 'text') {
      if (!typed) line('type', '', a.t);
      typed += a.w;
      const last = rows[rows.length - 1];
      last.text = `Type “${typed.length > 80 ? '…' + typed.slice(-80) : typed}”`;
      last.li.lastChild.textContent = last.text;
    }
  }

  // ---- drawing ----
  const scale = () => cv.clientWidth / area.w;
  function fit() {
    if (!area || box.hidden) return;
    desk.style.aspectRatio = `${area.w} / ${area.h}`;
    const r = devicePixelRatio || 1;
    cv.width = Math.round(desk.clientWidth * r); cv.height = Math.round(desk.clientHeight * r);
    draw();
  }
  function place(img, s) {
    const pc = (v, of) => (100 * v) / of + '%';
    Object.assign(img.style, { left: pc(s.x - area.x0, area.w), top: pc(s.y - area.y0, area.h), width: pc(s.w, area.w), height: pc(s.h, area.h), opacity: s.o, zIndex: s.n });
  }
  function draw() {
    raf = 0;
    if (!area || box.hidden) return;
    const now = performance.now(), k = scale(), r = devicePixelRatio || 1;
    clicks = clicks.filter((c) => now - c.at < LIFE).slice(-40);
    trail = trail.filter((p) => now - p.at < LIFE).slice(-200);
    g.setTransform(r, 0, 0, r, 0, 0);
    g.clearRect(0, 0, cv.width, cv.height);
    const X = (x) => (x - area.x0) * k, Y = (y) => (y - area.y0) * k;
    g.lineCap = 'round'; g.lineWidth = 2; g.strokeStyle = '#ffffff';
    for (let i = 1; i < trail.length; i++) {
      g.globalAlpha = 0.6 * (1 - (now - trail[i].at) / LIFE);
      g.beginPath(); g.moveTo(X(trail[i - 1].x), Y(trail[i - 1].y)); g.lineTo(X(trail[i].x), Y(trail[i].y)); g.stroke();
    }
    for (const c of clicks) {
      const p = (now - c.at) / LIFE;
      g.globalAlpha = 1 - p; g.lineWidth = 3; g.strokeStyle = HUE[c.b] || HUE.left;
      g.beginPath(); g.arc(X(c.x), Y(c.y), 4 + 16 * p, 0, 7); g.stroke();
    }
    g.globalAlpha = 1;
    const x = X(pos.x), y = Y(pos.y), held = Object.keys(press)[0];
    if (held) { g.fillStyle = HUE[held] || HUE.left; g.beginPath(); g.arc(x, y, 7, 0, 7); g.fill(); }
    g.beginPath(); // the pointer
    for (const [dx, dy] of [[0, 0], [0, 15], [3.6, 11.8], [6.2, 17.4], [8.6, 16.3], [6.1, 10.9], [10.8, 10.6]]) g.lineTo(x + dx, y + dy);
    g.closePath(); g.fillStyle = '#fff'; g.strokeStyle = '#111'; g.lineWidth = 1.2; g.fill(); g.stroke();
    if (clicks.length || trail.length) raf = requestAnimationFrame(draw);
  }
  const redraw = () => { if (!raf) raf = requestAnimationFrame(draw); };

  function setRunning(on) {
    if (on === running) return;
    running = on;
    box.classList.toggle('on', on);
    $('simplay').textContent = on ? 'Stop preview' : 'Play preview';
    if (!on) { press = {}; keys.clear(); onMark([]); }
  }
  function chips() {
    const names = [...Object.keys(press).map((b) => (BTN[b] || b) + ' button'), ...[...keys].map(label)];
    $('simheld').textContent = names.length ? 'Holding: ' + names.join(' + ') : '';
  }
  const count = (n, one) => `${n.toLocaleString('en-US')} ${one}${n === 1 ? '' : 's'}`;

  function frame(d) {
    if (!area) return;
    const atEnd = log.scrollHeight - log.scrollTop - log.clientHeight < 30;
    d.acts = d.acts || [];
    d.acts.forEach(show);
    if (d.acts.length >= 300) { press = {}; keys.clear(); } // some were left out, so a release may be missing
    if (atEnd) log.scrollTop = log.scrollHeight;
    pos = { x: d.x, y: d.y };
    const c = d.counts;
    $('simsum').textContent = `${d.t.toFixed(1)}s   ${count(c.down || 0, 'click')}   ${count((c.keydown || 0) + (c.text || 0), 'key')}   Pointer ${d.x}, ${d.y}`;
    chips();
    const seen = new Set();
    for (const s of d.screens) {
      seen.add(String(s.n));
      let img = desk.querySelector(`img[data-n="${s.n}"]`);
      if (!img) { if (!s.img) continue; img = document.createElement('img'); img.dataset.n = s.n; img.alt = ''; img.draggable = false; desk.append(img); }
      if (s.img) img.src = s.img;
      place(img, s);
    }
    for (const img of desk.querySelectorAll('img[data-n]')) if (!seen.has(img.dataset.n)) img.remove();
    redraw();
  }

  // ---- controls ----
  function use(d) {
    area = d; pos = { x: d.x, y: d.y };
    $('simpic').hidden = !d.image;
    if (d.image) $('simpic').src = d.image;
    $('simreal').textContent = d.image ? 'Use a plain desktop' : 'Use a picture of my screen';
    fit();
  }
  async function play() {
    try {
      if (running) return await api('POST', 'sim/stop');
      const mine = ++run;
      if (!area) use(await api('POST', 'sim/open'));
      log.replaceChildren(); rows = []; clicks = []; trail = []; press = {}; keys.clear(); typed = ''; step = null;
      const looks = await start();
      if (mine !== run || box.hidden) return;
      $('simhint').textContent = looks && !area.image
        ? 'This script looks for pictures or colors on your screen. Choose “Use a picture of my screen” so it has something to find.'
        : 'Your real mouse and keyboard are not touched. Click or press keys in here to play along.';
      await api('POST', 'sim/start');
      desk.focus({ preventScroll: true });
    } catch (e) { onError(e); }
  }
  async function open() {
    box.hidden = false; $('previewbtn').ariaPressed = 'true';
    fit();
    if (!running) await play();
  }
  function close() {
    box.hidden = true; $('previewbtn').ariaPressed = 'false'; run++;
    if (running) api('POST', 'sim/stop').catch(onError);
  }
  $('previewbtn').onclick = () => { $('previewbtn').blur(); if (box.hidden) open(); else close(); };
  $('simplay').onclick = play;
  $('simclose').onclick = close;
  $('simreal').onclick = async () => {
    $('simreal').disabled = true;
    try { use(await api('POST', 'sim/open?screen=' + (area && area.image ? 0 : 1))); if (!running) await play(); } catch (e) { onError(e); }
    $('simreal').disabled = false;
  };

  // ---- the person's own mouse and keys, inside the pretend desktop ----
  let sending = Promise.resolve(), waiting = null;
  const send = (body) => { sending = sending.then(() => api('POST', 'sim/input', body)).catch(() => {}); return sending; };
  const spot = (e) => { const r = cv.getBoundingClientRect(); return { x: Math.round(area.x0 + (e.clientX - r.left) / scale()), y: Math.round(area.y0 + (e.clientY - r.top) / scale()) }; };
  let down = false;
  desk.onpointerdown = (e) => {
    if (!area || e.button) return;
    e.preventDefault(); desk.focus({ preventScroll: true }); desk.setPointerCapture(e.pointerId);
    down = true; pos = spot(e); redraw();
    send({ kind: 'down', ...pos });
  };
  desk.onpointermove = (e) => {
    if (!down) return;
    pos = spot(e); redraw();
    if (waiting) { waiting = pos; return; } // one move at a time, always the newest
    waiting = pos;
    send({ kind: 'move', ...pos }).then(() => { const p = waiting; waiting = null; if (down && p) send({ kind: 'move', ...p }); });
  };
  desk.onpointerup = desk.onpointercancel = (e) => { if (!down) return; down = false; pos = spot(e); send({ kind: 'up', ...pos }); };
  const held = new Set();
  desk.onkeydown = (e) => {
    if (!running || e.code === 'Tab') return; // Tab still leaves the desktop
    e.preventDefault(); e.stopPropagation();
    if (!e.repeat) { held.add(e.code); send({ kind: 'keydown', code: e.code }); }
  };
  const release = (code) => { if (held.delete(code)) send({ kind: 'keyup', code }); };
  desk.onkeyup = (e) => release(e.code);
  desk.onblur = () => [...held].forEach(release);

  // ---- moving the panel ----
  $('simbar').onpointerdown = (e) => {
    if (e.target.closest('button')) return;
    const b = box.getBoundingClientRect(), s = box.parentElement.getBoundingClientRect(), dx = e.clientX - b.left, dy = e.clientY - b.top, bar = $('simbar');
    bar.setPointerCapture(e.pointerId);
    bar.onpointermove = (m) => Object.assign(box.style, { right: 'auto', bottom: 'auto',
      left: Math.max(0, Math.min(s.width - b.width, m.clientX - s.left - dx)) + 'px', top: Math.max(0, Math.min(s.height - 40, m.clientY - s.top - dy)) + 'px' });
    bar.onpointerup = bar.onpointercancel = () => { bar.onpointermove = null; };
  };
  new ResizeObserver(fit).observe(desk);
  api('POST', 'sim/stop').catch(() => {});

  return {
    get running() { return running; },
    async stop() { run++; if (running) await api('POST', 'sim/stop'); },
    handle({ type, data }) {
      if (type === 'frame') { frame(data); setRunning(data.running); }
      if (type === 'active') onMark(data);
    },
  };
}
