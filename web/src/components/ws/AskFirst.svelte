<!--
  AskFirst: one question before something that cannot be taken back. What happens and
  what stays is in the text, the button says what is done. Esc, Cancel and a click
  beside it are a no, and the keyboard begins on Cancel.
-->
<script>
  import { onMount } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { w } from '../../words/index.js';

  let { title, text, yes, danger = false, onyes, onno } = $props();
  const id = $props.id();
  let no = $state();
  onMount(() => no.focus());
</script>

<Sheet small {title} aria-describedby="{id}-text" onclose={() => onno?.()}>
  <p id="{id}-text">{text}</p>
  {#snippet actions()}
    <Button {danger} full={!danger} onclick={() => onyes?.()}>{yes}</Button>
    <Button bind:element={no} onclick={() => onno?.()}>{w.parts.cancel}</Button>
  {/snippet}
</Sheet>
