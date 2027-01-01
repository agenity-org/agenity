// A project that is paused (docs/adr/0083): its agents finish their step and begin nothing new, and what is written to them waits. Whoever may order
// work there pauses it and lets it go on.
import { w } from '../words/index.js';
import { whenWas } from './home.svelte.js';
import { live, refresh } from './live.svelte.js';
import { ask } from './setup.js';

/** { by?, since } while it is paused, else null. */
export const pauseOf = (project) => (project && live.teams.find((t) => t.name === project)?.paused) || null;
/** "Paused by Ada, since 14:10" */
export const pausedSince = (is) => w.agents.paused(is.by, whenWas(is.since, Date.now(), true));
/** Pauses it, or lets it go on. */
export async function pauses(project, paused) {
  await ask(`/teams/${encodeURIComponent(project)}/pause`, 'POST', { paused });
  await refresh();
}
