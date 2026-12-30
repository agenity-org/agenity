// Light or dark, and how large the letters are: what the person has chosen in this browser, else what the device says.
let theme = $state('dark');
let fontSize = $state(14);
export const appearance = { get theme() { return theme; }, get size() { return fontSize; } };

const deviceLight = typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: light)') : null;
function showTheme(chosen) {
  theme = chosen || (deviceLight?.matches ? 'light' : 'dark');
  document.documentElement.dataset.theme = theme;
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

/** Shows what holds in this browser. Returns what ends that. */
export function appear() {
  followDevice();
  deviceLight?.addEventListener('change', followDevice);
  let f = 14;
  try { f = +(localStorage.getItem('chepherd-font') || 14) || 14; } catch {}
  fontSize = Math.max(9, Math.min(22, f));
  try { document.documentElement.style.setProperty('--ws-font', fontSize + 'px'); } catch {}
  return () => deviceLight?.removeEventListener('change', followDevice);
}
