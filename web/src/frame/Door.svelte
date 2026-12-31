<!--
  Door: all that there is on the page while somebody is not in: the name of Agenity, what is the matter, and what helps.

    title   what is the matter
-->
<script>
  import Icon from '../components/Icon.svelte';
  import { w } from '../words/index.js';
  let { title, children, ...rest } = $props();
</script>

<main {...rest}>
  <header data-on="sun"><div>
    <b><Icon name="wave" size={28} />{w.frame.agenity}</b>
    <h1>{title}</h1>
  </div></header>
  <div>{@render children()}</div>
</main>

<style>
  main { position: fixed; inset: 0; display: flex; flex-direction: column; gap: var(--s5); padding-bottom: max(var(--s6), var(--in-bottom)); background: var(--ground); color: var(--ink); overflow-y: auto; }
  header { flex: none; padding: max(clamp(var(--s5), 16vh, 9rem), var(--in-top)) 0 var(--s5); }
  div { display: grid; gap: var(--s4); justify-items: start; width: min(30rem, 100%); margin-inline: auto; padding: 0 max(var(--size-side), var(--in-right)) 0 max(var(--size-side), var(--in-left)); }
  b { display: flex; align-items: center; gap: var(--s2); font-size: var(--name); font-weight: var(--w-head); }
  h1 { overflow-wrap: anywhere; }
  main :global(p) { color: var(--soft); overflow-wrap: anywhere; }
</style>
