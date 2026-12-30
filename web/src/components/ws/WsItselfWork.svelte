<!--
  WsItselfWork: Agenity itself in a terminal pane. A person looks at its screen and types nothing into it: the daemon
  types there, and says each time who speaks. What the person writes goes into the line below it, as a message of the
  chat, and a key that is pressed on the screen goes there too. A model that is paid by use has no program and no
  screen: then what it does stands here as text.
-->
<script>
  import WidgetTerminal from '../v08/widgets/WidgetTerminal.svelte';
  import { asMessage, chatAddress, onNews } from '../../lib/chats.svelte.js';
  import { ITSELF, askModel, nowOf, onWhat, readItself, seenItself } from '../../lib/itself.svelte.js';

  let { node, refused = '' } = $props();
  const is = $derived(seenItself());

  // ---- without a program ----
  let steps = $state([]);
  let paper = $state(null);
  const BEFORE = { hears: 'It hears', uses: 'It uses', gets: 'The answer to that', says: 'It says', fails: 'It got no answer' };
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
  let text = $state('');
  let line = $state(null);
  let trouble = $state('');
  let sends = $state(false);
  async function send(e) {
    e.preventDefault();
    const words = text.trim();
    if (!words || sends) return;
    sends = true;
    trouble = '';
    try {
      const r = await fetch(chatAddress(ITSELF, 'messages'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: asMessage(words) });
      if (r.ok) text = '';
      else trouble = (await r.json().catch(() => ({}))).error || 'This did not work. Try again.';
    } catch { trouble = 'No connection to Agenity. Try again.'; }
    sends = false;
  }
  // The key goes to where the keyboard is by then.
  function onkeydown(e) {
    if (e.key.length !== 1 || e.ctrlKey || e.metaKey || e.altKey) return;
    e.stopPropagation();
    line?.focus();
  }
</script>

<div class="work" data-testid="itself-work">
  <div class="on">
    {#if is}
      <p><b>{onWhat(is)}</b> <span class:off={is.state === 'off'}>{nowOf(is)}</span></p>
      <button type="button" onclick={() => askModel()}>Change the model</button>
    {:else}
      <p><span>Agenity itself is not here now. It needs a subscription or a source of models that it can run on.</span></p>
    {/if}
  </div>
  {#if is?.paid}
    <div class="steps" bind:this={paper} role="log" aria-label="What Agenity does">
      <p class="note">This model costs per use and has no terminal. What Agenity does with it stands here.</p>
      {#each steps as s, i (s.at + i)}
        {#if s.kind === 'on'}
          <p class="note">{new Date(s.at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}, {s.text}</p>
        {:else}
          <p class="step {s.kind}"><b>{BEFORE[s.kind] ?? s.kind}</b>{s.text}</p>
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
      <input bind:this={line} bind:value={text} type="text" autocomplete="off" aria-label="Write to Agenity" placeholder="Write to Agenity" />
      <button type="submit" disabled={!text.trim() || sends}>Send</button>
    </form>
    {#if trouble}<p class="trouble" role="status">{trouble}</p>{/if}
  {/if}
</div>

<style>
  .work { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .on { flex: 0 0 auto; display: flex; align-items: center; gap: 0.6rem; padding: 0.4rem 0.6rem; border-bottom: 1px solid var(--calm-border); }
  .on p { flex: 1; min-width: 0; margin: 0; font-size: 0.78rem; line-height: 1.4; overflow-wrap: anywhere; }
  .on b { display: block; font-weight: 600; }
  .on span { color: var(--calm-fg-muted); }
  .on .off { color: var(--calm-warn-text); }
  .screen { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .screen > :global(*) { flex: 1; min-height: 0; }
  .steps { flex: 1; min-height: 0; overflow-y: auto; padding: 0.7rem 0.8rem; font-family: ui-monospace, monospace; font-size: 0.78rem; line-height: 1.5; }
  .steps p { margin: 0 0 0.6rem; white-space: pre-wrap; overflow-wrap: anywhere; }
  .note, .step b { color: var(--calm-fg-muted); font-weight: 400; }
  .step b { display: block; }
  .step.gets { max-height: 9rem; overflow-y: auto; }
  .step.fails { color: var(--calm-danger-text); }
  form { flex: 0 0 auto; display: flex; gap: 0.4rem; padding: 0.45rem 0.6rem; border-top: 1px solid var(--calm-border); }
  input { flex: 1; min-width: 0; padding: 0.45rem 0.65rem; background: var(--calm-input); color: var(--calm-fg); border: 1px solid var(--calm-border-strong); border-radius: 8px; font: inherit; font-size: 0.86rem; }
  input::placeholder { color: var(--calm-fg-muted); opacity: 1; }
  button { flex: 0 0 auto; padding: 0.4rem 0.75rem; background: var(--calm-chip); color: var(--calm-fg); border: 1px solid var(--calm-border); border-radius: 8px; font: inherit; font-size: 0.8rem; cursor: pointer; }
  button:hover:not(:disabled) { background: var(--calm-chip-hover); }
  button:disabled { color: var(--calm-fg-muted); cursor: default; }
  :is(button, input):focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 1px; }
  .trouble { flex: 0 0 auto; margin: 0; padding: 0 0.6rem 0.45rem; font-size: 0.78rem; color: var(--calm-danger-text); }
  @media (max-width: 719px) {
    button { min-height: 44px; }
    input { min-height: 44px; font-size: 16px; }
  }
</style>
