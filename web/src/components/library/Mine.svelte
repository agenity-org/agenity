<!--
  Mine: what Agenity knows about the person who looks (docs/adr/0042): their own sentences, where each holds, and what they kept for themselves. They
  write, look for, change, forget and take along; and they read where it lies and what that does not protect against. It is about no project.

    question   what was looked for, to bind
    opened     the ID of the one that lies open, to bind
-->
<script>
  import { onMount } from 'svelte';
  import AsOf from '../../parts/AsOf.svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import SayBox from '../../parts/SayBox.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { chatOf, goToMessage, onNews } from '../../lib/chats.svelte.js';
  import { inOneLine } from '../../lib/home.svelte.js';
  import { pieces, when } from '../../lib/library.js';
  import { byPlace, foundOf, whoOf } from '../../lib/mine.js';
  import { cameAt, known } from '../../lib/kept.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { draft } from '../../lib/written.svelte.js';
  import { lang, say, w } from '../../words/index.js';
  import Own from './Own.svelte';
  import Receipt from './Receipt.svelte';
  import Where from './Where.svelte';
  import Words from './Words.svelte';

  let { question = $bindable(''), opened = $bindable('') } = $props();
  const t = w.mine, FEW = 6;

  let has = $state.raw(known('/mine')?.value ?? null), trouble = $state(''), now = $state(Date.now());
  // One reading at a time. What is new while it runs leads to one more, and its promise is kept only then.
  let reads = null, again = false;
  function read() {
    if (reads) { again = true; return reads; }
    reads = (async () => {
      do {
        again = false;
        try { has = await ask('/mine'); trouble = ''; now = Date.now(); } catch (e) { trouble = e.message; }
      } while (again);
      reads = null;
    })();
    return reads;
  }
  onMount(() => { read(); return onNews(read); });
  const things = $derived(has?.things || []);
  const inARow = (names) => new Intl.ListFormat(lang, { type: 'conjunction' }).format(names);
  const groups = $derived(byPlace(things)), kept = $derived(things.filter((x) => x.kind === 'kept'));

  // What was looked for. A slow answer that comes after the next question is not shown any more.
  let answer = $state.raw(null), refused = $state(''), near = $state(false), text = $state(''), turn = 0;
  async function find(words) {
    const mine = ++turn;
    refused = '';
    try { const found = await ask(`/mine/search?${new URLSearchParams({ q: words, limit: 20 })}`); if (mine === turn) answer = found; }
    catch (e) { if (mine === turn) refused = e.message; }
  }
  $effect(() => { const words = question.trim(); turn++; answer = null; refused = ''; near = false; if (words) find(words); });
  const found = $derived(foundOf(answer?.results || [], things)), comes = $derived(foundOf(answer?.near || [], things));

  // What lies over the page and is about none of them.
  let over = $state(''), place = $state(''), busy = $state(''), wrong = $state(''), receipt = $state.raw(null);
  const sentence = draft('mine'); // it stays until it is kept
  const closes = () => { over = ''; wrong = ''; };
  async function does(what, call) {
    if (busy) return;
    busy = what; wrong = '';
    try { await call(); await read(); } catch (e) { wrong = e.message; }
    busy = '';
  }
  const add = () => sentence.value.trim() && does('add', async () => { await ask('/mine', 'POST', { text: sentence.value.trim(), team: place }); sentence.value = ''; closes(); });
  const forgetAll = () => does('all', async () => { receipt = await ask('/mine?sure=all', 'DELETE'); });
  const off = () => does('off', () => ask('/mine/off-the-record', 'PUT', { off: !has.off }));

  // First what lies over the page closes, because it takes the keyboard back when it goes; then comes the message.
  let wanted = null;
  $effect(() => { if (!opened && wanted) { const { chat, id } = wanted; wanted = null; goToMessage(chat, id); } });
  const about = (x) => [(x.kind === 'kept' ? t.shownBy : t.saidTo)(whoOf(x, chatOf(x.chat)), when(x.at, now, lang)), x.changed && t.changed, x.files?.length && w.home.files(x.files.length)].filter(Boolean).join(' · ');
</script>

{#snippet comesNear()}<Button onclick={() => (near = true)}>{t.near}</Button>{/snippet}
{#snippet one(x, hit)}
  <Row title={inOneLine(x.text, 400)} more={hit ? [x.kind === 'kept' ? t.kept : x.project ? t.only(x.team) : t.everywhere, about(x)].join(' · ') : about(x)} clip onclick={() => (opened = x.id)}>
    {#if hit && x.kind === 'kept'}<p class="passage">{#each pieces(hit) as p}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}</p>{/if}
  </Row>
{/snippet}

<div class="mine" data-testid="mine">
  {#if !has && trouble}<Trouble title={t.failed} why={trouble} onagain={read} />
  {:else if !has}<Waiting what={t.looking} rows={4} />
  {:else}
    {#if trouble}<Trouble title={t.failed} why={trouble} onagain={read} />{/if}
    <AsOf of="/mine" at={cameAt('/mine')} />
    <h2>{t.title}</h2>
    <p class="soft">{t.how}</p>
    {#if has.shared?.length}<p class="shared" data-testid="mine-shared">{t.shared(inARow(has.shared), has.shared.length)}</p>{/if}
    <div class="does">
      <Button full sign="plus" onclick={() => { over = 'add'; }}>{t.add}</Button>
      <Button aria-pressed={!!has.off} aria-describedby="mine-off" busy={busy === 'off'} onclick={off}>{t.off}</Button>
    </div>
    <p id="mine-off" class="off" class:on={has.off} role="status">{has.off ? t.isOff : t.offHow}</p>
    {#if wrong && !over}<Trouble title={t.notSaved} why={wrong} />{/if}

    {#if things.length > FEW || question.trim()}<div class="ask"><SayBox bind:value={text} label={t.ask} placeholder={t.placeholder} onsend={(q) => (question = q.trim())} testid="mine" /></div>{/if}
    {#if question.trim()}
      <section class="answer" aria-live="polite" data-testid="mine-answer">
        <h2><q>{question.trim()}</q></h2>
        {#if refused}<Trouble title={t.failed} why={refused} onagain={() => find(question.trim())} />
        {:else if !answer}<Waiting what={t.looking} />
        {:else if found.length}<Rows label={t.found}>{#each found as f (f.thing.id)}{@render one(f.thing, f.hit)}{/each}</Rows>
        {:else}
          <Empty title={t.nothing} action={comes.length && !near ? comesNear : undefined}>{t.nothingWhy}</Empty>
          {#if near}<Rows label={t.near}>{#each comes as f (f.thing.id)}{@render one(f.thing, f.hit)}{/each}</Rows>{/if}
        {/if}
      </section>
    {/if}

    {#if has.lost}<p class="shared" data-testid="mine-lost">{t.lost(when(has.lost, now, lang))}</p>{/if}
    {#if !things.length}<section><Empty title={t.none}>{t.noneWhy}</Empty></section>{/if}
    {#each groups as g (g.project)}
      <section><h2>{g.project ? t.only(g.team) : t.everywhere}</h2><Rows>{#each g.of as x (x.id)}{@render one(x)}{/each}</Rows></section>
    {/each}
    {#if kept.length}<section><h2>{t.kept}</h2><Rows>{#each kept as x (x.id)}{@render one(x)}{/each}</Rows></section>{/if}

    <section class="lies">
      <h2>{t.where}</h2>
      <p class:open={has.place === 'beside'}>{t.lies[has.place || ''] ?? t.liesIn(has.safe)}</p>
      <p class="soft">{t.limits}{#if has.several}{' '}{t.others}{/if}</p>
      {#if things.length}
        <div class="does"><Button sign="load" href="/api/v1/mine/along" download="">{t.along}</Button><Button onclick={() => { receipt = null; over = 'all'; }}>{t.all}</Button></div>
      {/if}
    </section>
  {/if}
</div>

{#if opened && has}{#key opened}<Own id={opened} {things} onclose={() => (opened = '')} onchanged={read} onmessage={(chat, id) => { wanted = { chat, id }; opened = ''; }} />{/key}{/if}
{#if over === 'add'}
  <Sheet title={t.addTitle} fixed onclose={closes} data-testid="mine-add">
    <Words bind:value={sentence.value} onsave={add} />
    <div class="gap"><Where bind:value={place} /></div>
    {#if wrong}<Trouble title={t.notSaved} why={wrong} />{/if}
    {#snippet actions()}<Button full busy={busy === 'add'} disabled={!sentence.value.trim()} onclick={add}>{busy === 'add' ? t.saving : t.save}</Button><Button onclick={closes}>{t.cancel}</Button>{/snippet}
  </Sheet>
{:else if over === 'all'}
  <Sheet title={receipt ? t.forgotten : t.allSure} small onclose={closes} data-testid="mine-all">
    {#if receipt}<Receipt {receipt} />{:else}<p>{t.allHow(things.length, say)}</p>{/if}
    {#if wrong}<Trouble title={t.notForgotten} why={wrong} />{/if}
    {#snippet actions()}
      {#if receipt}<Button full onclick={closes}>{t.good}</Button>
      {:else}<Button full busy={busy === 'all'} onclick={forgetAll}>{busy === 'all' ? t.forgetting : t.allYes}</Button><Button onclick={closes}>{t.keepIt}</Button>{/if}
    {/snippet}
  </Sheet>
{/if}

<style>
  .mine { width: 100%; max-width: 45rem; padding: var(--s4) var(--side, var(--size-side)) var(--s6); color: var(--ink); }
  section { margin-top: var(--s5); }
  .soft, .off { color: var(--soft); }
  h2 + p { margin-top: var(--s1); }
  .does { display: flex; flex-wrap: wrap; gap: var(--s2); margin-top: var(--s3); }
  .off { margin-top: var(--s2); font-size: var(--small); }
  .off.on { padding: var(--s2) var(--s3); background: var(--sun-wash); color: var(--ink); font-size: inherit; font-weight: var(--w-strong); }
  .shared { margin-top: var(--s3); padding-inline-start: var(--s3); border-inline-start: var(--size-stroke) solid var(--edge); }
  .ask { margin-top: var(--s4); }
  .answer h2 { overflow-wrap: anywhere; }
  .passage { white-space: pre-line; unicode-bidi: plaintext; }
  mark { background: var(--sun-wash); color: inherit; font-weight: var(--w-strong); }
  .lies p + p { margin-top: var(--s2); }
  .lies .open { padding: var(--s2) var(--s3); border: var(--size-stroke) solid var(--red); }
  .gap { margin-top: var(--s4); }
</style>
