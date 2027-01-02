<!--
  Answers: the form of an answer (docs/adr/0065): one of several, several, a number, a day, a file, words, a yes that says what it does, or whether a
  ticket works. The daemon says which form it is; a form gives exactly what it asks for, and a yes counts only for what stood there (is.shown).

    is        the item
    typed     what they have begun to write, to bind
    ticket    what a link to its ticket needs
    onsent
    gives()   an answer from elsewhere: words from the box below
-->
<script>
  import { tick } from 'svelte';
  import { answers, MOST, readFile } from '../../lib/inbox.svelte.js';
  import { lang, w } from '../../words/index.js';
  import Button from '../../parts/Button.svelte';
  import SayBox from '../../parts/SayBox.svelte';
  let { is, typed = $bindable(''), ticket = null, onsent = () => {} } = $props();
  const t = w.inbox, id = $props.id();

  const YOURS = t.youDecide, all = $derived((is.choices || []).filter((c) => c.toLowerCase() !== YOURS.toLowerCase()));
  const decides = $derived(is.kind === 'question' && is.form !== 'yes');
  let some = $state([]), date = $state(''), files = $state.raw([]), wrong = $state(''), reads = $state(false), notYet = $state(false), field = $state(), picks = $state();
  let number = $state(null);
  const n = $derived(is.number), at = $derived(number ?? n?.is ?? 0), step = $derived(n?.step || 1);
  const fits = (x) => Math.min(n?.to ?? Infinity, Math.max(n?.from ?? -Infinity, x));
  const steps = (by) => { number = Number(fits(at + by * step).toFixed(6)); }; // 0.1 + 0.2
  const size = $derived(files.reduce((sum, f) => sum + f.size, 0));

  export function gives(given, says, words = '') { onsent(); answers(is.id, says, { ...given, shown: is.shown }, words); }
  const inWords = (text) => gives({ text: text.trim() }, text.trim(), text);
  const one = (c) => gives({ choices: [c] }, c);
  async function sendFiles() {
    wrong = '';
    if (size > MOST) { wrong = t.tooBig; return; }
    reads = true;
    try { gives({ files: await Promise.all(files.map(readFile)) }, files.map((f) => f.name).join(', ')); } catch (e) { wrong = e.message; }
    reads = false;
  }
  async function opens() { notYet = !notYet; await tick(); field?.focus(); }
  const day = (d) => new Date(`${d}T12:00`).toLocaleDateString(lang, { weekday: 'long', day: 'numeric', month: 'long' });
</script>

{#snippet yours()}{#if decides}<Button onclick={() => inWords(YOURS)}>{YOURS}</Button>{/if}{/snippet}

<div class="form" data-kind={is.kind} data-form={is.form} role="group" aria-labelledby="{id}-of" data-testid="in-form">
  <h3 id="{id}-of">{is.kind === 'news' ? t.ifYouWant : t.form[is.form] ?? t.form.text}</h3>
  {#if is.form === 'one'}
    <div class="choices">{#each all as c (c)}<Button onclick={() => one(c)}>{c}</Button>{/each}{@render yours()}</div>
  {:else if is.form === 'many'}
    <div class="ticks">{#each all as c (c)}<label><input type="checkbox" value={c} bind:group={some} /><span>{c}</span></label>{/each}</div>
    <div class="does"><Button full disabled={!some.length} onclick={() => { const chosen = all.filter((c) => some.includes(c)); gives({ choices: chosen }, chosen.join(', ')); }}>{t.send}</Button>{@render yours()}</div>
  {:else if is.form === 'number'}
    <div class="does">
      <Button onclick={() => steps(-1)} disabled={at <= (n?.from ?? -Infinity)} aria-label={t.less}>−</Button>
      <input type="number" inputmode="decimal" aria-label={t.form.number} aria-describedby="{id}-range" min={n?.from} max={n?.to} step={n?.step || 'any'} value={at} oninput={(e) => { number = e.currentTarget.value === '' ? null : e.currentTarget.valueAsNumber; }} />
      <Button onclick={() => steps(1)} disabled={at >= (n?.to ?? Infinity)} aria-label={t.more}>+</Button>
      {#if n?.unit}<span>{n.unit}</span>{/if}
    </div>
    {#if n?.from !== undefined || n?.to !== undefined}<p class="soft" id="{id}-range">{t.range(n.from, n.to, n.unit)}</p>{/if}
    <div class="does"><Button full disabled={at !== fits(at)} onclick={() => gives({ number: at }, `${at}${n?.unit ? ` ${n.unit}` : ''}`)}>{t.send}</Button>{@render yours()}</div>
  {:else if is.form === 'date'}
    <div class="does"><input type="date" aria-label={t.form.date} bind:value={date} /></div>
    <div class="does"><Button full disabled={!date} onclick={() => gives({ date }, day(date))}>{t.send}</Button>{@render yours()}</div>
  {:else if is.form === 'file'}
    <input class="heard" type="file" multiple bind:this={picks} tabindex="-1" aria-hidden="true" onchange={(e) => { files = [...files, ...e.currentTarget.files]; e.currentTarget.value = ''; }} data-testid="in-files" />
    {#if files.length}<ul role="list">{#each files as f, i (i)}<li><span>{f.name}, {w.home.bytes(f.size)}</span><Button sign="close" label={t.drop(f.name)} onclick={() => { files = files.filter((o) => o !== f); }} /></li>{/each}</ul>{:else}<p class="soft">{t.noFile}</p>{/if}
    <div class="does"><Button full={!files.length} onclick={() => picks.click()}>{t.chooseFile}</Button>{#if files.length}<Button full busy={reads} onclick={sendFiles}>{t.send}</Button>{/if}</div>
  {:else if is.form === 'yes'}
    <div class="does">{#each is.choices as c, i (c)}<Button full={i === 0 && !(is.over === 'rule' && is.choices.length > 2) && (is.over !== 'mcp' || /^yes\b/i.test(c))} onclick={() => one(c)}>{c}</Button>{/each}</div>
    {#if is.lasts || is.kind !== 'news'}<p class="soft">{is.lasts || t.counts}</p>{/if}
  {:else if is.form === 'proof'}
    <div class="does">
      <Button full onclick={() => one(all[0])}>{all[0]}</Button>
      <Button aria-expanded={notYet || !!typed} onclick={opens}>{all[1]}</Button>
      {#if ticket}<Button quiet {...ticket}>{w.board.openIt}</Button>{/if}
      {@render yours()}
    </div>
    {#if notYet || typed}<SayBox bind:value={typed} bind:element={field} label={w.board.whatNot} placeholder={w.board.whatNot} onsend={(text) => gives({ choices: [all[1]], text: text.trim() }, `${all[1]}: ${text.trim()}`, text)} testid="in-own" />{/if}
  {:else}
    <SayBox bind:value={typed} label={t.form.text} placeholder={t.mineHere} onsend={inWords} testid="in-own" />
    {#if decides}<div class="does">{@render yours()}</div>{/if}
  {/if}
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
</div>

<style>
  .form { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); padding: var(--s4); border-radius: var(--round); background: var(--sun-wash); }
  .form[data-kind='approval'] { background: var(--warn-wash); }
  .form[data-kind='task'] { background: var(--sea-wash); }
  h3 { font-size: var(--text); }
  .choices { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s2); }
  .choices > :global(.button) { justify-content: flex-start; }
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .ticks { display: grid; }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); cursor: pointer; }
  label input { flex: none; width: 22px; height: 22px; margin: 0; accent-color: var(--sun); }
  input:is([type='number'], [type='date']) { box-sizing: border-box; min-height: var(--size-tap); padding: 0 var(--s3); border: 1px solid var(--edge); border-radius: var(--round-s); background: var(--ground); color: var(--ink); font: inherit; font-size: max(1rem, 16px); }
  input[type='number'] { width: 7rem; text-align: center; }
  ul { margin: 0; padding: 0; list-style: none; }
  li { display: flex; align-items: center; justify-content: space-between; gap: var(--s2); min-height: var(--size-tap); }
  li span { min-width: 0; overflow-wrap: anywhere; }
  .soft { font-size: var(--small); color: var(--ink); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
</style>
