<!-- Wrong: why the last change was not taken, where it was made. `no`: { at, text } or null. -->
<script>
  let { no = null, at } = $props();
</script>

{#if no?.at === at}<p role="alert">{no.text}</p>{/if}

<style>
  p { margin-block: var(--s2); color: var(--red); font-weight: var(--w-strong); overflow-wrap: anywhere; }
</style>
