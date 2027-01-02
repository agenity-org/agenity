// The look of the app: the page's own (web/src/lib/look.js), for both looks of the phone. No colour, size or
// distance is written out in the app (docs/adr/0038).
import { createContext, createElement, useContext, useMemo, type ReactNode } from 'react';
import { Platform, StyleSheet, useColorScheme, type ImageStyle, type TextStyle, type ViewStyle } from 'react-native';
import { useLiked } from './liked';
import { LETTERS, LOOKS, MOTION, NAMES, ROUND, SCHEME, SCHEMES, SIZE, SPACE, on, onSunOf } from '../../../web/src/lib/look.js';

export { MOTION, ROUND, SIZE, SPACE };

/** The colours by their job. names are those of up to eight agents, to tell them apart. */
export type Look = typeof LOOKS.light & { dark: boolean; sunWash: string; sunNow: string; sunReady: string; stripe: [string, string]; seaWash: string; goodWash: string; warnWash: string; redWash: string; onSun: string; badge: string; onBadge: string; names: string[]; purple: string; burn: string };
/** What something lies on: the page itself, a question to the person, the head of a page, the bar over a moment that is over, or the conversation aloud, which is dark in both looks. */
export type Surface = 'ground' | 'ink' | 'sun' | 'red' | 'night';

/** A pale ground of a colour, as color-mix() makes it on the page (web/src/styles/base.css). */
function wash(of: string, ground: string, part: number) {
  const one = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)), under = one(ground);
  return '#' + one(of).map((v, i) => Math.round(v * part + under[i] * (1 - part)).toString(16).padStart(2, '0')).join('');
}
const pale = (look: 'light' | 'dark', of: 'sea' | 'good' | 'warn' | 'red') => wash(LOOKS[look][of], LOOKS[look].ground, 0.1);
const scheme: { head?: unknown; wash: number; badge: typeof SCHEMES.sun.badge } = SCHEMES[SCHEME];
const make = (look: 'light' | 'dark', surface: Surface): Look => ({
  sunWash: wash(LOOKS[look].sun, LOOKS[look].ground, scheme.wash / 100), sunNow: wash(LOOKS[look].sun, LOOKS[look].ground, 0.62), sunReady: wash(LOOKS[look].sun, LOOKS[look].ground, 0.28), stripe: [wash(LOOKS[look].sun, LOOKS[look].ground, 0.34), wash(LOOKS[look].sun, LOOKS[look].ground, 0.12)], seaWash: pale(look, 'sea'), goodWash: pale(look, 'good'), warnWash: pale(look, 'warn'), redWash: pale(look, 'red'),
  ...(surface === 'night' ? LOOKS.dark : surface === 'red' ? { ...LOOKS[look], ground: LOOKS[look].red, ink: LOOKS[look].ground, soft: LOOKS[look].ground } : on(surface, look)) as typeof LOOKS.light, dark: surface === 'night' || ((surface !== 'sun' || !!scheme.head) && (look === 'dark') !== (surface === 'ink')), // the head of a page is dark in the dark, but the sun never is
  onSun: onSunOf(surface, look), badge: scheme.badge[look].ground, onBadge: scheme.badge[look].ink, names: Object.values(NAMES[look]),
  purple: NAMES[look].purple, burn: (SCHEME as string) === 'sun' ? LOOKS[look].ink : LOOKS[look].sun, // the lines and bars of a picture; yellow ones cannot be read on white
});
const SURFACES: Surface[] = ['ground', 'ink', 'sun', 'red', 'night'];
const all = (look: 'light' | 'dark') => Object.fromEntries(SURFACES.map((s) => [s, make(look, s)])) as Record<Surface, Look>;
const looks = { light: all('light'), dark: all('dark') };

const Here = createContext<Surface>('ground');
/** What stands in it lies on this. It paints nothing itself. */
export const On = ({ surface, children }: { surface: Surface; children?: ReactNode }) => createElement(Here.Provider, { value: surface }, children);
export const BELOW = { paddingBottom: 110 }; // what stays free below the last row of a settings page
export function useLook(surface?: Surface): Look {
  const here = useContext(Here), its = useColorScheme(), { look } = useLiked();
  return looks[look || (its === 'dark' ? 'dark' : 'light')][surface ?? here];
}

type Styles<T> = { [K in keyof T]: ViewStyle | TextStyle | ImageStyle };
/** The styles of a part, made anew only when the look changes. */
export function styles<T extends Styles<T>>(make: (c: Look) => T) {
  const made = new Map<Look, T>();
  return (surface?: Surface): T & { c: Look } => {
    const c = useLook(surface);
    return useMemo(() => {
      if (!made.has(c)) made.set(c, StyleSheet.create(make(c)));
      return { ...made.get(c)!, c };
    }, [c]);
  };
}

/** The three files in assets/fonts, by the names that they give themselves. */
const FILES: Record<number, string> = { 400: 'Regular', 600: 'SemiBold', 800: 'ExtraBold' };
type Weight = keyof typeof LETTERS.weight;
const file = (weight: Weight) => `${LETTERS.family}-${FILES[LETTERS.weight[weight]]}`;
export const FONT = { text: file('text'), strong: file('strong'), head: file('head') };

const write = (size: number, weight: Weight = 'text', line = weight === 'head' ? LETTERS.line.head : LETTERS.line.text) => ({ fontFamily: FONT[weight], fontSize: size, lineHeight: Math.round(size * line) });
/** How one writes: what is read second, what is read, a name, the head of a part, the head of a page. */
export const LETTER = {
  tiny: write(LETTERS.size.tiny), small: write(LETTERS.size.small), text: write(LETTERS.size.text), strong: write(LETTERS.size.text, 'strong'),
  name: write(LETTERS.size.name, 'head'), title: write(LETTERS.size.title, 'head'), display: write(LETTERS.size.display[0], 'head'),
  aloud: write(LETTERS.size.title, 'strong'), // what is said, to be read from an arm away
};
export const MONO = Platform.select({ ios: 'Menlo', android: 'monospace', default: 'ui-monospace, Menlo, monospace' });
/** The look for what the library of the screens draws itself, also for what one sees behind a screen that comes in. */
export const theirs = (c: Look) => {
  const letters = (fontFamily: string) => ({ fontFamily, fontWeight: 'normal' as const }); // the weight lies in the file
  return { dark: c.dark, colors: { primary: c.ink, background: c.ground, card: c.ground, text: c.ink, border: c.line, notification: c.ink }, fonts: { regular: letters(FONT.text), medium: letters(FONT.strong), bold: letters(FONT.strong), heavy: letters(FONT.head) } };
};
