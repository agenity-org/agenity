<!-- StepSign: how one step of a ticket is, as a sign (docs/adr/0082). `is` is one of the words of lib/backlog.js, standsAt; the name of it stands beside the sign or is its title. -->
<script>
  import Icon from '../Icon.svelte';
  let { is } = $props();
  const SIGN = { passed: 'check', failed: 'close', runs: 'reload', asks: 'question', unseen: 'question' };
</script>

<span class="cell {is || 'none'}">{#if SIGN[is]}<Icon name={SIGN[is]} size={16} />{/if}</span>

<style>
  .cell { display: grid; flex: 0 0 auto; place-items: center; width: 28px; height: 28px; border-radius: var(--round-full); }
  .passed { background: var(--sun); color: var(--on-sun); }
  .now { box-shadow: inset 0 0 0 3px var(--sun); }
  .now::after { content: ''; width: 10px; height: 10px; border-radius: inherit; background: var(--sun); }
  .runs { box-shadow: inset 0 0 0 2px var(--sun); color: var(--sun); }
  .waits { box-shadow: inset 0 0 0 2px var(--sun); }
  .failed { box-shadow: inset 0 0 0 2px var(--warn); color: var(--warn); }
  .asks { background: var(--red); color: var(--ground); }
  .unseen { color: var(--soft); }
  .none::after { content: ''; width: 8px; height: 8px; border-radius: inherit; background: var(--edge); }
  :is(.skipped, .spared)::after { content: ''; width: 12px; height: 2px; background: var(--edge); }
  @media (prefers-reduced-motion: no-preference) { .runs :global(svg) { animation: turns 1.6s linear infinite; } @keyframes turns { to { transform: rotate(360deg); } } }
  @media (forced-colors: active) { .cell { forced-color-adjust: none; } }
</style>
