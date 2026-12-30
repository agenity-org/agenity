<!--
  WsAloud — the conversation aloud with one agent, in a line at the bottom of the page: what the
  person says goes to it after a short pause, and what it writes to the person is read out.
  It goes on whatever tab is open. It listens only while nobody reads, so that it does not hear
  itself. Whoever begins it calls aloud.start (lib/aloud.svelte.js). With "hold to record" it
  listens only while the person holds the button or the space bar, and sends when they let go.
  The live conversation (the sound wave) is the quick one with Agenity itself: a shorter pause
  sends, the person can speak into what is read, and when Agenity connects them with somebody
  else it goes on there. Muted, the microphone is off, and the answers are still read out.
  Three rules hold everywhere. A sentence that somebody finished is sent to whom it was said, whatever
  happens to the microphone afterwards, and Stop finishes it too. Who presses Mute in the middle of one
  reads it, and can send it. What was not sent the person reads, also when that conversation is over: see lost. And a
  browser never listens while something is heard: see settle().

  Props:
    onsettings()   the person wants another microphone, language or voice
-->
<script>
  import { onMount, tick } from "svelte";
  import { aloud, askWays, waysNow } from "../../lib/aloud.svelte.js";
  import { NO_ANSWER } from "../../lib/answer.js";
  import { asMessage, chatAddress, chatOf, choose, fullTitle, itself, onNews } from "../../lib/chats.svelte.js";
  import { holds, spokenLanguage } from "../../lib/talk.js";
  import { listenerSays } from "../../lib/voice.js";
  import Icon from "../Icon.svelte";
  import MicLevel from "./MicLevel.svelte";

  const LAST_WORDS = 5000; // so long Agenity may take to say that it has connected them

  let { onsettings = () => {} } = $props();
  const ways = $derived(waysNow());
  let hearing = $state(""); // what the service does with the sound: listens, hears or writes
  let listener = $state("");
  let note = $state("");
  let words = $state(""); // what the person says, or has said last
  let unsent = $state("");
  let reads = $state(""); // who is read out at the moment
  let sounds = $state(false); // and is heard: a voice can take a while to begin
  let instead = $state(""); // why another voice reads than the chosen one
  let trouble = $state("");
  let rests = $state(false); // nobody has spoken for a while
  let microphone = $state(""); // its name, "" while the page does not hear it itself
  let level = $state(0);
  let language = $state("");
  let hold = $state(false);
  let held = $state.raw(null); // while the person holds the button: { parts }, what was said so far
  let thinks = $state(false); // Agenity has what the person said, and has not answered yet
  let writes = $state(0); // how many of them are still being written down
  let sent = Promise.resolve(); // what is said goes out in its order: this ends when all before it is written down
  let lost = $state.raw([]); // what did not go out and has no place in the line, see misses(): { to, why, said, first }
  let button = $state();
  const can = $derived({ listen: !!ways?.canListen(language), read: !!ways?.canRead(language) });
  let run = 0; // counts the conversations: what comes late belongs to an old one
  let stopEar = null, stopNotices = null, voice = null, line = [], known = null, since = null, quietNews = () => {}, poll;
  let talks = false; // the person is in the middle of a sentence: nobody speaks into it
  let begun = false; // the person has heard the first of what is read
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
    return stop;
  });
  $effect(() => {
    aloud.listens = can.listen; aloud.reads = can.read;
    if (aloud.agent && ways?.off.listen && ways.off.read) stop();
  });

  const forMe = (m) => !m.by_person && m.kind !== "shift"; // that is a line of Agenity
  /** When the last message of a chat came, 0 when it has none, undefined when nobody knows the chat. */
  const lastOf = (agent) => { const chat = chatOf(agent); return chat && (Date.parse(chat.last?.at) || 0); };

  function start(agent, messages, title, { live = false, goesOn = false, after = lastOf(agent) } = {}) {
    const wasMuted = aloud.muted;
    stop();
    if (!ways) return;
    aloud.agent = agent; aloud.title = title; aloud.live = live; aloud.muted = goesOn && wasMuted;
    trouble = note = words = unsent = "";
    if (hold) tick().then(() => button?.focus()); // then the space bar is not that of what was clicked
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
      if (mine !== run || words || hearing === "hears" || ways.hears(language) === before) return;
      note = ""; deaf(); attend();
    });
  }
  /** What the person has said by now is still sent. A new conversation does not wait for it. */
  function stop() {
    release();
    run++;
    aloud.agent = reads = microphone = ""; line = []; sounds = false;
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
    start(next, null, fullTitle(chatOf(next) ?? { name: next }), { live: true, goesOn: true, after: nextSince });
  }
  function back() { choose(above); start(above, null, above, { live: true, goesOn: true }); }

  /** What was half said when the microphone goes off is not sent: the person reads it, and can send it. */
  function mute() {
    if (!aloud.agent) return;
    aloud.muted = !aloud.muted;
    trouble = note = "";
    if (!aloud.muted) return attend();
    held = null; deaf("aside"); hearing = ""; level = 0;
    readOut(); // what waited until the person had finished
  }

  function hear() {
    if (!aloud.agent || !can.listen || stopEar || aloud.muted || (hold && !held) || (voice && !listensOn())) return;
    const mine = held, to = aloud.agent, now = run; // mine is null when nothing is held
    let before = sent.then(() => { before = null; }); // while something that was said earlier is still being written down
    rests = false; hearing = "";
    stopEar = ways.listen({
      language,
      whole: hold,
      live: aloud.live,
      over: () => sounds,
      onWords: (w) => { talks = true; interrupted(); if (held === mine) words = [...(mine?.parts ?? []), w].join(" "); },
      // left: the microphone went off after that, and another one may be open now.
      onSaid: (w, left, how) => {
        if (how === "aside") return misses(to, "You turned the microphone off while you spoke.", [...(mine?.parts ?? []), w].join(" "), true);
        if (!left) { talks = hearing === "hears"; note = ""; } // they may be in the middle of the next one
        if (mine) return mine.parts.push(w);
        if (before) { writes++; before.then(() => { writes--; send(w, to, now); }); } else send(w, to, now);
        readOut();
      },
      // When another one takes over, what the person was saying is lost, and nobody waits for its end.
      onListener: (name) => { listener = name; hearing = ""; if (stopEar) { talks = false; queueMicrotask(settle); } },
      onState: (s) => {
        hearing = s; talks = s === "hears";
        if (talks) interrupted(); else if (s === "listens") readOut();
      },
      onMicrophone: (name) => { microphone = name || "the microphone"; },
      onLevel: (l) => { level = l; },
      onNote: (w) => { if (now === run) note = w; else misses(to, w); },
      onQuiet: () => { talks = false; if (mine) release(); else { stopEar = null; rests = true; } },
      onTrouble: (why) => { if (now !== run) return misses(to, why); talks = false; trouble = why; if (mine) release(); else { stopEar = null; queueMicrotask(readOut); } },
    });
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
  function interrupted() { if (voice) { if (begun) quiet(); else voice.stop(); } }

  /** The person holds the button. Nobody is read out at the same time. */
  function press() {
    if (!hold || !aloud.agent || !can.listen || held || aloud.muted) return;
    line = []; voice?.stop(); voice = null; sounds = false; deaf();
    reads = trouble = note = words = "";
    held = { parts: [] };
    hear();
  }
  /** They let go: what they have said goes to the lead as one message. */
  async function release() {
    const mine = held, ear = stopEar, to = aloud.agent, now = run, before = sent;
    if (!mine) return;
    held = stopEar = null;
    writes++;
    let done;
    sent = new Promise((resolve) => { done = resolve; });
    await ear?.finish();
    await before;
    done(); writes--;
    if (mine.parts.length) send(mine.parts.join(" "), to, now);
    if (now !== run) return;
    if (!held) hearing = "";
    if (!mine.parts.length && !trouble && !note && !held) note = "Nothing was heard.";
    readOut();
  }
  // The space bar holds it too, but not where it types or presses something else.
  const FIELDS = "input, textarea, select, button, a, summary, [contenteditable], [role=dialog]";
  const mySpace = (e) => hold && aloud.agent && e.code === "Space" && (e.target === button || !e.target.closest?.(FIELDS));
  function onkeydown(e) { if (mySpace(e)) { e.preventDefault(); if (!e.repeat) press(); } }
  function onkeyup(e) { if (mySpace(e) || (held && e.code === "Space")) { e.preventDefault(); release(); } }
  // Enter, or a program that presses buttons for the person, cannot hold it: once begins, once more ends.
  function onclick(e) { if (e.detail === 0) { if (held) release(); else press(); } }
  /** Turns the microphone off. says: what the person is saying ends there, see leave() of listenHere; else it is dropped. */
  function deaf(says) {
    if (stopEar) sent = Promise.all([sent, stopEar.leave(says)]);
    stopNotices?.(); stopEar = stopNotices = null; talks = false;
  }

  /** To whom it was said, in which conversation: when that is over, the line shows nothing of it. */
  async function send(said, to = aloud.agent, mine = run) {
    if (mine === run) { words = said; unsent = ""; }
    const r = await fetch(chatAddress(to, "messages"), { method: "POST", headers: { "content-type": "application/json" }, body: asMessage(said) }).catch(() => null);
    const answer = await r?.json().catch(() => null);
    const why = r?.ok ? "" : answer?.error || NO_ANSWER;
    if (mine !== run) return why && misses(to, why, said);
    if (why) { unsent = said; note = `That was not sent. ${why}`; return; }
    thinks = aloud.live && aloud.agent === above;
    if (answer?.stopped) note = `${aloud.agent} is stopped. Start it, then speak again.`;
  }
  /** What does not belong into the line: that conversation is over, or the person decides. */
  function misses(to, why, said = "", first = false) { lost = [...lost, { to, why, said, first }]; }
  const forget = (it) => { lost = lost.filter((l) => l !== it); };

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
    const all = r?.ok ? (await r.json().catch(() => null))?.messages : null;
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
      reads = aloud.title; instead = ""; begun = false;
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
  function quiet() { line = []; voice?.stop(); }

  /** Another microphone or language, or how to speak, was chosen. */
  function anew() {
    language = spokenLanguage().now;
    hold = holds(); release();
    microphone = trouble = note = "";
    if (aloud.agent) { deaf(true); attend(); }
  }
</script>

<svelte:window {onkeydown} {onkeyup} onblur={release} />

{#if aloud.agent}
  <section class="aloud" aria-label={`Speaking with ${aloud.title}`} data-testid="talk-aloud-state">
    <span>Speaking with <strong>{aloud.title}</strong></span>
    <span role="status">
      {#if reads}{!sounds ? `${reads} has answered. You will hear it in a moment.` : aloud.live && !hold ? `${reads} speaks.${aloud.muted ? " Your microphone is off." : canInterrupt() ? " You can interrupt." : ""}` : `Reading what ${reads} wrote.`}{instead ? ` ${instead}` : ""}{:else if trouble}{trouble}{:else if aloud.muted}{note ? `${note} ` : ""}{thinks ? `${aloud.title} thinks. ` : ""}Your microphone is off.{:else if rests}Not listening any more: nobody has spoken for a minute.{:else if can.listen}{note ? `${note} ` : ""}{held ? "Listening. Let go to send." : writes ? "Writing down what you said." : hold ? "Hold the button or the space bar while you speak." : hearing === "hears" ? "You are speaking." : hearing === "writes" ? "Writing down what you said." : thinks ? `${aloud.title} thinks.` : "Listening. A short pause sends what you said."}{:else}{note ? `${note} ` : ""}{ways?.off.listen ? "" : "This browser cannot turn speech into text. "}It reads the answers to you.{/if}
    </span>
    {#if words && !reads}<q>{words}</q>{/if}
    {#if unsent}<button type="button" onclick={() => { note = ""; send(unsent); }}>Send it again</button>{/if}
    {#if reads}<button type="button" onclick={quiet}>Stop reading</button>{/if}
    {#if can.listen}<button type="button" class="mute" aria-pressed={aloud.muted} onclick={mute} data-testid="talk-mute"><Icon name={aloud.muted ? "muted" : "mic"} size={16} />{aloud.muted ? "Unmute" : "Mute"}</button>{/if}
    {#if !reads && !aloud.muted && can.listen && (trouble || rests)}<button type="button" onclick={() => { trouble = note = ""; hear(); }}>{trouble ? "Try again" : "Listen again"}</button>{/if}
    {#if can.listen && microphone && !trouble}{#key microphone}<MicLevel {level} name={microphone} rests={!!reads || rests || aloud.muted || (hold && !held)} />{/key}{/if}
    {#if aloud.live && above && aloud.agent !== above}<button type="button" onclick={back}>Back to {above}</button>{/if}
    <button type="button" onclick={onsettings}>Voice settings</button>
    <button type="button" onclick={stop}>Stop</button>
    {#if can.listen}<small>{listenerSays(listener)}</small>{/if}
    {#if hold && can.listen && !aloud.muted}
      <!-- the last row, so that it stays where it is when the words above it change -->
      <div>
      <button bind:this={button} class="hold" class:held={!!held} type="button" {onclick} onpointerdown={(e) => { if (e.button === 0) { e.currentTarget.setPointerCapture?.(e.pointerId); press(); } }}
        onpointerup={release} onpointercancel={release} oncontextmenu={(e) => e.preventDefault()}>Hold to talk</button>
      </div>
    {/if}
  </section>
{/if}
{#each lost as it (it)}
  <section class="aloud" aria-label="What did not arrive" data-testid="talk-lost">
    <span role="alert">What you said to {fullTitle(chatOf(it.to) ?? { name: it.to })} was not {it.said ? "sent" : "written down"}. {it.why}</span>
    {#if it.said}
      <q>{it.said}</q>
      <button type="button" onclick={() => { forget(it); send(it.said, it.to, null); }}>{it.first ? "Send it" : "Send it again"}</button>
    {/if}
    <button type="button" onclick={() => forget(it)}>Close</button>
  </section>
{/each}

<style>
  .aloud {
    flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; text-align: center; gap: 0.3rem 0.8rem;
    padding: 0.5rem 0.8rem; font-size: 0.85rem; color: var(--calm-fg);
    background: color-mix(in srgb, var(--calm-accent) 14%, var(--calm-surface)); border-top: 1px solid var(--calm-border);
  }
  q { flex-basis: 100%; text-align: center; max-height: 3.2em; overflow: auto; }
  small { flex-basis: 100%; text-align: center; }
  button { font: inherit; min-height: 32px; padding: 0.3rem 0.8rem; border-radius: 6px; cursor: pointer; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); }
  .mute { display: inline-flex; align-items: center; gap: 0.35rem; font-weight: 600; }
  .mute[aria-pressed="true"] { color: var(--calm-on-primary); background: var(--calm-primary); border-color: var(--calm-primary); }
  div { flex-basis: 100%; }
  .hold { width: 100%; max-width: 24rem; min-height: 44px; font-weight: 700; touch-action: none; user-select: none; -webkit-user-select: none; border-color: var(--calm-accent); }
  .held { color: var(--calm-on-primary); background: var(--calm-primary); }
  @media (max-width: 700px) { button { min-height: 40px; } .hold { min-height: 56px; } }
</style>
