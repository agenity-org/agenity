<!--
  WsItselfWork: Agenity itself in a terminal pane. A person looks at its screen and types nothing into it: the daemon
  types there, and says each time who speaks. What the person writes goes into the line below it, as a message of the
  chat, and a key that is pressed on the screen goes there too. A model that is paid by use has no program and no
  screen: then what it does stands here as text.
-->
<script>
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';
  import WidgetTerminal from '../v08/widgets/WidgetTerminal.svelte';
  import AboveTerminal from './AboveTerminal.svelte';
  import { asMessage, chatAddress, onNews } from '../../lib/chats.svelte.js';
  import { ITSELF, askModel, nowOf, onWhat, readItself, seenItself } from '../../lib/itself.svelte.js';
  import { answeredAt, draft, idAt, writer } from '../../lib/written.svelte.js';

  let { node, refused = '', begins, ends } = $props();
  const is = $derived(seenItself()), a = w.agent;

  // ---- without a program ----
  let steps = $state([]);
  let paper = $state(null);
  async function look() {
    const { got } = await readItself();
    if (!got?.steps || got.steps.at(-1)?.at === steps.at(-1)?.at) return;
    const atEnd = !paper || paper.scrollTop + paper.clientHeight >= paper.scrollHeight - 40;
    steps = got.steps;
    if (atEnd) requestAnimationFrame(() => paper?.scrollTo(0, paper.scrollHeight));
  }
  $effect(() => {
    if (!is?.paid) return;
    look();
    const quiet = onNews(look), every = setInterval(look, 2000);
    return () => { quiet(); clearInterval(every); };
  });

  // ---- what the person writes ----
  const typed = draft(`to ${ITSELF}`); // the same words as in the conversation with it
  let line = $state(null);
  let trouble = $state('');
  let sends = $state(false);
  async function send(e) {
    e.preventDefault();
    const words = typed.value.trim();
    if (!words || sends) return;
    sends = true;
    trouble = '';
    try {
      const r = await fetch(chatAddress(ITSELF, 'messages'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: asMessage(words, undefined, { id: idAt('its work', words), by: writer() }) });
      const says = await r.json().catch(() => ({}));
      if (says.id || says.error) answeredAt('its work');
      if (r.ok && says.id) typed.value = '';
      else trouble = says.error || a.didNot;
    } catch { trouble = a.noLine; }
    sends = false;
  }
  // The key goes to where the keyboard is by then.
  function onkeydown(e) {
    if (e.key.length !== 1 || e.ctrlKey || e.metaKey || e.altKey || e.target.closest('button')) return;
    e.stopPropagation();
    line?.focus();
  }
</script>

<div class="work" data-testid="itself-work">
  {#if is}<AboveTerminal what={onWhat(is)} now={nowOf(is)} off={is.state === 'off'} change={a.changeModel} onchange={() => askModel()} {begins} {ends} />
  {:else}<AboveTerminal now={a.notHere} {begins} {ends} />{/if}
  {#if is?.paid}
    <div class="steps" bind:this={paper} role="log" aria-label={a.steps}>
      <p class="note">{a.noTerminal}</p>
      {#each steps as s, i (s.at + i)}
        {#if s.kind === 'on'}
          <p class="note">{new Date(s.at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}, {s.text}</p>
        {:else}
          <p class="step {s.kind}"><b>{a.step[s.kind] ?? s.kind}</b>{s.text}</p>
        {/if}
      {/each}
    </div>
  {:else if is}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="screen" onkeydowncapture={onkeydown}>
      <WidgetTerminal selectedAgent={ITSELF} sessions={[is]} {node} {refused} looks />
    </div>
  {/if}
  {#if is}
    <form onsubmit={send}>
      <input bind:this={line} bind:value={typed.value} type="text" autocomplete="off" aria-label={a.writeTo} placeholder={a.writeTo} />
      <Button type="submit" disabled={!typed.value.trim() || sends}>{a.send}</Button>
    </form>
    {#if trouble}<p class="trouble" role="status">{trouble}</p>{/if}
  {/if}
</div>

<style>
  .work { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .screen { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .screen > :global(*) { flex: 1; min-height: 0; }
  .steps { flex: 1; min-height: 0; overflow-y: auto; padding: var(--s3); font-family: var(--code); font-size: var(--small); }
  .steps p { margin: 0 0 var(--s3); white-space: pre-wrap; overflow-wrap: anywhere; }
  .note, .step b { color: var(--soft); font-weight: var(--w-text); }
  .step b { display: block; }
  .step.gets { max-height: 9rem; overflow-y: auto; }
  .step.fails, .trouble { color: var(--red); }
  form { flex: 0 0 auto; display: flex; gap: var(--s2); padding: var(--s2) var(--s3); border-top: 1px solid var(--line); }
  input { flex: 1; min-width: 0; min-height: var(--size-tap); padding: 0 var(--s3); border: var(--size-stroke) solid var(--edge); border-radius: 0; background: var(--ground); color: var(--ink); font-size: max(1rem, 16px); }
  input::placeholder { color: var(--soft); opacity: 1; }
  .trouble { flex: 0 0 auto; padding: 0 var(--s3) var(--s2); font-size: var(--small); }
</style>
