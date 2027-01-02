<!--
  Choose: a folder of what is somebody's own at a place of documents, a library of a site there or a folder in it, or what lies at a connected
  service, for a project (docs/adr/0050, 0086). All that is somebody's own cannot be taken at once: what is theirs alone would come along.

    team       the project
    of         the connection
    onchosen   (title) it was taken
    onclose
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Field from '../../parts/Field.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { ask } from '../../lib/setup.js';
  import { isGiven, lies } from '../../lib/sources.js';
  import { say, w } from '../../words/index.js';

  let { team, of, onchosen = () => {}, onclose = () => {} } = $props();
  const t = w.sources;
  const at = $derived(`/sources/${encodeURIComponent(of.id)}`);
  const why = (e) => t.why[e.answer?.state]?.(lies(of)) || e.message;
  const get = (path, asked) => ask(`${path}?${new URLSearchParams(asked)}`, 'GET', undefined, { waits: false });

  let way = $state([]); // the library, and the folders into which the person has gone
  let drives = $state(null), theirs = $state(null), folders = $state(null); // null: on its way
  let trouble = $state(''), refused = $state(''), site = $state(''), searches = $state(false), takes = $state(false);
  const here = $derived(way.at(-1));

  async function start() {
    trouble = '';
    try {
      drives = (await get(`${at}/drives`, {})).drives || [];
      if (!of.sites && drives.length === 1) await go([drives[0]]);
    } catch (e) { trouble = why(e); }
  }
  let turn = 0;
  async function go(to) {
    const mine = ++turn;
    way = to; folders = null; trouble = refused = '';
    if (!to.length) return;
    try {
      const all = (await get(`${at}/folders`, { drive: to[0].id, in: to.length > 1 ? to.at(-1).id : '' })).folders || [];
      if (mine === turn) folders = all;
    } catch (e) { if (mine === turn) trouble = why(e); }
  }
  async function find(e) {
    e.preventDefault();
    searches = true; refused = ''; theirs = null;
    try { theirs = (await get(`${at}/drives`, { site: site.trim() })).drives || []; } catch (e) { refused = why(e); }
    searches = false;
  }
  async function take() {
    takes = true; refused = '';
    const { title } = here;
    try {
      await ask(`${at}/places`, 'POST', { team, drive: way[0].id, folder: way.length > 1 ? here.id : '', title, url: here.url || '' });
      onchosen(title);
    } catch (e) { refused = why(e); }
    takes = false;
  }
  start();
  const canTake = $derived(way.length > 1 || (way.length === 1 && !way[0].own));
  const back = $derived(way.length > 1 ? way.slice(0, -1) : of.sites ? [] : null);
</script>

{#snippet takesIt()}<Button full busy={takes} onclick={take}>{way.length > 1 ? t.take(here.title) : t.takeAll(here.title)}</Button>{/snippet}

<Sheet title={here ? here.title : t.chooseTitle} kicker={here ? [...(isGiven(of) ? [] : [of.account]), ...way.slice(0, -1).map((f) => f.title)].join(' / ') : of.account} actions={canTake && !trouble ? takesIt : undefined} {onclose} data-testid="source-choose">
  {#if back}<p class="back"><Button sign="back" onclick={() => go(back)}>{back.length ? t.back(back.at(-1).title) : t.backAll}</Button></p>{/if}
  {#if trouble}<Trouble title={t.notShown} why={trouble} onagain={() => (way.length ? go(way) : start())} />
  {:else if !way.length && !drives}<Waiting what={t.chooseFrom} rows={3} />
  {:else if !way.length}
    <h3>{t.drives}</h3>
    <Rows>{#each drives as d (d.id)}<Row title={d.title} more={d.own ? t.isOwn : ''} onclick={() => go([d])} />{/each}</Rows>
    {#if of.sites}
      <form onsubmit={find}>
        <Field label={t.site} why={t.siteWhy} trouble={refused}><input type="url" bind:value={site} required autocomplete="off" placeholder="https://" /></Field>
        <p class="find"><Button type="submit" busy={searches}>{t.siteShow}</Button></p>
      </form>
      <div aria-live="polite">
        {#if theirs?.length}<Rows>{#each theirs as d (d.id)}<Row title={d.title} onclick={() => go([d])} />{/each}</Rows>
        {:else if theirs}<Empty title={t.siteNone}>{t.siteNoneWhy}</Empty>{/if}
      </div>
    {/if}
  {:else}
    <p class="soft">{t.says}</p>
    <p class="soft">{!canTake ? t.chooseHow : folders?.length ? t.chooseThis : t.chooseEnd}</p>
    {#if !folders}<Waiting what={t.chooseFrom} rows={4} />
    {:else if folders.length}<Rows label={t.folders}>{#each folders as f (f.id)}<Row title={f.title} more={f.holds < 0 ? '' : t.inFolder(f.holds, say(f.holds))} onclick={() => go([...way, f])} />{/each}</Rows>
    {/if}
    {#if refused}<p class="bad" role="alert">{refused}</p>{/if}
  {/if}
</Sheet>

<style>
  h3 { margin-bottom: var(--s2); font-size: 1rem; }
  form { margin-top: var(--s4); }
  .find, .back { margin: var(--s3) 0; }
  .back { margin-top: 0; }
  .soft { margin-bottom: var(--s2); color: var(--soft); font-size: var(--small); }
  .bad { margin-top: var(--s3); color: var(--red); font-weight: var(--w-strong); }
</style>
