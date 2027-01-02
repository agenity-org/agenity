// How it stands with what the Library has from elsewhere, in words: the folders that a person has connected (docs/adr/0050, 0086), the two databases
// that can help (0061) and the pages that are pictures (0044). The page and the phone app read this file. How a screen says a time and a number comes
// along: clock(at) the time of a moment that is near, when(at) how long ago, say(n) a number.
import library from '../words/library.js';
import t from '../words/sources.js';

/** Whether it is a service that opens with an account kept for it (docs/adr/0086), and not one at which each person signs in for what is theirs (0050, 0097). */
export const isGiven = (c) => c.kind === 'connector';
/** The name of the service where it lies. */
export const lies = (c) => (isGiven(c) ? c.account : c.at);

export const rests = (c) => c.state === 'resting'; // no sign-in helps
export const shut = (c) => ['off', 'account'].includes(c.state); // it is put right where the connector stands
export const out = (c) => ['signed_out', 'admin', 'refused', 'registration'].includes(c.state); // only a sign-in helps
/** How a connection is, in a sentence, '' where there is nothing to say. */
export const connection = (c, { clock, when }) => (isGiven(c) && rests(c) ? t.restsGiven : c.state ? (t.state[c.state] || t.state.silent)(clock(c.until), lies(c)) : !c.places.length && !c.beside ? t.fresh : c.reads ? t.reads : c.read ? t.fine(when(c.read)) : '');
/** What lies in a folder, and how far it is read. */
export const place = (p, { say }) => (p.new && !p.state ? t.first(p.files, say(p.files), say(p.files - p.unread)) : t.holds(p.files, say(p.files), p.unread, say(p.unread)));
/** What a folder waits for. */
export const stops = (c, p, { say }) => (p.state === 'many' ? t.place.many(say(p.goes), say(p.of)) : p.state === 'gone' ? t.place.gone(lies(c)) : t.place[p.state]);

/** The two databases, in their order. */
export const STORES = ['relations', 'meaning'];
/** How it stands with one of them. s: what the daemon says of it, nothing where it is not connected. */
export function store(s, what, { say, when }) {
  const t = library.stores;
  if (!s) return t.none[what];
  if (s.state === 'off') return t.off;
  if (s.why) return t.wrong(s.why);
  if (s.state === 'filling') return t.fills(s.waits || 0, say(s.waits || 0)) + t.until[what];
  if (s.state === 'silent') return `${t.silent(s.since ? when(s.since) : '')}${t.until[what]} ${t.later}`;
  return t.connected;
}

export const mega = (bytes, say) => say(Math.round(bytes / 1e6));
/** Why pages that are pictures are not read yet. */
export function scansWait(scans, { say }) {
  const t = library.scans;
  return scans.nobody ? t.nobody(scans.nobody) : !scans.here && !scans.size ? t.never : !scans.here ? t.needs(mega(scans.size, say)) : scans.tight ? t.tight : t.reads(scans.by);
}
