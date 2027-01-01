<!--
  Choice: one of two or three ways to look at the same thing, side by side. The arrow keys go from one to the next.

    label     what is chosen, for who does not see it
    options   [{ id, label }]
    value     which one holds
    onpick    (id)
-->
<script>
  let { label, options, value, onpick } = $props();
  const id = $props.id();
</script>

<fieldset data-leads>
  <legend class="heard">{label}</legend>
  {#each options as o (o.id)}<label class:on={o.id === value}><input class="heard" type="radio" name={id} value={o.id} checked={o.id === value} onchange={() => onpick(o.id)} />{o.label}</label>{/each}
</fieldset>

<style>
  fieldset { display: flex; width: fit-content; max-width: 100%; padding: 3px; border: 0; border-radius: var(--round); background: var(--tint); }
  label { position: relative; display: grid; place-items: center; min-height: var(--size-tap); padding: 0 var(--s4); border-radius: calc(var(--round) - 3px); color: var(--soft); font-size: var(--small); font-weight: var(--w-strong); white-space: nowrap; cursor: pointer; }
  @media (hover: hover) { label:hover { color: var(--ink); } }
  .on { background: var(--ground); color: var(--ink); box-shadow: 0 1px 3px rgb(0 0 0 / 0.18); }
  label:has(:focus-visible) { outline: var(--size-ring) solid var(--ink); outline-offset: -3px; }
  @media (max-width: 420px) { label { padding: 0 var(--s3); } }
  @media (forced-colors: active) { .on { outline: 2px solid; outline-offset: -2px; } }
</style>
