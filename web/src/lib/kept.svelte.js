// The last answers of the daemon, by address, in the memory of the page. A place that somebody comes back to shows what it knew at once and asks again
// meanwhile, and while there is no line it stays (docs/adr/0034). It goes with the person: whoever signs in next begins with nothing.
import { untrack } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';

const MOST = 80;
const all = new SvelteMap();

/** asked: when the question for it went out. What happened after that is not in it. */
export function keep(path, value, asked) {
  all.delete(path); // the one that was kept last goes last
  all.set(path, { value, at: Date.now(), asked });
  if (all.size > MOST) all.delete(all.keys().next().value);
}
/** { value, at, asked } or null. What reads it does not follow it: it asks itself. */
export const known = (path) => untrack(() => all.get(path) ?? null);
/** When the answer came that stands there, for AsOf. 0: there is none. */
export const cameAt = (path) => all.get(path)?.at ?? 0;
export const forgetKept = () => all.clear();
