<!--
  BringThing: one thing that was found in the notes, with the place where it stands. The person takes it along or not, corrects its
  words, or says that it is something else.

  Props:
    thing           as the daemon says it
    than            the words of the thing that counts instead
    onsay(change)   what the person says about it; a promise
    onopen(place)   shows where it stands
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { GROUPS } from '../../lib/bring.js';
  import { w } from '../../words/index.js';

  let { thing: t, than = '', onsay, onopen } = $props();
  const b = w.bring;

  let edits = $state(false), words = $state(''), kind = $state(''), busy = $state(false), error = $state('');
  let doubt = $state.raw(null); // what they said, and the daemon thinks that a secret could stand in it
  // One after another, and nothing is switched off meanwhile: whoever uses the keyboard would lose their place.
  let last = Promise.resolve();
  const say = (change) => (last = last.then(async () => {
    busy = true; error = ''; doubt = null;
    try { await onsay(change); if ('kind' in change) edits = false; } // a tick that arrives late does not shut what they write in
     catch (e) { error = b.notChanged(e?.message || String(e)); if (e?.held) doubt = change; } finally { busy = false; }
  }));
  const edit = () => { words = t.text; kind = t.kind; error = ''; doubt = null; edits = !edits; };
  const title = $derived(t.text.split('\n')[0]), short = $derived(title.length > 60 ? title.slice(0, 60) + '…' : title);
  const why = $derived(t.became && !t.ticket ? b.became : t.ticket ? b.thereIs(t.ticket, t.closed) : t.why === 'there' ? b.there
    : t.why === 'contrary' ? b.whys.contrary(than) : t.why === 'unsure' || t.why === 'secret' ? b.whys[t.why] : t.why === 'done' && t.kind !== 'done' ? b.whys.done : '');
  const at = $derived(t.in?.[0]);
  const inside = $derived(t.names && t.way === 'inside'); // because it could name somebody
</script>

<li class:out={!t.take} data-testid="bring-thing">
  <label>
    <input type="checkbox" checked={t.take} disabled={t.became} aria-label={b.take(short)} onchange={(e) => { const box = e.currentTarget; say({ take: box.checked }).finally(() => { box.checked = t.take; }); }} />
    <span class="words" dir="auto">{t.text}</span>
  </label>
  {#if why}<p class="from">{why}</p>{/if}
  {#if inside || t.nobody}<p class="from">{inside ? b.names : b.isNobody}</p>{/if}
  <p class="from acts">
    {#if t.said || (!at && !t.became)}<span>{b.yours}</span>{/if}
    {#if at}<Button quiet label={b.open(b.source(at.file, at.from, at.to))} onclick={() => onopen(at)}>{b.source(at.file, at.from, at.to)}</Button>{#if t.in.length > 1}<span>{b.andIn(t.in.length - 1)}</span>{/if}{/if}
    {#if !t.became}<Button quiet aria-expanded={edits} label={edits ? b.about(b.cancel, short) : b.correctIt(short)} onclick={edit}>{edits ? b.cancel : b.correct}</Button>{/if}
    {#if !t.became && inside && t.kind !== 'fact'}<Button quiet label={b.about(b.namesNobody, short)} onclick={() => say({ nobody: true })}>{b.namesNobody}</Button>
    {:else if !t.became && !inside && t.nobody}<Button quiet label={b.about(b.namesSomebody, short)} onclick={() => say({ nobody: false })}>{b.namesSomebody}</Button>{/if}
  </p>
  {#if edits}
    <form onsubmit={(e) => { e.preventDefault(); say({ text: words.trim() === t.text ? undefined : words, kind: kind === t.kind ? undefined : kind }); }}>
      <Field label={b.words}><textarea rows={Math.min(8, Math.max(3, words.split('\n').length + 1))} bind:value={words} dir="auto"></textarea></Field>
      <Field label={b.is}><select bind:value={kind}>{#each GROUPS as g (g)}{#if g !== 'order' || t.kind === 'order'}<option value={g}>{b.groups[g][0]}</option>{/if}{/each}</select></Field>
      <Button type="submit" {busy} onclick={(e) => { e.preventDefault(); e.currentTarget.closest('form').requestSubmit(); }}>{b.save}</Button>
    </form>
  {/if}
  {#if error}<p class="bad" role="alert">{error}{#if doubt} <Button quiet onclick={() => say({ ...doubt, sure: true })}>{b.noSecret}</Button>{/if}</p>{/if}
</li>

<style>
  li { padding: var(--s2) 0; border-top: 1px solid var(--line); }
  label { display: flex; align-items: flex-start; gap: var(--s3); min-height: var(--size-tap); padding-top: var(--s2); cursor: pointer; }
  input[type='checkbox'] { flex: 0 0 auto; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--ink); }
  .words { min-width: 0; overflow-wrap: anywhere; white-space: pre-line; } /* the steps of a task */
  .out .words { color: var(--soft); }
  .from { margin-inline-start: 32px; color: var(--soft); font-size: var(--small); }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 24px var(--s3); } /* as much as the buttons of a sentence reach out of their line */
  .from :global(.button) { font-size: inherit; text-align: start; overflow-wrap: anywhere; }
  form { display: grid; gap: var(--s3); justify-items: start; margin: var(--s2) 0 var(--s3) 32px; padding: var(--s4); background: var(--tint); }
  form :global(.field) { width: 100%; margin: 0; }
  textarea, select { width: 100%; }
  .bad { margin-inline-start: 32px; color: var(--red); font-weight: var(--w-strong); }
</style>
