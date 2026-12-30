/** What a voice says of a text: no signs of Markdown, no code, no address, in pieces of a sentence. */
export function spoken(text) {
  return (text || "")
    .replace(/```[\s\S]*?(```|$)/g, "\n(Here is code.)\n")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/https?:\/\/\S+/g, "(a link)")
    .replace(/^\s*(#+|[-*+]|>)\s+/gm, "")
    .replace(/[`*]/g, "")
    .replace(/\||(^|\s)_+|_+(?=\s|$)/g, " ")
    .split(/\n+|(?<=[.!?…:])\s+/)
    .map((s) => s.replace(/\s+/g, " ").trim())
    .filter((s) => /[\p{L}\p{N}]/u.test(s));
}

const EARLY = 80, MOST = 120; // letters of the first piece and of any other
const PAUSES = /[,;:\u2013\u2014\u060c\u061b](?=\s)|[\uff0c\u3001\uff1b]/g; // also the Arabic and the Chinese ones

/**
 * Cuts long sentences where one breathes: many services send a piece only when all of it is there. The first one is
 * short if it can be, because the person waits for it. While it is heard the next one is made.
 */
export function breaths(pieces) {
  const all = [];
  const pause = (text, most) => [...text.slice(0, most + 1).matchAll(PAUSES)].map((m) => m.index + 1).filter((at) => at > 20 && at <= most).at(-1);
  for (let text of pieces) {
    for (;;) {
      const at = (!all.length && text.length > EARLY && pause(text, EARLY)) || (text.length > MOST && (pause(text, MOST) || text.lastIndexOf(" ", MOST) + 1 || MOST));
      if (!at) break;
      all.push(text.slice(0, at).trim());
      text = text.slice(at).trim();
    }
    if (text) all.push(text);
  }
  return all;
}

/**
 * The voice of an agent who speaks beside Agenity itself: always the same one for the same agent,
 * and not the chosen one, which is that of Agenity. The names of voices begin with their language.
 */
export function voiceOf(by, all, chosen) {
  const own = chosen || all[0] || "", others = all.filter((v) => v !== own && v[0] === own[0]);
  return by && others.length ? others[[...by].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 0) % others.length] : chosen;
}
