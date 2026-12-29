<!-- WsTeamText: the text that every agent of a team reads (its CLAUDE.md), to read and to change. -->
<script>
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
  <p class="none">There is no project yet.</p>
{:else}
  <div class="head">
    <label for="rules-of">Project</label>
    <select id="rules-of" bind:value={name}>
      {#each teams as t (t.name)}<option value={t.name}>{t.name}</option>{/each}
      {#if !teams.some((t) => t.name === name)}<option value={name}>{name}</option>{/if}
    </select>
  </div>
  <textarea rows="16" aria-label={`Rules of ${name}`} bind:value={draft} placeholder="Nothing is written yet. For example: write tests first. Ask before you change the prices."></textarea>
  <div class="foot">
    <p class:bad={error} role="status">{error || says}</p>
    {#if changed}<button type="button" onclick={() => (draft = text)} disabled={busy}>Undo</button>{/if}
    <button class="go" type="button" onclick={save} disabled={busy || !changed}>{busy ? 'Saving…' : 'Save'}</button>
  </div>
{/if}

<style>
  .head { display: flex; align-items: center; gap: 0.7rem; margin-bottom: 0.7rem; font-size: 0.88rem; font-weight: 600; }
  select, textarea { box-sizing: border-box; border: 1px solid var(--calm-border-strong); border-radius: 10px; background: var(--calm-input); color: var(--calm-fg); font: inherit; }
  select { min-height: 38px; padding: 0 0.6rem; font-weight: 500; }
  textarea { display: block; width: 100%; padding: 0.8rem 0.9rem; resize: vertical; font-size: 0.88rem; line-height: 1.55; }
  textarea::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  .foot { display: flex; align-items: center; gap: 0.6rem; margin-top: 0.7rem; }
  .foot p { flex: 1; margin: 0; font-size: 0.86rem; color: var(--calm-fg-muted); }
  .foot p.bad { color: var(--calm-danger-text); }
  .foot button { min-height: 38px; padding: 0 1rem; border: 1px solid var(--calm-border-strong); border-radius: 10px; background: var(--calm-surface); color: var(--calm-fg); font: inherit; font-weight: 600; cursor: pointer; }
  .foot .go { border-color: transparent; background: var(--calm-primary); color: var(--calm-on-primary); }
  .foot .go:disabled { background: var(--calm-chip); color: var(--calm-fg-muted); cursor: default; }
  .none { padding: 2rem 0; text-align: center; color: var(--calm-fg-muted); }
  @media (max-width: 700px) { select, textarea { font-size: 16px; } .foot button { min-height: 44px; } }
</style>
