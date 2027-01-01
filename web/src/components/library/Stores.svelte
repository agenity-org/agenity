<!--
  Stores: the two databases that can help the Library beside its own (docs/adr/0061), and how it stands with each: connected, being filled, silent, or
  not connected, and then what one can do. A page Connections can place it as it is.

    team
-->
<script>
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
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
  const moves = $derived(!!all?.some((s) => s.state !== 'connected' && !s.why));
  $effect(() => { const again = setInterval(() => { if (!document.hidden) read(); }, moves ? 5000 : 60_000); return () => clearInterval(again); });

  function how(s, what) {
    if (!s) return t.none[what];
    if (s.why) return t.wrong(s.why);
    if (s.state === 'filling') return t.fills(s.waits || 0, say(s.waits || 0)) + t.until[what];
    if (s.state === 'silent') return `${t.silent(s.since ? when(s.since, now, lang) : '')}${t.until[what]} ${t.later}`;
    return t.connected;
  }
</script>

{#if all}
  <section data-testid="library-stores">
    <h2>{t.title}</h2>
    <p class="how">{t.lede}</p>
    <Rows label={t.title}>
      {#each ['relations', 'meaning'] as what (what)}
        {@const s = all.find((s) => s.for === what)}
        <Row title={s?.name || t.name[what]} more={t.does[what]}><p class="state" class:needs={!!s && s.state !== 'connected'}>{how(s, what)}</p></Row>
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
