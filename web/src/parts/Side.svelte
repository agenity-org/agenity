<!--
  Side: one thing of a list, beside it where there is room, and over the page on a phone. It is the last child of `Page`. Escape and the cross close
  it, and the keyboard goes back to where it was.

    open      it is there
    title     its name
    kicker    a few words above it
    onclose
-->
<script>
  import { tick } from 'svelte';
  import Button from './Button.svelte';
  import Sheet from './Sheet.svelte';
  import { overThePage } from './over.svelte.js';
  import { size } from '../lib/size.svelte.js';
  import { w } from '../words/index.js';
  let { open = false, title = '', kicker = '', onclose = () => {}, children } = $props();
  const id = $props.id();
  let heading = $state();

  /** Who opened it hears its name, and is back there when it goes. */
  function takes(node) {
    const from = document.activeElement;
    node.focus({ preventScroll: true });
    return () => { if (!document.activeElement || document.activeElement === document.body) from?.focus?.({ preventScroll: true }); };
  }
  // It shows another thing, and what was pressed is gone with the one before: whoever listens hears where they are now. The page itself may have caught the keyboard.
  const lost = (at) => !at || at === document.body || at.id === 'content';
  $effect(() => { if (open && title) tick().then(() => { if (heading && lost(document.activeElement) && overThePage.nothing) heading.focus({ preventScroll: true }); }); });
  function onkeydown(e) {
    if (e.key !== 'Escape' || e.defaultPrevented || !open || !size.beside || !overThePage.nothing) return;
    e.preventDefault();
    onclose();
  }
</script>

<svelte:window {onkeydown} />

{#if open && size.beside}
  <aside class="side" aria-labelledby={id}>
    <header>
      <div>{#if kicker}<p>{kicker}</p>{/if}<h2 {id} bind:this={heading} tabindex="-1" {@attach takes}>{title}</h2></div>
      <Button sign="close" label={w.parts.close} onclick={onclose} />
    </header>
    {@render children?.()}
  </aside>
{:else if open}<Sheet {title} {kicker} {onclose}>{@render children?.()}</Sheet>{/if}

<style>
  .side { grid-column: 2; grid-row: 1 / span 40; position: sticky; inset-block-start: 0; box-sizing: border-box; max-height: calc(100dvh - 180px); padding: var(--s4); border: 1px solid var(--line); border-radius: var(--round); background: var(--ground); overflow-y: auto; overflow-wrap: anywhere; }
  header { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--s3); margin-block-end: var(--s3); }
  header > div { min-width: 0; }
  h2 { font-size: 1.25rem; outline: 0; }
  p { color: var(--soft); font-size: var(--small); }
</style>
