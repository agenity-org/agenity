<!--
  Rules: the text that every agent of a team reads (its CLAUDE.md), to read and to change.
    team     the name of the team
    onread   (text) what is written now, when it was read and when it was saved
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { team, onread = () => {} } = $props();
  const t = w.settings;
  let text = $state(null), draft = $state(''), says = $state(''), trouble = $state(''), busy = $state(false);
  const path = $derived(`/teams/${encodeURIComponent(team)}/canon`), changed = $derived(text !== null && draft !== text);

  $effect(() => { load(path); });
  async function load(of) {
    text = null; says = trouble = '';
    try { const { body = '' } = await ask(of); if (of === path) { text = draft = body; onread(body); } }
    catch (e) { if (of === path) trouble = t.notRead(e.message); }
  }
  async function save() {
    busy = true; says = trouble = '';
    try { await ask(path, 'PUT', { body: draft }); text = draft; onread(text); says = t.rules.saved; }
    catch (e) { trouble = e.message; }
    busy = false;
  }
</script>

<Field label={t.rules.label(team)} {trouble}>
  <textarea rows="12" bind:value={draft} placeholder="{t.rules.none} {t.rules.example}" disabled={text === null}></textarea>
</Field>
<div class="does">
  <Button full disabled={!changed} {busy} onclick={save}>{busy ? t.saving : t.save}</Button>
  {#if changed && !busy}<Button onclick={() => (draft = text)}>{t.undo}</Button>{/if}
  <p role="status">{says}</p>
</div>

<style>
  .does { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s3); margin-top: var(--s3); }
  p { color: var(--soft); font-size: var(--small); }
</style>
