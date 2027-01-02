<!--
  Connectors (docs/adr/0077, 0095): who does what for this Agenity, one line for each job, and one control on it. It opens the job beside the page: what there is to
  choose, and the services that are connected, each of which opens in its turn. What the jobs are, and which services there are, says the daemon: no name stands here.

    tab   the connector that is open, 'job' for one of the lines, 'add' for what can be added, 'own' for one that a person brings, 'embedded' for the built-in Git server
    id    with job which one, with add the kind, with own what an agent has handed in
-->
<script>
  import { tick, untrack } from 'svelte';
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import Page from '../../parts/Page.svelte';
  import Side from '../../parts/Side.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { backFrom } from '../../lib/accounts.js';
  import { AT, cameBack } from '../../lib/connectors.js';
  import { EMBEDDED } from '../../lib/git.js';
  import { go, to } from '../../lib/here.svelte.js';
  import { jobsHere } from '../../lib/jobs.svelte.js';
  import { keep, known } from '../../lib/kept.svelte.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { cameBack as fromDocuments } from '../../lib/sources.js';
  import { isPast } from '../../lib/moment.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import SetupGit from '../setup/SetupGit.svelte';
  import AddConnector from './AddConnector.svelte';
  import Connector from './Connector.svelte';
  import Job from './Job.svelte';
  import Own from './Own.svelte';
  let { tab = '', id = '' } = $props();
  let all = $state.raw(known(AT)?.value ?? null), trouble = $state(''), said = $state('');
  const t = w.connectors, jobs = jobsHere(() => all);
  // From a service at which somebody has signed in the browser comes back to the connector from which it went.
  // Whoever went there from the page My accounts comes back to that one, and it reads how it was.
  const mine = backFrom();
  $effect(() => { if (mine) untrack(() => go(to('me', 'accounts', mine.part), { replace: true })); });
  let back = $state(mine ? '' : cameBack()), documents = $state(mine ? '' : fromDocuments());
  const backTo = untrack(() => tab);
  $effect(() => { if (tab !== backTo) back = documents = ''; });
  let turn = 0;
  async function read() {
    const mine = ++turn, asked = Date.now();
    try { const got = await ask(AT); if (mine === turn) { all = got; keep(AT, got, asked); trouble = ''; } } catch (why) { if (mine === turn) trouble = why.message; }
  }
  /** Something was changed in the sheet: the lines say it too. */
  const again = async () => { await read(); jobs.read('setup'); jobs.read('voice'); };
  $effect(() => { untrack(read); });
  $effect(() => onBack(read));
  $effect(() => { void tab; void id; untrack(() => { said = ''; }); });

  /** What was done, for who does not see it: after the page has gone where it leads. */
  const tells = async (words) => { await tick(); said = words; };
  const shut = () => go(to('connectors')), change = $derived(!!all?.may_change && !isPast());
  const one = $derived(tab && !['job', 'add', 'own', EMBEDDED].includes(tab) ? all?.connectors.find((c) => c.id === tab) : null);
  // What nobody has set up yet takes no line of its own, and what is built in leads nowhere.
  const there = $derived(jobs.lines.filter((l) => l.set)), notYet = $derived(jobs.lines.filter((l) => !l.set)), job = $derived(tab === 'job' ? jobs.lines.find((l) => l.id === id) : null);
  const may = $derived(change || (!!all?.may_account && !isPast()));
  // Whoever comes back from a Git server and not to where they were: what it has said stands with the accounts there.
  $effect(() => {
    if (mine || tab || !all || !new URL(location.href).searchParams.has('git')) return;
    const codes = all.connectors.filter((c) => c.gives.some((g) => g.kind === 'code')), c = codes.find((c) => c.accounts.length) ?? codes[0];
    if (c) go(to('connectors', c.id), { replace: true });
  });

  const side = $derived(!all ? '' : job ? job.name : tab === 'add' ? (id ? t.adding.of(t.kindOf(id)) : t.adding.title) : tab === 'own' ? t.own.title : tab === EMBEDDED ? jobs.setup?.git.accounts.find((a) => a.id === EMBEDDED)?.name : one?.name);
</script>

{#snippet actions()}{#if may}<Button sun sign="plus" href={to('connectors', 'add')}>{t.add}</Button>{/if}{/snippet}

<Page title={t.title} {actions} data-testid="connectors">
  {#if isPast()}<p class="soft">{t.now}</p>{/if}
  {#if (back || documents) && !backTo}<p class="bad" role="alert">{w.there.came.again}</p>{/if}
  {#if all && jobs.settled}
    {#each all.problems ?? [] as problem (problem)}<p class="bad" role="alert">{problem}</p>{/each}
    {#each all.proposed ?? [] as p (p.sum)}
      <div class="waits"><p><b>{p.name}</b> <span>{t.own.proposedBy(p.by)}</span></p><Button full href={to('connectors', 'own', p.sum)}>{t.own.look}</Button></div>
    {/each}
    <ul role="list" aria-label={t.lines} data-testid="jobs">
      {#each there as l (l.id)}
        <li data-job={l.id} class:open={job === l}>
          <Icon name={l.sign} size={20} />
          <h2>{l.name}</h2>
          <p><b>{l.now}</b>{#if l.n}<span>{t.accounts(l.n)}</span>{/if}{#if l.bad}<span class="wrong">{l.bad}</span>{/if}{#if l.all}<span>{t.everywhere}</span>{/if}</p>
          <Button quiet href={to('connectors', 'job', l.id)} label={may ? t.changeOf(l.name) : t.lookOf(l.name)} aria-current={job === l ? 'true' : undefined}>{may ? t.change : t.look}</Button>
        </li>
      {/each}
    </ul>
    {#if notYet.length}
      <p class="not-yet" data-testid="not-yet"><b>{t.notYet}</b> {#each notYet as l (l.id)}<Button quiet href={to('connectors', 'job', l.id)} aria-current={job === l ? 'true' : undefined}>{l.name}</Button>{/each}</p>
    {/if}
  {:else if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else}<Waiting what={t.the} rows={8} />{/if}
  <div class="heard" role="status">{said}</div>

  <Side open={!!side} title={side} kicker={one ? t.one : ''} onclose={shut}>
    {#if job}{#key job.id}<Job {job} {all} {jobs} {may} {change} onread={again} />{/key}
    {:else if tab === 'add'}<AddConnector {all} kind={id} />
    {:else if tab === 'own'}{#key id}<Own proposal={id} asking={all?.asks} onread={again} onadded={(which, words) => { go(to('connectors', which), { replace: true }); tells(words); }} onrefused={(words) => { shut(); tells(words); }} />{/key}
    {:else if tab === EMBEDDED}<SetupGit only={{ kinds: [EMBEDDED], others: [] }} onchange={() => jobs.read('setup')} />
    {:else if one}{#key one.id}<Connector c={one} others={all.connectors.filter((c) => c.id !== one.id).flatMap((c) => c.accounts.filter((a) => a.kept === 'git').map((a) => a.id))} may={change} keeps={all.may_account && !isPast()} came={back} {documents} onread={again} onsaid={tells} ongone={async (words) => { await again(); shut(); tells(words); }} />{/key}{/if}
  </Side>
</Page>

<style>
  ul, .not-yet { --row: var(--size-hand); } /* how high a line is */
  ul { container: jobs / inline-size; margin: 0; padding: 0; list-style: none; }
  li { position: relative; display: grid; grid-template-columns: 20px 9.5rem minmax(0, 1fr) auto; align-items: center; column-gap: var(--s3); min-height: var(--row); padding-inline: var(--s2); box-shadow: inset 0 -1px 0 var(--line); }
  li > :global(svg) { color: var(--sea); }
  h2 { font-size: 1rem; font-weight: var(--w-strong); }
  p { min-width: 0; }
  li p { display: flex; align-items: baseline; gap: var(--s3); white-space: nowrap; }
  li p > * { overflow: hidden; text-overflow: ellipsis; }
  li b { flex: 0 1 auto; font-weight: var(--w-text); }
  li span { flex: none; color: var(--soft); font-size: var(--small); }
  li .wrong { flex: 0 9 auto; min-width: 5rem; } /* who does it is read first */
  .wrong, .bad { color: var(--red); font-weight: var(--w-strong); }
  /* The whole line opens it. */
  li > :global(a) { margin-block: -6px; } /* it stays as high as a finger needs, and the line need not be */
  li > :global(a)::after { content: ''; position: absolute; inset: 0; }
  li > :global(a:focus-visible) { outline: none; }
  li > :global(a:focus-visible)::after { outline: var(--size-ring) solid var(--ink); outline-offset: -3px; }
  @media (hover: hover) { li:has(> :global(a)):hover { background: var(--tint); } }
  li.open { background: var(--tint); box-shadow: inset 4px 0 0 var(--ink), inset 0 -1px 0 var(--line); }
  .not-yet { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--s4); min-height: var(--row); padding-inline: var(--s2); color: var(--soft); }
  .not-yet b { font-weight: var(--w-strong); }
  .not-yet > :global(a) { margin-block: calc((var(--row) - var(--size-tap)) / 2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .bad { margin-bottom: var(--s3); overflow-wrap: anywhere; }
  .waits { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s2) var(--s4); margin-bottom: var(--s4); padding: var(--s3) var(--s4); border-radius: var(--round); background: var(--tint); }
  .waits span { color: var(--soft); }
  /* Two rows each where one has no room, as on a phone. */
  @container jobs (max-width: 559px) {
    li { grid-template-columns: 20px minmax(0, 1fr) auto; row-gap: 0; padding-block: var(--s1); padding-inline: 0; }
    li.open { padding-inline-start: var(--s2); }
    li > :global(svg) { grid-row: 1 / span 2; }
    h2 { grid-column: 2; grid-row: 1; }
    li p { grid-column: 2; grid-row: 2; }
    li > :global(a) { grid-column: 3; grid-row: 1 / span 2; }
  }
  @media (max-width: 719px) { .not-yet { padding-inline: 0; } }
  @media (pointer: fine) and (min-width: 720px) { ul, .not-yet { --row: 32px; } } /* so all of them stand on one screen */
</style>
