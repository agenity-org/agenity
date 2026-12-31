// The look: the one place for colours, letters, distances and motion (docs/adr/0034). The page makes its
// CSS from it (src/styles/look.js), and the phone app can read the same file, as it reads the others here.
//
// A colour is named after its job, not after its hue:
//   ground  what everything lies on              ink   what one reads, and full buttons
//   tint    a part that stands back a little     soft  what one reads second
//   line    between two things, only decoration  edge  the border of something one can use
//   sun     Agenity itself and where one is      red   only what needs this person: a question, or
//   sea     work that is going on                      something that went wrong and is theirs to do
// red, sea and sun have a pale ground each (red-wash, ...), for a line that says one of them.
// tests/look.spec.ts measures every pair that carries words or a border (WCAG 2.2 AA).

export const LOOKS = {
  light: {
    ground: '#ffffff', ink: '#111111', soft: '#575757', line: '#dcdcdc', edge: '#767676', tint: '#f4f4f2',
    sun: '#ffd500', red: '#d0122a', sea: '#1f6f9c',
  },
  dark: {
    ground: '#131313', ink: '#f3f3f3', soft: '#b5b5b5', line: '#383838', edge: '#808080', tint: '#1e1e1e',
    sun: '#f2c800', red: '#ff7079', sea: '#5fb2e0',
  },
};
// The names of up to eight agents, each to be told from the others, as text on ground and on tint (lib/agentIdentity.js).
export const NAMES = {
  light: { orange: '#8a5600', sky: '#0a6896', green: '#0a6b4c', yellow: '#6a5f00', blue: '#1d5ba6', vermillion: '#a8380f', purple: '#8f3a6b', grey: '#565656' },
  dark: { orange: '#e69f00', sky: '#56b4e9', green: '#2fbf8f', yellow: '#f0e442', blue: '#4f9dd9', vermillion: '#e8694a', purple: '#cc79a7', grey: '#9a9a9a' },
};
export const ON_SUN = '#111111'; // what is written on the sun, in both looks
export const BADGE = { ground: '#d0122a', ink: '#ffffff' }; // how many things wait for this person, in both looks

/** The colours of a part that lies on ink (a question to the person), on the sun (the head of a page) or in the night (the conversation aloud, dark in both looks). What
 * stands on it uses the same names. */
export function on(surface, look) {
  const here = LOOKS[look], other = LOOKS[look === 'light' ? 'dark' : 'light'];
  if (surface === 'ink') return { ...other, ground: here.ink, ink: here.ground };
  if (surface === 'night') return LOOKS.dark;
  if (surface === 'sun') return { ground: here.sun, ink: ON_SUN, soft: '#333333', line: '#b99900', edge: ON_SUN, tint: here.sun, sun: '#ffffff', red: '#a30018', sea: '#174f70' };
  return here;
}

// Sizes are pixels at the usual size of letters. The page turns them into rem, so whoever has set larger letters in the browser gets larger ones.
export const LETTERS = {
  family: 'Archivo',
  weight: { text: 400, strong: 600, head: 800 },
  size: { tiny: 13, small: 14, text: 16, name: 17, title: 23, display: [31, 46] },
  line: { text: 1.45, head: 1.1 },
};
export const SPACE = { 1: 4, 2: 8, 3: 12, 4: 18, 5: 28, 6: 40 };
export const SIZE = { tap: 44, stroke: 2, ring: 3, side: 18, sideWide: 28, rail: 216, talk: 372, sheet: 640 };
// From these widths on there are two columns, the names at the left, and the conversation beside everything.
export const WIDE = { two: 760, rail: 960, talk: 1240 };
export const MOTION = { quick: 120, slow: 220, ease: 'cubic-bezier(0.2, 0.8, 0.2, 1)' };
