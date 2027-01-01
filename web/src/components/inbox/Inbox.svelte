<!--
  Inbox: what only this person can answer, decide or do, what they have asked, and what is over (docs/adr/0065). The daemon has sorted and
  counted it. One thing of it opens beside the list, on a phone over it, and what one has just answered stays in its place until one leaves it.

    project   '' for all of them
    tab       open, asked or done
    id        the one that is open
    onopen    (number, project)   the sheet of a ticket
-->
<script>
  import { untrack } from 'svelte';
  import { offers } from '../../lib/filter.svelte.js';
  import { here, go, sift, to } from '../../lib/here.svelte.js';
  import { inbox } from '../../lib/chats.svelte.js';
  import { listAt, watchInbox } from '../../lib/inbox.svelte.js';
  import { cameAt } from '../../lib/kept.svelte.js';
  import { ask } from '../../lib/setup.js';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Page from '../../parts/Page.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { w } from '../../words/index.js';
  import Kept from '../home/Kept.svelte';
  import How from './How.svelte';
  import InRow from './InRow.svelte';
  import Item from './Item.svelte';

  let { project = '', tab: asked = '', id = '', onopen = () => {} } = $props();
  const t = w.inbox, SHOWS = ['open', 'asked', 'done'], GROUPS = ['waits', 'time', 'read', 'later'];
  const tab = $derived(SHOWS.includes(asked) ? asked : 'open');
  const kind = $derived(tab !== 'asked' && Object.hasOwn(t.kinds, here.asks.kind ?? '') ? here.asks.kind : '');
  const path = $derived(listAt({ show: tab, project, kind }));
  let how = $state(false);

  let got = $state.raw(null), trouble = $state(''), watch = null;
  let older = $state.raw([]), ends = $state(false), reads = $state(false), noOlder = $state(''); // of what is done or asked, page by page
  $effect(() => {
    const at = path;
    got = null; trouble = ''; older = []; ends = false; noOlder = '';
    untrack(() => { watch = watchInbox(at, (is, no) => { if (is) got = is; trouble = no?.message ?? ''; }); });
    return () => watch.end();
  });

  // The one that is open was in this list a moment ago, and is answered or read now: it stays where it was.
  let stays = $state.raw(null); // { row, after }: the ID of the one before it
  const rows = $derived.by(() => {
    const all = [...(got?.items ?? []), ...older.filter((o) => !got?.items.some((i) => i.id === o.id))];
    if (!stays || stays.path !== path || all.some((i) => i.id === stays.row.id)) return all;
    const at = all.findIndex((i) => i.id === stays.after) + 1;
    return [...all.slice(0, at), { ...stays.row, over: true, unread: false }, ...all.slice(at)];
  });
  $effect(() => {
    const at = got?.items.findIndex((i) => i.id === id) ?? -1;
    if (at >= 0) stays = { path, row: got.items[at], after: got.items[at - 1]?.id };
    else if (stays && stays.row.id !== id) stays = null;
  });

  const counts = $derived(got?.counts ?? (project ? null : inbox()));
  // The bell counts all projects. Where nothing waits in the one that is chosen, the page says that something does in the others.
  const elsewhere = $derived(project && tab === 'open' && got && !rows.length ? inbox().open : 0);
  offers(() => (how || tab === 'asked' ? [] : [{ id: 'kind', label: t.kind, every: t.every, value: kind, options: Object.entries(t.kinds).map(([id, label]) => ({ id, label, count: (tab === 'open' && counts?.kinds[id]) || undefined })) }]));
  const tabs = $derived(SHOWS.map((s) => ({ id: s, label: t.tabs[s], href: to('inbox', s), count: s === 'done' ? undefined : counts?.[s] || undefined })));
  const groups = $derived(tab === 'open' ? GROUPS.map((g) => ({ id: g, name: t.groups[g], n: got?.groups?.[g] ?? 0, rows: rows.filter((i) => i.group === g) })).filter((g) => g.rows.length) : [{ id: tab, name: '', rows }]);
  const more = $derived(!ends && (older.length ? !ends : !!got?.more));
  async function next() {
    reads = true; noOlder = '';
    const last = rows.at(-1);
    try {
      const is = await ask(listAt({ show: tab, project, kind, before: (tab === 'done' && last.ended) || last.at }), 'GET', undefined, { waits: false });
      older = [...older, ...is.items];
      ends = !is.more;
    } catch (e) { noOlder = e.message; }
    reads = false;
  }
  const at = (one) => to('inbox', tab, one, kind ? { query: { kind } } : {});
  const row = $derived(rows.find((i) => i.id === id));
  const close = () => go(at(''));
</script>

{#snippet actions()}
  <Button quiet sign="question" onclick={() => { how = !how; }} aria-expanded={how}>{how ? t.how.close : t.how.ask}</Button>
{/snippet}

<Page title={how ? t.how.ask : t.title} tabs={how ? [] : tabs} {tab} {actions} data-testid="inbox">
  {#if how}<How />
  {:else}
  <div class="list">
    <AsOf of={path} at={cameAt(path)} />
    {#if trouble}<Trouble title={t.trouble} why={trouble} onagain={() => watch.again()} />{/if}
    {#if !got && !trouble}<Waiting what={t.what} rows={5} />
    {:else if got && !rows.length}
      {#if kind}<Empty title={t.noneOf}>{t.noneOfWhy}{#snippet action()}<Button onclick={() => sift({ kind: '' })}>{t.showAll}</Button>{/snippet}</Empty>
      {:else if elsewhere}<Empty title={t.noneIn(w.home.called(project))}>{t.elsewhere(elsewhere)}{#snippet action()}<Button href={to('inbox', '', '', { project: '' })}>{t.everywhere}</Button>{/snippet}</Empty>
      {:else}<Empty title={t.none[tab]}>{t.noneWhy[tab]}</Empty>{/if}
    {:else}
      {#each groups as g (g.id)}
        <section aria-labelledby={g.name ? `in-${g.id}` : undefined} aria-label={g.name ? undefined : t.tabs[tab]}>
          {#if g.name}<h2 id={`in-${g.id}`}>{g.name}{#if g.n}<small>{g.n}</small>{/if}</h2>{/if}
          <ul role="list">{#each g.rows as i (i.id)}<InRow {i} {tab} href={at(i.id)} current={i.id === id} named={!project} />{/each}</ul>
        </section>
      {/each}
      {#if noOlder}<Trouble title={t.trouble} why={noOlder} onagain={next} />{:else if more}<Button busy={reads} onclick={next}>{t.older}</Button>{/if}
    {/if}
    {#if tab === 'done' && got}<Kept onsent={() => watch.again()} />{/if}
  </div>
  {#if id}{#key id}<Item {id} {row} {onopen} onclose={close} onnews={() => watch.again()} />{/key}{/if}
  {/if}
</Page>

<style>
  .list { display: grid; grid-template-columns: minmax(0, 1fr); justify-items: start; gap: var(--s4); }
  .list > section { width: 100%; }
  h2 { display: flex; align-items: baseline; gap: var(--s2); margin-bottom: var(--s1); font-size: var(--name); }
  h2 small { font-size: var(--small); font-weight: var(--w-text); color: var(--soft); }
  ul { margin: 0; padding: 0; list-style: none; border-block-start: 1px solid var(--line); }
</style>
