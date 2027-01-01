<!--
  Finished: the agents that are gone and what came by itself, the newest first (GET /api/v1/history). One finds them by project, person, kind, time and
  by words of what they did. The search stands in the address, so it can be sent.

    project   '' for all of them
    id        the one that is open
-->
<script>
  import { untrack } from 'svelte';
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Find from '../../parts/Find.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { here, sift, to } from '../../lib/here.svelte.js';
  import { live } from '../../lib/live.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { inOneLine } from '../../lib/home.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { say, w } from '../../words/index.js';
  import { idOf } from './team.svelte.js';
  import { clockOf, shortly, sinceOf } from './times.js';
  let { project = '', id = '' } = $props();
  const t = w.team, p = t.past, PAGE = 50, SIGN = { agent: 'agents', scheduled: 'calendar', event: 'event', call: 'plug' };

  let all = $state.raw(null), next = $state(''), people = $state.raw([]), trouble = $state(''), busy = $state(false), turn = 0, drawn = 0, of = '';
  const q = $derived(here.asks.q ?? ''), person = $derived(here.asks.who ?? ''), kind = $derived(here.asks.kind ?? ''), since = $derived(here.asks.since ?? '');
  const sifted = $derived(!!(q || person || kind || since)), question = $derived(JSON.stringify([project, q, person, kind, since]));
  function asks(before = '') {
    const from = sinceOf(since), is = new URLSearchParams({ limit: PAGE });
    if (project) is.set('team', project);
    if (q) is.set('q', q);
    if (person) is.set('person', person);
    if (kind) is.set('kind', kind === 'agents' ? 'agent' : 'scheduled,event,call');
    if (from) is.set('since', from.toISOString());
    if (before) is.set('before', before);
    return `/history?${is}`;
  }
  async function read() {
    const mine = ++turn, asked = question;
    try {
      const got = await ask(asks());
      if (asked !== question || mine < drawn) return;
      // Somebody came or went: the earlier ones that one has opened stay.
      const end = got.agents.at(-1)?.ended, before = of === asked && end && all.length > got.agents.length ? all.filter((a) => a.ended < end) : [];
      all = [...got.agents, ...before]; if (!before.length) next = got.next ?? '';
      drawn = mine; of = asked; trouble = '';
      if (got.people) people = got.people;
    } catch (why) { if (asked === question && mine === turn) trouble = why.message; }
  }
  async function more() {
    if (busy) return;
    busy = true;
    const asked = question;
    try { const got = await ask(asks(next)); if (asked === question) { all = [...all, ...got.agents.filter((a) => !all.some((b) => b.id === a.id))]; next = got.next ?? ''; trouble = ''; } } catch (why) { if (asked === question) trouble = why.message; }
    busy = false;
  }
  $effect(() => { project; q; person; kind; since; goes; untrack(read); }); // and again when somebody came or went
  const goes = $derived(live.shown.filter((s) => !s.exited).map(idOf).sort().join(' '));

  const lists = $derived([
    ...(people.length > 1 ? [{ label: p.person, value: person, options: [{ id: '', label: p.everybody }, ...people.map((x) => ({ id: x.id, label: x.me ? p.me : x.name }))], onchange: (is) => sift({ who: is }) }] : []),
    { label: p.kind, value: kind, options: [{ id: '', label: p.all }, { id: 'agents', label: p.agents }, { id: 'auto', label: p.auto }], onchange: (is) => sift({ kind: is }) },
    { label: p.since, value: since, options: [{ id: '', label: p.sinces.all }, ...['day', 'week', 'month'].map((x) => ({ id: x, label: p.sinces[x] }))], onchange: (is) => sift({ since: is }) },
  ]);
  const saysOf = (a) => [
    clockOf(a.ended), [a.program_name, a.model].filter(Boolean).join(' '), project ? '' : a.team ? projectName(a.team) : '', a.tickets.slice(0, 3).map((x) => w.home.ticket(x.number)).join(', '),
    a.by, a.steps ? p.steps(a.steps, say(a.steps)) : '', a.tokens ? p.tokens(shortly(a.tokens)) : '',
  ].filter(Boolean).join(' · ');
</script>

<Find label={p.find} value={q} onfind={(text) => sift({ q: text })} {lists} />
{#if trouble && !all}<Trouble title={p.not} why={trouble} onagain={read} />
{:else if !all}<Waiting what={p.the} rows={6} />
{:else if all.length}
  <Rows label={p.list} data-testid="finished">
    {#each all as a (a.id)}
      <Row title={a.name} says={inOneLine(a.says || a.first || '')} more={saysOf(a)} href={to('team', 'finished', a.id)} current={a.id === id} data-agent={a.id}>
        {#snippet lead()}<Icon name={SIGN[a.kind] ?? 'agents'} size={24} />{/snippet}
        {#snippet tail()}<span class="how" class:wrong={a.how === 'failed'}>{t.how[a.how] ?? t.how.ended}</span>{/snippet}
      </Row>
    {/each}
  </Rows>
  {#if trouble}<p class="trouble" role="alert">{trouble}</p>{/if}
  {#if next}<div class="more"><Button {busy} onclick={more}>{p.more}</Button></div>{/if}
{:else}<Empty title={sifted ? p.noneFound : p.none}>{sifted ? '' : p.noneWhy}</Empty>{/if}

<style>
  .how { color: var(--soft); font-size: var(--small); white-space: nowrap; }
  .wrong, .trouble { color: var(--red); font-weight: var(--w-strong); }
  .more { margin-block-start: var(--s3); }
</style>
