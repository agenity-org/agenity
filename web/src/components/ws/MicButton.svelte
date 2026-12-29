<!--
  MicButton: the microphone of a message box, or its sound wave: the first speaks with one agent,
  the second is the live conversation. It is pressed while somebody listens.

  Props:
    wave       it is the sound wave
    label      what it does, for a screen reader and as the hint of the mouse
    pressed    it listens
    disabled
    onclick
-->
<script>
  let { label, wave = false, pressed = false, disabled = false, onclick = () => {}, ...more } = $props();
</script>

<button type="button" class="mic" aria-label={label} title={label} aria-pressed={pressed} {disabled} {onclick} {...more}>
  <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    {#if wave}<path d="M4 10.5v3M8 7.5v9M12 4.5v15M16 7.5v9M20 10.5v3" />
    {:else}<rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5.5 11.5a6.5 6.5 0 0 0 13 0M12 18v3" />{/if}
  </svg>
</button>

<style>
  .mic { flex: 0 0 auto; display: inline-grid; place-items: center; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 50%; color: var(--calm-fg); background: transparent; cursor: pointer; }
  .mic:hover { background: color-mix(in srgb, var(--calm-fg) 10%, transparent); }
  .mic[aria-pressed="true"] { color: var(--calm-on-primary); background: var(--calm-primary); }
  .mic:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  .mic:disabled { opacity: 0.5; cursor: not-allowed; }
  @media (max-width: 700px) { .mic { width: 44px; height: 44px; } }
</style>
