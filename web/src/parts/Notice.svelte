<!--
  Notice: one line above the page, for what holds wherever one is: something waits for this person, or something stops all agents.
  It is there as long as that is so, and nobody can press it away.

    needs     this person has to do something: red at its side
    trouble   why what one pressed was not done
    actions   what one can do at once
-->
<script>
  let { needs = false, trouble = '', children, actions, ...rest } = $props();
</script>

<div class="notice" class:needs role="status" {...rest}>
  <p>{@render children()}</p>
  {#if actions}<div class="acts">{@render actions()}</div>{/if}
  {#if trouble}<p class="trouble" role="alert">{trouble}</p>{/if}
</div>

<style>
  .notice { flex: 0 0 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); min-height: 52px; padding: var(--s2) var(--size-side); border-bottom: 1px solid var(--line); background: var(--tint); overflow-wrap: anywhere; }
  .needs { box-shadow: inset 6px 0 0 var(--red); }
  :global([dir='rtl']) .needs { box-shadow: inset -6px 0 0 var(--red); }
  p { flex: 1 1 16rem; min-width: 0; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  .trouble { flex-basis: 100%; color: var(--red); font-weight: var(--w-strong); }
</style>
