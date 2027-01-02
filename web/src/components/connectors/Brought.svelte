<!--
  Brought: with what agents think here and what is no account of the person who looks, in the sheet of the job Models: the subscriptions that the installation
  brings, with what they are used for and who works on them, and the servers with models that a person has connected at an address of their own. Those of the
  person lead to the page My accounts.
-->
<script>
  import Row from '../../parts/Row.svelte';
  import Rows from '../../parts/Rows.svelte';
  import { isBrought, isOwn, KEYS, planOf, SUBS } from '../../lib/accounts.js';
  import { to } from '../../lib/here.svelte.js';
  import { ask, setupChanged } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  import UseOf from '../me/UseOf.svelte';
  import Entry from '../setup/Entry.svelte';
  let subs = $state.raw([]), owners = $state.raw({}), keys = $state.raw([]);
  const t = w.connectors, m = w.setup.models;
  const mine = $derived(subs.filter((s) => !owners[s.id])), brought = $derived(mine.filter((s) => isBrought(s.id))), servers = $derived(keys.filter(isOwn));
  async function look() { const got = await ask(SUBS); subs = got.accounts ?? []; owners = got.owners ?? {}; }
  // What is not known now is not said: the services below stand there in any case.
  const reads = () => Promise.all([look(), ask(KEYS).then((got) => { keys = Array.isArray(got) ? got : got.creds ?? []; })]).catch(() => {});
  $effect(() => { reads(); const every = setInterval(() => look().catch(() => {}), 30000); return () => clearInterval(every); });
  async function sets(call) { try { await call(); } finally { await look(); } }
  const removes = (key) => async () => { await ask(`/setup/models/${encodeURIComponent(key.provider)}`, 'DELETE'); await reads(); setupChanged(); };
</script>

{#each brought as sub (sub.id)}
  <section aria-labelledby="brought-{sub.id}" data-brought={sub.id}>
    <h3 id="brought-{sub.id}">{sub.label || planOf(sub)} <small>{w.setup.fromInstallation}</small></h3>
    {#if sub.ended}<p class="bad">{sub.maker && !sub.sign_in ? m.keyEnded : m.ended}</p>{/if}
    <UseOf {sub} name={sub.label || planOf(sub)} many={mine.length > 1} onset={sets} />
  </section>
{/each}
{#if servers.length}
  <section>
    <h3>{t.job.servers}</h3>
    <Rows label={t.job.servers}>
      {#each servers as key (key.id)}
        {@const who = key.owner || owners[key.id]}
        {#if who}<Entry name={key.label || key.provider_label} about={m.by(who)} remove={key.left ? removes(key) : null} />
        {:else}<Row title={key.label || key.provider_label} more={w.accounts.title} href={to('me', 'accounts', key.id)} />{/if}
      {/each}
    </Rows>
  </section>
{/if}

<style>
  section { margin-block: var(--s3); }
  h3 { margin-bottom: var(--s1); font-size: 1rem; }
  small { color: var(--soft); font-size: var(--small); font-weight: var(--w-text); }
  .bad { color: var(--red); font-weight: var(--w-strong); }
</style>
