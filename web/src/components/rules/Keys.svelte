<!--
  Keys (docs/adr/0059, 0080): the steps that get a key, in all projects or in one: what the key is called, which agents may ask for the step, and whether
  anybody is asked before it runs. A row opens its step, and there a person sets both. Who opens a step to more agents reads first what that means. The key
  itself nobody sees here.

    all       as the daemon says it (GET /api/v1/rules/keys)
    project   '' for all of them
    id        'new', or the step that is open: see keyOf
    past      the page shows an earlier moment: then nothing is changed
    onread    () read it again
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Field from '../../parts/Field.svelte';
  import Side from '../../parts/Side.svelte';
  import Icon from '../Icon.svelte';
  import { calledOf } from '../../lib/chats.svelte.js';
  import { go, to } from '../../lib/here.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { clockOf } from '../team/times.js';
  import { w } from '../../words/index.js';
  import KeyNew from './KeyNew.svelte';
  import KeyStep from './KeyStep.svelte';
  let { all, project = '', id = '', past = false, onread = () => {} } = $props();
  const t = w.rules, k = t.key, page = $props.id(), BAD = ['failed', 'stopped', 'unknown'];

  const keyOf = (one, offer = false) => [one.name, one.project || one.repo, ...(offer ? ['proposed'] : [])].join('@');
  const offer = $derived(all.proposals.find((one) => keyOf(one, true) === id)), open = $derived(offer ?? all.steps.find((one) => keyOf(one) === id));
  const closes = () => go(to('rules', 'keys'));

  let asks = $state.raw(null); // { who, means }: who may ask for it then, and it waits for a word
  let busy = $state(false), wrong = $state(''), said = $state(''), yes = $state('');
  $effect.pre(() => { id; asks = null; wrong = said = ''; }); // another step
  const whoStarts = (one) => ({ '': k.byRules(one.by_rules), lead: k.lead, every: k.every, person: one.mine || !one.asks ? k.you : k.only(one.asks) });
  const starts = (one, who) => (who === '' ? 'rules' : who);
  const canSet = (one) => one.may && !past, goes = (one) => one.standing?.length || !one.each; // nobody is asked
  const isAsked = (one) => (one.mine ? k.asked : k.isAsked(one.asks));
  const happens = (one) => (one.nobodys ? k.nobodys : one.starts === 'person' ? k.itself(one.mine ? '' : one.asks) : goes(one) ? k.nobody : isAsked(one));
  async function does(one, path, body, onloose) {
    if (busy) return false;
    busy = true; wrong = said = '';
    let is = true;
    try { await ask(path, 'POST', { repo: one.repo, name: one.name, ...body }); } catch (why) {
      is = false;
      if (onloose && why.answer?.loose !== undefined) onloose(why.message); else wrong = why.message;
    }
    busy = false;
    await onread();
    return is;
  }
  async function sets(one, who, known = false) {
    asks = null;
    if (await does(one, '/steps/starts', { who, known }, (means) => { asks = { who, means }; })) said = t.is(one.name, whoStarts(one)[who]);
    await tick();
    document.getElementById(`${page}-${asks ? 'word' : 'who'}`)?.focus();
  }
  function before(one, to) {
    if (to === 'nobody') yes = id; else does(one, '/steps/allow', { never: false }).then((is) => { if (is) said = t.is(one.name, k.asked); });
  }
  const toStep = (one, offer) => to('rules', 'keys', keyOf(one, offer));
  /** The choice stays as it is until the daemon has taken the new one. */
  const chooses = (e, is, then) => { const to = e.currentTarget.value; e.currentTarget.value = is; if (to !== is) then(to); };
</script>

<!-- Who starts it, and what happens before it runs: to choose where this person may, and to read where not. -->
{#snippet sets_(one)}
  {@const can = canSet(one)}{@const who = whoStarts(one)}
  <div class="sets" data-testid="key-sets" aria-busy={busy}>
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    {#if one.keys?.length}<div class="line"><span>{k.its}</span><span class="key">{#each one.keys as name (name)}<span><Icon name="lock" size={16} />{name}</span>{/each}</span></div>{/if}
    {#if can}
      <Field label={k.starts} beside>
        <select id="{page}-who" aria-label="{k.starts}: {one.name}" value={starts(one, one.starts)} onchange={(e) => chooses(e, starts(one, one.starts), (to) => sets(one, to === 'rules' ? '' : to))}>
          {#each Object.entries(who) as [is, name] (is)}<option value={starts(one, is)}>{name}</option>{/each}
        </select>
      </Field>
      {#if asks}
        <div class="word"><p role="alert">{asks.means}</p><Button sun id="{page}-word" {busy} onclick={() => sets(one, asks.who, true)}>{t.limit.setTo(who[asks.who])}</Button> <Button onclick={() => { asks = null; document.getElementById(`${page}-who`)?.focus(); }}>{t.limit.leave}</Button></div>
      {/if}
    {:else}<div class="line"><span>{k.starts}</span><span>{who[one.starts]}</span></div>{/if}
    {#if can && !one.nobodys && one.starts !== 'person' && (one.mine || goes(one))}
      <Field label={k.before} beside>
        <select aria-label="{k.before}: {one.name}" value={goes(one) ? 'nobody' : 'asked'} onchange={(e) => chooses(e, goes(one) ? 'nobody' : 'asked', (to) => before(one, to))}>
          <option value="asked">{isAsked(one)}</option><option value="nobody">{k.nobody}</option>
        </select>
      </Field>
    {:else}<div class="line"><span>{k.before}</span><span class:wrong={one.nobodys}>{happens(one)}</span></div>{/if}
    <div class="heard" role="status">{said}</div>
  </div>
{/snippet}

<div data-testid="keys">
  {#if all.off}<p class="soft">{all.off}</p>{/if}
  {#if all.steps.length || all.proposals.length}
    <table>
      <thead><tr><th scope="col">{k.step}</th><th scope="col">{k.its}</th><th scope="col">{k.starts}</th><th scope="col">{k.before}</th><th scope="col">{k.last}</th></tr></thead>
      <tbody>
        {#each all.proposals as one (keyOf(one, true))}
          <tr class="offer" class:current={one === offer} data-testid="key-offer">
            <th scope="row">{one.name}{#if !project}<small>{one.project || one.repo}</small>{/if}</th>
            <td colspan="4"><div class="does">{k.proposes(calledOf(one.agent))}<Button href={toStep(one, true)}>{w.steps.readIt}</Button></div></td>
          </tr>
        {/each}
        {#each all.steps as one (keyOf(one))}
          <tr class="step" class:current={one === open} data-testid="key">
            <th scope="row"><a href={toStep(one)} aria-current={one === open ? 'true' : undefined}>{one.name}</a>{#if !project}<small>{one.project || one.repo}</small>{/if}</th>
            <td class="key">{#each one.keys ?? [] as name (name)}<span><Icon name="lock" size={16} />{name}</span>{/each}</td>
            <td class="who">{whoStarts(one)[one.starts]}</td>
            <td class="who"><span class:wrong={one.nobodys}>{happens(one)}</span>{#each one.standing ?? [] as st, i (i)}<small>{w.steps.within(st)}</small>{/each}</td>
            <td class="soft">{#if one.last}{clockOf(one.last.at.wall)}{#if BAD.includes(one.last.state)}<small class="wrong">{w.steps.state[one.last.state]}</small>{/if}{:else}{k.never}{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {:else if !all.off}<Empty title={k.none}>{k.noneWhy}</Empty>{/if}
  <p class="soft">{k.sees}</p>
</div>

{#if open}
  {#key id}
    <Side open title={open.name} kicker={open.project || open.repo} onclose={() => { yes = ''; closes(); }}>
      {#if !offer}{@render sets_(open)}{/if}
      <KeyStep one={open} offer={!!offer} may={open.may && !past || !!offer && !past} bind:yes={() => yes === id, (is) => { yes = is ? id : ''; }} onchange={onread} onsaved={(name) => go(toStep({ ...open, name }))} onclose={closes} />
    </Side>
  {/key}
{/if}
{#if id === 'new' && all.projects.length && !past}<KeyNew projects={all.projects} onclose={closes} onsaved={() => { closes(); onread(); }} />{/if}

<style>
  p { margin: var(--s3) 0 0; }
  table { width: 100%; border-collapse: collapse; }
  th, td { padding: var(--s1) var(--s4) var(--s1) 0; border-block-end: 1px solid var(--line); text-align: start; overflow-wrap: anywhere; }
  thead th { padding-block: 0 var(--s2); color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  tbody th { width: 24%; font-weight: var(--w-strong); }
  tbody tr { height: 50px; }
  thead th, .step td:last-child { white-space: nowrap; }
  td.key { min-width: 8.5rem; }
  tr > :last-child { padding-inline-end: 0; }
  @media (hover: hover) { tbody tr:hover { background: var(--tint); } }
  .step { position: relative; }
  .step a::after { content: ''; position: absolute; inset: 0; } /* the whole row opens it */
  .current { background: var(--tint); }
  .does { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); }
  .sets { display: grid; gap: var(--s2); margin-block-end: var(--s4); }
  .sets > :global(.field.field) { margin: 0; }
  .sets :global(label > span) { white-space: nowrap; }
  .sets p { margin: 0; }
  .line { display: flex; align-items: center; justify-content: space-between; gap: var(--s3); min-height: 32px; }
  .line > :first-child { font-weight: var(--w-strong); }
  .word { padding: var(--s3); border-radius: var(--round-s); background: var(--warn-wash); }
  .word p { margin: 0 0 var(--s2); color: var(--warn); font-weight: var(--w-strong); }
  a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; text-decoration: none; }
  a:hover { text-decoration: underline; }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  th small { margin-block-start: -10px; }
  .key { color: var(--soft); }
  .key span { display: flex; align-items: center; gap: var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
  @media (max-width: 719px) {
    thead { position: absolute; clip-path: inset(50%); }
    table, tbody { display: block; }
    /* Two lines: its name and the last time, and below them who starts it and what happens before. What its key is called and how often it may run stands in it. */
    tbody tr { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 0 var(--s3); height: auto; padding: var(--s1) 0; border-block-end: 1px solid var(--line); }
    tbody th, td { display: block; width: auto; padding: 0; border: 0; }
    tbody th { display: flex; align-items: baseline; gap: var(--s2); min-width: 0; }
    th small { margin: 0; }
    .step a { align-items: flex-start; margin-block-end: calc(22px - var(--size-tap)); } /* as high as a finger needs, over both lines */
    .step .key, .who small { display: none; }
    .who { grid-row: 2; overflow: hidden; color: var(--soft); font-size: var(--small); text-overflow: ellipsis; white-space: nowrap; }
    .step td:last-child { grid-area: 1 / 2; text-align: end; }
    .step td:last-child small { display: inline; margin-inline-start: var(--s2); }
    .offer { align-items: center; }
  }
</style>
