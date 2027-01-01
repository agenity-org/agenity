// The look: the one place for colours, letters, distances and motion (docs/adr/0034). The page makes its
// CSS from it (src/styles/look.js), and the phone app can read the same file, as it reads the others here.
//
// A colour is named after its job, not after its hue:
//   ground  what everything lies on              ink   what one reads, and full buttons
//   tint    a part that stands back a little     soft  what one reads second
//   line    between two things, only decoration  edge  the border of something one can use
//   sun     Agenity itself and where one is      red   only what needs this person: a question, or
//   sea     work that is going on                      something that went wrong and is theirs to do
//   good    it is as it should be                warn  it needs a look soon. Neither ever stands without a word or a sign (docs/adr/0064)
// red, sea and sun have a pale ground each (red-wash, ...), for a line that says one of them.
// tests/look.spec.ts measures every pair that carries words or a border (WCAG 2.2 AA), in every scheme.
//
// The person chooses one of several schemes under Appearance, on their own pages. Each has the same names, light and dark, and:
//   onSun   what is written on the sun             badge  how many things wait for this person
//   head    the head of a page. Where there is none it lies on the sun itself
//   wash    how much of the sun its pale ground has, in percent

const sun = {
  light: {
    ground: '#ffffff', ink: '#111111', soft: '#575757', line: '#dcdcdc', edge: '#767676', tint: '#f4f4f2',
    sun: '#ffd500', red: '#d0122a', sea: '#1f6f9c', good: '#1a7340', warn: '#855200',
  },
  dark: {
    ground: '#131313', ink: '#f3f3f3', soft: '#b5b5b5', line: '#383838', edge: '#808080', tint: '#1e1e1e',
    sun: '#f2c800', red: '#ff7079', sea: '#5fb2e0', good: '#5fd08a', warn: '#f3b84a',
  },
};
const ON_SUN = '#111111';
const BADGE = { ground: '#d0122a', ink: '#ffffff' };
export const SCHEMES = {
  ocean: { // blue on white, calm and cool
    light: {
      ground: '#ffffff', ink: '#10213a', soft: '#4c5d75', line: '#d8e1ec', edge: '#6c7d94', tint: '#f2f6fb',
      sun: '#1d5fd1', red: '#c4232b', sea: '#0b7560', good: '#1a7340', warn: '#8a5300',
    },
    dark: {
      ground: '#0d1522', ink: '#e9f0f9', soft: '#aab9cd', line: '#2a3950', edge: '#74869f', tint: '#162132',
      sun: '#7db0ff', red: '#ff8288', sea: '#4fd0ae', good: '#5fd08a', warn: '#f0b84f',
    },
    onSun: { light: '#ffffff', dark: '#0a1626' },
    head: { light: { ground: '#e4eefc', line: '#bcd0ee' }, dark: { ground: '#16294a', line: '#2c4672' } },
    badge: { light: { ground: '#c4232b', ink: '#ffffff' }, dark: { ground: '#ff8288', ink: '#0d1522' } },
    wash: 12,
  },
  forest: { // green on warm paper
    light: {
      ground: '#fdfcf8', ink: '#1b2b22', soft: '#55635a', line: '#dddccf', edge: '#737d74', tint: '#f4f3eb',
      sun: '#1e7048', red: '#b93a1e', sea: '#2a5cb8', good: '#1e6b3c', warn: '#855200',
    },
    dark: {
      ground: '#101814', ink: '#eaf1eb', soft: '#afbdb4', line: '#2d3a32', edge: '#778880', tint: '#1a241e',
      sun: '#6fd09b', red: '#ff8d72', sea: '#8fb6ff', good: '#86dba0', warn: '#f0bd5c',
    },
    onSun: { light: '#ffffff', dark: '#0c1a12' },
    head: { light: { ground: '#e2efe4', line: '#b9d3bf' }, dark: { ground: '#18362a', line: '#2d5541' } },
    badge: { light: { ground: '#b93a1e', ink: '#fdfcf8' }, dark: { ground: '#ff8d72', ink: '#101814' } },
    wash: 12,
  },
  clay: { // burnt clay on cream
    light: {
      ground: '#fcf9f4', ink: '#2e231c', soft: '#67594e', line: '#e3d9cb', edge: '#82736a', tint: '#f5efe6',
      sun: '#b5502c', red: '#9c0f5a', sea: '#22697a', good: '#3f6b1f', warn: '#805000',
    },
    dark: {
      ground: '#1b1613', ink: '#f5eee6', soft: '#c3b5a8', line: '#3d332b', edge: '#8d7d70', tint: '#27201b',
      sun: '#f0946c', red: '#ff86bd', sea: '#73bccb', good: '#a5cf7c', warn: '#f2c46a',
    },
    onSun: { light: '#ffffff', dark: '#24130b' },
    head: { light: { ground: '#f8e3d8', line: '#e5bfae' }, dark: { ground: '#452719', line: '#6b412d' } },
    badge: { light: { ground: '#9c0f5a', ink: '#fcf9f4' }, dark: { ground: '#ff86bd', ink: '#1b1613' } },
    wash: 12,
  },
  violet: { // violet on white
    light: {
      ground: '#ffffff', ink: '#211a35', soft: '#5c5473', line: '#e1dcee', edge: '#7c7493', tint: '#f6f4fb',
      sun: '#6a3fd0', red: '#c81e4a', sea: '#0f6f8f', good: '#1a7340', warn: '#8a5300',
    },
    dark: {
      ground: '#14111d', ink: '#f0edf8', soft: '#b9b1cc', line: '#342d47', edge: '#857b9e', tint: '#1f1a2c',
      sun: '#b79cff', red: '#ff7d93', sea: '#4fd0b5', good: '#6fd896', warn: '#f0b95a',
    },
    onSun: { light: '#ffffff', dark: '#180f30' },
    head: { light: { ground: '#ece5fd', line: '#cdbff2' }, dark: { ground: '#2e2153', line: '#4b397d' } },
    badge: { light: { ground: '#c81e4a', ink: '#ffffff' }, dark: { ground: '#ff7d93', ink: '#14111d' } },
    wash: 12,
  },
  graphite: { // greys, and colour only where the person is needed or work goes on
    light: {
      ground: '#ffffff', ink: '#1d1f23', soft: '#5b5f67', line: '#dfe0e3', edge: '#777b84', tint: '#f5f5f6',
      sun: '#3c414b', red: '#c62828', sea: '#1f6f9c', good: '#1a7340', warn: '#8a5300',
    },
    dark: {
      ground: '#151618', ink: '#eeeff1', soft: '#b3b6bd', line: '#35373c', edge: '#81858e', tint: '#1f2023',
      sun: '#d3d6dc', red: '#ff7b78', sea: '#5fb2e0', good: '#6fd08f', warn: '#efb956',
    },
    onSun: { light: '#ffffff', dark: '#17181b' },
    head: { light: { ground: '#eeeff1', line: '#d5d7db' }, dark: { ground: '#25272b', line: '#3c3f45' } },
    badge: { light: { ground: '#c62828', ink: '#ffffff' }, dark: { ground: '#ff7b78', ink: '#151618' } },
    wash: 12,
  },
  sun: { // yellow and black
    ...sun, onSun: { light: ON_SUN, dark: ON_SUN }, badge: { light: BADGE, dark: BADGE }, wash: 24,
  },
};
/** The scheme of who has chosen none. */
export const SCHEME = 'ocean';
/** Its colours, light and dark. */
export const LOOKS = { light: SCHEMES[SCHEME].light, dark: SCHEMES[SCHEME].dark };
// The names of up to eight agents, each to be told from the others, as text on ground and on tint of every scheme (lib/agentIdentity.js).
export const NAMES = {
  light: { orange: '#8a5600', sky: '#0a6896', green: '#0a6b4c', yellow: '#6a5f00', blue: '#1d5ba6', vermillion: '#a8380f', purple: '#8f3a6b', grey: '#565656' },
  dark: { orange: '#e69f00', sky: '#56b4e9', green: '#2fbf8f', yellow: '#f0e442', blue: '#4f9dd9', vermillion: '#e8694a', purple: '#cc79a7', grey: '#9a9a9a' },
};

/** The colours of a part that lies on ink (a question to the person), on the sun (the head of a page) or in the night (the conversation aloud, dark in both looks). What
 * stands on it uses the same names. */
export function on(surface, look, scheme = SCHEME) {
  const all = SCHEMES[scheme], here = all[look], other = all[look === 'light' ? 'dark' : 'light'];
  if (surface === 'ink') return { ...other, ground: here.ink, ink: here.ground };
  if (surface === 'night') return all.dark;
  if (surface === 'sun' && all.head) return { ...here, ...all.head[look], tint: all.head[look].ground };
  if (surface === 'sun') return { ground: here.sun, ink: ON_SUN, soft: '#333333', line: '#b99900', edge: ON_SUN, tint: here.sun, sun: '#ffffff', red: '#a30018', sea: '#174f70', good: '#0b4f26', warn: '#5a3600' };
  return here;
}

/** What is written on the sun there: a question lies on ink, and has the sun of the other look. */
export function onSunOf(surface, look, scheme = SCHEME) {
  return SCHEMES[scheme].onSun[surface === 'ink' ? (look === 'light' ? 'dark' : 'light') : surface === 'night' ? 'dark' : look];
}

// Sizes are pixels at the usual size of letters. The page turns them into rem, so whoever has set larger letters in the browser gets larger ones.
export const LETTERS = {
  family: 'Archivo',
  weight: { text: 400, strong: 600, head: 800 },
  size: { tiny: 13, small: 14, text: 16, name: 17, title: 23, head: [25, 30], display: [31, 46] },
  line: { text: 1.45, head: 1.1 },
};
export const SPACE = { 1: 4, 2: 8, 3: 12, 4: 18, 5: 28, 6: 40, 7: 56, 8: 76 };
// How round a corner is: of what one taps, of what holds something, and of what is a pill or a circle.
export const ROUND = { 'round-s': 8, round: 12, 'round-full': 999 };
// A finger needs 44 pixels; in the row at the head of a page, where the hand holds a mouse, 34 are enough (docs/adr/0074).
export const SIZE = { tap: 44, mouse: 34, stroke: 2, ring: 3, side: 18, sideWide: 28, rail: 236, talk: 372, sheet: 640, page: 1180, own: 860, beside: 460 };
// From these widths on there are two columns, the names at the left, and the conversation beside everything.
export const WIDE = { two: 760, rail: 960, beside: 1100, talk: 1240 };
export const MOTION = { quick: 120, slow: 220, ease: 'cubic-bezier(0.2, 0.8, 0.2, 1)' };
