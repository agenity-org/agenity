<!--
  SetupWizard: the first steps of a person, before there is any agent. Each step is one part
  of components/setup, which the settings show too. A step that was opened stays as it is while
  the person is in another one, and the address holds the step that is open.

  Props:
    setup       what GET /api/v1/setup said
    onfinish()  all that a lead needs is there, and the person has gone through
    onclose()   given where it is opened over something else: there are agents already
    onteam()    the person puts a team together without a lead. Only who has agents is offered that
-->
<script>
  import { onDestroy, onMount, tick, untrack } from 'svelte';
  import SetupGit from './SetupGit.svelte';
  import SetupModels from './SetupModels.svelte';
  import SetupPlaces from './SetupPlaces.svelte';
  import SetupVoice from './SetupVoice.svelte';
  import { STEPS, ask, holds, stepOfAddress, toAddress } from '../../lib/setup.js';
  import './setup.css';

  let { setup: first, onfinish = () => {}, onclose = null, onteam = () => {} } = $props();

  const PARTS = { subscriptions: SetupModels, git: SetupGit, places: SetupPlaces, voice: SetupVoice };
  let setup = $state.raw(untrack(() => first));
  const missing = (step) => setup.missing.includes(step);
  const begin = untrack(() => setup.missing[0] ?? STEPS[0].id);

  let open = $state(stepOfAddress() || begin);
  let opened = $state([untrack(() => open)]);
  let error = $state('');
  let busy = $state(false);
  let heads = $state({});
  let parts = $state({});

  const last = $derived(open === STEPS.at(-1).id);
  const need = (step) => STEPS.find((s) => s.id === step).need;

  async function show(step, how) {
    error = '';
    open = step;
    if (!opened.includes(step)) opened = [...opened, step];
    if (how) toAddress(step, how);
    await tick();
    heads[step]?.focus();
    heads[step]?.scrollIntoView({ block: 'nearest' });
  }
  async function reread() {
    try { setup = await ask('/setup'); error = ''; } catch (e) { error = e?.message || String(e); }
  }

  async function next() {
    if (busy) return;
    if (missing(open)) { error = need(open); return; }
    if (await parts[open]?.finish?.() === false) return;
    if (!last) return show(STEPS[STEPS.findIndex((s) => s.id === open) + 1].id, 'pushState');
    if (setup.missing.length) {
      const back = setup.missing[0];
      await show(back, 'pushState');
      error = need(back);
      return;
    }
    busy = true;
    try {
      await ask('/setup', 'PUT', { finished: true });
      onfinish();
    } catch (e) {
      error = e?.message || String(e);
    } finally {
      busy = false;
    }
  }

  onMount(() => {
    toAddress(open);
    const moved = () => show(stepOfAddress() || begin);
    window.addEventListener('popstate', moved);
    return () => window.removeEventListener('popstate', moved);
  });
  onDestroy(() => toAddress(''));
</script>

<section class="wizard" aria-labelledby="setup-title" data-testid="setup">
  <div class="card">
    {#if onclose}<button class="x" type="button" onclick={() => onclose()} aria-label="close">×</button>{/if}
    <h1 id="setup-title">Set up Agenity</h1>
    <p class="lead">Four short steps. Then you tell your lead what you want to get done. You can change all of this later in the settings.</p>

    <ol>
      {#each STEPS as s, i (s.id)}
        {@const Part = PARTS[s.id]}
        {@const now = open === s.id}
        <li class:now>
          <h2>
            <button bind:this={heads[s.id]} type="button" id={`setup-${s.id}`} aria-expanded={now} aria-controls={`setup-${s.id}-part`} aria-current={now ? 'step' : undefined} onclick={() => { if (!now) show(s.id, 'pushState'); }}>
              <span class="n" class:done={!missing(s.id) && (s.need || opened.includes(s.id))} aria-hidden="true">{!missing(s.id) && s.need ? '✓' : i + 1}</span>
              <span class="t">{s.name}</span>
              <span class="sum">{missing(s.id) ? 'to do' : holds(setup, s.id)}</span>
            </button>
          </h2>
          <div id={`setup-${s.id}-part`} role="region" aria-labelledby={`setup-${s.id}`} hidden={!now} onsubmit={() => (error = '')}>
            {#if opened.includes(s.id)}
              <p class="why">{s.why}</p>
              <Part bind:this={parts[s.id]} onchange={reread} />
              {#if now}
                {#if error}<p class="bad" role="alert">{error}</p>{/if}
                <div class="foot">
                  {#if i}<button class="link" type="button" onclick={() => show(STEPS[i - 1].id, 'pushState')}>Back</button>{/if}
                  <button class="go" type="button" onclick={next} disabled={busy}>{last ? 'Go to your lead' : 'Next'}</button>
                </div>
              {/if}
            {/if}
          </div>
        </li>
      {/each}
    </ol>
    {#if onclose}<button class="link" type="button" onclick={() => onteam()}>Put a team together yourself</button>{/if}
  </div>
</section>

<style>
  .wizard { flex: 1 1 auto; min-height: 0; max-height: 100%; overflow: auto; display: flex; padding: 1.5rem 1rem; box-sizing: border-box; }
  .card { position: relative; box-sizing: border-box; margin: auto; width: 100%; max-width: 42rem; padding: 1.75rem 2rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 14px; color: var(--calm-fg); line-height: 1.55; }
  h1 { margin: 0 1.5rem 0.4rem 0; font-size: 1.45rem; font-weight: 700; letter-spacing: -0.01em; }
  p { margin: 0 0 1rem; color: var(--calm-fg-muted); }
  ol { list-style: none; margin: 0; padding: 0; }
  li { border-top: 1px solid var(--calm-border); }
  h2 { margin: 0; font-size: 1rem; }
  h2 button { display: flex; align-items: center; gap: 0.7rem; width: 100%; min-height: 3.2rem; padding: 0.4rem 0.2rem; border: 0; background: none; color: var(--calm-fg); font: inherit; font-weight: 600; text-align: left; cursor: pointer; }
  .n { flex: 0 0 auto; display: grid; place-items: center; width: 1.7rem; height: 1.7rem; border: 1px solid var(--calm-border-strong); border-radius: 50%; font-size: 0.85rem; }
  .n.done { border-color: var(--calm-ok-text); color: var(--calm-ok-text); }
  .now .n { border-color: var(--calm-accent-2-text); }
  .t { flex: 0 0 auto; }
  .sum { flex: 1 1 auto; min-width: 0; text-align: right; font-weight: 400; font-size: 0.85rem; color: var(--calm-fg-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  [role='region'] { padding: 0 0 1.1rem 2.5rem; }
  [role='region'][hidden] { display: none; }
  .bad { color: var(--calm-danger-text); }
  .foot { display: flex; align-items: center; justify-content: flex-end; gap: 1.2rem; }
  .go { min-height: 44px; padding: 0 1.6rem; border: 0; border-radius: 10px; background: var(--calm-accent) linear-gradient(135deg, var(--calm-accent), color-mix(in srgb, var(--calm-accent-2) 60%, var(--calm-accent))); color: #06121f; font: inherit; font-weight: 700; cursor: pointer; }
  .go:disabled { background: var(--calm-border); color: var(--calm-fg-muted); }
  .link { min-height: 44px; padding: 0 0.4rem; border: 0; background: none; color: var(--calm-accent-2-text); font: inherit; text-decoration: underline; cursor: pointer; }
  .x { position: absolute; top: 0.8rem; right: 0.9rem; width: 2.75rem; height: 2.75rem; border: 0; background: none; color: var(--calm-fg-muted); font-size: 1.3rem; cursor: pointer; }
  button:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 2px; }
  @media (max-width: 480px) {
    .wizard { padding: 0.6rem; }
    .card { padding: 1.1rem 1rem; }
    [role='region'] { padding-left: 0; }
  }
</style>
