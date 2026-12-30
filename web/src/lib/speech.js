// A conversation aloud with a voice that a person chose: the page records what they say, sentence
// by sentence, and plays what the voice reads out. The daemon passes both on (internal/runtimehttp/speech.go),
// because the key of the service stays there.
import { arriving, headOf, louder, restOf, secondsOf, sized } from "./arriving.js";
import { microphone, nameOf, throughSpeaker } from "./devices.js";
import { LEAD, itself, readsNow } from "./own-words.js";

const API = "/api/v1/speech";
const RATE = 16000;
const PIECE = 0.064; // seconds, see public/ear.worklet.js
const PAUSE = 1.3; // so long nobody speaks, then a sentence is finished
const SOON = 0.8; // in a live conversation the service then writes down what there is, in case that was all
const THOUGHT = 2; // and after so long it was all: who thinks aloud pauses for a second and more
const ENOUGH = 10; // a sound of so many seconds is understood by itself, and is not heard again when somebody goes on
const AGAIN = 0.8; // so much new sound is worth another call while somebody speaks
const STILL = 2; // and when so much of it has brought no new word, the person has said all
const CLEAR = 0.3; // so long after a word a sound has all of it
const HALF = 0.5; // a word that began so shortly before the end of a sound may not be in its text
const EDGE = 0.2; // the soft beginning and end of a word are no longer than this
const GAP = 1.5; // the quietest place in so many seconds lies between two words
const JUST = 200; // so many letters of what was said before it go with the next sound
const BEFORE = 0.4; // so much from before the first loud piece belongs to the sentence
const SHORTEST = 0.2; // less is a click or a cough
const ENDED = 0.5; // who was silent for most of so many seconds before they turned the microphone off had finished
const LONGEST = 120; // the service takes no longer sound at once
const QUIET = 60000;
const LOUD = 0.006; // while this page reads out, and before the room is known, nothing below this is a person
// Without that what counts is measured against the room. Tried on 30 December 2026 with 60 recordings of people with accents
// and 6 of a made voice, from -20 to -55 dB, quiet, beside a fan and beside a keyboard, and with these sounds alone.
export const HEARD = 0.0012; // -58 dB: what is below this is the microphone itself
const ROOM = 4; // the quietest of so many seconds is the room: who speaks stops for a moment in that time, a fan does not
const BEGINS = 2.5; // so many times louder than the room is somebody who begins to speak
const GOES_ON = 1.7; // and who goes on: the end of a sentence is quieter than its beginning
const FADES = 0.2; // but what is so much quieter than the person has just been is not them: people in the next room, a street, a television
const KNOWN = 0.15; // nor does it begin a sentence once they have said one
const SURELY = 0.35; // and what is not at least so loud may be somebody else: it is written down, but no answer waits for its end
const LASTS = 0.998; // in each piece: how loud the person was in this sentence counts for half a minute
const OTHERS = 1; // somebody else was heard for so many seconds before the person began: then what is not surely theirs is left out
const FORGETS = 0.999; // in each piece: after a minute they may be a third as loud, for they have gone away from the microphone
const ECHO = 0.5; // so many seconds after the page has read something out its sound may still be in the room
// Where the browser does not take that sound out of the microphone, see apart().
const NOTHING = 0.0005; // what is played more quietly nobody hears back
const CLEARLY = 1.3; // so many times louder than what has come back so far may be a person
const FEW = 3; // what comes back is so many times quieter than what counts: then it is as if nothing did
const MEASURED = 8; // so many seconds of what came back count: a person can turn the speaker down
const FRESH = 1.5; // but not the last ones: a person may have begun in them
// Who interrupts with "Stop. Stop." is never loud for long.
const WORDS = 1.2; // so what they say in so many seconds adds up
const PAUSED = 1.5; // the page made that pause where it was not so many times louder in it than in the word after it: a small speaker gives not all back
const LOUDER = 4; // a word after a pause that is so many times louder than all that has come back so far is a person's in any case
const FULLY = 0.5; // but only what is at least so loud as they usually are: people in the background say single words too

/**
 * Who listens and who speaks now, or null when the daemon does not say: { name, languages, state,
 * reason } for each. The name is empty for the browser; the state is off, starting, ready or failed.
 */
export async function askService() {
  try {
    const r = await fetch(API), s = r.ok ? await r.json() : null;
    return s?.listen && s.speak ? s : null;
  } catch { return null; }
}

export const canRecord = () => !!(navigator.mediaDevices?.getUserMedia && globalThis.AudioWorkletNode);

let sound; // one for the page: a browser lets it play only after a click
const context = () => (sound ??= new AudioContext());
/**
 * Through it goes all that the page reads out, so its ear can hear how loud that is: { out, hush, back }, the last two for
 * apart(). A silence ends by itself after two seconds, whatever becomes of who asked for it.
 */
function speaker(c) {
  if (c.speaker) return c.speaker;
  const out = c.createGain(), { gain } = out;
  let until = 0;
  out.connect(c.destination);
  return (c.speaker = { out, back: [], hush(on) {
    const now = c.currentTime;
    if (on === now < until) return;
    until = on ? now + 2 : 0;
    gain.cancelScheduledValues(now);
    gain.setValueAtTime(on ? 1 : 0, now); gain.linearRampToValueAtTime(on ? 0 : 1, now + 0.01);
    if (on) { gain.setValueAtTime(0, until); gain.linearRampToValueAtTime(1, until + 0.01); }
  } });
}

const loudness = (piece) => Math.sqrt(piece.reduce((n, v) => n + v * v, 0) / piece.length);
/** The same for what lasts: of eight parts of 8 ms the third quietest counts. A key or a click is over before that. */
const lasting = (piece) => [0, 1, 2, 3, 4, 5, 6, 7].map((i) => loudness(piece.subarray(i * piece.length / 8, (i + 1) * piece.length / 8))).sort((a, b) => a - b)[2];

/** Why there is no microphone, for a person. */
const noMicrophone = (e) => e?.name === "NotAllowedError" ? "The browser may not use the microphone. Allow it in the address bar, then try again."
  : e?.name === "NotFoundError" ? "There is no microphone." : "The microphone does not work here. Try again.";
const GONE = "The microphone is gone. Try again.";

/**
 * Opens the microphone until the returned function is called, only to say how loud it is there.
 * onStream gets its track, onMicrophone its name, onLevel ten times in a second 0 to 1, onTrouble
 * why there is none. After that it is over.
 */
export function lookAt({ onStream = () => {}, onMicrophone = () => {}, onLevel = () => {}, onTrouble = () => {} }) {
  let over = false, stream, from, timer;
  const stop = () => { over = true; clearInterval(timer); from?.disconnect(); stream?.getTracks().forEach((t) => t.stop()); };
  const fails = (why) => { if (!over) { stop(); onTrouble(why); } };
  (async () => {
    stream = await microphone();
    if (over) return stop();
    const c = context(), look = c.createAnalyser(), piece = new Float32Array(look.fftSize), [track] = stream.getAudioTracks();
    c.resume().catch(() => {});
    from = c.createMediaStreamSource(stream);
    from.connect(look);
    timer = setInterval(() => { look.getFloatTimeDomainData(piece); onLevel(loudness(piece)); }, 100);
    track.onended = () => fails(GONE);
    onMicrophone(nameOf(stream));
    onStream(track);
  })().catch((e) => fails(noMicrophone(e)));
  return stop;
}

let sounds = 0; // so often a voice of a service began to be heard
/**
 * Calls onVoice once when somebody speaks while this page reads out, until the returned function is
 * called. The browser takes most of its own sound out of the microphone. What is left of it in the
 * first moments is the measure for the rest. A voice of a service is heard only after a while, so
 * these moments begin once more with its sound.
 */
export function notices(onVoice) {
  let n = 0, own = 0, loud = 0, before = sounds;
  const stop = lookAt({ onLevel(level) {
    if (before !== sounds) { before = sounds; n = own = loud = 0; }
    if (++n <= 5) { own = Math.max(own, level); return; }
    loud = level > Math.max(LOUD * 3, own * 2.5) ? loud + 1 : 0;
    if (loud === 3) { stop(); onVoice(); }
  } });
  return stop;
}

/** Lets this page play later. Call it in a click. */
export function mayPlay() {
  if (globalThis.AudioContext) context().resume().catch(() => {});
}

/** The samples as a WAV of 16 bit. */
export function wav(samples) {
  const b = new DataView(new ArrayBuffer(44 + samples.length * 2));
  const word = (at, w) => [...w].forEach((c, i) => b.setUint8(at + i, c.charCodeAt(0)));
  word(0, "RIFF"); b.setUint32(4, 36 + samples.length * 2, true); word(8, "WAVEfmt ");
  b.setUint32(16, 16, true); b.setUint16(20, 1, true); b.setUint16(22, 1, true);
  b.setUint32(24, RATE, true); b.setUint32(28, RATE * 2, true); b.setUint16(32, 2, true); b.setUint16(34, 16, true);
  word(36, "data"); b.setUint32(40, samples.length * 2, true);
  samples.forEach((v, i) => b.setInt16(44 + i * 2, Math.max(-1, Math.min(1, v)) * 32767, true));
  return b.buffer;
}

/**
 * Tells a person from what the page itself plays, where its microphone hears that too. The page knows how loud it plays, and
 * back is how much of it has come back so far. What is clearly more may be a person, or somebody has turned the speaker up. So
 * hush(true) makes the page silent for a moment: a person speaks on. Who has just stopped does not, but when hush(false) lets
 * the page be heard again, only its own sound comes back with it. It is tried twice before it is the page's. A word after a
 * pause is a person's where the page made no such pause: its sound comes back late, but not in another order.
 * For each piece it gets how loud it is, how loud the page was meanwhile, what is loud in this room, whether it is as loud as the
 * person usually is (near, and fully when it is not much quieter), and whether something is being read out. It returns whether a person speaks, null as long as nobody
 * knows, and undefined where nothing of the page can be heard: then it is as in a quiet room.
 */
function apart(hush, back) {
  const seconds = (n) => Math.round(n / PIECE);
  let owns = [], loud = 0, quiet = 0, doubt = null;
  let lately = []; // which of the last pieces were surely as loud as the person
  let pause = 0, since = 0; // how long it was quiet before the last word, and how long ago that began
  const says = (person) => { doubt = null; loud = 0; hush(false); return person; };
  /** Whether the page itself made such a pause before a word, no longer ago than its sound can take to come back. */
  const paused = () => owns.length < seconds(2) || Array.from({ length: seconds(ECHO) + 2 }, (_, late) => owns.length - 1 - since - late).some((at) => {
    const word = Math.max(owns[at], owns[at + 1] ?? 0);
    return word > doubt.most / 10 && Math.max(...owns.slice(Math.max(0, at - pause + 2), at)) < word * PAUSED;
  });
  return (level, own, usual, near, reads, fully) => {
    owns = [...owns, own].slice(-seconds(2));
    const most = Math.max(...owns.slice(-seconds(ECHO))), least = usual * (reads ? 3 : 1); // most: the loudest that can come back now
    const before = Math.max(seconds(1), back.length - seconds(FRESH)), known = back.length < seconds(1) ? null : Math.max(...back.slice(0, before));
    const is = near && level > (doubt?.silent ? Math.max(usual, doubt.peak / 8) : Math.max(least, known * most * CLEARLY));
    since++;
    if (is && quiet > 3) { pause = quiet; since = 0; }
    quiet = is ? 0 : quiet + 1;
    if (!doubt) {
      if (is) loud++; else if (quiet > 1) loud = 0;
      if (most >= LOUD * 10 && !is) back.push(level / most);
      if (back.length > seconds(MEASURED)) back.shift();
      lately = [...lately, is && fully].slice(-seconds(WORDS));
      const words = lately.filter(Boolean).length;
      if (most < NOTHING || (known !== null && known * most * FEW < least)) { loud = 0; return (reads && words > 4) || undefined; }
      if (loud < 3 && words < 4) return false;
      lately = [];
      doubt = { most, peak: 0, silent: true, on: 0, late: 0, still: 0, again: false };
    }
    else if (is && since === 1 && (!paused() || (known !== null && level > known * doubt.most * LOUDER))) return says(true);
    const d = doubt;
    // Nobody can try it with a voice that has ended. Then only what is far more than ever came back is a person.
    const guess = () => says(known !== null && d.peak > known * d.most * CLEARLY * 2);
    if (d.silent) {
      if (own >= NOTHING) hush(true); else d.on++;
      if (most >= NOTHING) { // what is heard now can still be the page
        d.peak = Math.max(d.peak, level);
        if (is) d.late = d.on;
        return null;
      }
      if (is && ++d.still === 2) return says(true);
      if (quiet < 5) return null;
      if (d.again) { // so much comes back
        const ratio = d.peak / d.most;
        while (back.length < seconds(1)) back.push(ratio);
        back.splice(before - 1, 0, ratio);
        return says(false);
      }
      if (!reads) return guess();
      hush(false);
      Object.assign(d, { silent: false, on: 0, waits: 0, top: 0, came: 0 });
      return null;
    }
    d.top = Math.max(d.top, own);
    if (d.top < d.most / 2) return ++d.waits > seconds(1.5) ? guess() : null; // it goes on with a pause
    d.came = Math.max(d.came, level);
    if (d.came > Math.max(usual, (d.peak * d.top) / d.most / 4)) { hush(true); Object.assign(d, { silent: true, on: 0, late: 0, still: 0, again: true }); return null; }
    return ++d.on > d.late + 4 ? says(true) : null;
  };
}

const joined = (pieces) => { const all = new Float32Array(pieces.reduce((n, p) => n + p.length, 0)); let at = 0; for (const p of pieces) { all.set(p, at); at += p.length; } return all; };

/**
 * Finds the sentences in the pieces of a microphone. What is loud is measured against the room, the
 * quietest of the last seconds, so a fan or a street is no speech, and a quiet voice in a quiet room
 * is. Who has begun may become quieter, but the room beside them is never even, so what is far below their
 * voice is not theirs. onStart comes when somebody begins to speak, with the pieces
 * of that so far, onPiece with each further one, and onSentence with all samples after a pause, or
 * null when it was too short. whole: a pause ends nothing, only finish() does, a function of what is
 * returned. pause is how long that is. onSoFar gets all samples already after the shorter pause soon,
 * each time. While over() is true something is read out: only who speaks clearly louder and longer
 * than what is left of it counts, and as loud as they usually are. With each piece comes how loud the
 * page itself was meanwhile, for apart(); hush and back are those of it. In what is returned far() says how long
 * the sentence is by now, up to where somebody was heard in it and up to where it was surely the person; sound(to)
 * is its sound up to there and gap() the quietest place of the last seconds, all in samples. cut(to) ends it there
 * without onSentence, and what came after that is looked at as if it came now.
 * only: when somebody else is heard before the person begins, a television or people who talk, what is not surely the
 * person becomes silence, and only somebody who is nearly as loud begins the next sentence, until that other voice has been
 * silent for ROOM seconds. others() says whether it is so, and begins() then drops what came before the person. Without
 * another voice nothing is left out: who becomes quieter is still heard.
 */
export function sentences({ onStart, onPiece = () => {}, onSoFar, onSentence, whole = false, pause = PAUSE, soon = SOON, over = () => false, hush = () => {}, back = [], only = false }) {
  let kept = [], speaks = false, loud = 0, quiet = 0;
  let loudest = 0, away = 0; // of this sentence, and so many pieces since somebody was nearly so loud: that is surely the person
  let known = 0; // how loud the person was in the sentences before
  let last = [LOUD], levels = [], person = 0; // the last seconds, the pieces that are kept, and the loudest of who speaks
  let floor = LOUD, echo = 0; // for what is read out
  let usual = LOUD, near = true, fully = true; // for apart()
  let newest = []; // whether somebody spoke in each of the last pieces
  let sounds = []; // for each piece that is kept, and for some before them, see itself()
  let isPerson = apart(hush, back);
  let earlier = [], begun = 0, beside = false; // how loud it was until this sentence began, so many of its pieces are in that, and whether somebody else is heard
  const seconds = (n) => Math.round(n / PIECE);
  const above = (times, least) => Math.max(least, Math.min(...last) * times);
  // Against the room as it is by now: a fan that began was loud only against the silence before it.
  const enough = () => levels.filter((l) => l > above(GOES_ON, HEARD)).length >= seconds(SHORTEST);
  const soFar = () => kept.slice(0, kept.length - Math.max(0, quiet - seconds(BEFORE)));
  const SAMPLES = Math.round(PIECE * RATE);
  const voiced = (l) => l > above(GOES_ON, HEARD);
  /** How loud a piece has to be that is surely the person. Half a second of the sentence was louder than what this goes by: a cough or a door is over before that. */
  const theirs = () => Math.max([...levels].sort((a, b) => b - a)[seconds(ENDED)] ?? 0, beside ? known : 0) * SURELY;
  /** For each piece whether the person is heard in it, or so shortly before or after it that it may be a part of their word. */
  const around = (all, least) => all.map((_, i) => all.slice(Math.max(0, i - seconds(EDGE)), i + seconds(EDGE) + 1).some((l) => l >= least));
  function others() {
    if (!only || !speaks || beside) return only && beside;
    const least = theirs(), first = levels.findIndex((l) => l >= least), before = [...earlier, ...levels.slice(begun, first + 1)];
    if (!least || first < 0) return false;
    const own = around(before, least);
    return beside = before.filter((l, i) => !own[i] && voiced(l)).length >= seconds(OTHERS);
  }
  /** The sound of these first pieces of the sentence. */
  function theirSound(pieces) {
    if (!others()) return joined(pieces);
    const own = around(levels, theirs());
    return joined(pieces.map((p, i) => (own[i] ? p : new Float32Array(p.length))));
  }
  function anew(said) {
    if (said) known = Math.max(known, person, beside ? theirs() / SURELY : 0);
    kept = []; levels = []; speaks = false; loud = quiet = away = loudest = person = 0;
    isPerson = apart(hush, back); // the words of this sentence do not interrupt what is read next
  }
  function ends(said) {
    const all = enough() ? theirSound(said) : null, who = take.who();
    anew(all);
    onSentence(all, who);
  }
  /** Whether somebody speaks in this piece. again: it was here before, see cut(). */
  function hears(piece, again) {
    const level = loudness(piece), voice = lasting(piece), reads = over();
    floor = Math.min(level, floor * 1.01 + 1e-6);
    if (!again) last = [...last, voice].slice(-seconds(ROOM));
    levels.push(voice);
    if (!speaks) { earlier = last; begun = levels.length; beside &&= last.some(voiced); }
    person = Math.max(voice, speaks ? person * 0.99 : 0);
    loudest = Math.max(voice, speaks ? loudest * LASTS : 0);
    away = voice >= loudest * SURELY ? 0 : away + 1;
    if (!beside) known *= FORGETS; // else that other voice would count as the person after a while
    echo = reads ? seconds(ECHO) : echo - 1;
    usual = Math.max(LOUD, floor * 3);
    near = voice >= known * (reads ? SURELY : KNOWN); fully = voice >= known * FULLY;
    if (echo > 0) return speaks ? level > usual : near && level > usual * (reads ? 3 : 1);
    return voice > (speaks ? Math.max(above(GOES_ON, HEARD / 2), person * FADES) : Math.max(above(BEGINS, HEARD), known * (beside ? SURELY : KNOWN)));
  }
  const take = (piece, own = 0, played = null, again = false) => {
    // What somebody farther away says ends where the page begins to read, or its own sound would go on with it.
    if (speaks && own >= NOTHING && !take.surely()) ends(soFar());
    kept.push(piece);
    if (!again) sounds = [...sounds, { piece, level: loudness(piece), played: own >= NOTHING ? played : null }].slice(-kept.length - LEAD);
    if (hears(piece, again)) { loud++; quiet = 0; } else quiet++;
    newest = [...newest, !quiet].slice(-seconds(ENDED));
    if (!speaks) {
      const is = again ? undefined : isPerson(loudness(piece), own, usual, near, over(), fully); // it has been asked about that one
      if (is === null) return; // all of it is kept until somebody knows
      if (quiet > 1 || is === false) loud = 0;
      if (is || loud >= (over() ? 4 : 2)) {
        speaks = true;
        if (is) { person = Math.max(person, known * SURELY); quiet = Math.min(quiet, seconds(soon) - 1); } // they may have stopped by now
        else if (echo > 0) back.length = 0; // if that was the page after all, it is learned anew
        return onStart(kept);
      }
      // Who speaks at once is louder than the room only after their first short stop, and who interrupts is known later.
      const before = last.length > seconds(1) && !(over() && is === undefined) ? seconds(BEFORE) : seconds(over() ? 2 : 1);
      kept = kept.slice(-before); levels = levels.slice(-before);
      return;
    }
    onPiece(piece);
    if (onSoFar && quiet === seconds(soon) && enough()) onSoFar(joined(soFar()));
    if ((whole || quiet < seconds(pause)) && kept.length < seconds(LONGEST)) return;
    ends(soFar());
  };
  take.finish = () => { if (speaks) ends(whole ? kept : soFar()); };
  take.far = () => {
    const to = kept.length * SAMPLES, sure = Math.max(0, kept.length - away) * SAMPLES;
    return { to, sure, voice: others() ? sure : (kept.length - quiet) * SAMPLES };
  };
  take.sound = (to) => theirSound(kept.slice(0, to / SAMPLES));
  take.others = others;
  take.begins = () => { const n = Math.max(0, levels.findIndex((l) => l >= theirs()) - seconds(BEFORE)); kept = kept.slice(n); levels = levels.slice(n); };
  take.gap = () => {
    let at = Math.max(0, levels.length - seconds(GAP));
    levels.forEach((l, i) => { if (i > at && l <= levels[at]) at = i; });
    return (at + 1) * SAMPLES;
  };
  take.cut = (to, said = true) => { const rest = kept.slice(to / SAMPLES); anew(said); for (const piece of rest) take(piece, 0, null, true); };
  /** Whether it was the page itself that was heard in this sentence, as far as the sound tells. */
  take.who = (sofar) => itself(sounds, kept.length, sofar);
  /** Whether it is surely the person who speaks, and nobody farther away. */
  take.surely = () => speaks && person >= known * SURELY;
  /** Whether somebody is in the middle of a sentence. The click with which they turn the microphone off is none. */
  take.goesOn = () => speaks && newest.filter(Boolean).length > 2;
  return take;
}

/** Thrown when the service does not do it. */
export class NoService extends Error {}

/** One call. A service that is busy says when to come again; it is asked once more, if that is within so many seconds. */
async function ask(path, init, signal, most = 10) {
  for (let again = 1; ; again--) {
    let r;
    try { r = await fetch(API + path, { method: "POST", signal, ...init }); } catch (e) { if (signal.aborted) throw e; throw new NoService(); }
    if (r.ok) return r;
    const wait = Number(r.headers.get("retry-after"));
    if (!again || !(wait > 0 && wait <= most)) throw new NoService();
    await new Promise((done) => setTimeout(done, wait * 1000));
    if (signal.aborted) throw new DOMException("over", "AbortError");
  }
}

const parts = globalThis.Intl?.Segmenter && new Intl.Segmenter(undefined, { granularity: "word" }); // also where nobody writes spaces
const wordsIn = (text) => (parts ? [...parts.segment(text)].filter((p) => p.isWordLike) : text.split(/\s+/).filter(Boolean)).length;
const letters = (text) => text.toLowerCase().replace(/[^\p{L}\p{M}\p{N}]+/gu, "");

/**
 * Who writes down what is said: the service behind the daemon, one call after the other. It understands a
 * word by those around it, so it gets all that was said since the sentence began, each time that there is
 * more, and the text of the last time counts. Only what is longer than ENOUGH stays as it was
 * written down, and the next sound goes on after it, with the last words of it in a header: no address
 * and no log has a word in it.
 *
 * sentence() begins one. With take, that of sentences(), it asks also while somebody speaks, as soon as the last
 * answer is there and AGAIN seconds of sound have come: onWords gets the words so far. all(to, text) comes when the
 * words tell that the person has said all: STILL seconds of sound have brought none that is new, however loud the
 * room is. to is how much of the sound that text surely has in it.
 */
function serviceFor(language, signal) {
  const l = language ? "?language=" + encodeURIComponent(language.split("-")[0].toLowerCase()) : "";
  let line = Promise.resolve(), open = 0; // so many calls have not ended
  let took = RATE; // how much sound comes while the service writes
  let nothing = 0; // so many answers one after the other had no word in them, or there was none
  const write = async (samples, before, stop, most) => (await (await ask("/listen" + l, {
    headers: { "content-type": "audio/wav", ...(before && { "x-said-before": encodeURIComponent([...before].slice(-JUST).join("")) }) }, body: wav(samples),
  }, stop, most)).json()).text;
  return { sentence(onWords, take, all) {
    let settled = "", from = 0; // what is not heard again, and where the rest begins
    let newest = null; // the last call: { to, meanwhile, part, voice, text, stop }
    let had = 0; // the sound that it got
    let stopped; // where the person was last heard at the last pause
    let heard = { to: 0, text: "", rests: true }; // what is written down, and whether its sound ends between two words
    let person = { to: Infinity, voice: Infinity, sure: Infinity }; // where somebody is heard in the sound, see far()
    let most = 0, since = 0; // so many words there were, and where the last one of them had ended
    let fresh = true; // the last answer had a new one
    let shown = "", last = null, over = false; // last: the newest answer, { to, part, text }
    let held = false; // the words are not shown yet: they may be those of the page
    let alone = true; // nobody else is heard, see others()
    const both = () => [settled, heard.text].filter(Boolean).join(" ");

    /** meanwhile: the person may be in the middle of it. part: some of the sound that there is by now is left out. */
    function call(samples, { meanwhile = false, part = false, rests = true } = {}) {
      const it = newest = { to: samples.length, meanwhile, part, voice: Math.min(samples.length, person.voice), stop: new AbortController() }, { sure } = person;
      if (signal.aborted) it.stop.abort(); else signal.addEventListener("abort", () => it.stop.abort(), { once: true });
      had = it.to; open++;
      it.text = line = line.catch(() => {}).then(async () => {
        if (it !== newest) return ""; // there is more by now, the next one hears this too
        if (heard.rests && heard.to - from >= ENOUGH * RATE && sure > heard.to) { settled = both(); from = heard.to; heard.text = ""; }
        const began = performance.now();
        heard = { to: it.to, text: await write(samples.subarray(from), settled, it.stop.signal, meanwhile ? 0 : undefined), rests };
        took = ((performance.now() - began) / 1000) * RATE;
        const text = both();
        if (take && !over) knows(it, text);
        return text;
      });
      it.text.then(() => { open--; }, () => { open--; if (!it.stop.signal.aborted) nothing++; if (newest === it) newest = null; }); // it failed too early: at the end of the thought it is tried once more
      return it.text;
    }

    function knows(it, text) {
      const n = wordsIn(text);
      nothing = n ? 0 : nothing + 1;
      // What is the same stays as it stands, also when the last word is missing for once.
      const other = !letters(shown).startsWith(letters(text));
      if (other) shown = text;
      if (other || held) held = onWords(shown) === false;
      fresh = n > most || !since;
      if (fresh) { most = n; since = it.voice; }
      last = { to: it.to, part: it.part, text };
      looks();
    }
    /**
     * Whether the person has said all: for STILL seconds there was no new word, and none of the sound was surely theirs. The
     * last answer has to know the first of these seconds. Where somebody else is as loud, it has to know all of them.
     */
    function looks() {
      if (over || !all || !last || last.part) return;
      const still = STILL * RATE * (most ? 1 : 2), { to, sure } = take.far(), from = Math.max(since, sure);
      const silent = to - from >= still && last.to - from >= (alone ? AGAIN : CLEAR) * RATE;
      if (!silent && last.to - since < still) return;
      over = true;
      if (newest?.meanwhile) newest.stop.abort();
      all(Math.max(silent ? from + EDGE * RATE : 0, last.to - HALF * RATE), letters(last.text) === letters(shown) ? last.text : shown); // what the person has read
    }

    /** The last call has all that was said. */
    const has = () => !!newest && !newest.part && newest.to >= person.voice + CLEAR * RATE;
    /** The text of all these samples. Nobody waits for a call that does not have the last word in it. */
    function end(samples) {
      const it = newest;
      if (it && (it.to === samples.length || has())) return it.meanwhile ? it.text.catch((e) => { if (it.stop.signal.aborted) throw e; return call(samples); }) : it.text; // who stopped it has a newer sound
      if (newest?.meanwhile) newest.stop.abort();
      return call(samples);
    }

    return {
      add() {},
      /** After each piece of the sound. */
      goesOn() {
        if (!take || over) return;
        if (alone && take.others()) { // what is written down by now has words of that other voice
          alone = false;
          newest?.stop.abort();
          take.begins();
          settled = ""; from = had = nothing = most = since = 0; newest = last = null; fresh = true; stopped = undefined;
          heard = { to: 0, text: "", rests: true };
        }
        queueMicrotask(looks); // a pause that ends it with this piece comes first
        const { to, voice, sure } = person = take.far();
        if (open || has() || to - had < AGAIN * RATE * (take.surely() ? 1 : 4) * 2 ** Math.min(nothing, 2)) return;
        const left = sure > had && !fresh ? since + STILL * RATE - to : 0; // until a call can tell that this was all
        if (left > 0 && left < took) return; // this one would still be on its way then
        // Who speaks without a pause: the part that is not heard again has to end between two words.
        const part = sure > had && to - from > (ENOUGH + GAP) * RATE && !(heard.rests && heard.to - from >= ENOUGH * RATE);
        call(take.sound(part ? take.gap() : to), { meanwhile: true, part, rests: part || to >= voice + CLEAR * RATE });
      },
      soFar(samples) {
        if (!take) return void end(samples).catch(() => {});
        person = take.far();
        // Once for each time that the person stops: where somebody else goes on, there are more pauses than calls.
        if (open && person.sure === stopped) return;
        stopped = person.sure;
        end(take.sound(person.to)).catch(() => {});
      },
      end(samples) { over = true; return end(samples); },
      drop() { over = true; if (newest?.meanwhile) newest.stop.abort(); },
    };
  } };
}

/**
 * Listens until the returned function is called. onState says "listens", "hears" or "writes", and whether somebody
 * is in the middle of a sentence, surely the person or not,
 * onSaid gets each sentence, onQuiet comes when nobody has spoken for a minute, onTrouble says
 * why there is no sound, onGone comes when the service does not answer. After the last three it is over.
 * onMicrophone gets the name of the microphone and onLevel how loud it is there, 0 to 1.
 * whole: all until finish() is one sentence. That is a function of the returned one; it lets go of
 * the microphone, and what it returns ends when everything that was said has been written down.
 * leave() is another: it lets go of the microphone too, and what somebody is still saying is dropped,
 * with leave(true) it ends there instead, but what they had finished is still written down. Then only
 * onSaid comes, with true, or onGone. With leave("aside") it ends there too, and who was in the middle of
 * it has not said it yet: onSaid gets "aside" as well. What it returns ends as that of finish().
 * live: the answer has to come soon. The service writes down what there is after a short pause, and
 * who goes on speaking adds to the same sentence; another writer ends it after that short pause.
 * over is that of sentences(). writer is who writes it down, else the service; one that can (earFor)
 * tells onWords what it has understood so far. shows: the service too does so while somebody speaks, and
 * the words end a sentence as a pause does, because in some rooms it is never quiet.
 */
export function listenHere({ language, whole = false, live = false, shows = false, over: reads, writer, onWords = () => {}, onState = () => {}, onMicrophone = () => {}, onLevel = () => {}, onSaid, onQuiet, onTrouble, onGone }) {
  const over = new AbortController(), early = live && !writer, asks = (live || shows) && !writer;
  writer ??= serviceFor(language, over.signal);
  let stream, from, ear, own, take, line = Promise.resolve(), waiting = 0, speaks = false, surely = false, quiet;
  let now = null; // the sentence that somebody speaks
  let began = 0; // and when its sound began
  let left = false, aside = ""; // see leave()
  const seconds = () => performance.now() / 1000;
  const still = () => { clearTimeout(quiet); quiet = setTimeout(() => { if (!speaks && !waiting && !reads?.()) end(onQuiet); else still(); }, QUIET); };
  const state = () => { if (!left && !over.signal.aborted) onState(surely ? "hears" : waiting ? "writes" : "listens", speaks); };
  function end(why, ...words) {
    if (over.signal.aborted) return;
    over.abort(); clearTimeout(quiet);
    now?.drop(); writer.rest?.();
    if (ear) ear.port.onmessage = null;
    from?.disconnect(); ear?.disconnect(); own?.out.disconnect(ear); own?.hush(false);
    stream?.getTracks().forEach((t) => t.stop());
    why?.(...words);
  }
  async function writes(it, how, when) {
    try {
      const text = await it;
      waiting--;
      if (text && !over.signal.aborted) onSaid(text, left, how, when);
      state();
    } catch (e) { if (!over.signal.aborted) end(onGone, e); }
  }
  /** The words tell that all is said, although it may still be loud. What came later may be the next sentence. */
  function allSaid(mine, to, text) {
    if (mine !== now) return;
    speaks = surely = false; now = null;
    const when = { from: began, to: seconds(), sound: take.who() };
    waiting++; line = line.then(() => writes(text, "", when));
    state();
    take.cut(to, !!text);
    still(); state();
  }
  /** Lets go of the microphone. It is over when all that was finished has been written down. */
  async function letsGo(last) {
    if (ear) ear.port.onmessage = null;
    own?.hush(false); // nobody listens any more whether it gets quiet
    const track = stream?.getAudioTracks()[0];
    if (track) track.onended = null;
    stream?.getTracks().forEach((t) => t.stop());
    last();
    if (ear) await line;
    end();
  }
  writer.ready?.catch((e) => end(onGone, e));
  (async () => {
    try {
      stream = await microphone();
      const c = context();
      await Promise.all([c.resume(), c.ears ??= c.audioWorklet.addModule("/ear.worklet.js")]);
      if (over.signal.aborted) return stream.getTracks().forEach((t) => t.stop());
      from = c.createMediaStreamSource(stream);
      ear = new AudioWorkletNode(c, "ear", { numberOfInputs: 2, numberOfOutputs: 0 });
      own = speaker(c);
      take = sentences({
        whole, only: shows && !whole, over: reads, hush: own.hush, back: own.back, pause: early ? THOUGHT : live ? SOON : PAUSE,
        onStart: (pieces) => {
          speaks = true; surely = take.surely();
          const from = began = seconds() - pieces.length * PIECE;
          const mine = now = writer.sentence((words) => { if (mine === now) return onWords(words, { from, to: seconds(), sound: take.who(true) }); }, shows ? take : null, whole ? null : (to, text) => allSaid(mine, to, text));
          pieces.forEach(mine.add);
          still(); state();
        },
        onPiece: (piece) => {
          now.add(piece);
          if (!surely && take.surely()) { surely = true; state(); }
          now.goesOn?.();
        },
        onSoFar: asks ? (samples) => now.soFar(samples) : undefined,
        onSentence: (samples, sound) => {
          const mine = now, how = aside, when = { from: began, to: seconds(), sound };
          speaks = surely = false; now = null;
          if (samples) {
            const it = mine.end(samples);
            it.catch(() => {}); // it is looked at in its turn
            waiting++; line = line.then(() => writes(it, how, when));
          } else mine.drop();
          still(); state();
        },
      });
      ear.port.onmessage = ({ data }) => { onLevel(loudness(data.piece)); take(data.piece, data.own, data.played); };
      from.connect(ear); own.out.connect(ear, 0, 1);
      stream.getAudioTracks()[0].onended = () => end(onTrouble, GONE);
      onMicrophone(nameOf(stream)); still(); state();
    } catch (e) {
      stream?.getTracks().forEach((t) => t.stop());
      end(onTrouble, noMicrophone(e));
    }
  })();
  return Object.assign(() => end(), {
    finish: () => letsGo(() => take?.finish()),
    leave: (says) => letsGo(() => { left = true; aside = says === "aside" && take?.goesOn() ? says : ""; if (says) take?.finish(); now?.drop(); now = null; speaks = surely = false; }),
  });
}

/**
 * A sound that can be played once in this context: begin(ended, onSound), stop() and whole, which comes when all of it has
 * arrived. One that can be played while it arrives is there as soon as it can begin (see arriving, also for how). Another one,
 * and each that is to be faster or slower, has to arrive first.
 */
async function playable(c, answer, speed, how) {
  const reader = answer.body.getReader(), parts = [];
  let bytes = new Uint8Array(0), head = null, more;
  while (head === null && !(more = await reader.read()).done) {
    parts.push(more.value);
    bytes = new Uint8Array(await new Blob(parts).arrayBuffer());
    head = headOf(bytes);
  }
  if (head && speed === 1) return arriving(c, reader, bytes, head, { ...how, out: speaker(c).out });
  while (!(more = await reader.read()).done) parts.push(more.value);
  bytes = new Uint8Array(await new Blob(parts).arrayBuffer());
  if (head) sized(bytes, head);
  const same = speed === 1 ? null : new Blob([bytes]); // decodeAudioData takes the bytes away
  const from = c.createBufferSource();
  from.buffer = await c.decodeAudioData(bytes.buffer);
  const out = c.createGain();
  out.gain.value = louder(from.buffer.getChannelData(0));
  out.connect(speaker(c).out);
  from.connect(out);
  const whole = Promise.resolve(), plain = { whole, begin: (ended) => { from.onended = () => ended(); from.start(); }, stop: () => from.stop() };
  if (!same) return plain;
  // An element keeps the pitch of a voice that speaks faster, a buffer does not. Some phones let an
  // element play only in a click; then the voice speaks at its usual speed.
  let over = false, e;
  const free = () => { e.pause(); URL.revokeObjectURL(e.src); };
  return {
    whole,
    begin(ended) {
      e = new Audio(URL.createObjectURL(same));
      c.createMediaElementSource(e).connect(out);
      e.preservesPitch = true;
      e.playbackRate = speed;
      e.onended = () => { free(); ended(); };
      e.play().catch(() => { free(); if (!over) plain.begin(ended); });
    },
    stop() { over = true; if (e) free(); plain.stop(); },
  };
}

// How long nobody is heard before somebody else reads. Measured on 28 and 30 December 2026: the natural voice
// has a sentence of 57 letters, 3.6 seconds of speech, after 1.7 seconds and one of 129 letters after at most
// 3.1. A service that does one thing at a time may first write down what the person says, which took up to
// 3.2. So 5 is the first whole number above all that went well. The call that failed took 30.
const SILENT = 5000;
// A voice on the processors of a machine nearby needs its time for each letter: 49 ms on four cores. This is
// enough for two. It works for one person only, so when it is silent it is mostly still at work.
const LETTER = 120;
const ALONE = 30000; // instead of both, where nobody else can read
const BUSY = 2; // seconds that a service may ask for when it is busy, where somebody else can read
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
 * Plays the pieces of a text, one after the other; the next one is made while one is heard.
 * done comes at the end with the pieces that nobody heard because it could not be done, or not
 * soon enough, and with what is left of one that broke off. onSound says when a piece begins to be heard,
 * and when it has ended or waits in the middle. near: the voice runs on processors nearby, so a long piece
 * gets more time. alone: nobody else can read, so each does.
 */
export function playHere(pieces, { voice = "", speed = 1, near = false, alone = false, onSound = () => {} } = {}) {
  const over = new AbortController(), c = context(), texts = breaths(pieces);
  const heard = { peak: 0, sum: 0, n: 0 }; // how loud this voice is
  let now = null, left = texts; // what nobody has heard to its end
  /** Asks for a piece. What is returned waits until it can be heard, and hangs up when that takes too long: a service may do one thing at a time. */
  function make(text) {
    const call = new AbortController(), until = Date.now() + (alone ? ALONE : Math.max(SILENT, near ? text.length * LETTER : 0));
    const how = { heard, seconds: secondsOf(text), asked: performance.now(), patience: alone ? ALONE : SILENT };
    over.signal.addEventListener("abort", () => call.abort(), { once: true });
    const sound = (async () => playable(c, await ask("/say", { headers: { "content-type": "application/json" }, body: JSON.stringify({ text, ...(voice ? { voice } : {}) }) }, call.signal, alone ? undefined : BUSY), speed, how))();
    sound.catch(() => {}); // it is looked at in its turn
    return async () => {
      let timer;
      const late = new Promise((_, no) => { timer = setTimeout(() => no(new NoService()), Math.max(0, until - Date.now())); });
      try { return await Promise.race([sound, late]); } catch (e) { call.abort(); throw e; } finally { clearTimeout(timer); }
    };
  }
  const done = (async () => {
    let next = texts.length ? make(texts[0]) : null;
    await throughSpeaker(c);
    for (let i = 0; i < texts.length; i++) {
      let piece;
      try { piece = await next(); } catch { return over.signal.aborted ? [] : texts.slice(i); }
      if (over.signal.aborted) return [];
      if (c.state !== "running") await Promise.race([c.resume().catch(() => {}), new Promise((r) => setTimeout(r, 1000))]);
      if (c.state !== "running") { over.abort(); return texts.slice(i); } // the browser lets it play nothing
      // A service that does one thing at a time is asked for the next one when it has done this one.
      const after = i + 1 < texts.length && piece.whole.then(() => make(texts[i + 1]), () => {});
      next = async () => (await after)();
      now = piece; left = texts.slice(i);
      const heardNow = readsNow(texts[i]);
      const until = await new Promise((resolve) => {
        over.signal.addEventListener("abort", () => resolve(), { once: true });
        now.begin(resolve, onSound);
        if (!i) sounds++;
        onSound(true);
      });
      onSound(false); heardNow(!over.signal.aborted && until === undefined);
      if (over.signal.aborted) return [];
      left = texts.slice(i + 1);
      if (until !== undefined) return [restOf(texts[i], until), ...texts.slice(i + 1)].filter(Boolean);
    }
    return [];
  })();
  return { done, stop: () => { over.abort(); try { now?.stop(); } catch {} return left; } };
}
