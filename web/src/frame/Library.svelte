<!-- Library: its place, until what a team writes down comes here. -->
<script>
  import Button from '../parts/Button.svelte';
  import Empty from '../parts/Empty.svelte';
  import { stays, to } from '../lib/here.svelte.js';
  import { w } from '../words/index.js';
  import Head from './Head.svelte';
</script>

<div class="library" {@attach stays('library')}>
  <Head title={w.frame.library} about />
  <div class="none"><Empty title={w.frame.libraryNone}>{w.frame.libraryWhy}{#snippet action()}<Button href={to('team')}>{w.frame.toTeam}</Button>{/snippet}</Empty></div>
</div>

<style>
  .library { flex: 1; min-height: 0; overflow-y: auto; }
  .none { padding: var(--s5) var(--side); }
</style>
