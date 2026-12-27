<!--
  SetupVoice: who writes down what a person says, and who reads the answers out. First how good
  it should be, then where it runs. The setup shows it, and Settings, where it is switched on
  later. What there is to choose says the daemon (GET /api/v1/voice, docs/adr/0006).

  Props:
    onchange(state)   after a choice, with the state that the daemon answers
  finish() takes what is picked and not used yet, for who goes on without "Use this"; false: it cannot
-->
<script>
  import { onDestroy, onMount } from "svelte";
  import { askWays, waysNow } from "../../lib/aloud.svelte.js";
  import { NO_ANSWER } from "../../lib/answer.js";
  import { listenerSays, spokenLanguage } from "../../lib/voice.js";

  let { onchange = () => {} } = $props();

  const API = "/api/v1";
  const NOBODY = { voice: "", place: "" };
  const HALVES = ["listen", "speak"];
  const AT = { browser: "In your browser", here: "On the machine where Agenity runs", kubernetes: "On the cluster where Agenity runs", iogrid: "At ioGrid", service: "At its address" };
  const TRY = "Hello. This is how I sound.";

  let now = $state.raw(null); // what the daemon says
  let pick = $state({ listen: NOBODY, speak: NOBODY });
  let apart = $state(false); // listening and speaking are chosen apart from each other
  let own = $state({ address: "", listen: "", speak: "", voice: "", key: "" });
  let key = $state(""); // for a place that needs one
  let busy = $state(false);
  let error = $state("");
  let again; // the timer of the next look, while something is starting
  let looks = 0; // counts them: an answer that comes after a newer one does not count
  let gone = false;

  // The one of the installation first, then from the simplest to the best, and one's own last.
  const rank = (v) => v.id.startsWith("provider:") ? -1 : { browser: 0, here: 1, kubernetes: 1, iogrid: 2, service: 3 }[v.at[0].place];
  const voices = $derived((now?.voices ?? [])
    .filter((v) => v.at.length)
    .sort((a, b) => rank(a) - rank(b)));
  const does = (v, half) => !!(half === "listen" ? v.listens : v.speaks);
  const open = (p) => !p.missing || !!p.needs_key;
  const voiceOf = (half) => voices.find((v) => v.id === pick[half].voice);
  const placeOf = (half) => voiceOf(half)?.at.find((p) => p.place === pick[half].place);
  const uses = (half) => pick[half].voice === "own";
  const needsKey = $derived(HALVES.map(placeOf).find((p) => p?.needs_key));
  const complete = $derived(HALVES.every((h) => !pick[h].voice || (placeOf(h) && open(placeOf(h))))
    && (!needsKey || !!key.trim())
    && (!(uses("listen") || uses("speak")) || !!own.address.trim())
    && (!uses("listen") || !!own.listen.trim()) && (!uses("speak") || (!!own.speak.trim() && !!own.voice.trim())));

  /** Takes a voice for these halves. A half that it cannot do stays with the browser. */
  function take(halves, id) {
    const v = voices.find((one) => one.id === id), at = v?.at.find(open) ?? v?.at[0];
    for (const h of halves) pick[h] = !v ? NOBODY : does(v, h) ? { voice: id, place: at.place } : { voice: "browser", place: "browser" };
    key = "";
    if (pick.listen.voice !== pick.speak.voice) apart = true; // it does only one of the two
  }

  async function call(path, init) {
    const r = await fetch(API + path, init).catch(() => null);
    const text = (await r?.text().catch(() => ""))?.trim();
    let said = null;
    try { said = JSON.parse(text); } catch {}
    if (!r?.ok || !said) throw new Error(said?.error || (r?.ok ? "" : text) || NO_ANSWER);
    return said;
  }
  function rest() { looks++; clearTimeout(again); }
  function shows(next) {
    rest();
    now = next;
    if (!gone && HALVES.some((h) => next[h].state === "starting")) again = setTimeout(look, 2000);
  }
  async function look() {
    rest();
    const mine = looks, was = now, next = await call("/voice").catch(() => null);
    if (mine !== looks) return;
    if (!next) { again = setTimeout(look, 5000); return; }
    shows(next);
    if (HALVES.some((h) => was[h].state !== now[h].state)) askWays(true); // it is ready, or will not be
  }
  async function begin() {
    error = "";
    try { shows(await call("/voice")); } catch (e) { error = e.message; return; }
    for (const h of HALVES) pick[h] = { voice: now[h].voice, place: now[h].place };
    apart = pick.listen.voice !== pick.speak.voice || pick.listen.place !== pick.speak.place;
    if (now.own) own = { address: now.own.address, listen: now.own.listen ?? "", speak: now.own.speak ?? "", voice: now.own.voice ?? "", key: "" };
  }
  onMount(() => { begin(); if (!waysNow()) askWays(); });
  onDestroy(() => { gone = true; rest(); quiet(); });

  const json = (method, body) => ({ method, headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
  async function save(e) {
    e?.preventDefault();
    if (!complete || busy) return;
    busy = true; error = ""; quiet(); rest();
    try {
      if (needsKey) await call("/vault", json("POST", { provider: needsKey.needs_key, label: needsKey.key_for, value: key.trim() }));
      shows(await call("/voice", json("PUT", { listen: pick.listen, speak: pick.speak, ...(uses("listen") || uses("speak") ? { own } : {}) })));
      key = own.key = "";
      askWays(true); // the page talks with the new one from now on
      onchange(now);
    } catch (why) {
      error = why.message;
      look(); // it goes on as before, and a key that was stored can be a wrong one
    } finally { busy = false; }
  }

  export async function finish() {
    if (!now || same) return true;
    if (!complete) { error = "Fill in what is missing for this voice, or choose “Skip for now”."; return false; }
    await save();
    return !error;
  }

  // Trying it: the person hears a sentence, and sees one that they said.
  let tries = $state(""); // speaks or listens
  let heard = $state("");
  let listener = $state("");
  let note = $state("");
  let stop = null, turn = 0;
  function quiet() { turn++; stop?.(); stop = null; tries = ""; }
  async function tryIt() {
    quiet();
    const mine = turn, language = spokenLanguage().now;
    heard = note = "";
    waysNow()?.ready(); // in this click, else the browser lets the page make no sound
    const ways = await askWays(true);
    if (mine !== turn) return;
    const says = (w) => { note = [note, w].filter(Boolean).join(" "); };
    if (ways.canRead("en")) {
      tries = "speaks";
      const voice = ways.read(TRY, "en", says);
      stop = voice.stop;
      await voice.done;
      if (mine !== turn) return;
    } else if (now.speak.state !== "off") says("This browser has no voice, so nobody reads to you.");
    if (!ways.canListen(language)) {
      quiet();
      if (now.listen.state !== "off") says("This browser cannot listen. Chrome, Edge and Safari can.");
      return;
    }
    tries = "listens";
    const over = (why) => { if (mine === turn) { quiet(); if (why) says(why); } };
    stop = ways.listen({
      language, onNote: says,
      onListener: (name) => { listener = name; },
      onWords: (w) => { heard = w; },
      onSaid: (w) => { heard = w; over(); },
      onQuiet: () => over("Nobody has spoken."),
      onTrouble: over,
    });
  }

  const how = (h) => h.state === "off" ? "Off." : h.state === "failed" ? `${h.name || "The voice"} does not work. ${h.reason} Your browser does it meanwhile.`
    : h.state === "starting" ? `${h.name} is starting. ${h.reason} Your browser does it meanwhile.` : h.name ? `${h.name} is ready.` : "Your browser does it.";
  const lines = $derived(!now ? [] : how(now.listen) === how(now.speak) ? [how(now.listen)] : [`Listening: ${how(now.listen)}`, `Reading: ${how(now.speak)}`]);
  const anybody = $derived(HALVES.some((h) => now?.[h].state !== "off"));
  const failed = $derived(HALVES.some((h) => now?.[h].state === "failed"));
  const same = $derived(!!now && HALVES.every((h) => now[h].voice === pick[h].voice && now[h].place === pick[h].place));
</script>

{#snippet voiceChoice(halves, legend)}
  {@const half = halves[0]}
  <fieldset>
    <legend>{legend}</legend>
    <label class="card">
      <input type="radio" name="voice-{half}" value="" checked={!pick[half].voice} onchange={() => take(halves, "")} />
      <span><b>{halves.length > 1 ? (now.chosen ? "Nobody" : "Skip for now") : "Nobody"}</b>
        <small>{halves.length > 1 ? "You type and read. You can switch it on later, under Settings, Voice." : half === "listen" ? "You type." : "You read."}</small></span>
    </label>
    {#each voices.filter((v) => halves.some((h) => does(v, h))) as v (v.id)}
      {@const none = !v.at.some(open)}
      <label class="card" class:none>
        <input type="radio" name="voice-{half}" value={v.id} checked={pick[half].voice === v.id} disabled={none && pick[half].voice !== v.id} onchange={() => take(halves, v.id)} />
        <span><b>{v.name}</b>
          <small>{v.about}</small>
          {#if v.needs}<small>Needs: {v.needs}</small>{/if}
          {#if v.costs}<small>Costs: {v.costs}</small>{/if}
          {#if none}<small class="why">Not possible here yet: {v.at[0].missing}</small>{/if}</span>
      </label>
    {/each}
  </fieldset>
  {#if voiceOf(half) && pick[half].voice !== "browser"}
    <fieldset>
      <legend>{halves.length > 1 ? "Where should it run?" : half === "listen" ? "Where should it listen?" : "Where should it speak?"}</legend>
      {#each voiceOf(half).at as p (p.place)}
        <label class="card" class:none={!open(p)}>
          <input type="radio" name="place-{half}" value={p.place} checked={pick[half].place === p.place} disabled={!open(p)}
            onchange={() => { for (const h of halves) if (pick[h].voice === pick[half].voice) pick[h] = { ...pick[h], place: p.place }; }} />
          <span><b>{AT[p.place]}</b>
            {#if p.about}<small>{p.about}</small>{/if}
            {#if !open(p)}<small class="why">Not possible yet: {p.missing}</small>{/if}</span>
        </label>
      {/each}
    </fieldset>
  {/if}
{/snippet}

<section class="voice" aria-label="Voice" data-testid="setup-voice">
  {#if !now}
    {#if error}<p class="bad" role="alert">{error} <button class="link" type="button" onclick={begin}>Try again</button></p>{:else}<p>Looking what there is…</p>{/if}
  {:else}
    <form onsubmit={save}>
      {#if apart}
        {@render voiceChoice(["listen"], "Who writes down what you say?")}
        {@render voiceChoice(["speak"], "Who reads the answers to you?")}
      {:else}
        {@render voiceChoice(HALVES, "How good should the voice be?")}
      {/if}
      <label class="tick"><input type="checkbox" bind:checked={apart} onchange={() => { if (!apart) take(HALVES, pick.listen.voice); }} /> Choose who listens and who speaks apart from each other</label>

      {#if uses("listen") || uses("speak")}
        <div class="fields">
          <label>Address <input type="url" bind:value={own.address} placeholder="https://voice.example.com/v1" autocomplete="off" /></label>
          <label>Key, if it needs one <input type="password" bind:value={own.key} placeholder={now.own?.key_id && now.own.address === own.address.trim() ? "It is stored" : ""} autocomplete="off" /></label>
          {#if uses("listen")}<label>Model that listens <input bind:value={own.listen} placeholder="whisper-large-v3" autocomplete="off" /></label>{/if}
          {#if uses("speak")}
            <label>Model that speaks <input bind:value={own.speak} placeholder="kokoro" autocomplete="off" /></label>
            <label>Voice <input bind:value={own.voice} placeholder="af_heart" autocomplete="off" /></label>
          {/if}
        </div>
      {/if}
      {#if needsKey}
        <div class="fields">
          <label>Your key for {needsKey.key_for} <input type="password" bind:value={key} autocomplete="off" /></label>
          {#if needsKey.missing}<small class="why">{needsKey.missing} Enter another one.</small>{/if}
        </div>
      {/if}
      {#if error}<p class="bad" role="alert">{error}</p>{/if}
      <button class="go" type="submit" disabled={!complete || busy}>{busy ? "One moment…" : same && failed ? "Try to start it again" : HALVES.some((h) => pick[h].voice) ? "Use this" : "Leave it off"}</button>
    </form>

    <div class="now" role="status" data-testid="voice-state">{#each lines as l}<p>{l}</p>{/each}</div>
    {#if anybody}
      <p class="try">
        {#if tries}<button class="link" type="button" onclick={quiet}>Stop</button>{:else}<button class="link" type="button" onclick={tryIt} disabled={busy}>Try it</button>{/if}
        <span role="status" data-testid="voice-try">{note}
          {#if tries === "speaks"}You hear: “{TRY}”{:else if tries === "listens"}{heard ? `You are saying: “${heard}”` : "Now say a sentence."} {listenerSays(listener)}{:else if heard}You said: “{heard}”{/if}</span>
      </p>
    {/if}
  {/if}
</section>

<style>
  .voice { max-width: 42rem; color: var(--calm-fg); line-height: 1.5; }
  fieldset { display: flex; flex-direction: column; gap: 0.5rem; margin: 0 0 1.1rem; padding: 0; border: 0; min-width: 0; }
  legend { padding: 0; margin: 0 0 0.5rem; font-weight: 600; }
  .card { display: flex; align-items: flex-start; gap: 0.7rem; padding: 0.7rem 0.9rem; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-bg); cursor: pointer; }
  .card:has(input:checked) { border-color: var(--calm-accent); }
  .card:focus-within { outline: 3px solid var(--calm-accent); outline-offset: 1px; }
  .card.none { cursor: default; border-style: dashed; }
  .card input { margin: 0.3rem 0 0; }
  .card span { min-width: 0; }
  small { display: block; font-size: 0.85rem; color: var(--calm-fg-muted); }
  .why { color: var(--calm-fg); }
  .tick { display: flex; align-items: center; gap: 0.5rem; margin: 0 0 1.1rem; font-size: 0.9rem; cursor: pointer; }
  .fields { display: grid; gap: 0.7rem; margin: 0 0 1.1rem; }
  .fields label { display: grid; gap: 0.25rem; font-size: 0.9rem; }
  .fields input { box-sizing: border-box; width: 100%; padding: 0.55rem 0.7rem; font: inherit; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border-strong); border-radius: 8px; }
  .fields input::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  .fields input:focus-visible, .go:focus-visible, .link:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .go { min-height: 44px; padding: 0 1.4rem; border: 0; border-radius: 10px; background: var(--calm-accent) linear-gradient(135deg, var(--calm-accent), color-mix(in srgb, var(--calm-accent-2) 60%, var(--calm-accent))); color: #06121f; font: inherit; font-weight: 700; cursor: pointer; }
  .go:disabled { background: var(--calm-border); color: var(--calm-fg-muted); cursor: not-allowed; }
  .now { margin: 1rem 0 0.4rem; }
  p { margin: 0 0 0.3rem; color: inherit; }
  .try { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 0.8rem; }
  .bad { color: var(--calm-danger-text, #e74c3c); margin: 0 0 0.8rem; }
  .link { padding: 0.35rem 0.2rem; border: 0; background: none; color: var(--calm-accent-2-text, #87ceeb); font: inherit; text-decoration: underline; cursor: pointer; }
  @media (max-width: 480px) { .go { width: 100%; } .fields input { font-size: 16px; } }
</style>
