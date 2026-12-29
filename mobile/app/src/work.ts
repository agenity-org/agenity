// The state of a project, worked out as on the page (web/src/lib/progress.js).
import { progress } from '../../../web/src/lib/progress.js';
import type { Progress, Ticket } from './store';

export type Worked = { unit: 'points' | 'tickets'; all: number; done: number; open: number; left: { at: number; left: number; change: number }[]; pace: number; each: string; ends: number; without: number };
export const worked = (p?: Progress): Worked | null => (p && !p.error ? (progress(p.tickets ?? []) as Worked) : null);

/** The columns of the Board, in the order in which a person asks for them. */
export const COLUMNS: [string, string][] = [['in-progress', 'In progress'], ['uat', 'In review'], ['backlog', 'Backlog'], ['completed', 'Done'], ['parked', 'Parked']];
export const isIn = (t: Ticket, column: string) => (t.closed_at ? column === 'completed' && !t.dropped : t.column === column);
export const size = (n?: number) => (n ? `${n} ${n === 1 ? 'point' : 'points'}` : '');
