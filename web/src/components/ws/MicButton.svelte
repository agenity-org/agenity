<!--
  MicButton: the microphone of a message box, or its sound wave: the first speaks with one agent,
  the second is the live conversation. It is pressed while somebody listens.

  Props:
    wave       it is the sound wave
    label      what it does, for a screen reader and as the hint of the mouse
    pressed    it listens
    off        the microphone is off although a conversation goes on: it is crossed out
    level      how loud it is at the microphone, 0 to 1: a ring around it moves with that
    button     the element
    disabled
    onclick
-->
<script>
  import Icon from "../Icon.svelte";

  let { label, wave = false, pressed = false, off = false, level = 0, button = $bindable(), disabled = false, onclick = () => {}, ...more } = $props();
  // The ear hears in steps of the same ratio, not of the same size.
  const ring = $derived(Math.min(1, Math.sqrt(level) * 2.2).toFixed(2));
</script>

<button bind:this={button} type="button" class="mic" class:off style:--level={ring} aria-label={label} title={label} aria-pressed={pressed} {disabled} {onclick} {...more}>
  {#if wave}<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3" /></svg>
  {:else}<Icon name={off ? "muted" : "mic"} size={22} />{/if}
</button>

<style>
  .mic { flex: 0 0 auto; display: inline-grid; place-items: center; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 50%; color: var(--calm-fg); background: transparent; cursor: pointer; box-shadow: 0 0 0 calc(var(--level) * 5px) color-mix(in srgb, var(--calm-accent) 45%, transparent); }
  .mic:hover { background: color-mix(in srgb, var(--calm-fg) 10%, transparent); }
  .mic[aria-pressed="true"] { color: var(--calm-on-primary); background: var(--calm-primary); }
  .mic.off { color: var(--calm-danger-text); background: color-mix(in srgb, var(--calm-danger-text) 14%, transparent); }
  .mic[data-hold] { touch-action: none; user-select: none; -webkit-user-select: none; -webkit-touch-callout: none; border: 2px solid var(--calm-accent); }
  .mic:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .mic:disabled { opacity: 0.5; cursor: not-allowed; }
  @media (max-width: 719px) { .mic { width: 44px; height: 44px; } }
</style>
