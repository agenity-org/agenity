<!--
  Set: how a page looks on which something is set: a line for each thing, `.setting`. At its left stands what it is called, in <b>, with what one has to
  know about it in <small>, and at its right, in the same row, what sets it.
-->
<script>
  let { children } = $props();
</script>

<div class="set">{@render children()}</div>

<style>
  .set { --row-pad: 0; --row-in: var(--s1); container: set / inline-size; min-width: 0; }
  .set :global(.setting) { display: flex; align-items: center; justify-content: space-between; gap: var(--s4); min-height: 52px; border-top: 1px solid var(--line); }
  .set > :global(.setting:first-child) { border-top: 0; }
  .set :global(.setting > :first-child:not(.field)) { flex: 0 1 auto; min-width: 0; }
  .set :global(.setting b) { font-weight: var(--w-strong); }
  .set :global(.setting small) { display: block; color: var(--soft); font-size: var(--small); }
  .set :global(h2) { margin: 0 0 var(--s1); font-size: var(--title); }
  .set :global(h3) { margin-bottom: var(--s2); font-size: 1.0625rem; }
  .set :global(.lede) { max-width: 40rem; margin-bottom: var(--s4); color: var(--soft); }
  .set :global(.lede.after) { margin: var(--s5) 0 0; }
  .set :global(.part) { max-width: 44rem; margin-bottom: var(--s6); }
  .set > :global(.field) { max-width: 40rem; margin-bottom: var(--s5); }
  .set :global(.field input[type='number']) { width: 7rem; }
  .set :global(.says) { margin-top: var(--s1); color: var(--soft); font-size: var(--small); }
  .set :global(.bad) { margin-bottom: var(--s4); color: var(--red); font-weight: var(--w-strong); }
  .set :global(.tick) { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); font-weight: var(--w-strong); cursor: pointer; }
  .set :global(.tick input) { flex: 0 0 auto; width: 20px; height: 20px; margin: 0; accent-color: var(--ink); }
  .set :global(.codeblock) { max-height: 18rem; margin: 0; padding: var(--s3); overflow: auto; background: var(--tint); color: var(--soft); font: inherit; font-size: var(--small); white-space: pre-wrap; overflow-wrap: anywhere; }
  .set :global(dl) { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--s3) var(--s5); margin: 0 0 var(--s5); }
  .set :global(dt) { color: var(--soft); }
  .set :global(dd) { margin: 0; overflow-wrap: anywhere; }
  .set :global(kbd) { display: inline-block; min-width: 1.2em; padding: 1px 7px; border: 1px solid var(--edge); background: var(--tint); font: inherit; font-size: var(--small); text-align: center; }
  @container set (max-width: 500px) {
    .set :global(dl) { grid-template-columns: 1fr; gap: 0.1rem; }
    .set :global(dd) { margin-bottom: 0.7rem; }
  }
</style>
