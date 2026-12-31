<!-- ProjectMark: the small coloured square of a project, the same colour everywhere. Its name stands beside it: the colour alone says nothing. -->
<script>
  import { colourOf } from '../lib/project.svelte.js';
  let { name = '' } = $props();
</script>

<i class="mark" style:background={colourOf(name) || 'var(--edge)'} aria-hidden="true"></i>

<style>
  .mark { flex: 0 0 auto; display: inline-block; width: 12px; height: 12px; border-radius: 4px; }
</style>
