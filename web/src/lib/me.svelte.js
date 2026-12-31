// What Agenity keeps for the person who looks, whatever browser they come with (GET and PUT /api/v1/me): the projects they want at the top.
import { ask } from './setup.js';
import { flash } from './says.svelte.js';
import { w } from '../words/index.js';

let stars = $state.raw(null), hers = 0;

export const me = {
  /** The names of the projects with a star, null while this person has never chosen any. */
  get stars() { return stars; },
};
export async function loadMe() {
  const mine = hers;
  try { const is = (await ask('/me')).stars ?? null; if (mine === hers) stars = is; } catch {} // without it the first projects stand at the top
}
/** The projects at the top of the page: those with a star, else the first ones. */
export const starred = (all, first = 3) => (stars ? all.filter((name) => stars.includes(name)) : all.slice(0, first));

/** Puts a project at the top of the page, or takes it away. It is seen at once, and taken back when it could not be kept. */
export async function star(name, is, all) {
  const was = stars, turn = ++hers;
  stars = is ? [...starred(all).filter((n) => n !== name), name] : starred(all).filter((n) => n !== name);
  try { await ask('/me', 'PUT', { stars }); } catch (why) {
    if (turn === hers) stars = was;
    flash(why?.message || w.frame.notKept);
  }
}
