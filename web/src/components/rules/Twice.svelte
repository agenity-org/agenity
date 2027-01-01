<!--
  Twice: which tickets are read a second time (docs/adr/0085), at that line of the table: how many labels and paths ask for it, and by a tap both lists, which who may
  change them writes here.

    name       of the line
    lists      as the daemon says them: [{ id, is, base, set }]
    project, may, no, does   see Rules
    all else goes to the button: its place among the cells of the table, which are one stop of the Tab key for who may change them
-->
<script module>
  export const LISTS = '/rules/second-reader';
</script>

<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  let { name, lists, project = '', may = false, no = '', does, ...rest } = $props();
  const t = w.rules, many = (id) => lists.find((one) => one.id === id)?.is.length ?? 0, set = $derived(lists.some((one) => one.set));

  let writes = $state(null), busy = $state(false), tried = $state(false);
  function shows() { tried = false; writes = Object.fromEntries(lists.map((one) => [one.id, one.is.join('\n')])); }
  const entries = (id) => writes[id].split('\n').map((line) => line.trim()).filter(Boolean);
  async function saves() {
    busy = tried = true;
    let well = true;
    for (const { id, is } of lists) if (entries(id).join('\n') !== is.join('\n')) well = !!(await does(LISTS, 'PUT', { list: id, entries: entries(id) })) && well;
    busy = false;
    if (well) writes = null;
  }
</script>

<button type="button" aria-haspopup="dialog" {...rest} onclick={shows}><span>{name}</span><small>{t.twice.short(many('labels'), many('paths'))}{#if set}<span class="heard">, {t.skill.changed}</span><i></i>{/if}</small></button>

{#if writes}
  <Sheet title={t.twice.title} kicker={t.holds(project && projectName(project))} fixed={may} onclose={() => { writes = null; }} {actions} data-testid="twice">
    <p>{t.twice.what}</p>
    {#if may}
      <form id="twice" onsubmit={(e) => { e.preventDefault(); if (!busy) saves(); }}>
        {#each lists as one (one.id)}<Field label={t.twice[one.id]} why={one.id === 'paths' ? t.twice.pathWhy : t.twice.eachLine} code={one.id === 'paths'}><textarea bind:value={writes[one.id]} rows={Math.min(Math.max(one.is.length + 1, 3), 9)} spellcheck="false" autocapitalize="off"></textarea></Field>{/each}
      </form>
      {#if no && tried && !busy}<p class="bad" role="alert">{no}</p>{/if}
    {:else}{#each lists as one (one.id)}<h3>{t.twice[one.id]}</h3><p>{one.is.join(', ') || t.twice.none}</p>{/each}{/if}
  </Sheet>
{/if}
{#snippet actions()}{#if may}<Button sun type="submit" form="twice" {busy}>{t.role.save}</Button>{/if}<Button onclick={() => { writes = null; }}>{may ? w.parts.cancel : w.parts.close}</Button>{/snippet}

<style>
  button { display: grid; align-content: center; width: 100%; min-height: var(--size-tap); padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: start; cursor: pointer; }
  button > span { text-decoration: underline; text-decoration-color: var(--edge); text-underline-offset: 3px; }
  @media (hover: hover) { button:hover > span { text-decoration-color: currentColor; } }
  button:focus-visible { outline-offset: -2px; }
  small { color: var(--soft); font-size: var(--tiny); font-weight: var(--w-text); line-height: 1.2; }
  i { display: inline-block; width: 8px; height: 8px; margin-inline-start: 6px; border-radius: 50%; background: var(--warn); }
  form { margin-top: var(--s4); }
  h3 { margin: var(--s4) 0 var(--s1); }
  .bad { margin-top: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
