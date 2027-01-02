<!--
  Tells: when to tell them. For each kind of thing that comes into the Inbox, whether it stands at Home, counts at the bell, and rings on their phones. A tap
  holds at once; what the daemon does not take goes back to what it was, with the reason. The Inbox itself holds all of it whatever is chosen here.
  What is given to it stands beside the words below the table.
-->
<script>
  import MessageSign from '../../parts/MessageSign.svelte';
  import Trouble from '../../parts/Trouble.svelte';
  import Waiting from '../../parts/Waiting.svelte';
  import { loadChats } from '../../lib/chats.svelte.js';
  import { ask } from '../../lib/setup.js';
  import { w } from '../../words/index.js';
  const t = w.inbox.tells, AT = '/inbox/tells', KINDS = Object.keys(t.kinds), PLACES = Object.keys(t.at);
  let { children } = $props();
  let is = $state.raw(null), no = $state(''), wrong = $state('');
  async function load() {
    no = '';
    try { is = await ask(AT); } catch (e) { no = e.message; }
  }
  load();
  async function sets(kind, at, on) {
    const was = is[kind][at];
    wrong = '';
    is = { ...is, [kind]: { ...is[kind], [at]: on } };
    try { is = await ask(AT, 'PUT', { [kind]: is[kind] }); loadChats(); } catch (e) { wrong = e.message; is = { ...is, [kind]: { ...is[kind], [at]: was } }; }
  }
</script>

{#if no}<Trouble title={t.trouble} why={no} onagain={load} />
{:else if !is}<Waiting what={t.list} rows={6} />
{:else}
  <table data-testid="tells">
    <thead><tr><th scope="col">{t.what}</th>{#each PLACES as at (at)}<th scope="col">{t.at[at]}</th>{/each}</tr></thead>
    <tbody>
      {#each KINDS as kind (kind)}{@const [name, why] = t.kinds[kind]}
        <tr>
          <th scope="row"><span class="kind"><MessageSign {kind} /><span><b>{name}</b><small>{why}</small></span></span></th>
          {#each PLACES as at (at)}<td><label><span class="heard">{t.on(name, t.at[at])}</span><input type="checkbox" checked={is[kind][at]} onchange={(e) => sets(kind, at, e.currentTarget.checked)} /></label></td>{/each}
        </tr>
      {/each}
    </tbody>
  </table>
  {#if wrong}<p class="wrong" role="alert">{wrong}</p>{/if}
  <div class="below"><div class="soft"><p><b>{t.never[0]}</b>: {t.never[1]}</p><p>{t.always}</p></div>{@render children?.()}</div>
{/if}

<style>
  table { width: 100%; margin-bottom: var(--s3); border-collapse: collapse; }
  th, td { padding: var(--s1) var(--s2); border-block-end: 1px solid var(--line); text-align: center; font-weight: var(--w-text); }
  :is(th, td):first-child { padding-inline-start: 0; text-align: start; }
  thead th { color: var(--soft); font-size: var(--small); font-weight: var(--w-strong); }
  .kind { display: flex; align-items: center; gap: var(--s3); }
  b { font-weight: var(--w-strong); }
  small { display: block; color: var(--soft); font-size: var(--small); }
  label { display: grid; place-items: center; min-width: var(--size-tap); min-height: var(--size-tap); cursor: pointer; }
  input { width: 22px; height: 22px; margin: 0; accent-color: var(--sun); cursor: pointer; }
  .wrong { margin-bottom: var(--s3); color: var(--red); font-weight: var(--w-strong); }
  .below { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--s3); }
  .soft { color: var(--soft); font-size: var(--small); }
  @media (max-width: 719px) { small { display: none; } th, td { padding-inline: 0; } .kind { gap: var(--s2); } }
</style>
