// The project that the page is about. The address says it (here.svelte.js); where it says none, it is the one this browser had last, else the first one.
import { IDENTITY_PALETTE, fnv1a } from './agentIdentity.js';
import { chooseProject, here } from './here.svelte.js';
import { projectsOf } from './home.svelte.js';
import { live } from './live.svelte.js';
import { w } from '../words/index.js';

const KEY = 'ws-project', USED = 'ws-projects', MOST = 6;

// Where several people use Agenity, also a project in which no agent runs now: somebody has let them in, and they shall see it.
const all = $derived.by(() => { const work = projectsOf(live.sessions); return [...work, ...Object.keys(live.rights ?? {}).filter((name) => !work.includes(name)).sort((a, b) => a.localeCompare(b))]; });
let last = $state((() => { try { return localStorage.getItem(KEY) || ''; } catch { return ''; } })());
let used = $state.raw((() => { try { return JSON.parse(localStorage.getItem(USED)) || []; } catch { return []; } })());
const now = $derived(all.includes(here.project) ? here.project : all.includes(last) ? last : all[0] || '');

export const project = {
  get all() { return all; },
  /** '' while there is none. */
  get now() { return now; },
  /** The ones that this browser showed last, the newest first. */
  get used() { return used.filter((name) => all.includes(name)); },
  /** Its lead, else the first of its agents with a repository. Without a project, whoever has one. */
  get first() { const its = live.sessions.filter((s) => (s.repo_url || s.github_url) && (!now || s.team === now)); return its.find((s) => s.plan) || its[0]; },
};

export const projectName = w.home.called;

// Its colour comes from its name, so it is the same everywhere. Two that would have the same one: the later name in the alphabet takes the next that is free.
const colours = $derived.by(() => {
  const n = IDENTITY_PALETTE.length, taken = new Map();
  for (const name of all.filter((p) => p !== 'default').sort()) {
    let i = fnv1a(name) % n;
    if (taken.size < n) while ([...taken.values()].includes(i)) i = (i + 1) % n;
    taken.set(name, i);
  }
  return taken;
});
/** The colour of a project, '' for what is in none. */
export const colourOf = (name) => (name && name !== 'default' ? IDENTITY_PALETTE[colours.get(name) ?? fnv1a(name) % IDENTITY_PALETTE.length] : '');

/** The order of projects in a list: the one that is chosen, the others by name, and last who is in none. */
export const byProject = (a, b) => turn(a) - turn(b) || a.localeCompare(b);
const turn = (name) => (!name || name === 'default' ? 2 : name === here.project ? 0 : 1);

function uses(name) {
  last = name;
  used = [name, ...used.filter((one) => one !== name)].slice(0, MOST);
  try { localStorage.setItem(KEY, last); localStorage.setItem(USED, JSON.stringify(used)); } catch {}
}
/** The one that an address led to is the one this browser had last. */
export function keeps(name) { if ((name !== last || name !== used[0]) && all.includes(name)) uses(name); }
/** Another one, on the place where one is. */
export function choose(name, how) {
  if (name) uses(name);
  chooseProject(name, how);
}
