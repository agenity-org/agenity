<!--
  Button: something the person does. One main thing on a screen is `full`, all others are plain. With `sign` and `label`
  and nothing inside it is a sign alone, only for what everybody knows: close, back, send.

    full      filled: the main thing
    sun       with full: it stands on ink or belongs to Agenity itself
    quiet     words alone, underlined: what stands beside the main thing or inside of a sentence
    danger    it takes something away that does not come back
    sign      a name of components/Icon.svelte, before the words or alone
    label     what it does, for who does not see it; needed when the sign is alone
    busy      it is being done: the button keeps the keyboard and does nothing more
    href      then it is a link: it goes somewhere and does nothing
    element   the button itself
  All else goes to the element: onclick, disabled, aria-pressed, data-testid.
-->
<script>
  import Icon from '../components/Icon.svelte';
  let { full = false, sun = false, quiet = false, danger = false, sign = '', label = undefined, busy = false, href = undefined, element = $bindable(), onclick = undefined, children, ...rest } = $props();
  const act = (e) => { if (busy) { e.preventDefault(); return; } onclick?.(e); };
</script>

<svelte:element
  this={href ? 'a' : 'button'} bind:this={element} {href} type={href ? undefined : 'button'} role={href ? undefined : 'button'}
  class="button" class:full class:sun class:quiet class:danger class:alone={!children} aria-label={label} title={children ? undefined : label}
  aria-busy={busy || undefined} aria-disabled={busy || undefined} onclick={act} {...rest}
>
  {#if sign}<Icon name={sign} size={children ? 20 : 24} />{/if}
  {#if children}<span>{@render children()}</span>{/if}
</svelte:element>

<style>
  .button {
    position: relative; display: inline-flex; align-items: center; justify-content: center; gap: var(--s2); max-width: 100%; min-width: var(--size-tap); min-height: var(--size-tap);
    padding: var(--s2) 14px; border: var(--size-stroke) solid currentColor; background: none; color: var(--ink); font-weight: var(--w-strong); line-height: 1.2; text-align: start; text-decoration: none;
    overflow-wrap: anywhere; cursor: pointer; transition: background var(--quick), color var(--quick);
  }
  @media (hover: hover) { .button:hover { background: color-mix(in srgb, var(--ink) 10%, transparent); } }
  .full { background: var(--ink); border-color: var(--ink); color: var(--ground); }
  @media (hover: hover) { .full:hover { background: color-mix(in srgb, var(--ink) 85%, var(--ground)); } }
  .full.sun { background: var(--sun); border-color: var(--sun); color: var(--on-sun); }
  @media (hover: hover) { .full.sun:hover { background: color-mix(in srgb, var(--sun) 88%, var(--on-sun)); } }
  .danger { color: var(--red); }
  .quiet { padding-inline: 0; border-color: transparent; border-inline-width: 0; text-decoration: underline; text-decoration-thickness: 1.5px; text-underline-offset: 3px; }
  @media (hover: hover) { .quiet:hover { background: none; text-decoration-thickness: 3px; } }
  .button.quiet:disabled { border-color: transparent; text-decoration: none; }
  /* In a sentence the line stays as high as the others, and the finger still has its 44 pixels. */
  .button[aria-current='page'] { background: var(--ink); border-color: var(--ink); color: var(--ground); } /* one is there */
  :global(p) > .quiet { margin-block: -12px; }
  .alone { width: var(--size-tap); padding: 0; border-color: transparent; border-radius: 50%; }
  .button[aria-pressed='true']:not(.full) { background: var(--ink); color: var(--ground); border-color: var(--ink); }
  .button:disabled { border-color: var(--line); background: none; color: var(--soft); cursor: not-allowed; }
  .alone:disabled { border-color: transparent; }
  .button[aria-busy] { cursor: progress; }
  .button[aria-busy]::after { content: ''; position: absolute; inset: auto 0 0 0; height: 4px; background: linear-gradient(90deg, transparent, currentColor, transparent) 0 0 / 40% 100% repeat-x; opacity: 0.8; animation: goes 1s linear infinite; }
  @keyframes goes { to { background-position: 166% 0; } }
</style>
