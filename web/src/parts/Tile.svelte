<!--
  Tile: one of several things that look alike and stand beside each other in `Tiles`. With `href` or `onclick` the whole tile opens it, and then it
  holds no buttons.

    title     its name
    more      what one reads second
    mark      a snippet at the left: a sign, a face
    act       a snippet at the right end of its name: the one button about it
    state     one or two words: "Connected"
    tone      good, warn or bad: how that is
    children  what stands under it
-->
<script>
  import Icon from '../components/Icon.svelte';
  let { title, more = '', href = undefined, onclick = undefined, mark, act, state = '', tone = '', children, ...rest } = $props();
  const opens = $derived(!!(href || onclick)), SIGN = { good: 'check', warn: 'info', bad: 'info' };
</script>

<svelte:element this={href ? 'a' : onclick ? 'button' : 'article'} role={onclick && !href ? 'button' : undefined} type={onclick && !href ? 'button' : undefined} class="tile" class:opens {href} {onclick} {...rest}>
  <span class="top">
    {#if mark}<span class="mark">{@render mark()}</span>{/if}
    <span class="words"><b>{title}</b>{#if more}<span class="more">{more}</span>{/if}</span>
    {#if act}<span class="act">{@render act()}</span>{/if}
  </span>
  {#if state}<span class="state {tone}">{#if SIGN[tone]}<Icon name={SIGN[tone]} size={16} />{/if}{state}</span>{/if}
  {#if children}<span class="in">{@render children()}</span>{/if}
</svelte:element>

<style>
  .tile { box-sizing: border-box; display: flex; flex-direction: column; gap: var(--s3); width: 100%; min-width: 0; padding: var(--s4); border: 1px solid var(--line); border-radius: var(--round); background: var(--ground); color: var(--ink); font: inherit; text-align: start; text-decoration: none; overflow-wrap: anywhere; }
  .opens { cursor: pointer; }
  @media (hover: hover) { .opens:hover { border-color: var(--edge); background: var(--tint); } }
  .top { display: flex; align-items: flex-start; gap: var(--s3); }
  .mark { flex: 0 0 auto; display: grid; place-items: center; width: 36px; height: 36px; border-radius: var(--round-s); background: var(--tint); }
  .words { min-width: 0; display: grid; gap: 2px; }
  .top:has(> .act) { align-items: center; }
  .act { --size-tap: var(--size-hand); flex: none; margin-block: calc((24px - var(--size-hand)) / 2); margin-inline-start: auto; } /* the title keeps its height */
  .more { color: var(--soft); font-size: var(--small); }
  .state { display: inline-flex; align-items: center; gap: var(--s1); color: var(--soft); font-size: var(--small); font-weight: var(--w-strong); }
  .good { color: var(--good); }
  .warn { color: var(--warn); }
  .bad { color: var(--red); }
  .in { display: block; }
</style>
