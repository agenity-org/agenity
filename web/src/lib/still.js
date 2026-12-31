// What changes by itself, without a press of the person, moves nothing under their eyes and leaves the keyboard where it was.
import { tick } from 'svelte';

const scrolls = (e) => { for (; e && e !== document.body; e = e.parentElement) if (/auto|scroll/.test(getComputedStyle(e).overflowY)) return e; return document.scrollingElement; };

/** Changes what stands in root. The first of the things in view (`things`, a selector) that is still there afterwards stands where it stood. */
export async function still(root, things, change) {
  const pane = scrolls(root), view = pane === document.scrollingElement ? { top: 0, bottom: innerHeight } : pane.getBoundingClientRect();
  const keyboard = root.contains(document.activeElement);
  const seen = [...root.querySelectorAll(things)].map((e) => ({ e, top: e.getBoundingClientRect().top, high: e.offsetHeight })).filter((s) => s.high && s.top >= view.top && s.top < view.bottom);
  change();
  await tick();
  const first = seen.find((s) => s.e.isConnected);
  if (first) pane.scrollTop += first.e.getBoundingClientRect().top - first.top;
  if (keyboard && document.activeElement === document.body) root.focus({ preventScroll: true }); // what it was on is gone
}
