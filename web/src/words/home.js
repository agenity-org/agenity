// What Home says, and the questions and the things to look at that stand in the chat too.
import { long, tokens } from './state.js';

// The numbers of the work (docs/adr/0066). `unit` is "points", or "tickets" while nobody has sized one.
const say = (n) => new Intl.NumberFormat('en', { maximumFractionDigits: 1 }).format(n);
const count = (n, unit = 'points') => `${say(n)} ${n === 1 ? unit.slice(0, -1) : unit}`;
const SOME_DAY = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
const SHORT_DAY = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
const CLOCK = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' });
const days = (n) => (n === 1 ? '1 day' : `${say(n)} days`);
const NO_END = { grows: 'No end at this pace', early: 'Too little has happened yet', quiet: 'Nothing was done for a day', untested: 'Its dates are not tested yet', uneven: 'Its pace is too uneven' };

const numbers = {
  title: 'How the work stands',
  /** Under the name of the page: what is left of the whole. */
  left: (left, of, unit) => (of === 0 ? 'Nothing is planned yet' : left === 0 ? `All ${count(of, unit)} are done` : `${say(left)} of ${count(of, unit)} left`),
  what: 'how the work stands',
  failed: 'The numbers cannot be shown now',
  notNew: (when) => `This is how it was ${when}`,
  asOf: (when) => `The Git server does not answer. This is how the tickets were ${when}.`,
  then: (when) => `How it was: ${when}`,
  count,

  // Since when a person looks.
  since: 'Since when',
  spans: { visit: 'Last visit', first: 'Last day', today: 'Today', week: '7 days' }, // first: they have not been here before
  spansThen: { today: 'That day', week: '7 days' },
  done: (n, unit) => [say(n), `${n === 1 ? unit.slice(0, -1) : unit} done`],
  came: (n) => [say(n), 'came in'],
  change: (n) => (n === 0 ? ['As many', 'left'] : [`${say(Math.abs(n))} ${n < 0 ? 'fewer' : 'more'}`, 'left']),
  from: { visit: (when) => `since your last visit, ${when}`, first: (when) => `since ${when}`, today: () => 'since midnight', week: () => 'in the last 7 days' },
  fromThen: { today: 'on that day', week: 'in the 7 days before' },
  /** What else changed how much is left, so that the three numbers add up. */
  also: ({ out = 0, sized = 0, dropped = 0 }, unit) => [
    out > 0 ? `${count(out, unit)} went out with ${dropped === 1 ? 'a ticket that was' : `${say(dropped)} tickets that were`} dropped or set aside.` : '',
    sized ? `Other sizes made it ${say(Math.abs(sized))} ${sized > 0 ? 'more' : 'less'}.` : '',
  ].filter(Boolean).join(' '),

  // All projects beside each other.
  table: 'All projects and how far they are',
  columns: { project: 'Project', left: 'Left', done: 'Done of the whole backlog', sprint: 'Sprint and velocity', end: 'Done likely' },
  sinceColumn: { visit: (when) => `Since ${when}`, today: () => 'Today', week: () => 'In 7 days' },
  together: 'All together',
  without: (n) => (n === 1 ? 'One project is not in the last line: nobody has sized a ticket there, so it counts in tickets.' : `${say(n)} projects are not in the last line: nobody has sized a ticket there, so they count in tickets.`),
  unitOf: (n, unit) => (n === 1 ? unit.slice(0, -1) : unit),
  part: (n, of) => `${of > 0 ? Math.floor((n / of) * 100) : 0}%`,
  of: (n, of) => `${say(n)} of ${say(of)}`,
  nDone: (n) => `${say(n)} done`,
  nCame: (n) => `${say(n)} came in`,
  trouble: { none: 'No tickets yet', unknown: 'Nobody can say now where its tickets are', unread: 'Its numbers cannot be read now' },
  noSprint: 'No sprint runs',
  pace: (v) => `${say(v.mean)} ${v.days ? 'a day' : 'a sprint'}`,
  trend: { faster: 'faster', slower: 'slower', steady: 'steady' },
  mini: (line, unit) => `From ${count(line.left[0], unit)} on ${SHORT_DAY.format(new Date(line.from))} to ${say(line.left.at(-1))}`,

  // When it is done.
  date: (at) => SOME_DAY.format(new Date(at)),
  short: (at) => SHORT_DAY.format(new Date(at)),
  /** [the date or why there is none, how it is beside the plan]. */
  end: (e) => (!e || e.is === 'none' ? ['No work yet', ''] : e.is === 'done' ? ['Done', ''] : e.is !== 'date' ? [e.is === 'early' || e.is === 'untested' ? 'No date yet' : 'No date', NO_END[e.is]] : [SOME_DAY.format(new Date(e.likely)), numbers.beside(e)]),
  beside: (e) => (!e.plan ? 'No plan yet' : !e.days ? 'As planned' : `${days(Math.abs(e.days))} ${e.days > 0 ? 'after' : 'before'} the ${e.plan > 1 ? 'new' : 'first'} plan`),
  /** Why there is no end: what came in and what was done. */
  grows: (p, unit) => `In the last ${p.hours < 48 ? `${say(p.hours)} hours` : days(Math.round(p.hours / 24))} ${count(p.came + Math.max(0, p.sized), unit)} came in and ${say(p.done)} ${p.done === 1 ? 'was' : 'were'} done, so the backlog does not shrink. At this pace the work does not end.`,

  // The large picture of one project.
  picture: 'What is left, and when it is done',
  ways: 'How it is drawn',
  way: { down: 'Burn-down', up: 'Burn-up' },
  isDone: (n) => `${say(n)} done`,
  lines: { left: 'left', done: 'done', all: 'all there is to do', likely: 'likely done', first: 'first plan', new: 'new plan', span: 'the time you look at' },
  noDate: 'no date yet',
  asked: 'It leaves the plan. A new one waits for your yes.',
  toInbox: 'See it in the Inbox',
  refused: (at) => `You kept the plan on ${SHORT_DAY.format(new Date(at))}.`,
  noPlan: {
    today: () => 'The first plan is kept tonight, as the work stands then.',
    unsized: (p) => `The first plan is kept on the day on which more than half of the tickets have a size. Now ${say(p.sized)} of ${count(p.tickets, 'tickets')} ${p.sized === 1 ? 'has' : 'have'} one.`,
    few: (p) => `The first plan is kept when there are at least ${say(p.need ?? 5)} tickets. Now there ${p.tickets === 1 ? 'is 1' : `are ${say(p.tickets)}`}.`,
  },

  // The sprint.
  sprint: (until) => `Sprint until ${CLOCK.format(new Date(until))}`,
  sprintNone: 'Sprint',
  sprintPace: (n) => (n === 0 ? 'On pace' : n > 0 ? `${say(n)} ahead` : `${say(-n)} behind`),
  sprintOf: (s, unit) => `${say(s.proven)} of ${count(s.of, unit)} proven. At an even pace it would be ${say(s.even)} now.`,
  sprintLine: (s, unit) => `What is left of the sprint, from ${count(s.of, unit)} at ${CLOCK.format(new Date(s.from))} to none at ${CLOCK.format(new Date(s.until))}`,
  even: 'even pace',
  promised: 'promised',
  sprintWhy: 'No sprint with a promise runs now.',
  sprintOff: 'Sprints are off for this project, so its days count.',

  // How fast.
  velocity: 'Velocity',
  velocitySays: 'What one sprint brings, or one day where sprints are off.',
  velocityNone: 'It is counted from the first sprint that is over.',
  velocityNoneDays: 'It is counted from the first day that is over.',
  velocityLine: (v) => `What each of the last ${say(v.last.length)} ${v.days ? 'days' : 'sprints'} brought`,
  velocityOf: (v, i) => { const ago = v.last.length - i; return v.days ? (ago === 1 ? 'Yesterday' : `${ago} days ago`) : ago === 1 ? 'The last sprint' : `${ago} sprints ago`; },
  mean: 'mean',
  needs: (v, unit) => `The plan needs ${count(Math.ceil(v.needs * 10) / 10, unit)} ${v.days ? 'a day' : 'a sprint'}.`,
  needsMore: 'That is more than it brings now.',
  goes: { faster: 'It goes faster than before.', slower: 'It goes slower than before.', steady: 'It goes as before.' },

  // Whether the backlog gets smaller.
  shrinks: 'Does the backlog shrink?', tooEarly: 'Too early to say',
  yes: 'Yes',
  no: 'No',
  still: 'Nothing was done and nothing came in during the last 7 days.',
  week: (m, unit) => `In the last 7 days ${count(m.done, unit)} ${m.done === 1 ? 'was' : 'were'} done and ${say(m.came)} came in.`,
  daysLine: 'What was done and what came in on each day',
  day: 'Day',
  dayOf: (day) => SOME_DAY.format(new Date(`${day}T12:00`)),
  dayShort: (day) => SHORT_DAY.format(new Date(`${day}T12:00`)),
  kindsOf: { done: 'done', came: 'came in' },

  // What came in after the first plan.
  cameAfter: 'Came in after the first plan',
  cameNone: 'Nothing came in since then.',
  cameWaits: 'As soon as there is a first plan, all that comes in after it stands here, by its kind.',
  planWas: (p, unit) => `The first plan had ${count(p.of, unit)} on ${SHORT_DAY.format(new Date(p.at))}.`,
  cameKinds: 'What came in, by kind',
  inTickets: (n) => count(n, 'tickets'),

  // What was finished.
  finished: { visit: 'Finished since your last visit', first: 'Finished in the last day', today: 'Finished today', week: 'Finished in the last 7 days' },
  finishedThen: { today: 'Finished on that day', week: 'Finished in the 7 days before' },
  finishedNone: 'Nothing was finished in this time.',
  more: (n) => `Show ${say(n)} more`,
  moreNot: (n) => `And ${say(n)} more. The Board has them all.`,

  allCost: 'More about speed and cost',
  allCostSays: 'By model, by the size of a ticket, by agent, and what it was for',
  all: 'More about this project',
  allSays: 'What stands still, who works on what, the sprints, each day, who does what',

  // Quality.
  scoresOf: 'Six scores for each project. Every one is counted from what happened: no agent gives itself a mark.',
  noScores: 'Too little has happened to say how good it is.',
  scoreNone: 'nobody knows yet',

  // Speed and cost.
  price: 'Tokens for one point',
  priceOf: (n) => tokens(n),
  priceSays: (p) => `${tokens(p.tokens)} tokens went into the ${count(p.points)} that are proven and whose tokens are known.`,
  priceNone: 'It is known from the first proven ticket on whose tokens were counted.',
  took: 'From “taken” to proven',
  tookSays: 'Half of the tickets of a kind took no longer than this.',
  tookNone: 'It is known when a few tickets of a kind are proven.',
  tookOf: (seconds) => long(seconds * 1000),
  kinds: { story: 'Stories', bug: 'Bugs', test: 'Tests', text: 'Texts', research: 'Research' },
  few: 'too few yet',
  countsTickets: 'counted in tickets',
  whose: 'Whose subscription has worked',
  whoseOf: (n) => `${tokens(n)} tokens`,
  whoseGone: 'One that is not here any more',
  whoseOld: 'Before Agenity noted whose it was',
  whoseNone: 'Nothing was used yet.',
  whoseBy: (name, whose) => (whose ? `${name}, of ${whose}` : name),
};
const times = (n) => (n === 1 ? 'once' : `${n} times`);

/** A ticket that waits for its proof, and with whom that is: somebody, or this person, who was asked and can still say it.
 *  @typedef {{ ticket: number, who?: string, yours?: boolean }} Looks */
/** @param {Looks[]} proofs
 *  @param {boolean} more of several projects, whose tickets can have the same number */
function whoLooks(proofs, more) {
  const these = (/** @type {Looks[]} */ some) => (some.length === 1 ? (more ? '1 ticket works' : `ticket ${some[0].ticket} works`)
    : more || some.length > 4 ? `${some.length} tickets work` : `tickets ${some.slice(0, -1).map((p) => p.ticket).join(', ')} and ${some.at(-1)?.ticket} work`);
  const nobody = proofs.filter((p) => !p.who && !p.yours), yours = proofs.filter((p) => p.yours);
  return [
    ...[...new Set(proofs.map((p) => p.who).filter(Boolean))].map((who) => `${who} looks whether ${these(proofs.filter((p) => p.who === who))}.`),
    nobody.length ? `Agenity sees to it that somebody looks whether ${these(nobody)}.` : '',
    yours.length ? `You can still say on the Board whether ${these(yours)}.` : '',
  ];
}

export default {
  title: 'Home',
  numbers,
  page: {
    tabs: { progress: 'Progress', quality: 'Quality', cost: 'Speed and cost' },
    why: { progress: 'How far the work is, and when it is done.', quality: 'What was proven, and what the checks say.', cost: 'How long things take, and what they use.' },
  },
  project: 'Project',
  all: 'All projects',
  /** What a project is called. The agents that belong to none are in one that the daemon calls "default". */
  called: (project) => (project && project !== 'default' ? project : 'Without a project'),
  /** What an agent is called. "lead", "lead-2" and "shop-lead" are no names that a person gave: such a lead is called what it is. */
  agent: (name, leads) => (leads && /(^|-)lead(-\d+)?$/.test(name) ? 'Tech Lead' : name),
  of: (who, project) => `${who} · ${project}`,

  // When something was.
  now: 'just now',
  minutesAgo: (n) => (n === 1 ? '1 minute ago' : `${n} minutes ago`),
  yesterday: (clock) => `yesterday, ${clock}`,
  day: (day, clock) => `${day}, ${clock}`,
  at: (clock) => `at ${clock}`,
  since: (when) => `since ${when}`,

  // The head.
  oldTickets: (when) => `The Git server does not answer. The tickets are as they were ${when}.`,
  noServer: 'The Git server does not answer. The tickets are as Agenity knew them last.',
  whatIsNew: 'what is new',
  newsNot: 'What is new cannot be shown now',
  notNew: (when) => `This is how it was ${when}`,

  // What holds the work up. What waits for them stands in the Inbox.
  holdsUp: 'What holds the work up',
  heldUp: 'What held the work up',
  waitedThen: (n) => (n === 1 ? 'One question waited for you then.' : `${n} questions waited for you then.`),
  /** With whom it is when a ticket waits for its proof. Who rests, and why, stands above it.
   *  @param {{ all?: boolean, all_rest?: boolean, proofs?: Looks[] }} home */
  looks: ({ all: more = false, all_rest: all = false, proofs = [] }) => [all ? 'The team rests.' : '', ...whoLooks(proofs, more)].filter(Boolean).join(' '),
  waited: (days, asked, hours) => `${days === 1 ? 'Today' : `In the last ${days} days`} you were asked ${times(asked)}. Something waited for you for ${long(hours * 3_600_000)}.`,
  open: (what) => `Open ${what.replace(/^https?:\/\/|\/$/g, '')}`,
  readPlan: 'Read the plan',
  answered: (text) => `Your answer: ${text}`,

  // For you, as Home of the app for the phone has it. It has no Inbox yet.
  forYou: 'For you',
  forYouThen: 'Waited for you then',
  only: 'Only what nobody else can answer.',
  /** What stands there while nobody asks them anything, also with whom it is when a ticket waits for its proof. Who rests, and why, stands under it.
   *  @param {{ all?: boolean, at_work?: number, all_rest?: boolean, rest?: { why: string }[], proofs?: Looks[] }} home */
  quiet: ({ all: more = false, at_work: works = 0, all_rest: all = false, rest = [], proofs = [] }) => {
    const needs = rest.some((r) => r.why === 'halted'); // it goes on when they do something
    return [needs ? '' : 'Nothing waits for you.', all ? 'The team rests.' : works && !needs ? 'The team goes on.' : '', ...whoLooks(proofs, more)].filter(Boolean).join(' ');
  },
  nothingThen: 'Nothing.',
  youDecide: 'You decide',
  answer: 'Answer …',
  somethingElse: 'Something else …',
  yourAnswer: 'Your answer',
  untilThen: 'Until then:',
  look: 'To look at',

  // To look at.
  large: (name) => `See it large: ${name}`,
  files: (n) => (n === 1 ? '1 file' : `${n} files`),
  download: (name, size) => `Download ${name}, ${size}`,
  bytes: (n) => (n < 1000 ? `${n} bytes` : n < 1e6 ? `${Math.round(n / 1000)} KB` : `${(n / 1e6).toFixed(1)} MB`),
  keepProject: 'Keep for the project',
  keepMe: 'Keep for me',
  keepNo: 'No',
  keeping: 'Keeping it …',
  keptProject: 'Kept for the project:',
  inRepo: 'in its repository.',
  keptHere: 'Kept for the project, in the Library.',
  keptMe: 'Kept for you. It stands in the library, with all that is yours.',
  notKept: 'Not kept.',
  mine: 'Kept for you',
  mineCount: (n) => `Kept for you: ${n}`,
  mineAt: 'Nobody else sees it here. It stands in the library too, with all that is yours: there you find it by its words.',
  mineWhat: 'what you have kept',
  mineTrouble: 'What you have kept cannot be shown now',
  mineNone: 'Nothing is kept here any more',
  keptAt: (when) => `kept ${when}`,
  drop: 'Delete',
  dropSure: 'Press again to delete it',

  // What agents say that did not work, since the person was here. It asks nothing of them.
  wrong: 'What went wrong',
  wentWrong: (n) => `${n} went wrong`,
  moreWrong: (n) => `And ${n} more`,

  // The rest of the page.
  ticket: (n) => `#${n}`,
  newFirst: 'New in the last day',
  newSince: (when) => `New since ${when}`,
  newThen: 'What was new then',
  more: (n) => `And ${n} more. They stand in the chats and on the board.`,
  // What happened, in one word each.
  what: { ticket: 'Done', finished: 'Finished', decision: 'Decided', question: 'Needs no answer any more' },
  itWas: (what, text) => `${what}: ${text}`,
  takeBack: 'Take back',
  takesBack: 'Taking it back …',
  tookBack: 'Taken back. The agent undoes it where that is possible.',
  decisions: 'Decided for you',
  decided: (n) => `Decided for you before that: ${n}`,
};
