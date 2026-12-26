// Key names. The ids match keys.go.
const L = {};
for (const c of 'ABCDEFGHIJKLMNOPQRSTUVWXYZ') L['Key' + c] = c;
for (let i = 0; i < 10; i++) L['Digit' + i] = String(i);
export const LABELS = Object.assign(L, {
  Space: 'space', Enter: 'enter', Tab: 'tab', Escape: 'esc', Backspace: 'backspace', Delete: 'delete',
  ArrowUp: '↑ up', ArrowDown: '↓ down', ArrowLeft: '← left', ArrowRight: '→ right',
  ShiftLeft: 'shift', ControlLeft: 'ctrl', AltLeft: 'alt', MetaLeft: 'windows', CapsLock: 'caps lock',
  ShiftRight: 'right shift', ControlRight: 'right ctrl', AltRight: 'right alt',
  Insert: 'insert', Home: 'home', End: 'end', PageUp: 'page up', PageDown: 'page down', PrintScreen: 'print screen', Pause: 'pause',
  Minus: '-', Equal: '=', BracketLeft: '[', BracketRight: ']', Backslash: '\\', Semicolon: ';', Quote: "'", Comma: ',', Period: '.', Slash: '/', Backquote: '`',
  AudioVolumeMute: 'mute', AudioVolumeDown: 'volume down', AudioVolumeUp: 'volume up', MediaPlayPause: 'play / pause', MediaTrackNext: 'next track', MediaTrackPrevious: 'previous track',
});
for (let i = 1; i <= 12; i++) L['F' + i] = 'F' + i;
for (let i = 0; i < 10; i++) L['Numpad' + i] = 'numpad ' + i;
Object.assign(L, { NumpadAdd: 'numpad +', NumpadSubtract: 'numpad -', NumpadMultiply: 'numpad *', NumpadDivide: 'numpad /', NumpadDecimal: 'numpad .' });

export const GROUPS = [
  ['Common', ['Space', 'Enter', 'Tab', 'Escape', 'Backspace', 'Delete', 'ShiftLeft', 'ControlLeft', 'AltLeft', 'MetaLeft', 'CapsLock']],
  ['Arrows and paging', ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Home', 'End', 'PageUp', 'PageDown', 'Insert', 'PrintScreen', 'Pause']],
  ['Letters', Object.keys(L).filter((k) => /^Key/.test(k))],
  ['Numbers and symbols', [...Object.keys(L).filter((k) => /^Digit/.test(k)), 'Minus', 'Equal', 'BracketLeft', 'BracketRight', 'Backslash', 'Semicolon', 'Quote', 'Comma', 'Period', 'Slash', 'Backquote']],
  ['Function keys', Array.from({ length: 12 }, (_, i) => 'F' + (i + 1))],
  ['Numpad', Object.keys(L).filter((k) => /^Numpad/.test(k))],
  ['Media and right side', ['AudioVolumeMute', 'AudioVolumeDown', 'AudioVolumeUp', 'MediaPlayPause', 'MediaTrackPrevious', 'MediaTrackNext', 'ShiftRight', 'ControlRight', 'AltRight']],
];

export const label = (id) => L[id] || id;

export function fromEvent(e) {
  // Go by the printed letter, so non-QWERTY keyboards pick what the person sees.
  if (/^[a-z]$/i.test(e.key)) return 'Key' + e.key.toUpperCase();
  const code = e.code === 'MetaRight' ? 'MetaLeft' : e.code === 'NumpadEnter' ? 'Enter' : e.code;
  return L[code] ? code : null;
}
