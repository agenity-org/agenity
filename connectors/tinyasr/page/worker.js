// The ear in the page: TinyASR turns sound into words here, on one thread of the processor, beside
// the page. The .wasm files are the program of its makers (see NOTICE); it gets the sound and a clock
// and nothing else, so it can send nothing anywhere. ear.js starts this worker and talks with it:
//
//   { model, voices }         the packed files, first of all: answers { ready }
//   { begin: id, language }   somebody begins to speak
//   { sound: id, piece }      16 kHz: answers { words: id, text } whenever they change
//   { end: id }               that was all of it: answers { said: id, text }
//   { drop: id }              nobody needs it
//
// { failed } says that it does not work, and why.
import fast from "./tinyasr-relaxed.wasm?url"; // the same with relaxed SIMD: twice as fast, but not every browser has that
import plain from "./tinyasr.wasm?url";

const GREEDY = 1; // the wider search takes longer, and now and then it loses the second half of a sentence
let x; // what the program can do
let models = 0;
const sentences = new Map(); // by their number: { session, certain }

const memory = () => new Uint8Array(x.memory.buffer);
const encode = (s) => new TextEncoder().encode(s + "\0");
function text(at) {
  const m = memory(), end = m.indexOf(0, at);
  return new TextDecoder().decode(m.slice(at, end));
}
/** Puts bytes into the memory of the program for one call. */
function lend(bytes, call) {
  const at = x.tinyasr_alloc(bytes.length);
  try { memory().set(bytes, at); return call(at, bytes.length); } finally { x.tinyasr_dealloc(at, bytes.length); }
}
/** Calls something that answers 0 when it cannot, and then writes why. */
const made = (call) => lend(new Uint8Array(512), (why, room) => call(why, room) || (() => { throw new Error(text(why)); })());

const unpacked = async (bytes) => new Uint8Array(await new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer());

async function program(from) {
  const got = await fetch(from);
  if (!got.ok) throw new Error(`the program is not there: ${got.status}`);
  return got.arrayBuffer();
}

async function load({ model, voices }) {
  let code = await program(fast);
  if (!WebAssembly.validate(code)) code = await program(plain);
  ({ exports: x } = (await WebAssembly.instantiate(code, { env: { now: () => performance.now() / 1000 } })).instance);
  const [m, v] = await Promise.all([unpacked(model), unpacked(voices)]);
  models = lend(m, (a, n) => lend(v, (b, k) => made((why, room) => x.tinyasr_load(a, n, b, k, why, room))));
}

/** Words as a text that goes on after another one. Some languages have no spaces between them. */
const joined = (words) => words.map((w) => (w.join ? "" : " ") + w.text).join("");
// It writes "..." where somebody stops in the middle of a thought. Nobody has said that.
const tidy = (said) => said.replace(/\s*(\.\.\.|…)$/, "");

/** Takes the news of the program about a sentence: what is certain by now stays in it, and the text of all of it comes back. */
function news(one, at) {
  let open = null;
  for (const e of JSON.parse(text(at))) {
    if (e.type === "commit") { one.certain = (one.certain + joined(e.words)).trim(); open = []; }
    if (e.type === "partial") open = [...e.open, ...e.tail];
  }
  return open && tidy((one.certain + joined(open)).trim());
}
function drop(id) {
  if (sentences.has(id)) x.tinyasr_session_free(sentences.get(id).session);
  sentences.delete(id);
}

const does = {
  async model(m) { await load(m); postMessage({ ready: true }); },
  begin({ begin, language }) {
    const session = lend(encode(language), (l) => made((why, room) => x.tinyasr_session_new(models, l, x.tinyasr_clock(), GREEDY, 0, why, room)));
    sentences.set(begin, { session, certain: "" });
  },
  sound({ sound, piece }) {
    const one = sentences.get(sound);
    if (!one) return;
    const words = news(one, lend(new Uint8Array(piece.buffer, piece.byteOffset, piece.byteLength), (at) => x.tinyasr_session_push(one.session, at, piece.length)));
    if (words) postMessage({ words: sound, text: words });
  },
  end({ end }) {
    const one = sentences.get(end);
    if (!one) return;
    news(one, x.tinyasr_session_finish(one.session));
    drop(end);
    postMessage({ said: end, text: tidy(one.certain) });
  },
  drop({ drop: id }) { drop(id); },
};

let line = Promise.resolve(); // what comes while the model is loaded waits for it
onmessage = ({ data }) => {
  const what = Object.keys(does).find((k) => k in data);
  line = line.then(() => does[what](data)).catch((e) => { line = new Promise(() => {}); postMessage({ failed: String(e?.message ?? e) }); });
};
