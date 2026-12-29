// A conversation aloud: with the voice that a person chose (speech.js), else with what the browser
// itself can do. Then nothing of the sound passes through Agenity.
import { canHearChosen, chosen } from "./devices.js";
import { canRecord, listenHere, lookAt, mayPlay, notices, playHere } from "./speech.js";
import { browserVoices, speed, style } from "./talk.js";

const Listener = () => globalThis.SpeechRecognition || globalThis.webkitSpeechRecognition;

/** What a person has to know about who turns their speech into text. */
export const listenerSays = (name) => name ? `${name} turns your speech into text.` : "Your browser turns your speech into text. Chrome, for example, sends the sound to Google for that.";

/** What this browser can do itself. */
export const browserCan = () => ({ listens: !!Listener(), reads: !!globalThis.speechSynthesis });

const PAUSE = 1400; // so long nobody speaks, then a sentence is finished
const SOON = [1000, 600]; // the same in a live conversation, and when the browser is sure of the words
const QUIET = 60000; // so long nobody speaks, then it does not listen any more
const LAST = 2000; // so long the last words may take after the end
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
 * onMicrophone gets the name of the microphone and onLevel how loud it is there, 0 to 1, in a
 * browser that lets the page open it at the same time. whole: a pause ends no sentence, only
 * finish() does, as in listenHere. live: a shorter pause does.
 */
function listenBrowser({ language, whole = false, live = false, onWords, onSaid, onQuiet, onTrouble, onMicrophone, onLevel }) {
  let over = false, ear, pause, before = "", now = "", early = 0;
  let closing = null; // what comes after the last words, once finish() was called
  let track = null, blind = null; // blind lets go of the microphone that the page itself has opened
  const sees = canRecord() && canHearChosen();
  const silent = () => { const all = whole ? words() : ""; end(); if (all) onSaid(all); onQuiet(); };
  let quiet = setTimeout(silent, QUIET);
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
    over = true; clearTimeout(pause); clearTimeout(quiet); stopEar(); blind?.();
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
      clearTimeout(quiet); quiet = setTimeout(silent, QUIET);
      clearTimeout(pause);
      if (!whole && !closing) pause = setTimeout(said, live ? SOON[[...e.results].every((r) => r.isFinal) ? 1 : 0] : PAUSE);
    };
    me.onerror = (e) => { if (ear === me && WHY[e.error]) end(WHY[e.error]); };
    // A browser ends by itself after a silence. The sentence goes on in the next one.
    me.onend = () => {
      if (ear !== me) return;
      if (closing) return closing();
      before = words(); now = "";
      early = Date.now() - at < EARLY ? early + 1 : 0;
      if (early > 4) return end("The browser has stopped listening. Try again.");
      begin();
    };
    // Only now, so that the person is asked for the microphone once.
    me.onaudiostart = () => { if (ear === me && sees) blind ??= lookAt({ onMicrophone, onLevel }); };
    try { if (track) me.start(track); else me.start(); } catch { end("The browser has stopped listening. Try again."); }
  }
  if (sees && chosen("audioinput").id) blind = lookAt({ onMicrophone, onLevel, onTrouble: end, onStream: (t) => { track = t; if (!over) begin(); } });
  else begin(); // in the click: some browsers listen only then
  return Object.assign(() => end(), { finish: () => new Promise((done) => {
    if (over) return done();
    clearTimeout(pause);
    closing = () => {
      const all = words();
      before = now = ""; closing = () => {};
      end();
      if (all) onSaid(all);
      done();
    };
    if (!ear) return closing();
    setTimeout(() => closing(), LAST);
    try { ear.stop(); } catch { closing(); } // it still says the last words, and ends
  }) });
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

/**
 * The voice of an agent who speaks beside Agenity itself: always the same one for the same agent,
 * and not the chosen one, which is that of Agenity. The names of voices begin with their language.
 */
function voiceOf(by, all, chosen) {
  const own = chosen || all[0] || "", others = all.filter((v) => v !== own && v[0] === own[0]);
  return by && others.length ? others[[...by].reduce((n, c) => (n * 31 + c.charCodeAt(0)) >>> 0, 0) % others.length] : chosen;
}
const DEEPER = 0.8; // so another agent sounds in a browser: some of its voices are jokes, so none is picked

/** Reads the pieces of a text out. done comes when it has ended, also in a browser that never says so. */
function readPieces(pieces, language, by = "") {
  const synth = globalThis.speechSynthesis, rate = speed(), chosen = style("", language);
  const voice = chosen && browserVoices(language).find((v) => v.name === chosen);
  let over = !synth, next = () => {};
  const done = (async () => {
    for (const piece of pieces) {
      if (over) return;
      await new Promise((resolve) => {
        const u = new SpeechSynthesisUtterance(piece);
        if (language) u.lang = language;
        if (voice) { u.voice = voice; u.lang = voice.lang; }
        u.rate = rate;
        if (by) u.pitch = DEEPER;
        let timer = setTimeout(resolve, START);
        u.onstart = () => { clearTimeout(timer); timer = setTimeout(resolve, START + piece.length * LETTER / rate); };
        u.onend = u.onerror = next = () => { clearTimeout(timer); resolve(); };
        synth.speak(u);
      });
      if (!over) synth.cancel(); // what never began must not come later
    }
  })();
  return { done, stop: () => { over = true; synth?.cancel(); next(); } };
}

const REST = 60000; // so long a service that did not answer is left alone

const BROWSER = { name: "", languages: [], voices: [], state: "ready", reason: "" };
const DOES = { listen: "listens", speak: "reads" };
const told = new Set(); // why the browser takes over, which a person hears once in a conversation
const rests = new Map(); // the name of a voice that did not answer: until then it is left alone

/**
 * The ways of this page to listen and to read, with the answer of askService() or null. The
 * browser helps where the chosen voice does not know the language, and when it does not answer.
 * anew: one that did not answer is asked again at once.
 */
export function waysOf(now, anew = false) {
  if (anew) rests.clear();
  const who = { listen: { ...BROWSER, ...now?.listen }, speak: { ...BROWSER, ...now?.speak } };
  const knows = (half, language) => !who[half].languages.length || who[half].languages.includes((language || "").split("-")[0].toLowerCase());
  const uses = (half, language) => !!who[half].name && who[half].state === "ready" && knows(half, language) && Date.now() >= (rests.get(who[half].name) ?? 0);
  const hears = (language) => uses("listen", language) && canRecord();
  /** Tells why the browser takes over, unless that is the usual thing for this language. */
  function tell(half, language, onNote, more = "") {
    const { name, state } = who[half];
    if (!name || state === "off" || !knows(half, language)) return;
    const why = state === "starting" ? "is still starting" : state === "failed" ? "does not work" : rests.has(name) ? "does not answer" : "";
    if (!why || told.has(name + why)) return;
    told.add(name + why);
    onNote(`${name} ${why}, so your browser ${DOES[half]} ${state === "starting" ? "meanwhile" : "now"}.${more}`);
  }
  return {
    who,
    canListen: (language) => who.listen.state !== "off" && (hears(language) || !!Listener()),
    canRead: (language) => who.speak.state !== "off" && (uses("speak", language) || !!globalThis.speechSynthesis),
    /** Who turns speech into text, "" when the browser does it. */
    hears: (language) => (hears(language) ? who.listen.name : ""),
    /** Who reads out, "" when the browser does it. */
    reads: (language) => (uses("speak", language) ? who.speak.name : ""),
    /** What a person switched off. */
    off: { listen: who.listen.state === "off", read: who.speak.state === "off" },
    /** One of them is starting, so it is worth asking again. */
    waits: [who.listen, who.speak].some((h) => h.state === "starting"),
    /** Begins a conversation, and lets this page make a sound in it. Call it in a click. */
    ready() { told.clear(); mayRead(); mayPlay(); },
    /**
     * As listenBrowser and listenHere. onListener gets who turns the speech into text, "" for
     * the browser, and onNote what a person has to know when that changes.
     */
    listen(o) {
      const { name } = who.listen;
      const gone = () => o.onTrouble(`${name || "The voice"} does not answer. Try again in a moment.`);
      if (!hears(o.language)) {
        if (Listener()) { o.onListener(""); tell("listen", o.language, o.onNote); return listenBrowser(o); }
        queueMicrotask(gone);
        return Object.assign(() => {}, { finish: async () => {} });
      }
      o.onListener(name);
      let finished = false; // the person has let go: nobody listens any more, whatever happens
      let stop = listenHere({ ...o, onGone: () => {
        rests.set(name, Date.now() + REST);
        if (!Listener()) return gone();
        o.onListener("");
        tell("listen", o.language, o.onNote, " Please say that again.");
        if (!finished) stop = listenBrowser(o);
      } });
      return Object.assign(() => stop(), { finish: () => { finished = true; return stop.finish(); } });
    },
    /** Calls onVoice once when somebody speaks while this page reads out. Not every browser can. */
    notices: (onVoice) => (canRecord() && canHearChosen() ? notices(onVoice) : () => {}),
    /**
     * Reads a text out: done comes at its end, stop ends it at once. onNote is that of listen. by is
     * the name of an agent who speaks beside Agenity itself, and has a voice of its own.
     */
    read(text, language, onNote = () => {}, by = "") {
      const pieces = spoken(text);
      if (!uses("speak", language)) { tell("speak", language, onNote); return readPieces(pieces, language, by); }
      const some = voiceOf(by, who.speak.voices, style(who.speak.name, language));
      let now = playHere(pieces, { voice: who.speak.voices.includes(some) ? some : "", speed: speed() }), over = false;
      const done = now.done.then((left) => {
        if (over || !left.length) return;
        rests.set(who.speak.name, Date.now() + REST);
        tell("speak", language, onNote);
        now = readPieces(left, language, by);
        return now.done;
      });
      return { done, stop: () => { over = true; now.stop(); } };
    },
  };
}

// Safari lets a page speak only after a sound in a click.
function mayRead() {
  try { globalThis.speechSynthesis?.speak(new SpeechSynthesisUtterance("")); } catch {}
}

