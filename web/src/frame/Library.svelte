<!--
  Library: what a project knows, or what Agenity knows about the person who looks (components/library). What was asked, what stands in the middle of the map and which source lies open are in the
  address, so an answer can be sent and gone back to.
-->
<script>
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import Knows from '../components/library/Library.svelte';
  import Mine from '../components/library/Mine.svelte';
  import Switch from '../parts/Switch.svelte';
  import { away, go, here, open, stays, to } from '../lib/here.svelte.js';
  import { live } from '../lib/live.svelte.js';
  import { project } from '../lib/project.svelte.js';
  import { w } from '../words/index.js';
  import { newWork } from './does.svelte.js';
  import Head from './Head.svelte';
  const f = w.frame;
  const mine = $derived(here.under.place === 'mine'), own = $derived(here.place === 'own' ? here.what : '');

  // Each for itself: what reads the question does not hear of it when a source opens.
  const question = $derived(here.under.what), center = $derived(here.under.part), opened = $derived(here.place === 'document' ? here.what : '');
  // One tap can change two of them, and that is one step to go back.
  let next = null;
  function put(change) {
    if (!next) { next = { question, center, opened }; queueMicrotask(goes); }
    Object.assign(next, change);
  }
  function goes() {
    const want = next, library = to('library', want.question, want.center), lies = here.place === 'document';
    next = null;
    if (want.opened) open(to('document', want.opened), { replace: lies });
    else if (library !== to('library', question, center)) go(library, { replace: lies });
    else if (lies) away();
  }
</script>

<div class="library" {@attach stays('library')}>
  <Head title={f.library} about={!mine} />
  <div class="whose"><Switch label={w.mine.whose} value={mine ? 'mine' : 'project'} options={[{ id: 'project', label: w.mine.ofProject }, { id: 'mine', label: w.mine.mine }]} onchange={(id) => go(to(id === 'mine' ? 'mine' : 'library'))} /></div>
  {#if mine}
    <Mine bind:question={() => here.under.what, (q) => go(to('mine', q))} bind:opened={() => own, (id) => { if (id) open(to('own', id), { replace: !!own }); else if (own) away(); }} />
  {:else if project.now}
    {#key project.now}<Knows team={project.now} bind:question={() => question, (to) => put({ question: to })} bind:center={() => center, (to) => put({ center: to })} bind:opened={() => opened, (to) => put({ opened: to })} />{/key}
  {:else if live.known}
    <div class="none"><Empty title={f.noWork}>{f.noWorkWhy}{#snippet action()}<Button full onclick={newWork}>{f.newWork}</Button>{/snippet}</Empty></div>
  {/if}
</div>

<style>
  .library { flex: 1; min-height: 0; overflow-y: auto; }
  .whose { max-width: 45rem; box-sizing: border-box; padding: var(--s2) var(--side) 0; }
  .whose > :global(*) { max-width: 22rem; }
  .none { padding: var(--s5) var(--side); }
</style>
