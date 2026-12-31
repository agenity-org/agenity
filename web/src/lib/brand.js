// The mark and the colours as the pages for visitors show them: out of lib/look.js, those of who has chosen none.
import * as look from './look.js';

const { LOOKS } = look;
/** What is written on the sun. */
export const onSun = (name) => look.SCHEMES?.[look.SCHEME].onSun[name] ?? look.ON_SUN;

/** The mark as a file of its own. */
export const mark = () => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="${LOOKS.light.sun}"/>`
  + `<path d="M7 14v4M11.5 10v12M16 6v20M20.5 11v10M25 14v4" stroke="${onSun('light')}" stroke-width="2.6" stroke-linecap="round"/></svg>\n`;

const bright = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((x) => (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4)).reduce((sum, x, i) => sum + x * [0.2126, 0.7152, 0.0722][i], 0);
/** How well one colour is read on the other (WCAG 2.2), never said better than it is. */
export function contrast(a, b) {
  const [x, y] = [bright(a), bright(b)].sort((p, q) => q - p);
  return Math.floor(((x + 0.05) / (y + 0.05)) * 10) / 10;
}

/** The colours by their job, the most important ones first: what each is in both looks, and against what its contrast counts. A line is decoration and has none. */
export const COLOURS = ['ground', 'ink', 'soft', 'sun', 'red', 'sea', 'tint', 'edge', 'line'].map((job) => ({
  job,
  looks: Object.keys(LOOKS).map((name) => {
    const here = LOOKS[name], hex = here[job];
    return { name, hex, contrast: job === 'line' ? 0 : contrast(hex, job === 'sun' ? onSun(name) : job === 'ground' || job === 'tint' ? here.ink : here.ground) };
  }),
}));
