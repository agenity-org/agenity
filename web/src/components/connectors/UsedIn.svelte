<!--
  UsedIn: the row of a connector that says where it is used (docs/adr/0086), every project or the chosen ones. Below it stands whether a
  person is asked before a tool changes something, which is set at the limits, and where they are each tool that goes without a question, with the way back, and what each service that hears of things has heard. They stand in the Rows
  of the sheet.

    c         the connector
    may       who looks may change this Agenity
    onread    the page reads the connectors again
    onsaid    (words) what was done
-->
<script>
  import Button from '../../parts/Button.svelte';
  import Row from '../../parts/Row.svelte';
  import Switch from '../../parts/Switch.svelte';
  import { oneAt } from '../../lib/connectors.js';
  import { to } from '../../lib/here.svelte.js';
  import { project, projectName } from '../../lib/project.svelte.js';
  import { ask as call } from '../../lib/setup.js';
  import { clockOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  let { c, may = false, onread = () => {}, onsaid = () => {} } = $props();
  const t = w.connectors.usedIn, h = t.hears;
  const what = $derived(['tools', 'events'].filter((kind) => c.gives.some((g) => g.kind === kind)).map((kind) => t.what[kind]).join(' '));
  const is = $derived(c.used), all = $derived([...new Set([...project.all, ...is.in])].sort((a, b) => projectName(a).localeCompare(projectName(b))));
  const names = $derived([...is.in.map(projectName), is.others && t.others(is.others)].filter(Boolean).join(', '));
  let busy = $state(''), no = $state('');

  async function does(what, it, words) {
    busy = what; no = '';
    try { await it(); onsaid(words); } catch (why) { no = why.message; }
    await onread();
    busy = '';
  }
  const everywhere = (on) => does('every', () => call(oneAt(c.id), 'PUT', { everywhere: true, on }), w.connectors.saved);
  async function inOne(box, name) {
    await does(name, () => call(oneAt(c.id), 'PUT', { project: name, on: box.checked }), w.connectors.saved);
    box.checked = c.used.in.includes(name); // how it is, also when it was not taken
  }
  const sends = () => does('sends', () => call(oneAt(c.id, 'tell-again'), 'POST', {}), h.sent);
  const stands = (one) => [one.last ? h.last(clockOf(one.last)) : !one.waits && !one.aside && h.none, one.waits && (one.off ? h.rests(one.waits) : one.fault && h.waits(one.waits, clockOf(one.next))), one.aside && h.aside(one.aside), one.fault && h.fault(one.fault)].filter(Boolean).join(' ');
  const again = (y) => does(y.server + y.tool + y.project, () => call(oneAt(c.id, 'ask-again'), 'POST', { project: y.project, server: y.server, tool: y.tool }), t.asksNow(y.tool, projectName(y.project)));
</script>

<Row title={t.title} more={is.every ? (may ? what : t.every) : may ? (is.in.length + (is.others ?? 0) ? [what, is.others && t.and(is.others)].filter(Boolean).join(' ') : t.none) : names || t.none}>
  {#snippet tail()}{#if may}<Switch label={t.title} options={[{ id: true, label: t.all }, { id: false, label: t.some }]} value={!!is.every} disabled={!!busy} onchange={everywhere} />{/if}{/snippet}
  {#if may && !is.every && all.length}
    <div class="ticks" role="group" aria-label={t.title}>{#each all as name (name)}<label><input type="checkbox" checked={is.in.includes(name)} disabled={!!busy} onchange={(e) => inOne(e.currentTarget, name)} /> {projectName(name)}</label>{/each}</div>
  {/if}
  {#if no}<p class="bad" role="alert">{no}</p>{/if}
</Row>
{#if is.asks}
  <Row title={t.first.title} more={t.first[is.asks]}>
    {#snippet tail()}{#if may}<Button quiet href={to('rules', 'limits', 'tools-ask')} aria-label={`${t.first.change}: ${t.first.title}`}>{t.first.change}</Button>{/if}{/snippet}
  </Row>
{/if}
{#each is.hears ?? [] as one (one.name)}
  <Row title={is.hears.length > 1 ? h.of(one.name) : h.title} more={stands(one)}>
    {#snippet tail()}{#if may && one.fault}<Button quiet busy={busy === 'sends'} onclick={sends}>{h.again}</Button>{/if}{/snippet}
  </Row>
{/each}
{#each is.yeses as y (y.server + y.tool + y.project)}
  <Row title={t.allowed(y.tool, projectName(y.project))} more={t.since(y.by, clockOf(y.at))}>
    {#snippet tail()}{#if y.mine}<Button quiet busy={busy === y.server + y.tool + y.project} aria-label={t.asksOf(y.tool, projectName(y.project))} onclick={() => again(y)}>{t.asks}</Button>{/if}{/snippet}
  </Row>
{/each}

<style>
  .ticks { display: flex; flex-wrap: wrap; gap: 0 var(--s4); }
  label { display: flex; align-items: center; gap: var(--s2); min-height: var(--size-tap); cursor: pointer; overflow-wrap: anywhere; }
  input { flex: none; width: 22px; height: 22px; margin: 0; accent-color: var(--sun); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
</style>
