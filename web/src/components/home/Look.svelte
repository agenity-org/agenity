<!--
  Look: something that an agent shows the person (docs/adr/0031). It stands there small, as it looks on a
  phone, and a tap makes it large. They keep it for the project, for themselves, or not at all; and then it
  says where it lies.

  Props:
    l         of GET /api/v1/home, or the item of a message in the chat
    who       who shows it, for the person. "" in the chat, which shows that and the words itself
    when      when that was, as somebody says it
    past      it waited at a moment that is over: it can only be looked at
    shows     it is loaded without a tap
    onwho()   to talk with that agent
    onkept(l) it is kept, or not
-->
<script>
  import { inOneLine, keepIt } from '../../lib/home.svelte.js';
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';
  import Words from '../chat/Words.svelte';
  import WsPreview from '../ws/WsPreview.svelte';
  import { lyingOf, smallOf } from './files.js';
  import Shown from './Shown.svelte';

  let { l, who = '', when = '', past = false, shows = true, onwho = () => {}, onkept = () => {} } = $props();
  const t = w.home;
  const at = $derived(`/api/v1/for-you/${encodeURIComponent(l.id)}/files/`);
  // Read once: a message is read again each time that something is new, and the picture would be loaded again.
  const names = $derived(JSON.stringify(l.files || []));
  const all = $derived(lyingOf(JSON.parse(names)));
  const small = $derived(smallOf(all));

  let done = $state(null), waits = $state(''), wrong = $state(''), large = $state(false);
  const is = $derived(done || l);
  async function keep(whom) {
    if (waits) return;
    waits = whom; wrong = '';
    const got = await keepIt(l.id, whom);
    waits = '';
    wrong = got.ok ? '' : got.error;
    if (!got.item) return;
    done = got.item; // also when another device was faster: then it says what is so
    onkept(got.item);
  }
</script>

{#snippet choice(whom, words, full = false)}<Button {full} busy={waits === whom} disabled={!!waits && waits !== whom} onclick={() => keep(whom)}>{waits === whom ? t.keeping : words}</Button>{/snippet}

<div class="look" class:pictured={small && shows} data-testid="look" {...(who ? { id: `card-${l.id}`, tabindex: -1 } : {})}>
  {#if small && shows}
    <div class="small">
      <div class="screen" inert><WsPreview address={(id) => at + id} file={small} lying={all} bare /></div>
      <button type="button" data-leads aria-label={t.large(small.path)} onclick={() => { large = true; }}></button>
    </div>
  {/if}
  <div class="says">
    {#if who}
      <div class="text"><Words text={l.text} repo={l.repo} by={l.from} /></div>
      <p class="by"><button type="button" data-leads onclick={onwho}>{who}</button> · {when}{#if l.ticket}&nbsp;· {t.ticket(l.ticket)}{/if}</p>
    {/if}
    {#if all.length > (small && shows ? 1 : 0)}<p class="by"><button type="button" data-leads class="all" onclick={() => { large = true; }}>{t.files(all.length)}</button></p>{/if}
    {#if past}<!-- nothing can be pressed there -->
    {:else if is.ended}
      <p class="kept" role="status">
        {#if is.how === 'kept' && !is.where}{t.keptHere}
        {:else if is.how === 'kept'}{t.keptProject} {#if is.link}<a href={is.link} target="_blank" rel="noopener noreferrer">{is.where}</a>{:else}{is.where}{/if} {t.inRepo}
        {:else}{is.how === 'kept for me' ? t.keptMe : t.notKept}{/if}
      </p>
    {:else}<div class="keep">{@render choice('project', t.keepProject, true)}{@render choice('me', t.keepMe)}{@render choice('nobody', t.keepNo)}</div>{/if}
    {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
  </div>
</div>
{#if large}<Shown title={inOneLine(l.text, 80)} files={l.files} {at} first={Math.max(0, all.findIndex((f) => f.shows))} onclose={() => { large = false; }} />{/if}

<style>
  .look + :global(.look) { margin-top: var(--s5); }
  .pictured { display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: var(--s4); align-items: start; }
  /* What stands in it is as wide as a small phone, and made small. */
  .small { position: relative; width: 150px; height: 230px; border: 5px solid var(--ink); border-radius: 16px; overflow: hidden; background: var(--tint); }
  .screen { position: absolute; top: 0; left: 0; width: 390px; height: 613px; transform: scale(0.359); transform-origin: 0 0; overflow: hidden; }
  .small button { position: absolute; inset: 0; width: 100%; border: 0; border-radius: 11px; background: none; cursor: zoom-in; }
  .small:has(button:focus-visible) { outline: var(--size-ring) solid var(--ink); outline-offset: 2px; }
  .text { font-size: var(--name); font-weight: var(--w-strong); line-height: 1.25; overflow-wrap: anywhere; }
  .by { font-size: var(--small); color: var(--soft); }
  .by button { padding-block: 12px; margin-block: -12px; border: 0; background: none; color: inherit; cursor: pointer; text-align: start; }
  .by .all { margin-block: 0 -4px; text-decoration: underline; text-underline-offset: 3px; }
  .by button:hover { text-decoration: underline; }
  .keep { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s2); }
  .kept { margin-top: var(--s2); font-size: var(--small); font-weight: var(--w-strong); overflow-wrap: anywhere; }
  .kept a { display: inline-block; padding-block: 13px; margin-block: -13px; color: inherit; text-underline-offset: 3px; }
  .wrong { margin-top: var(--s2); font-size: var(--small); font-weight: var(--w-strong); color: var(--red); overflow-wrap: anywhere; }
</style>
