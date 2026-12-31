<!--
  Faces: who is in a project, as round signs beside each other. Whoever listens hears the names.

    people    { name, you }, as lib/rights.svelte.js has them
    size      of one sign
    onclick   leads to the people. Without it the faces are a picture
-->
<script>
  import { w } from '../../words/index.js';
  let { people, size = 32, onclick = undefined, ...rest } = $props();
  const p = w.people.inProject, MOST = 5;
  const shown = $derived(people.length > MOST ? people.slice(0, MOST - 1) : people);
  const says = $derived(p.all(people.map((one) => (one.you ? p.you : one.name))));
</script>

{#if people.length}
  <svelte:element this={onclick ? 'button' : 'span'} type={onclick ? 'button' : undefined} role={onclick ? 'button' : 'img'} class="faces" class:leads={onclick} style:--size={`${size}px`} aria-label={says} title={says} {onclick} data-testid="faces" {...rest}>
    {#each shown as one, i (i)}<span class="face" class:you={one.you} aria-hidden="true">{(one.name || '?')[0].toUpperCase()}</span>{/each}
    {#if people.length > shown.length}<span class="face" aria-hidden="true">{p.more(people.length - shown.length)}</span>{/if}
  </svelte:element>
{/if}

<style>
  .faces { display: inline-flex; align-items: center; padding: 0; padding-inline-start: 6px; border: 0; background: none; color: inherit; }
  .leads { min-height: var(--size-tap); cursor: pointer; }
  .face { display: grid; place-items: center; box-sizing: border-box; min-width: var(--size); height: var(--size); margin-inline-start: -6px; padding: 0 2px; border: 2px solid var(--ground); border-radius: calc(var(--size) / 2); background: var(--ink); color: var(--ground); font-size: calc(var(--size) * 0.42); font-weight: var(--w-head); line-height: 1; }
  .you { background: var(--tint); color: var(--ink); box-shadow: inset 0 0 0 1px var(--edge); }
</style>
