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
  import Button from '../../parts/Button.svelte';
  import { onDestroy, onMount, tick } from "svelte";
  import { aloud, askWays, waysNow } from "../../lib/aloud.svelte.js";
  import { canChooseSpeaker, canHearChosen, choose, chosen, devicesOf, idOf } from "../../lib/devices.js";
  import { canRecord, lookAt, mayPlay } from "../../lib/speech.js";
  import { browserVoices, holds, languageName, sample, SPEEDS, speed, spokenLanguage, style, takeHold, takeLanguage, takeSpeed, takeStyle } from "../../lib/talk.js";
  import { browserCan } from "../../lib/voice.js";
  import MicLevel from "./MicLevel.svelte";
  import words from "../../words/voice.js";

  const w = words.rows;

  let { listener = null, onlisten = () => {} } = $props();
  const id = $props.id();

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
    const one = async (kind) => { const id = await idOf(kind); return { ...(await devicesOf(kind)), id, missing: chosen(kind).id && !id ? chosen(kind).name || w.yours : "" }; };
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
      onMicrophone: async (n) => { name = n || words.aMicrophone; await load(); then(); },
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
    <option value="">{some.standard || w.standard}{some.missing ? ` ${w.notThere(some.missing)}` : ""}</option>
    {#each some.all.filter((d) => d.name !== some.standard || d.id === some.id) as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
  </select>
{/snippet}

<div class="rows" data-testid="voice-rows">
  {#if canRecord()}
    <div class="row">
      {#if other && ears.all.length}
        <label><span>{w.microphone}</span>
          {@render devices("audioinput", ears, w.microphone)}
        </label>
      {:else}
        <div class="label"><span>{w.microphone}{#if !other}<small>{w.fixedMicrophone}</small>{/if}</span>
          {#if ears === EMPTY}<span></span>{:else if other}<Button quiet aria-label={w.chooseMicrophone} onclick={() => ask("audioinput")}>{w.choose}</Button>{:else}<span class="fixed">{w.standard}</span>{/if}</div>
      {/if}
      {#if name}<div class="hears">{#key name}<MicLevel {level} {name} />{/key}</div>{/if}
      {#if trouble}<small class="bad" role="alert">{trouble}</small>{/if}
    </div>
  {/if}
  <div class="row">
    {#if reader && canChooseSpeaker() && speakers.all.length}
      <label><span>{w.speakers}</span>{@render devices("audiooutput", speakers, w.speakers)}</label>
    {:else}
      <div class="label"><span>{w.speakers}{#if !reader}<small>{w.fixedSpeakers}</small>{/if}</span>{#if speakers === EMPTY}<span></span>{:else if reader && canChooseSpeaker() && canRecord()}<Button quiet aria-label={w.chooseSpeakers} onclick={() => ask("audiooutput")}>{w.choose}</Button>{:else}<span class="fixed">{speakers.standard || w.standard}</span>{/if}</div>
    {/if}
  </div>
  <div class="row">
    <label><span>{w.language}</span>
      <select aria-label={w.language} value={language} onchange={(e) => { language = e.currentTarget.value; takeLanguage(language); aloud.anew(); }}>
        {#each languages as l (l)}<option value={l}>{languageName(l, languages)}</option>{/each}
      </select>
    </label>
  </div>
  {#if ear}
    <div class="row">
      <label><span>{w.listening}{#if ear.browser}<small id="{id}-ear">{browserCan().listens ? ear.about : words.cannotListen}</small>{/if}</span>
        <select aria-label={w.listening} aria-describedby={ear.browser ? `${id}-ear` : undefined} value={ear.browser ? "browser" : ""} disabled={ear.waits} onchange={(e) => onlisten(e.currentTarget.value === "browser")}>
          <option value="">{ear.name}</option>
          <option value="browser">{w.thisBrowser}</option>
        </select>
      </label>
      {#if ear.trouble}<small class="bad" role="alert">{ear.trouble}</small>{/if}
    </div>
  {/if}
  <div class="row">
    <label><span>{w.hold}<small id="{id}-hold">{w.holdWhy}</small></span>
      <input type="checkbox" role="switch" aria-label={w.hold} aria-describedby="{id}-hold" checked={hold} onchange={(e) => { hold = e.currentTarget.checked; takeHold(hold); aloud.anew(); }} />
    </label>
  </div>
  {#if styles.length > 1}
    <div class="row">
      <label><span>{w.style}</span>
        <select aria-label={w.style} value={looks} onchange={(e) => { looks = e.currentTarget.value; takeStyle(reader, language, looks); speak(); }}>
          {#each styles as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </select>
      </label>
    </div>
  {/if}
  <div class="row">
    <label><span>{w.speed}</span>
      <select aria-label={w.speed} value={String(fast)} onchange={(e) => { fast = Number(e.currentTarget.value); takeSpeed(fast); speak(); }}>
        {#each SPEEDS as [n, word] (n)}<option value={String(n)}>{word}</option>{/each}
      </select>
    </label>
  </div>
</div>

<style>
  .rows { margin: 0 0 var(--s4); }
  .row { border-top: 1px solid var(--line); }
  .row:first-child { border-top: 0; }
  label, .label { display: flex; align-items: center; justify-content: space-between; gap: var(--s4); min-height: 52px; }
  label { cursor: pointer; }
  label > span:first-child, .label > span:first-child { flex: 0 1 auto; min-width: 0; font-weight: var(--w-strong); }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .row > small { margin-bottom: var(--s2); }
  .fixed { color: var(--soft); text-align: end; }
  .hears { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s3); margin-bottom: var(--s2); font-size: var(--small); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  select { flex: 0 1 auto; min-width: 0; max-width: 100%; min-height: var(--size-tap); padding: 0 var(--s2); border: 1px solid var(--edge); border-radius: var(--round-s); background: var(--ground); color: var(--ink); font-size: max(1rem, 16px); text-overflow: ellipsis; cursor: pointer; }
  select:focus-visible, input:focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; }
  input[role="switch"] { appearance: none; flex: 0 0 auto; position: relative; width: 52px; height: 30px; margin: 0; border: var(--size-stroke) solid var(--ink); border-radius: 15px; background: var(--ground); cursor: pointer; transition: background var(--quick); }
  input[role="switch"]::after { content: ""; position: absolute; top: 4px; inset-inline-start: 4px; width: 18px; height: 18px; border-radius: 50%; background: var(--ink); transition: inset-inline-start var(--quick); }
  input[role="switch"]:checked { background: var(--ink); }
  input[role="switch"]:checked::after { inset-inline-start: 26px; background: var(--ground); }
  @media (max-width: 480px) { label, .label { gap: var(--s3); } }
</style>
