<!--
  Bring: a project that runs already moves in with what is known about it (docs/adr/0056). The person chooses its repository and gives
  their notes, sees what was found in them, takes out and corrects, and begins. Then its lead starts with all of it.

  The draft lies at the daemon, for this person alone. Whoever goes away and chooses the repository again finds it as it was.

  Props:
    sessions              as the workspace told them last
    onstarted(name, team) the lead runs
    onback                back to new work
    inside                it lies on a sheet that has a name of its own
-->
<script>
  import { onDestroy, onMount, untrack } from 'svelte';
  import BringFiles from './BringFiles.svelte';
  import BringLook from './BringLook.svelte';
  import RunsOn from '../ws/RunsOn.svelte';
  import ProjectPicker from '../setup/ProjectPicker.svelte';
  import Button from '../../parts/Button.svelte';
  import Field from '../../parts/Field.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { alongOf, begin, bring, change, forget, goes, look, readOn, willMake } from '../../lib/bring.js';
  import { agentsOn, pathOf } from '../../lib/git.js';
  import { AT_ONCE, free, startLead, tellLead, there } from '../../lib/lead.js';
  import { EMPTY, loadRegister } from '../../lib/register.js';
  import { ask, onSetupChanged } from '../../lib/setup.js';
  import { w } from '../../words/index.js';

  let { sessions = [], onstarted = () => {}, onback = () => {}, inside = false } = $props();
  const b = w.bring, level = $derived(inside ? 4 : 2);

  // ─── The repository ──
  let git = $state(null), recent = $state([]), project = $state(null), picks = $state(true), gitError = $state('');
  async function readGit() {
    try {
      const [setup, earlier] = await Promise.all([ask('/setup'), ask('/repositories')]);
      git = setup.git;
      const on = (id) => git.accounts.find((a) => a.id === id);
      recent = (earlier.projects || []).filter((p) => on(p.account)).map((p) => { const full_name = pathOf(p.address); return { account: p.account, on: on(p.account).name, full_name, name: full_name.split('/').at(-1), clone_url: p.address }; });
      gitError = '';
    } catch (e) { gitError = e?.message || String(e); }
  }
  onMount(() => { readGit(); readRegister(); return onSetupChanged(() => { readGit(); readRegister(); }); });

  // ─── The draft ──
  let now = $state.raw(null); // { id, public, arrival, work, here }
  let error = $state(''), gives = $state(false), later;
  let turn = 0; // answers for the repository before come too late
  onDestroy(() => { turn += 1; clearTimeout(later); });
  async function read(here = false) {
    const mine = turn;
    clearTimeout(later);
    try {
      const got = await look(project, here);
      if (mine !== turn) return;
      now = here ? got : { ...got, here: now?.here || [] };
      error = '';
    } catch (e) {
      if (mine !== turn) return;
      if (!now) { error = e?.message || String(e); return; }
    }
    if (works) later = setTimeout(read, 1200);
  }
  const works = $derived(!!now?.work && !now.work.why);
  const arrival = $derived(now?.arrival || null);
  $effect(() => { // another repository
    const p = project;
    untrack(() => { turn += 1; now = null; error = ''; gives = lets = keep = false; if (p) { picks = false; read(true); } });
  });
  let lets = $state(false); // they let a line in: it is read, and what they look at stays on the page meanwhile
  $effect(() => { if (lets && !works) lets = false; });
  const reads = $derived(!lets && (arrival?.state === 'reads' || now?.work?.what === 'sorts'));
  const begun = $derived(arrival?.state === 'begun');

  async function takes(files, here) {
    now = { public: now.public, ...(await bring(project, files, here)), here: now.here };
    gives = false;
    read();
  }
  let said = Promise.resolve(); // one after another: each answer is the whole draft, and an older one must not come last
  function say(body) {
    const one = said.then(async () => {
      const next = await change(now.id, body);
      if (body.let) lets = !!next.work && !next.work.why;
      now = { ...now, ...next };
      if (body.let) read();
    });
    said = one.catch(() => {});
    return one;
  }
  async function again() { await readOn(now.id); await read(); }

  // ─── Begin ──
  let register = $state(EMPTY), registerError = $state(''), program = $state(''), model = $state(''), account = $state(''), runs = $state(false);
  async function readRegister() { try { register = await loadRegister(); registerError = ''; } catch (e) { registerError = e?.message || String(e); } }
  let keep = $state(false), wish = $state(''), starts = $state(false), startError = $state(''), presses = $state(false);
  const leadsOn = (all) => agentsOn(project, all).filter((s) => s.plan);
  const lead = $derived(project ? leadsOn(sessions)[0] : undefined);
  const will = $derived(arrival ? willMake(arrival) : null);
  const makes = $derived(will ? b.will(will) : '');
  let wants = $state(false); // they pressed "Begin": when all has its place, the lead starts
  async function go() {
    if (presses) return;
    presses = true; startError = '';
    try { await begin(now.id, goes(arrival).map((t) => t.id), keep); wants = true; await read(); } catch (e) { startError = e?.message || String(e); } finally { presses = false; }
  }
  $effect(() => { if (wants && begun && !now.work) { wants = false; untrack(start); } });
  async function start() {
    starts = true; startError = '';
    try {
      const { sessions: all, names, used } = await there(AT_ONCE), has = leadsOn(all)[0];
      if (has) {
        await tellLead(has, wish.trim() || b.newer);
        return onstarted(has.name, has.team);
      }
      const team = agentsOn(project, all).find((s) => s.team && s.team !== 'default')?.team || free(asTeam(project.name), used), name = free('lead', (n) => names.includes(n));
      await startLead({ name, team, goal: wish.trim() || b.goOn, project, program, model, account });
      onstarted(name, team);
    } catch (e) { startError = b.notStarted(e?.message || String(e)); } finally { starts = false; }
  }
  const asTeam = (name) => { const is = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^[^a-z]+|-+$/g, '').slice(0, 28); return is.length < 3 ? 'work' : is; };

  let sure = $state(false);
  async function away() { try { await forget(now.id); sure = false; await read(true); } catch (e) { startError = e?.message || String(e); } }
</script>

<section class="bring" class:inside aria-labelledby="bring-title" data-testid="bring">
  <Button quiet sign="back" onclick={onback}>{b.back}</Button>
  <svelte:element this={inside ? 'h3' : 'h1'} id="bring-title">{b.title}</svelte:element>
  <p class="why">{b.why}</p>

  {#if gitError}<Trouble title={b.failed} why={gitError} onagain={readGit} />
  {:else if !git}<Waiting what={b.looking} />
  {:else}
    {#if project && !picks}
      <p class="project"><span>{b.repository} <b>{project.full_name}</b>{git.accounts.length > 1 ? ` ${b.onAccount(project.on)}` : ''}.</span>
        <Button quiet label={b.another} onclick={() => (picks = true)} disabled={presses || starts}>{w.begin.change}</Button></p>
    {:else}<ProjectPicker {git} {recent} there bind:choice={project} onaccounts={readGit} />{/if}
  {/if}

  {#if project && error}<Trouble title={b.failed} why={error} onagain={() => read(true)} />
  {:else if project && !now}<Waiting what={b.looking} />
  {:else if project}
    {#if now.public || now.public === null}
      <div class="others" role="note" data-testid="bring-others"><b>{now.public ? b.others : b.unsaid}</b><p>{now.public ? b.othersWhy : b.unsaidWhy}</p>{#if arrival?.became?.opened}<p>{b.opened(arrival.became)}</p>{/if}</div>
    {/if}
    {#if !arrival || gives}
      <BringFiles here={now.here} onread={takes} {level} />
    {:else if reads}
      <div class="state" data-testid="bring-reads">
        {#if works}
          <svelte:element this={`h${level}`} class="big">{b.reads}</svelte:element>
          <progress max={now.work.of || 1} value={now.work.done} aria-label={b.reads}></progress>
          <p role="status">{now.work.of ? b.readsAt(now.work.done, now.work.of) : b.readsFirst}</p>
        {:else}<Trouble title={b.stopped} why={now.work?.why} onagain={again}>{#snippet actions()}<Button onclick={() => (gives = true)}>{b.moreNotes}</Button>{/snippet}</Trouble>{/if}
      </div>
    {:else if begun && !works && !starts && !wants}
      <div class="state" data-testid="bring-moved">
        <svelte:element this={`h${level}`} class="big">{b.moved(project.name, arrival.begun)}</svelte:element>
        <p>{b.movedWhy}</p>
        <ul>
          {#if arrival.became?.pull}<li><a href={arrival.became.pull_link} target="_blank" rel="noreferrer">{b.pull(arrival.became.pull)}</a></li>{/if}
          {#if arrival.became?.beside}<li>{b.beside(arrival.became.beside)}</li>{/if}
          {#if arrival.became?.inside}<li>{b.inside(arrival.became.inside)}</li>{/if}
          {#if arrival.became?.not_noted}<li>{b.notNoted(arrival.became.not_noted)}</li>{/if}
        </ul>
        <div class="buttons"><Button full onclick={() => (gives = true)}>{b.notes}</Button><Button onclick={start}>{b.toLead}</Button><Button quiet aria-expanded={sure} onclick={() => (sure = !sure)}>{b.forget}</Button></div>
        {#if sure}<p class="soft">{b.forgetLater} <Button danger onclick={away}>{b.forgetYes}</Button></p>{/if}
      </div>
    {:else}
      <BringLook id={now.id} {arrival} name={project.name} onsay={say} {level} />
      <div class="end">
        <Field label={b.wish} why={b.wishWhy}><textarea rows="2" bind:value={wish} disabled={presses || starts || works}></textarea></Field>
        {#if !lead}{#if registerError}<p class="bad" role="alert">{w.begin.notSaid(registerError)} <Button quiet onclick={readRegister}>{w.parts.tryAgain}</Button></p>
          {:else}<RunsOn chooses who="lead" says={w.begin.lead.is} what={w.begin.lead.what} {register} {readRegister} bind:program bind:model bind:account bind:ready={runs} />{/if}{/if}
        {#if makes}<p class="soft">{b.willBe(makes)}</p>{/if}
        <div class="keep"><p>{b.forgets}</p>
          <label><input type="checkbox" bind:checked={keep} disabled={presses || starts || works} /> <span>{b.keep}<small>{b.keepWhy}</small></span></label></div>
        {#if works || starts}
          <p role="status">{starts ? b.starts : lets ? b.letting : b.begins}{!starts && !lets && now.work?.of ? ` ${b.beginsAt(now.work.done, now.work.of)}` : ''}</p>
        {:else if now.work?.why}<Trouble title={b.notBegun} why={now.work.why} />{/if}
        {#if !begun}<Button full onclick={go} busy={presses || works || starts} disabled={!lead && !runs}>{now.work?.why ? b.goOnThere : b.begin}</Button>{/if}
      </div>
      {#if !works && !starts}
        <div class="buttons more">
          <Button quiet onclick={() => (gives = true)}>{b.moreNotes}</Button>
          <Button quiet aria-expanded={sure} onclick={() => (sure = !sure)}>{b.forget}</Button>
        </div>
        {#if sure}<p class="soft">{arrival.begun ? b.forgetLater : b.forgetWhy} <Button danger onclick={away}>{b.forgetYes}</Button></p>{/if}
      {/if}
    {/if}
    {#if startError}<p class="bad" role="alert">{startError} {#if begun}<Button quiet onclick={start} busy={starts}>{w.parts.tryAgain}</Button>{/if}</p>{/if}
    {#if !arrival || begun}<p class="along"><a href={alongOf(project)} download>{b.along}</a><span class="soft">{b.alongWhy}</span></p>{/if}
  {/if}
</section>

<style>
  .bring { box-sizing: border-box; width: 100%; max-width: 44rem; margin: 0 auto; padding: var(--s4) var(--side, 0px) var(--s6); }
  .inside { padding: 0; }
  h1 { font-size: var(--title); }
  .big { font-size: 1.375rem; overflow-wrap: anywhere; }
  .why { margin: var(--s2) 0 var(--s4); color: var(--soft); }
  .project { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); min-height: 52px; margin-bottom: var(--s3); }
  .project span { min-width: 0; overflow-wrap: anywhere; }
  .project > :global(.button) { flex: 0 0 auto; }
  .others { margin-bottom: var(--s4); padding: var(--s3) var(--s4); border-inline-start: 6px solid var(--ink); background: var(--tint); }
  .others p { color: var(--soft); }
  .keep label { display: flex; align-items: flex-start; gap: var(--s3); min-height: var(--size-tap); padding-top: var(--s2); cursor: pointer; }
  .keep input { flex: 0 0 auto; width: 20px; height: 20px; margin: 2px 0 0; accent-color: var(--ink); }
  .keep small { display: block; color: var(--soft); font-size: var(--small); }
  .state { display: grid; gap: var(--s3); justify-items: start; }
  .state ul { margin: 0; padding: 0; list-style: none; }
  .state li a, .along a { display: inline-flex; align-items: center; min-height: var(--size-tap); font-weight: var(--w-strong); }
  progress { width: 100%; height: 8px; accent-color: var(--ink); }
  .end { display: grid; gap: var(--s3); justify-items: start; margin-top: var(--s5); padding-top: var(--s4); border-top: var(--size-stroke) solid var(--ink); }
  .end > :global(*) { max-width: 100%; }
  .end > :global(:is(.field, .runs, .trouble)) { width: 100%; margin: 0; }
  textarea { width: 100%; }
  .buttons { display: flex; flex-wrap: wrap; gap: var(--s2) var(--s4); }
  .more { margin-top: var(--s4); }
  .soft { color: var(--soft); }
  .along { display: grid; margin-top: var(--s5); padding-top: var(--s3); border-top: 1px solid var(--line); justify-items: start; }
  .bad { margin-top: var(--s2); color: var(--red); font-weight: var(--w-strong); }
  @media (max-width: 759px) { .end > :global(.button) { width: 100%; } }
</style>
