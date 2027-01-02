// The eight steps of a ticket in its sheet, each with what happened there and one fact about it (docs/adr/0082): for the page and for the phone app.
import { standsAt } from './backlog.js';
import w from '../words/board.js';

const MARKS = { work: ['work', 'review', 'returned'], checked: ['checked', 'checks_failed'], safe: ['safe', 'unsafe', 'unseen'], read: ['read'], merged: ['merged'], tried: ['tried', 'try_failed'], proven: ['built', 'proven'], rolled_out: ['rolled_out', 'taken_back'] };
const ENDS = { work: 'review' }; // what says that a step is done, where that is not its own name
const at = (iso) => iso && w.when(new Date(iso));

/** [{ step, is, marks }] of a sheet (board.Sheet of the daemon). */
export const stepsOf = (sheet) => standsAt(sheet.card, sheet.steps).map((s) => ({ ...s, marks: sheet.way.filter((m) => MARKS[s.step].includes(m.step)) }));

/** How much the programs for security have found, undefined where one of them could not look. */
const foundBy = (looked) => (looked.every((m) => m.state === 'measured') ? looked.reduce((n, m) => n + m.value, 0) : undefined);

/** What stands beside a step. How an agent is called, whoever shows it says: calledOf(name). */
export function factOf({ step, is, marks }, sheet, calledOf) {
  const reading = sheet.second_reader?.now, looked = sheet.looked ?? [], found = foundBy(looked);
  if (is === 'lacks') return w.noStep[step];
  if (step === 'read' && reading && is === 'runs') return w.second.by(calledOf(reading.by));
  if (step === 'read' && is === 'failed') return w.second.givenBack;
  if (step === 'safe' && ['passed', 'failed'].includes(is) && looked.length && found !== undefined) return w.foundIn(found);
  return (is === 'passed' && at(marks.findLast((m) => m.step === (ENDS[step] ?? step))?.at)) || w.stepIs[is];
}
