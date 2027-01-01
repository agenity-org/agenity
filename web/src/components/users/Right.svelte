<!--
  Right: one thing that is given: which role, where, until when. Each of the three is a list of the browser itself, and what is chosen holds at once.

    all       as the daemon says it (GET /api/v1/access)
    is        { role, scope, project, until }
    onpick    (next) gives whether it was taken: else the list shows again what holds
    onremove
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import { projectName } from '../../lib/project.svelte.js';
  import { w } from '../../words/index.js';
  import { dayOf, endOf, giveIn, givesAll, saysRight } from './given.js';
  let { all, is, onpick, onremove, ...rest } = $props();
  const t = w.users, ALL = '*', NOW = 'now', OTHER = 'other';
  const where = $derived(is.scope === 'all' ? ALL : is.project), projects = $derived([...new Set([...giveIn(all), ...(is.project ? [is.project] : [])])].sort((a, b) => a.localeCompare(b)));
  const end = $derived(is.until ? NOW : '');
  let picks = $state(false); // another day is being picked
  const today = () => new Date().toLocaleDateString('sv'); // as the field of the browser writes it
  const now = () => ({ role: is.role, scope: is.scope, project: is.project, until: is.until });

  async function pick(e, was, next) {
    const list = e.currentTarget;
    if (!await onpick({ ...now(), ...next }, list.dataset.n)) list.value = was;
    else if (list.dataset.n === 'until') { await tick(); list.value = end; } // "For a week" is a day now
  }
  const ends = (e) => {
    const value = e.currentTarget.value;
    if (value === OTHER) { picks = true; return; }
    picks = false;
    if (value !== NOW) pick(e, end, { until: value ? endOf(+value) : '' });
  };
</script>

<div class="right" {...rest}>
  <select data-n="role" aria-label={t.whichRole} value={is.role} onchange={(e) => pick(e, is.role, { role: e.currentTarget.value })}>
    {#each all.roles as role (role.id)}<option value={role.id}>{t.role(role)}</option>{/each}
  </select>
  <select data-n="where" aria-label={t.where} value={where} onchange={(e) => { const to = e.currentTarget.value; pick(e, where, to === ALL ? { scope: 'all', project: '' } : { scope: 'project', project: to }); }}>
    {#if givesAll(all) || where === ALL}<option value={ALL}>{t.all}</option>{/if}
    {#each projects as name (name)}<option value={name}>{projectName(name)}</option>{/each}
  </select>
  <select data-n="until" aria-label={t.untilWhen} value={picks ? OTHER : end} onchange={ends}>
    <option value="">{t.noEnd}</option>
    {#if is.until}<option value={NOW}>{t.until(dayOf(is.until))}</option>{/if}
    {#each Object.entries(t.ends) as [days, label] (days)}<option value={days}>{label}</option>{/each}
    <option value={OTHER}>{t.otherDay}</option>
  </select>
  <Button sign="close" label={t.take(saysRight(all, is))} onclick={onremove} />
  {#if picks}
    <!-- svelte-ignore a11y_autofocus -->
    <input type="date" autofocus aria-label={t.lastDay} min={today()} onchange={(e) => { if (!e.currentTarget.value) return; picks = false; onpick({ ...now(), until: endOf(e.currentTarget.value) }, 'until'); }} />
  {/if}
</div>

<style>
  .right { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.25fr) minmax(0, 1.1fr) var(--size-tap); align-items: center; gap: var(--s2); }
  select, input { box-sizing: border-box; width: 100%; min-width: 0; min-height: var(--size-tap); padding: 0 var(--s2); border: 1px solid var(--edge); border-radius: var(--round-s); background: var(--ground); color: var(--ink); font-size: max(1rem, 16px); text-overflow: ellipsis; }
  select { cursor: pointer; }
  input { grid-column: 2 / 4; }
  :is(select, input):focus-visible { outline: var(--size-ring) solid var(--ink); outline-offset: 0; }
  @container rights (max-width: 26rem) {
    .right { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) var(--size-tap); padding-block-end: var(--s2); }
    .right > :nth-child(3) { grid-column: 1 / 3; grid-row: 2; }
    .right > :global(.button) { grid-column: 3; grid-row: 1; }
    input { grid-column: 1 / 3; }
  }
</style>
