// The tabs of Team and the ways to see who works, for the page and for the terminals side by side, which are one of those ways.
import { to } from '../../lib/here.svelte.js';
import { w } from '../../words/index.js';
import { automations, tabOf } from './team.svelte.js';
const t = w.team;

const SIGNS = { steps: 'view', terminals: 'terminal', list: 'menu' };
export const hows = Object.entries(t.hows).map(([id, label]) => ({ id, label, sign: SIGNS[id] }));
/** How many are at work, and how many agents there are, as whoRuns has them: undefined while nobody knows. */
export function tabsOf({ count, all }) {
  const some = (tab) => automations.all?.filter((a) => tabOf(a) === tab).length || undefined; // no number where there is none
  const counts = { now: count, agents: count === undefined ? undefined : all.length || undefined, scheduled: some('scheduled'), events: some('events'), kagent: some('kagent') };
  return Object.entries(t.tabs).map(([id, label]) => ({ id, label, href: to('team', id), count: counts[id] }));
}
