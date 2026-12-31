<!--
  Asked: what other agents wrote to this one, the newest first, and what of it still waits to be read. One that was read and has no answer
  says nothing: many need none, and nobody knows which. A click shows the whole text.
-->
<script>
  import { calledOf } from '../lib/chats.svelte.js';
  import { ask } from '../lib/setup.js';
  import { w } from '../words/index.js';
  let { name } = $props();
  const f = w.frame;

  let all = $state.raw(null), whole = $state({});
  async function look() {
    const of = name, got = await ask(`/tasks?to=${encodeURIComponent(of)}`).catch(() => null);
    if (of === name && got?.tasks) all = got.tasks;
  }
  $effect(() => { name; all = null; look(); const every = setInterval(() => { if (!document.hidden) look(); }, 5000); return () => clearInterval(every); });
  async function read(t) {
    if (whole[t.id] || !t.text.endsWith(' …')) return;
    const got = await ask(`/tasks/${encodeURIComponent(t.id)}`).catch(() => null);
    const text = got?.input?.parts?.map((p) => p.text || '').join('');
    if (text) whole[t.id] = text;
  }
  const when = (at) => { const t = new Date(at); return t.toDateString() === new Date().toDateString() ? t.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : t.toLocaleDateString([], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }); };
</script>

<section aria-labelledby="asked" data-testid="asked">
  <h2 id="asked">{f.asked}</h2>
  {#if all && !all.length}<p>{f.askedNone}</p>{/if}
  {#each all || [] as t (t.id)}
    <details ontoggle={(e) => e.currentTarget.open && read(t)}>
      <summary><span class="top"><b>{calledOf(t.from)}</b><time datetime={t.createdAt}>{when(t.createdAt)}</time>{#if t.answered || t.unread}<span class="stand" class:waits={!t.answered}>{t.answered ? f.answered : f.unread}</span>{/if}</span><span class="begins">{t.text}</span></summary>
      <p class="whole">{whole[t.id] || t.text}</p>
    </details>
  {/each}
</section>

<style>
  section { max-width: 40rem; margin-top: var(--s5); }
  h2 { margin: 0 0 var(--s2); font-size: var(--name); font-weight: var(--w-head); }
  p { margin: 0; color: var(--soft); }
  details { border-top: 1px solid var(--line); }
  summary { min-height: var(--size-tap); box-sizing: border-box; padding: var(--s2) 0; list-style: none; cursor: pointer; }
  summary::-webkit-details-marker { display: none; }
  .top { display: flex; align-items: baseline; gap: var(--s2); }
  b { font-weight: var(--w-strong); }
  time { color: var(--soft); font-size: var(--small); }
  .stand { margin-inline-start: auto; color: var(--soft); font-size: var(--small); }
  .waits { color: var(--ink); font-weight: var(--w-strong); }
  .begins { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--soft); font-size: var(--small); }
  [open] .begins { display: none; }
  .whole { padding-bottom: var(--s3); color: var(--ink); white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
