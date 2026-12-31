<!--
  Further: what one thing leads to over several steps, though no text says both (docs/adr/0061): "which rules does this contract touch, through which
  companies". Each end opens to the way that leads there: every step is a sentence, with its source and its page, and a tap opens it.

    team, id
    onopen    (id) open this place
-->
<script>
  import { untrack } from 'svelte';
  import Button from '../../parts/Button.svelte';
  import Fold from '../../parts/Fold.svelte';
  import Pick from '../../parts/Pick.svelte';
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { about, called, thing } from '../../lib/library.js';
  import { ask } from '../../lib/setup.js';
  import { say, w } from '../../words/index.js';

  let { team, id, onopen = () => {} } = $props();
  const t = w.library, f = t.further, FEW = 8, MANY = 50;

  let to = $state('text'), through = $state(''), has = $state(null), trouble = $state(''), which = $state(-1), turn = 0;
  async function read(limit) {
    const mine = ++turn;
    try { const answer = await ask(about(team, 'ways', { id: thing(id), to, through, limit })); if (mine === turn) { has = answer; trouble = ''; } }
    catch (e) { if (mine === turn) { has = null; trouble = e.message; } }
  }
  $effect(() => { team; id; to; through; untrack(() => { which = -1; has = null; read(FEW); }); });
</script>

<div class="further" data-testid="library-further">
  <div class="asks">
    <Pick label={f.what} value={to} onchange={(v) => (to = v)}>{#each Object.entries(f.to) as [v, name] (v)}<option value={v}>{name}</option>{/each}</Pick>
    <Pick label={f.over} value={through} onchange={(v) => (through = v)}>{#each Object.entries(f.through) as [v, name] (v)}<option value={v}>{name}</option>{/each}</Pick>
  </div>
  <div aria-live="polite">
    {#if trouble}<Trouble title={f.failed} why={trouble} onagain={() => read(FEW)} />
    {:else if !has}<Waiting what={t.relations} rows={3} />
    {:else if !has.ways.length}<p class="soft">{f.nothing}</p>
    {:else}
      {#each has.ways as way, i (i)}
        <Fold title={called(way.to)} says={f.way(way.through ? called(way.through) : '', way.steps.length)} level={4} open={which === i} onopen={(open) => (which = open ? i : -1)}>
          <Rows label={f.wayTo(called(way.to))}>
            {#each way.steps as s, n (n)}
              <Row title={`${called(s.from)} ${t.says[s.kind]} ${called(s.to)}`} more={`${s.page ? `${f.page(s.page)}: ` : ''}“${s.quote}”`} onclick={s.place ? () => onopen(s.place) : undefined} />
            {/each}
          </Rows>
        </Fold>
      {/each}
      {#if has.more}<p class="soft">{f.more(say(has.more))}</p>{#if has.ways.length < MANY}<Button onclick={() => read(MANY)}>{t.more}</Button>{/if}{/if}
    {/if}
    {#each has?.silent || [] as s (s.why)}<p class="soft">{s.why}</p>{/each}
    {#if has}<p class="soft">{f.by(has.by)} {has.ways.length ? f.look : ''}</p>{/if}
  </div>
</div>

<style>
  .asks { display: flex; flex-wrap: wrap; gap: var(--s2); margin: var(--s2) 0 var(--s3); }
  .soft { margin-top: var(--s2); color: var(--soft); font-size: var(--small); }
</style>
