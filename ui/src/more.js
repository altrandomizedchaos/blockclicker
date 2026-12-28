// The larger set of blocks that came with version 1.5: more math, text, variables, lists, mouse and
// mini screen blocks, and the experimental 3D tracking.

export const FONTS = [['Segoe UI', 'segoe'], ['Arial', 'arial'], ['Verdana', 'verdana'], ['Trebuchet', 'trebuchet'], ['Bahnschrift', 'bahnschrift'], ['Impact', 'impact'], ['Georgia', 'georgia'], ['Times', 'times'],
  ['Consolas', 'consolas'], ['Courier', 'courier'], ['Comic Sans', 'comic'], ['Script', 'script'], ['Handwriting', 'print'], ['Ink', 'ink'], ['Gabriola', 'gabriola']];
export const SHAPES = [['rounded box', 'round'], ['oval', 'oval'], ['cut corners', 'cut'], ['hexagon', 'hexagon'], ['diamond', 'diamond'], ['heart', 'heart'], ['star', 'star'], ['speech bubble', 'bubble']];
export const BORDERS = [['solid', 'solid'], ['dashed', 'dashed'], ['dotted', 'dotted'], ['double', 'double'], ['glowing', 'glow']];
export const GRADS = [['downwards', 'down'], ['to the right', 'right'], ['corner to corner', 'diagonal'], ['from the middle', 'round']];
export const FITS = [['fill it', 'cover'], ['show all of it', 'whole'], ['stretch it', 'stretch'], ['repeat it', 'tile']];
export const PREMADE = [['dots', 'dots'], ['paper', 'paper'], ['marble', 'marble'], ['blueprint', 'grid'], ['carbon', 'carbon'], ['hexagons', 'hex'], ['map lines', 'topo'], ['night sky', 'night'], ['nebula', 'nebula'], ['planet', 'planet'], ['aurora', 'aurora'],
  ['sunset', 'sunset'], ['ocean', 'ocean'], ['forest', 'forest'], ['mountains', 'mountains'], ['desert', 'desert'], ['snowfall', 'snow'], ['city', 'city'], ['synthwave', 'synthwave'], ['lava', 'lava'], ['soft lights', 'bokeh']];

export function moreBlocks({ stmt, expr, num, bool, POS, DO, drop, COL, SCR, LIST, BTN, VALUE }) {
  const line = { type: 'input_dummy' };
  const NUM = ['Number', 'String'];
  const VAR = { type: 'field_variable', name: 'VAR', variable: 'my variable', variableTypes: [''], defaultType: '' };
  const VAR2 = { ...VAR, name: 'VAR2' };
  const LIST2 = { ...LIST, name: 'LIST2' };
  const col = (name, c) => ({ ...COL(c), name });

  // ---- operators ----
  expr('ops', 'math_two', '%1 of %2 and %3', [drop('OP', ['smaller', 'min'], ['larger', 'max'], ['average', 'avg'], ['difference', 'diff'], ['biggest shared divisor', 'gcd'], ['smallest shared multiple', 'lcm'], ['long side', 'hypot']), num('A'), num('B')], NUM);
  expr('ops', 'math_fn', '%1 of %2', [drop('FN', ['square root', 'sqrt'], ['absolute value', 'abs'], ['round down', 'floor'], ['round up', 'ceil'], ['whole part', 'trunc'], ['part after the point', 'frac'], ['square', 'square'], ['cube', 'cube'], ['cube root', 'cbrt'], ['negative', 'neg'], ['1 divided by', 'inv'],
    ['sign', 'sign'], ['factorial', 'fact'], ['sin', 'sin'], ['cos', 'cos'], ['tan', 'tan'], ['asin', 'asin'], ['acos', 'acos'], ['atan', 'atan'], ['e to the power', 'exp'], ['10 to the power', 'ten'], ['ln', 'ln'], ['log', 'log'], ['log base 2', 'log2']), num('A')], NUM, { tooltip: 'Angles are in degrees.' });
  expr('ops', 'round_to', 'round %1 to %2 decimals', [num('A'), num('N')], NUM);
  expr('ops', 'limit', 'keep %1 between %2 and %3', [num('N'), num('A'), num('B')], NUM, { tooltip: 'Gives the nearest limit when the number is outside.' });
  expr('ops', 'map_range', 'map %1 from %2 – %3 to %4 – %5', [num('N'), num('A'), num('B'), num('C'), num('D')], NUM, { tooltip: '5 on a scale from 0 to 10 becomes 50 on a scale from 0 to 100.' });
  expr('ops', 'blend', '%1 %% of the way from %2 to %3', [num('T'), num('A'), num('B')], NUM);
  expr('ops', 'atan2', 'angle towards x %1 y %2', [num('X'), num('Y')], NUM);
  expr('ops', 'constant', '%1', [drop('C', ['π', 'pi'], ['e', 'e'], ['golden ratio', 'phi'], ['√2', 'sqrt2'])], NUM);
  expr('ops', 'random_part', 'random from 0 to 1', [], NUM);
  expr('ops', 'chance', '%1 %% chance', [num('N')], 'Boolean', { tooltip: 'True that often, by luck.' });
  expr('ops', 'either', 'randomly %1 or %2', [num('A'), num('B')], NUM);
  expr('ops', 'between', '%1 is between %2 and %3', [num('N'), num('A'), num('B')], 'Boolean');
  expr('ops', 'close_to', '%1 is within %3 of %2', [num('A'), num('B'), num('BY')], 'Boolean');
  expr('ops', 'num_is', '%1 is %2', [num('N'), drop('WHAT', ['even', 'even'], ['odd', 'odd'], ['whole', 'whole'], ['prime', 'prime'], ['positive', 'positive'], ['negative', 'negative'])], 'Boolean');
  expr('ops', 'divides', '%1 can be divided by %2', [num('A'), num('B')], 'Boolean');
  expr('ops', 'value_is', '%1 is %2', [VALUE('A'), drop('WHAT', ['a number', 'number'], ['text', 'text'], ['a position', 'place'], ['empty', 'empty'])], 'Boolean');
  expr('ops', 'yes_no', '%1', [drop('B', ['true', 'true'], ['false', 'false'])], 'Boolean');
  expr('ops', 'choose', 'if %1 then %2 else %3', [bool('COND'), VALUE('A'), VALUE('B')], null, { tooltip: 'Gives one of the two values.' });
  expr('ops', 'join3', 'join %1 %2 %3', [num('A'), num('B'), num('C')], 'String');
  expr('ops', 'text_length', 'length of text %1', [num('T')], NUM);
  expr('ops', 'text_letter', 'letter %1 of %2', [num('N'), num('T')], 'String', { tooltip: '1 is the first letter. -1 is the last one.' });
  expr('ops', 'text_part', 'letters %1 to %2 of %3', [num('A'), num('B'), num('T')], 'String');
  expr('ops', 'text_change', '%1 of %2', [drop('HOW', ['UPPER CASE', 'upper'], ['lower case', 'lower'], ['Title Case', 'title'], ['spaces cut off', 'trim'], ['backwards', 'back'], ['only the digits', 'digits']), num('T')], 'String');
  expr('ops', 'text_test', '%1 %2 %3 ?', [num('T'), drop('HOW', ['contains', 'has'], ['starts with', 'starts'], ['ends with', 'ends']), num('P')], 'Boolean', { tooltip: 'Capital letters make no difference.' });
  expr('ops', 'text_find', 'place of %1 in text %2', [num('P'), num('T')], NUM, { tooltip: '0 when it is not in there.' });
  expr('ops', 'text_count', 'how often %1 is in text %2', [num('P'), num('T')], NUM);
  expr('ops', 'text_replace', 'in %1 replace %2 with %3', [num('T'), num('P'), num('Q')], 'String');
  expr('ops', 'text_repeat', '%1 written %2 times', [num('T'), num('N')], 'String');
  expr('ops', 'text_split', 'piece %1 of %2 split at %3', [num('N'), num('T'), num('SEP')], 'String');
  expr('ops', 'text_code', '%1 %2', [drop('HOW', ['code of letter', 'code'], ['letter with code', 'from']), num('T')], NUM);
  expr('ops', 'to_number', '%1 as a number', [num('A')], NUM);
  expr('ops', 'format', '%1 written as %2', [num('A'), drop('HOW', ['1,234,567', 'commas'], ['money', 'money'], ['percent', 'percent'], ['minutes:seconds', 'clock'], ['binary', 'bin'], ['hex', 'hex'])], 'String');
  expr('ops', 'clock', 'current %1', [drop('WHAT', ['time', 'time'], ['date', 'date'], ['hour', 'hour'], ['minute', 'minute'], ['second', 'second'], ['weekday (Monday is 1)', 'weekday'], ['day', 'day'], ['month', 'month'], ['year', 'year'], ['seconds since 1970', 'stamp'])], NUM);
  expr('ops', 'pos_move', '%1 moved by x %2 y %3', [POS('POS'), num('X'), num('Y')], 'Position');
  expr('ops', 'pos_between', '%1 %% of the way from %2 to %3', [num('T'), POS('A'), POS('B')], 'Position');
  expr('ops', 'pos_measure', '%1 from %2 to %3', [drop('WHAT', ['distance', 'distance'], ['angle', 'angle']), POS('A'), POS('B')], NUM);

  // ---- control ----
  stmt('control', 'while', 'while %1 %2 %3', [bool('COND'), line, DO('DO')], { tooltip: 'Repeats for as long as this is true.' });
  stmt('control', 'count', 'count %1 from %2 to %3 by %4 %5 %6', [VAR, num('A'), num('B'), num('BY'), line, DO('DO')], { tooltip: 'The variable holds the number of each round.' });
  stmt('control', 'list_each', 'for each %1 in %2 %3 %4', [VAR, LIST, line, DO('DO')], { tooltip: 'Runs once for every item, with the item in the variable.' });
  stmt('control', 'break', '%1', [drop('WHAT', ['leave this loop', 'loop'], ['skip to the next round', 'round'])], { nextStatement: undefined });

  // ---- variables ----
  stmt('vars', 'var_math', '%1 %2 %3', [drop('OP', ['multiply', '*'], ['divide', '/'], ['subtract from', '-'], ['raise', '^'], ['take remainder of', '%'], ['lower to at most', 'min'], ['raise to at least', 'max']), VAR, num('N')], { tooltip: 'Changes the variable itself.' });
  stmt('vars', 'var_flip', 'flip %1 between 0 and 1', [VAR], { tooltip: 'Handy for switching something on and off.' });
  stmt('vars', 'var_swap', 'swap %1 and %2', [VAR, VAR2]);
  stmt('vars', 'var_append', 'add text %2 to the end of %1', [VAR, num('TEXT')]);
  stmt('vars', 'var_limit', 'keep %1 between %2 and %3', [VAR, num('A'), num('B')]);
  stmt('vars', 'var_toward', 'move %1 towards %2 by %3', [VAR, num('N'), num('BY')], { tooltip: 'Never goes past the goal.' });
  stmt('vars', 'var_default', 'if %1 is empty set it to %2', [VAR, VALUE('VALUE')]);
  stmt('vars', 'var_save', 'remember %1 for next time', [VAR], { tooltip: 'Keeps the value after the script ends, even when the app is closed.' });
  stmt('vars', 'var_load', 'get remembered %1', [VAR], { tooltip: 'Brings back the value that was remembered last. Without one, nothing changes.' });

  // ---- lists ----
  stmt('lists', 'list_change', 'change item %1 of %2 by %3', [num('N'), LIST, num('BY')]);
  stmt('lists', 'list_swap', 'swap items %2 and %3 of %1', [LIST, num('A'), num('B')]);
  stmt('lists', 'list_numbers', 'fill %1 with numbers %2 to %3 by %4', [LIST, num('A'), num('B'), num('BY')]);
  stmt('lists', 'list_sort', '%2 %1', [LIST, drop('HOW', ['sort up', 'up'], ['sort down', 'down'], ['reverse', 'reverse'], ['shuffle', 'shuffle'])]);
  stmt('lists', 'list_unique', 'remove repeats from %1', [LIST]);
  stmt('lists', 'list_delete_all', 'delete every %2 from %1', [LIST, num('ITEM')]);
  stmt('lists', 'list_keep', 'keep only items %2 to %3 of %1', [LIST, num('A'), num('B')]);
  stmt('lists', 'list_copy', '%3 %1 to %2', [LIST, LIST2, drop('HOW', ['copy', 'replace'], ['add all of', 'add'])]);
  stmt('lists', 'list_take', 'take the %3 item out of %1 into %2', [LIST, VAR, drop('END', ['first', 'first'], ['last', 'last'], ['random', 'random'])]);
  stmt('lists', 'list_save', 'remember %1 for next time', [LIST], { tooltip: 'Keeps the list after the script ends, even when the app is closed.' });
  stmt('lists', 'list_load', 'get remembered %1', [LIST]);
  expr('lists', 'list_end', '%2 item of %1', [LIST, drop('END', ['first', 'first'], ['last', 'last'])], NUM);
  expr('lists', 'list_count', 'how often %2 is in %1', [LIST, num('ITEM')], NUM);
  expr('lists', 'list_math', '%2 of %1', [LIST, drop('WHAT', ['sum', 'sum'], ['average', 'avg'], ['smallest', 'min'], ['largest', 'max'], ['middle value', 'median'], ['range', 'range'], ['spread', 'spread'])], NUM);
  expr('lists', 'list_join', '%1 as text with %2 between', [LIST, num('SEP')], 'String');
  expr('lists', 'list_empty', '%1 is empty ?', [LIST], 'Boolean');

  // ---- mouse ----
  stmt('mouse', 'click_times', 'click %1 button %2 times, %3 secs apart', [BTN, num('N'), num('SECS')]);
  stmt('mouse', 'click_hold', 'hold %1 mouse button for %2 secs', [BTN, num('SECS')]);
  stmt('mouse', 'click_near', '%1 click near %2 up to %3 px away', [BTN, POS('POS'), num('BY')], { tooltip: 'Picks a random place in that circle each time.' });
  stmt('mouse', 'drag_pos', '%1 drag from %2 to %3 in %4 secs', [BTN, POS('A'), POS('B'), num('SECS')]);
  stmt('mouse', 'glide_curve', 'glide mouse in a curve %1 secs to %2', [num('SECS'), POS('POS')], { tooltip: 'Bends a little and slows down at the end, like a hand does.' });
  stmt('mouse', 'move_random', 'move mouse to a random place between %1 and %2', [POS('A'), POS('B')], { tooltip: 'The two positions are opposite corners of an area.' });
  stmt('mouse', 'move_place', 'move mouse to the %1 of the screen', [drop('WHERE', ['middle', 'middle'], ['top left', 'tl'], ['top', 'tm'], ['top right', 'tr'], ['left side', 'ml'], ['right side', 'mr'], ['bottom left', 'bl'], ['bottom', 'bm'], ['bottom right', 'br'])]);
  stmt('mouse', 'mouse_circle', 'circle mouse around %1 at %2 px \n %3 times in %4 secs', [POS('POS'), num('BY'), num('N'), num('SECS')]);
  stmt('mouse', 'mouse_shake', 'shake mouse by %1 px for %2 secs', [num('BY'), num('SECS')]);
  stmt('mouse', 'mouse_turn', 'turn view by x %1 y %2 in %3 secs', [num('X'), num('Y'), num('SECS')], { tooltip: 'Many small movements, which suits looking around in 3D games.' });
  stmt('mouse', 'scroll_pos', 'scroll %1 %2 steps at %3', [drop('DIR', ['down', 'down'], ['up', 'up'], ['left', 'left'], ['right', 'right']), num('N'), POS('POS')]);
  stmt('mouse', 'mouse_save', 'remember where the mouse is', []);
  stmt('mouse', 'mouse_back', 'move mouse back to the remembered place', []);
  expr('mouse', 'mouse_here', 'mouse position', [], 'Position');
  expr('mouse', 'mouse_down', '%1 mouse button held down?', [BTN], 'Boolean', { tooltip: 'True while you hold it yourself.' });
  expr('mouse', 'mouse_near', 'mouse is within %2 px of %1 ?', [POS('POS'), num('BY')], 'Boolean');
  expr('sensing', 'color_at', 'color at %1', [POS('POS')], 'String', { tooltip: 'A color code such as #ff0000.' });
  expr('sensing', 'screen_size', 'my screen %1', [drop('PROP', ['width', 'w'], ['height', 'h'])], NUM);

  // ---- mini screens ----
  stmt('screen', 'scr_gradient', 'fade %1 from %2 to %3 %4', [SCR, COL('#4b3fbf'), col('COLOR2', '#e0567f'), drop('HOW', ...GRADS)]);
  stmt('screen', 'scr_form', 'give %1 the shape %2', [SCR, drop('SHAPE', ...SHAPES)]);
  stmt('screen', 'scr_border', 'border of %1 width %2 %3 %4', [SCR, num('N'), drop('HOW', ...BORDERS), COL('#5fd0ff')]);
  stmt('screen', 'scr_title', 'title bar on %1 saying %2 %3', [SCR, num('TEXT'), COL('#2f7de1')], { tooltip: 'Empty text takes the bar away.' });
  stmt('screen', 'scr_follow', 'make %1 follow the mouse x %2 y %3 away', [SCR, num('X'), num('Y')]);
  stmt('screen', 'scr_unfollow', 'stop %1 following the mouse', [SCR]);
  stmt('screen', 'scr_fade', 'fade %1 to %2 %% opacity in %3 secs', [SCR, num('N'), num('SECS')]);
  stmt('screen', 'scr_dial', 'dial %1 %% full on %2 named %3 \n x %4 y %5 size %6 %7', [num('N'), SCR, num('NAME'), num('X'), num('Y'), num('W'), COL('#1fa35c')]);
  stmt('screen', 'scr_chart', '%3 of %1 on %2 \n x %4 y %5 width %6 height %7 %8', [LIST, SCR, drop('HOW', ['line chart', 'line'], ['bar chart', 'bars']), num('X'), num('Y'), num('W'), num('H'), COL('#5fd0ff')], { tooltip: 'Draws the numbers in a list. Run it again after the list changes.' });

  const who = 'Use the name you gave the text. Leave it empty to change everything on that screen.';
  stmt('screen', 'txt_font', 'font of %1 on %2 : %3', [num('NAME'), SCR, drop('FONT', ...FONTS)], { tooltip: who });
  stmt('screen', 'txt_turn', '%3 for %1 on %2 : %4', [num('NAME'), SCR, drop('PROP', ['bold', 'bold'], ['italic', 'italic'], ['underline', 'under'], ['strike through', 'strike']), drop('ON', ['on', 'on'], ['off', 'off'])], { tooltip: who });
  stmt('screen', 'txt_align', 'line up %1 on %2 : %3', [num('NAME'), SCR, drop('ALIGN', ['left', 'left'], ['center', 'center'], ['right', 'right'])], { tooltip: who });
  stmt('screen', 'txt_set', '%3 of %1 on %2 : %4', [num('NAME'), SCR, drop('PROP', ['outline width', 'outline'], ['shadow size', 'shadow'], ['glow size', 'glow'], ['transparency %', 'fade'], ['tilt in degrees', 'angle'], ['space between letters', 'spacing'], ['space between lines', 'gap'], ['widest line in px', 'wrap']), num('N')], { tooltip: who });
  stmt('screen', 'txt_color', '%3 color of %1 on %2 : %4', [num('NAME'), SCR, drop('PROP', ['outline', 'outline'], ['shadow and glow', 'shadow'], ['fade into', 'second'], ['marker', 'mark']), COL('#ff5f9e')], { tooltip: '"Fade into" makes a gradient. "Marker" colors the area behind the text. ' + who });
  stmt('screen', 'txt_plain', 'plain text again for %1 on %2', [num('NAME'), SCR], { tooltip: who });
  stmt('looks', 'fx_text', 'big text %1 for %2 secs size %3 \n %4 %5 outline %6 at the %7', [num('TEXT'), num('SECS'), num('SIZE'), drop('FONT', ...FONTS), COL('#ffffff'), col('COLOR2', '#1d2433'), drop('WHERE', ['middle', 'middle'], ['top', 'top'], ['bottom', 'bottom'])]);

  // ---- experimental: 3D tracking ----
  const DIR = drop('DIR', ['ahead', 'ahead'], ['to the left', 'left'], ['to the right', 'right'], ['behind', 'behind']);
  stmt('lab', 't3d_start', 'start 3D tracking of %1 moved with %2 \n view is %3 ° wide, walking %4 m a sec', [drop('AREA', ['my whole screen', 'screen'], ['the window in front', 'window']), drop('KEYS', ['W A S D', 'wasd'], ['arrow keys', 'arrows'], ['either', 'both']), num('FOV'), num('SPEED')],
    { tooltip: 'Watches the picture and only the movement keys, and works out where you walk and what is around you. Pictures are never saved.' });
  stmt('lab', 't3d_stop', 'stop 3D tracking', [], { tooltip: 'Afterwards the app asks whether to save the 3D world. Nothing is saved without your yes.' });
  stmt('lab', 't3d_load', 'use saved 3D world %1', [{ type: 'field_world', name: 'WORLD' }], { tooltip: 'The blocks below then answer about that world, as it was at the end of the recording.' });
  expr('lab', 't3d_get', '3D %1', [drop('WHAT', ['my x', 'x'], ['my height', 'y'], ['my z', 'z'], ['way I face °', 'facing'], ['look up or down °', 'pitch'], ['speed m/s', 'speed'], ['turning °/s', 'turning'], ['distance walked', 'walked'], ['distance from start', 'away'], ['eye height', 'eyes'], ['seconds tracked', 'secs'],
    ['world width', 'width'], ['world depth', 'depth'], ['world height', 'height'], ['points found', 'points'], ['how sure %', 'trust'])], NUM, { tooltip: 'Everything is an estimate in meters. You start at 0. x grows to the right, z grows ahead.' });
  expr('lab', 't3d_clear', 'open distance %1', [DIR], NUM, { tooltip: 'Meters to the nearest thing in that direction. 0 when nothing is known there.' });
  expr('lab', 't3d_near', 'something %1 within %2 m ?', [DIR, num('N')], 'Boolean');
  expr('lab', 't3d_is', '3D: %1 ?', [drop('WHAT', ['I am moving', 'moving'], ['I am blocked by something', 'blocked'], ['I am turning', 'turning'], ['tracking is on', 'on'], ['tracking is lost', 'lost'])], 'Boolean');
  expr('lab', 't3d_been', 'I was here before, within %1 m ?', [num('N')], 'Boolean');
  expr('lab', 't3d_to', '%1 x %2 z %3', [drop('WHAT', ['degrees to turn to face', 'turn'], ['distance to', 'far']), num('X'), num('Z')], NUM, { tooltip: 'Minus means to the left.' });
  stmt('lab', 't3d_path', 'put the path I walked into %1', [LIST], { tooltip: 'One position for every half meter.' });
  stmt('lab', 't3d_map', 'draw 3D world on %1 %2 \n x %3 y %4 width %5 height %6', [SCR, drop('HOW', ['from above', 'map'], ['from behind me', '3d']), num('X'), num('Y'), num('W'), num('H')], { tooltip: 'Run it again to keep it up to date.' });
}

// What the drawers show. N, T, P and b make the ready-filled blocks.
export function moreDrawers({ N, T, P, U, b }) {
  const head = (text) => ({ kind: 'label', text });
  return {
    ops: [
      head('Math'), b('arith', { A: N(1), B: N(1) }), b('math_two', { A: N(5), B: N(8) }), b('math_fn', { A: N(9) }), b('round', { A: N(1.5) }), b('round_to', { A: N(3.14159), N: N(2) }), b('limit', { N: N(120), A: N(0), B: N(100) }),
      b('map_range', { N: N(5), A: N(0), B: N(10), C: N(0), D: N(100) }), b('blend', { T: N(50), A: N(0), B: N(10) }), b('atan2', { X: N(1), Y: N(1) }), b('constant'),
      head('Luck'), b('random', { A: N(1), B: N(10) }), b('random_part'), b('chance', { N: N(50) }), b('either', { A: T('heads'), B: T('tails') }),
      head('Compare'), b('compare', { A: N(1), B: N(50) }, { OP: '<' }), b('between', { N: N(5), A: N(1), B: N(10) }), b('close_to', { A: N(98), B: N(100), BY: N(5) }), b('num_is', { N: N(4) }), b('divides', { A: N(12), B: N(3) }), b('value_is', { A: U('') }),
      head('Logic'), b('logic'), b('not'), b('yes_no'), b('choose', { A: U('yes'), B: U('no') }),
      head('Text'), b('join', { A: T('clicks: '), B: T('10') }), b('join3', { A: T('one '), B: T('two '), C: T('three') }), b('text_length', { T: T('hello') }), b('text_letter', { N: N(1), T: T('hello') }), b('text_part', { A: N(1), B: N(3), T: T('hello') }),
      b('text_change', { T: T('hello') }), b('text_test', { T: T('hello'), P: T('ell') }), b('text_find', { P: T('l'), T: T('hello') }), b('text_count', { P: T('l'), T: T('hello') }), b('text_replace', { T: T('hello'), P: T('l'), Q: T('L') }),
      b('text_repeat', { T: T('ha'), N: N(3) }), b('text_split', { N: N(2), T: T('red,green,blue'), SEP: T(',') }), b('text_code', { T: T('A') }), b('to_number', { A: T('42') }), b('format', { A: N(1234567) }),
      head('Date and time'), b('clock'),
      head('Positions'), b('pos_move', { POS: P(500, 300), X: N(10), Y: N(0) }), b('pos_between', { T: N(50), A: P(100, 100), B: P(500, 300) }), b('pos_measure', { A: P(100, 100), B: P(500, 300) }),
    ],
    control: [b('while'), b('count', { A: N(1), B: N(10), BY: N(1) }), b('list_each'), b('break')],
    mouse: [
      head('More clicking'), b('click_times', { N: N(10), SECS: N(0.1) }), b('click_hold', { SECS: N(1) }), b('click_near', { POS: P(500, 300), BY: N(10) }), b('drag_pos', { A: P(300, 300), B: P(600, 300), SECS: N(0.5) }), b('scroll_pos', { N: N(3), POS: P(500, 300) }),
      head('More moving'), b('glide_curve', { SECS: N(1), POS: P(500, 300) }), b('move_place'), b('move_random', { A: P(100, 100), B: P(800, 600) }), b('mouse_circle', { POS: P(500, 300), BY: N(80), N: N(1), SECS: N(1) }), b('mouse_shake', { BY: N(10), SECS: N(0.5) }),
      b('mouse_turn', { X: N(300), Y: N(0), SECS: N(0.5) }), b('mouse_save'), b('mouse_back'),
      head('Asking'), b('mouse_here'), b('mouse_down'), b('mouse_near', { POS: P(500, 300), BY: N(50) }),
    ],
    sensing: [b('color_at', { POS: P(500, 300) }), b('screen_size')],
    screen: [
      head('Style of the screen'), b('scr_back'), b('scr_gradient'), b('scr_backpic'), b('scr_color'), b('scr_form'), b('scr_border', { N: N(4) }), b('scr_title', { TEXT: T('My panel') }), b('scr_set', { N: N(80) }),
      b('scr_fade', { N: N(0), SECS: N(1) }), b('scr_follow', { X: N(20), Y: N(20) }), b('scr_unfollow'), b('scr_option'),
      head('Style of text'), b('txt_font', { NAME: T('text 1') }), b('txt_turn', { NAME: T('text 1') }), b('txt_align', { NAME: T('text 1') }), b('txt_set', { NAME: T('text 1'), N: N(3) }), b('txt_color', { NAME: T('text 1') }), b('txt_plain', { NAME: T('text 1') }),
      head('Asking'), b('scr_get'), b('scr_is'),
    ],
    looks: [b('fx_text', { TEXT: T('Level up!'), SECS: N(2), SIZE: N(72) })],
    lab: [
      { kind: 'button', text: 'Record a 3D world', callbackKey: 'track' },
      head('Experimental: everything here is a guess'), b('t3d_start', { FOV: N(90), SPEED: N(4.3) }), b('t3d_stop'), b('t3d_load'),
      head('What it knows'), b('t3d_get'), b('t3d_clear'), b('t3d_near', { N: N(1) }), b('t3d_is'), b('t3d_been', { N: N(1.5) }), b('t3d_to', { X: N(0), Z: N(0) }),
      head('Show it'), b('t3d_map', { X: N(0), Y: N(0), W: N(320), H: N(200) }), b('t3d_path'),
    ],
  };
}

export function variableDrawer(workspace, { N, T, U, b }) {
  const out = [{ kind: 'button', text: 'Make a variable', callbackKey: 'newvar' }];
  const all = workspace.getVariableMap().getVariablesOfType('');
  if (!all.length) return out;
  const VAR = { id: all[all.length - 1].getId() }, VAR2 = { id: (all[all.length - 2] || all[0]).getId() };
  const add = (type, inputs, more) => out.push(b(type, inputs, { VAR, ...more }));
  for (const v of [...all].sort((a, c) => a.getName().localeCompare(c.getName()))) out.push(b('variables_get', null, { VAR: { id: v.getId() } }));
  add('variables_set', { VALUE: U('0') });
  add('math_change', { DELTA: N(1) });
  add('var_math', { N: N(2) }); add('var_flip'); add('var_append', { TEXT: T('!') }); add('var_limit', { A: N(0), B: N(100) }); add('var_toward', { N: N(100), BY: N(5) });
  if (all.length > 1) add('var_swap', null, { VAR2 });
  add('var_default', { VALUE: U('0') }); add('var_save'); add('var_load');
  return out;
}

export function moreList(add, { N, T }, LIST, VAR, other) {
  add('list_change', { N: N(1), BY: N(1) }); add('list_swap', { A: N(1), B: N(2) }); add('list_numbers', { A: N(1), B: N(10), BY: N(1) }); add('list_sort'); add('list_unique'); add('list_delete_all', { ITEM: T('thing') }); add('list_keep', { A: N(1), B: N(10) });
  if (other) add('list_copy', null, { LIST2: other });
  if (VAR) { add('list_take', null, { VAR }); add('list_each', null, { VAR }); }
  add('list_save'); add('list_load');
  add('scr_chart', { X: N(10), Y: N(10), W: N(300), H: N(140) });
}
