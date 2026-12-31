// How a person wants to talk in this browser. The devices stand in devices.js.
import words from "../words/voice.js";

const get = (key) => { try { return localStorage.getItem(key) || ""; } catch { return ""; } };
const put = (key, value) => { try { if (value) localStorage.setItem(key, value); else localStorage.removeItem(key); } catch {} };

const base = (language) => (language || "").split(/[-_]/)[0].toLowerCase();

// What most browsers and voices know. The browser's own languages come before them.
const SPOKEN = ["ar-SA", "zh-CN", "nl-NL", "en-GB", "en-US", "fr-FR", "de-DE", "el-GR", "hi-IN", "id-ID", "it-IT", "ja-JP", "ko-KR", "pl-PL",
  "pt-BR", "pt-PT", "ru-RU", "es-ES", "es-MX", "sv-SE", "th-TH", "tr-TR", "uk-UA", "ur-PK", "vi-VN"];

/** The languages to choose from, and the one that a person speaks here: their choice, else the first of the browser. */
export function spokenLanguage() {
  const said = [...new Set(navigator.languages || [navigator.language])].filter(Boolean), last = get("ws-voice-language");
  const own = said.filter((l) => l !== base(l) || !said.some((o) => o !== l && base(o) === l)); // "tr" beside "tr-TR" is the same
  const all = [...own, ...SPOKEN.filter((l) => !own.includes(l) && !own.includes(base(l)))];
  return { all, now: all.find((l) => l === last) ?? all.find((l) => last && base(l) === base(last)) ?? all[0] };
}
export const takeLanguage = (language) => put("ws-voice-language", language);
/** Its name, with the country only where the list has the language of several. */
export function languageName(language, all = []) {
  const several = all.filter((l) => base(l) === base(language)).length > 1;
  try { return new Intl.DisplayNames(["en"], { type: "language" }).of(several ? language : base(language)); } catch { return language; }
}

/** The person holds a button or the space bar while they speak. */
export const holds = () => get("ws-voice-hold") === "1";
export const takeHold = (on) => put("ws-voice-hold", on ? "1" : "");

export const SPEEDS = [0.8, 1, 1.25, 1.5].map((n) => [n, words.rows.speeds[n]]);
export const speed = () => SPEEDS.find(([n]) => String(n) === get("ws-voice-speed"))?.[0] ?? 1;
export const takeSpeed = (n) => put("ws-voice-speed", n === 1 ? "" : String(n));

// A style is one of the voices of who reads out. The browser has other ones for each language.
const styleOf = (reader, language) => "ws-voice-style:" + (reader || `browser:${base(language)}`);
export const style = (reader, language) => get(styleOf(reader, language));
export const takeStyle = (reader, language, voice) => put(styleOf(reader, language), voice);
/** The voices of this browser for a language. A browser may know them only after a moment (voiceschanged). */
export const browserVoices = (language) => (globalThis.speechSynthesis?.getVoices?.() ?? []).filter((v) => base(v.lang) === base(language));

/** What a voice says to show itself: for another language than English the name of the language in it. */
export function sample(language) {
  if (base(language) === "en") return "Hello. This is how I sound.";
  try { return new Intl.DisplayNames([language], { type: "language" }).of(base(language)); } catch { return "Hello."; }
}
