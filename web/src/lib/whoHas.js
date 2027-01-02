// Who works on a ticket or whom it waits for, in one sentence: the same on the board, in the backlog and in the phone app. How an agent
// and a project are called, whoever shows it says: calledOf(name) and projectName(name).
import { waitsForMe } from './backlog.js';
import once from '../words/once.js';
import { long } from '../words/state.js';
import w from '../words/board.js';

/** "" where there is no such thing to say. */
export function whoHas(card, calledOf, projectName) {
  if (card.moves) return w.beingMoved;
  if (card.held?.reds) return w.held(card.held.reds, card.held.by && calledOf(card.held.by));
  if (card.held?.place) return `${once.waits(card.held.place)}, #${card.held.anew}`;
  if (card.held?.test) return w.testFirst(calledOf(card.held.test));
  if (card.elsewhere?.length) return w.waitsElsewhere([...new Set(card.elsewhere.map((e) => projectName(e.project)))], long(Math.max(0, Date.now() - Date.parse(card.elsewhere[0].since))));
  if (card.waits_for) return w.waitsFor(calledOf(card.waits_for));
  if (card.column === 'built' && card.asked && !waitsForMe(card)) return w.looksAt(calledOf(card.asked));
  if (card.column !== 'work') return '';
  return card.agent ? w.worksAt(calledOf(card.agent)) : card.handed ? w.handedIn : '';
}

const PLAIN = ['wishes', 'ready'];
/** Where a ticket of the backlog is: whom it waits for, who has it, its column, or for one that nobody has begun when it comes (where the head above it does not say that). */
export function whereIs(card, calledOf, projectName, comes = '') {
  if (waitsForMe(card) && !card.moves) return w.waitsForYou;
  return whoHas(card, calledOf, projectName) || (PLAIN.includes(card.column) ? comes : w.column(card.column));
}
