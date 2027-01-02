// What the backlog shows of a board, and under which heads (docs/adr/0067). When a ticket comes, and how many tickets and points there are, the daemon
// says (internal/ledger/backlog.go). Here is only chosen what of it stands on the page.
import { PLACES } from './address.js';

/** Whether whoever reads it is to look at it. With several people it can wait for one of the others, see internal/runtimehttp/board.go. */
export const waitsForMe = (card) => card?.asked === 'person' && !card.waits_for;
/** The cards of agents that count: after a talk those that they chose then. */
export const finalCards = (poker) => { const all = poker?.cards ?? [], round = Math.max(1, ...all.map((c) => c.round)); return all.filter((c) => round === 1 || c.round > 1); };

/** When a ticket comes: the parts of the backlog, in their order. */
export const OPEN = ['now', 'next', 'later', 'unsized'], WHEN = [...OPEN, 'done', 'parked'];

/** One part of a whole: { tickets, points }. */
export const partOf = (whole, id) => whole.parts.find((p) => p.id === id) ?? { id, tickets: 0, points: 0 };
export const openOf = (whole) => whole.tickets - partOf(whole, 'done').tickets;

/** How far a whole is, for its bar: { unit, done, all, parts: [[id, n]] }. Where nobody has sized anything yet it is tickets, as in the charts. */
export function wayOf(whole) {
  const of = partOf(whole, 'unsized').tickets === whole.tickets ? 'tickets' : 'points', n = (id) => partOf(whole, id)[of];
  return { unit: of === 'tickets' ? 'ticket' : 'point', done: n('done'), all: whole[of], parts: [['done', n('done')], ['now', n('now')], ['ready', n('next') + n('later')], ['unsized', n('unsized')]] };
}

const SHOWS = {
  open: (c) => OPEN.includes(c.when),
  mine: waitsForMe,
  others: (c) => OPEN.includes(c.when) && !waitsForMe(c) && !!(c.waits_for || c.asked || c.elsewhere?.length),
  unsized: (c) => c.when === 'unsized',
  done: (c) => c.when === 'done',
  all: () => true,
};
export const SHOWN = Object.keys(SHOWS);

const LAST = Number.MAX_SAFE_INTEGER;
const turn = (a, b) => (a.rank || LAST) - (b.rank || LAST) || WHEN.indexOf(a.when) - WHEN.indexOf(b.when) || b.updated.localeCompare(a.updated);

/** The tickets that fit all of it, in their order. Each word of q stands in the title, in the number or in the name of the epic. */
export function chosen(cards, { q = '', show = 'open', kind = '', epic = '', label = '', who = '' }, epicOf = () => '') {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean), fits = SHOWS[show] ?? SHOWS.open;
  return cards.filter((c) => {
    if (!fits(c) || (kind && c.kind !== kind) || (epic && (c.epic ?? 0) !== Number(epic))) return false;
    if ((label && !c.labels?.some((l) => l.name === label)) || (who && !c.assignees?.includes(who))) return false;
    if (!words.length) return true;
    const says = `${c.title} #${c.number} ${epicOf(c.epic)}`.toLowerCase();
    return words.every((word) => says.includes(word));
  }).sort(turn);
}

/** The same tickets under the heads of `by`: a Map from the head to its tickets. */
export function under(cards, by) {
  const heads = new Map();
  for (const c of cards) {
    const head = by === 'epic' ? c.epic ?? 0 : by === 'kind' ? c.kind : c.when;
    if (heads.has(head)) heads.get(head).push(c); else heads.set(head, [c]);
  }
  return heads;
}

/** The steps of a ticket from its begin to its release, in their order (docs/adr/0082). Which of them a project has says the daemon. */
export const WAY = PLACES.ticket.parts;
const IN_A_ROUND = ['checked', 'safe'], RED = { checked: 'checks_failed', safe: 'unsafe', tried: 'try_failed' }, LATE = ['merged', 'proven', 'rolled_out'];

/**
 * How each step of a ticket is: [{ step, is }], with `is` passed, failed, runs, waits (for its turn), asks (the person), now, unseen (nobody could look), skipped (it
 * went on without it), spared (this one does not need it), lacks (the project has no such step) or '' for not yet. `card.passed` is what the log says, and `card.now` what goes on at this moment.
 */
export function standsAt(card, steps) {
  const { column, handed, now: goes = {} } = card, log = new Set(card.passed ?? []);
  // While a round of checks goes, what the last one said holds no more.
  const old = (step) => IN_A_ROUND.includes(step) && (['waits', 'runs'].includes(goes.checked) || goes.safe === 'runs');
  const behind = (step) => (log.has(step) && !old(step)) || (step === 'work' && (column === 'work' ? !!handed : ['built', 'proven'].includes(column))) || (step === 'proven' && column === 'proven');
  const at = column === 'built' ? 'proven' : column !== 'work' ? '' : handed ? ['read', 'merged', 'proven'].find((s) => steps.includes(s) && !log.has(s) && !['spared', 'passed'].includes(goes[s])) : 'work';
  const last = WAY.findLastIndex((s) => LATE.includes(s) && behind(s));
  const how = (step, i) => {
    if (!steps.includes(step)) return 'lacks';
    if (goes[step]) return goes[step];
    if (log.has(RED[step]) && !old(step)) return 'failed';
    if (behind(step)) return 'passed';
    if (step === 'safe' && log.has('unseen') && !old(step)) return 'unseen';
    if (step === at) return step === 'proven' && waitsForMe(card) ? 'asks' : 'now';
    return i < last ? 'skipped' : '';
  };
  return WAY.map((step, i) => ({ step, is: how(step, i) }));
}
