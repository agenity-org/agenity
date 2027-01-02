<!--
  Stores: the two databases that can help the Library beside its own (docs/adr/0061), and how it stands with each: connected, being filled, silent, or
  not connected. Each leads to its job at Connectors, where one chooses who does it.

    team
-->
<script>
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { store, STORES } from '../../lib/elsewhere.js';
  import { to } from '../../lib/here.svelte.js';
  import { about, when } from '../../lib/library.js';
  import { onBack } from '../../lib/line.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { lang, say, w } from '../../words/index.js';

  let { team } = $props();
  const t = w.library.stores;

  // One that fails says nothing: the Library above it works without them.
  let all = $state(null), now = $state(Date.now());
  async function read() {
    const of = team, is = await ask(about(of, 'stores')).catch(() => null);
    if (of === team && is?.stores) { all = is.stores; now = Date.now(); }
  }
  $effect(() => { team; all = null; read(); });
  $effect(() => onBack(read));
  const moves = $derived(!!all?.some((s) => !['connected', 'off'].includes(s.state) && !s.why));
  $effect(() => { const again = setInterval(() => { if (!document.hidden) read(); }, moves ? 5000 : 60_000); return () => clearInterval(again); });

  const words = $derived({ say, when: (at) => when(at, now, lang) });
</script>

{#if all}
  <section data-testid="library-stores">
    <h2>{t.title}</h2>
    <p class="how">{t.lede}</p>
    <Rows label={t.title}>
      {#each STORES as what (what)}
        {@const s = all.find((s) => s.for === what)}
        <Row title={s?.name || t.name[what]} more={t.does[what]} href={to('connectors', 'job', what)}><p class="state" class:needs={!!s && !['connected', 'off'].includes(s.state)}>{store(s, what, words)}</p></Row>
      {/each}
    </Rows>
  </section>
{/if}

<style>
  section { margin-top: var(--s5); }
  .how { margin: var(--s1) 0 var(--s3); color: var(--soft); font-size: var(--small); }
  .state { font-size: var(--small); overflow-wrap: anywhere; }
  .needs { font-weight: var(--w-strong); }
</style>
