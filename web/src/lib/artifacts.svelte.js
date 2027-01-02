// What the page Library makes of the answers about artifacts (docs/adr/0068). What an agent made is foreign: nothing of it is run here, see preview.js.
import { tick } from 'svelte';
import { w } from '../words/index.js';

export * from './artifacts.js';

let news = $state(0);
/** Something in the Library is new or another one since: whoever reads this in an effect asks again. */
export const artifactNews = () => news;
export function newsOfArtifacts() { news += 1; }

/** One of these files, with the sign-in of the page: a link or an img alone would not carry it. */
export async function fetched(address) {
  let r;
  try { r = await fetch(address); } catch { throw new Error(w.changes.noLine); }
  if (!r.ok) throw new Error((await r.json().catch(() => null))?.error || w.changes.code(r.status));
  return r.blob();
}
/** Hands a file to the browser to keep. */
export async function load(address, name) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(await fetched(address));
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
}

/** Calls once when the element comes near to what one sees. What stands far below is not loaded. */
export const near = (comes) => (node) => {
  const seen = new IntersectionObserver((all) => { if (all.some((e) => e.isIntersecting)) { seen.disconnect(); comes(); } }, { rootMargin: '300px' });
  seen.observe(node);
  return () => seen.disconnect();
};

let last = '';
/** The keyboard is again on the tile that one came from, and not at the beginning of the page, where the frame puts it. */
export const left = (id) => { last = id; };
export const returns = (id) => (node) => { if (id !== last) return; last = ''; tick().then(() => { const at = document.activeElement; if (!at || at === document.body || at.id === 'content') node.focus({ preventScroll: true }); }); };
