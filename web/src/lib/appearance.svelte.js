// Light or dark, and how large the letters are: what the person has chosen in this browser, else what the device says.
import { LOOKS } from './look.js';

let theme = $state('dark'), picked = $state('');
let fontSize = $state(14); // of the terminals, in pixels
let letters = $state(100); // of the page, in percent
export const appearance = { get theme() { return theme; }, /** What the person has chosen, '' for what the device says. */ get chosen() { return picked; }, get size() { return fontSize; }, get letters() { return letters; } };

const deviceLight = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: light)') : null;
function showTheme(chosen) {
  picked = chosen;
  theme = chosen || (deviceLight?.matches ? 'light' : 'dark');
  document.documentElement.dataset.theme = theme;
  for (const bar of document.querySelectorAll('meta[name="theme-color"]')) bar.content = LOOKS[theme].ground; // the bars of the browser of a phone
}
/** '' while the person has chosen neither: then the device decides, also when that changes. */
export function chosenTheme() { try { const t = localStorage.getItem('chepherd-theme'); return t === 'light' || t === 'dark' ? t : ''; } catch { return ''; } }
const followDevice = () => showTheme(chosenTheme());
export function applyTheme(t) {
  try { localStorage.setItem('chepherd-theme', t); } catch {}
  showTheme(t);
}
export function toggleTheme() { applyTheme(theme === 'dark' ? 'light' : 'dark'); }

export function applyFont(delta) {
  fontSize = Math.max(9, Math.min(22, fontSize + delta));
  try {
    document.documentElement.style.setProperty('--ws-font', fontSize + 'px');
    localStorage.setItem('chepherd-font', String(fontSize));
  } catch {}
}

/** The letters of the page, 80 to 160 percent of what the browser has. */
export function applyLetters(percent) {
  letters = Math.max(80, Math.min(160, Math.round(percent) || 100));
  try {
    document.documentElement.style.fontSize = letters === 100 ? '' : `${letters}%`;
    if (letters === 100) localStorage.removeItem('ws-letters'); else localStorage.setItem('ws-letters', String(letters));
  } catch {}
}

/** Shows what holds in this browser. Returns what ends that. */
export function appear() {
  followDevice();
  deviceLight?.addEventListener('change', followDevice);
  try { applyLetters(+localStorage.getItem('ws-letters') || 100); } catch {}
  let f = 14;
  try { f = +(localStorage.getItem('chepherd-font') || 14) || 14; } catch {}
  fontSize = Math.max(9, Math.min(22, f));
  try { document.documentElement.style.setProperty('--ws-font', fontSize + 'px'); } catch {}
  return () => deviceLight?.removeEventListener('change', followDevice);
}
