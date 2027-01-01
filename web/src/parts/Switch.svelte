<!--
  Switch: one of two to four things, all in sight. The arrow keys go through them, as in every group of choices.

    label      what is chosen, for who does not see it
    options    [{ id, label, sign? }]: with `sign`, a name of components/Icon.svelte, that alone is seen, and the label is its name
    value      the ID of the chosen one, to bind
    onchange   (id)
    disabled   it cannot be changed at the moment
    quiet      at the head of a page, where it looks as the tabs beside it do
-->
<script>
  import Icon from '../components/Icon.svelte';
  let { label, options, value = $bindable(), onchange = () => {}, disabled = false, quiet = false, ...rest } = $props();
  const id = $props.id();
</script>

<div class="switch" class:quiet role="radiogroup" aria-label={label} {...rest}>
  {#each options as o (o.id)}
    <label class:on={value === o.id} title={o.sign ? o.label : undefined}><input type="radio" aria-label={o.sign ? o.label : undefined} name={id} value={o.id} checked={value === o.id} {disabled} onchange={() => { value = o.id; onchange(o.id); }} />{#if o.sign}<Icon name={o.sign} size={20} />{:else}{o.label}{/if}</label>
  {/each}
</div>

<style>
  .switch { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); border: 1px solid var(--edge); border-radius: var(--round-s); overflow: clip; }
  label { position: relative; min-width: 0; display: grid; place-items: center; min-height: var(--size-tap); padding: var(--s1) var(--s2); font-weight: var(--w-strong); line-height: 1.2; text-align: center; overflow-wrap: anywhere; cursor: pointer; }
  label + label { border-inline-start: 1px solid var(--edge); }
  @media (hover: hover) { label:hover:not(.on) { background: var(--tint); } }
  .on { background: var(--sun); color: var(--on-sun); }
  .quiet { padding: 3px; gap: 2px; border: 0; border-radius: var(--round); background: var(--tint); }
  .quiet label { min-width: var(--size-tap); min-height: var(--size-tab, var(--size-tap)); box-sizing: border-box; border: 0; border-radius: calc(var(--round) - 3px); color: var(--soft); }
  .quiet label.on { background: var(--ground); color: var(--ink); box-shadow: 0 1px 3px rgb(0 0 0 / 0.18); }
  @media (hover: hover) { .quiet label:hover:not(.on) { color: var(--ink); } }
  label:has(:disabled) { cursor: progress; }
  input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
  label:has(:focus-visible) { outline: var(--size-ring) solid var(--ink); outline-offset: 4px; z-index: 1; }
</style>
