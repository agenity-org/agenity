<!--
  WsAloud — the conversation aloud, in a line at the bottom of the page: what the person says goes
  to the lead of the team after a short pause, and what an agent writes to the person is read out.
  It goes on whatever tab is open. It listens only while nobody reads, so that it does not hear
  itself. Whoever begins it calls aloud.start (lib/aloud.svelte.js). With "hold to record" it
  listens only while the person holds the button or the space bar, and sends when they let go.

  Props:
    onsettings()   the person wants another microphone, language or voice
-->
<script>
  import { onMount, tick } from "svelte";
  import { aloud, askWays, waysNow } from "../../lib/aloud.svelte.js";
  import { NO_ANSWER } from "../../lib/answer.js";
  import { holds, spokenLanguage } from "../../lib/talk.js";
  import { listenerSays } from "../../lib/voice.js";
  import MicLevel from "./MicLevel.svelte";

  let { onsettings = () => {} } = $props();
  const ways = $derived(waysNow());
  let hearing = $state(""); // what the service does with the sound: listens, hears or writes
  let listener = $state("");
  let note = $state("");
  let words = $state(""); // what the person says, or has said last
  let unsent = $state("");
  let reads = $state(""); // who is read out at the moment
  let trouble = $state("");
  let rests = $state(false); // nobody has spoken for a while
  let microphone = $state(""); // its name, "" while the page does not hear it itself
  let level = $state(0);
  let language = $state("");
  let hold = $state(false);
  let held = $state.raw(null); // while the person holds the button: { parts }, what was said so far
  let writes = $state(0); // how many of them are still being written down
  let sent = Promise.resolve(); // they go to the lead in their order
  let button = $state();
  const can = $derived({ listen: !!ways?.canListen(language), read: !!ways?.canRead(language) });
  let run = 0; // counts the conversations: what comes late belongs to an old one
  let stopEar = null, voice = null, line = [], known = null, stream = null, poll;

  onMount(() => {
    language = spokenLanguage().now;
    hold = holds();
    askWays();
    aloud.start = start;
    aloud.stop = stop;
    aloud.anew = anew;
    return stop;
  });
  $effect(() => {
    aloud.listens = can.listen; aloud.reads = can.read;
    if (aloud.team && ways?.off.listen && ways.off.read) stop();
  });

  const at = (what) => `/api/v1/teams/${encodeURIComponent(aloud.team)}/${what}`;
  // Written to the person: it names nobody else whom it went to, and is no line of Agenity.
  const forMe = (m) => m.author !== "operator" && m.kind !== "alert:shift" && !m.reached_nobody && ![m.delivered, m.undelivered, m.failed].some((l) => l?.length);

  function start(team, messages) {
    stop();
    if (!ways) return;
    aloud.team = team;
    trouble = note = words = unsent = "";
    if (hold) tick().then(() => button?.focus()); // then the space bar is not that of what was clicked
    known = messages && new Set(messages.map((m) => m.id));
    ways.ready();
    let token = "";
    try { token = localStorage.getItem("chepherd-token") || ""; } catch {}
    stream = new EventSource(at("stream") + (token ? "?token=" + encodeURIComponent(token) : ""));
    stream.addEventListener("tick", load);
    stream.onopen = load; // what came while it was not there, at the start and after a break
    poll = setInterval(() => { load(); if (ways.waits) askWays(); }, 15000); // for a stream that broke
    load();
    hear(); // in the click: some browsers listen only then
    const mine = run, before = ways.hears(language);
    // Another one may have been chosen, or be ready now. It takes over as long as nobody has spoken.
    askWays().then(() => {
      if (mine !== run || words || hearing === "hears" || ways.hears(language) === before) return;
      note = ""; deaf(); hear();
    });
  }
  function stop() {
    run++;
    aloud.team = reads = microphone = ""; line = []; held = null;
    stream?.close(); clearInterval(poll);
    deaf(); voice?.stop(); voice = null;
  }

  function hear() {
    if (!aloud.team || !can.listen || stopEar || voice || (hold && !held)) return;
    const mine = held; // null when nothing is held
    rests = false; hearing = "";
    stopEar = ways.listen({
      language,
      whole: hold,
      onWords: (w) => { if (held === mine) words = [...(mine?.parts ?? []), w].join(" "); },
      onSaid: (w) => { note = ""; if (mine) mine.parts.push(w); else send(w); },
      onListener: (name) => { listener = name; },
      onState: (s) => { hearing = s; },
      onMicrophone: (name) => { microphone = name || "the microphone"; },
      onLevel: (l) => { level = l; },
      onNote: (w) => { hearing = ""; note = w; },
      onQuiet: () => { if (mine) release(); else { stopEar = null; rests = true; } },
      onTrouble: (why) => { trouble = why; if (mine) release(); else stopEar = null; },
    });
  }

  /** The person holds the button. Nobody is read out at the same time. */
  function press() {
    if (!hold || !aloud.team || !can.listen || held) return;
    line = []; voice?.stop(); voice = null;
    reads = trouble = note = words = "";
    held = { parts: [] };
    hear();
  }
  /** They let go: what they have said goes to the lead as one message. */
  async function release() {
    const mine = held, ear = stopEar, now = run, before = sent;
    if (!mine) return;
    held = stopEar = null;
    writes++;
    let done;
    sent = new Promise((resolve) => { done = resolve; });
    await ear?.finish();
    await before;
    done(); writes--;
    if (now !== run) return;
    if (!held) hearing = "";
    if (mine.parts.length) send(mine.parts.join(" "));
    else if (!trouble && !note && !held) note = "Nothing was heard.";
    readOut();
  }
  // The space bar holds it too, but not where it types or presses something else.
  const FIELDS = "input, textarea, select, button, a, summary, [contenteditable], [role=dialog]";
  const mySpace = (e) => hold && aloud.team && e.code === "Space" && (e.target === button || !e.target.closest?.(FIELDS));
  function onkeydown(e) { if (mySpace(e)) { e.preventDefault(); if (!e.repeat) press(); } }
  function onkeyup(e) { if (mySpace(e) || (held && e.code === "Space")) { e.preventDefault(); release(); } }
  // Enter, or a program that presses buttons for the person, cannot hold it: once begins, once more ends.
  function onclick(e) { if (e.detail === 0) { if (held) release(); else press(); } }
  function deaf() { stopEar?.(); stopEar = null; }

  async function send(said) {
    const mine = run;
    words = said; unsent = "";
    const r = await fetch(at("messages"), { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ author: "operator", body: said }) }).catch(() => null);
    const answer = await r?.json().catch(() => null);
    if (mine !== run) return;
    if (!r?.ok) { unsent = said; note = `That was not sent. ${answer?.error || NO_ANSWER}`; return; }
    const off = answer?.stopped || [];
    if (off.length) note = `${off.join(", ")} ${off.length > 1 ? "are stopped. Start them" : "is stopped. Start it"}, then speak again.`;
  }

  async function load() {
    const mine = run;
    const r = await fetch(at("messages")).catch(() => null);
    const all = r?.ok ? (await r.json().catch(() => null))?.messages : null;
    if (mine !== run || !all) return;
    const fresh = known ? all.filter((m) => !known.has(m.id)) : [];
    known ??= new Set();
    for (const m of all) known.add(m.id);
    if (!can.read) return;
    line.push(...fresh.filter(forMe));
    readOut();
  }

  async function readOut() {
    if (voice || !line.length || held) return;
    const mine = run;
    deaf();
    while (line.length) {
      const m = line.shift();
      reads = m.author;
      const now = voice = ways.read(m.body, language, (w) => { note = w; });
      await now.done;
      if (mine !== run || voice !== now) return;
    }
    voice = null; reads = "";
    if (!trouble) hear();
  }
  function quiet() { line = []; voice?.stop(); }

  /** Another microphone or language, or how to speak, was chosen. */
  function anew() {
    language = spokenLanguage().now;
    hold = holds(); held = null;
    microphone = trouble = note = "";
    if (aloud.team && !voice) { deaf(); hear(); }
  }
</script>

<svelte:window {onkeydown} {onkeyup} onblur={release} />

{#if aloud.team}
  <section class="aloud" aria-label="Speaking with your lead" data-testid="talk-aloud-state">
    <span>Speaking with the lead of <strong>{aloud.team}</strong></span>
    <span role="status">
      {#if reads}Reading what {reads} wrote.{:else if trouble}{trouble}{:else if rests}Not listening any more: nobody has spoken for a minute.{:else if can.listen}{note ? `${note} ` : ""}{held ? "Listening. Let go to send." : writes ? "Writing down what you said." : hold ? "Hold the button or the space bar while you speak." : hearing === "hears" ? "You are speaking." : hearing === "writes" ? "Writing down what you said." : "Listening. A short pause sends what you said."}{:else}{ways?.off.listen ? "" : "This browser cannot turn speech into text. "}It reads the answers to you.{/if}
    </span>
    {#if words && !reads}<q>{words}</q>{/if}
    {#if unsent}<button type="button" onclick={() => { note = ""; send(unsent); }}>Send it again</button>{/if}
    {#if reads}<button type="button" onclick={quiet}>Stop reading</button>{/if}
    {#if !reads && can.listen && (trouble || rests)}<button type="button" onclick={() => { trouble = note = ""; hear(); }}>{trouble ? "Try again" : "Listen again"}</button>{/if}
    {#if can.listen && microphone && !trouble}{#key microphone}<MicLevel {level} name={microphone} rests={!!reads || rests || (hold && !held)} />{/key}{/if}
    <button type="button" onclick={onsettings}>Voice settings</button>
    <button type="button" onclick={stop}>Stop</button>
    {#if can.listen}<small>{listenerSays(listener)}</small>{/if}
    {#if hold && can.listen}
      <!-- the last row, so that it stays where it is when the words above it change -->
      <div>
      <button bind:this={button} class="hold" class:held={!!held} type="button" {onclick} onpointerdown={(e) => { if (e.button === 0) { e.currentTarget.setPointerCapture?.(e.pointerId); press(); } }}
        onpointerup={release} onpointercancel={release} oncontextmenu={(e) => e.preventDefault()}>Hold to talk</button>
      </div>
    {/if}
  </section>
{/if}

<style>
  .aloud {
    flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; justify-content: center; text-align: center; gap: 0.3rem 0.8rem;
    padding: 0.5rem 0.8rem; font-size: 0.85rem; color: var(--calm-fg);
    background: color-mix(in srgb, var(--calm-accent) 14%, var(--calm-surface)); border-top: 1px solid var(--calm-border);
  }
  q { flex-basis: 100%; text-align: center; max-height: 3.2em; overflow: auto; }
  small { flex-basis: 100%; text-align: center; }
  button { font: inherit; min-height: 32px; padding: 0.3rem 0.8rem; border-radius: 6px; cursor: pointer; color: var(--calm-fg); background: var(--calm-surface); border: 1px solid var(--calm-border-strong); }
  div { flex-basis: 100%; }
  .hold { width: 100%; max-width: 24rem; min-height: 44px; font-weight: 700; touch-action: none; user-select: none; -webkit-user-select: none; border-color: var(--calm-accent); }
  .held { color: #06121f; background: var(--calm-accent); }
  @media (max-width: 700px) { button { min-height: 40px; } .hold { min-height: 56px; } }
</style>
