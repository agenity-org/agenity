<!--
  Repeats: the places where nothing new begins because too much was done again there, each with the ticket that builds it
  anew, and the tickets of which something was done again, the dearest first. Each is a link (docs/adr/0081).

    p    the numbers of the project, from the daemon
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { ticketLink } from '../../frame/does.svelte.js';
  import { w as words } from '../../words/index.js';
  let { p } = $props();
  const w = words.once, FEW = 6, MORE = 24;
  const list = $derived(p.once.list ?? []), many = $derived(p.once.many ?? list.length);
  let shown = $state(FEW);
  $effect.pre(() => { p.name; shown = FEW; });
</script>

{#if p.once.shut?.length}
  <section aria-labelledby="shut" data-testid="shut">
    <h2 id="shut">{w.shut}</h2>
    <Rows label={w.shut}>
      {#each p.once.shut as one (one.place)}<Row title={one.place} more={w.shutSays(one)} {...ticketLink({ number: one.anew }, p.name) ?? {}} />{/each}
    </Rows>
  </section>
{/if}

<section aria-labelledby="done-again" data-testid="repeats">
  <h2 id="done-again">{w.list}{#if many}{' '}<small>{words.home.numbers.inTickets(many)}</small>{/if}</h2>
  {#if list.length}
    <Rows label={w.list}>
      {#each list.slice(0, shown) as one (one.number)}<Row title={`#${one.number} ${one.title}`} more={w.says(one)} {...ticketLink(one, p.name) ?? {}} />{/each}
    </Rows>
    {#if list.length > shown}<Button data-leads onclick={() => (shown += MORE)}>{w.more(Math.min(MORE, list.length - shown))}</Button>
    {:else if many > list.length}<p>{w.moreNot(many - list.length)}</p>{/if}
  {:else}<p>{w.listNone}</p>{/if}
</section>

<style>
  section { margin-top: var(--s5); }
  h2 { font-size: var(--name); }
  h2 small { font-size: var(--small); font-weight: var(--w-text); color: var(--soft); }
  p { color: var(--soft); font-size: var(--small); }
</style>
