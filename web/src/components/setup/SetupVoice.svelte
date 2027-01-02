<!--
  SetupVoice: with which voice a person talks with their agents. One question, and the answer
  counts at once. Only a voice that lacks something asks for that, in its own card. Which half
  listens, which one speaks and where it runs follows from the choice. The setup shows it, and
  Settings. What there is to choose says the daemon (GET /api/v1/voice, docs/adr/0006).

  Props:
    onchange(state)   after a choice, with the state that the daemon answers
  finish() takes what is picked and does not count yet, for who just goes on; false: it cannot
  whoListens() and listenWith() are for the row "Listening" of Settings (ws/VoiceRows.svelte)
-->
<script>
  import { onDestroy, onMount } from "svelte";
  import { aloud, askWays, waysNow } from "../../lib/aloud.svelte.js";
  import { NO_ANSWER } from "../../lib/answer.js";
  import { bring } from "../../lib/ear/ear.js";
  import { spokenLanguage } from "../../lib/talk.js";
  import { browserCan, listenerSays } from "../../lib/voice.js";
  import MicLevel from "../ws/MicLevel.svelte";
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import w from '../../words/voice.js';

  let { onchange = () => {} } = $props();

  const API = "/api/v1";
  const HALVES = ["listen", "speak"];
  const NOBODY = { voice: "", place: "" }, BROWSER = { voice: "browser", place: "browser" };

  let now = $state.raw(null); // what the daemon says
  let picked = $state(null); // the voice that a person picked and that does not count yet, "" for none
  let own = $state({ address: "", listen: "", speak: "", voice: "", key: "" });
  let key = $state(""); // for a place that needs one
  let busy = $state(false);
  let asks = $state(false); // for the page of connect()
  let error = $state("");
  let again; // the timer of the next look, while something is starting
  let looks = 0; // counts them: an answer that comes after a newer one does not count
  let gone = false;
  let waits = ""; // the voice for which the person says yes on another page
  let wish = $state(null); // whether this browser shall listen, until that counts
  let refused = $state(""); // why it does not

  const brought = (v) => v.id.startsWith("provider:"); // by the installation
  const open = (p) => !p.missing || !!p.needs_key;
  const voices = $derived((now?.voices ?? []).filter((v) => v.at.length));
  const rank = (v) => (v.id === "browser" ? 0 : brought(v) ? 1 : 2);
  // At first the few that most people want, and folded away the rest. Nobody needs an account of
  // their own where the installation brings a voice.
  const early = $derived.by(() => {
    const some = voices.some(brought);
    return voices.filter((v) => brought(v) || (v.suggest && !(some && v.at[0].needs_key)))
      .sort((a, b) => rank(a) - rank(b));
  });
  const more = $derived(voices.filter((v) => !early.includes(v)).sort((a, b) => !a.at.some(open) - !b.at.some(open)));

  // The one that counts. The browser helps a voice that does one half only. null: a mix that was
  // chosen over the API, or in a version before.
  const active = $derived.by(() => {
    if (!now) return null;
    const { listen: { voice: l }, speak: { voice: s } } = now;
    if (listensOnly(voiceOf(l))) return l; // whoever reads out beside it
    return l === s ? l : l === "browser" && s ? s : s === "browser" && l ? l : null;
  });
  const shown = $derived(picked ?? active);
  const voiceOf = (id) => voices.find((v) => v.id === id);
  const placeOf = (v) => v.at.find((p) => HALVES.some((h) => now[h].voice === v.id && now[h].place === p.place)) ?? v.at.find(open) ?? v.at[0];
  const listensOnly = (v) => !!v?.listens && !v.speaks;
  /** This browser listens in place of the active voice, which could do it. */
  const replaced = (v) => v.id === active && v.id !== "browser" && now.listen.voice === "browser" && canListen(v);
  const canListen = (v) => (v.id === "own" ? !!now.own?.listen : !!v.listens);
  const does = (v, half) => v.id === "own" ? !!own[half].trim() : !!(half === "listen" ? v.listens : v.speaks);
  const changed = $derived(!!now?.own && (!!own.key || ["address", "listen", "speak", "voice"].some((f) => own[f].trim() !== (now.own[f] ?? ""))));

  /** A choice that counts at once: it needs nothing of the person and nothing of the machine. */
  const plain = (id) => { const v = voiceOf(id); return !v || (open(placeOf(v)) && !placeOf(v).needs_key && !v.needs && id !== "own"); };
  function complete(id) {
    const v = voiceOf(id);
    if (!v) return id === "";
    if (id === "own") return !!own.address.trim() && !!(own.listen.trim() || own.speak.trim()) && !own.speak.trim() === !own.voice.trim();
    return open(placeOf(v)) && (!placeOf(v).needs_key || !!key.trim());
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
    const asks = (v) => !!placeOf(v).connect?.url;
    const v = voiceOf(waits), asked = voices.some(asks); // also by a page that was loaded again since
    if (v && !asks(v)) {
      const good = !placeOf(v).needs_key;
      waits = "";
      if (good && picked === v.id && plain(v.id)) { save(); return; } // connected: that is what they wanted it for
    }
    if (!gone && (asked || HALVES.some((h) => next[h].state === "starting"))) again = setTimeout(look, 2000);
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
    if (now.own) own = { address: now.own.address, listen: now.own.listen ?? "", speak: now.own.speak ?? "", voice: now.own.voice ?? "", key: "" };
  }
  onMount(() => { begin(); if (!waysNow()) askWays(); });
  onDestroy(() => { gone = true; rest(); quiet(); });

  function choose(id) {
    quiet();
    error = key = heard = note = refused = "";
    picked = id === active && !busy ? null : id;
    if (picked !== null && plain(id)) save();
  }

  const json = (method, body) => ({ method, headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
  async function save(e) {
    e?.preventDefault();
    const id = shown, v = voiceOf(id), stays = !!v && replaced(v); // another card brings its own ear with it, the same one does not
    if (busy || !complete(id)) return;
    busy = true; error = ""; quiet(); rest();
    try {
      // Who reads out goes on beside a voice that only listens.
      const speaks = listensOnly(v) && now.speak.voice && now.speak.state !== "failed" ? { voice: now.speak.voice, place: now.speak.place } : BROWSER;
      const p = v && placeOf(v), half = (h) => (!v ? NOBODY : does(v, h) && !(stays && h === "listen") ? { voice: id, place: p.place } : h === "speak" ? speaks : BROWSER);
      // It counts only once this browser has what it needs. Until then all is as before.
      if (p?.files) await bring(p, spokenLanguage().now);
      if (p?.needs_key) await call("/vault", json("POST", { provider: p.needs_key, label: p.key_for, value: key.trim() }));
      shows(await call("/voice", json("PUT", { listen: half("listen"), speak: half("speak"), ...(id === "own" ? { own } : {}) })));
      key = own.key = "";
      askWays(true); // the page talks with the new one from now on
      onchange(now);
    } catch (why) {
      error = why.message;
      look(); // it goes on as before, and a key that was stored can be a wrong one
    } finally { busy = false; }
    if (picked === id && !error) picked = null;
    else if (picked !== null && picked !== id && plain(picked)) save(); // another one, picked meanwhile
  }

  /** The active voice when it can listen, and whether this browser does it in its place. null: there is no choice. */
  export function whoListens() {
    const v = now && voiceOf(active), browser = voiceOf("browser");
    if (!v || v === browser || !browser || !canListen(v)) return null;
    return { name: v.name, languages: v.listens?.languages ?? [], browser: wish ?? now.listen.voice === "browser", about: browser.at[0].about, waits: busy && wish === null, trouble: refused };
  }
  /** This browser listens from now on, or the active voice itself. Who reads out stays. */
  export async function listenWith(browser) {
    wish = browser; refused = "";
    if (busy) return; // the one on its way sees it at its end
    quiet(); rest();
    busy = true; heard = note = "";
    const v = voiceOf(active), { voice, place } = now.speak;
    try {
      shows(await call("/voice", json("PUT", { listen: browser ? BROWSER : { voice: v.id, place: placeOf(v).place }, speak: { voice, place } })));
      onchange(now);
      await askWays(true);
      aloud.anew(); // a conversation that goes on listens with it too
    } catch (why) { refused = why.message; look(); } finally { busy = false; }
    if (wish !== browser) return listenWith(wish);
    wish = null;
    if (picked !== null && plain(picked)) save(); // a card, picked meanwhile
  }

  /** The person says yes on a page of the service. It opens in this click, else the browser blocks it. */
  async function connect(id, p) {
    const page = window.open("", "_blank");
    if (page) page.opener = null;
    error = "";
    asks = true;
    try {
      const { url } = await call("/voice/connect", json("POST", { voice: id, place: p.place }));
      if (page) page.location.replace(url);
      waits = id;
      look();
    } catch (why) { page?.close(); error = why.message; } finally { asks = false; }
  }

  export async function finish() {
    if (!now || (picked === null && !(active === "own" && changed))) return true;
    if (!complete(shown)) { error = placeOf(voiceOf(shown)).needs_key ? w.connectFirst : w.fillIn; return false; }
    await save();
    return !error;
  }

  // Trying it: the person hears a sentence, and sees one that they said.
  let tries = $state(""); // speaks or listens
  let heard = $state("");
  let listener = $state("");
  let note = $state("");
  let microphone = $state(""), level = $state(0);
  let stop = null, turn = 0;
  function quiet() { turn++; stop?.(); stop = null; tries = microphone = ""; }
  async function tryIt() {
    quiet();
    const mine = turn, language = spokenLanguage().now;
    heard = note = "";
    waysNow()?.ready(); // in this click, else the browser lets the page make no sound
    const ways = await askWays(true);
    if (mine !== turn) return;
    const says = (more) => { note = [note, more].filter(Boolean).join(" "); };
    if (ways.canRead("en")) {
      tries = "speaks";
      const voice = ways.read(w.sample, "en", says);
      stop = voice.stop;
      await voice.done;
      if (mine !== turn) return;
    } else if (now.speak.state !== "off") says(w.noVoice);
    if (!ways.canListen(language)) {
      quiet();
      if (now.listen.state !== "off") says(w.cannotListen);
      return;
    }
    tries = "listens";
    const over = (why) => { if (mine === turn) { quiet(); if (why) says(why); } };
    stop = ways.listen({
      language, onNote: says,
      onListener: (name) => { listener = name; },
      onMicrophone: (name) => { microphone = name || w.aMicrophone; },
      onLevel: (l) => { level = l; },
      onWords: (words) => { heard = words; },
      onSaid: (words) => { heard = words; over(); },
      onQuiet: () => over(w.silence),
      onTrouble: over,
    });
  }

  const how = (h) => !h.name ? w.byBrowser : h.state === "failed" ? w.failed(h.reason) : h.state === "starting" ? w.starting(h.reason) : w.ready;
  const lines = $derived(!now || !active || active === "browser" ? [] : how(now.listen) === how(now.speak) ? [how(now.listen)] : [w.listening(how(now.listen)), w.reading(how(now.speak))]);
  const failed = $derived(HALVES.some((h) => now?.[h].state === "failed"));
  const who = (h) => (h.state === "off" ? w.nobody : h.name || w.browser);

  /** What a voice cannot do in the language of this person, so that nobody wonders later. */
  function foreign(v) {
    const code = spokenLanguage().now.split("-")[0].toLowerCase(), lacks = (half) => !!v[half]?.languages?.length && !v[half].languages.includes(code);
    if (!code || (!lacks("listens") && !lacks("speaks"))) return "";
    let name = code;
    try { name = new Intl.DisplayNames(["en"], { type: "language" }).of(code); } catch {}
    return w.foreign(lacks("listens"), lacks("speaks"), name);
  }
  function browserLacks() {
    const { listens, reads } = browserCan();
    return w.lacks(listens, reads);
  }
</script>

{#snippet card(id, name, about, v)}
  {@const p = v && placeOf(v)}
  {@const shut = !!v && !open(p)}
  {@const on = shown === id}
  <div class="card" class:on class:shut>
    <label>
      <input type="radio" name="voice" value={id} checked={on} disabled={shut && active !== id} onchange={() => choose(id)} />
      <span class="name"><b>{name}</b>{#if active === id && !on}<em>{w.inUse}</em>{/if}</span>
      <small class="about">{about}</small>
      <span class="beside">{#if v?.costs}<small>{v.costs}</small>{/if}
        {#if shut && active !== id}<small class="why">{w.notYet(p.missing)}</small>{/if}
        {#if id === "browser" && browserLacks()}<small class="why">{browserLacks()}</small>{/if}</span>
    </label>
    {#if on && v}
      <div class="body">
        {#if active !== id && v.needs}<small>{v.needs}</small>{/if}
        {#if p.about && (id === "browser" ? browserCan().listens : active !== id || now.listen.voice !== "browser" || (id === "own" && changed))}<small>{p.about}</small>{/if}
        {#if foreign(v)}<small>{foreign(v)}</small>{/if}
        {#if id === "own"}
          <div class="fields">
            <Field label={w.address}><input type="url" bind:value={own.address} placeholder="https://voice.example.com/v1" autocomplete="off" /></Field>
            <Field label={w.keyIf}><input type="password" bind:value={own.key} placeholder={now.own?.key_id && now.own.address === own.address.trim() ? w.stored : ""} autocomplete="off" /></Field>
            <Field label={w.listens}><input bind:value={own.listen} placeholder="speech-to-text-1" autocomplete="off" /></Field>
            <Field label={w.speaks}><input bind:value={own.speak} placeholder="text-to-speech-1" autocomplete="off" /></Field>
            <Field label={w.voiceName}><input bind:value={own.voice} placeholder="anna" autocomplete="off" /></Field>
            <small>{w.empty}</small>
          </div>
        {:else if p.connect}
          {#if p.missing}<small class="why">{w.connectAgain(p.missing)}</small>{/if}
          {#if p.connect.url}
            <p role="status">{w.sayYes(p.key_for)[0]} <b>{p.connect.code}</b>{w.sayYes(p.key_for)[1]}</p>
            <a href={p.connect.url} target="_blank" rel="noopener noreferrer">{w.openAgain}</a>
          {:else if p.connect.reason && !error}<p class="bad" role="alert">{p.connect.reason}</p>{/if}
        {:else if p.needs_key}
          <div class="fields">
            {#if p.missing}<small class="why">{w.anotherKey(p.missing)}</small>{/if}
            <Field label={w.keyOf(p.key_for)}><input type="password" bind:value={key} autocomplete="off" /></Field>
            {#if p.get_key}<a href={p.get_key} target="_blank" rel="noopener noreferrer">{w.getKey(p.key_for)}</a>{/if}
          </div>
        {/if}
        {#if busy && p.files}<p role="status">{w.fetched}</p>{/if}
        {#if error}<p class="bad" role="alert">{error}</p>{/if}
        {#if p.connect}
          {#if !p.connect.url}<Button full disabled={asks} onclick={() => connect(id, p)}>{asks ? w.moment : w.connectTo(p.key_for)}</Button>{/if}
        {:else if active !== id || p.needs_key || failed || error || (id === "own" && changed)}
          <Button full type="submit" {busy} disabled={!complete(id)}>{busy ? w.moment : p.needs_key ? w.connect : active === id && id === "own" && changed ? w.save : failed && active === id || (error && plain(id)) ? w.again : w.on}</Button>
        {/if}
        <div role="status" data-testid="voice-state">{#if active === id}{#each lines as l}<p>{l}</p>{/each}{/if}</div>
        {#if active === id}
          <p class="try">
            {#if tries}<Button quiet onclick={quiet}>{w.stop}</Button>{:else}<Button quiet onclick={tryIt} disabled={busy}>{w.tryIt}</Button>{/if}
            <span role="status" data-testid="voice-try">{note}
              {#if tries === "speaks"}{w.youHear(w.sample)}{:else if tries === "listens"}{heard ? w.youAreSaying(heard) : w.sayNow} {listenerSays(listener)}{:else if heard}{w.youSaid(heard)}{/if}</span>
            {#if tries === "listens" && microphone}{#key microphone}<MicLevel {level} name={microphone} />{/key}{/if}
          </p>
        {/if}
      </div>
    {:else if on && error}<p class="bad body" role="alert">{error} <Button quiet type="submit" disabled={busy}>{w.again}</Button></p>{/if}
  </div>
{/snippet}

<section class="voice" aria-label={w.title} data-testid="setup-voice">
  {#if !now}
    {#if error}<p class="bad" role="alert">{error} <Button quiet onclick={begin}>{w.again}</Button></p>{:else}<p>{w.looking}</p>{/if}
  {:else}
    <form onsubmit={save}>
      <fieldset>
        <legend>{w.choose}</legend>
        {#if active === null}<p data-testid="voice-mix">{w.mix(who(now.listen), who(now.speak))}</p>{/if}
        {@render card("", w.none[0], w.none[1], undefined)}
        {#each early as v (v.id)}{@render card(v.id, v.name, v.about, v)}{/each}
        {#if more.length}
          <details open={more.some((v) => v.id === shown)}>
            <summary>{w.more}</summary>
            {#each more as v (v.id)}{@render card(v.id, v.name, v.about, v)}{/each}
          </details>
        {/if}
      </fieldset>
    </form>
  {/if}
</section>

<style>
  fieldset { min-width: 0; margin: 0 0 var(--s4); padding: 0; border: 0; }
  legend { margin-bottom: var(--s2); padding: 0; font-weight: var(--w-strong); }
  .card { border-top: 1px solid var(--line); }
  .card.on { border-top-color: transparent; background: var(--tint); box-shadow: inset 4px 0 0 var(--ink); }
  .card:has(input[type="radio"]:focus-visible) { outline: var(--size-ring) solid var(--ink); outline-offset: 0; }
  .card > label { display: grid; grid-template: 'dot name beside' auto 'dot about about' auto / auto auto 1fr; align-content: center; align-items: center; column-gap: var(--s3); min-height: 52px; padding: var(--s1) 0; cursor: pointer; }
  .card.on > label { padding-inline: var(--s4); }
  .card.shut > label { cursor: default; }
  .card > label input { grid-area: dot; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .name { grid-area: name; min-width: 0; }
  .about { grid-area: about; }
  .beside { grid-area: beside; min-width: 0; text-align: end; }
  .card em { margin-inline-start: var(--s3); font-style: normal; font-size: var(--small); color: var(--sea); }
  .body { display: flex; flex-direction: column; align-items: flex-start; gap: var(--s3); padding: 0 var(--s4) var(--s4); padding-inline-start: 50px; }
  small { display: block; color: var(--soft); font-size: var(--small); }
  [data-testid="voice-state"]:not(:has(p)) { margin-top: calc(-1 * var(--s3)); } /* it is there for who listens, and takes no room */
  .why { color: var(--ink); }
  .fields { display: grid; gap: var(--s3); width: 100%; }
  details .card:first-of-type { border-top: 1px solid var(--line); }
  summary { display: inline-flex; align-items: center; min-height: var(--size-tap); font-weight: var(--w-strong); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; list-style: none; }
  summary::-webkit-details-marker { display: none; }
  .try { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s3); }
  .try > :global(.button) { margin: 0; }
  .bad { color: var(--red); font-weight: var(--w-strong); }
  @media (max-width: 480px) { .body { padding-inline-start: var(--s4); } .card > label { grid-template: 'dot name' auto 'dot about' auto 'dot beside' auto / auto 1fr; padding-block: var(--s2); } .beside { text-align: start; } }
</style>
