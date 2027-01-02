<!--
  Keys (docs/adr/0059, 0080): the steps that get a key, in all projects or in one: what the key is called, which agents may ask for the step, and whether
  anybody is asked before it runs. Who opens a step to more agents reads first what that means, below its row. The key itself nobody sees here.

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

  let asks = $state.raw(null); // { key, who, means }: who may ask for it then, and it waits for a word
  let busy = $state(false), wrong = $state(''), said = $state(''), yes = $state('');
  const whoStarts = (one) => ({ '': k.byRules(one.by_rules), lead: k.lead, every: k.every, person: one.mine || !one.asks ? k.you : k.only(one.asks) });
  const starts = (one, who) => (who === '' ? 'rules' : who);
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
    const key = keyOf(one);
    if (await does(one, '/steps/starts', { who, known }, (means) => { asks = { key, who, means }; })) said = t.is(one.name, whoStarts(one)[who]);
    await tick();
    document.getElementById(asks ? `${page}-word` : `${page}-${key}`)?.focus();
  }
  function before(one, to) {
    if (to === 'nobody') { yes = keyOf(one); go(toStep(one)); } else does(one, '/steps/allow', { never: false }).then((is) => { if (is) said = t.is(one.name, k.asked); });
  }
  const toStep = (one, offer) => to('rules', 'keys', keyOf(one, offer));
  /** The choice stays as it is until the daemon has taken the new one. */
  const chooses = (e, is, then) => { const to = e.currentTarget.value; e.currentTarget.value = is; if (to !== is) then(to); };
</script>

<div data-testid="keys">
  {#if all.off}<p class="soft">{all.off}</p>{/if}
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
  {#if all.steps.length || all.proposals.length}
    <table aria-busy={busy}>
      <thead><tr><th scope="col">{k.step}</th><th scope="col">{k.its}</th><th scope="col">{k.starts}</th><th scope="col">{k.before}</th><th scope="col">{k.last}</th></tr></thead>
      <tbody>
        {#each all.proposals as one (keyOf(one, true))}
          <tr class="offer" class:current={one === offer} data-testid="key-offer">
            <th scope="row"><a href={toStep(one, true)}>{one.name}</a>{#if !project}<small>{one.project || one.repo}</small>{/if}</th>
            <td colspan="4">{k.proposes(calledOf(one.agent))} <Button href={toStep(one, true)}>{w.steps.readIt}</Button></td>
          </tr>
        {/each}
        {#each all.steps as one (keyOf(one))}
          {@const key = keyOf(one)}{@const can = one.may && !past}{@const who = whoStarts(one)}{@const stands = one.standing?.length || !one.each}
          <tr class:current={one === open} class:asked={asks?.key === key} data-testid="key">
            <th scope="row"><a href={toStep(one)} aria-current={one === open ? 'true' : undefined}>{one.name}</a>{#if !project}<small>{one.project || one.repo}</small>{/if}</th>
            <td class="key">{#each one.keys ?? [] as name (name)}<span><Icon name="lock" size={16} />{name}</span>{/each}</td>
            <td>
              {#if can}
                <select id="{page}-{key}" aria-label="{k.starts}: {one.name}" value={starts(one, one.starts)} onchange={(e) => chooses(e, starts(one, one.starts), (to) => sets(one, to === 'rules' ? '' : to))}>
                  {#each Object.entries(who) as [is, name] (is)}<option value={starts(one, is)}>{name}</option>{/each}
                </select>
              {:else}{who[one.starts]}{/if}
            </td>
            <td>
              {#if one.nobodys}<span class="wrong">{k.nobodys}</span>
              {:else if one.starts === 'person'}<span class="soft">{k.itself(one.mine ? '' : one.asks)}</span>
              {:else if can && (one.mine || stands)}
                <select aria-label="{k.before}: {one.name}" value={stands ? 'nobody' : 'asked'} onchange={(e) => chooses(e, stands ? 'nobody' : 'asked', (to) => before(one, to))}>
                  <option value="asked">{one.mine ? k.asked : k.isAsked(one.asks)}</option><option value="nobody">{k.nobody}</option>
                </select>
              {:else}{stands ? k.nobody : one.mine ? k.asked : k.isAsked(one.asks)}{/if}
              {#each one.standing ?? [] as st, i (i)}<small>{w.steps.within(st)}</small>{/each}
            </td>
            <td class="soft">{#if one.last}{clockOf(one.last.at.wall)}{#if BAD.includes(one.last.state)}<small class="wrong">{w.steps.state[one.last.state]}</small>{/if}{:else}{k.never}{/if}</td>
          </tr>
          {#if asks?.key === key}
            <tr class="asked word"><td colspan="5"><p role="alert">{asks.means}</p><Button sun id="{page}-word" {busy} onclick={() => sets(one, asks.who, true)}>{t.limit.setTo(who[asks.who])}</Button> <Button onclick={() => { asks = null; document.getElementById(`${page}-${key}`)?.focus(); }}>{t.limit.leave}</Button></td></tr>
          {/if}
        {/each}
      </tbody>
    </table>
  {:else if !all.off}<Empty title={k.none}>{k.noneWhy}</Empty>{/if}
  <p class="soft">{k.sees}</p>
  <div class="heard" role="status">{said}</div>
</div>

{#if open}
  {#key id}
    <Side open title={open.name} kicker={open.project || open.repo} onclose={() => { yes = ''; closes(); }}>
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
  @media (hover: hover) { tbody tr:hover { background: var(--tint); } }
  .current { background: var(--tint); }
  .asked, tbody tr.asked:hover { background: var(--warn-wash); }
  .asked:not(.word) > * { border-block-end: 0; }
  .word p { margin: 0 0 var(--s2); color: var(--warn); font-weight: var(--w-strong); }
  .word td { padding: 0 var(--s3) var(--s3); }
  a { display: inline-flex; align-items: center; min-height: var(--size-tap); color: inherit; text-decoration: none; }
  a:hover { text-decoration: underline; }
  small { display: block; color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  th small { margin-block-start: -10px; }
  .key { color: var(--soft); }
  .key span { display: flex; align-items: center; gap: var(--s2); }
  .soft { color: var(--soft); font-size: var(--small); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
  select { box-sizing: border-box; height: 36px; max-width: 15rem; margin: 0; padding: 0 var(--s2); border: 1px solid var(--edge); border-radius: 8px; background: var(--ground); color: var(--ink); font: inherit; font-weight: var(--w-strong); text-overflow: ellipsis; cursor: pointer; }
  @media (pointer: coarse), (max-width: 719px) { select { height: var(--size-tap); } }
  @media (max-width: 719px) {
    thead { position: absolute; clip-path: inset(50%); }
    table, tbody { display: block; }
    tbody tr { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); align-items: center; gap: var(--s1) var(--s3); height: auto; padding: var(--s2) 0; border-block-end: 1px solid var(--line); }
    tbody th, td { display: block; width: auto; padding: 0; border: 0; }
    .offer td, .word td { grid-column: 1 / -1; }
    .asked { padding-inline: var(--s2); }
    tr.asked:not(.word) { border: 0; }
    select { width: 100%; }
    td:last-child:not([colspan]) { grid-column: 1 / -1; }
  }
</style>
