<!--
  Words: the field for a sentence of the person. It has the keyboard when it comes, and Enter with Control or Command saves.

    value     to bind
    onsave
-->
<script>
  import { onMount, tick } from 'svelte';
  import { w } from '../../words/index.js';
  let { value = $bindable(''), onsave = () => {} } = $props();
  let field = $state();
  onMount(() => { tick().then(() => { field?.focus(); field?.setSelectionRange(value.length, value.length); }); }); // after what it lies in has taken the keyboard
  $effect(() => { value; field.style.height = 'auto'; field.style.height = `${field.scrollHeight + 4}px`; });
</script>

<label><span>{w.mine.sentence}</span>
  <textarea bind:this={field} bind:value rows="2" maxlength="4000" placeholder={w.mine.example} dir="auto" onkeydown={(e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && !e.isComposing) { e.preventDefault(); onsave(); } }}></textarea>
</label>

<style>
  span { display: block; margin-bottom: var(--s1); font-size: var(--small); color: var(--soft); }
  textarea { display: block; width: 100%; box-sizing: border-box; min-height: 88px; max-height: 45dvh; padding: var(--s2) var(--s3); border: var(--size-stroke) solid var(--ink); border-radius: 0; background: var(--ground); color: var(--ink); font: inherit; font-size: max(1rem, 16px); line-height: 1.45; resize: none; }
  textarea::placeholder { color: var(--soft); opacity: 1; }
</style>
