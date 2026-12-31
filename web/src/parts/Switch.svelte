<!--
  Switch: one of two to four things, all in sight. The arrow keys go through them, as in every group of choices.

    label      what is chosen, for who does not see it
    options    [{ id, label }]
    value      the ID of the chosen one, to bind
    onchange   (id)
    disabled   it cannot be changed at the moment
-->
<script>
  let { label, options, value = $bindable(), onchange = () => {}, disabled = false, ...rest } = $props();
  const id = $props.id();
</script>

<div class="switch" role="radiogroup" aria-label={label} {...rest}>
  {#each options as o (o.id)}
    <label class:on={value === o.id}><input type="radio" name={id} value={o.id} checked={value === o.id} {disabled} onchange={() => { value = o.id; onchange(o.id); }} />{o.label}</label>
  {/each}
</div>

<style>
  .switch { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); border: 1px solid var(--edge); border-radius: var(--round-s); overflow: clip; }
  label { position: relative; min-width: 0; display: grid; place-items: center; min-height: var(--size-tap); padding: var(--s1) var(--s2); font-weight: var(--w-strong); line-height: 1.2; text-align: center; overflow-wrap: anywhere; cursor: pointer; }
  label + label { border-inline-start: 1px solid var(--edge); }
  @media (hover: hover) { label:hover:not(.on) { background: var(--tint); } }
  .on { background: var(--sun); color: var(--on-sun); }
  label:has(:disabled) { cursor: progress; }
  input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
  label:has(:focus-visible) { outline: var(--size-ring) solid var(--ink); outline-offset: 4px; z-index: 1; }
</style>
