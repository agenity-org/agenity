<!--
  Pick: one of a list, where its name stands in the line and says at the same time what one looks at: the project of a page. The list
  is that of the browser itself. In a form it is a Field.

    label     what one chooses, for who listens
    value     what is chosen
    onchange  (value)
    children  the options
-->
<script>
  import Icon from '../components/Icon.svelte';
  let { label, value, onchange = () => {}, children, ...rest } = $props();
</script>

<span class="pick"><select aria-label={label} {value} onchange={(e) => onchange(e.currentTarget.value)} {...rest}>{@render children()}</select><Icon name="down" size={18} /></span>

<style>
  .pick { position: relative; display: inline-flex; align-items: center; min-width: 0; max-width: min(18rem, 60vw); }
  .pick > :global(.icon) { position: absolute; inset-inline-end: 10px; pointer-events: none; }
  select { appearance: none; min-width: 0; max-width: 100%; min-height: var(--size-tap); padding-block: 0; padding-inline: 12px 34px; border: 1px solid var(--edge); border-radius: var(--round-s); background: transparent; color: var(--ink); font-size: max(1rem, 16px); font-weight: var(--w-strong); text-overflow: ellipsis; cursor: pointer; field-sizing: content; }
  select > :global(option) { background: var(--ground); color: var(--ink); }
</style>
