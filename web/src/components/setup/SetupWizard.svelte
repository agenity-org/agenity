<!--
  SetupWizard: the first steps of a person, before there is any agent. Each step is one part
  of components/setup, which the settings show too. A step that was opened stays as it is while
  the person is in another one, and the address holds the step that is open.

  Props:
    setup       what GET /api/v1/setup said
    onfinish()  all that a lead needs is there, and the person has gone through
    inside      it lies on a sheet that has a name of its own: there are agents already
-->
<script>
  import { onDestroy, onMount, tick, untrack } from 'svelte';
  import SetupGit from './SetupGit.svelte';
  import SetupModels from './SetupModels.svelte';
  import SetupPlaces from './SetupPlaces.svelte';
  import SetupVoice from './SetupVoice.svelte';
  import { STEPS, ask, holds, stepOfAddress, toAddress } from '../../lib/setup.js';
  import Button from '../../parts/Button.svelte';
  import Fold from '../../parts/Fold.svelte';
  import { w } from '../../words/index.js';
  import './setup.css';

  let { setup: first, onfinish = () => {}, inside = false } = $props();
  const b = w.begin.first;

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
  }
  async function reread() {
    try { setup = await ask('/setup'); error = ''; } catch (e) { error = e?.message || String(e); }
  }

  async function next() {
    if (busy) return;
    if (missing(open)) { // the part says that it is done a moment before this list does
      busy = true;
      await reread();
      busy = false;
    }
    if (missing(open)) { error ||= need(open); return; }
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

<section class="wizard" class:inside aria-labelledby="setup-title" data-testid="setup">
  <svelte:element this={inside ? 'h3' : 'h1'} id="setup-title">{b.title}</svelte:element>
  <p class="why">{b.why}</p>

  <ol>
    {#each STEPS as s, i (s.id)}
      {@const Part = PARTS[s.id]}
      {@const now = open === s.id}
      <li>
        <Fold bind:this={heads[s.id]} level={inside ? 4 : 2} mark={!missing(s.id) && s.need ? '✓' : String(i + 1)} title={s.name} says={missing(s.id) ? b.toDo : holds(setup, s.id)} step open={now} onopen={() => { if (!now) show(s.id, 'pushState'); }}>
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <div onsubmit={() => (error = '')}>
            <p class="why">{s.why}</p>
            <Part bind:this={parts[s.id]} onchange={reread} />
            {#if now}
              {#if error}<p class="bad" role="alert">{error}</p>{/if}
              <div class="foot">
                {#if i}<Button onclick={() => show(STEPS[i - 1].id, 'pushState')}>{b.back}</Button>{/if}
                <Button full onclick={next} {busy}>{last ? b.begin : b.next}</Button>
              </div>
            {/if}
          </div>
        </Fold>
      </li>
    {/each}
  </ol>
</section>

<style>
  .wizard { box-sizing: border-box; width: 100%; max-width: 44rem; margin: 0 auto; padding: var(--s5) var(--side, 0px) var(--s6); }
  .inside { padding: 0; }
  h1 { font-size: var(--title); }
  .why { margin: var(--s2) 0 var(--s4); color: var(--soft); }
  li .why { margin-top: 0; }
  ol { margin: 0; padding: 0; list-style: none; border-bottom: 1px solid var(--line); }
  .bad { margin-top: var(--s4); color: var(--red); font-weight: var(--w-strong); }
  .foot { display: flex; justify-content: flex-end; gap: var(--s2); margin-top: var(--s5); }
</style>
