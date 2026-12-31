<!--
  Question: what only the person can answer (docs/adr/0031). It says why, and what goes on until the answer
  is there, and it has answers to tap. "You decide" is always one of them. It stands on Home, and in the chat
  under the words of the question where Home is not beside it (onHome). Whether a ticket works (q.proof) is asked with what they saw when it does not, and
  their answer is the proof. Of a plan that waits for a yes (q.plan) the first paragraph is the question, below it stands what
  the lead wants to do, and all of it opens with a tap. So it is with a change of the checks (q.checks), and what it changes.

  Props:
    q       of GET /api/v1/home, or the item of a message in the chat
    who     who asks, for the person. "" in the chat, which shows that and the question itself
    when    when that was, as somebody says it
    past    it waited at a moment that is over: it can only be read
    onsent  the answer has gone out
    line    it stands on the card of somebody else (Proofs): 'alone', or 'one of them', and then only the answer is loud
-->
<script>
  import { tick, untrack } from 'svelte';
  import { answerIt, doneWith } from '../../lib/home.svelte.js';
  import { answering, draft, throwAway } from '../../lib/written.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Card from '../../parts/Card.svelte';
  import SayBox from '../../parts/SayBox.svelte';
  import { w } from '../../words/index.js';
  import Words from '../chat/Words.svelte';
  import { page } from '../../lib/chats.svelte.js';
  import { canOpen, workAt } from '../../lib/work.svelte.js';
  import { plain } from '../../lib/here.svelte.js';
  import { hasPlan, readPlan } from '../../lib/plan.svelte.js';
  import { openTicket, to } from '../../lib/ticket.svelte.js';

  let { q, who = '', when = '', past = false, line = '', onsent = () => {} } = $props();
  const t = w.home, YOURS = t.youDecide;
  const choices = $derived((q.choices || []).filter((c) => c.toLowerCase() !== YOURS.toLowerCase()));

  const sent = $derived(doneWith(q.id)); // also when they have answered it in another place of this page
  const kept = $derived(answering(q.id)), own = draft(() => `question ${q.id}`);
  let wrong = $state(''), opens = $state(null), field = $state();
  const writes = $derived(opens ?? !!own.value); // what they began stands open
  const parts = $derived(q.plan || q.checks ? [q.text.split('\n\n', 1)[0], q.text.split('\n\n').slice(1).join('\n\n')] : [q.text]);
  const which = $derived({ project: q.team || 'default', number: q.ticket, agent: q.team ? '' : q.from });
  // What there is to open: a file opens here, an address in a page of its own, and what this person cannot reach is only named above.
  const toOpen = $derived((q.opens || []).map((to) => ({ to, work: workAt(to, q.from) })).filter((o) => o.work || canOpen(o.to)));
  const saw = (text) => answer(`${choices[1]}: ${text.trim()}`, text); // what does not work
  function answer(text, typed = '') {
    if (sent) return;
    wrong = '';
    answerIt(q.id, text.trim(), typed);
  }
  $effect(() => {
    if (kept?.arrived) untrack(onsent);
    else if (kept?.question && kept.why) untrack(() => { // it was not taken, and they can say it again
      wrong = kept.why;
      if (kept.typed) { own.value ||= kept.typed; opens = true; }
      throwAway(kept.id);
    });
  });
  async function write() { opens = !writes; await tick(); field?.focus(); }
</script>

{#snippet inside()}
  {#if who || line}
    {#if who}<p class="who">{t.of(who, when)}</p>{/if}
    <div class="asks" class:small={line === 'one of them'} role="heading" aria-level={line === 'one of them' ? 4 : 3}><Words text={parts[0]} repo={q.repo} by={q.from} /></div>
    {#if parts[1]}<div class="how"><Words text={parts[1]} repo={q.repo} by={q.from} /></div>{/if}
  {/if}
  {#if q.why}<p>{q.why}</p>{/if}
  {#if q.meanwhile}<p><b>{t.untilThen}</b> {q.meanwhile}</p>{/if}
  {#if toOpen.length && !past && !sent}
    <div class="answers">{#each toOpen as { to: it, work } (it)}<Button {...(work ? { onclick: () => page.showsWork(work) } : { href: it, target: '_blank', rel: 'noopener noreferrer' })}>{t.open(it)}</Button>{/each}</div>
  {/if}
  {#if past}<!-- nothing can be answered there -->
  {:else if sent}
    <p class="sent" role="status">{t.answered(sent)}</p>
    {#if kept?.noLine}<p>{w.chat.waitsForLine} <Button quiet onclick={() => throwAway(kept.id)}>{w.chat.drop}</Button></p>{/if}
  {:else if q.proof && choices.length === 2}
    <div class="answers">
      <Button full sun onclick={() => answer(choices[0])}>{choices[0]}</Button>
      <Button aria-expanded={writes} onclick={write}>{choices[1]}</Button>
      <Button quiet={line === 'one of them'} href={to(which)} onclick={(e) => { if (!plain(e)) return; e.preventDefault(); openTicket(which); }}>{w.board.openIt}</Button>
      <Button quiet={line === 'one of them'} onclick={() => answer(YOURS)}>{YOURS}</Button>
    </div>
    {#if writes}<div class="own"><SayBox bind:value={own.value} bind:element={field} label={w.board.whatNot} placeholder={w.board.whatNot} onsend={saw} testid="own" /></div>{/if}
  {:else}
    <div class="answers">
      {#each choices as c, i (c)}<Button full={i === 0} sun={i === 0} onclick={() => answer(c)}>{c}</Button>{/each}
      <Button full={!choices.length} sun={!choices.length} aria-expanded={writes} onclick={write}>{choices.length ? t.somethingElse : t.answer}</Button>
      {#if q.plan && hasPlan(q.from)}<Button onclick={() => readPlan(q.from)}>{t.readPlan}</Button>{/if}
      <Button onclick={() => answer(YOURS)}>{YOURS}</Button>
    </div>
    {#if writes}<div class="own"><SayBox bind:value={own.value} bind:element={field} label={t.yourAnswer} placeholder={t.yourAnswer} onsend={(text) => answer(text, text)} testid="own" /></div>{/if}
  {/if}
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
{/snippet}

{#if line}<div class="line" role="group" aria-label={q.text} id={`card-${q.id}`} tabindex="-1" data-testid="question">{@render inside()}</div>
{:else}<Card ask data-testid="question" {...(who ? { id: `card-${q.id}`, tabindex: -1 } : {})}>{@render inside()}</Card>{/if}

<style>
  .who { font-size: var(--small); }
  .asks { margin: 2px 0 var(--s1); font-size: 1.1875rem; font-weight: var(--w-head); line-height: 1.25; color: var(--ink); }
  .asks.small { margin-top: 0; font-size: var(--text); font-weight: var(--w-strong); }
  .line:focus { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; } /* something led here */
  .how { margin-bottom: var(--s1); color: var(--ink); overflow-wrap: anywhere; }
  b { color: var(--ink); }
  .answers { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s3); }
  .own { margin-top: var(--s3); color: var(--ink); }
  .sent { margin-top: var(--s3); font-weight: var(--w-strong); color: var(--ink); }
  .wrong { margin-top: var(--s3); font-weight: var(--w-strong); color: var(--red); }
</style>
