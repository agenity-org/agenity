// The state of a project, worked out as on the page (web/src/lib/progress.js).
import { progress } from '../../../web/src/lib/progress.js';
import type { Progress, Ticket } from './store';
import { w } from './words';

export type Worked = { unit: 'points' | 'tickets'; all: number; done: number; open: number; left: { at: number; left: number; change: number }[]; pace: number; each: string; ends: number; without: number };
export const worked = (p?: Progress): Worked | null => (p && !p.error ? (progress(p.tickets ?? []) as Worked) : null);

/** The columns of the Board, in the order in which a person asks for them. */
export const COLUMNS: [string, string][] = [['in-progress', 'In progress'], ['uat', 'In review'], ['backlog', 'Backlog'], ['completed', 'Done'], ['parked', 'Parked']];
export const isIn = (t: Ticket, column: string) => (t.closed_at ? column === 'completed' && !t.dropped : t.column === column);
export const size = (n?: number) => (n ? `${n} ${n === 1 ? 'point' : 'points'}` : '');
/** How fast it goes, and when it is done at that pace. */
export function paceOf(p: Worked) {
  if (!p.open) return w.project.all;
  if (!p.pace) return w.project.early;
  const pace = w.project.pace(String(p.pace < 10 ? Math.round(p.pace * 10) / 10 : Math.round(p.pace)), p.unit, /^\d/.test(p.each) ? p.each : w.project.one(p.each));
  return p.ends ? `${pace} ${w.project.ends(new Date(p.ends).toLocaleDateString([], { day: 'numeric', month: 'long' }))}` : pace;
}
