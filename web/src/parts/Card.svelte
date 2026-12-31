<!--
  Card: one thing by itself. With `onclick` or `href` the whole card opens it, and then it holds no buttons.

    title     its name
    ask       a question to this person: it stands on ink, so that nothing on the page is louder
    needs     it stands still until this person does something: a red border
    onclick, href   opens it
    actions   the buttons under it
-->
<script>
  let { title = '', ask = false, needs = false, onclick = undefined, href = undefined, children, actions, ...rest } = $props();
  const opens = $derived(!!(href || onclick));
</script>

<svelte:element
  this={href ? 'a' : onclick ? 'button' : 'article'} role={onclick && !href ? 'button' : undefined} type={onclick && !href ? 'button' : undefined} {href} {onclick}
  class="card" class:needs class:opens class:ask data-on={ask ? 'ink' : undefined} {...rest}
>
  {#if title && opens}<b class="title">{title}</b>{:else if title}<h3 class="title">{title}</h3>{/if}
  {#if children}<div class="in">{@render children()}</div>{/if}
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</svelte:element>

<style>
  .card { display: block; width: 100%; padding: var(--s4); border: 0; border-radius: var(--round); background: var(--ground); color: var(--ink); box-shadow: 0 0 0 1px var(--line); text-align: start; text-decoration: none; overflow-wrap: anywhere; }
  .card[tabindex='-1']:focus { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; } /* something led here */
  .opens { cursor: pointer; }
  @media (hover: hover) { .opens:hover { box-shadow: 0 0 0 2px var(--ink); } }
  .needs, .needs:hover { box-shadow: 0 0 0 2px var(--red); }
  .title { display: block; font-size: var(--text); font-weight: var(--w-strong); line-height: 1.25; }
  .in { color: var(--soft); font-size: var(--small); }
  .title + .in { margin-top: var(--s1); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s3); }
  .ask { padding: var(--s4); box-shadow: none; }
  .ask .title { font-size: 1.1875rem; font-weight: var(--w-head); }
  .ask .in { font-size: var(--text); }
</style>
