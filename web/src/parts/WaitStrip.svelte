<!--
  WaitStrip: how much waits for this person, the first three of it, and the way to all. Nothing waits: there is no strip.

    n       how many, as the server says it
    items   [{ id, kind, title, href }], the most pressing first; three are shown
    href    to all of them
-->
<script>
  import Button from './Button.svelte';
  import MessageSign from './MessageSign.svelte';
  import { w } from '../words/index.js';
  let { n = 0, items = [], href = '' } = $props();
  const id = $props.id();
</script>

{#if n > 0}
  <section class="strip" aria-labelledby={id} data-testid="waits-for-you">
    <h2 {id}>{w.parts.waitForYou(n)}</h2>
    <ul role="list">
      {#each items.slice(0, 3) as i (i.id)}<li><a href={i.href}><MessageSign kind={i.kind} /><span>{i.title}</span></a></li>{/each}
    </ul>
    {#if href}<Button {href}>{w.parts.allInInbox}</Button>{/if}
  </section>
{/if}

<style>
  .strip { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2) var(--s4); padding: var(--s3) var(--s4); border: 1px solid color-mix(in srgb, var(--warn) 34%, var(--ground)); border-radius: var(--round); background: var(--warn-wash); }
  h2 { flex: 0 0 auto; font-size: var(--text); }
  ul { flex: 1 1 20rem; min-width: 0; display: flex; flex-wrap: wrap; gap: var(--s1) var(--s4); margin: 0; padding: 0; list-style: none; }
  li { min-width: 0; max-width: 20rem; }
  li:only-child { max-width: none; }
  a { display: flex; align-items: center; gap: var(--s2); min-height: var(--size-tap); color: var(--ink); text-decoration: none; }
  a span:last-child { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (hover: hover) { a:hover span:last-child { text-decoration: underline; text-underline-offset: 3px; } }
  @media (max-width: 719px) { ul { flex-basis: 100%; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0; } li { max-width: none; } }
  /* On a low screen one line says it, and what comes after it is in sight as well. */
  @media (max-width: 719px) and (max-height: 700px) { .strip { flex-wrap: nowrap; justify-content: space-between; padding-block: var(--s1); } ul { display: none; } h2 { flex: 0 1 auto; } }
</style>
