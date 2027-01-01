// What belongs to no project (docs/adr/0083): the daemon sorts it, and a person says yes once for each part of it. What shall become a project goes along
// with New work, and moves there when the project has begun.
import { newsOfArtifacts } from './artifacts.svelte.js';
import { ask } from './setup.js';
import { draft } from './written.svelte.js';
import { w } from '../words/index.js';

/** One place for all of them: { project }, { person } with '' for whoever asks, or { away: true }. What was said comes back. */
export async function puts(things, place) {
  const { said } = await ask('/loose', 'POST', { things, ...place });
  newsOfArtifacts();
  return said;
}
/** How many lie again where they were. */
export async function takesBack(id) {
  const { n } = await ask(`/loose/${encodeURIComponent(id)}/back`, 'POST');
  newsOfArtifacts();
  return n;
}

let along = $state.raw(null);
/** { things, name } for the project that somebody is about to begin, else null. */
export const goesAlong = () => along;
export const staysHere = () => { along = null; };
/** They go along with New work, which opens next. Words that somebody has begun there stay as they are. */
export function takesAlong({ things, shown, word = '' }) {
  const wish = draft('begin'), FEW = 3;
  along = { things, name: word };
  if (!wish.value.trim() && word) wish.value = w.loose.begins(word, shown.slice(0, FEW).map((a) => a.title), Math.max(0, things.length - FEW));
}
