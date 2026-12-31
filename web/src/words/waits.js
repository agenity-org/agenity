// What projects ask each other, and what stands still because of it (docs/adr/0054).
import { long } from './state.js';

const say = (n) => new Intl.NumberFormat('en').format(n);
const many = (n, one, more) => `${say(n)} ${n === 1 ? one : more}`;
const list = (all) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);
const still = (n) => many(n, 'ticket stands still', 'tickets stand still');

export default {
  title: 'Who waits for whom',
  the: 'who waits for whom',
  failed: 'Who waits for whom cannot be shown now',

  // On Home, one line that leads there.
  home(is) {
    if (is.circle) return 'Projects wait for each other in a circle';
    if (is.tickets) return still(is.tickets);
    return is.open ? `${many(is.open, 'ask is', 'asks are')} open between projects` : `${many(is.of_us, 'ask of another project', 'asks of other projects')}`;
  },

  longest: (since, name) => `The longest has waited ${since} for ${name}`,

  // The head.
  says: (is, since, name) => (!is?.open ? '' : is.tickets ? `${still(is.tickets)} because of another project. The longest has waited ${since} for ${name}.` : 'No ticket stands still because of another project.'),
  none: 'Nobody waits',
  noneWhy: 'When a project needs an answer or a piece of work of another one, its lead asks for it. You see here what, since when, and what stands still until it comes.',
  noneOf: (name) => `Nobody waits for ${name}, and ${name} waits for nobody`,

  // A circle.
  circle: 'They wait for each other',
  /** names: each waits for the next one, and the last for the first. */
  circleSays: (names) => `${list(names.map((n, i) => `${n} waits for ${names[(i + 1) % names.length]}`))}. Nobody can go on until one of them goes first. Their leads know it.`,
  circleAsks: 'What they wait for',

  // For whom.
  forWhom: 'For whom they wait',
  onlyFor: (name) => `Only what waits for ${name}`,
  waitFor: (n, tickets, since) => `${many(n, 'ask', 'asks')}${tickets ? `, ${still(tickets)}` : ''}. The longest: ${since}`,
  all: 'Show all',
  allProjects: (n) => `All ${say(n)} projects`,

  // The asks, the longest first.
  open: 'What is open',
  openFor: (name) => `What waits for ${name}`,
  ours: (name) => `${name} waits for`,
  theirs: (name) => `Waits for ${name}`,
  waits: (from, to) => `${from} waits for ${to}`,
  since: (long) => (long === 'less than a minute' ? 'just now' : `since ${long}`),
  still: (title, number) => `${title ? `“${title}”` : `Ticket ${number}`} stands still`,
  goesOn: 'No ticket stands still because of it',
  work: (title, number, name) => `${name} does it in ${title ? `“${title}”` : `ticket ${number}`}`,
  why: 'What for:',
  meanwhile: 'What goes on until then:',
  same: (name) => `Others asked ${name} the same, and all get one answer`,
  more: 'More about it',
  more40: (n) => `Show ${many(n, 'more', 'more')}`,

  /** How it stands. */
  stands(a, to, time) {
    if (a.state === 'taken') return a.till ? (a.late || new Date(a.till) < new Date() ? `${to} works on it. It wanted to have done it by ${time(a.till)}` : `${to} works on it, and wants to have done it by ${time(a.till)}`) : `${to} works on it`;
    if (!a.lead) return `Nobody leads ${to} now, so nobody has heard it`;
    if (a.cannot) return `No answer yet: ${a.cannot}`;
    const n = a.told?.length ?? 0;
    return n === 0 ? `${to} hears it as soon as its lead is done with its step` : n === 1 ? `${to} has heard it and not answered yet` : `${to} has heard it ${n === 2 ? 'twice' : `${say(n)} times`} and not answered`;
  },
  need: (when) => `It matters until ${when}`,
  needOver: (when) => `It mattered until ${when}`,

  // What is over.
  over: 'What is settled',
  how(a, to) {
    return { answered: `${to} answered`, delivered: `${to} has done it`, declined: `${to} said no`, 'taken back': 'Taken back', gone: 'The project is gone' }[a.state] ?? a.state;
  },

  // What each one does for the others.
  offers: 'What each project does for the others',
  offersWhy: 'The leads say it themselves, and find each other by it.',

  // On the board.
  ticketWaits: (names, long) => `Waits for ${list(names)}${long && long !== 'less than a minute' ? `, ${long}` : ''}`,
  waited: (long) => `It waited ${long} for other projects. That is not counted as work.`,
};
