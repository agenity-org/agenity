<!-- Storage: how much of what was done is kept, where it lies, and how long (GET /api/v1/records/storage). Measured, not guessed. -->
<script>
  import Icon from '../Icon.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { ask } from '../../lib/setup.js';
  import { size as screen } from '../../lib/size.svelte.js';
  import { say, w } from '../../words/index.js';
  import { lang } from '../../words/lang.js';
  const t = w.records.lies;

  let opened = $state(''); // on a phone what one says is one line until it is opened
  let is = $state.raw(null), trouble = $state(''), missing = $state(false);
  async function read() { try { is = await ask('/records/storage'); trouble = ''; } catch (why) { if (why.status === 403 || why.status === 404) missing = true; else trouble = why.message; } }
  $effect(() => { read(); });
  const size = (bytes) => { const [n, unit] = bytes >= 1e9 ? [bytes / 1e9, 'gigabyte'] : bytes >= 1e6 ? [bytes / 1e6, 'megabyte'] : [bytes / 1e3, 'kilobyte']; return new Intl.NumberFormat(lang, { style: 'unit', unit, maximumFractionDigits: n < 10 ? 1 : 0 }).format(n); };
</script>

{#if missing}<Empty title={t.notYours}>{t.notYoursWhy}</Empty>
{:else if trouble}<Trouble title={t.not} why={trouble} onagain={read} />
{:else if !is}<Waiting what={t.the} rows={3} />
{:else}
  <Rows label={w.records.tabs.storage}>
    {#each [['steps', 'agents', is.agents, is.steps_bytes], ['raw', 'text', is.raw, is.raw_bytes], ['acts', 'records', is.records, null]] as [id, sign, n, bytes] (id)}
      {@const shows = opened === id}
      <Row title={t[id].title} more={`${t[id].where} ${t[id].stays}`} clip={screen.tight && !shows} onclick={screen.tight ? () => (opened = shows ? '' : id) : undefined} aria-expanded={screen.tight ? shows : undefined} data-lies={id}>
        {#snippet lead()}<Icon name={sign} size={24} />{/snippet}
        {#snippet tail()}<span class="size"><b>{bytes === null ? say(n) : size(bytes)}</b><small>{t[id].of(n, say(n))}</small></span>{/snippet}
      </Row>
    {/each}
  </Rows>
{/if}

<style>
  .size { display: grid; justify-items: end; white-space: nowrap; }
  b { font-weight: var(--w-head); }
  small { color: var(--soft); font-size: var(--tiny); }
</style>
