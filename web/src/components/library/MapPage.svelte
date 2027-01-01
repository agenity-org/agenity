<!--
  MapPage: what the project knows about something, how things belong together, and from where all this comes. The address holds what was asked, the
  middle of the map and the open source.
    part   files, relations or sources
-->
<script>
  import { away, go, here, open, to } from '../../lib/here.svelte.js';
  import Knows from './Library.svelte';
  let { project, part = 'files' } = $props();

  // Each for itself: what reads the question does not hear of it when a source opens.
  const map = $derived(here.under.place === 'map'), question = $derived(map ? here.under.what : ''), center = $derived(map ? here.under.part : ''), opened = $derived(here.place === 'document' ? here.what : '');
  // One tap can change two of them, and that is one step to go back.
  let next = null;
  function put(change) {
    if (!next) { next = { question, center, opened }; queueMicrotask(goes); }
    Object.assign(next, change);
  }
  const at = (q, c) => (q || c ? to('map', q, c) : to('library', part));
  function goes() {
    const want = next, place = at(want.question, want.center), lies = here.place === 'document';
    next = null;
    if (want.opened) open(to('document', want.opened), { replace: lies });
    else if (place !== at(question, center)) go(place, { replace: lies });
    else if (lies) away();
  }
</script>

{#key project}<Knows team={project} {part} bind:question={() => question, (to) => put({ question: to })} bind:center={() => center, (to) => put({ center: to })} bind:opened={() => opened, (to) => put({ opened: to })} />{/key}
