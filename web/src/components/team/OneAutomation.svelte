<!--
  OneAutomation: one of those that come by themselves: when it comes, what it does, on what, what it did the last times. Whose it is can run it now,
  stop it, switch it off, change it and delete it.

    of        the automation as GET /api/v1/automations gives it, undefined when there is none
    onedit    changes it
    onclose
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import { to } from '../../lib/here.svelte.js';
  import { say, w } from '../../words/index.js';
  import { automations, isAtWork, readAutomations, tells } from './team.svelte.js';
  import { clockOf, shortly, startOf } from './times.js';
  let { of, onedit = () => {}, onclose = () => {} } = $props();
  const t = w.team, a = t.auto;

  let wrong = $state(''), said = $state(''), busy = $state(''), secret = $state(''), asks = $state(false);
  const id = $derived(of?.id); // what is said stays when the same one is read again
  $effect(() => { id; untrack(() => { wrong = ''; said = ''; secret = ''; asks = false; }); });
  async function does(what, method = 'POST', then = () => {}, body = undefined) {
    if (busy) return;
    busy = what || method; wrong = ''; said = '';
    try { then(await tells(of.id, what, method, body)); } catch (why) { wrong = why.message; readAutomations(); } // it can be another one by now
    busy = '';
  }
  const at = $derived(of?.runs?.find(isAtWork) ?? of?.runs?.find((r) => r.state === 'waits'));
  const limits = $derived(of?.limits ?? {}), agents = $derived(automations.choices?.agents ?? []); // those of a connector have a name that says enough
  const facts = $derived(!of ? [] : [
    [a.at, startOf(of)],
    [a.on, of.on.agent ? [of.on.agent.name, !agents.some((x) => x.card === of.on.agent.card) && of.on.agent.card].filter(Boolean).join(', ') : of.on.model || of.on.program || a.usual],
    [a.owner, of.mine ? t.one.you : of.owner_name],
    [a.next, of.active && of.next ? clockOf(of.next) : ''],
    [a.lets, of.may?.length ? of.may.map((m) => t.make.mays[m] ?? m).join(', ') : a.onlyLog],
    [a.today, [a.used(shortly(of.today?.tokens), shortly(limits.day_tokens)), of.today?.usd ? a.usedMoney(of.today.usd.toFixed(2), say(limits.day_usd)) : ''].filter(Boolean).join(' · ')],
  ].filter(([, value]) => value));
  const stateOf = (r) => a.states[r.state] ?? r.state, nameOf = (r) => r.result?.title || r.says || stateOf(r);
  const cameOf = (r) => [nameOf(r) === stateOf(r) ? '' : stateOf(r), clockOf(r.ended ?? r.began ?? r.at), r.why, r.tokens ? t.past.tokens(shortly(r.tokens)) : ''].filter(Boolean).join(' · ');
  const page = (r) => (isAtWork(r) || r.began ? to('agents', 'steps', `run-${r.id}`) : undefined); // one that never began did nothing to look at
  const whole = (path) => new URL(path, location.origin).href;
  async function copy(text) { try { await navigator.clipboard.writeText(text); said = a.copied; } catch { /* it stands there to be marked */ } }
</script>

  {#if of}
    <div class="one" data-testid="one-automation" data-automation={of.id}>
      <header><h2>{of.name}</h2>{#if of.project}<p class="soft">{of.project.split('/').pop()}</p>{/if}</header>
      {#if !of.active}<p class="state">{of.proposed ? a.proposed(of.proposed) : a.isOff(of.off)}</p>{/if}
      {#if of.mine || of.proposed}
        <div class="acts">
          {#if at}<Button sign="halt" busy={busy.endsWith('stop')} onclick={() => does(`runs/${at.id}/stop`)}>{a.stop}</Button>{/if}
          {#if of.active && !at}<Button full sign="send" busy={busy === 'run'} onclick={() => does('run', 'POST', () => (said = a.runNow))}>{a.run}</Button>{/if}
          {#if of.active}<Button busy={busy === 'off'} onclick={() => does('off')}>{a.off}</Button>{:else}<Button full busy={busy === 'on'} onclick={() => does('on', 'POST', undefined, of.proposed ? { seen: of.version } : undefined)}>{a.on_}</Button>{/if}
          <Button onclick={onedit}>{a.edit}</Button>
          <Button danger onclick={() => (asks = true)}>{a.delete}</Button>
        </div>
      {:else}<p class="soft">{a.notYours(of.owner_name)}</p>{/if}
      {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
      <p class="soft" role="status">{said}</p>
      <p class="does">{of.does}</p>
      <dl class="facts">{#each facts as [label, value] (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}</dl>
      {#if of.call}
        <dl><div><dt>{a.address}</dt><dd class="code">{whole(of.call.path)}</dd></div><div><dt>{a.cardAddress}</dt><dd class="code">{whole(`${of.call.a2a}/.well-known/agent-card.json`)}</dd></div></dl>
        {#if of.mine}<div class="acts"><Button onclick={() => does('secret', 'POST', (got) => (secret = got.secret))}>{a.secret}</Button></div>{/if}
        {#if secret}<div class="secret"><p>{a.secretIs}</p><p class="code">{secret}</p><Button onclick={() => copy(secret)}>{a.copy}</Button></div>{/if}
      {/if}
      <h3>{a.runs}</h3>
      {#if of.runs?.length}
        <Rows label={a.runs}>{#each of.runs.slice(0, 10) as r (r.id)}<Row title={nameOf(r)} more={cameOf(r)} href={page(r)} data-run={r.id} />{/each}</Rows>
      {:else}<p class="soft">{a.noRuns}</p>{/if}
    </div>
  {:else}<Empty title={t.one.gone}>{t.one.goneWhy}</Empty>{/if}
{#if asks && of}
  {@const q = a.deletes(of.name)}
  <Sheet title={q.title} small onclose={() => (asks = false)}>
    <p>{q.text}</p>{#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
    {#snippet actions()}<Button onclick={() => (asks = false)}>{w.parts.cancel}</Button><Button danger busy={busy === 'DELETE'} onclick={() => does('', 'DELETE', onclose)}>{q.yes}</Button>{/snippet}
  </Sheet>
{/if}

<style>
  .one { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s3); }
  h2 { margin: 0; font-size: var(--title); font-weight: var(--w-head); line-height: var(--l-head); overflow-wrap: anywhere; }
  .acts { display: flex; flex-wrap: wrap; gap: var(--s2); }
  p { margin: 0; }
  .soft { color: var(--soft); font-size: var(--small); }
  .soft:empty { display: none; }
  .state { font-weight: var(--w-strong); }
  .wrong { color: var(--red); font-weight: var(--w-strong); }
  dl { display: grid; gap: var(--s3); margin: 0; }
  .facts { grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); }
  .facts dd { font-weight: var(--w-strong); }
  .does { white-space: pre-line; overflow-wrap: anywhere; }
  dt { color: var(--soft); font-size: var(--tiny); }
  dd { margin: 0; font-size: var(--small); overflow-wrap: anywhere; white-space: pre-line; }
  h3 { margin: var(--s2) 0 0; font-size: var(--name); }
  .code { font-family: ui-monospace, monospace; font-size: var(--tiny); overflow-wrap: anywhere; user-select: all; }
  .secret { display: grid; justify-items: start; gap: var(--s2); padding: var(--s3); border-radius: var(--round-s); background: var(--tint); }
</style>
