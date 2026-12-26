<!--
  WsStart — what a person sees who has no agents: what an agent is, what starting one
  asks for, and the one button. It stands in place of the empty panes, on every tab
  that shows agents.
-->
<script>
  let { onstart = () => {} } = $props();
</script>

<section class="start" aria-labelledby="ws-start-title" data-testid="ws-start">
  <div class="card">
    <h1 id="ws-start-title">Start your agents</h1>
    <p>An agent works for you in a terminal of its own: it reads your code, changes it, runs it and tells you what it did. Several of them can work as a team.</p>
    <ol>
      <li><b>Choose a team</b>, or one agent alone.</li>
      <li><b>Say where the code is:</b> a repository, its address, or a new one.</li>
      <li><b>Connect your Claude account.</b> You need to do that only once.</li>
    </ol>
    <button class="go" onclick={() => onstart()}>Start agents</button>
  </div>
</section>

<style>
  .start { flex: 1 1 auto; min-height: 0; overflow: auto; display: flex; padding: 1.5rem 1rem; }
  .card { margin: auto; max-width: 34rem; padding: 1.75rem 2rem; background: var(--calm-surface); border: 1px solid var(--calm-border); border-radius: 14px; color: var(--calm-fg); line-height: 1.55; }
  h1 { margin: 0 0 0.6rem; font-size: 1.45rem; font-weight: 700; letter-spacing: -0.01em; }
  p { margin: 0 0 1rem; color: var(--calm-fg-muted); }
  ol { margin: 0 0 1.4rem; padding-left: 1.3rem; }
  li { margin: 0.35rem 0; }
  .go { min-height: 44px; padding: 0 1.4rem; border: 0; border-radius: 10px; background: linear-gradient(135deg, var(--calm-accent), color-mix(in srgb, var(--calm-accent-2) 60%, var(--calm-accent))); color: #06121f; font: inherit; font-weight: 700; cursor: pointer; }
  .go:focus-visible { outline: 3px solid var(--calm-accent); outline-offset: 3px; }
  @media (max-width: 480px) { .card { padding: 1.25rem 1.1rem; } .go { width: 100%; } }
</style>
