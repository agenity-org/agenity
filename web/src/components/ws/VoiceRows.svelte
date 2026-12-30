<!--
  VoiceRows: how a person talks in this browser, one row for each thing: microphone, speakers,
  language, who listens, hold to record, style and speed. Each choice counts at once and stays in
  the browser (lib/devices.js, lib/talk.js). Which voice it is stands below, in SetupVoice. That
  also keeps who listens, because the daemon has to know it.

  Props:
    listener           what SetupVoice.whoListens() says
    onlisten(browser)  this browser shall listen, or the chosen voice itself
-->
<script>
  import { onDestroy, onMount, tick } from "svelte";
  import { aloud, askWays, waysNow } from "../../lib/aloud.svelte.js";
  import { canChooseSpeaker, canHearChosen, choose, chosen, devicesOf, idOf } from "../../lib/devices.js";
  import { canRecord, lookAt, mayPlay } from "../../lib/speech.js";
  import { browserVoices, holds, languageName, sample, SPEEDS, speed, spokenLanguage, style, takeHold, takeLanguage, takeSpeed, takeStyle } from "../../lib/talk.js";
  import { browserCan } from "../../lib/voice.js";
  import MicLevel from "./MicLevel.svelte";

  let { listener = null, onlisten = () => {} } = $props();

  const SHOWS = 15000; // so long the bar moves after a choice
  const EMPTY = { all: [], standard: "", id: "", missing: "" };
  let ears = $state.raw(EMPTY), speakers = $state.raw(EMPTY);
  let language = $state(""), languages = $state.raw([]);
  let hold = $state(holds()), fast = $state(speed()), looks = $state("");
  let known = $state(0); // counts how often the browser has told its voices
  let name = $state(""), level = $state(0), trouble = $state("");
  let lists = $state({}); // of the devices, by their kind
  let stopLook = null, stopVoice = null, timer;

  const ways = $derived(waysNow());
  const reader = $derived(ways?.reads(language) ?? ""); // "" is the browser
  const styles = $derived.by(() => {
    known;
    return reader ? ways.who.speak.voices.map((v) => ({ id: v, name: v[0].toUpperCase() + v.slice(1) })) : browserVoices(language).map((v) => ({ id: v.name, name: v.name }));
  });
  // In a language that the voice does not know the browser listens anyway. One that cannot listen
  // gets the row only to undo what was chosen in another one.
  const ear = $derived(listener && (browserCan().listens || listener.browser) && (!listener.languages.length || listener.languages.includes(language.split("-")[0].toLowerCase())) ? listener : null);
  const other = $derived(!!ways && (!!ways.hears(language) || canHearChosen())); // another microphone than the standard one

  $effect(() => { looks = styles.some((s) => s.id === style(reader, language)) ? style(reader, language) : styles[0]?.id ?? ""; });

  async function load() {
    const one = async (kind) => { const id = await idOf(kind); return { ...(await devicesOf(kind)), id, missing: chosen(kind).id && !id ? chosen(kind).name || "Your choice" : "" }; };
    [ears, speakers] = [await one("audioinput"), await one("audiooutput")];
  }
  onMount(() => {
    ({ all: languages, now: language } = spokenLanguage());
    if (!waysNow()) askWays();
    load();
    const media = navigator.mediaDevices, synth = globalThis.speechSynthesis, tells = () => { known++; };
    media?.addEventListener?.("devicechange", load);
    synth?.addEventListener?.("voiceschanged", tells);
    return () => { media?.removeEventListener?.("devicechange", load); synth?.removeEventListener?.("voiceschanged", tells); };
  });
  onDestroy(() => { deaf(); stopVoice?.(); });

  function deaf() { clearTimeout(timer); stopLook?.(); stopLook = null; name = ""; }
  /** Opens the microphone for a moment: the bar moves, and the browser tells the names of the devices. */
  function look(then = () => {}) {
    deaf();
    trouble = ""; level = 0;
    mayPlay(); // in this click, else the browser measures nothing
    stopLook = lookAt({
      onMicrophone: async (n) => { name = n || "the microphone"; await load(); then(); },
      onLevel: (l) => { level = l; },
      onTrouble: (why) => { deaf(); trouble = why; },
    });
    timer = setTimeout(deaf, SHOWS);
  }
  /** The browser asks the person first, and only then there are names to choose from. */
  const ask = (kind) => look(async () => { await tick(); lists[kind]?.focus(); try { lists[kind]?.showPicker(); } catch {} });

  function takeDevice(kind, e) {
    choose(kind, (kind === "audioinput" ? ears : speakers).all.find((d) => d.id === e.currentTarget.value));
    if (kind === "audioinput") { look(); aloud.anew(); } else { load(); speak(); }
  }
  function speak() {
    stopVoice?.();
    ways?.ready();
    stopVoice = ways?.read(sample(language), language).stop;
  }
</script>

{#snippet devices(kind, some, name)}
  <select aria-label={name} bind:this={lists[kind]} value={some.id} onchange={(e) => takeDevice(kind, e)}>
    <option value="">{some.standard || "Standard"}{some.missing ? ` (${some.missing} is not there)` : ""}</option>
    {#each some.all.filter((d) => d.name !== some.standard || d.id === some.id) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
  </select>
{/snippet}

<div class="rows" data-testid="voice-rows">
  {#if canRecord()}
    <div class="row">
      {#if other && ears.all.length}
        <label><span>Microphone</span>
          {@render devices("audioinput", ears, "Microphone")}
        </label>
      {:else}
        <div class="label"><span>Microphone</span>
          {#if ears === EMPTY}<span></span>{:else if other}<button type="button" aria-label="Choose a microphone" onclick={() => ask("audioinput")}>Choose</button>{:else}<span class="fixed">Standard</span>{/if}</div>
        {#if !other}<small>Your browser always uses the one that is set in your computer.</small>{/if}
      {/if}
      {#if name}<div class="hears">{#key name}<MicLevel {level} {name} />{/key}</div>{/if}
      {#if trouble}<small class="bad" role="alert">{trouble}</small>{/if}
    </div>
  {/if}
  <div class="row">
    {#if reader && canChooseSpeaker() && speakers.all.length}
      <label><span>Speakers</span>{@render devices("audiooutput", speakers, "Speakers")}</label>
    {:else}
      <div class="label"><span>Speakers</span>{#if speakers === EMPTY}<span></span>{:else if reader && canChooseSpeaker() && canRecord()}<button type="button" aria-label="Choose speakers" onclick={() => ask("audiooutput")}>Choose</button>{:else}<span class="fixed">{speakers.standard || "Standard"}</span>{/if}</div>
      {#if !reader}<small>Your browser's voice always uses the ones that are set in your computer.</small>{/if}
    {/if}
  </div>
  <div class="row">
    <label><span>Spoken language</span>
      <select aria-label="Spoken language" value={language} onchange={(e) => { language = e.currentTarget.value; takeLanguage(language); aloud.anew(); }}>
        {#each languages as l (l)}<option value={l}>{languageName(l, languages)}</option>{/each}
      </select>
    </label>
  </div>
  {#if ear}
    <div class="row">
      <label><span>Listening</span>
        <select aria-label="Listening" value={ear.browser ? "browser" : ""} disabled={ear.waits} onchange={(e) => onlisten(e.currentTarget.value === "browser")}>
          <option value="">{ear.name}</option>
          <option value="browser">This browser</option>
        </select>
      </label>
      {#if ear.browser}<small>{browserCan().listens ? ear.about : "This browser cannot listen. Chrome, Edge and Safari can."}</small>{/if}
      {#if ear.trouble}<small class="bad" role="alert">{ear.trouble}</small>{/if}
    </div>
  {/if}
  <div class="row">
    <label><span>Hold to record</span>
      <input type="checkbox" role="switch" checked={hold} onchange={(e) => { hold = e.currentTarget.checked; takeHold(hold); aloud.anew(); }} />
    </label>
    <small>You hold a button or the space bar while you speak, and let go to send.</small>
  </div>
  {#if styles.length > 1}
    <div class="row">
      <label><span>Style</span>
        <select aria-label="Style" value={looks} onchange={(e) => { looks = e.currentTarget.value; takeStyle(reader, language, looks); speak(); }}>
          {#each styles as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </select>
      </label>
    </div>
  {/if}
  <div class="row">
    <label><span>Speed</span>
      <select aria-label="Speed" value={String(fast)} onchange={(e) => { fast = Number(e.currentTarget.value); takeSpeed(fast); speak(); }}>
        {#each SPEEDS as [n, word] (n)}<option value={String(n)}>{word}</option>{/each}
      </select>
    </label>
  </div>
</div>

<style>
  .rows { max-width: 42rem; margin: 0 0 1.8rem; color: var(--calm-fg); }
  .row { padding: 0.35rem 0; border-bottom: 1px solid var(--calm-border); }
  label, .label { display: flex; align-items: center; justify-content: space-between; gap: 1rem; min-height: 44px; margin: 0; }
  label { cursor: pointer; }
  label > span:first-child, .label > span:first-child { flex: 0 0 auto; }
  small { display: block; margin: 0 0 0.45rem; font-size: 0.82rem; color: var(--calm-fg-muted); }
  .fixed { color: var(--calm-fg-muted); text-align: right; }
  .hears { display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem 0.8rem; margin: 0 0 0.45rem; font-size: 0.85rem; }
  .bad { color: var(--calm-danger-text, #e74c3c); }
  select, button { min-width: 0; max-width: 100%; min-height: 40px; padding: 0.3rem 0.5rem; font: inherit; text-align: right; text-overflow: ellipsis; color: var(--calm-fg); background: transparent; border: 1px solid transparent; border-radius: 8px; cursor: pointer; }
  select { flex: 0 1 auto; text-align-last: right; }
  option { text-align: left; color: var(--calm-fg); background: var(--calm-surface); }
  select:hover, button:hover { border-color: var(--calm-border-strong); }
  select:focus-visible, button:focus-visible, input:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  input[role="switch"] { appearance: none; flex: 0 0 auto; position: relative; width: 44px; height: 24px; margin: 0 0.5rem 0 0; border-radius: 12px; background: var(--calm-fg-muted); cursor: pointer; transition: background 120ms; }
  input[role="switch"]::after { content: ""; position: absolute; top: 3px; left: 3px; width: 18px; height: 18px; border-radius: 50%; background: var(--ground); transition: left 120ms; }
  input[role="switch"]:checked { background: var(--calm-accent); }
  input[role="switch"]:checked::after { left: 23px; }
  @media (prefers-reduced-motion: reduce) { input[role="switch"], input[role="switch"]::after { transition: none; } }
  @media (max-width: 480px) { label, .label { gap: 0.6rem; } select { font-size: 16px; } }
</style>
