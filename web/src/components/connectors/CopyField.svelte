<!--
  CopyField: something that one takes from here and enters at a service, with a button that copies it.

    label   its name
    value   what is copied
    why     what it means
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import { w } from '../../words/index.js';
  let { label, value, why = '' } = $props();
  const t = w.signin;
  let copied = $state('');
  async function copy() { const text = value; try { await navigator.clipboard.writeText(text); copied = text; } catch { copied = ''; } }
</script>

<div class="copy">
  <Field {label} code><input type="text" readonly {value} onfocus={(e) => e.currentTarget.select()} /></Field><Button label="{copied === value ? t.copied : t.copy}: {label}" onclick={copy}>{copied === value ? t.copied : t.copy}</Button>
</div>
{#if why}<p>{why}</p>{/if}

<style>
  .copy { display: flex; align-items: flex-end; gap: var(--s2); }
  .copy > :global(.field) { flex: 1; min-width: 0; }
  p { margin: var(--s2) 0 0; color: var(--soft); font-size: var(--small); }
</style>
