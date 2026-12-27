// Plays the sounds that scripts ask for.
let ctx, master, live = new Set(), volume = 1;
const files = new Map();

function ready() {
  if (!ctx) { ctx = new AudioContext(); master = ctx.createGain(); master.connect(ctx.destination); }
  if (ctx.state === 'suspended') ctx.resume();
  master.gain.value = volume;
  return ctx;
}
function tone(type, from, to, at, len, gain = 0.25) {
  const c = ready(), o = c.createOscillator(), g = c.createGain(), t = c.currentTime + at;
  o.type = type; o.frequency.setValueAtTime(from, t);
  if (to !== from) o.frequency.exponentialRampToValueAtTime(to, t + len);
  g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(gain, t + Math.min(0.012, len / 4));
  g.gain.setValueAtTime(gain, t + len * 0.6); g.gain.exponentialRampToValueAtTime(0.0001, t + len);
  o.connect(g).connect(master); o.start(t); o.stop(t + len + 0.02);
  return track(o);
}
function track(node) {
  const p = new Promise((done) => { node.onended = () => { live.delete(item); done(); }; const item = { stop() { try { node.stop(); } catch { /* already over */ } done(); } }; live.add(item); });
  return p;
}
function noise(len, freq, gain) {
  const c = ready(), b = c.createBuffer(1, c.sampleRate * len, c.sampleRate), d = b.getChannelData(0);
  for (let i = 0; i < d.length; i++) d[i] = (Math.random() * 2 - 1) * (1 - i / d.length) ** 2;
  const s = c.createBufferSource(), f = c.createBiquadFilter(), g = c.createGain();
  s.buffer = b; f.type = 'bandpass'; f.frequency.value = freq; g.gain.value = gain;
  s.connect(f).connect(g).connect(master); s.start();
  return track(s);
}
export const BUILTIN = {
  beep: ['Beep', () => tone('square', 880, 880, 0, 0.15, 0.12)],
  ding: ['Ding', () => Promise.all([tone('sine', 1320, 1320, 0, 0.7), tone('sine', 2640, 2640, 0, 0.35, 0.08)])],
  pop: ['Pop', () => tone('sine', 300, 900, 0, 0.09, 0.35)],
  click: ['Click', () => noise(0.03, 2500, 0.9)],
  coin: ['Coin', () => Promise.all([tone('square', 988, 988, 0, 0.08, 0.1), tone('square', 1319, 1319, 0.08, 0.35, 0.1)])],
  success: ['Success', () => Promise.all([523, 659, 784, 1047].map((f, i) => tone('triangle', f, f, i * 0.11, i === 3 ? 0.4 : 0.14)))],
  error: ['Error', () => Promise.all([tone('sawtooth', 196, 196, 0, 0.18, 0.14), tone('sawtooth', 147, 147, 0.2, 0.32, 0.14)])],
  alarm: ['Alarm', () => Promise.all([0, 1, 2, 3].map((i) => tone('square', i % 2 ? 660 : 880, i % 2 ? 660 : 880, i * 0.22, 0.2, 0.13)))],
  laser: ['Laser', () => tone('sawtooth', 1800, 120, 0, 0.28, 0.14)],
  drum: ['Drum', () => Promise.all([tone('sine', 160, 45, 0, 0.3, 0.7), noise(0.08, 900, 0.3)])],
};
const NOTES = { C: -9, 'C#': -8, D: -7, 'D#': -6, E: -5, F: -4, 'F#': -3, G: -2, 'G#': -1, A: 0, 'A#': 1, B: 2 };
export const noteNames = [3, 4, 5].flatMap((o) => Object.keys(NOTES).map((n) => n + o)).concat('C6');
const hz = (n) => 440 * 2 ** ((NOTES[n.slice(0, -1)] + 12 * (n.slice(-1) - 4)) / 12);

async function file(id, url) {
  const c = ready();
  if (!files.has(id)) files.set(id, fetch(url(id)).then((r) => { if (!r.ok) throw new Error('missing'); return r.arrayBuffer(); }).then((b) => c.decodeAudioData(b)));
  const before = stops;
  let buf;
  try { buf = await files.get(id); } catch { files.delete(id); throw new Error('That sound could not be played.'); }
  if (before !== stops) return undefined; // stopped while it was loading
  const s = c.createBufferSource(); s.buffer = buf; s.connect(master); s.start();
  return track(s);
}
export function play(sound, url) {
  const id = String(sound).split('|')[0];
  return BUILTIN[id] ? BUILTIN[id][1]() : file(id, url);
}
function speak(text) {
  return new Promise((done) => {
    if (!window.speechSynthesis || !text.trim()) return done();
    const u = new SpeechSynthesisUtterance(text);
    u.volume = volume; u.onend = u.onerror = () => { live.delete(item); done(); };
    const item = { stop() { speechSynthesis.cancel(); done(); }, u };
    live.add(item); // also keeps the browser from dropping the utterance halfway
    speechSynthesis.speak(u);
    setTimeout(done, 3000 + text.length * 250);
  });
}
let stops = 0;
export async function handle(d, url) {
  if (d.op === 'play') await play(d.sound, url);
  if (d.op === 'note') { const f = d.hz || hz(d.note); await tone('triangle', f, f, 0, d.secs, 0.3); }
  if (d.op === 'speak') await speak(d.text);
  if (d.op === 'volume') { volume = d.n / 100; if (master) master.gain.value = volume; }
  if (d.op === 'stop') stopAll();
}
export function stopAll() { stops++; for (const x of [...live]) x.stop(); live.clear(); }
