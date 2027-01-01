// What a project says of its sprints: the one that runs, those that are over, and how long they are.
const number = new Intl.NumberFormat('en');
const say = (n) => number.format(n);
const many = (n, one) => `${say(n)} ${n === 1 ? one : `${one}s`}`;
const listed = (all) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);
const HOUR = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' });
const DAY = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric' });
const sameDay = (a, b) => new Date(a).toDateString() === new Date(b).toDateString();
const LONG = { 2: 'two hours', 4: 'four hours', 24: 'a day' };
const hourOf = (at) => HOUR.format(at);

const words = {
  title: 'What does a sprint bring?',
  /** When one was: "12:00 to 16:00", with its day when that is not today. */
  span: (s, now) => `${sameDay(s.from, now) ? '' : `${DAY.format(s.from)}, `}${hourOf(s.from)} to ${hourOf(s.until)}`,
  long: (hours) => LONG[hours] ?? many(hours, 'hour'),

  first: (s, unit) => `This one runs until ${hourOf(s.until)} and promises nothing: it shows what ${words.long(s.hours)} bring here. ${s.proven ? `Until now ${many(s.proven, unit)} ${s.proven === 1 ? 'is' : 'are'} proven.` : 'Nothing is proven in it yet.'}`,
  running: (s, unit) => `This one runs until ${hourOf(s.until)}. It promises ${many(s.promise, unit)}, and ${s.kept ? `${say(s.kept)} of them ${s.kept === 1 ? 'is' : 'are'} proven` : 'none of them is proven yet'}.`,
  now: 'This sprint',
  /** Behind how many of them are proven: "14 of 22 points proven". */
  promises: (n, unit) => `${many(n, unit)} proven`,
  nothingWaits: 'What is not proven by then goes on in the next one.',
  goal: 'Its goal',
  promised: 'What it promises',
  where: { '': 'Dropped', parked: 'Set aside', wishes: 'Not begun', ready: 'Not begun', work: 'In work', review: 'Handed in', built: 'Waits for proof', proven: 'Proven' },
  more: (all) => `Show all ${say(all)}`,
  cameIn: (s, unit) => (s.added.length ? `${many(s.added.length, 'ticket')} came in between, ${many(s.added_points, unit)}.` : ''),
  cameBack: (s, unit) => (s.back.length ? `${s.back.length === 1 ? 'One' : say(s.back.length)} came back that was proven before, ${many(s.back_points, unit)}.` : ''),

  none: (open) => `None runs now. One begins by itself when 8 tickets are open and somebody works at one of them. ${open === 1 ? 'One is' : `${open ? say(open) : 'None'} ${open ? 'are' : 'is'}`} open now.`,
  noneEnded: 'None was over by then.',
  off: 'Sprints are off for this project. Points, burn-down and the date of the end do without them.',

  past: 'What the last ones brought',
  brought: (s, unit) => many(s.proven, unit),
  /** What stands under the bar of one that is over. */
  result: (s, unit) => [
    listed([[s.new, 'new'], [s.keep, 'keep it running'], [s.repair, 'repair'], [s.learn, 'learn']].filter(([n]) => n).map(([n, kind]) => `${say(n)} ${kind}`)),
    s.promise ? `${say(s.kept)} of ${many(s.promise, unit)} kept` : '',
    s.added.length ? `${say(s.added.length)} came in between` : '',
    s.back.length ? `${say(s.back.length)} came back, so ${say(s.net)} in all` : '',
  ].filter(Boolean).join(' · ') || 'Nothing was proven',
  kinds: [['new', 'New'], ['keep', 'Keep it running'], ['repair', 'Repair'], ['learn', 'Learn']],
  opens: (span) => `What the sprint from ${span} brought`,

  // One that is over: six questions, five answered by Agenity
  over: (span) => `The sprint from ${span}`,
  reached: 'Was its goal reached?',
  noGoal: 'It had none, because it was the first one.',
  goalIs: (title, proven) => (proven ? `Yes. “${title}” is proven.` : `No. “${title}” was not proven when it ended.`),
  keptWhat: 'What was promised, and what was kept?',
  keptSays: (s, unit) => (s.promise ? `${many(s.promise, unit)} in ${many(s.promised.length, 'ticket')}, and ${s.kept === s.promise ? 'all of them' : s.kept ? say(s.kept) : 'none'} ${s.kept > 1 ? 'are' : 'is'} proven.` : 'The first one promises nothing. It shows what the next ones can.'),
  between: 'What came in between?',
  nothingBetween: 'Nothing that somebody worked on.',
  betweenSays: (s, unit) => `${many(s.added.length, 'ticket')}, ${many(s.added_points, unit)}.`,
  returned: 'What came back?',
  nothingBack: 'Nothing that was proven before.',
  backSays: (s, unit) => `${many(s.back.length, 'ticket')}, ${many(s.back_points, unit)}.`,
  heldUp: 'What held it up most?',
  held: { ready: 'nobody had begun them', review: 'they waited for their review', built: 'they waited for their proof' },
  heldSays: (s, long) => (words.held[s.held] ? `Its tickets lay the longest while ${words.held[s.held]}: ${long(s.held_for)}, all of them together.` : 'Nothing: somebody was at work on its tickets all the time.'),
  another: 'What is done in another way since then?',
  change: 'One thing, and this is its ticket.',
  noChange: 'Nothing. Whoever leads has looked back at it.',
  notSaid: 'Whoever leads has not said it yet. Agenity asks them when their step ends.',
  noNeed: 'Nothing had to change: what was promised was kept, and nothing came back.',

  // How long they are
  choose: 'Change', howLong: 'How long', switchOn: 'Switch on',
  chooseTitle: 'How long is a sprint?',
  about: 'A sprint ends by your clock and starts or stops nothing. Urgent work goes in at once and is shown as added.',
  length: 'How long one lasts',
  lengths: [[2, '2 hours', 'At 00:00, 02:00, 04:00 and so on.'], [4, '4 hours', 'At 00:00, 04:00, 08:00, 12:00, 16:00 and 20:00.'], [24, 'A day', 'At midnight.'], [0, 'No sprints', 'Points, burn-down and the date of the end stay as they are.']],
  fits: (hours) => `Measured here, ${words.long(hours)} fit best: 85 of 100 tickets are proven within that time.`,
  notMeasured: 'After three sprints and 20 proven tickets this says which length fits what was measured here.',
  since: (hours) => (hours ? `A sprint lasts ${words.long(hours)} from now on.` : 'Sprints are off for this project.'),
  notChanged: 'That was not changed.',

  // The board
  onBoard: (s) => `Sprint until ${hourOf(new Date(s.until))}${s.promise ? `: ${say(s.kept)} of ${many(s.promise, 'point')} proven that it promises` : ''}`,
};
export default words;
