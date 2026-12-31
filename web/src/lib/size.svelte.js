// How large the screen is, and what of it the keyboard of a phone leaves.
import { WIDE } from './look.js';

let rail = $state(true); // the names stand at the left; below that they are a bar at the bottom
let talk = $state(false); // there is room for the conversation beside a page
let beside = $state(false); // there is room for one thing beside its list
let tight = $state(false); // a phone: one pane at a time
let phoneFit = $state(''); // where the names are a bar: the height above the keyboard
let low = $state(false); // that keyboard is there
let inHead = $state(false); // one writes inside of what would go then
export const size = {
  get rail() { return rail; }, get talk() { return talk; }, get beside() { return beside; }, get tight() { return tight; },
  /** The style of what lies over the page. */
  get fit() { return phoneFit; },
  get keyboard() { return low; },
  /** One writes with the keyboard of a phone, and not inside of what would go then. */
  get writes() { return low && !inHead; },
};

let wide = 0, tallest = 0; // the page without the keyboard
const inField = () => !!document.activeElement?.matches('input, textarea, select, iframe, [contenteditable]');

function measure() {
  const w = window.innerWidth;
  rail = w >= WIDE.rail; talk = w >= WIDE.talk; beside = w >= WIDE.beside; tight = w < 720;
  fitPhone();
}

// The keyboard of a phone lies over the page. The page then takes the part that is left above it, so that the line one types
// in stays in sight. Not while the person has zoomed in: there the visible part is the zoom. While one writes, what is left of
// the screen belongs to the conversation or the terminal: the bar and the head of the pane come back when the keyboard goes.
function fitPhone() {
  const v = window.visualViewport;
  phoneFit = !rail && v && v.scale < 1.05 && v.height < window.innerHeight - 40
    ? `top:${Math.round(v.offsetTop)}px;height:${Math.round(v.height)}px;bottom:auto` : '';
  document.documentElement.style.setProperty('--keyboard', phoneFit ? `${Math.max(0, Math.round(window.innerHeight - v.height - v.offsetTop))}px` : '0px'); // parts/Sheet.svelte
  if (window.innerWidth !== wide) { wide = window.innerWidth; tallest = 0; } // turned around
  if (v) tallest = Math.max(tallest, v.height);
  // Only who is in a field has called it; a window that somebody makes lower has none, and there the names stay. It is there until the room is back, also
  // when a finger goes from the field to a button: nothing moves under it.
  low = !rail && !!v && v.scale < 1.05 && v.height < tallest * 0.75 && (low || inField());
}
export const seesField = () => { inHead = !!document.activeElement?.closest('.leaf-head'); if (inField()) fitPhone(); };

/** Follows the screen. Returns what ends that. */
export function follow() {
  measure();
  window.addEventListener('resize', measure);
  window.visualViewport?.addEventListener('resize', fitPhone);
  window.visualViewport?.addEventListener('scroll', fitPhone);
  return () => {
    window.removeEventListener('resize', measure);
    window.visualViewport?.removeEventListener('resize', fitPhone);
    window.visualViewport?.removeEventListener('scroll', fitPhone);
  };
}
