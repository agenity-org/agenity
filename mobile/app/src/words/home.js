// What Home of the app says, and the questions that stand in its chats too. The page has a Home of its own (web/src/words/home.js, docs/adr/0064).
import { long } from '../../../../web/src/words/state.js';
const times = (n) => (n === 1 ? 'once' : `${n} times`);
const NOTHING = 'Nothing waits for you.';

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
  project: 'Project',
  all: 'All projects',
  /** What a project is called. The agents that belong to none are in one that the daemon calls "default". */
  called: (project) => (project && project !== 'default' ? project : 'Without a project'),
  /** What an agent is called. "lead", "lead-2" and "shop-lead" are no names that a person gave: such a lead is called what it is. */
  agent: (name, leads) => (leads && /(^|-)lead(-\d+)?$/.test(name) ? 'Tech Lead' : name),
  of: (who, project) => `${who} · ${project}`,
  the: 'your project',
  theAll: 'your projects',

  // When something was.
  now: 'just now',
  minutesAgo: (n) => (n === 1 ? '1 minute ago' : `${n} minutes ago`),
  yesterday: (clock) => `yesterday, ${clock}`,
  day: (day, clock) => `${day}, ${clock}`,
  at: (clock) => `at ${clock}`,
  since: (when) => `since ${when}`,

  // The head.
  wasSo: (when) => `How it was: ${when}`,
  points: 'Points proven',
  tickets: 'Tickets proven', // while nobody has sized one
  pointsOf: (proven, of) => `${proven} of ${of}`,
  guessed: (n) => (n === 1 ? 'One point is a guess: that ticket has no size yet.' : `${n} points are a guess: their tickets have no size yet.`),
  oldTickets: (when) => `The Git server does not answer. The tickets are as they were ${when}.`,
  noServer: 'The Git server does not answer. The tickets are as Agenity knew them last.',
  notShown: 'Your project cannot be shown now',
  notNew: (when) => `This is how it was ${when}`,
  none: 'There is no project yet',
  noneWhy: 'Say what you want to get done. Agenity makes the project and finds who does it.',
  begin: 'Say what you want',

  // For you.
  forYou: 'For you',
  forYouThen: 'Waited for you then',
  only: 'Only what nobody else can answer.',
  /** What stands there while nobody asks them anything, also with whom it is when a ticket waits for its proof. Who rests, and why, stands under it.
   *  @param {{ all?: boolean, at_work?: number, all_rest?: boolean, rest?: { why: string }[], proofs?: Looks[] }} home */
  quiet: ({ all: more = false, at_work: works = 0, all_rest: all = false, rest = [], proofs = [] }) => {
    const needs = rest.some((r) => r.why === 'halted'); // it goes on when they do something
    return [needs ? '' : NOTHING, all ? 'The team rests.' : works && !needs ? 'The team goes on.' : '', ...whoLooks(proofs, more)].filter(Boolean).join(' ');
  },
  nothingThen: 'Nothing.',
  waited: (days, asked, hours) => `${days === 1 ? 'Today' : `In the last ${days} days`} you were asked ${times(asked)}. Something waited for you for ${long(hours * 3_600_000)}.`,
  lookAt: (n) => `${n} tickets are built. Do they work?`,
  alsoLook: (n) => (n === 1 ? 'And one more ticket:' : `And ${n} more tickets:`),
  lookMore: (n) => (n === 1 ? 'Show one more' : `Show ${n} more`),
  open: (what) => `Open ${what.replace(/^https?:\/\/|\/$/g, '')}`,
  youDecide: 'You decide',
  answer: 'Answer …',
  somethingElse: 'Something else …',
  yourAnswer: 'Your answer',
  readPlan: 'Read the plan',
  answered: (text) => `Your answer: ${text}`,
  untilThen: 'Until then:',

  // To look at.
  look: 'To look at',
  nothingNew: 'Nothing new.',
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
  keptMe: 'Kept for you. It stands in the library, with all that is yours.',
  notKept: 'Not kept.',
  mine: 'Kept for you',
  mineCount: (n) => `Kept for you: ${n}`,
  mineAt: 'Nobody else sees it here. It stands in the library too, under Mine: there you find it by its words.',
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
  projects: 'Your projects',
  work: 'At work',
  workThen: 'In work then',
  nobody: 'Nobody is at work now.',
  ticket: (n) => `#${n}`,
  newFirst: 'New in the last day',
  newSince: (when) => `New since ${when}`,
  newThen: 'What was new then',
  unchanged: 'Nothing has changed.',
  same: (when) => `Nothing has changed since ${when}.`,
  sameFirst: 'Nothing is new in the last day.',
  sameThen: 'Nothing was new then.',
  more: (n) => `And ${n} more. They stand in the chats and on the board.`,
  // What happened, in one word each.
  what: { ticket: 'Done', finished: 'Finished', decision: 'Decided', question: 'Needs no answer any more' },
  itWas: (what, text) => `${what}: ${text}`,
  takeBack: 'Take back',
  takesBack: 'Taking it back …',
  tookBack: 'Taken back. The agent undoes it where that is possible.',
  decided: (n) => `Decided for you before that: ${n}`,
};
