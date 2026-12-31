<!--
  Sheet: what lies over the page until the person closes it: a ticket, a choice, a question. On a phone it comes from below,
  on a wider page it stands in the middle. Escape, the cross and a tap beside it close it, and the keyboard goes back to
  where it was. While it is there nothing behind it can be reached. Whoever shows it takes it away in `onclose`.

    title     its name; the reader of the screen begins with it
    kicker    a few words above the name: "Ticket 3, Story"
    small     only as wide as a question
    fixed     a tap beside it does not close it: something is written in it
    label     its name where `title` does not say enough
    actions   the buttons at its foot, always in sight
    onclose
-->
<script>
  import { onMount, tick } from 'svelte';
  import Button from './Button.svelte';
  import { over, overThePage } from './over.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { w } from '../words/index.js';

  let { title, kicker = '', small = false, fixed = false, label = undefined, onclose = () => {}, children, actions, ...rest } = $props();
  const id = $props.id();
  let dialog = $state(), heading = $state();
  let gone = false; // it closes because whoever showed it takes it away
  let beside = false; // the press began beside it: a drag that only ends there closes nothing

  // The keyboard of a phone comes: what one writes in stays in sight.
  $effect(() => { if (size.fit || size.keyboard) tick().then(() => { const at = document.activeElement; if (dialog?.contains(at) && at.matches('input, textarea')) at.scrollIntoView({ block: 'center' }); }); });
  // It shows another step, and what was pressed is gone: whoever listens hears where they are now.
  $effect(() => { if (title) tick().then(() => { if (overThePage.isTop(dialog) && !dialog.contains(document.activeElement)) heading.focus(); }); });
  onMount(() => { const away = over(dialog); return () => { gone = true; away(); }; });
</script>

<dialog
  bind:this={dialog} class:small aria-labelledby={label ? undefined : `${id}-title`} aria-label={label}
  oncancel={(e) => { if (e.target !== dialog) return; e.preventDefault(); onclose(); }}
  onclose={() => { if (!gone) onclose(); }}
  onkeydown={(e) => { if (e.key === 'Escape') e.stopPropagation(); }}
  onpointerdown={(e) => (beside = e.target === dialog)}
  onclick={(e) => { e.stopPropagation(); if (beside && !fixed && e.target === dialog) onclose(); }}
  {...rest}
>
  <div class="sheet">
    <header>
      <div>
        {#if kicker}<p class="kicker">{kicker}</p>{/if}
        <!-- svelte-ignore a11y_autofocus -->
        <h2 bind:this={heading} id="{id}-title" tabindex="-1" autofocus>{title}</h2>
      </div>
      <Button sign="close" label={w.parts.close} onclick={onclose} data-leads />
    </header>
    <div class="in">{@render children?.()}</div>
    {#if actions}<footer>{@render actions()}</footer>{/if}
  </div>
  {#if overThePage.isTop(dialog)}{@render overThePage.words?.()}{/if}
</dialog>

<style>
  /* --keyboard: how much of the page the keyboard of a phone covers (lib/size.svelte.js). */
  dialog { width: min(var(--size-sheet), 100%); max-width: 100%; max-height: min(calc(90dvh - var(--keyboard, 0px)), 820px); margin: auto auto var(--keyboard, 0px); padding: 0; border: 0; border-start-start-radius: var(--round); border-start-end-radius: var(--round); background: var(--ground); color: var(--ink); overflow: hidden; }
  dialog[open] { display: flex; animation: up var(--slow) var(--ease); }
  dialog::backdrop { background: rgb(0 0 0 / 0.55); animation: come var(--slow); }
  .sheet { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  header { flex: 0 0 auto; display: flex; align-items: flex-start; justify-content: space-between; gap: var(--s3); padding: var(--s4) var(--size-side) var(--s2); }
  header > div { min-width: 0; padding-top: 6px; }
  header > :global(.button) { flex: 0 0 auto; margin-inline-end: -10px; }
  h2 { font-size: 1.5625rem; outline: 0; overflow-wrap: anywhere; }
  .kicker { font-size: var(--small); color: var(--soft); margin-bottom: 2px; }
  .in { flex: 1; min-height: 0; overflow-y: auto; overscroll-behavior: contain; padding: 0 var(--size-side) max(var(--s5), var(--in-bottom)); overflow-wrap: anywhere; }
  footer { flex: 0 0 auto; display: flex; flex-wrap: wrap; gap: var(--s2); padding: var(--s3) var(--size-side) max(var(--s4), var(--in-bottom)); border-top: 1px solid var(--line); }
  .small { width: min(28rem, 100%); }
  @media (min-width: 760px) { dialog { margin: auto; border-radius: var(--round); max-height: min(calc(90dvh - var(--keyboard, 0px)), calc(100dvh - 2 * max(var(--in-top), var(--in-bottom))), 820px); } dialog[open] { animation-name: come; } header, .in, footer { padding-inline: var(--s5); } }
  @keyframes up { from { transform: translateY(40px); opacity: 0; } }
  @keyframes come { from { opacity: 0; } }
</style>
