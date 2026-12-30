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
  /** The heading of the models that somebody pays for by use. */
  export const PAID = 'Models that cost per use';
</script>

<script>
  let { title, intro = '', items, picked = $bindable(-1), none = '', notes = [], what = '', yes, ready, trouble = '', onyes, onclose } = $props();
  let dialog;

  $effect(() => { dialog.showModal(); });
  const groups = $derived([...new Set((items ?? []).map((o) => o.group))].map((name) => ({ name, models: items.map((o, i) => ({ ...o, i })).filter((o) => o.group === name) })));

  // The keyboard goes back to where it was.
  export function close(words = '') { dialog.close(); onclose?.(words); }
</script>

<dialog bind:this={dialog} aria-labelledby="choose-model"
  oncancel={(e) => { e.preventDefault(); close(); }}
  onkeydown={(e) => e.stopPropagation()}
  onclick={(e) => { e.stopPropagation(); if (e.target === dialog) close(); }}>
  <form class="ask" onsubmit={(e) => { e.preventDefault(); if (ready) onyes(); }}>
    <h2 id="choose-model">{title}</h2>
    {#if intro}<p>{intro}</p>{/if}
    <div class="list">
      {#if !items}<p role="status">Looking what there is …</p>
      {:else if !items.length && !trouble}<p>{none}</p>{/if}
      {#each groups as g (g.name)}
        <fieldset>
          <legend>{g.name}</legend>
          {#if g.name === PAID}<p>You pay for each answer.</p>{/if}
          {#each g.models as o (o.i)}
            <label class:off={o.why}>
              <input type="radio" name="choose-model" value={o.i} bind:group={picked} disabled={!!o.why} />
              <span><b>{o.name}</b> {#if o.about}<small>{o.about}</small>{/if} {#if o.why}<small>{o.why}</small>{/if}</span>
            </label>
          {/each}
        </fieldset>
      {/each}
    </div>
    <p class="what" role="status">{what}</p>
    {#each notes as note (note)}<p>{note}</p>{/each}
    {#if trouble}<p class="trouble" role="alert">{trouble}</p>{/if}
    <div class="row">
      <button type="button" onclick={() => close()}>Cancel</button>
      <button type="submit" class="yes" disabled={!ready}>{yes}</button>
    </div>
  </form>
</dialog>

<style>
  dialog { margin: auto; width: min(28rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem); padding: 0; background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 12px; box-shadow: var(--calm-shadow-lg); overflow: hidden; }
  dialog[open] { display: flex; }
  dialog::backdrop { background: rgb(0 0 0 / 0.45); }
  .ask { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; padding: 1.1rem 1.2rem 1rem; }
  h2 { font-size: 1rem; margin: 0 0 0.3rem; overflow-wrap: anywhere; }
  p + p { margin-top: 0.4rem; }
  p { margin: 0; font-size: 0.82rem; line-height: 1.45; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .what { color: var(--calm-fg); }
  .what:empty { display: none; }
  .list { flex: 1 1 auto; min-height: 5rem; overflow-y: auto; margin: 0.8rem -0.4rem 0.8rem; padding: 0 0.4rem; }
  fieldset { min-width: 0; margin: 0 0 0.9rem; padding: 0; border: 0; }
  legend { padding: 0; margin: 0 0 0.25rem; font-size: 0.82rem; font-weight: 600; overflow-wrap: anywhere; }
  label { display: flex; align-items: center; gap: 0.6rem; min-height: 40px; padding: 0.2rem 0.4rem; border-radius: 8px; cursor: pointer; }
  label:hover:not(.off) { background: var(--calm-chip-hover); }
  label.off { cursor: default; color: var(--calm-fg-muted); }
  label:has(:checked) { background: color-mix(in srgb, var(--calm-accent) 14%, transparent); }
  label:has(:focus-visible) { outline: 3px solid var(--calm-accent); outline-offset: -1px; }
  input { flex: 0 0 auto; margin: 0; accent-color: var(--calm-accent); outline: none; }
  label span { min-width: 0; display: flex; flex-direction: column; line-height: 1.3; overflow-wrap: anywhere; }
  label b { font-size: 0.88rem; font-weight: 500; }
  small { font-size: 0.76rem; color: var(--calm-fg-muted); }
  .trouble { margin-top: 0.5rem; color: var(--calm-danger-text); }
  .row { display: flex; justify-content: flex-end; gap: 0.5rem; margin-top: 1rem; }
  button { padding: 0.5rem 0.9rem; background: var(--calm-chip); border: 1px solid var(--calm-border); color: var(--calm-fg); border-radius: 8px; font: inherit; font-size: 0.84rem; font-weight: 600; cursor: pointer; }
  button:hover:not(:disabled) { background: var(--calm-chip-hover); }
  button:disabled { color: var(--calm-fg-muted); cursor: default; }
  button:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 1px; }
  .yes { min-width: 0; border-color: var(--calm-accent); overflow-wrap: anywhere; } /* a long name of a model breaks, "Cancel" does not */
  @media (max-width: 719px) { button, label { min-height: 44px; } }
</style>
