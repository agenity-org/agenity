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
  if (minutes < 60) return many(Math.round(minutes), 'minute');
  const hours = minutes / 60;
  if (hours < 36) return many(hours < 10 ? Math.round(hours * 2) / 2 : Math.round(hours), 'hour');
  return many(Math.round(hours / 24), 'day');
}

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
        const all = [e.day && ['a day of work', many(e.hours, 'hour')], e.need && [many(e.need, 'proven ticket'), many(e.done, 'proven ticket')]].filter(Boolean);
        return `When it is done can be said after ${all.map(([is]) => is).join(' and ')}. So far: ${all.map(([, is]) => is).join(', ')}.`;
      }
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
  waits: (n) => `${say(n)} ${n === 1 ? 'waits' : 'wait'} for proof`,
  burn: (l, unit, from, end) => `Burn-down since ${DATE.format(from)}: ${many(l.left, unit)} left of ${say(l.scope)}, ${say(l.built)} of them built and not proven yet.${end ? ` Likely done on ${DATE.format(end.likely)}, safely by ${DATE.format(end.safe)}.` : ''}`,
  slider: 'Go to a moment of the project',
  atMoment: (at, l, unit) => `${at ? DATE.format(at) : 'Now'}: ${say(l.proven)} of ${many(l.scope, unit)} proven, ${say(l.left)} left`,
  drag: 'Drag the point: the whole app goes back to that moment.',
  replay: 'Replay',
  stop: 'Stop',
  here: 'What happened here',
  last: 'Last',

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
      case 'sprint.added': return `${it} came into the sprint`;
      case 'sprint.removed': return `${it} left the sprint`;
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
  onlyNow: 'What the agents do, say and cost is shown as it is now.',
  backToNow: 'Back to now',

  // In work, and the board as it was
  inWorkNow: 'In work now',
  inWorkThen: 'In work then',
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
  notFresh: (at) => `This is from ${DATE.format(at)}. Agenity does not answer now, and this page goes on asking.`,
  noServer: (server, at) => `${server || 'The Git server'} does not answer now.${at ? ` The tickets are as they were on ${DATE.format(at)}.` : ' Agenity shows what it knows.'}`,
  noRepo: ['No tickets here', 'This project is not on GitHub, GitLab or another Git server, so there are no tickets to count.'],
  noTickets: ['No tickets yet', 'The Tech Lead makes them when the work begins, and what is left stands here from then on.'],

  // The numbers
  daily: (unit) => `Proven each day (${unit}s)`,
  dailySays: (n, days, unit) => `${many(n, unit)} on ${many(days, 'day')}.`,
  dailyLabel: (unit) => `What was proven on each day, in ${unit}s`,
  provenOn: (day) => `proven on ${day}`,
  lostOn: (day) => `more came back on ${day} than was proven`,
  arrows: 'The arrow keys go from one day to the next.',
  table: 'The numbers as a table',
  tableHead: ['Day', 'In all', 'Proven', 'Wait for proof', 'Left'],
};

export default words;
