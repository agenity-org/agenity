<!-- Badge: how many things wait for this person, and nothing else: no news, no progress. None: no badge. -->
<script>
  import { w } from '../words/index.js';
  let { count = 0 } = $props();
</script>

{#if count > 0}<span class="badge" role="img" aria-label={w.parts.forYou(count)}>{count > 99 ? '99+' : count}</span>{/if}

<style>
  .badge { flex: 0 0 auto; display: inline-block; min-width: 21px; padding: 0 5px; border-radius: 11px; background: var(--badge); color: var(--on-badge); font-size: var(--tiny); font-weight: var(--w-strong); line-height: 21px; text-align: center; }
</style>
