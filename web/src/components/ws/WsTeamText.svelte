<!-- WsTeamText: the text that every agent of a team reads (its CLAUDE.md), to read and to change. -->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Field from '../../parts/Field.svelte';
  import { untrack } from 'svelte';
  import { ask } from '../../lib/setup.js';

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
    try { await ask(`/teams/${encodeURIComponent(name)}/canon`, 'PUT', { body: draft }); text = draft; says = 'Saved. The agents of this project read it from now on.'; }
    catch (e) { error = e?.message || String(e); }
    busy = false;
  }
</script>

<h2>Project rules</h2>
<p class="lede">What every agent of a project reads, whatever its role is.</p>
{#if !name}
  <Empty title="There is no project yet">With your first work comes the first project, and its rules stand here.</Empty>
{:else}
  <div class="rules">
    <Field label="Project">
      <select bind:value={name}>
        {#each teams as t (t.name)}<option value={t.name}>{t.name}</option>{/each}
        {#if !teams.some((t) => t.name === name)}<option value={name}>{name}</option>{/if}
      </select>
    </Field>
    <Field label={`Rules of ${name}`} trouble={error}><textarea rows="14" bind:value={draft} placeholder="Nothing is written yet. For example: write tests first. Ask before you change the prices."></textarea></Field>
    <div class="foot">
      <Button full onclick={save} {busy} disabled={!changed}>{busy ? 'Saving…' : 'Save'}</Button>
      {#if changed}<Button onclick={() => (draft = text)} disabled={busy}>Undo</Button>{/if}
      <p role="status">{says}</p>
    </div>
  </div>
{/if}

<style>
  .rules { max-width: 40rem; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); margin-top: var(--s3); }
  .foot p { flex: 1 1 12rem; color: var(--soft); font-size: var(--small); }
</style>
