<!--
  Strip: how much waits for this person, at Home, with the first three of it. Which kinds stand here is their own choice (When to tell me), and the daemon
  counts them. In a moment that is over nothing waits: whoever shows one leaves it out.

    project   only of this one, '' for all of them
-->
<script>
  import WaitStrip from '../../parts/WaitStrip.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { listAt, watchInbox } from '../../lib/inbox.svelte.js';
  let { project = '' } = $props();
  let got = $state.raw(null);
  $effect(() => {
    got = null;
    return watchInbox(listAt({ on: 'home', project }), (is) => { if (is) got = is; }).end;
  });
  const items = $derived((got?.items ?? []).map((i) => ({ id: i.id, kind: i.kind, title: i.title, href: to('inbox', 'open', i.id) })));
</script>

{#if got}<WaitStrip n={got.all} {items} href={to('inbox')} />{/if}
