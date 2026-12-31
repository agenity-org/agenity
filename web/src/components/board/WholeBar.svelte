<!--
  WholeBar: how far a whole is: "656 of 1,284 points done", and a bar with its parts. The numbers are the daemon's.

    whole     { tickets, points, parts }: the backlog of a project, or an epic
    sprint    a sprint runs
    small     the bar alone: whoever shows it says the numbers beside it
-->
<script>
  import { wayOf } from '../../lib/backlog.js';
  import w from '../../words/board.js';
  let { whole, sprint = false, small = false } = $props();
  const is = $derived(wayOf(whole)), parts = $derived(is.parts.filter(([, n]) => n > 0));
  const name = (id) => (id === 'now' && !sprint ? w.partsAlone.now : id === 'ready' && is.unit === 'ticket' ? w.partsAlone.ready : w.parts[id]);
</script>

{#snippet bar()}<span class="bar" aria-hidden="true">{#each parts as [id, n] (id)}<i class={id} style:flex-grow={n}></i>{/each}</span>{/snippet}

{#if small}{@render bar()}{:else}
  <section class="whole" data-testid="whole">
    <p>{#each w.progress(is.done, is.all, is.unit) as part, i (i)}{#if i % 2}{` ${part} `}{:else}<b>{part}</b>{/if}{/each}</p>
    {@render bar()}
    <ul role="list">{#each parts as [id, n] (id)}<li><i class={id} aria-hidden="true"></i>{name(id)} <b>{w.say(n)}</b></li>{/each}</ul>
  </section>
{/if}

<style>
  .whole { display: grid; grid-template-columns: max-content minmax(0, 1fr); align-items: center; gap: var(--s2) var(--s5); }
  .whole p { font-size: var(--name); font-variant-numeric: tabular-nums; }
  .bar { display: flex; gap: 2px; width: 100%; height: 18px; border-radius: 6px; background: var(--line); overflow: hidden; }
  i { flex: 0 1 0; min-width: 3px; background: var(--of); }
  .done { --of: var(--sun); }
  .now { --of: color-mix(in srgb, var(--sun) 62%, var(--ground)); }
  .ready { --of: color-mix(in srgb, var(--sun) 28%, var(--ground)); }
  .unsized { background: repeating-linear-gradient(-45deg, color-mix(in srgb, var(--sun) 34%, var(--ground)) 0 4px, color-mix(in srgb, var(--sun) 12%, var(--ground)) 4px 8px); }
  ul { grid-column: 2; display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: 0; padding: 0; list-style: none; color: var(--soft); font-size: var(--small); }
  li { display: inline-flex; align-items: center; gap: var(--s2); }
  li b { color: var(--ink); font-variant-numeric: tabular-nums; }
  li i { flex: 0 0 auto; width: 12px; height: 12px; border-radius: 3px; }
  @media (max-width: 719px) { .whole { grid-template-columns: minmax(0, 1fr); } ul { grid-column: 1; } }
  @media (forced-colors: active) { i { forced-color-adjust: none; } }
</style>
