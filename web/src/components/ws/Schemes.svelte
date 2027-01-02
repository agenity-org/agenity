<!--
  Schemes: the colours of the page, each as a small page in its own colours, light or dark as the page is now. One tap and all of it has them.
-->
<script>
  import { SCHEMES, on } from '../../lib/look.js';
  import { appearance, applyScheme } from '../../lib/appearance.svelte.js';
  import { w } from '../../words/index.js';

  const f = w.frame;
  const all = $derived(Object.keys(SCHEMES).map((id) => {
    const s = SCHEMES[id], c = s[appearance.theme], head = on('sun', appearance.theme, id);
    return { id, style: `--ground:${c.ground};--ink:${c.ink};--soft:${c.soft};--line:${c.line};--edge:${c.edge};--tint:${c.tint};--sun:${c.sun};--sea:${c.sea};--red:${c.red};--head:${head.ground};--on-head:${head.ink}` };
  }));
</script>

<div class="schemes" role="radiogroup" aria-label={f.colours}>
  {#each all as { id, style } (id)}
    <label class:on={appearance.scheme === id} data-scheme-of={id}>
      <input type="radio" name="scheme" value={id} checked={appearance.scheme === id} onchange={() => applyScheme(id)} />
      <span class="small" {style} aria-hidden="true">
        <i class="names"><i class="here"></i><i></i><i></i></i>
        <i class="page"><i class="head"><i></i></i><i class="row"><i class="work"></i><i class="text"></i></i><i class="row"><i class="asks"></i><i class="text"></i></i><i class="full"></i></i>
      </span>
      <b>{f.schemes[id]}</b>
    </label>
  {/each}
</div>

<style>
  .schemes { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: var(--s2); }
  @container set (max-width: 600px) { .schemes { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
  label { position: relative; display: grid; gap: var(--s1); padding: 6px; border: var(--size-stroke) solid var(--line); cursor: pointer; }
  label.on { border-color: var(--ink); box-shadow: inset 0 0 0 1px var(--ink); }
  @media (hover: hover) { label:hover:not(.on) { border-color: var(--edge); } }
  label:has(:focus-visible) { outline: var(--size-ring) solid var(--ink); outline-offset: 3px; }
  input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
  b { font-size: var(--small); text-align: center; }
  .small { display: grid; grid-template-columns: 30% 1fr; height: 58px; overflow: hidden; border: 1px solid var(--line); background: var(--ground); }
  i { display: block; }
  .names { display: grid; align-content: start; gap: 5px; padding: 5px; border-inline-end: 1px solid var(--line); }
  .names > i { height: 5px; width: 75%; background: var(--edge); }
  .names > .here { height: 8px; width: 100%; background: var(--sun); }
  .page { display: grid; align-content: start; gap: 5px; }
  .head { padding: 5px; background: var(--head); }
  .head > i { height: 5px; width: 70%; background: var(--on-head); }
  .row { display: flex; align-items: center; gap: 5px; padding-inline: 5px; }
  .work, .asks { width: 7px; height: 7px; border-radius: 50%; background: var(--sea); }
  .asks { background: var(--red); }
  .text { flex: 1; height: 4px; background: var(--soft); }
  .full { width: 40%; height: 8px; margin-inline-start: 5px; background: var(--ink); }
</style>
