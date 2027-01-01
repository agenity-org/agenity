// What the state of a project says: the head of Home, the bar of an earlier moment, the board as it was
// and the page State. A sentence with a number or a name in it is a function (see the folder's index).
const number = new Intl.NumberFormat('en');
const say = (n) => number.format(n);
const many = (n, one) => `${say(n)} ${n === 1 ? one : `${one}s`}`;
const named = (t, n) => (t?.title ? `“${t.title}”` : `Ticket ${n}`); // its title is not in the log

const DATE = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
const HOUR = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' });
const DAY = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric' });
const DAY_OF_MONTH = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
const WEEKDAY = new Intl.DateTimeFormat('en-GB', { weekday: 'long' });
const DAY_AND_MONTH = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
const MONTH = new Intl.DateTimeFormat('en-GB', { month: 'short', year: 'numeric' });

/** How long something is, for a person: "2.5 hours". */
export function long(ms) {
  const minutes = ms / 60_000;
  if (minutes < 1) return 'less than a minute';
  if (Math.round(minutes) < 60) return many(Math.round(minutes), 'minute');
  const hours = minutes / 60;
  if (hours < 36) return many(hours < 10 ? Math.round(hours * 2) / 2 : Math.round(hours), 'hour');
  return many(Math.round(hours / 24), 'day');
}

/** So many tokens as a person reads them: "930 thousand". */
export const tokens = (n) => (n < 1000 ? say(Math.round(n)) : n < 999_500 ? `${say(Math.round(n / 1000))} thousand` : `${say(Math.round(n / 100_000) / 10)} million`);
const listed = (all) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);
const ACTIVITIES = { build: 'Building', rework: 'Repairing', review: 'Reading', proof: 'Looking whether it works', poker: 'Saying how big it is', planning: 'Planning and talking' };
const HANDED = { limit: 'because a subscription was used up', chosen: 'because you chose another model', given: 'because the lead gave it to another one' };
const usd = (n) => `$${n < 10 ? n.toFixed(2) : say(Math.round(n))}`;
const STEPS = { safe: 'Safety', setup: 'Setup', check: 'Check', walk: 'Walk', its_test: 'Its own test', tests: 'New tests' };

/** How often the safe date held until now. Under five nobody can say that. */
function kept({ held, of }) {
  if (of < 5) return ' How often such a safe date holds here is not known yet.';
  return held === of ? ` The safe date held each of the last ${say(of)} times.` : ` The safe date held ${say(held)} of the last ${say(of)} times.`;
}

/** A time that comes, as one says it: "tomorrow, 05:00", "Friday, 05:00", "Fri 15 Jan". */
function soon(at, now) {
  const midnight = (t) => new Date(t).setHours(0, 0, 0, 0), days = Math.round((midnight(at) - midnight(now)) / 86_400_000);
  if (days > 6) return DAY_AND_MONTH.format(at);
  return `${days <= 0 ? 'today' : days === 1 ? 'tomorrow' : WEEKDAY.format(at)}, ${HOUR.format(at)}`;
}

const words = {
  when: (at) => DATE.format(at),
  hour: (at) => HOUR.format(at),
  day: (at) => DAY.format(at),
  date: (at) => DAY_OF_MONTH.format(at),
  month: (at) => MONTH.format(at),
  number: say,
  points: (n, unit) => many(n, unit),

  // The head of Home
  hero: 'How far the project is',
  far: (done, all, unit) => (all === 0 ? 'Nothing is open' : done === all ? `All ${many(all, unit)} proven` : `${say(done)} of ${many(all, unit)} proven`),
  /** The first thing that somebody reads: how far that is what they have asked for. What Agenity itself has put there is not in it. */
  head: (l, unit) => (l.scope === 0 && l.own ? 'Nothing is planned yet' : words.far(l.proven, l.scope, unit)),
  /** And what is left of it, with what stands beside it. */
  stands: (l, unit, isNow) => [
    l.scope === 0 ? (l.own ? '' : words.nothingOpen) : l.left === 0 ? words.allDone : words.left(l),
    isNow && unit === 'point' && l.guessed ? words.notSized(l.guessed) : '',
    l.own_left ? words.ownLeft(l.own_left, unit) : l.scope === 0 && l.own ? words.ownDone(l.own, unit) : '',
  ].filter(Boolean).join(' '),
  ownLeft: (n, unit) => `Agenity’s own work for the project stands apart: ${many(n, unit)}, not proven yet.`,
  ownDone: (n, unit) => `Agenity’s own work for the project stands apart: ${many(n, unit)}, proven.`,
  own: 'Agenity’s own',
  nothingOpen: 'Each ticket is parked or dropped.',
  allDone: 'Nothing is left.',
  /** What is left, by where it stands. */
  left: (l) => {
    const parts = [[l.work, 'in work'], [l.review, 'in review'], [l.built, l.built === 1 ? 'waits for its proof' : 'wait for their proof'], [l.ready, 'not begun']].filter(([n]) => n > 0);
    return `${say(l.left)} left: ${parts.map(([n, where]) => `${say(n)} ${where}`).join(', ')}.`;
  },
  notSized: (n) => (n === 1 ? '1 of these points is a guess: its ticket has no size yet and counts like the usual one.' : `${say(n)} of these points are a guess: a ticket without a size counts like the usual one.`),
  before: 'The project had not begun.',

  // When it is done
  /** One or two sentences: the dates and how good such dates were, or what is missing. */
  done: (e, now) => {
    switch (e.no) {
      case 'early': { // only what is missing
        const all = [e.day && many(Math.max(1, e.day - e.hours), 'more hour'), e.need && many(Math.max(1, e.need - e.done), 'more proven ticket')].filter(Boolean);
        return `No date yet: that takes ${all.join(' and ')}.`;
      }
      case 'grows': return 'At least as much comes in as is done, so there is no end at this pace.';
      case 'quiet': return `Nothing was proven${e.since ? ` since ${DATE.format(e.since)}` : ' yet'}, so nobody can say when it is done.`;
      case 'untested': return `There is a date once ${say(e.need)} earlier ones could be compared with what really happened. So far: ${say(e.of)}.`;
      case 'uneven': return `This project is hard to foresee, so there is no date: ${e.of ? `of its last ${say(e.of)} safe dates only ${say(e.held)} held` : 'at the pace of its last days it is not done within 90 days'}.`;
    }
    const likely = soon(e.likely, now), safe = soon(e.safe, now), oneDay = new Date(e.likely).toDateString() === new Date(e.safe).toDateString();
    return `Likely done ${likely}, safely ${likely === safe ? 'at that time too' : oneDay ? `by ${HOUR.format(e.safe)} that day` : `by ${safe}`}.${kept(e)}`;
  },
  fromNow: 'When it is done is counted from now, and not from an earlier moment.',
  likely: 'likely',
  safe: 'safe',
  inAll: (n, unit) => `${many(n, unit)} in all`,
  isLeft: (n) => `${say(n)} left`,
  isDone: (n) => `${say(n)} done`,
  waits: (n) => `${say(n)} ${n === 1 ? 'waits' : 'wait'} for proof`,
  burn: (l, unit, from, end, up = false) => `Burn-${up ? 'up' : 'down'} since ${DATE.format(from)}: ${up ? `${many(l.proven, unit)} proven, ${say(l.left)} left of ${say(l.scope)}` : `${many(l.left, unit)} left of ${say(l.scope)}`}, ${say(l.built)} of them built and not proven yet.${end ? ` Likely done on ${DATE.format(end.likely)}, safely by ${DATE.format(end.safe)}.` : ''}`,
  slider: 'Go to a moment of the project',
  atMoment: (at, l, unit) => `${at ? DATE.format(at) : 'Now'}: ${say(l.proven)} of ${many(l.scope, unit)} proven, ${say(l.left)} left`,
  drag: 'Drag the point: the whole app goes back to that moment.',
  replay: 'Replay',
  stop: 'Stop',
  here: 'What happened here',
  last: 'Last',

  // The questions of the page State
  still: 'What stands still?',
  alone: (n) => `Nobody works on ${many(n, 'ticket')} that ${n === 1 ? 'is' : 'are'} in work.`,
  /** Several agents in one sentence. */
  several: (names) => (names.length > 3 ? `${names.slice(0, 2).join(', ')} and ${say(names.length - 2)} more` : listed(names)),
  /** Why nobody works on a ticket, and why an agent rests (internal/runtimehttp/alone.go). `now` is the clock of now, `n` how
   *  many `who` names, `of` whose money is used up. Home, Team, State and the conversation show the same sentence. */
  why: ({ why, who, n = 1, for: other, halt, of = '', most = 0, since, until }, now) => {
    const ago = long(Math.max(0, now - since)), it = who || 'An agent', many = n > 1, goesOn = many ? 'They go on' : 'It goes on';
    switch (why) {
      case 'waits': return other ? `${it} asked ${other} ${ago} ago and waits for the answer.` : `${it} asked you ${ago} ago and waits for your answer.`;
      case 'gone': return `${it} had it and is not here any more.`;
      case 'stopped': return `${it} is stopped.`;
      case 'paused': return `${it} is paused.`;
      case 'halted':
        if (halt === 'money') return of === it ? `${it} has used its ${usd(most)} and waits. ${goesOn} when you give it more.` : `The money of ${of} is used up, so ${it} ${many ? 'wait' : 'waits'}. ${goesOn} when you give more.`;
        return halt === 'model' ? `The model of ${it} is not there. ${goesOn} with another one.` : halt === 'plan' ? `The subscription of ${it} is refused: it has ended, or a payment is due. ${goesOn} with another one.` : `The sign-in of ${it} has ended. ${goesOn} after a new one.`;
      case 'rests': {
        const then = until ? ` until ${soon(until, now)}` : '', alone = `${goesOn} by ${many ? 'themselves' : 'itself'} then.`;
        return halt === 'day' ? `The daily limit of ${of} is used up, so ${it} ${many ? 'rest' : 'rests'}${then}. ${alone}` : `The subscription of ${it} is used up${then}. ${alone}`;
      }
      case 'again': return `${it} did not start.${until ? ` Agenity tries again ${soon(until, now)}.` : ''}`;
      case 'quiet': return `${it} has done nothing for ${ago}.`;
      default: return 'No agent has it.';
    }
  },
  nothingBegun: 'Nothing is in work.',
  usually: (half, usual) => `Half of the tickets here are proven within ${long(half)} after somebody began, and 85 of 100 within ${long(usual)}. That is the line.`,
  notUsual: 'How long a ticket usually takes here can be said after five that somebody began and somebody else has proven.',
  begunLabel: 'What is begun and not proven yet, and how long ago somebody began',
  handedInNow: 'Handed in.',
  waitsForProof: 'Waits for its proof.',
  tooLong: 'Longer than usual.',
  hasIt: (who, size) => (who ? `${who}, ${size}.` : `${size[0].toUpperCase()}${size.slice(1)}.`),
  back: (n) => (n === 1 ? 'Came back once.' : `Came back ${say(n)} times.`),
  show: (who) => `Show ${who}`,
  showAll: (n) => `Show all ${say(n)}`,
  long,

  whenDone: 'When is it done?',
  how: (n) => `The date above is counted from ${say(n)} possible courses. Each is made of what this project really proved, eight hours at a time. A bar says how many of them end there.`,
  ends: (e) => `When ${say(e.ends.length)} possible courses end: likely ${DATE.format(e.likely)}, safely by ${DATE.format(e.safe)}.`,
  endHere: (n, all) => `${say(n)} of ${say(all)} end here`,
  between: (from, to) => `${DATE.format(from)} to ${DATE.format(to)}`,
  nowWord: 'now',

  good: 'Is it right at the first try?',
  right: (first, done, shown) => {
    if (!done) return 'Nothing is proven yet.';
    const all = first === done, squares = `Each square is ${done > shown ? `one of the last ${say(shown)}` : 'one of them'}${all ? '' : ', and a hollow one came back'}.`;
    return `${all ? (done === 1 ? 'The one ticket that is proven was' : `All ${say(done)} proven tickets were`) : `${say(first)} of ${say(done)} proven tickets ${first === 1 ? 'was' : 'were'}`} right at the first try. ${squares}`;
  },
  provenLabel: 'The proven tickets, the newest last',
  pushes: (right, tries) => `Agenity checks what the agents push: ${say(right)} of ${say(tries)} ${right === 1 ? 'was' : 'were'} right at the first try.`,
  stopped: 'Where a check stopped a push:',
  stoppedLabel: 'How often each step stopped a push',
  step: (name) => STEPS[name] ?? name,

  costs: 'What does it cost?',
  noTokens: 'No agent has told how many tokens it used, so nobody knows.',
  pointCosts: (cost, proven, unit) => {
    if (!cost.points) return 'Nobody knows what a proven ticket cost: of none that is proven the tokens are known.';
    const some = cost.points < proven ? ` That is counted from ${say(cost.points)} of ${many(proven, unit)}, because of the others nobody knows it.` : '';
    return `A proven ${unit} took ${tokens(cost.proven / cost.points)} tokens.${some}`;
  },
  byModel: (unit) => `Tokens for each proven ${unit}, by the model that did all of the work at a ticket`,
  model: (id, names) => (id ? names[id] ?? id : 'Several models together'),
  tokens,
  besides: (cost, used) => {
    const parts = [[cost.open, 'are in work that is not proven yet'], [cost.dropped, 'went into tickets that were dropped'], [cost.none, 'into planning and talking']].filter(([n]) => n > 0).map(([n, where]) => `${tokens(n)} ${where}`);
    const again = cost.cached > 0 ? ` Of 100 tokens, ${say(Math.round((cost.cached / used) * 100))} were only read again, which costs a tenth or less.` : '';
    return `In all it took ${tokens(used)} tokens${parts.length ? `. Of these, ${listed(parts)}` : ''}.${again}`;
  },
  /** What was paid, and what the work on subscriptions would have cost without them. */
  money: ({ paid, worth, each }, unit) => [paid ? `Paid by use so far: ${usd(paid)}.` : '', worth ? `Without your subscriptions their work would have cost ${usd(worth)}.` : '', each ? `${paid && worth ? 'Together that' : 'That'} is ${usd(each)} for each proven ${unit}.` : ''].filter(Boolean).join(' '),
  usedFor: 'What the tokens were used for',
  activity: (name) => ACTIVITIES[name] ?? name,

  forMe: 'Does it wait for me?',
  waitsForMe: (n, past) => (n ? `${n === 1 ? (past ? 'One question waited' : 'One question waits') : `${say(n)} questions ${past ? 'waited' : 'wait'}`} for you.` : `Nothing ${past ? 'waited' : 'waits'} for you.`),
  notAsked: (days) => `In the last ${say(days)} days no agent asked you anything.`,
  waitedLabel: 'How long something waited for you on each day',
  nothing: 'nothing',

  pile: 'Where does work pile up?',
  piles: (l, unit) => {
    const parts = [[l.work, 'in work'], [l.review, 'in review'], [l.built, l.built === 1 ? 'waits for its proof' : 'wait for their proof']].filter(([n]) => n > 0).map(([n, where]) => `${say(n)} ${where}`);
    const begun = l.work + l.review + l.built;
    return `${begun ? `${many(begun, unit)} ${begun === 1 ? 'is' : 'are'} begun and not proven: ${listed(parts)}.` : 'Nothing is begun and not proven.'} A band that grows wider is a queue.`;
  },
  flow: (unit) => `How many ${unit}s stood where at each moment: proven, waiting for proof, in work and not begun`,
  whereItStands: 'How much stands where',
  bands: [['Proven', ['proven']], ['Waits for proof', ['built']], ['In work', ['work', 'review']], ['Not begun', ['ready']]],

  whoDid: 'Who worked on what?',
  laneSays: (whole, folded) => `${whole ? 'Since the beginning' : 'In these 7 days'}. A bar is the time in which an agent had a ticket in work; tap ${folded ? 'an agent to see its tickets' : 'it to open the ticket'}. Blue is still in work.`,
  noLanes: 'Of this time the log names no agent that had a ticket in work.',
  lanes: 'Which agent had which ticket in work, and when',
  hadIt: (b, time) => `${named(b, b.number)}, ${time}${b.open ? ', still in work' : ''}`,
  handed: (all) => {
    const times = (n) => (n === 1 ? 'once' : `${say(n)} times`), because = (why) => HANDED[why] ?? 'for another reason';
    const n = all.reduce((sum, [, n]) => sum + n, 0);
    return `${n === 1 ? 'A ticket' : 'Tickets'} went over to another agent ${times(n)}${all.length === 1 ? `, ${because(all[0][0])}` : `: ${listed(all.map(([why, n]) => `${times(n)} ${because(why)}`))}`}.`;
  },

  howLong: 'How long does a ticket take?',
  tookSays: (n, done) => `From the moment somebody began until its last proof, counted from ${done === 1 ? 'the one proven ticket' : `${n === done ? `all ${say(n)}` : `${say(n)} of ${say(done)}`} proven tickets`}${n < done ? '. Of the others nobody saw the beginning' : ''}.`,
  tookLabel: 'How many tickets took how long',
  spans: [[3600, 'Up to 1 hour'], [14_400, '1 to 4 hours'], [28_800, '4 to 8 hours'], [86_400, '8 to 24 hours'], [172_800, '1 to 2 days'], [259_200, '2 to 3 days'], [604_800, '3 to 7 days'], [0, 'More than 7 days']],
  sizesSay: (right) => `${right ? 'Bigger tickets take longer here, so their sizes say something about the time.' : 'A bigger ticket does not always take longer here, so the sizes say little about the time.'} Half of each size was proven within this time:`,
  sizesLabel: 'Within what time half of the tickets of each size were proven',

  atWork: (n, all) => `${say(n)} of ${many(all, 'agent')} ${n === 1 ? 'is' : 'are'} at work.`,
  copyLink: 'Copy the link',
  copied: 'Copied',
  notCopied: 'Take it from the address of this page',

  // What happened at a moment. `t` is the ticket, `s` how it stood from then on.
  happened: (e, t, s) => {
    const it = named(t, e.ticket), who = s?.who || e.name, by = e.byPerson ? 'You' : e.name || 'Somebody';
    switch (e.kind) {
      case 'ticket.created': return `${it} came on the board`;
      case 'ticket.sized': return `${it} was sized: ${many(s?.points ?? 0, 'point')}`;
      case 'ticket.typed': return `${it} became another kind of work`;
      case 'ticket.split': return `${it} was cut into smaller ones`;
      case 'ticket.parked': return s?.place === 'parked' ? `${it} was parked` : `${it} was taken up again`;
      case 'ticket.dropped': return `${it} was dropped`;
      case 'ticket.reopened': return `${it} was opened again`;
      case 'ticket.own': return `${it} counts apart: Agenity itself has put it there`;
      case 'work.started': return `${by} began ${it}`;
      case 'work.handed_over': return e.ticket ? `${it} went over to ${who || 'another agent'}` : 'The lead went over to another model';
      case 'work.submitted': return `${it} was handed in for review`;
      case 'work.built': return `${it} was built and waits for its proof`;
      case 'review.passed': return `${it} passed its review`;
      case 'review.returned': return `${it} came back from its review`;
      case 'proof.passed': return `${it} was proven`;
      case 'proof.failed': return `${it} did not pass its proof`;
      case 'deploy.done': return 'A new version went live';
      case 'deploy.failed': return 'A new version could not go live';
      case 'deploy.restored': return 'The version before went live again';
      case 'sprint.opened': return 'A sprint began';
      case 'sprint.closed': return 'The sprint ended';
      case 'limit.reached': return `${e.name || 'An agent'} reached the limit of its subscription`;
      case 'limit.reset': return `${e.name || 'An agent'} can use its subscription again`;
      default: return e.ticket ? `${it} changed` : 'Something changed';
    }
  },

  // The bar over the whole app
  past: 'Earlier moment',
  pastBar: (at) => DATE.format(at),
  pastReadOnly: 'You look at the past. Nothing changes in it.',
  onlyNow: 'Agents, Library and the conversations show now.',
  goBack: 'Back in time',
  earlier: 'A day earlier',
  later: 'A day later',
  backToNow: 'Back to now',
  nothingActs: 'Nothing can be changed at an earlier moment. “Back to now” leads back.',
  notDrawnThen: 'This moment could not be shown',
  notDrawn: 'This page could not be shown',
  notDrawnWhy: (error) => `Agenity made a mistake while it drew it: ${error}`,

  // In work, and the board as it was
  nobody: 'Nothing was in work.',
  since: (who, ms) => [who, `for ${long(ms)}`].filter(Boolean).join(', '),
  /** What stands in a column of the board: the points that somebody has said, and how many tickets have none. */
  sum: (points, unsized) => [points || !unsized ? many(points, 'point') : '', unsized ? `${say(unsized)} without a size` : ''].filter(Boolean).join(', '),
  size: (s) => (s.own ? words.own : s.guessed ? 'no size yet' : many(s.points, 'point')),
  cameBack: (n) => (n === 1 ? 'came back once' : `came back ${say(n)} times`),
  boardThen: (at) => `The board on ${DATE.format(at)}`,
  columns: [
    ['Wishes', ['wishes']], ['Ready', ['ready']], ['In work', ['work', 'review']], ['Waits for proof', ['built']], ['Proven', ['proven']], ['Set aside', ['parked']],
  ],
  handedIn: 'handed in',
  noPast: 'These agents belong to no project, so Agenity does not know an earlier board of them.',
  nothingHere: 'Empty',
  others: (n) => `and ${say(n)} more`,

  // Trouble
  what: 'how far the project is', // "Looking up ..."
  failed: 'The state of the project could not be shown',
  whoFailed: 'Who does what could not be shown',
  whoWhat: 'who does what',
  notFresh: (at) => `This is from ${DATE.format(at)}. Agenity does not answer now, and this page goes on asking.`,
  noServer: (server, at) => `${server || 'The Git server'} does not answer now.${at ? ` The tickets are as they were on ${DATE.format(at)}.` : ' Agenity shows what it knows.'}`,
  noRepo: ['No tickets here', 'This project is not on GitHub, GitLab or another Git server, so there are no tickets to count.'],
  notRead: 'The tickets cannot be read now',
  noTickets: ['No tickets yet', 'The Tech Lead makes them when the work begins, and what is left stands here from then on.'],

  // The numbers
  daily: 'How fast does it go?',
  dailySays: (n, days, unit) => `${many(n, unit)} proven in ${many(days, 'day')}. A column under the line is a day on which more came back than was proven.`,
  dailyLabel: (unit) => `What was proven on each day, in ${unit}s`,
  provenOn: (day) => `proven on ${day}`,
  lostOn: (day) => `more came back on ${day} than was proven`,
  arrows: 'The arrow keys go from one day to the next.',
  table: 'The numbers as a table',
  tableHead: ['Day', 'In all', 'Proven', 'Wait for proof', 'Left', 'Tickets proven'],
};

export default words;
