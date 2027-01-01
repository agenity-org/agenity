<!--
  Gone: the roles or the skills that were taken away, below the others, with who did it and the way back.

    all       { id, name, by, at } of each one
    says(one)   what came of it, where there is something to say
    may       this person may bring one back
    busy      a change is on its way
    onagain(id)
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { w } from '../../words/index.js';
  import { clockOf } from '../team/times.js';
  let { all = [], says = () => '', may = false, busy = false, onagain } = $props();
  const t = w.rules, r = t.role;
</script>

{#if all.length}
  <section aria-labelledby="gone">
    <h2 id="gone">{r.gone}</h2>
    <Rows label={r.gone}>
      {#each all as one (one.id)}
        {#snippet again()}{#if may}<Button sign="reply" label={r.again(one.name)} {busy} onclick={() => onagain(one.id)} />{/if}{/snippet}
        <Row title={one.name} says={says(one)} more={t.by(one.by, clockOf(one.at))} tail={again} />
      {/each}
    </Rows>
  </section>
{/if}

<style>
  section { margin-block-start: var(--s5); }
  h2 { margin: 0 0 var(--s2); font-size: 1.0625rem; }
</style>
