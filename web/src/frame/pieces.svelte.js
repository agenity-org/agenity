// The large parts of the page that not every view needs: the terminal, the pages of the organization and the person's own ones, the way to begin. Each is a file of its own, which is
// fetched when a place needs it, and before that while the page rests.
import { live } from '../lib/live.svelte.js';

const FROM = {
  begin: () => import('../components/setup/Begin.svelte'), // first: new work can be written down also when the line is cut a moment later
  watch: () => import('../components/team/Watch.svelte'),
  work: () => import('../components/agents/Work.svelte'),
  people: () => import('../components/people/People.svelte'),
  connectors: () => import('../components/connectors/Connectors.svelte'),
  places: () => import('../components/places/Places.svelte'),
  me: () => import('../components/me/Me.svelte'),
};
let got = $state.raw({});

/** The component, or undefined while it is not here. */
export const piece = (name) => got[name];
export async function fetchPiece(name) {
  const it = (await FROM[name]()).default;
  if (!got[name]) got = { ...got, [name]: it };
}
/** All of them, one after another, once the page has nothing else to do. Returns what ends that. */
export function fetchAll() {
  const rest = window.requestIdleCallback ?? ((call) => setTimeout(call, 400)), names = Object.keys(FROM);
  let ends = false;
  const next = async () => {
    const name = names.shift();
    if (ends || live.left || !name) return; // at a sign-in gate it would sign in again who has just signed out
    await fetchPiece(name).catch(() => {}); // the place says it, if it still cannot be fetched then
    rest(next);
  };
  rest(next);
  return () => { ends = true; };
}
