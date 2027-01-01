<!--
  SayBox: the box to write in, and to speak where `voice` brings the buttons for it. It grows with the text. Enter sends,
  also on a phone, Shift and Enter begins a new line. What is there to stop, as a voice that reads, takes the place of
  the button that sends as long as nothing is written.

    value         the text, to bind
    label         to whom or for what, for who does not see it
    placeholder
    onsend        (text): the box is empty again after it
    onstop        there is something to stop
    stopLabel     what, and stopTitle what the mouse reads there
    voice         the buttons to speak with, and what else holds for the words that one says here
    offers        sentences that one would say often: a tap sends one, and what is written in the box stays
    element       the field itself
    onkeydown     hears of a key first, and may take it (preventDefault). What else is given goes to the field
-->
<script>
  import { tick } from 'svelte';
  import Button from './Button.svelte';
  import { w } from '../words/index.js';
  let { value = $bindable(''), label, placeholder = '', onsend = () => {}, onstop = undefined, stopLabel = w.parts.stop, stopTitle = stopLabel, voice, offers = [], element = $bindable(), testid = 'say', onkeydown: hears = undefined, ...rest } = $props();

  const stops = $derived(!!onstop && !value.trim());
  function send() { const text = value; if (!text.trim()) return; onsend(text); value = ''; element?.focus(); }
  function onkeydown(e) {
    hears?.(e);
    if (e.defaultPrevented) return;
    if (e.key !== 'Enter' || e.shiftKey || e.isComposing || e.altKey || e.ctrlKey || e.metaKey) return;
    e.preventDefault();
    send();
  }
  // Empty it has one line: measured while the page is still being laid out, its placeholder would stand in many short ones.
  // With more than one line the text has the whole width, and the buttons stand below it. So it stays until the box is empty: it may fit into one line then.
  const ONE = 60;
  let tall = $state(false);
  $effect(() => {
    if (!element) return;
    element.style.height = 'auto';
    if (!value) { tall = false; return; }
    const height = element.scrollHeight;
    if (height > ONE) tall = true;
    element.style.height = `${height}px`;
    if (tall) tick().then(() => { if (!element) return; element.style.height = 'auto'; if (value) element.style.height = `${element.scrollHeight}px`; });
  });
</script>

{#if offers.length}
  <div class="offers" role="group" aria-label={w.parts.offers} data-testid="{testid}-offers">
    {#each offers as o (o)}<button type="button" onclick={(e) => { onsend(o); if (e.detail === 0) element?.focus(); }}>{o}</button>{/each}
  </div>
{/if}
<div class="box" class:tall>
  <textarea bind:this={element} bind:value {onkeydown} rows="1" aria-label={label} {placeholder} data-testid="{testid}-box" {...rest}></textarea>
  <div class="send"><Button sign={stops ? 'halt' : 'send'} label={stops ? stopLabel : w.parts.send} title={stops ? stopTitle : w.parts.send} disabled={!stops && !value.trim()} onclick={() => (stops ? onstop() : send())} data-testid="{testid}-send" /></div>
  {@render voice?.()}
</div>

<style>
  .box { display: flex; align-items: flex-end; gap: 2px; padding: 3px; padding-inline-start: var(--s4); border: var(--size-stroke) solid var(--ink); border-radius: 27px; background: var(--ground); }
  .box:has(textarea:focus-visible) { box-shadow: 0 0 0 1.5px var(--ink); }
  textarea { flex: 1; min-width: 0; max-height: 38vh; padding: 11px 0; border: 0; outline: 0; resize: none; background: none; line-height: 1.45; }
  textarea::placeholder { color: var(--soft); opacity: 1; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .send { flex: 0 0 auto; }
  /* One line, however many there are: a finger moves it, and the keyboard brings each into sight. */
  .offers { display: flex; gap: var(--s2); margin-bottom: var(--s2); padding: 2px; overflow-x: auto; overscroll-behavior-x: contain; scrollbar-width: none; }
  .offers button { flex: none; max-width: 100%; min-height: var(--size-tap); padding: 0 14px; border: 1px solid var(--edge); border-radius: 22px; background: none; color: var(--ink); font-size: var(--small); cursor: pointer; }
  @media (hover: hover) { .offers button:hover { background: var(--tint); } }
  .tall { flex-wrap: wrap; justify-content: flex-end; }
  .tall textarea { flex-basis: 100%; padding-bottom: 4px; padding-inline-end: var(--s3); }
</style>
