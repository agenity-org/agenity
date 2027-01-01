<!--
  Popover: a small page of its own that hangs below the button that opened it: the projects, the bell, the person's own things. On a phone it comes
  from below. Escape and a tap beside it close it, and the keyboard goes back to that button. For a list of things to do with one thing there is Menu.

    label     its name
    at        { x, y } below what it hangs; end: x is where it ends
    onclose
-->
<script>
  import { onMount } from 'svelte';
  import { over, overThePage } from './over.svelte.js';
  let { label, at = null, end = false, onclose = () => {}, children, ...rest } = $props();
  let dialog = $state(), wide = $state(0), gone = false;
  onMount(() => { const away = over(dialog); wide = dialog.offsetWidth; return () => { gone = true; away(); }; });
  // A link in it goes somewhere: then it has done its work. Buttons say it themselves.
  function onclick(e) { e.stopPropagation(); if (e.target === dialog || e.target.closest('a')) onclose(); }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} aria-label={label} style:--x="{(at?.x ?? 0) - (end ? wide : 0)}px" style:--y="{at?.y ?? 0}px" style:--w="{wide}px"
  oncancel={(e) => { e.preventDefault(); onclose(); }} onclose={() => { if (!gone) onclose(); }} onkeydown={(e) => { if (e.key === 'Escape') e.stopPropagation(); }} {onclick} {...rest}>
  {@render children()}
  {#if overThePage.isTop(dialog)}{@render overThePage.words?.()}{/if}
</dialog>

<style>
  dialog { box-sizing: border-box; width: min(22rem, calc(100vw - 16px)); max-height: min(calc(100dvh - var(--y) - 16px), 44rem); padding: var(--s2); border: 1px solid var(--line); border-radius: var(--round); box-shadow: 0 10px 34px rgb(0 0 0 / 0.18); background: var(--ground); color: var(--ink); overflow-y: auto; overscroll-behavior: contain; margin: 0; inset: var(--y) auto auto clamp(8px, var(--x), max(8px, 100vw - var(--w) - max(8px, var(--in-right)))); }
  dialog::backdrop { background: transparent; }
  @media (max-width: 719px) {
    dialog { inset: auto 0 0; width: 100%; max-width: 100%; max-height: 85dvh; padding-block-end: max(var(--s3), var(--in-bottom)); border-width: 1px 0 0; border-end-start-radius: 0; border-end-end-radius: 0; }
    dialog::backdrop { background: rgb(0 0 0 / 0.55); }
  }
</style>
