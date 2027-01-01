// What the board and the sheet of a ticket say. A sentence with a number or a name in it is a function (see
// the folder's index).
import state, { tokens } from './state.js';
import waits from './waits.js';

const { number: say, when } = state;
const many = (n, one, more = `${one}s`) => `${say(n)} ${n === 1 ? one : more}`;
const list = (all) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);
const points = (n) => many(n, 'point');
const lasts = (s) => (s < 90 ? many(Math.round(s), 'second') : s < 5400 ? many(Math.round(s / 60), 'minute') : many(Math.round(s / 360) / 10, 'hour'));
const inBoxes = (n, seconds) => `${many(n, 'command')} in boxes, together ${lasts(seconds)}`;

/** The log says of a person only that it was one, so with several people nobody reads "you" there. */
const you = (several) => (several ? 'one of you' : 'you');

const TYPES = {
  story: 'Story', bug: 'Bug', task: 'Task', chore: 'Chore', spike: 'Research', test: 'Test', document: 'Text', review: 'Review',
  pipeline: 'Pipeline', deployment: 'Deployment', incident: 'Incident', security: 'Security', debt: 'Debt',
};
const type = (t) => TYPES[t || 'story'] ?? t;
const COLUMNS = { wishes: 'Wishes', ready: 'Ready', work: 'In work', built: 'Waits for proof', proven: 'Proven', parked: 'Set aside' };
const LOOKED = { count: 'How much changes?', compare: 'Which proven ticket is like it?', risk: 'What can go wrong?' };
const named = (title, number) => (title ? `“${title}”` : `Ticket ${number}`);

export default {
  when, points, type,
  say,
  long: (iso, now) => state.since('', Math.max(0, now - +new Date(iso))),

  // The board
  board: 'Board',
  about: 'All types of work count. Points burn only when somebody else has proven it in use.',
  column: (id) => COLUMNS[id],
  sum: state.sum,
  own: state.own,
  sums: (p, t, unsized) => `${points(p)} in ${many(t, 'ticket')}${unsized ? `, ${say(unsized)} of them without a size` : ''}`,
  empty: 'Empty',
  drop: 'Put it here',
  setAside: 'Set it aside: it does not count until somebody takes it up',
  waitsForYou: 'Waits for you',
  waitsFor: (name) => `Waits for ${name}`,
  held: (reds, name) => `Held: ${reds} red checks in a row. ${name ? `${name} decides how it goes on` : 'It waits in the Inbox'}`,
  testFirst: (name) => `${name} writes its test first`,
  noTest: 'It is built without a test of its own',
  waitsElsewhere: waits.ticketWaits, waitedElsewhere: waits.waited, whoWaits: waits.title,
  worksAt: (name) => `${name} works on it`,
  looksAt: (name) => `${name} looks whether it works`,
  handedIn: 'Handed in',
  noSize: 'No size yet',
  sizeUnknown: (p) => `Nobody has said how big it is. It counts as ${points(p)}.`,
  back: (n) => (n === 1 ? 'Came back once' : `Came back ${say(n)} times`),
  older: (n) => `${many(n, 'older one is', 'older ones are')} not shown.`,
  showAll: 'Show all',
  again: 'Load the tickets again',
  theBoard: 'the board',
  failed: 'The board could not be shown',
  notFresh: (at) => `Agenity does not answer now. This is the board from ${when(at)}, and the page goes on asking.`,
  /** why is what it said. A sentence that names the server already says all of it. */
  noServer: (server, at, why = '') => {
    const all = !!server && why.startsWith(server);
    return [all ? why : `${server || 'The Git server'} does not answer now.`, at ? `The tickets are as they were on ${when(at)}.` : '', all ? '' : why].filter(Boolean).join(' ');
  },
  noTickets: 'No tickets yet',
  noTicketsWhy: 'The Tech Lead makes them when the work begins, and each stands here from then on.',

  // The page: its tabs, and the backlog in its order (docs/adr/0067)
  tabs: { backlog: 'Backlog', sprint: 'Sprint', pipeline: 'Pipeline', estimate: 'Estimate' },
  newOne: 'New',
  progress: (done, all, unit) => [say(done), 'of', say(all), `${all === 1 ? unit : `${unit}s`} done`],
  unitOf: (n) => (n === 1 ? 'point' : 'points'),
  parts: { done: 'Done', now: 'This sprint', ready: 'Ready, with points', unsized: 'Not estimated, a guess' },
  partsAlone: { now: 'In work', ready: 'Ready' }, // where no sprint runs, and where nobody says points
  search: (n) => `Search ${many(n, 'ticket')}`,
  order: 'Order', shows: 'Show', kind: 'Kind',
  orders: { order: 'In their order', epic: 'By epic', kind: 'By kind' },
  show: { open: 'Open', mine: 'Waits for you', others: 'Waits for others', unsized: 'Without points', done: 'Done', all: 'Everything' },
  everyKind: 'Every kind', everyEpic: 'Every epic', label: 'Label', everyLabel: 'Every label', assigned: 'Assigned to', anybody: 'Anybody',
  /** The head of a part of the backlog. `until` is when the sprint ends that runs, and the next one begins then. */
  when_: (id, until) => ({ now: until ? `This sprint, until ${state.hour(new Date(until))}` : 'In work', next: until ? `Next sprint, from ${state.hour(new Date(until))}` : 'Next', later: 'After that', unsized: 'Without points', done: 'Done', parked: COLUMNS.parked })[id],
  /** The same behind a ticket that stands under another head. */
  comes: { now: 'This sprint', next: 'Next sprint' }, comesAlone: { now: 'In work', next: 'Next' },
  many: (t, p) => (p ? `${many(t, 'ticket')}, ${points(p)}` : many(t, 'ticket')),
  tickets: (n) => many(n, 'ticket'),
  found: (n) => `${say(n)} found`,
  moreOf: (n, all) => `${say(n)} more of ${say(all)}`,
  openOf: (open, all) => `${say(open)} open of ${say(all)}`,
  doneOf: (done, all, unit) => `${say(done)} of ${many(all, unit)}`,
  openNow: (n) => `${say(n)} open`,
  noneFits: 'No ticket fits',
  noneFitsWhy: 'Something else is chosen in the filter at the top.',
  fitsElsewhere: (n) => `${many(n, 'ticket fits', 'tickets fit')} among all of them, also those that are done.`,
  lookAll: 'Look among all',
  noneOpen: 'Nothing is open',
  noneOpenWhy: 'Each ticket is done or set aside.',
  noneOpenEpic: 'Nothing of it is open.',

  // Epics
  epicOf: 'Epic', noEpic: 'Without an epic',
  epicKicker: 'Epic', newEpic: 'New epic', changeEpic: 'Change it',
  epicName: 'Name', epicText: 'What it is about', epicWhy: 'It is a milestone at the Git server, and its tickets show it there, too.',
  epicMade: (name) => `The epic “${name}” is there. Put tickets into it.`,
  epicChanged: (name) => `The epic “${name}” is changed.`,
  epicClosed: (name) => `The epic “${name}” is closed. Its tickets stay as they are.`,
  epicOpened: (name) => `The epic “${name}” is open again.`,
  closeEpic: 'Close it', reopenEpic: 'Open it again',
  epicNot: 'The epic could not be kept',
  isClosed: 'closed',
  save: 'Keep it', make: 'Make it',
  into: (name) => `Into “${name}”`, out: 'Out of its epic',
  inEpic: (title, number, name) => (name ? `${named(title, number)} is in the epic “${name}” now.` : `${named(title, number)} is in no epic now.`),
  dropInto: 'Put it here',

  // A new ticket
  newTicket: 'New ticket',
  title: 'Title', titleWhy: 'What is there when it is done.',
  text: 'More about it', textWhy: 'When is it proven? The lead asks for it where it is missing.',
  notMade: 'The ticket could not be made',
  halfMade: (number, why) => `Ticket ${number} is there, but not all of it: ${why}`,

  // The way of what is on its way
  onWay: 'On their way',
  noneOnWay: 'Nothing is on its way',
  noneOnWayWhy: 'What somebody has begun stands here, with each step to its release.',
  checksFailed: 'The checks could not be shown',
  whereRuns: 'Where each part runs',
  stepShort: { work: 'Built', checked: 'Checks', safe: 'Security', read: 'Second reader', merged: 'Merged', tried: 'Test place', proven: 'Proven', rolled_out: 'Released' },
  stepIs: { passed: 'done', now: 'now', runs: 'runs', waits: 'waits for its turn', failed: 'failed', asks: 'waits for you', unseen: 'nobody could look', skipped: 'went on without it', spared: 'not needed for this kind', '': 'not yet' },
  /** What stands there where a project does not have the step. */
  noStep: { checked: 'no checks yet', safe: 'no security yet', read: 'no reader yet', merged: 'no merge yet', tried: 'no test place yet', proven: 'no proof yet', rolled_out: 'no release yet' },
  /** What a step is, as long as nothing has happened there. */
  stepSays: {
    work: 'An agent builds it.', checked: 'The checks of the project run after each push.', safe: 'Programs look for passwords, for libraries with known weak spots and for unsafe code.',
    read: 'Somebody reads it who has not built it.', merged: 'It goes into the main branch.', tried: 'What its agent runs, runs in a box of its own.', proven: 'Somebody who has not built it sees it work.',
    rolled_out: 'A step with a key or a tag of the repository brings it to those who use it.',
  },
  /** The step “Second reader” at a ticket (docs/adr/0085). */
  second: {
    by: (who) => `${who || 'somebody'} reads it`, givenBack: 'given back',
    spared: 'This ticket does not need it: none of its labels asks for it.',
    later: 'Whether its change touches a path that does is seen once its checks are green.',
    soon: 'Somebody reads it who has not worked at it, once its checks are green.',
    waits: 'It waits for somebody who has not worked at it.',
    reads: (who) => `${who || 'Somebody'} reads it now.`,
    yours: 'None of the agents can read it, so it waits for you.',
    because: (why) => `Because ${why}.`,
    passed: (who, at) => `${who || 'Somebody'} has read it${at ? `, ${when(new Date(at))}` : ''}. Nothing stands against it.`,
    commit: (commit) => `It holds for ${commit.slice(0, 8)}. What comes after that is read again.`,
    returned: (who, at) => `${who || 'Somebody'} has given it back${at ? `, ${when(new Date(at))}` : ''}:`,
    again: 'Whoever built it repairs that, and then it is read again.',
    wanted: (who) => `${who} wants it read.`, unwanted: (who) => `${who} has said that nobody has to read it.`,
    need: 'Have it read', noNeed: 'Nobody has to read it', asRules: 'As the rules say',
    change: 'See the change', fine: 'Nothing stands against it', giveBack: 'Give it back', wrong: 'What is wrong?', wrongWhy: 'One on each line, five at most. Whoever repairs it reads this.',
  },
  foundIn: (n) => (n ? `${say(n)} found` : 'nothing found'),
  releaseIs: { asks: 'A step with a key waits for your yes.', waits: 'A step with a key waits for its turn.', runs: 'A step with a key brings it out now.', failed: 'The step with a key has not ended well. What it printed stands below.' },
  outBy: (o) => (o.how === 'tag' ? `In ${o.run}, a tag of the repository, since ${when(new Date(o.at))}.` : `By ${o.step ? `the step ${o.step}` : 'a step with a key'}${o.place ? `, into ${o.place}` : ''}, since ${when(new Date(o.at))}.`),
  outCommit: (commit) => `With the code of ${commit}.`,

  // Estimates
  say,
  waitsForPoints: 'Waits for its points', sizedByAgents: 'Sized by agents alone',
  turnOver: 'Turn the cards over', agree: (p) => `Agree on ${p}`, takeMine: (p) => `Take my ${p}`, onceMore: 'Once more',
  faceDown: 'A card, face down', yourCard: 'Your card', youMay: 'You, if you like',
  atIt: 'now',
  allSized: 'Every open ticket has its points',
  allSizedWhy: 'A new one gets them from the agents, and stands here until then.',

  // The sprint
  inSprint: { sprint: 'In this sprint', every: 'Every ticket' },
  itsTickets: 'Tickets',

  // Moving a card
  move: 'Move it',
  moveTo: (id) => `To “${COLUMNS[id]}”`,
  moves: (title) => `Move “${title}”`,
  open: 'Open it',
  beingMoved: 'Is being moved …',
  notMoved: (title) => `“${title}” could not be moved`,
  /** What came of it. `to` is where the person put it, `is` where it lies now. */
  moved: (title, number, to, is, told) => {
    const it = named(title, number);
    if (is === 'proven') return `${it} is proven, by your word.`;
    if (is === 'wishes' && to !== 'wishes') return `${it} lies under “Wishes” until it says when it is proven and how big it is.`;
    if (is === 'ready' && to !== 'ready') return `${it} lies under “Ready”: it says when it is proven and how big it is.`;
    if (told) return `${it} is in work again. ${told} has what you wrote.`;
    return `${it} lies under “${COLUMNS[is]}” now.`;
  },

  // The sheet
  kicker: (n, project, t, size, guessed, own) => `Ticket ${n} of ${project}, ${type(t).toLowerCase()}, ${guessed ? 'no size yet' : points(size)}${own ? '. Agenity itself has put it there, and it counts apart' : ''}`,
  ticket: (n, project) => (project ? `Ticket ${n} of ${project}` : `Ticket ${n}`),
  theTicket: 'the ticket',
  sheetFailed: 'The ticket could not be shown',
  sheetOld: (at) => `Agenity does not answer now. This is the ticket from ${when(at)}.`,
  asItIsNow: 'The page shows an earlier moment. This is the ticket as it is now.',
  wordsMissing: (why) => `Its text and what was said about it are missing: ${why}`,
  provenWhen: 'Proven when:',
  notNamed: 'Nobody has said yet when it is proven.',
  rule: (t, says) => `What proves ${t === 'spike' ? '' : 'a '}${type(t).toLowerCase()}: ${says}`,
  about_: 'What it is about',
  noText: 'It has no text.',

  asked: 'Waits for you',
  askedBy: (name) => (name ? `${name} asks you to look whether it works.` : 'You are asked to look whether it works.'),
  asksOther: (name, by) => `${name} is asked to look whether it works${by ? `, by ${by}` : ''}.`,
  works: 'It works',
  worksNot: 'It does not work',
  whatNot: 'What did you see?',
  whatNotWhy: 'Whoever repairs it reads this.',
  sendNot: 'Send it back',
  openIt: 'Open the ticket',
  cancel: 'Cancel',

  way: 'Way',
  /** Where it is, in one or two sentences. `last` is the last proof that passed, `who` has it now, `reads` says that this
   *  project has second readers. */
  stands: (card, last, who, reads) => {
    const back = card.back === 1 ? ' It came back once.' : card.back > 1 ? ` It came back ${say(card.back)} times.` : '';
    switch (card.column) {
      case 'wishes': return `It is a wish: it is ready when it says ${list([...(card.named ? [] : ['when it is proven']), ...(card.guessed ? ['how big it is'] : [])]) || 'more'}.${back}`;
      case 'ready': return `It is ready, and nobody has begun.${back}`;
      case 'work': return `${card.handed ? `${who || 'Whoever built it'} has handed it in${reads ? ', and somebody else reads it' : ''}.` : `${who || 'Somebody'} works on it.`}${back}`;
      case 'built': return `It is in. Nobody who did not build it has seen it work yet, so its points do not count.${back}`;
      case 'parked': return `It is set aside. It counts again when somebody takes it up.${back}`;
      default: return `${last ? `Proven on ${last}` : 'Proven'}${back ? `.${back} It was repaired.` : '.'}`;
    }
  },
  provenBy: (at, by) => `${when(at)}, by ${by}`,
  provenClosed: (at) => `${when(at)}, because it was closed: that was before Agenity asked for a proof`,
  you,
  somebody: 'somebody who did not build it',
  steps: 'Each step with its time',
  mark: (m) => {
    const failed = m.how ? `: ${m.how}` : '';
    return ({
      wishes: 'It came on the board', ready: 'It was ready', work: 'The work began', review: 'It was handed in', checked: 'Its checks were green', checks_failed: `A check failed${failed}`,
      safe: 'Programs found nothing that holds it up', unsafe: 'Security held it up', unseen: 'Nobody could look whether it is safe', tried: 'It ran in the test place', try_failed: 'It failed in the test place',
      read: 'Somebody else had read it', merged: 'It was merged', built: 'It waited for its proof', rolled_out: 'A release had it', taken_back: 'The release was taken back', proven: m.how === 'closed' ? 'It was closed, and counted as proven' : 'It was proven',
      returned: m.how === 'ticket.reopened' ? 'It was opened again' : m.how === 'review.returned' ? 'It came back from its review' : 'It did not work, and came back', parked: 'It was set aside',
    })[m.step] ?? m.step;
  },
  by: (b, model, several) => (b.person ? you(several) : b.agent ? (model ? `${b.agent}, ${model}` : b.agent) : ''),

  proofs: 'What was seen',
  passed: 'It worked',
  failed_: 'It did not work',
  noWords: 'No words were kept.',
  picture: (by) => `What ${by || 'somebody'} saw, as a picture`,
  bigger: 'Open the picture alone',
  noPicture: 'The picture is not here any more.',

  // How big it is, and who said so
  size: (card, poker, yours, several) => {
    if (yours) return `Size: ${points(card.points)}, by ${several ? 'the word of one of you' : 'your word'}`;
    if (poker && !card.guessed && poker.points === card.points) return `Poker: ${points(poker.points)}`;
    if (!card.guessed) return `Size: ${points(card.points)}`;
    return poker ? 'Poker: no size' : 'Size: not known yet';
  },
  yourSize: (card, poker, several) => {
    if (!poker) return `${several ? 'One of you has' : 'You have'} said it, so nobody else was asked.`;
    if (poker.points === card.points) return 'The agents have said the same.';
    return `The agents ${poker.points ? `have said ${points(poker.points)}` : 'could not say it'}. ${several ? 'What one of you says' : 'Your word'} counts.`;
  },
  sizedSince: (poker) => (poker.points ? `The cards said ${points(poker.points)}. Somebody has given it another size since then.` : 'By the cards it had no size. Somebody has given it one since then.'),
  looked: (q) => LOOKED[q] ?? q,
  aCard: 'Card',
  noReason: 'The reason stands only at the Git server.',
  /** Who has said it, and which card counts. `first` are the cards before the talk, `last` those that count. */
  voted: (poker, first, last) => {
    if (first.length) return `The first cards were far apart: ${list(first.map((c) => c.card))}. So a third agent came, and each has read the two reasons and said it once more. The middle card counts.`;
    const who = last.length === 1 ? 'One agent has said it.' : 'Two agents have said it, and neither has seen the card of the other.';
    if (!poker.points) return `${who} They vote again by themselves when its text has changed.`;
    return last.length > 1 ? `${who} ${last.every((c) => c.card === last[0].card) ? 'Both say the same.' : 'The higher one counts.'}` : who;
  },
  firstCards: 'The first cards and their reasons',
  lacks: 'What is missing before it can be sized:',
  like: (p) => `In the end it was like a ticket of ${points(p)} here, by the tokens that it took to build it.`,
  notVoted: 'Nobody has voted on it.',
  /** Why it has no size: `voices` agents could say it now. */
  noVote: (card, voices) => {
    if (!card.named) return 'It gets a size when it says when it is proven.';
    if (card.column === 'parked') return 'It gets a size when somebody takes it up.';
    if (card.type === 'incident' && card.column !== 'built') return 'It is repaired first, and gets its size when it works again.';
    if (!voices) return 'No subscription has room now to say how big it is. You can say it.';
    return voices === 1 ? 'One agent says it in a few minutes: there is room for one voice only.' : 'Two agents say it in a few minutes, and neither sees the card of the other.';
  },
  cards: [1, 2, 3, 5, 8],
  sizeYourself: 'Say it yourself',
  sizeAgain: 'Say it again',
  sizeAsk: 'How big do you say it is?',
  sizeOthers: 'You look at this project. How big a ticket is say those who work in it.',
  sizeWhy: 'In points. Your word counts, whatever others say. What is bigger than 8 is several tickets.',
  sized: (title, number, p) => `${named(title, number)} has ${points(p)} now, by your word.`,
  notSized: (title) => `“${title}” did not get your size`,

  work: 'Work',
  noHands: 'Nobody has begun.', noHandsThen: 'Agenity knows of no agent that worked at it.',
  hand: (h, model, now, role) => [role ? `${model} because of the role ${role}` : model, h.tokens ? `${tokens(h.tokens)} tokens` : h.person ? '' : 'nobody knows how many tokens', h.tries ? inBoxes(h.tries, h.box_seconds) : '', `${h.built ? 'begun' : 'looked at it'} ${when(new Date(h.since))}`, now ? 'at it now' : ''].filter(Boolean).join(', '),
  uses: (all) => all.map((u) => `${{ build: 'building', rework: 'repairing', review: 'reading', proof: 'looking whether it works', poker: 'saying how big it is', planning: 'planning' }[u.activity] ?? u.activity}: ${tokens(u.in + u.out)}`).join(', '),

  pulls: 'What it changes',
  pull: (p) => [p.merged ? `Merged into ${p.into}` : p.open ? `Offered for ${p.into}` : 'Closed, and not merged', p.files ? `${p.files} ${p.files === '1' ? 'file' : 'files'}` : ''].filter(Boolean).join(', '),
  lines: (added, removed) => `${say(added)} lines new, ${say(removed)} gone`,
  noPulls: (why) => `Its changes are missing: ${why}`,

  withKey: 'Steps with a key',
  talk: 'What was said about it',
  olderWords: (n, server) => `${many(n, 'older one stands', 'older ones stand')} only at ${server}.`,
  inRoom: (n) => `${many(n, 'message', 'messages')} in the team room ${n === 1 ? 'names' : 'name'} it`,
  labels: 'Labels',
  atServer: (server) => `Open it at ${server}`,
};
