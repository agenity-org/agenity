// What the board and the sheet of a ticket say. A sentence with a number or a name in it is a function (see
// the folder's index).
import state from './state.js';

const { number: say, when } = state;
const many = (n, one, more = `${one}s`) => `${say(n)} ${n === 1 ? one : more}`;
const list = (all) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);
const points = (n) => many(n, 'point');
/** So many tokens as a person reads them: "930 thousand". */
const tokens = (n) => (n < 1000 ? say(n) : n < 999_500 ? `${say(Math.round(n / 1000))} thousand` : `${say(Math.round(n / 100_000) / 10)} million`);

/** The log says of a person only that it was one, so with several people nobody reads "you" there. */
const you = (several) => (several ? 'one of you' : 'you');

const TYPES = {
  story: 'Story', bug: 'Bug', task: 'Task', chore: 'Chore', spike: 'Question', test: 'Test', document: 'Document', review: 'Review',
  pipeline: 'Pipeline', deployment: 'Deployment', incident: 'Incident', debt: 'Debt',
};
const type = (t) => TYPES[t || 'story'] ?? t;
const COLUMNS = { wishes: 'Wishes', ready: 'Ready', work: 'In work', built: 'Waits for proof', proven: 'Proven', parked: 'Set aside' };
const STEPS = { wishes: 'Wish', ready: 'Ready', work: 'In work', checked: 'Checks', read: 'Second reader', merged: 'Merged', rolled_out: 'Rolled out', proven: 'Proven' };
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
  noServer: (server, at) => `${server || 'The Git server'} does not answer now.${at ? ` The tickets are as they were on ${when(at)}.` : ''}`,
  noTickets: 'No tickets yet',
  noTicketsWhy: 'The Tech Lead makes them when the work begins, and each stands here from then on.',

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
  rule: (t, says) => `What proves a ${type(t).toLowerCase()}: ${says}`,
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
  step: (s) => STEPS[s],
  /** Where it is, over all of its steps. */
  isAt: (s) => ({ proven: 'Waits for proof' })[s] ?? STEPS[s],
  then: (s) => `then ${STEPS[s]}`,
  wayHeard: (seen, now, next) => [seen.length ? `Done: ${seen.join(', ')}.` : '', now ? `Now: ${now}.` : '', next ? `Next: ${next}.` : ''].filter(Boolean).join(' '),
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
      read: 'Somebody else had read it', merged: 'It was merged', built: 'It waited for its proof', rolled_out: 'It was rolled out', proven: m.how === 'closed' ? 'It was closed, and counted as proven' : 'It was proven',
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

  work: 'Work',
  noHands: 'Nobody has begun.',
  hand: (h, model, now) => [model, h.tokens ? `${tokens(h.tokens)} tokens` : h.person ? '' : 'nobody knows how many tokens', `${h.built ? 'begun' : 'looked at it'} ${when(new Date(h.since))}`, now ? 'at it now' : ''].filter(Boolean).join(', '),
  uses: (all) => all.map((u) => `${{ build: 'building', rework: 'repairing', review: 'reading', proof: 'looking whether it works', poker: 'saying how big it is', planning: 'planning' }[u.activity] ?? u.activity}: ${tokens(u.in + u.out)}`).join(', '),

  pulls: 'What it changes',
  pull: (p) => [p.merged ? `Merged into ${p.into}` : p.open ? `Offered for ${p.into}` : 'Closed, and not merged', p.files ? `${p.files} ${p.files === '1' ? 'file' : 'files'}` : ''].filter(Boolean).join(', '),
  lines: (added, removed) => `${say(added)} lines new, ${say(removed)} gone`,
  noPulls: (why) => `Its changes are missing: ${why}`,

  talk: 'What was said about it',
  olderWords: (n, server) => `${many(n, 'older one stands', 'older ones stand')} only at ${server}.`,
  inRoom: (n) => `${many(n, 'message', 'messages')} in the team room ${n === 1 ? 'names' : 'name'} it`,
  labels: 'Labels',
  atServer: (server) => `Open it at ${server}`,
};
