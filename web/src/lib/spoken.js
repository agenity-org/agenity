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
