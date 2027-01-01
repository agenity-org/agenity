// How a column of a table of rules is called: the person, a role, or in a project an agent.
import { calledOf } from '../../lib/chats.svelte.js';
import { several } from '../../lib/people.svelte.js';
import { w } from '../../words/index.js';

export const PERSON = 'person';
export const calledIn = (column) => (column.id === PERSON ? (several() ? w.rules.people : w.rules.you) : column.agent ? calledOf(column.name) : w.rules.short[column.id] ?? column.name);
