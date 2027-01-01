<!--
  Kept: what the person has kept for themselves, of all projects, and where it lies. It is read when they
  open it.

  Props:
    count     how many there are, where that is known
    onsent()  one was taken away
-->
<script>
  import { dropKept, inOneLine, keptForMe, whenWas } from '../../lib/home.svelte.js';
  import Button from '../../parts/Button.svelte';
  import Empty from '../../parts/Empty.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Sheet from '../../parts/Sheet.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { w } from '../../words/index.js';
  import { lyingOf } from './files.js';
  import Shown from './Shown.svelte';

  let { count, onsent = () => {} } = $props();
  const t = w.home;

  let open = $state(false), got = $state(null), wrong = $state(''), sure = $state(''), large = $state(null);
  async function load() {
    const r = await keptForMe();
    wrong = r.error || '';
    if (r.ok) got = r;
  }
  function shut() { open = false; got = null; sure = ''; }
  async function drop(id) {
    if (sure !== id) { sure = id; return; }
    sure = '';
    const no = await dropKept(id);
    await load();
    wrong ||= no;
    onsent();
    if (!wrong && !got?.kept.length) shut(); // that was the last one
  }
</script>

<div class="mine"><Button onclick={() => { open = true; load(); }}>{count === undefined ? t.mine : t.mineCount(count)}</Button></div>

{#if open}
  <Sheet title={t.mine} onclose={shut} data-testid="kept">
    {#if wrong}<Trouble title={t.mineTrouble} why={wrong} onagain={load} />{/if}
    {#if got?.kept.length}
      <p class="soft">{t.mineAt}</p>
      <Rows>
        {#each got.kept as k (k.id)}
          <Row title={inOneLine(k.text)} more={[k.from, k.team, t.keptAt(whenWas(k.noted))].filter(Boolean).join(' · ')}>
            <div class="does">
              {#if k.files?.length}<Button onclick={() => { large = k; }}>{t.files(k.files.length)}</Button>{/if}
              <Button aria-pressed={sure === k.id} onclick={() => drop(k.id)} onblur={() => { sure = ''; }}>{sure === k.id ? t.dropSure : t.drop}</Button>
            </div>
          </Row>
        {/each}
      </Rows>
    {:else if got}<Empty title={t.mineNone} />
    {:else if !wrong}<Waiting what={t.mineWhat} />{/if}
  </Sheet>
{/if}
{#if large}<Shown title={inOneLine(large.text, 80)} files={large.files} at={`/api/v1/kept/${encodeURIComponent(large.id)}/files/`} first={Math.max(0, lyingOf(large.files).findIndex((f) => f.shows))} onclose={() => { large = null; }} />{/if}

<style>
  .mine { margin-top: var(--s4); }
  .soft { font-size: var(--small); color: var(--soft); margin-bottom: var(--s2); }
  .does { display: flex; flex-wrap: wrap; gap: var(--s2); }
</style>
