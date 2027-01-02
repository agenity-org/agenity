// What the page Library makes of the answers of the daemon (docs/adr/0036): no element of the page in here.

/** The address of a question about a project: '' for what there is, or search, open, related. */
export function about(team, part = '', asked = {}) {
  const q = new URLSearchParams(Object.entries(asked).filter(([, v]) => v !== '' && v != null)).toString();
  return `/teams/${encodeURIComponent(team)}/memory${part && '/' + part}${q && '?' + q}`;
}

/** An address without the version and the place in it: the thing itself. */
export const thing = (id) => id.replace(/[@#].*$/, '');

/** Whether there is something to open: a name of a company and a term stand in texts, and are none. */
export const opens = ({ id }) => !/^(?:name|term):/.test(id);

/** What it is called: a ticket has its number before its title. */
export function called({ id, kind, title }) {
  const number = /^(?:ticket|change):(\d+)/.exec(id)?.[1];
  return number && ['ticket', 'change'].includes(kind) && title !== `#${number}` ? `#${number} ${title}` : title;
}

/** The hits, those of one source together, in their order. */
export function bySource(hits) {
  const all = new Map();
  for (const h of hits) all.set(thing(h.id), [...(all.get(thing(h.id)) || []), h]);
  return [...all.values()];
}

// The signs of Markdown that would only disturb in a few lines of it. No word goes away.
const signs = (s) => s
  .replace(/\*\*|`/g, '')
  .replace(/\[([^\][]*)\]\([^)\s]*\)/g, '$1') // a link is its words
  .replace(/^[ \t]*\|?[ \t:|-]*-{3,}[ \t:|-]*$\n?/gm, '') // the line under the head of a table
  .replace(/^[ \t]{0,3}(#{1,6}[ \t]+|>[ \t]?)/gm, '')
  .replace(/^[ \t]*\|[ \t]*|[ \t]*\|[ \t]*$/gm, '').replace(/[ \t]\|[ \t]/g, ' · ');

/** What a source holds and is read, by its kinds in their order, and what it holds that nobody can read here, the most first. count: as the daemon says it. */
export const countsOf = (count) => ['decision', 'lesson', 'rule', 'text', 'ticket', 'change', 'commit', 'code'].filter((k) => count[k]);
export const unreadOf = (count) => Object.keys(count).filter((k) => k.startsWith('unread:') && count[k]).sort((a, b) => count[b] - count[a]);
/** A database that only helps: one that does not answer leaves nothing out of an answer. */
export const helps = (s) => s.source === 'meaning' || s.source === 'relations';
/** The sign of a file in a list, by its kind. */
export const signOf = (kind) => ({ decision: 'approve', lesson: 'info', rule: 'role' })[kind] || 'text';
/** Where a file lies in the repository, '' for what is none. */
export const pathOf = (id) => /^file:([^@#]+)/.exec(id)?.[1] ?? '';

/** The pieces of a passage as one reads them, with those that were asked for marked. Its headings stand above it already. */
export function pieces(hit) {
  const [begins, ends] = ['\uE000', '\uE001']; // no text has these: the signs are found across the pieces
  const all = hit.parts?.length ? hit.parts : [{ text: hit.text }];
  let text = all.map((p) => (p.hit ? begins + p.text + ends : p.text)).join('');
  for (let below; (below = text.replace(/^\s*#{1,6}[ \t][^\n]*\n\s*/, '')) !== text && below.trim(); ) text = below;
  text = signs(text).replace(/\n\s*\n/g, '\n');
  return text.split(begins).flatMap((t, i) => {
    if (!i) return [{ text: t }];
    const [marked, rest = ''] = t.split(ends);
    return [{ text: marked, hit: true }, { text: rest }];
  }).filter((p) => p.text);
}

/**
 * What stands around the one in the middle, above it and below it: each thing once, with the first and heaviest line to
 * it. A title that is the sentence itself is said once.
 */
export function boxes({ up, down }) {
  const seen = new Set();
  const once = (lines, end) => lines.flatMap((l) => {
    const other = l[end], quote = signs(l.quote).trim();
    if (seen.has(thing(other.id))) return [];
    seen.add(thing(other.id));
    return [{ ...other, relation: l.kind, quote: quote === signs(other.title).trim() ? '' : quote }];
  });
  return { up: once(up, 'to'), down: once(down, 'from') };
}

/**
 * The lines of the map: from the middle box to each of the others. Where the boxes stand side by side it is a curve
 * from edge to edge, where they stand one below the other a rail at the side leads to them, so that no line goes
 * through a box that it does not mean. Boxes are { x, y, w, h }.
 */
export function lines(middle, others, stacked, right = false) {
  const n = (v) => Math.round(v * 10) / 10;
  const mid = middle.x + middle.w / 2;
  return others.map((b) => {
    if (stacked) {
      const edge = right ? middle.x + middle.w : middle.x, out = right ? 12 : -12, rail = edge + out;
      const from = middle.y + middle.h / 2, to = b.y + b.h / 2, r = Math.min(8, Math.abs(to - from) / 2) * (to > from ? 1 : -1);
      return `M${n(edge)} ${n(from)}H${n(rail - out / 1.5)}Q${n(rail)} ${n(from)} ${n(rail)} ${n(from + r)}V${n(to - r)}Q${n(rail)} ${n(to)} ${n(rail - out / 1.5)} ${n(to)}H${n(right ? b.x + b.w : b.x)}`;
    }
    const above = b.y < middle.y, y1 = above ? b.y + b.h : b.y, y2 = above ? middle.y : middle.y + middle.h, x = b.x + b.w / 2, half = (y1 + y2) / 2;
    return `M${n(x)} ${n(y1)}C${n(x)} ${n(half)} ${n(mid)} ${n(half)} ${n(mid)} ${n(y2)}`;
  });
}

/** The lines of a place: "L10-L40" are [10, 40], null when it names none. */
export function rows(place) {
  const m = /^L(\d+)(?:-L?(\d+))?$/.exec(place || '');
  return m && [Number(m[1]), Number(m[2] || m[1])];
}

/** A text cut into what stands before the place, the place itself, and what comes after it. */
export function around(opened) {
  const at = rows(opened.place), all = (opened.text || '').split('\n');
  if (!at || !opened.from) return [opened.text || '', '', ''];
  const a = Math.max(0, at[0] - opened.from), b = Math.max(a, at[1] - opened.from + 1);
  return a >= all.length ? [opened.text, '', ''] : [all.slice(0, a), all.slice(a, b), all.slice(b)].map((l) => l.join('\n'));
}

/** When: how long ago for the last hours, and then the day. */
export function when(at, now, lang) {
  const t = +new Date(at), past = (now - t) / 60_000;
  if (!t || Number.isNaN(t)) return '';
  const ago = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' });
  if (past < 60) return ago.format(-Math.max(0, Math.round(past)), 'minute');
  if (past < 60 * 24) return ago.format(-Math.round(past / 60), 'hour');
  return new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'short', year: new Date(t).getFullYear() === new Date(now).getFullYear() ? undefined : 'numeric' }).format(t);
}

/** The time in the place of a comment: "comment-20261230T141502". */
export function said(place) {
  const m = /^comment-(\d{4})(\d\d)(\d\d)T(\d\d)(\d\d)(\d\d)$/.exec(place || '');
  return m && `${m[1]}-${m[2]}-${m[3]}T${m[4]}:${m[5]}:${m[6]}Z`;
}

/** The server behind a link, '' where there is none. */
export function server(url) {
  try { return new URL(url).hostname; } catch { return ''; }
}
