<!--
  Own: one of what is the person's own: a sentence of theirs, or something they kept. They change its words and where it holds, go to the message in
  which it was said, and forget it. What is forgotten cannot come back, so that takes a second tap, and then it says what it could not reach.

    id         which one
    things     all that is theirs, as the page has it now
    onclose
    onmessage  (chat, id) go to the message
    onchanged  something is different now; its promise says when the page knows it
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import { chatOf } from '../../lib/chats.svelte.js';
  import { when } from '../../lib/library.js';
  import { whoOf } from '../../lib/mine.js';
  import { ask } from '../../lib/setup.js';
  import { lang, w } from '../../words/index.js';
  import Markdown from '../chat/Words.svelte';
  import { lyingOf } from '../home/files.js';
  import Shown from '../home/Shown.svelte';
  import Receipt from './Receipt.svelte';
  import Where from './Where.svelte';
  import Words from './Words.svelte';

  let { id, things, onclose = () => {}, onmessage = () => {}, onchanged = async () => {} } = $props();
  const t = w.mine;

  // It stays here as it was while the page behind it does not have it any more: the receipt speaks of it.
  let is = $state.raw(untrack(() => things.find((x) => x.id === id)) || null);
  $effect(() => { const now = things.find((x) => x.id === id); if (now) is = now; });

  let writes = $state(false), text = $state(''), busy = $state(''), wrong = $state(''), saved = $state(false), asks = $state(false), receipt = $state(null), large = $state(false);
  let place = $derived(is?.project ? is.team : ''); // what they choose stands there at once, until it is refused
  const kept = $derived(is?.kind === 'kept');

  async function change(what) {
    busy = 'change'; wrong = ''; saved = false;
    try { is = await ask(`/mine/${encodeURIComponent(id)}`, 'PATCH', what); writes = false; saved = true; onchanged(); }
    catch (e) { wrong = e.message; is = { ...is }; }
    busy = '';
  }
  const words = () => { if (busy || !text.trim()) return; if (text.trim() === is.text) writes = false; else change({ text: text.trim() }); };
  async function forget() {
    busy = 'forget'; wrong = '';
    try { receipt = await ask(`/mine/${encodeURIComponent(id)}`, 'DELETE'); onchanged(); }
    catch (e) { wrong = e.message; }
    busy = '';
  }
  const title = $derived(receipt ? t.forgotten : !is ? t.notThere : asks ? t.forgetSure : kept ? t.kept : t.one);
  const kicker = $derived(!is || receipt ? '' : (kept ? t.shownBy : t.saidTo)(whoOf(is, chatOf(is.chat)), when(is.at, Date.now(), lang)));
</script>

<Sheet {title} {kicker} fixed={writes} {onclose} data-testid="own">
  {#if receipt}<Receipt {receipt} />
  {:else if !is}<Empty title={t.notThere}>{t.notThereWhy}</Empty>
  {:else}
    {#if writes}<Words bind:value={text} onsave={words} />
    {:else if kept}<Markdown text={is.text} />
    {:else}<p class="said" dir="auto">{is.text}</p>{/if}
    {#if asks}<p class="how">{t.forgetHow}</p>
    {:else if !writes}
      {#if is.files?.length}<p class="files"><Button onclick={() => (large = true)}>{w.home.files(is.files.length)}</Button></p>{/if}
      {#if !kept}<Where bind:value={place} name={is.team} disabled={!!busy} onchange={(team) => change({ team })} />{/if}
      <p class="how" role="status">{saved ? t.saved : ''}</p>
    {/if}
    {#if wrong}<Trouble title={asks ? t.notForgotten : t.notSaved} why={wrong} />{/if}
  {/if}
  {#snippet actions()}
    {#if receipt || !is}<Button full onclick={onclose}>{t.good}</Button>
    {:else if asks}<Button full busy={busy === 'forget'} onclick={forget}>{busy === 'forget' ? t.forgetting : t.forgetYes}</Button><Button onclick={() => { asks = false; wrong = ''; }}>{t.keepIt}</Button>
    {:else if writes}<Button full busy={busy === 'change'} disabled={!text.trim()} onclick={words}>{busy === 'change' ? t.saving : t.save}</Button><Button onclick={() => { writes = false; wrong = ''; }}>{t.cancel}</Button>
    {:else}
      {#if !kept}<Button onclick={() => { text = is.text; writes = true; saved = false; wrong = ''; }}>{t.change}</Button>{/if}
      {#if is.chat && is.message}<Button onclick={() => onmessage(is.chat, is.message)}>{w.library.toMessage}</Button>{/if}
      <Button onclick={() => { asks = true; wrong = ''; saved = false; }}>{t.forget}</Button>
    {/if}
  {/snippet}
</Sheet>
{#if large}<Shown title={t.kept} files={is.files} at={`/api/v1/kept/${encodeURIComponent(id)}/files/`} first={Math.max(0, lyingOf(is.files).findIndex((f) => f.shows))} onclose={() => (large = false)} />{/if}

<style>
  .said { margin: 0 0 var(--s4); padding-inline-start: var(--s3); border-inline-start: 6px solid var(--sun); font-size: var(--name); line-height: 1.4; white-space: pre-line; }
  .files { margin: var(--s3) 0; }
  .how { margin-top: var(--s3); color: var(--soft); }
</style>
