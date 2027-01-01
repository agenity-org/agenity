<!--
  WsAloud — the conversation aloud with one agent: what the person says goes to it after a short
  pause, and what it writes to the person is read out. It goes on whatever tab is open. It listens only
  while nobody reads, so that it does not hear itself. Whoever begins it calls aloud.start
  (lib/aloud.svelte.js). With "hold to record" it listens only while the person holds the button or the
  space bar, and sends when they let go. The live conversation (the sound wave) is the quick one with
  Agenity itself: a shorter pause sends, the person can speak into what is read, and when Agenity connects
  them with somebody else it goes on there. Muted, the microphone is off, and the answers are still read out.
  Three rules hold everywhere. A sentence that somebody finished is sent to whom it was said, whatever
  happens to the microphone afterwards, and the end of the conversation finishes it too. Who presses Mute in
  the middle of one reads it, and can send it. What was not sent the person reads, also when that conversation
  is over: see misses. What they say stands in the chat from its first word on: see bubble. And a browser never listens while something is heard: see settle().
  There is one conversation at a time: who begins it on another device ends this one, see givesWay().

  It has no place of its own on the page. The message box of the Chat has the buttons (TalkButtons), says in
  few words what happens (aloud.says), and above it stands what a person has to know (aloud.lines). Where no
  message box is, the two buttons stand alone at the lower right.
-->
<script>
  let { field = false } = $props(); // the field at the bottom of the page shows the two buttons already
  import { onMount, untrack } from "svelte";
  import { aloud, askWays, waysNow } from "../../lib/aloud.svelte.js";
  import { asMessage, chatAddress, chatOf, fullTitle, itself, ofTheProgram, onNews, page, talksSince } from "../../lib/chats.svelte.js";
  import { holds, spokenLanguage } from "../../lib/talk.js";
  import { HEARD } from "../../lib/speech.js";
  import { readBetween, withoutOwn } from "../../lib/own-words.js";
  import { newId, sends, unsent, writer } from "../../lib/written.svelte.js";
  import { w as words } from "../../words/index.js";
  import TalkButtons from "./TalkButtons.svelte";
  import Button from "../../parts/Button.svelte";
  import { to } from "../../lib/here.svelte.js";

  const LAST_WORDS = 5000; // so long Agenity may take to say that it has connected them
  const TAP = 600; // who holds the button for a shorter time and says nothing has only tapped on it
  const SILENT = 5000; // a microphone from which nothing has come for so long is told

  const t = words.aloud;
  const ways = $derived(waysNow());
  let hearing = $state(""); // what the service does with the sound: listens, hears or writes
  let note = $state("");
  let spoke = false; // the person has said something
  let reads = $state(""); // who is read out at the moment
  let sounds = $state(false); // and is heard: a voice can take a while to begin
  let instead = ""; // the note that says why another voice reads than the chosen one
  let trouble = $state("");
  let rests = $state(false); // nobody has spoken for a while
  let microphone = $state(""); // its name, "" while the page does not hear it itself
  let level = $state(0);
  let heard = $state(false), late = $state(false); // something has come from this microphone, or it takes long
  let language = $state("");
  let hold = $state(false);
  let held = $state.raw(null); // while the person holds the button: { parts, at }, what was said so far, and since when
  let thinks = $state(false); // Agenity has what the person said, and has not answered yet
  let writes = $state(0); // how many of them are still being written down
  let sent = Promise.resolve(); // what is said goes out in its order: this ends when all before it is written down
  let lost = $state.raw([]); // what nobody could write down, see misses(): { to, why }
  const can = $derived({ listen: !!ways?.canListen(language), read: !!ways?.canRead(language) });
  let began = $state(Infinity), begins = 0; // when this one began, by the number of the daemon
  let elsewhere = $state(false); // it ended because it goes on at another device
  let run = 0; // counts the conversations: what comes late belongs to an old one
  let stopEar = null, stopNotices = null, voice = null, line = [], known = null, since = null, quietNews = () => {}, poll;
  let talks = false; // the person is in the middle of a sentence: nobody speaks into it
  let begun = false; // the person has heard the first of what is read
  let unread = null; // what was not read because somebody spoke into it: { by, line }
  let next = "", nextSince, goes; // with whom it goes on after the last words of Agenity, and what of them is old
  const above = $derived(itself()?.name);
  /** Who speaks into what is read is heard. */
  const canInterrupt = () => aloud.live && !hold && can.listen && !aloud.muted && !trouble && ways.interrupts(language);
  /** Whether it listens on while something is read. A browser would write it down, so it does only until the chosen voice is heard. */
  const listensOn = () => canInterrupt() && (!!ways.hears(language) || (!begun && !!ways.reads(language)));

  onMount(() => {
    language = spokenLanguage().now;
    hold = holds();
    askWays();
    aloud.start = start;
    aloud.stop = stop;
    aloud.anew = anew;
    aloud.goesTo = goesTo;
    aloud.mute = mute;
    aloud.quiet = quiet;
    aloud.again = (it) => send(it.body, it.to, null, it);
    aloud.forget = forget;
    aloud.press = press;
    aloud.release = release;
    aloud.opens = (name) => { if (aloud.live && name === above) back(); };
    return stop;
  });
  $effect(() => {
    aloud.listens = can.listen; aloud.reads = can.read;
    if (aloud.agent && ways?.off.listen && ways.off.read) stop();
  });

  // What the message box shows of it.
  const who = $derived(/^(the|your) lead\b/.test(aloud.title) ? t.yourLead : aloud.title);
  const off = $derived(aloud.muted || !!trouble || rests);
  const says = $derived.by(() => {
    if (!aloud.agent) return "";
    if (reads) return (sounds ? t.speaks : t.begins)(who);
    if (held) return t.letGo;
    if (!off && (writes || hearing === "writes")) return t.writes;
    if (thinks && hearing !== "hears") return t.thinks(who);
    return !can.listen ? "" : off ? t.micOff : hold ? t.hold : t.listens;
  });
  const does = $derived(!aloud.agent ? "rests" : reads ? "speaks" : off || (hold && !held) ? "rests" : thinks && hearing !== "hears" ? "thinks" : "listens");
  const deafNow = $derived(off || !!reads || (hold && !held));
  $effect(() => {
    if (!microphone || heard || deafNow) return;
    const t = setTimeout(() => { late = true; }, SILENT);
    return () => clearTimeout(t);
  });
  const lines = $derived([
    ...(elsewhere ? [{ text: t.elsewhere, close: () => { elsewhere = false; } }] : []),
    ...(aloud.agent ? [
      trouble || note,
      rests && !reads && !trouble ? t.rests : "",
    ].filter(Boolean).map((text) => ({ text })) : []),
    ...(aloud.agent && late && !heard && !deafNow ? [{ text: t.silent(microphone), voice: true }] : []), // the settings of the voice help
    ...lost.map((it) => ({ text: t.notWritten(fullTitle(chatOf(it.to) ?? { name: it.to }), it.why), close: () => { lost = lost.filter((l) => l !== it); } })),
  ]);
  $effect(() => { Object.assign(aloud, { says, does, lines, off, hold, held: !!held, speaks: !!reads, hears: hearing === "hears" && !off, level: deafNow ? 0 : level }); });

  const forMe = (m) => !m.by_person && !ofTheProgram(m);
  /** When the last message of a chat came, 0 when it has none, undefined when nobody knows the chat. */
  const lastOf = (agent) => { const chat = chatOf(agent); return chat && (Date.parse(chat.last?.at) || 0); };

  function start(agent, messages, title, { live = false, goesOn = false, after = lastOf(agent) } = {}) {
    const wasMuted = aloud.muted;
    stop();
    if (!ways) return;
    aloud.agent = agent; aloud.title = title; aloud.live = live; aloud.muted = goesOn && wasMuted;
    trouble = note = ""; spoke = rests = elsewhere = false;
    if (!goesOn) tells();
    known = messages && new Set(messages.map((m) => m.id));
    // Without them the list of the chats says up to when they are old: an answer can come before they are read.
    since = after ?? null;
    ways.ready();
    quietNews = onNews(load, { soon: true });
    poll = setInterval(() => { if (ways.waits) askWays(); }, 15000);
    load();
    hear(); // in the click: some browsers listen only then
    const mine = run, before = ways.hears(language);
    // Another one may have been chosen, or be ready now. It takes over as long as nobody has spoken.
    askWays().then(() => {
      if (mine !== run || spoke || hearing === "hears" || ways.hears(language) === before) return;
      note = ""; deaf(); attend();
    });
  }
  /** The other devices of the person hear of it, and give way. */
  async function tells() {
    const mine = ++begins;
    began = Infinity;
    const r = await fetch("/api/v1/speech/begin", { method: "POST" }).catch(() => null);
    const since = r?.ok ? (await r.json().catch(() => null))?.since : 0;
    if (since && mine === begins) began = since;
  }
  /** Two devices in one room would both read each answer, and take the voice of the other one for the person. */
  function givesWay() { deaf(); stop(); elsewhere = true; }
  $effect(() => { if (aloud.agent && talksSince() > began) untrack(givesWay); });

  /** What the person has said by now is still sent. A new conversation does not wait for it. */
  function stop() {
    release();
    run++;
    aloud.agent = reads = microphone = ""; line = []; unread = null; sounds = false;
    aloud.live = aloud.muted = thinks = false; next = ""; clearTimeout(goes);
    quietNews(); clearInterval(poll);
    deaf(true); sent = Promise.resolve(); voice?.stop(); voice = null;
  }

  function goesTo(agent) {
    next = agent; nextSince = lastOf(agent) ?? lastOf(aloud.agent); // whom the list does not have yet has said nothing before that
    clearTimeout(goes); goes = setTimeout(goOn, LAST_WORDS);
  }
  function goOn() {
    if (!next || voice || line.length) return; // it comes back when that is read
    if (talks) { clearTimeout(goes); goes = setTimeout(goOn, 300); return; } // who speaks is not cut off
    if (!aloud.boxes.length) page.turnsTo(next); // who comes back to the Chat finds the one with whom they speak
    start(next, null, fullTitle(chatOf(next) ?? { name: next }), { live: true, goesOn: true, after: nextSince });
  }
  function back() {
    next = ""; clearTimeout(goes);
    if (aloud.agent !== above) start(above, null, above, { live: true, goesOn: true });
  }

  /** What was half said when the microphone goes off is not sent: the person reads it, and can send it. */
  function mute() {
    if (!aloud.agent) return;
    aloud.muted = !aloud.muted && !off; // also where it is off by itself the button turns it on
    trouble = note = "";
    if (!aloud.muted) return attend();
    held = null; deaf("aside"); hearing = ""; level = 0;
    readOut(); // what waited until the person had finished
  }

  /** What the person says stands in the chat from the first words on, and it is the same bubble until the chat has it as a message. */
  function bubble(to) {
    aloud.said.push({ id: newId(), to, by_person: true, body: "", at: new Date().toISOString(), says: true });
    return aloud.said.at(-1);
  }
  function forget(it) { if (it) aloud.said = aloud.said.filter((s) => s.id !== it.id); }

  function hear() {
    if (!aloud.agent || !can.listen || stopEar || aloud.muted || (hold && !held) || (voice && !listensOn())) return;
    const mine = held, to = aloud.agent, now = run; // mine is null when nothing is held
    let before = sent.then(() => { before = null; }); // while something that was said earlier is still being written down
    rests = false; hearing = "";
    let current = null; // the bubble of the sentence whose words come, or wait for the last of them: the next one has none before
    const says = () => (mine ? (mine.bubble ??= bubble(to)) : (current ??= bubble(to)));
    const clear = () => { forget(current); current = null; };
    const ear = ways.listen({
      language,
      whole: hold,
      live: aloud.live,
      shows: true,
      over: () => sounds,
      onWords: (words, when) => {
        const w = mine ? words : theirs(words, when, true);
        if (!w) return false; // asked again with the next answer of the service
        spoke = true;
        if (!hearing) { talks = true; interrupted(); } // else onState says whether it is the person
        says().body = [...(mine?.parts ?? []), w].join(" ");
      },
      // left: the microphone went off after that, and another one may be open now.
      onSaid: (words, left, how, when) => {
        const w = mine ? words : theirs(words, when), it = mine ? mine.bubble : current;
        current = null;
        if (!w) { forget(it); if (!left) talks = hearing === "hears"; if (now === run) readsOn(); return; }
        spoke = true; unread = null;
        if (how === "aside") return misses(to, t.turnedOff, [...(mine?.parts ?? []), w].join(" "), it, true);
        if (!left) { talks = hearing === "hears"; note = ""; } // they may be in the middle of the next one
        if (mine) { mine.parts.push(w); says().body = mine.parts.join(" "); return; }
        if (it) it.body = w;
        if (before) { writes++; before.then(() => { writes--; send(w, to, now, it); }); } else send(w, to, now, it);
        readOut();
      },
      // When another one takes over, what the person was saying is lost, and nobody waits for its end.
      onListener: () => { hearing = ""; clear(); if (stopEar) { talks = false; queueMicrotask(settle); } },
      onState: (s, middle) => {
        if (s === "listens" && !middle) { clear(); unread = null; } // in the end there was no word in it
        hearing = s; talks = s === "hears";
        if (talks) interrupted(); else if (s === "listens") readOut();
      },
      onMicrophone: (name) => { if (name !== microphone) heard = late = false; microphone = name || "the microphone"; },
      onLevel: (l) => { level = l; if (l > HEARD) heard = true; },
      onNote: (w) => { if (now === run) note = w; else misses(to, w); },
      onQuiet: () => { talks = false; clear(); if (mine) release(); else { stopEar = null; rests = true; } },
      onTrouble: (why) => { clear(); if (now !== run) return misses(to, why); talks = false; trouble = why; if (mine) release(); else { stopEar = null; queueMicrotask(readOut); } },
    });
    stopEar = {
      finish: ear.finish,
      leave(says) {
        if (!says) clear();
        return Promise.resolve(ear.leave(says)).then(clear);
      },
    };
  }
  /** The first of what is read is heard now, so a browser does not listen any more. It only notices that somebody speaks. */
  function mind() {
    if (ways.hears(language)) return;
    stopEar?.leave(); stopEar = null;
    // Not before: it first measures how loud the voice is in the microphone.
    if (canInterrupt()) stopNotices ??= ways.notices(quiet);
  }
  /** After each change of who listens: a browser does not while something is heard, and what waited for the person is read. */
  function settle() { if (voice && begun) mind(); else readOut(); }
  /** Listens again, also in the middle of what is read. */
  function attend() { hear(); settle(); }
  /** Who speaks before a word was heard gets the answer when they have finished. */
  function interrupted() {
    if (!voice) return;
    if (!begun) return voice.stop();
    const left = voice.stop();
    if (unread?.by === voice) return;
    unread = { by: voice, line: [...(left.length ? [{ body: left.join("\n") }] : []), ...line] };
    line = [];
  }
  /** What the person has said, without what this page read out at that time. sofar: they may still speak. */
  function theirs(words, when, sofar) {
    return when ? withoutOwn(words, readBetween(when.from, when.to), when.sound, sofar) : words;
  }
  /** It was the page itself that was heard: it goes on with the sentence in which it stopped. */
  function readsOn() {
    if (talks) return; // who speaks by now is answered first
    if (unread) line = [...unread.line, ...line];
    unread = null;
    readOut();
  }

  /** The person holds the button. Nobody is read out at the same time. */
  function press() {
    if (!hold || !aloud.agent || !can.listen || held || aloud.muted) return;
    line = []; unread = null; voice?.stop(); voice = null; sounds = false; deaf();
    reads = trouble = note = "";
    held = { parts: [], at: Date.now() };
    hear();
  }
  /** They let go: what they have said goes to the lead as one message. */
  async function release() {
    const mine = held, ear = stopEar, to = aloud.agent, now = run, before = sent;
    if (!mine) return;
    held = stopEar = null;
    const taps = Date.now() - mine.at < TAP;
    writes++;
    let done;
    sent = new Promise((resolve) => { done = resolve; });
    await ear?.finish();
    await before;
    done(); writes--;
    if (mine.parts.length) send(mine.parts.join(" "), to, now, mine.bubble); else forget(mine.bubble);
    if (now !== run) return;
    if (!held) hearing = "";
    if (!mine.parts.length && !trouble && !note && !held) { if (!taps) note = t.nothing; else if (!aloud.live) return stop(); }
    readOut();
  }
  // The space bar holds it too, but not where it types or presses something else.
  const FIELDS = "input, textarea, select, button, a, summary, [contenteditable], [role=dialog]";
  const mySpace = (e) => hold && aloud.agent && e.code === "Space" && (e.target.closest?.("[data-hold]") || !e.target.closest?.(FIELDS));
  function onkeydown(e) { if (mySpace(e)) { e.preventDefault(); if (!e.repeat) press(); } }
  function onkeyup(e) { if (mySpace(e) || (held && e.code === "Space")) { e.preventDefault(); release(); } }
  /** Turns the microphone off. says: what the person is saying ends there, see leave() of listenHere; else it is dropped. */
  function deaf(says) {
    if (stopEar) sent = Promise.all([sent, stopEar.leave(says)]);
    stopNotices?.(); stopEar = stopNotices = null; talks = false;
  }

  /** To whom it was said, and in which conversation: nobody thinks in one that is over. */
  async function send(said, to = aloud.agent, mine = run, it = null) {
    const box = () => aloud.boxes.find((b) => b.name === to);
    Object.assign(it ??= bubble(to), { body: said, says: false, waits: true, unsent: "" });
    const later = () => { forget(it); sends({ to, body: said }, it.id); }; // it waits for the line, with what they wrote before it
    if (unsent(to).some((m) => m.waits)) return later();
    const r = await fetch(chatAddress(to, "messages"), { method: "POST", headers: { "content-type": "application/json" }, body: asMessage(said, undefined, { id: it.id, by: writer() }) }).catch(() => null);
    const answer = await r?.json().catch(() => null);
    if (!answer?.id && !answer?.error) return later(); // what stands in front of Agenity can answer too
    const why = r.ok ? "" : answer.error;
    if (why) return misses(to, why, said, it);
    if (mine === run) thinks = aloud.live && aloud.agent === above;
    if (!box()) return forget(it); // who opens the chat finds it there
    Object.assign(it, { waits: false, id: answer?.id ?? it.id, missed: answer?.missed });
    box().load();
  }
  /** What was said and did not go out: the person reads it, and can send it. */
  function misses(to, why, said = "", it = null, untried = false) {
    if (said) Object.assign(it ?? bubble(to), { body: said, says: false, waits: false, unsent: why, untried });
    else { forget(it); lost = [...lost, { to, why }]; }
  }

  let loads = false, again = false;
  /** While it runs, further calls lead to one more. */
  async function load() {
    if (loads) { again = true; return; }
    loads = true;
    try {
      do { again = false; await loadOnce(); if (again) await new Promise((go) => setTimeout(go, 150)); } while (again && aloud.agent);
    } finally { loads = false; }
  }
  async function loadOnce() {
    const mine = run;
    const r = await fetch(chatAddress(aloud.agent, "messages")).catch(() => null);
    // What Agenity says at once for somebody who is at work is read out as well, see the Conversation.
    const all = r?.ok ? (await r.json().catch(() => null))?.messages?.flatMap((m) => (m.at_once ? [m, { id: `${m.id} at once`, body: m.at_once.text, at: m.at_once.at }] : [m])) : null;
    if (mine !== run || !all) return;
    const fresh = all.filter((m) => (known ? !known.has(m.id) : since !== null && Date.parse(m.at) > since));
    known ??= new Set();
    for (const m of all) known.add(m.id);
    const words = fresh.filter(forMe);
    if (words.length) thinks = false;
    if (!can.read) return;
    line.push(...words);
    readOut();
  }

  async function readOut() {
    if (voice || !line.length || held || talks) return;
    const mine = run;
    begun = false;
    if (listensOn()) hear(); else deaf(); // nothing of the first word is lost when it listens on
    // What nobody has heard a word of stays in the line, see interrupted().
    while (line.length && !talks) {
      const [m] = line;
      if (note === instead && ways.reads(language) === ways.who.speak.name) note = ""; // the chosen one reads again
      reads = who; begun = false;
      const now = voice = ways.read(m.body, language, (w) => { note = instead = w; }, above && aloud.agent !== above ? aloud.agent : "", (on) => {
        sounds = on;
        if (!on || begun) return;
        begun = true; line.shift();
        mind();
      });
      await now.done;
      if (mine !== run || voice !== now) return;
      sounds = false;
      if (!talks && line[0] === m) line.shift(); // nobody could read it out: it stands in the chat
    }
    stopNotices?.(); stopNotices = null;
    voice = null; reads = "";
    if (next) return goOn();
    if (!trouble) hear();
  }
  function quiet() { line = []; unread = null; voice?.stop(); }

  /** Another microphone or language, or how to speak, was chosen. */
  function anew() {
    language = spokenLanguage().now;
    hold = holds(); release();
    microphone = trouble = note = "";
    if (aloud.agent) { deaf(true); attend(); }
  }
</script>

<svelte:window {onkeydown} {onkeyup} onblur={release} />

<p class="unseen" role="status" data-testid="talk-state" data-with={aloud.agent}>{says}{aloud.boxes.length ? "" : lines.map((l) => ` ${l.text}`).join("")}</p>
{#if aloud.agent && !aloud.boxes.length && !field}
  <!-- A page without a field at the bottom: what the field says and stops for the voice stands here. -->
  <div class="edge">
    {#each lines as l (l.text)}
      <p data-testid="talk-line">{l.text} {#if l.close}<Button quiet onclick={l.close}>{words.parts.close}</Button>{:else if l.voice}<Button quiet href={to("me", "voice")}>{t.toVoice}</Button>{/if}</p>
    {/each}
    <div class="pair" role="group" aria-label={t.with(aloud.title)} data-testid="talk-pair">{#if aloud.speaks}<Button sign="halt" label={words.chat.stopReading} title={words.chat.stopReadingKey} onclick={quiet} />{/if}<TalkButtons /></div>
  </div>
{/if}

<style>
  .unseen { position: absolute; width: 1px; height: 1px; margin: 0; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  /* It has a place of its own below the view, so that it covers nothing, and looks like a part of it. */
  .edge { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--s1) var(--s3); padding: var(--s1) var(--s4) var(--s2); }
  .edge p { margin: 0; }
  .pair { display: flex; gap: 2px; padding: 3px; border: var(--size-stroke) solid var(--ink); border-radius: 27px; }
</style>
