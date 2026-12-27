<!--
  TalkAloud — the conversation of Talk, aloud: what the person says goes to the lead after a
  short pause, and what an agent writes to the person is read out. It listens only while it
  is on and nobody reads, so that it does not hear itself.

  scope     the team whose messages these are
  messages  the messages of Talk, the oldest first
  onWords   the words so far, while the person speaks
  onSaid    a whole sentence: send it
-->
<script>
  import { onDestroy, onMount, untrack } from "svelte";
  import { askService } from "../../lib/speech.js";
  import { aloud, listenerSays, spokenLanguage, waysOf } from "../../lib/voice.js";

  let { scope, messages, onWords, onSaid } = $props();
  let ways = $state.raw(null); // after the daemon has said whether there is a service
  let hearing = $state(""); // what the service does with the sound: listens, hears or writes
  let listener = $state("");
  let note = $state("");
  let on = $state(false);
  let reads = $state(""); // who is read out at the moment
  let trouble = $state("");
  let rests = $state(false); // nobody has spoken for a while
  let language = $state("");
  let languages = $state([]);
  const can = $derived({ listen: !!ways?.canListen(language), read: !!ways?.canRead(language) });
  let stopEar = null, voice = null, line = [], known = new Set(), of = "";

  onMount(async () => {
    ({ all: languages, now: language } = spokenLanguage());
    ways = waysOf(await askService());
  });
  onDestroy(off);

  const nameOf = (l) => { try { return new Intl.DisplayNames([navigator.language], { type: "language" }).of(l); } catch { return l; } };
  // Written to the person: it names nobody else whom it went to.
  const forMe = (m) => m.author !== "operator" && !m.reached_nobody && ![m.delivered, m.undelivered, m.failed].some((l) => l?.length);

  function hear() {
    if (!on || !can.listen || stopEar || voice) return;
    rests = false; hearing = "";
    stopEar = ways.listen({ language, onWords, onSaid: (words) => { note = ""; onSaid(words); }, onListener: (name) => { listener = name; }, onState: (s) => { hearing = s; }, onNote: (words) => { hearing = ""; note = words; }, onQuiet: () => { stopEar = null; rests = true; }, onTrouble: (why) => { stopEar = null; trouble = why; if (!can.read) off(); } });
  }
  function deaf() { stopEar?.(); stopEar = null; }

  function start() {
    trouble = note = ""; on = true; of = scope;
    known = new Set(messages.map((m) => m.id));
    ways.ready();
    hear();
  }
  function off() { on = false; reads = ""; line = []; deaf(); voice?.stop(); voice = null; }

  async function readOut() {
    if (voice || !line.length) return;
    deaf();
    while (on && line.length) {
      const m = line.shift();
      reads = m.author;
      voice = ways.read(m.body, language);
      await voice.done;
    }
    voice = null; reads = "";
    if (on && !trouble) hear();
  }
  function quiet() { line = []; voice?.stop(); }

  function speaks(l) {
    language = l;
    try { localStorage.setItem("ws-voice-language", l); } catch {}
    trouble = "";
    if (on && !voice) { deaf(); hear(); }
  }

  $effect(() => {
    const all = messages, team = scope;
    if (!ways) return;
    untrack(() => {
      if (aloud.wanted && !on) { aloud.wanted = false; return start(); }
      if (!on) return;
      const fresh = team === of ? all.filter((m) => !known.has(m.id)) : [];
      of = team;
      for (const m of all) known.add(m.id);
      if (!can.read) return;
      line.push(...fresh.filter(forMe));
      readOut();
    });
  });
</script>

{#if can.listen || can.read}
  <button type="button" class="aloud" class:on aria-pressed={on} onclick={() => (on ? off() : start())} data-testid="talk-aloud">
    {on ? "Stop talking aloud" : can.listen ? "Talk aloud" : "Read answers aloud"}
  </button>
{/if}
{#if on}
  <div class="state" data-testid="talk-aloud-state">
    <span role="status">
      {#if reads}Reading what {reads} wrote.{:else if trouble}{trouble}{:else if rests}Not listening any more: nobody has spoken for a minute.{:else if can.listen}{note ? `${note} ` : ""}{hearing === "hears" ? "You are speaking." : hearing === "writes" ? "Writing down what you said." : "Listening. A short pause sends what you said."}{:else}This browser cannot turn speech into text. It reads the answers to you.{/if}
    </span>
    {#if reads}<button type="button" onclick={quiet}>Stop reading</button>{/if}
    {#if !reads && can.listen && (trouble || rests)}<button type="button" onclick={() => { trouble = ""; hear(); }}>{trouble ? "Try again" : "Listen again"}</button>{/if}
    {#if languages.length > 1}
      <label>Language
        <select value={language} onchange={(e) => speaks(e.currentTarget.value)}>
          {#each languages as l}<option value={l}>{nameOf(l)}</option>{/each}
        </select>
      </label>
    {/if}
    {#if can.listen}<small>{listenerSays(listener)}</small>{/if}
  </div>
{/if}

<style>
  button { font: inherit; font-size: 0.85rem; min-height: 32px; padding: 0.3rem 0.8rem; border-radius: 6px; cursor: pointer; background: transparent; color: var(--fg, #222); border: 1px solid var(--border, #aaa); }
  .aloud.on { border: 2px solid var(--accent, #0a7); font-weight: 600; }
  .state { order: 9; flex-basis: 100%; display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem 0.8rem; font-size: 0.85rem; }
  small { flex-basis: 100%; color: var(--fg-muted, #666); }
  @media (max-width: 700px) { button { min-height: 40px; } }
</style>

