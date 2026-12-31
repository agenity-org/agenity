<!-- More: the sign in the corner of a place that leads to all that has no name in the bar. Only a page without the list of names at the left has it. -->
<script>
  import Icon from '../components/Icon.svelte';
  import { to } from '../lib/here.svelte.js';
  import { w } from '../words/index.js';
</script>

<a class="more" href={to('more')} aria-label={w.frame.more} title={w.frame.more}><Icon name="menu" size={24} /></a>

<style>
  .more { position: absolute; inset-block-start: var(--s2); inset-inline-end: calc(var(--side) - 10px); display: grid; place-items: center; width: var(--size-tap); height: var(--size-tap); color: var(--ink); }
</style>
