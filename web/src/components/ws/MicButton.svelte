<!--
  MicButton: the microphone of a message box, or its sound wave: the first speaks with one agent,
  the second is the live conversation. It is pressed while somebody listens.

  Props:
    wave       it is the sound wave
    label      what it does, for a screen reader and as the hint of the mouse
    pressed    it listens
    off        the microphone is off although a conversation goes on: it is crossed out
    word       in place of the sign: what a press does, in a word that begins or stands in `label`
    level      how loud it is at the microphone, 0 to 1: a ring around it moves with that
    button     the element
    disabled
    onclick
-->
<script>
  import Icon from "../Icon.svelte";

  let { label, word = '', wave = false, pressed = false, off = false, level = 0, button = $bindable(), disabled = false, onclick = () => {}, ...more } = $props();
  // The ear hears in steps of the same ratio, not of the same size.
  const ring = $derived(Math.min(1, Math.sqrt(level) * 2.2).toFixed(2));
</script>

<button bind:this={button} type="button" class="mic" class:wave class:off class:word={!!word} style:--level={ring} aria-label={label} title={label} aria-pressed={pressed} {disabled} {onclick} {...more}>
  {#if word}{word}{:else}<Icon name={wave ? "wave" : off ? "muted" : "mic"} size={24} />{/if}
</button>

<style>
  .mic { flex: 0 0 auto; display: inline-grid; place-items: center; width: var(--size-tap); height: var(--size-tap); padding: 0; border: 0; border-radius: 50%; background: none; color: var(--ink); cursor: pointer; box-shadow: 0 0 0 calc(var(--level) * 5px) color-mix(in srgb, var(--ink) 35%, transparent); }
  @media (hover: hover) { .mic:hover { background: color-mix(in srgb, var(--ink) 10%, transparent); } }
  /* The wave is Agenity itself. */
  .wave { background: var(--sun); color: var(--on-sun); }
  @media (hover: hover) { .wave:hover { background: color-mix(in srgb, var(--sun) 88%, var(--on-sun)); } }
  .mic[aria-pressed="true"] { background: var(--ink); color: var(--ground); }
  .mic.off { background: var(--tint); color: var(--ink); box-shadow: inset 0 0 0 2px var(--ink); }
  .mic[data-hold] { touch-action: none; user-select: none; -webkit-user-select: none; -webkit-touch-callout: none; border: 2px solid var(--ink); }
  .word { width: auto; padding: 0 var(--s4); border-radius: 22px; font-weight: var(--w-strong); }
  .mic:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
