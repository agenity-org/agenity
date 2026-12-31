<!--
  Wave: the voice of the live conversation, to be seen. It moves with the voice of the person, by itself while somebody answers,
  and lies flat while nobody listens. Who wants less motion sees it still: the box below says in words what goes on.

    does    listens, thinks, speaks or rests
    level   how loud it is at the microphone, 0 to 1
-->
<script module>
  const BARS = Array.from({ length: 15 }, (_, i) => (0.35 + 0.65 * Math.abs(Math.sin(i * 2.3 + 0.6))).toFixed(2)); // no two neighbours alike, as in the phone app
</script>

<script>
  let { does = 'rests', level = 0 } = $props();
  const loud = $derived(does === 'listens' ? Math.min(1, Math.sqrt(level) * 2.2).toFixed(2) : 0); // the ear hears in steps of the same ratio
</script>

<div class="wave {does}" style:--loud={loud} aria-hidden="true" data-testid="wave" data-does={does}>
  {#each BARS as high, i (i)}<i style:--high={high} style:animation-duration="{600 + (i % 4) * 170}ms"></i>{/each}
</div>

<style>
  .wave { --low: 14px; --rise: 58px; display: flex; align-items: center; justify-content: center; gap: 6px; height: 88px; contain: strict; }
  i { width: 8px; height: calc(var(--low) + var(--rise) * var(--high) * var(--loud)); border-radius: 4px; background: var(--sun); transition: height 110ms linear; }
  .rests i { background: var(--edge); }
  .speaks i { animation: swings 600ms ease-in-out infinite alternate; }
  .thinks i { --rise: 18px; animation: swings 600ms ease-in-out infinite alternate; }
  @keyframes swings { to { height: calc(var(--low) + var(--rise) * var(--high)); } }
  @media (prefers-reduced-motion: reduce) {
    .wave i { animation: none; transition: none; }
    .speaks i { height: calc(var(--low) + var(--rise) * var(--high)); }
  }
</style>
