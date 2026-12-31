<!--
  Where: in which projects a sentence of the person holds. All of them stand to choose from, because the page of what is theirs is about none of them.

    value      the name of a project, '' for all of them; to bind
    name       what its project was called, when it is not here any more
    onchange   (value)
-->
<script>
  import Icon from '../Icon.svelte';
  import { project } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  let { value = $bindable(''), name = '', onchange = () => {}, ...rest } = $props();
  const t = w.mine;
  const all = $derived(!name || project.all.includes(name) ? project.all : [...project.all, name]);
</script>

<label class="where">
  <span>{t.holds}</span>
  <span class="field"><select {value} onchange={(e) => { value = e.currentTarget.value; onchange(value); }} {...rest}>
    <option value="">{t.everywhere}</option>
    {#each all as p (p)}<option value={p}>{t.only(p)}</option>{/each}
  </select><Icon name="down" size={18} /></span>
</label>

<style>
  .where { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s3); }
  .field { position: relative; display: inline-flex; align-items: center; min-width: 0; max-width: 100%; }
  .field :global(.icon) { position: absolute; inset-inline-end: 10px; pointer-events: none; }
  select { appearance: none; min-width: 0; max-width: 100%; min-height: var(--size-tap); padding: 0 34px 0 12px; border: var(--size-stroke) solid var(--ink); border-radius: 0; background: transparent; color: var(--ink); font: inherit; font-weight: var(--w-strong); text-overflow: ellipsis; cursor: pointer; }
  select option { background: var(--ground); color: var(--ink); }
</style>
