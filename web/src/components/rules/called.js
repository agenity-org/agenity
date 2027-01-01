// How a column of a table of rules is called: the person, a role, or in a project an agent.
import { calledOf } from '../../lib/chats.svelte.js';
import { several } from '../../lib/people.svelte.js';
import { w } from '../../words/index.js';

export const PERSON = 'person';
/** A value of a limit in words: "4 hours", or the name of one of its choices. */
export function limitSays(limit, value, unit = true) {
  const choice = limit.choices?.find((c) => c.value === value);
  if (choice || !unit || !limit.unit) return choice?.name ?? String(value);
  if (limit.unit === '$') return `$${value}`;
  return `${value} ${value === 1 && !limit.unit.includes(' ') ? limit.unit.replace(/s$/, '') : limit.unit}`;
}
/** What a role thinks with, in words. "size": whoever starts the agent chooses, for a ticket by its size. */
export const modelSays = (all, is, lead = false) => {
  const r = w.rules.role, one = all.models?.find((m) => m.is === is);
  return !one ? (lead ? r.byBest : r.bySize) : one.gone ? r.notHere(one.name) : w.rules.skill.modelOn(one.name, one.runs);
};
export const calledIn = (column) => (column.id === PERSON ? (several() ? w.rules.people : w.rules.you) : column.agent ? calledOf(column.name) : w.rules.short[column.id] ?? column.name);
