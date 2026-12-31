<!--
  Notice: one line above the page, for what holds wherever one is: something waits for this person, or something stops all agents.
  It is there as long as that is so, and nobody can press it away. What only makes something better waits until none of these stands there (`standing`).

    line      it says little and takes one line, on a phone too: what is too long is cut, and all of it stands behind its action
    needs     this person has to do something: red at its side
    trouble   why what one pressed was not done
    actions   what one can do at once
-->
<script module>
  let needed = $state(0);
  /** How many lines are there now for which this person has to do something. */
  export const standing = () => needed;
</script>
<script>
  import { untrack } from 'svelte';
  let { line = false, needs = false, trouble = '', children, actions, ...rest } = $props();
  $effect(() => { if (!needs) return; untrack(() => needed++); return () => { needed--; }; });
</script>

<div class="notice" class:line class:needs role="status" {...rest}>
  <p>{@render children()}</p>
  {#if actions}<div class="acts">{@render actions()}</div>{/if}
  {#if trouble}<p class="trouble" role="alert">{trouble}</p>{/if}
</div>

<style>
  .notice { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); min-height: 52px; padding: var(--s2) var(--side, var(--size-side)); border-bottom: 1px solid var(--line); background: var(--tint); overflow-wrap: anywhere; }
  .needs { box-shadow: inset 6px 0 0 var(--red); }
  :global([dir='rtl']) .needs { box-shadow: inset -6px 0 0 var(--red); }
  p { flex: 1 1 16rem; min-width: 0; }
  .line { flex-wrap: nowrap; min-height: 0; padding-block: 0; font-size: var(--small); }
  .line p { display: flex; flex: 0 1 auto; white-space: pre; }
  .line p :global(b) { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  .line .acts { flex: none; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .trouble { flex-basis: 100%; color: var(--red); font-weight: var(--w-strong); }
</style>
