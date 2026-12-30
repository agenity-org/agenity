// How large the screen is, and what of it the keyboard of a phone leaves.
let narrow = $state(false); // the bar shows its signs only
let tight = $state(false); // a phone: one pane at a time, the bar below
let phoneFit = $state(''); // on a phone: the height above its keyboard
export const size = {
  get narrow() { return narrow; }, get tight() { return tight; },
  /** The style of what lies over the page. */
  get fit() { return phoneFit; },
  get keyboard() { return low; },
  /** One writes with the keyboard of a phone, and not inside of what would go then. */
  get writes() { return low && !inBar; },
};

function applyResponsive() {
  try {
    const w = window.innerWidth;
    narrow = w < 980;
    tight = w < 720;
  } catch {}
  fitPhone();
}

// The keyboard of a phone lies over the page. The page then takes the part
// that is left above it, so that the line one types in stays in sight.
// Not while the person has zoomed in: there the visible part is the zoom.
function fitPhone() {
  const v = window.visualViewport;
  phoneFit = tight && v && v.scale < 1.05 && v.height < window.innerHeight - 40
    ? `top:${Math.round(v.offsetTop)}px;height:${Math.round(v.height)}px;bottom:auto` : '';
  if (window.innerWidth !== wide) { wide = window.innerWidth; tallest = 0; } // turned around
  if (v) tallest = Math.max(tallest, v.height);
  low = tight && !!v && v.scale < 1.05 && v.height < tallest * 0.75;
}
let wide = 0, tallest = 0; // the page without the keyboard
// While one writes with the keyboard of a phone, what is left of the screen belongs to the
// agent: the workspaces and the head of the pane come back when the keyboard goes.
let low = $state(false);
let inBar = $state(false); // one writes inside of what would go
export const seesField = () => { inBar = !!document.activeElement?.closest('.topbar, .leaf-head'); };

/** Follows the screen. Returns what ends that. */
export function follow() {
  applyResponsive();
  window.addEventListener('resize', applyResponsive);
  window.visualViewport?.addEventListener('resize', fitPhone);
  window.visualViewport?.addEventListener('scroll', fitPhone);
  return () => {
    window.removeEventListener('resize', applyResponsive);
    window.visualViewport?.removeEventListener('resize', fitPhone);
    window.visualViewport?.removeEventListener('scroll', fitPhone);
  };
}
