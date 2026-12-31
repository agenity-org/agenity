<!--
  Door: all that there is on the page while somebody is not in: the name of Agenity, what is the matter, and what helps.

    title   what is the matter
-->
<script>
  import { w } from '../words/index.js';
  let { title, children, ...rest } = $props();
</script>

<main {...rest}>
  <div>
    <b>{w.frame.agenity}</b>
    <h1>{title}</h1>
    {@render children()}
  </div>
</main>

<style>
  main { position: fixed; inset: 0; box-sizing: border-box; display: grid; align-content: safe center; justify-items: center; padding: var(--s4); background: var(--ground); color: var(--ink); overflow-y: auto; }
  div { display: grid; gap: var(--s3); justify-items: start; width: min(30rem, 100%); }
  b { font-size: 1.375rem; font-weight: var(--w-head); }
  h1 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); }
  main :global(p) { margin: 0; color: var(--soft); overflow-wrap: anywhere; }
</style>
