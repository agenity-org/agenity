<!-- WsTeamText: the text that every agent of a team reads (its CLAUDE.md), to read and to change. -->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Field from '../../parts/Field.svelte';
  import { untrack } from 'svelte';
  import { ask } from '../../lib/setup.js';
  import more from '../../words/more.js';

  const w = more.rules;

  let { teams = [], team = '' } = $props();
  let name = $state(untrack(() => team));
  let text = $state('');
  let draft = $state('');
  let says = $state('');
  let error = $state('');
  let busy = $state(false);
  const changed = $derived(draft !== text);

  $effect(() => { if (!name && teams.length) name = teams[0].name; });
  $effect(() => { if (name) load(name); });
  async function load(of) {
    says = error = '';
    try { const { body = '' } = await ask(`/teams/${encodeURIComponent(of)}/canon`); if (of === name) text = draft = body; }
    catch (e) { if (of === name) { text = draft = ''; error = e?.message || String(e); } }
  }
  async function save() {
    busy = true; says = error = '';
    try { await ask(`/teams/${encodeURIComponent(name)}/canon`, 'PUT', { body: draft }); text = draft; says = w.saved; }
    catch (e) { error = e?.message || String(e); }
    busy = false;
  }
</script>

<h2>{more.places.rules}</h2>
<p class="lede">{w.why}</p>
{#if !name}
  <Empty title={w.none}>{w.noneWhy}</Empty>
{:else}
  <div class="rules">
    <Field label={w.project}>
      <select bind:value={name}>
        {#each teams as t (t.name)}<option value={t.name}>{t.name}</option>{/each}
        {#if !teams.some((t) => t.name === name)}<option value={name}>{name}</option>{/if}
      </select>
    </Field>
    <Field label={w.of(name)} trouble={error}><textarea rows="14" bind:value={draft} placeholder={w.example}></textarea></Field>
    <div class="foot">
      <Button full onclick={save} {busy} disabled={!changed}>{busy ? w.saving : w.save}</Button>
      {#if changed}<Button onclick={() => (draft = text)} disabled={busy}>{w.undo}</Button>{/if}
      <p role="status">{says}</p>
    </div>
  </div>
{/if}

<style>
  .rules { max-width: 40rem; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin-top: var(--s3); }
  .foot p { flex: 1 1 12rem; color: var(--soft); font-size: var(--small); }
</style>
