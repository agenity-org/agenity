// Work that was done in one go, and work that was done again (docs/adr/0081): on Home under Speed and cost, and at a ticket.
import { tokens } from './state.js';
const number = new Intl.NumberFormat('en');
const say = (n) => number.format(n);
const many = (n, one) => `${say(n)} ${n === 1 ? one : `${one}s`}`;
const SHORT = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
const TIMES = ['', 'First', 'Second', 'Third', 'Fourth', 'Fifth', 'Sixth', 'Seventh', 'Eighth', 'Ninth', 'Tenth'];

export default {
  title: 'In one go',
  state: (parts) => `${100 - parts.again} of 100 tokens`,
  of: (tickets) => `of ${many(tickets, 'ticket')}`,

  // The picture
  label: (days) => `What the tokens of the last ${days ? 'days' : 'sprints'} went into, of 100`,
  stretch: (days) => (days ? 'Day' : 'Sprint'),
  now: (days) => (days ? 'Today' : 'This sprint'),
  ago: (n, days) => (days ? (n === 1 ? 'Yesterday' : `${say(n)} days ago`) : n === 1 ? 'The last sprint' : `${say(n)} sprints ago`),
  parts: [['again', 'done again'], ['checks', 'checks'], ['first', 'for the first time']],
  finished: 'Finished tickets',
  nothing: 'nothing',
  idle: (days) => `No agent has used any tokens ${days ? 'today' : 'in this sprint'} yet.`,
  none: 'It is known from the first tokens on that an agent has used for a ticket.',
  points: 'Repairs of our own work bring no points. They stand here.',
  few: (few) => `The number gets a colour when ${many(few, 'ticket')} are finished.`,
  unread: 'How often an agent reads the same file again is not measured here.',
  read: (n, of) => `Agents read ${say(n)} of ${many(of, 'file')} again that they had read before.`,
  /** All projects beside each other */
  each: 'Of 100 tokens of the last days so many went into work that nobody had to do again.',

  // Who looks at the work
  looks: 'Who checks, and what it finds',
  who: { tests: 'Tests', browser: 'Browser', security: 'Security', reader: 'Second reader', proof: 'Proof' },
  looked: (who, n) => many(n, { tests: 'run', reader: 'read' }[who] ?? 'look'),
  found: (n) => `${say(n)} found`,
  one: (n) => `${tokens(n)} tokens each`,
  looksSays: (days) => `In the last ${many(days, 'day')}. However much one look finds, it counts once.`,
  looksNone: (days) => `Nothing was checked in the last ${many(days, 'day')}.`,

  // The list
  list: 'Done again, the dearest first',
  listNone: 'Nothing was done again.',
  more: (n) => `Show ${say(n)} more`,
  moreNot: (n) => `And ${say(n)} more that cost less.`,
  /** What stands at a ticket of the list: how often it was begun, and what the repeats cost. */
  says: (one) => [
    one.tokens ? `${TIMES[one.times] ? `${TIMES[one.times]} time` : `${say(one.times)} times`}, ${tokens(one.tokens)} tokens again` : '',
    one.price ? `${one.repairs?.length === 1 ? 'Its repair' : 'Its repairs'} ${(one.repairs ?? []).map((n) => `#${n}`).join(', ')} took ${tokens(one.price)} tokens` : '',
  ].filter(Boolean).join('. '),

  // Where nothing new begins, until the ticket has built it anew
  shut: 'Nothing new begins here',
  shutSays: (s) => `${s.share} of 100 tokens there went into work that was done again, at ${s.by.map((n) => `#${n}`).join(', ')}. #${s.anew} builds it anew.`,
  waits: (place) => `It waits until ${place} is built anew`,

  // From which day on it counts like this
  since: (at) => `Since ${SHORT.format(at)} repairs of our own work bring no points. What was before stays as it was.`,
  brought: (n, unit) => `${many(n, unit)} more went into repairs of our own work`,

  // At a ticket
  time: (n) => (TIMES[n] ? `${TIMES[n]} time.` : `${say(n)} times.`),
  again: (n) => `What was done again took ${tokens(n)} tokens.`,
  mends: 'It repairs our own work, so it brings no points:',
  used: (n) => `It has used ${tokens(n)} tokens.`,
  price: (n, many) => `${many === 1 ? 'Its repair has' : 'Its repairs have'} used ${tokens(n)} tokens:`,
};
