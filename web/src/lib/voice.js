// A conversation aloud with what the browser itself can do: it writes down what a person
// says and reads out what an agent answers. Nothing of the sound passes through Agenity.

const Listener = () => globalThis.SpeechRecognition || globalThis.webkitSpeechRecognition;
export const canListen = () => !!Listener();
export const canRead = () => !!globalThis.speechSynthesis;

/** Whoever begins by speaking goes on aloud in Talk. */
export const aloud = { wanted: false };

/** The language that a person speaks here: what they chose last, else the one of the browser. */
export function spokenLanguage() {
  const all = [...new Set(navigator.languages || [navigator.language])];
  let last = "";
  try { last = localStorage.getItem("ws-voice-language") || ""; } catch {}
  return { all, now: all.includes(last) ? last : all[0] || "" };
}

const PAUSE = 1400; // so long nobody speaks, then a sentence is finished
const QUIET = 60000; // so long nobody speaks, then it does not listen any more
const EARLY = 1000; // a browser that ends sooner after its start does not listen
const START = 3000; // so long a voice may take to begin
const LETTER = 150; // slower than any voice speaks

const WHY = {
  "not-allowed": "The browser may not use the microphone. Allow it in the address bar, then try again.",
  "service-not-allowed": "This browser does not turn speech into text here. Try Chrome, Edge or Safari.",
  "language-not-supported": "This browser does not understand the chosen language.",
  "audio-capture": "There is no microphone.",
  network: "The browser cannot reach the service that turns speech into text.",
};

// Phones and tablets repeat words when one recording goes on over several sentences.
const oneByOne = () => navigator.maxTouchPoints > 1 && /Android|iPhone|iPad|Macintosh/.test(navigator.userAgent);

/** The words of the results. Some browsers say a result again, longer: then the longer one counts. */
function together(results) {
  const all = [];
  for (const r of results) {
    const words = r[0].transcript.trim(), last = all.at(-1);
    if (last && words.toLowerCase().startsWith(last.toLowerCase())) all.pop();
    if (words) all.push(words);
  }
  return all.join(" ");
}

/**
 * Listens until the returned function is called. onWords gets the words of the sentence while
 * somebody speaks it, onSaid the whole sentence after a pause, onQuiet comes when nobody has
 * spoken for a minute, onTrouble says why it cannot listen. After the last two it is over.
 */
export function listen({ language, onWords, onSaid, onQuiet, onTrouble }) {
  let over = false, ear, pause, before = "", now = "", early = 0;
  let quiet = setTimeout(() => { end(); onQuiet(); }, QUIET);
  const words = () => `${before} ${now}`.replace(/\s+/g, " ").trim();
  const said = () => {
    const all = words();
    before = now = "";
    // What the browser still has of this sentence must not come again with the next one.
    if (all) { stopEar(); onSaid(all); if (!over) begin(); }
  };
  const stopEar = () => { const e = ear; ear = null; try { e?.abort(); } catch {} };
  const end = (why) => {
    if (over) return;
    over = true; clearTimeout(pause); clearTimeout(quiet); stopEar();
    if (why) onTrouble(why);
  };
  function begin() {
    const me = new (Listener())(), at = Date.now();
    ear = me;
    me.interimResults = true;
    me.continuous = !oneByOne();
    if (language) me.lang = language;
    me.onresult = (e) => {
      if (ear !== me) return;
      now = together(e.results);
      if (!words()) return;
      onWords(words());
      clearTimeout(quiet); quiet = setTimeout(() => { end(); onQuiet(); }, QUIET);
      clearTimeout(pause); pause = setTimeout(said, PAUSE);
    };
    me.onerror = (e) => { if (ear === me && WHY[e.error]) end(WHY[e.error]); };
    // A browser ends by itself after a silence. The sentence goes on in the next one.
    me.onend = () => {
      if (ear !== me) return;
      before = words(); now = "";
      early = Date.now() - at < EARLY ? early + 1 : 0;
      if (early > 4) return end("The browser has stopped listening. Try again.");
      begin();
    };
    try { me.start(); } catch { end("The browser has stopped listening. Try again."); }
  }
  begin();
  return () => end();
}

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

/** Reads a text out. done comes when it has ended, also in a browser that never says so. */
export function read(text, language) {
  const synth = globalThis.speechSynthesis;
  let over = !synth, next = () => {};
  const done = (async () => {
    for (const piece of spoken(text)) {
      if (over) return;
      await new Promise((resolve) => {
        const u = new SpeechSynthesisUtterance(piece);
        if (language) u.lang = language;
        let timer = setTimeout(resolve, START);
        u.onstart = () => { clearTimeout(timer); timer = setTimeout(resolve, START + piece.length * LETTER); };
        u.onend = u.onerror = next = () => { clearTimeout(timer); resolve(); };
        synth.speak(u);
      });
      if (!over) synth.cancel(); // what never began must not come later
    }
  })();
  return { done, stop: () => { over = true; synth?.cancel(); next(); } };
}

/** Lets this page speak later: Safari allows it only after a sound in a click. */
export function mayRead() {
  try { globalThis.speechSynthesis?.speak(new SpeechSynthesisUtterance("")); } catch {}
}

