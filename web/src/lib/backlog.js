// What the backlog shows of a board, and under which heads (docs/adr/0067). When a ticket comes, and how many tickets and points there are, the daemon
// says (internal/ledger/backlog.go). Here is only chosen what of it stands on the page.
import { waitsForMe } from './board.svelte.js';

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

/** Where a ticket on its way is: { step: '' | passed | failed | runs | asks | now }, for the steps between the begin and the proof. */
export function standsAt(card, steps, checked = false) {
  const its = steps.filter((s) => !['wishes', 'ready'].includes(s)), passed = new Set(card.passed ?? []);
  const now = card.column === 'built' ? 'proven' : card.handed ? its.find((s) => ['read', 'merged', 'proven'].includes(s) && !passed.has(s)) : 'work';
  return its.map((step) => ({
    step,
    is: step === 'checked' && checked ? 'runs' : step === 'checked' && passed.has('checks_failed') ? 'failed' : passed.has(step) || (step === 'work' && now !== 'work') ? 'passed' : step !== now ? '' : step === 'proven' && waitsForMe(card) ? 'asks' : 'now',
  }));
}
