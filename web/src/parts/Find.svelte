<!--
  Find: what stands above a long list: one field to search in, and at most three short lists to choose from. No row of buttons, however many
  kinds of things there are.

    value    what is searched for
    label    what one can look for here: "Find a ticket"
    onfind   (text), 300 ms after the last key, and at once with Enter
    wait     so many ms instead, where nobody has to be asked for the answer
    lists    [{ label, value, options: [{ id, label }], onchange(id) }]
    children more at the end of the line
-->
<script>
  import { onDestroy } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import Pick from './Pick.svelte';
  let { value = '', label, onfind = () => {}, wait = 300, lists = [], children, ...rest } = $props();
  let typed = $state(''), said = '', later;
  // Somebody else changed it, as the way back does: what is just being typed stays.
  $effect(() => { if (value !== said) { said = value; typed = value; } });
  function says() { clearTimeout(later); const text = typed.trim(); if (text === said) return; said = text; onfind(text); }
  function oninput() { clearTimeout(later); later = setTimeout(says, wait); }
  onDestroy(() => clearTimeout(later));
</script>

<div class="find" role="search">
  <label><Icon name="find" size={20} /><input type="search" aria-label={label} placeholder={label} bind:value={typed} {oninput} onkeydown={(e) => { if (e.key === 'Enter' && !e.isComposing) says(); }} autocomplete="off" spellcheck="false" {...rest} /></label>
  {#each lists.slice(0, 3) as l (l.label)}
    <Pick label={l.label} value={l.value} onchange={l.onchange}>{#each l.options as o (o.id)}<option value={o.id}>{o.label}</option>{/each}</Pick>
  {/each}
  {@render children?.()}
</div>

<style>
  .find { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); }
  label { flex: 1 1 15rem; min-width: 0; max-width: 28rem; box-sizing: border-box; display: flex; align-items: center; gap: var(--s2); padding: 0 var(--s3); border: 1px solid var(--edge); border-radius: var(--round-s); color: var(--soft); }
  label:focus-within { box-shadow: 0 0 0 1.5px var(--ink); }
  input { flex: 1; min-width: 0; width: 100%; min-height: calc(var(--size-tap) - 2px); padding: 0; border: 0; outline: 0; background: none; color: var(--ink); font: inherit; font-size: max(1rem, 16px); appearance: none; }
  input::placeholder { color: var(--soft); opacity: 1; }
  .find + :global(.empty) { margin-top: var(--s3); }
  @media (max-width: 719px) { label { flex-basis: 100%; max-width: none; } }
</style>
