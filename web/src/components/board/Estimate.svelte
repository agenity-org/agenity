<!--
  Estimate: the tickets without points, one after the other, and then those whose size agents have said alone: what the ticket says, and the cards of the agents,
  face down until the person has chosen one, whose word counts. After each the next one comes, in the order of the backlog.

    repo, of, table, onopen   see Backlog
    id        the number of the ticket, from the address: #/board/estimate/12. '' for the first one
-->
<script>
  import { tick } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import KindSign from '../../parts/KindSign.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { chosen } from '../../lib/backlog.js';
  import { askSheet, followSheet, sheetAt, sheetOf, size } from '../../lib/board.svelte.js';
  import { to } from '../../lib/here.svelte.js';
  import { mayIn } from '../../lib/rights.svelte.js';
  import { flash } from '../../lib/says.svelte.js';
  import { isHere } from '../../lib/work.svelte.js';
  import w from '../../words/board.js';
  import Words from '../chat/Words.svelte';
  import Play from './Play.svelte';
  import Poker from './Poker.svelte';

  let { repo, of, table, id = '', onopen = () => {} } = $props();
  const FEW = 14, MORE = 50;
  const waits = $derived(chosen(table.cards, { show: 'unsized' })), dealt = $derived(chosen(table.cards, {}).filter((c) => c.dealt));
  const card = $derived([...waits, ...dealt].find((c) => c.number === Number(id)) ?? waits[0] ?? dealt[0]);
  const path = $derived(card ? sheetAt({ ...of, number: card.number }) : '');
  $effect(() => followSheet(path));
  const is = $derived(sheetOf(path)), sheet = $derived(is?.value);

  let n = $state(FEW), m = $state(FEW), refused = $state(''), heading = $state();
  async function says(points) {
    const { number, title } = card;
    refused = '';
    try { await size(repo, number, points); } catch (e) { refused = e.message; return false; }
    flash(w.sized(title, number, points));
    await tick();
    heading?.focus(); // the next one
  }
</script>

{#snippet list(id, name, all, n, more)}
  <section aria-labelledby={id}>
    <h2 {id} class="name">{name} <span class="many">{w.say(all.length)}</span></h2>
    <ul role="list">
      {#each all.slice(0, n) as c (c.number)}
        <li><a href={to('board', 'estimate', String(c.number), {})} aria-current={c === card ? 'true' : undefined}><KindSign kind={c.kind} type={w.type(c.type)} /><b>{c.title || w.ticket(c.number)}</b>{#if c === card}<span>{w.atIt}</span>{/if}</a></li>
      {/each}
    </ul>
    {#if all.length > n}<Button onclick={more}>{w.moreOf(Math.min(MORE, all.length - n), all.length)}</Button>{/if}
  </section>
{/snippet}

{#if !card}
  <Empty title={w.allSized}>{w.allSizedWhy}</Empty>
{:else}
  <div class="two" data-testid="estimate">
    <section class="one" aria-labelledby="estimated">
      <p class="is"><KindSign kind={card.kind} type={w.type(card.type)} named /> #{card.number}</p>
      <h2 id="estimated" tabindex="-1" bind:this={heading}>{card.title || w.ticket(card.number)}</h2>
      {#if refused}<Trouble title={w.notSized(card.title)} why={refused} />{/if}
      {#if sheet}
        {#if sheet.text}<div class="text"><Words text={sheet.text} repo={isHere(sheet.repo) ? '' : sheet.repo} by={of.agent || card.agent} /></div>{/if}
        {#key card.number}{#if mayIn(of.project, 'work.order')}<Play {sheet} onsize={says} />{:else}<Poker {sheet} may={false} /><p>{w.sizeOthers}</p>{/if}{/key}
      {:else if is?.failed}<Trouble title={w.sheetFailed} why={is.failed} onagain={() => askSheet(path)} />
      {:else}<Waiting what={w.theTicket} rows={4} />{/if}
      <div class="more"><Button onclick={() => onopen(card.number, card.title)}>{w.open}</Button></div>
    </section>
    <div class="lists">
      {#if waits.length}{@render list('unsized', w.waitsForPoints, waits, n, () => (n += MORE))}{/if}
      {#if dealt.length}{@render list('dealt', w.sizedByAgents, dealt, m, () => (m += MORE))}{/if}
    </div>
  </div>
{/if}

<style>
  .lists { display: grid; gap: var(--s4); min-width: 0; }
  .many { color: var(--soft); font-weight: var(--w-text); }
  .two { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(24rem, 100%), 1fr)); align-items: start; gap: var(--s5); }
  .one { padding: var(--s4); border: 1px solid var(--line); border-radius: var(--round); min-width: 0; }
  .is { display: flex; flex-wrap: wrap; align-items: center; gap: var(--s2); color: var(--soft); font-size: var(--small); }
  h2 { font-size: var(--title); font-weight: var(--w-head); line-height: 1.25; overflow-wrap: anywhere; outline: 0; }
  .name { margin-bottom: var(--s2); font-size: var(--name); font-weight: var(--w-strong); }
  .text { max-height: 18rem; margin-top: var(--s3); overflow-y: auto; }
  .more { margin-top: var(--s4); }
  ul { margin: 0 0 var(--s3); padding: 0; list-style: none; }
  li { border-bottom: 1px solid var(--line); }
  a { display: flex; align-items: center; gap: var(--s3); min-height: var(--size-tap); padding: var(--s2) var(--s2); color: inherit; text-decoration: none; }
  a b { flex: 1; min-width: 0; overflow-wrap: anywhere; font-weight: var(--w-text); }
  a[aria-current] { background: var(--tint); }
  a[aria-current] b, a span:last-child { font-weight: var(--w-strong); }
  @media (hover: hover) { a:hover b { text-decoration: underline; text-underline-offset: 3px; } }
</style>
