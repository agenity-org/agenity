<!-- How: chat or Inbox? The one rule by which the daemon decides it, and what it makes of each thing that happens (docs/adr/0065). -->
<script>
  import MessageSign from '../../parts/MessageSign.svelte';
  import { w } from '../../words/index.js';
  const h = w.inbox.how;
</script>

<div class="how" data-testid="in-how">
  <ol role="list">
    {#each [h.first, h.second, h.third] as s (s.of)}
      <li><p class="soft">{s.of}</p><h2>{s.asks}</h2><p class="then">{s.then}</p><p>{s.why}</p></li>
    {/each}
  </ol>
  <table>
    <thead><tr><th scope="col">{h.what}</th><th scope="col">{h.where}</th><th scope="col">{h.reason}</th></tr></thead>
    <tbody>
      {#each h.examples as e (e.what)}
        <tr><td>{e.what}</td><td><span class="at">{#if e.kind}<MessageSign kind={e.kind} />{/if}<b>{h.places[e.at]}</b>{#if e.kind}<span>{w.parts.messages[e.kind]}</span>{/if}</span></td><td>{e.why}</td></tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .how { display: grid; gap: var(--s5); }
  ol { display: grid; grid-template-columns: repeat(auto-fit, minmax(15rem, 1fr)); gap: var(--s3); margin: 0; padding: 0; list-style: none; }
  ol li { padding: var(--s4); border: 1px solid var(--line); border-radius: var(--round); }
  h2 { margin-block: 2px var(--s2); font-size: var(--text); }
  .then { font-size: 1.25rem; font-weight: var(--w-head); }
  .soft { color: var(--soft); font-size: var(--small); }
  table { width: 100%; border-collapse: collapse; }
  th { color: var(--soft); font-size: var(--small); font-weight: var(--w-strong); }
  th, td { padding: var(--s3) var(--s3) var(--s3) 0; border-block-end: 1px solid var(--line); text-align: start; vertical-align: top; }
  th:nth-child(2) { width: 13rem; }
  .at { display: inline-flex; flex-wrap: wrap; align-items: center; gap: var(--s1) var(--s2); }
  @media (max-width: 719px) {
    table, tbody, tr, td { display: block; }
    thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    tr { padding-block: var(--s3); border-block-end: 1px solid var(--line); }
    td { padding: 2px 0; border: 0; }
  }
</style>
