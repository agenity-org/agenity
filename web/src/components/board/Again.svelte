<!--
  Again: whether a ticket was done in one go, what the repeats have cost, whose work it repairs and who repairs its own (docs/adr/0081).
  Before somebody begins: the place that it waits for.

    is         { times, tokens, mends, used, price, repairs }, from its sheet. Nothing as long as nobody has begun
    waits      { place, anew }, where nothing new begins there before ticket `anew` is proven
    project, agent   where it is
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { plain } from '../../lib/here.svelte.js';
  import { openTicket, to } from '../../lib/ticket.svelte.js';
  import { w as words } from '../../words/index.js';
  let { is, waits, project, agent = '' } = $props();
  const w = words.once;
  const at = (number) => ({ href: to({ project, number, agent }), onclick: (e) => { if (!plain(e)) return; e.preventDefault(); openTicket({ project, number, agent }); } });
</script>

<div data-testid="ticket-again">
  {#if waits?.place}<p><b>{w.waits(waits.place)}</b> <Button quiet {...at(waits.anew)}>#{waits.anew}</Button></p>{/if}
  {#if is}<p><b>{w.time(is.times)}</b>{#if is.mends}{#if is.used}{' '}{w.used(is.used)}{/if}{:else if is.tokens}{' '}{w.again(is.tokens)}{/if}</p>{/if}
  {#if is?.mends}<p>{w.mends} <Button quiet {...at(is.mends)}>#{is.mends}</Button></p>{/if}
  {#if is?.price}<p>{w.price(is.price, is.repairs?.length ?? 0)} {#each is.repairs ?? [] as n (n)}<Button quiet {...at(n)}>#{n}</Button>{/each}</p>{/if}
</div>

<style>
  div { margin-top: var(--s3); font-size: var(--small); }
  p { margin: 0; color: var(--soft); }
  b { color: var(--ink); }
</style>
