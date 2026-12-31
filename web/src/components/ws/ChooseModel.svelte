<!--
  ChooseModel: a model is chosen from what is connected, for Agenity itself (WsItselfModel) and for an agent
  (ContinueWith). Those of one source stand together, and what costs per use says so. Esc, Cancel and a click beside
  it change nothing.
  title, intro     what is chosen, and what it means
  items            [{ group, name, about?, why? }], null before they are read. why: it cannot be used now
  picked           the index of the one that is marked, -1 for none
  none             what stands there when there is nothing to choose from
  notes            lines under the list
  what             what happens with the one that is marked
  yes, ready       the button that does it, and whether it can be pressed
  trouble          why it did not work
  onyes, onclose(words)
-->
<script module>
  import works from '../../words/works.js';

  const c = works.choose;
  /** The heading of the models that somebody pays for by use. */
  export const PAID = c.perUse;
</script>

<script>
  import Button from '../../parts/Button.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { w } from '../../words/index.js';

  let { title, intro = '', items, picked = $bindable(-1), none = '', notes = [], what = '', yes, ready, trouble = '', onyes, onclose } = $props();
  const id = $props.id();
  const groups = $derived([...new Set((items ?? []).map((o) => o.group))].map((name) => ({ name, models: items.map((o, i) => ({ ...o, i })).filter((o) => o.group === name) })));

  export function close(words = '') { onclose?.(words); }
</script>

<Sheet small {title} onclose={() => close()}>
  {#if intro}<p class="soft">{intro}</p>{/if}
  <form {id} onsubmit={(e) => { e.preventDefault(); if (ready) onyes(); }}>
    {#if !items}<p class="soft" role="status">{c.looking}</p>
    {:else if !items.length && !trouble}<p class="soft">{none}</p>{/if}
    {#each groups as g (g.name)}
      <fieldset>
        <legend>{g.name}</legend>
        {#if g.name === PAID}<p class="soft">{c.perUseWhy}</p>{/if}
        {#each g.models as o (o.i)}
          <label class:off={o.why}>
            <input type="radio" name="choose-model" value={o.i} bind:group={picked} disabled={!!o.why} />
            <span><b>{o.name}</b> {#if o.about}<small>{o.about}</small>{/if} {#if o.why}<small>{o.why}</small>{/if}</span>
          </label>
        {/each}
      </fieldset>
    {/each}
  </form>
  {#each notes as note (note)}<p class="soft">{note}</p>{/each}
  {#snippet actions()}
    <!-- Always in sight, above the button that does it. -->
    <p class="what" role="status">{what}</p>
    {#if trouble}<p class="trouble" role="alert">{trouble}</p>{/if}
    <Button full type="submit" form={id} disabled={!ready}>{yes}</Button>
    <Button onclick={() => close()}>{w.parts.cancel}</Button>
  {/snippet}
</Sheet>

<style>
  .soft { color: var(--soft); font-size: var(--small); overflow-wrap: anywhere; }
  .soft + .soft { margin-top: var(--s2); }
  form { margin-top: var(--s4); }
  fieldset { min-width: 0; margin-bottom: var(--s5); border: 0; }
  legend { padding: 0; margin-bottom: var(--s1); font-weight: var(--w-head); overflow-wrap: anywhere; }
  label { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); padding: var(--s2) 0; border-top: 1px solid var(--line); cursor: pointer; }
  @media (hover: hover) { label:hover:not(.off) { background: var(--tint); } }
  .off { color: var(--soft); cursor: default; }
  input { flex: 0 0 auto; width: 20px; height: 20px; }
  span { min-width: 0; display: grid; overflow-wrap: anywhere; }
  b { font-weight: var(--w-strong); }
  label:has(:checked) b { font-weight: var(--w-head); }
  small { font-size: var(--small); color: var(--soft); }
  .what, .trouble { flex: 1 1 100%; font-size: var(--small); overflow-wrap: anywhere; }
  .what:empty { display: none; }
  .trouble { color: var(--red); font-weight: var(--w-strong); }
</style>
