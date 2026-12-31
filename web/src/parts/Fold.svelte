<!--
  Fold: one thing of several that stand under each other, closed until the person opens it. Its row says how it is now, so one sees that
  without opening it. What is in it is made when it is opened first, and keeps what was written in it when it is closed.

    title     its name
    says      how it is now
    mark      a letter or a number before it
    open      whether it is open; the page decides that in `onopen`, and so only one of several can be
    onopen    (open) it was pressed
    step      it is one step of several: the reader of the screen hears which one is open
    level     of its heading
  focus()     the keyboard goes to its row
-->
<script>
  import Icon from '../components/Icon.svelte';
  let { title, says = '', mark = '', open = false, onopen = () => {}, step = false, level = 3, children, ...rest } = $props();
  const id = $props.id();
  let was = $state(false), head = $state();
  $effect.pre(() => { if (open) was = true; });
  export function focus() { head?.focus({ preventScroll: true }); head?.scrollIntoView({ block: 'nearest' }); }
</script>

<section class="fold" {...rest}>
  <svelte:element this={`h${level}`} class="head">
    <button bind:this={head} type="button" data-leads id="{id}-head" aria-expanded={open} aria-current={step && open ? 'step' : undefined} aria-controls="{id}-in" onclick={() => onopen(!open)}>
      {#if mark}<span class="mark" aria-hidden="true">{mark}</span>{/if}
      <span class="words"><b id="{id}-title">{title}</b> {#if says}<span class="says" class:one={!open}>{says}</span>{/if}</span>
      <Icon name="down" size={20} />
    </button>
  </svelte:element>
  <div class="in" id="{id}-in" role="region" aria-labelledby="{id}-title" hidden={!open}>{#if was}{@render children?.()}{/if}</div>
</section>

<style>
  .fold { border-top: 1px solid var(--line); }
  .head { font-size: inherit; line-height: inherit; }
  button { display: flex; align-items: center; gap: var(--s3); width: 100%; min-height: 60px; padding: var(--s2) 0; border: 0; background: none; color: inherit; font-weight: var(--w-text); text-align: start; cursor: pointer; }
  @media (hover: hover) { button:hover b { text-decoration: underline; text-underline-offset: 3px; } }
  button > :global(svg) { flex: 0 0 auto; transition: transform var(--quick); }
  button[aria-expanded='true'] > :global(svg) { transform: rotate(180deg); }
  .mark { flex: 0 0 auto; display: grid; place-items: center; width: 32px; height: 32px; border: var(--size-stroke) solid currentColor; border-radius: 50%; font-weight: var(--w-strong); }
  .words { flex: 1; min-width: 0; display: grid; gap: 1px; overflow-wrap: anywhere; }
  .says { color: var(--soft); font-size: var(--small); }
  .one { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .in { padding: var(--s1) 0 var(--s5); }
</style>
