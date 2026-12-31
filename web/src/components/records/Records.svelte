<!--
  Records (docs/adr/0069): who did what, and when, people and agents in one log (GET /api/v1/records), with a search, three lists and a table to take
  away; and where all of this lies. What a person may not see is not in it.

    project   '' for all of them
    tab       audit, storage
-->
<script>
  import { untrack } from 'svelte';
  import Icon from '../Icon.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Find from '../../parts/Find.svelte';
  import Page from '../../parts/Page.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { here, sift, to } from '../../lib/here.svelte.js';
  import { projectName } from '../../lib/project.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { ticketLink } from '../../frame/does.svelte.js';
  import { take } from '../team/file.js';
  import { clockOf, sinceOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  import Storage from './Storage.svelte';
  let { project = '', tab = 'audit' } = $props();
  const t = w.records, PAGE = 100;

  let all = $state.raw(null), next = $state(''), people = $state.raw([]), trouble = $state(''), busy = $state(false), turn = 0;
  const q = $derived(here.asks.q ?? ''), who = $derived(here.asks.who ?? ''), kind = $derived(here.asks.kind ?? ''), since = $derived(here.asks.since ?? '');
  const sifted = $derived(!!(q || who || kind || since)), several = $derived(people.length > 1);
  function asks(before = '', limit = PAGE) {
    const from = sinceOf(since), is = new URLSearchParams({ ...(limit && { limit }) });
    if (project) is.set('team', project);
    if (q) is.set('q', q);
    if (who) is.set('who', who);
    if (kind) is.set('kind', kind);
    if (from) is.set('since', from.toISOString());
    if (before) is.set('before', before);
    return is.size ? `?${is}` : '';
  }
  async function read() {
    const mine = ++turn;
    try {
      const got = await ask(`/records${asks()}`);
      if (mine !== turn) return;
      all = got.records; next = got.next ?? ''; trouble = '';
      if (got.people) people = got.people;
    } catch (why) { if (mine === turn) trouble = why.message; }
  }
  async function more() {
    if (busy) return;
    busy = true;
    const mine = turn;
    try { const got = await ask(`/records${asks(next)}`); if (mine === turn) { all = [...all, ...got.records]; next = got.next ?? ''; trouble = ''; } } catch (why) { if (mine === turn) trouble = why.message; }
    busy = false;
  }
  $effect(() => { project; q; who; kind; since; if (tab === 'audit') untrack(read); });

  const lists = $derived([
    { label: t.who, value: who, options: [{ id: '', label: t.everybody }, { id: 'people', label: several ? t.people : t.you }, ...(several ? people.map((x) => ({ id: `person:${x.id}`, label: x.me ? t.me : x.name })) : []), { id: 'agents', label: t.agents }], onchange: (is) => sift({ who: is }) },
    { label: t.what, value: kind, options: [{ id: '', label: t.everything }, ...Object.entries(t.kinds).map(([id, label]) => ({ id, label }))], onchange: (is) => sift({ kind: is }) },
    { label: t.since, value: since, options: [{ id: '', label: t.sinces.all }, ...['day', 'week', 'month'].map((id) => ({ id, label: t.sinces[id] }))], onchange: (is) => sift({ since: is }) },
  ]);
  const nameOf = (r) => (r.me ? t.you : r.side === 'agent' ? calledOf(r.who, true) || r.who : r.side === 'agenity' ? t.itself : r.who || t.somebody);
  const saysOf = (r) => [clockOf(r.at), r.side === 'agenity' ? t.itself : '', r.about, project ? '' : r.team ? projectName(r.team) : ''].filter(Boolean).join(' · ');
  // A record of an agent leads to what it did, one of a ticket to the ticket.
  const leads = (r) => (r.agent ? { href: to('team', 'finished', r.agent) } : r.ticket && r.team ? ticketLink({ number: r.ticket, title: r.about }, r.team) : {});

  let wrong = $state(''), takes = $state(false);
  async function out() { takes = true; wrong = ''; const got = await take(`/records/export${asks('', 0)}`, 'agenity-records.csv'); takes = false; wrong = got.trouble ? `${t.outFailed}: ${got.trouble}` : ''; }
</script>

{#snippet actions()}{#if tab === 'audit' && all?.length}<Button busy={takes} onclick={out}>{t.out}</Button>{/if}{/snippet}

<Page title={t.title} why={t.whys[tab] ?? t.why} tabs={Object.entries(t.tabs).map(([id, label]) => ({ id, label, href: to('records', id) }))} {tab} {actions} data-testid="records">
  {#if tab === 'storage'}<Storage />
  {:else}
    {#if wrong}<p class="trouble" role="alert">{wrong}</p>{/if}
    <div class="find"><Find label={t.find} value={q} onfind={(text) => sift({ q: text })} {lists} /></div>
    {#if trouble && !all}<Trouble title={t.failed} why={trouble} onagain={read} />
    {:else if !all}<Waiting what={t.the} rows={8} />
    {:else if all.length}
      <Rows label={t.title}>
        {#each all as r (r.id)}
          <Row title={t.line(nameOf(r), r.does, r.me)} more={saysOf(r)} {...leads(r)} data-side={r.side}>
            {#snippet lead()}<Icon name={r.side === 'person' ? 'person' : r.side === 'agent' ? 'agents' : 'records'} size={24} />{/snippet}
          </Row>
        {/each}
      </Rows>
      {#if trouble}<p class="trouble" role="alert">{trouble}</p>{/if}
      {#if next}<div class="more"><Button {busy} onclick={more}>{t.more}</Button></div>{/if}
    {:else}<Empty title={sifted ? t.noneFound : t.none}>{sifted ? '' : t.noneWhy}</Empty>{/if}
  {/if}
</Page>

<style>
  .find { margin-block-end: var(--s3); }
  .trouble { color: var(--red); font-weight: var(--w-strong); }
  .more { margin-block-start: var(--s3); }
</style>
