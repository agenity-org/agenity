// What is given to whom, read from what the daemon says about it (GET /api/v1/access): `all` is that answer.
import { people } from '../../lib/people.svelte.js';
import { projectName } from '../../lib/project.svelte.js';
import { w } from '../../words/index.js';

const t = w.users, DAY = 86_400_000;
export const roleOf = (all, id) => all.roles.find((role) => role.id === id);
/** kind: 'person', 'mail' of somebody who has not signed in yet, or 'group'. By their projects: a line that somebody changes stays where it stands. */
export const givenTo = (all, kind, who) => all.grants.filter((one) => one.kind === kind && one.who === who).sort((a, b) => (a.project ?? '').localeCompare(b.project ?? ''));
export const groupsOf = (all, person) => all.groups.filter((group) => group.members?.some((member) => member.person === person) || (group.mine && people().me?.id === person));
/** Also what comes by a group, and that group with it. What somebody has given to a group does not count for themselves. */
export const hasAll = (all, kind, who) => [
  ...givenTo(all, kind, who),
  ...(kind === 'person' ? groupsOf(all, who) : []).flatMap((group) => givenTo(all, 'group', group.id).filter((one) => one.not_for !== who).map((one) => ({ ...one, group }))),
];
/** The roles in it, each one once, the one that can the most first. */
export const rolesIn = (all, given) => [...new Set(given.map((one) => one.role))].map((id) => roleOf(all, id)).filter(Boolean).sort((a, b) => b.can.length - a.can.length);

/** The last day on which it holds. */
export const dayOf = (at) => {
  const when = new Date(at);
  return when.toLocaleDateString([], { day: 'numeric', month: 'short', ...(Math.abs(when - Date.now()) > 300 * DAY && { year: 'numeric' }) });
};
/** The end of a day, so many days from now or the one that somebody has picked ("2027-01-31"). */
export function endOf(day) {
  const end = typeof day === 'number' ? new Date() : new Date(`${day}T00:00`);
  if (typeof day === 'number') end.setDate(end.getDate() + day);
  end.setHours(23, 59, 0, 0);
  return end.toISOString();
}
/** "Builder in shop until 31 Jan" */
export const saysRight = (all, { role, scope, project, until }) => t.is(t.role(roleOf(all, role)), scope === 'all' ? '' : projectName(project), until && dayOf(until));

/** The projects in which whoever looks may say who is in them. */
export const giveIn = (all) => all.projects.filter((one) => one.can.includes('people.change')).map((one) => one.name);
export const givesAll = (all) => all.can.includes('users.change');
/** They may say who has this. The daemon decides; the page offers nothing that it would refuse. */
export const mayGive = (all, { scope, project }) => (scope === 'all' ? givesAll(all) : giveIn(all).includes(project));
/** What one begins with who gives something: where one is, or else where one may. For all projects it is the role that can the least. */
export function begins(all, here = '') {
  const may = giveIn(all), project = may.includes(here) ? here : may[0];
  return project ? { role: 'orders', scope: 'project', project, until: '' } : { role: 'looks', scope: 'all', project: '', until: '' };
}
/** Which project is meant is plain: it is the chosen one, or there is no other. */
export const isPlain = (all, here) => { const may = giveIn(all); return may.length === 1 || may.includes(here); };

/** What each right needs comes with it, and what needs it goes with it. */
export function ticks(all, can, id, on) {
  const next = new Set(can), needs = (one) => all.permissions.find((p) => p.id === one)?.needs ?? [];
  if (on) for (const one of [id, ...needs(id)]) next.add(one);
  else for (const one of [id, ...all.permissions.filter((p) => needs(p.id).includes(id)).map((p) => p.id)]) next.delete(one);
  return all.permissions.map((p) => p.id).filter((one) => next.has(one));
}
