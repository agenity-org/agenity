<!--
  WsItselfModel: on which model Agenity itself answers. It offers what is connected, as the daemon says it: the models
  of the subscriptions, and those that cost per use with what an answer costs. Esc, Cancel and a click beside it change
  nothing.
  onclose(words)   it is closed; words say what was changed, '' when nothing was
-->
<script>
  import { UNTRIED, chooseModel, costOf, readItself } from '../../lib/itself.svelte.js';

  let { onclose } = $props();
  let dialog;
  let options = $state(null);
  let picked = $state(-1);
  let trouble = $state('');
  let waits = $state(false);

  $effect(() => { dialog.showModal(); });
  readItself().then(({ got, trouble: why }) => {
    options = got?.options ?? [];
    picked = options.findIndex((o) => o.chosen);
    trouble = why || '';
  });
  const aboutOf = (o) => [!o.program && o.from, costOf(o.about_usd), o.usual && 'the usual one', o.untried && UNTRIED].filter(Boolean).join(' · ');
  // The models of one source stand together, those of the subscriptions first.
  const groups = $derived([
    ...[...new Set((options ?? []).filter((o) => o.program).map((o) => o.from + '|' + o.runs))].map((of) => ({
      title: `On your ${of.split('|')[0]}, with ${of.split('|')[1]}`, has: (o) => o.program && o.from + '|' + o.runs === of,
    })),
    { title: 'Models that cost per use', note: 'You pay for each answer.', has: (o) => !o.program },
  ].map((g) => ({ ...g, models: (options ?? []).map((o, i) => ({ ...o, i, about: aboutOf(o) })).filter(g.has) })).filter((g) => g.models.length));

  function close(words = '') { dialog.close(); onclose?.(words); }
  async function choose() {
    const o = options[picked];
    if (o.chosen) return close();
    waits = true;
    trouble = await chooseModel(o);
    waits = false;
    if (!trouble) close(`Agenity answers on ${o.name} from your next message on.`);
  }
</script>

<dialog bind:this={dialog} aria-labelledby="itself-model"
  oncancel={(e) => { e.preventDefault(); close(); }}
  onkeydown={(e) => e.stopPropagation()}
  onclick={(e) => { e.stopPropagation(); if (e.target === dialog) close(); }}>
  <form class="ask" onsubmit={(e) => { e.preventDefault(); choose(); }}>
    <h2 id="itself-model">On which model does Agenity answer?</h2>
    <p>The choice counts from your next message on. The conversation goes on.</p>
    <div class="list">
      {#if !options}<p role="status">Looking what there is …</p>
      {:else if !options.length && !trouble}<p>Nothing is connected that Agenity could answer on.</p>{/if}
      {#each groups as g (g.title)}
        <fieldset>
          <legend>{g.title}</legend>
          {#if g.note}<p>{g.note}</p>{/if}
          {#each g.models as o (o.i)}
            <label>
              <input type="radio" name="itself-model" value={o.i} bind:group={picked} />
              <span><b>{o.name}</b> {#if o.about}<small>{o.about}</small>{/if}</span>
            </label>
          {/each}
        </fieldset>
      {/each}
    </div>
    {#if options?.some((o) => o.untried)}<p>“Not tried yet” means: we have not tested how well this model passes on what you say. You can use it.</p>{/if}
    <p>To have more to choose from, connect another subscription, or a source of models that cost per use, under Settings, Accounts.</p>
    {#if trouble}<p class="trouble" role="alert">{trouble}</p>{/if}
    <div class="row">
      <button type="button" onclick={() => close()}>Cancel</button>
      <button type="submit" class="yes" disabled={picked < 0 || waits}>Use this model</button>
    </div>
  </form>
</dialog>

<style>
  dialog { margin: auto; width: min(28rem, calc(100vw - 1.5rem)); max-height: calc(100dvh - 1.5rem); padding: 0; background: var(--calm-surface); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 12px; box-shadow: var(--calm-shadow-lg); overflow: hidden; }
  dialog[open] { display: flex; }
  dialog::backdrop { background: rgb(0 0 0 / 0.45); }
  .ask { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; padding: 1.1rem 1.2rem 1rem; }
  h2 { font-size: 1rem; margin: 0 0 0.3rem; }
  p + p { margin-top: 0.4rem; }
  p { margin: 0; font-size: 0.82rem; line-height: 1.45; color: var(--calm-fg-muted); overflow-wrap: anywhere; }
  .list { flex: 1 1 auto; min-height: 0; overflow-y: auto; margin: 0.8rem -0.4rem 0.8rem; padding: 0 0.4rem; }
  fieldset { min-width: 0; margin: 0 0 0.9rem; padding: 0; border: 0; }
  legend { padding: 0; margin: 0 0 0.25rem; font-size: 0.82rem; font-weight: 600; }
  label { display: flex; align-items: center; gap: 0.6rem; min-height: 40px; padding: 0.2rem 0.4rem; border-radius: 8px; cursor: pointer; }
  label:hover { background: var(--calm-chip-hover); }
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
  .yes { border-color: var(--calm-accent); }
  @media (max-width: 719px) { button, label { min-height: 44px; } }
</style>
