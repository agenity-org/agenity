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

  let { onchange = () => {} } = $props();

  const API = "/api/v1";
  const HALVES = ["listen", "speak"];
  const NOBODY = { voice: "", place: "" }, BROWSER = { voice: "browser", place: "browser" };
  const TRY = "Hello. This is how I sound.";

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
      if (p?.files) await bring(p.files, spokenLanguage().now);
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
    if (!complete(shown)) { error = placeOf(voiceOf(shown)).needs_key ? "Connect it first, or choose another voice." : "Fill in what is missing, or choose another voice."; return false; }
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
      onMicrophone: (name) => { microphone = name || "the microphone"; },
      onLevel: (l) => { level = l; },
      onWords: (w) => { heard = w; },
      onSaid: (w) => { heard = w; over(); },
      onQuiet: () => over("Nobody has spoken."),
      onTrouble: over,
    });
  }

  const how = (h) => !h.name ? "Your browser does it."
    : h.state === "failed" ? `${h.reason || "It does not answer."} Until it works, your browser does it.`
    : h.state === "starting" ? `It is starting. ${h.reason ?? ""} Until then your browser does it.` : "It is ready.";
  const lines = $derived(!now || !active || active === "browser" ? [] : how(now.listen) === how(now.speak) ? [how(now.listen)] : [`Listening: ${how(now.listen)}`, `Reading out: ${how(now.speak)}`]);
  const failed = $derived(HALVES.some((h) => now?.[h].state === "failed"));
  const who = (h) => (h.state === "off" ? "nobody" : h.name || "your browser");

  /** What a voice cannot do in the language of this person, so that nobody wonders later. */
  function foreign(v) {
    const code = spokenLanguage().now.split("-")[0].toLowerCase(), lacks = (half) => !!v[half]?.languages?.length && !v[half].languages.includes(code);
    if (!code || (!lacks("listens") && !lacks("speaks"))) return "";
    let name = code;
    try { name = new Intl.DisplayNames(["en"], { type: "language" }).of(code); } catch {}
    return `It does not ${[lacks("listens") && "understand", lacks("speaks") && "speak"].filter(Boolean).join(" or ")} ${name}. For that your browser helps.`;
  }
  function browserLacks() {
    const { listens, reads } = browserCan();
    return listens && reads ? "" : reads ? "This browser reads the answers to you, but it cannot listen. Chrome, Edge and Safari can."
      : listens ? "This browser listens, but it has no voice to read the answers to you." : "This browser can neither listen nor speak. Chrome, Edge and Safari can.";
  }
</script>

{#snippet card(id, name, about, v)}
  {@const p = v && placeOf(v)}
  {@const shut = !!v && !open(p)}
  {@const on = shown === id}
  <div class="card" class:on class:shut>
    <label>
      <input type="radio" name="voice" value={id} checked={on} disabled={shut && active !== id} onchange={() => choose(id)} />
      <span><b>{name}</b>{#if active === id && !on}<em>In use</em>{/if}
        <small>{about}</small>
        {#if v?.costs}<small>{v.costs}</small>{/if}
        {#if shut && active !== id}<small class="why">Not possible here yet: {p.missing}</small>{/if}
        {#if id === "browser" && browserLacks()}<small class="why">{browserLacks()}</small>{/if}</span>
    </label>
    {#if on && v}
      <div class="body">
        {#if active !== id && v.needs}<small>{v.needs}</small>{/if}
        {#if p.about && (id === "browser" ? browserCan().listens : active !== id || now.listen.voice !== "browser" || (id === "own" && changed))}<small>{p.about}</small>{/if}
        {#if foreign(v)}<small>{foreign(v)}</small>{/if}
        {#if id === "own"}
          <div class="fields">
            <label>Address <input type="url" bind:value={own.address} placeholder="https://voice.example.com/v1" autocomplete="off" /></label>
            <label>Key, if it needs one <input type="password" bind:value={own.key} placeholder={now.own?.key_id && now.own.address === own.address.trim() ? "It is stored" : ""} autocomplete="off" /></label>
            <label>Model that listens <input bind:value={own.listen} placeholder="whisper-large-v3" autocomplete="off" /></label>
            <label>Model that speaks <input bind:value={own.speak} placeholder="kokoro" autocomplete="off" /></label>
            <label>Name of its voice <input bind:value={own.voice} placeholder="af_heart" autocomplete="off" /></label>
            <small>What you leave empty, your browser does.</small>
          </div>
        {:else if p.connect}
          {#if p.missing}<small class="why">{p.missing} Connect it again.</small>{/if}
          {#if p.connect.url}
            <p role="status">Say yes on the page of {p.key_for}. It shows the code <b>{p.connect.code}</b>.</p>
            <a href={p.connect.url} target="_blank" rel="noopener noreferrer">Open that page again</a>
          {:else if p.connect.reason && !error}<p class="bad" role="alert">{p.connect.reason}</p>{/if}
        {:else if p.needs_key}
          <div class="fields">
            {#if p.missing}<small class="why">{p.missing} Enter another one.</small>{/if}
            <label>Your {p.key_for} key <input type="password" bind:value={key} autocomplete="off" /></label>
            {#if p.get_key}<a href={p.get_key} target="_blank" rel="noopener noreferrer">Get one at {p.key_for}</a>{/if}
          </div>
        {/if}
        {#if busy && p.files}<p role="status">It is being fetched. That can take a moment, and is only once.</p>{/if}
        {#if error}<p class="bad" role="alert">{error}</p>{/if}
        {#if p.connect}
          {#if !p.connect.url}<button class="go" type="button" disabled={asks} onclick={() => connect(id, p)}>{asks ? "One moment…" : `Connect ${p.key_for}`}</button>{/if}
        {:else if active !== id || p.needs_key || failed || error || (id === "own" && changed)}
          <button class="go" type="submit" disabled={busy || !complete(id)}>{busy ? "One moment…" : p.needs_key ? "Connect" : active === id && id === "own" && changed ? "Save" : failed && active === id || (error && plain(id)) ? "Try again" : "Switch it on"}</button>
        {/if}
        <div role="status" data-testid="voice-state">{#if active === id}{#each lines as l}<p>{l}</p>{/each}{/if}</div>
        {#if active === id}
          <p class="try">
            {#if tries}<button class="link" type="button" onclick={quiet}>Stop</button>{:else}<button class="link" type="button" onclick={tryIt} disabled={busy}>Try it</button>{/if}
            <span role="status" data-testid="voice-try">{note}
              {#if tries === "speaks"}You hear: “{TRY}”{:else if tries === "listens"}{heard ? `You are saying: “${heard}”` : "Now say a sentence."} {listenerSays(listener)}{:else if heard}You said: “{heard}”{/if}</span>
            {#if tries === "listens" && microphone}{#key microphone}<MicLevel {level} name={microphone} />{/key}{/if}
          </p>
        {/if}
      </div>
    {:else if on && error}<p class="bad body" role="alert">{error} <button class="link" type="submit" disabled={busy}>Try again</button></p>{/if}
  </div>
{/snippet}

<section class="voice" aria-label="Voice" data-testid="setup-voice">
  {#if !now}
    {#if error}<p class="bad" role="alert">{error} <button class="link" type="button" onclick={begin}>Try again</button></p>{:else}<p>Looking what there is…</p>{/if}
  {:else}
    <form onsubmit={save}>
      <fieldset>
        <legend>Choose a voice</legend>
        {#if active === null}<p data-testid="voice-mix">Now {who(now.listen)} listens, and {who(now.speak)} reads the answers out.</p>{/if}
        {@render card("", "No voice", "You type and read.", undefined)}
        {#each early as v (v.id)}{@render card(v.id, v.name, v.about, v)}{/each}
        {#if more.length}
          <details open={more.some((v) => v.id === shown)}>
            <summary>More voices</summary>
            {#each more as v (v.id)}{@render card(v.id, v.name, v.about, v)}{/each}
          </details>
        {/if}
      </fieldset>
    </form>
  {/if}
</section>

<style>
  .voice { max-width: 42rem; color: var(--calm-fg); line-height: 1.5; }
  fieldset { display: flex; flex-direction: column; gap: 0.5rem; margin: 0 0 1.1rem; padding: 0; border: 0; min-width: 0; }
  legend { padding: 0; margin: 0 0 0.5rem; font-weight: 600; }
  .card { margin: 0; padding: 0; box-shadow: none; border: 1px solid var(--calm-border); border-radius: 12px; background: var(--calm-surface); }
  .card.on { border-color: var(--calm-accent); }
  .card.shut { border-style: dashed; }
  .card:has(input[type="radio"]:focus-visible) { outline: 3px solid var(--calm-accent); outline-offset: 1px; }
  .card > label { display: flex; align-items: flex-start; gap: 0.7rem; padding: 0.7rem 0.9rem; cursor: pointer; }
  .card.shut > label { cursor: default; }
  .card > label input { margin: 0.3rem 0 0; }
  .card > label span { min-width: 0; }
  .card em { margin-left: 0.6rem; font-style: normal; font-size: 0.8rem; color: var(--calm-ok-text); }
  .body { display: grid; gap: 0.55rem; justify-items: start; padding: 0 0.9rem 0.8rem 2.5rem; }
  small { display: block; font-size: 0.85rem; color: var(--calm-fg-muted); }
  .why { color: var(--calm-fg); }
  .fields { display: grid; gap: 0.6rem; width: 100%; }
  .fields label { display: grid; gap: 0.25rem; font-size: 0.9rem; }
  .fields input { box-sizing: border-box; width: 100%; padding: 0.55rem 0.7rem; font: inherit; color: var(--calm-fg); background: var(--calm-bg); border: 1px solid var(--calm-border-strong); border-radius: 8px; }
  .fields input::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  .fields input:focus-visible, .go:focus-visible, .link:focus-visible, summary:focus-visible, a:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  details { display: block; }
  details .card { margin-top: 0.5rem; }
  summary { display: inline-block; min-height: 44px; line-height: 44px; padding: 0 0.2rem; color: var(--calm-accent-2-text, #87ceeb); text-decoration: underline; cursor: pointer; list-style: none; }
  summary::-webkit-details-marker { display: none; }
  a { justify-self: start; font-size: 0.9rem; color: var(--calm-accent-2-text, #87ceeb); }
  .go { min-height: 44px; padding: 0 1.4rem; border: 0; border-radius: 10px; background: var(--calm-primary); color: var(--calm-on-primary); font: inherit; font-weight: 700; cursor: pointer; }
  .go:disabled { background: var(--calm-border); color: var(--calm-fg-muted); cursor: not-allowed; }
  p { margin: 0; color: inherit; }
  .try { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 0.8rem; }
  .bad { color: var(--calm-danger-text, #e74c3c); }
  .link { min-height: 32px; padding: 0.2rem 0; border: 0; background: none; color: var(--calm-accent-2-text, #87ceeb); font: inherit; text-decoration: underline; cursor: pointer; }
  @media (max-width: 480px) { .body { padding-left: 0.9rem; } .go { width: 100%; } .fields input { font-size: 16px; } }
</style>
