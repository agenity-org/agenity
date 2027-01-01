<!--
  Comes: what comes out of all that is given to a user, an address or a group: for each right, where they have it. The daemon works it out the same way
  as it decides about each call. And where a user is signed in.

    all        as the daemon says it (GET /api/v1/access)
    kind, who  whose it is
-->
<script>
  import { untrack } from 'svelte';
  import ProjectMark from '../../parts/ProjectMark.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { projectName } from '../../lib/project.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import { clockOf } from '../team/times.js';
  import { hasAll } from './given.js';
  let { all, kind, who } = $props();
  const t = w.users, FEW = 2, id = $props.id();
  let has = $state.raw(null), trouble = $state(''), turn = 0;
  async function read() {
    const mine = ++turn;
    try { const got = await ask(`/access/of?${new URLSearchParams({ kind, who })}`); if (mine === turn) { has = got; trouble = ''; } } catch (why) { if (mine === turn) trouble = why.message; }
  }
  // Again when something of it is another one now, and not each time the page looks.
  const sign = $derived(JSON.stringify([kind, who, hasAll(all, kind, who).map(({ id, role }) => [id, role]), all.roles.map((role) => role.can), all.projects.length]));
  $effect(() => { void sign; untrack(read); });

  const rows = $derived(!has ? [] : all.permissions.map(({ id, here }) => {
    const where = has.projects.filter((one) => one.can.includes(id)).map((one) => one.name);
    return { id, yes: here && has.can.includes(id), here, where, all: !has.others && where.length > 1 && where.length === all.projects.length };
  }));
</script>

<section aria-labelledby={id} data-testid="comes">
  <h3 {id}>{t.comes}</h3>
  {#if has}
    <dl>
      {#each rows as one (one.id)}
        <div>
          <dt title={t.rightWhy(one.id)}>{t.right(one.id)}</dt>
          <dd class:soft={!one.yes && !one.where.length}>
            {#if one.here}{one.yes ? t.yes : t.no}
            {:else if one.all}{t.everywhere}
            {:else if one.where.length}{#each one.where.slice(0, FEW) as name (name)}<span><ProjectMark {name} /> {projectName(name)}</span>{/each}{#if one.where.length > FEW}<span title={one.where.slice(FEW).map(projectName).join(', ')}>{t.andMore(one.where.length - FEW)}</span>{/if}
            {:else}{t.nowhere}{/if}
          </dd>
        </div>
      {/each}
    </dl>
    {#if has.others}<p>{t.others(has.others)}</p>{/if}
  {:else if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else}<Waiting what={t.the} rows={4} />{/if}
</section>

{#if has?.devices}
  <section aria-labelledby="{id}-devices" data-testid="devices">
    <h3 id="{id}-devices">{t.devices}</h3>
    {#if has.devices.length}
      <Rows label={t.devices}>{#each has.devices as one, i (i)}<Row title={one.what || (one.phone ? t.phone : t.device)} more={[t.since(clockOf(one.since)), one.seen && t.lastHere(clockOf(one.seen))].filter(Boolean).join(' · ')} />{/each}</Rows>
    {:else}<p>{t.never}</p>{/if}
  </section>
{/if}

<style>
  h3 { margin: 0 0 var(--s1); font-size: 1.0625rem; }
  dl { margin: 0; }
  dl div { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); min-height: 40px; border-block-end: 1px solid var(--line); }
  dd { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 0 var(--s3); min-width: 0; margin: 0; text-align: end; overflow-wrap: anywhere; }
  dd span { display: inline-flex; align-items: center; gap: 6px; }
  .soft, p { color: var(--soft); font-size: var(--small); }
  p { margin: var(--s2) 0 0; }
</style>
