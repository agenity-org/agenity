<!--
  MicLevel: a bar that moves with what the microphone hears. When it hears nothing at the start,
  it says so, because the browser itself never does.

  Props:
    level   how loud it is now, 0 to 1
    name    of the microphone
    rests   nobody listens at the moment; it still knows whether it has heard something
-->
<script>
  import { HEARD } from "../../lib/speech.js";

  let { level = 0, name = "", rests = false } = $props();
  const WAIT = 5000;
  let heard = $state(false), late = $state(false);
  $effect(() => { if (level > HEARD) heard = true; });
  $effect(() => {
    if (rests) return;
    const t = setTimeout(() => { late = true; }, WAIT);
    return () => clearTimeout(t);
  });
  // The ear hears in steps of the same ratio, not of the same size.
  const width = $derived(Math.min(100, Math.round(Math.sqrt(level) * 220)));
</script>

{#if !rests}<span class="level" aria-hidden="true" data-testid="mic-level"><i style:width={`${width}%`}></i></span>{/if}
<span aria-live="polite" data-testid="mic-silent">{#if late && !heard && !rests}Nothing comes from {name ? `“${name}”` : "the microphone"} so far. If you are speaking, choose another microphone in the voice settings, or look whether it is muted.{/if}</span>

<style>
  .level { display: inline-block; width: 6rem; height: 0.6rem; border-radius: 0.3rem; overflow: hidden; background: var(--calm-bg); border: 1px solid var(--calm-border-strong); }
  i { display: block; height: 100%; background: var(--calm-accent); transition: width 100ms linear; }
  @media (prefers-reduced-motion: reduce) { i { transition: none; } }
</style>
