// The look of lib/look.js as CSS: one name for each value. layouts/Look.astro puts it into the head of a
// page while the page is built, so it holds before the first thing is drawn.
import { LETTERS, MOTION, NAMES, SCHEME, ROUND, SCHEMES, SIZE, SPACE, on, onSunOf } from '../lib/look.js';

const vars = (all) => Object.entries(all).map(([name, value]) => `--${name}:${value}`).join(';');
const px = (all, before) => Object.fromEntries(Object.entries(all).map(([name, n]) => [before + name, `${n}px`]));
const rem = (n) => `${n / 16}rem`;

// Until Archivo is here the device writes with a font of its own. These are its fonts, made as wide and as
// high as Archivo, so that no line jumps when it comes. The factors were measured with 460 letters of the
// page in Chromium 151 (Archivo against Arial and Roboto, each weight for itself).
const HIGH = 87.8, LOW = 21;
const STAND_INS = [
  ['Archivo as Arial', { 400: 0.9788, 600: 0.9457, 800: 1.0264 }, ['Arial', 'ArialMT', 'Liberation Sans', 'LiberationSans', 'Arimo'], ['Arial Bold', 'Arial-BoldMT', 'Liberation Sans Bold', 'LiberationSans-Bold', 'Arimo Bold']],
  ['Archivo as Roboto', { 400: 0.9876, 600: 1.0072, 800: 1.0932 }, ['Roboto', 'Roboto-Regular'], ['Roboto Bold', 'Roboto-Bold']],
];
const RANGE = { 400: '100 500', 600: '501 700', 800: '701 900' };
const standIns = STAND_INS.flatMap(([family, factors, thin, bold]) => Object.entries(factors).map(([weight, f]) =>
  `@font-face{font-family:"${family}";font-weight:${RANGE[weight]};src:${(weight === '400' ? thin : bold).map((n) => `local("${n}")`).join(',')};`
  + `size-adjust:${(f * 100).toFixed(2)}%;ascent-override:${(HIGH / f).toFixed(2)}%;descent-override:${(LOW / f).toFixed(2)}%;line-gap-override:0%}`)).join('');

const LATIN = 'U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD';
const MORE = 'U+0100-0130,U+0132-0151,U+0154-024F,U+0259,U+1E00-1E9F,U+1EF2-1EF9,U+20A0-20AB,U+20AD-20C0,U+2113';

/** `latin` and `more` are the addresses of the two files of Archivo. */
export function css({ latin, more }) {
  const font = (file, range) => `@font-face{font-family:Archivo;font-weight:100 900;font-display:swap;src:url(${file}) format("woff2");unicode-range:${range}}`;
  const look = (name) => `color-scheme:${name};${vars(Object.fromEntries(Object.entries(NAMES[name]).map(([n, v]) => ['id-' + n, v])))}`;
  const colours = (scheme, name) => { const s = SCHEMES[scheme]; return vars({ ...s[name], 'on-sun': s.onSun[name], badge: s.badge[name].ground, 'on-badge': s.badge[name].ink, 'sun-part': `${s.wash}%` }); };
  const surface = (s, name, scheme) => vars({ ...on(s, name, scheme), 'on-sun': onSunOf(s, name, scheme) });
  const { size, weight, line, family } = LETTERS;
  const fixed = vars({
    letters: `${family},"Archivo as Arial","Archivo as Roboto",system-ui,sans-serif`, code: 'ui-monospace,SFMono-Regular,Menlo,Consolas,monospace',
    tiny: rem(size.tiny), small: rem(size.small), text: rem(size.text), name: rem(size.name), title: rem(size.title),
    display: `clamp(${rem(size.display[0])},7.6vw,${rem(size.display[1])})`,
    head: `clamp(${rem(size.head[0])},4vw,${rem(size.head[1])})`,
    ...Object.fromEntries(Object.entries(weight).map(([n, v]) => [`w-${n}`, v])),
    ...Object.fromEntries(Object.entries(line).map(([n, v]) => [`l-${n}`, v])),
    ...px(SPACE, 's'), ...px(SIZE, 'size-'), ...px(ROUND, ''),
    quick: `${MOTION.quick}ms`, slow: `${MOTION.slow}ms`, ease: MOTION.ease,
  });
  // What the device says holds until the person has chosen one of the two (data-theme).
  const both = (sel, make) => `${sel('')}{${make('light')}}@media(prefers-color-scheme:dark){${sel(':not([data-theme=light])')}{${make('dark')}}}${sel('[data-theme=dark]')}{${make('dark')}}`;
  // One scheme after the other: that of who has chosen none first, so that each of the others wins where data-scheme names it.
  const schemes = [SCHEME, ...Object.keys(SCHEMES).filter((s) => s !== SCHEME)].map((scheme) => {
    const top = scheme === SCHEME ? ':root' : `:root[data-scheme=${scheme}]`;
    return both((is) => top + is, (name) => colours(scheme, name))
      + ['ink', 'sun', 'night'].map((s) => both((is) => `${top}${is} [data-on=${s}]`, (name) => surface(s, name, scheme))).join('');
  }).join('');
  return font(latin, LATIN) + font(more, MORE) + standIns
    + `:root{${fixed}}` + both((is) => `:root${is}`, look) + schemes
    + '@media(prefers-reduced-motion:reduce){:root{--quick:0ms;--slow:0ms}}';
}
