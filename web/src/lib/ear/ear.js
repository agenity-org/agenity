// Listening in this browser itself, without a service: worker.js turns the sound into words, on the
// normal processor. The files of its model come from the daemon, which fetches each of them once
// (internal/runtime/voice_files.go), and this browser keeps them. See docs/adr/0025.
import { NO_ANSWER } from "../answer.js";

const FILES = "/api/v1/speech/files/";
const KEPT = "agenity-ear";
const IDLE = 5 * 60000; // so long the model stays in the memory when nobody listens with it
const CANNOT = "This browser cannot do that by itself. A newer one can.";

/** What a language needs of these files, or null when none of them is for it. */
function needed(files, language) {
  const l = (language || "").split("-")[0].toLowerCase();
  const model = files.find((f) => f.languages?.includes(l)), voices = files.find((f) => !f.languages?.length);
  return model && voices ? { language: l, model, voices } : null;
}
const kept = () => Promise.resolve(globalThis.caches?.open(KEPT)).catch(() => undefined);

async function take({ sha256 }) {
  const store = await kept(), had = await store?.match(FILES + sha256).catch(() => undefined);
  if (had) return had.arrayBuffer();
  const r = await fetch(FILES + sha256, { cache: store ? "no-store" : "default" }).catch(() => null); // once is enough
  if (!r?.ok) throw new Error((await r?.json().catch(() => null))?.error || NO_ANSWER);
  const copy = r.clone(), bytes = await r.arrayBuffer().catch(() => { throw new Error(NO_ANSWER); });
  await store?.put(FILES + sha256, copy).catch(() => {}); // no room: it comes from the daemon again
  return bytes;
}

/** How many MB this browser still has to fetch before it can listen in a language. */
export async function lacks(files, language) {
  const need = needed(files, language), store = await kept();
  if (!need) return 0;
  const missing = await Promise.all([need.model, need.voices].map(async (f) => ((await store?.match(FILES + f.sha256).catch(() => undefined)) ? 0 : f.bytes)));
  return Math.round(missing.reduce((a, b) => a + b) / 1e6);
}

/**
 * Fetches what a language needs, forgets the files of older models, and looks whether this browser
 * can listen with it. It fails with a sentence for a person.
 */
export async function bring(files, language) {
  const need = needed(files, language), store = await kept();
  for (const old of (await store?.keys().catch(() => [])) ?? []) if (!files.some((f) => old.url.endsWith(f.sha256))) store.delete(old);
  if (!need) return;
  await Promise.all([take(need.model), take(need.voices)]);
  const e = engineOf(need);
  e.rest();
  await e.ready.catch(() => { throw new Error(CANNOT); });
}

let engine = null, count = 0;

/** The worker with the model of this language. There is one at a time. */
function engineOf({ model, voices }) {
  if (engine?.of === model.sha256) return engine;
  engine?.quit();
  const worker = new Worker(new URL("./worker.js", import.meta.url), { type: "module" });
  const said = new Map(); // by the number of the sentence: { words, end, fails }
  let begins, breaks;
  const starts = new Promise((yes, no) => { begins = yes; breaks = no; });
  starts.catch(() => {}); // ready says it
  const me = {
    of: model.sha256,
    said,
    uses: 0, // how many listen with it
    over: false,
    idle: undefined,
    rest() { clearTimeout(me.idle); if (!me.uses) me.idle = setTimeout(() => me.quit(), IDLE); },
    quit(why = new Error("it has ended")) {
      me.over = true;
      worker.terminate(); clearTimeout(me.idle);
      if (engine === me) engine = null;
      breaks(why);
      for (const s of said.values()) s.fails?.(why);
      said.clear();
    },
  };
  worker.onmessage = ({ data }) => {
    if (data.ready) begins();
    if ("failed" in data) me.quit(new Error(data.failed));
    if ("words" in data) said.get(data.words)?.words(data.text);
    if ("said" in data) { said.get(data.said)?.end?.(data.text); said.delete(data.said); }
  };
  worker.onerror = () => me.quit(new Error("it does not start"));
  me.ready = Promise.all([take(model), take(voices)]).then((files) => { worker.postMessage({ model: files[0], voices: files[1] }, files); return starts; });
  me.ready.catch(me.quit);
  // What is said meanwhile waits, in its order.
  me.send = (what) => me.ready.then(() => worker.postMessage(what), () => {});
  return (engine = me);
}

/**
 * Who writes down what is said in this language, for listenHere. ready fails when it cannot begin.
 * sentence() begins one: add() gets its pieces, onWords the words so far, and end() answers with
 * its text.
 */
export function earFor(files, language) {
  const need = needed(files, language), e = engineOf(need);
  e.uses++; e.rest();
  return {
    ready: e.ready,
    sentence(onWords) {
      const id = ++count, mine = { words: onWords };
      e.said.set(id, mine);
      e.send({ begin: id, language: need.language });
      return {
        add: (piece) => e.send({ sound: id, piece }),
        end: () => new Promise((end, fails) => {
          if (e.over || !e.said.has(id)) return fails(new Error("it has ended"));
          Object.assign(mine, { end, fails, words() {} });
          e.send({ end: id });
        }),
        drop() { if (e.said.delete(id)) e.send({ drop: id }); },
      };
    },
    /** It listens no more. */
    rest() { e.uses--; e.rest(); },
  };
}
