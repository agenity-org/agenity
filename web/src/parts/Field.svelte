<!--
  Field: something a person writes or chooses, with its name above it, or before it in the same row. What is inside is the element of the browser itself: an input, a
  select, a textarea.

    label     its name
    why       what it means, or what is usual
    trouble   why it was not taken
    code      what is written there is for a machine
    beside    its name stands before it
-->
<script>
  let { label, why = '', trouble = '', code = false, beside = false, children } = $props();
  const id = $props.id();
  // For who listens: only the name is its name, not what can be chosen in it, and what stands below it is read after it.
  const says = (label) => {
    const one = label.querySelector('input, select, textarea');
    if (!one) return;
    if (!one.hasAttribute('aria-label')) one.setAttribute('aria-labelledby', `${id}-name`);
    const below = [trouble && `${id}-trouble`, why && `${id}-why`].filter(Boolean).join(' ');
    if (below) one.setAttribute('aria-describedby', below); else one.removeAttribute('aria-describedby');
    if (trouble) one.setAttribute('aria-invalid', 'true'); else one.removeAttribute('aria-invalid');
  };
</script>

<div class="field" class:code class:beside class:wrong={trouble}>
  <label {@attach says}><span id="{id}-name">{label}</span>{@render children()}</label>
  {#if trouble}<p class="trouble" id="{id}-trouble" role="alert">{trouble}</p>{/if}
  {#if why}<p id="{id}-why">{why}</p>{/if}
</div>

<style>
  .field + :global(.field) { margin-top: var(--s4); }
  label { display: block; }
  span { display: block; margin-bottom: var(--s1); font-weight: var(--w-strong); }
  /* From 16 pixels on a phone does not go nearer to what one writes in. */
  label > :global(:is(input, select, textarea)) { display: block; width: 100%; min-width: 0; min-height: var(--size-tap); padding: var(--s2) var(--s3); border: 1px solid var(--edge); border-radius: var(--round-s); background: var(--ground); color: var(--ink); font-size: max(1rem, 16px); line-height: 1.4; }
  label > :global(textarea) { resize: vertical; }
  label > :global(select) { text-overflow: ellipsis; cursor: pointer; }
  label > :global(:is(input, select, textarea):focus-visible) { border-color: var(--ink); outline: var(--size-ring) solid var(--ink); outline-offset: 0; }
  label > :global(::placeholder) { color: var(--soft); opacity: 1; }
  .code label > :global(:is(input, textarea)) { font-family: var(--code); }
  .beside label { display: flex; align-items: center; justify-content: space-between; gap: var(--s4); }
  .beside span { flex: 0 1 auto; margin: 0; }
  .beside label > :global(:is(input, select)) { flex: 0 1 20rem; }
  .wrong label > :global(:is(input, select, textarea)) { border-color: var(--red); }
  p { margin-top: var(--s1); color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .trouble { color: var(--red); font-weight: var(--w-strong); }
</style>
