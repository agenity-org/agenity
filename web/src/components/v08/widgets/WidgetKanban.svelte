<!--
  WidgetKanban: the tickets of a project, which are the issues of its repository on GitHub, GitLab or Gitea.
  Columns: Backlog, In progress, In review, Done, Parked
  Data source: the repository of the selected agent, via /api/v1/kanban, which asks its
  server with the connected account and says in which column an issue is
  (internal/board). The answer is the same for all three.
  Drag a card between columns to update its status/* label. Done is what is closed there: a card
  that is put there is closed, and one that is taken away is open again.

  Deep-link wiring (#665):
    - Listens for `chepherd-ticket-focus` (from TeamTranscript #-clicks),
      scrolls the matching card into view, pulses .highlighted for 2s.
    - Renders "💬 N" badge per card from
      `GET /api/v1/teams/{team}/ticket-mentions` (count of transcript
      messages mentioning #N). Clicking the badge dispatches
      `chepherd-transcript-filter` so the transcript filters to those rows.
-->
<script>
  import { onMount, untrack } from 'svelte';
  import Icon from '../../Icon.svelte';
  import PastBoard from '../../state/PastBoard.svelte';
  import { isPast } from '../../../lib/moment.svelte.js';
  import { want, wanted } from '../../../lib/work.svelte.js';

  let { agent, sessions, team, titled = true } = $props(); // titled: false where the name of the project stands above it

  const API = '/api-v08/v1';
  const TRANSCRIPT_API = '/api/v1';

  const COLUMNS = [
    { id: 'backlog',     label: 'Backlog',     label_val: null,                  color: '#8a97aa' },
    { id: 'in-progress', label: 'In progress', label_val: 'status/in-progress',  color: '#0072F5' },
    { id: 'uat',         label: 'In review',   label_val: 'status/uat',           color: '#f5a623' },
    { id: 'completed',   label: 'Done',        label_val: 'status/completed',     color: '#5cd57f' },
    { id: 'parked',      label: 'Parked',      label_val: 'status/parked',        color: '#888' },
  ];

  const NO_ANSWER = 'Agenity does not answer. Try again in a moment.';

  let issues = $state([]);
  let server = $state('');           // "GitHub", "Gitea at git.example.org"
  let more = $state(false);          // there are others than these
  let loading = $state(false);
  let error = $state('');
  let repoUrl = $state('');
  // Its name as everywhere on the page. Agents without a project have only that of their repository.
  let project = $derived(team && team !== 'default' ? team : repoUrl.replace(/\/+$/, '').split('/').pop().replace(/\.git$/, ''));
  let dragIssue = $state(null);
  let dragOverCol = $state(null);
  let mentionCounts = $state({});    // { "651": 3 }
  let highlightedNum = $state(null); // ticket # currently pulsing
  let cardEls = $state({});          // { 651: <div> } for scroll-into-view

  // Derive the repo from the selected agent.
  $effect(() => {
    const ag = agent || (sessions || []).find(s => !s.exited && s.role !== 'shepherd');
    const url = ag?.repo_url || ag?.github_url || '';
    if (url !== repoUrl) {
      repoUrl = url;
      if (url) loadIssues();
      else { issues = []; error = ''; }
    }
  });

  async function loadIssues() {
    if (!repoUrl) return;
    const of = repoUrl;
    loading = true; error = '';
    try {
      const r = await fetch(`${API}/kanban?repo=${encodeURIComponent(of)}&state=all`);
      const d = await r.json().catch(() => ({}));
      if (of !== repoUrl) return; // another one is shown by now
      if (!r.ok) { error = d.error || NO_ANSWER; issues = []; return; }
      issues = d.issues || [];
      server = d.server || '';
      more = !!d.more;
    } catch { if (of === repoUrl) { error = NO_ANSWER; issues = []; } }
    finally { if (of === repoUrl) loading = false; }
  }

  // Mention counts per ticket # — fetched once on mount, refreshed every 30s.
  // Backend ships GET /api/v1/teams/{name}/ticket-mentions → {"<num>":<count>}.
  // Degrades silently when the endpoint isn't live yet (graceful per #665).
  async function loadMentions() {
    if (!team) return;
    try {
      const r = await fetch(`${TRANSCRIPT_API}/teams/${encodeURIComponent(team)}/ticket-mentions`);
      if (!r.ok) return;
      const j = await r.json();
      if (j && typeof j === 'object') {
        mentionCounts = j;
      }
    } catch {}
  }

  function colIssues(colId) {
    return issues.filter(i => i.column === colId);
  }

  function onDragStart(issue) { dragIssue = issue; }
  function onDragOver(colId) { dragOverCol = colId; }
  function onDragEnd() { dragIssue = null; dragOverCol = null; }

  async function onDrop(colId) {
    if (!dragIssue) return;
    error = '';
    const targetCol = COLUMNS.find(c => c.id === colId);
    if (!targetCol) return;
    const issueNum = dragIssue.number, of = repoUrl;
    if (dragIssue.column === colId) { dragIssue = null; dragOverCol = null; return; }
    try {
      const r = await fetch(`${API}/kanban/move`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          repo: of,
          issue_number: issueNum,
          status_label: targetCol.label_val || null,
        }),
      });
      if (r.ok) {
        if (of === repoUrl) issues = issues.map(i => i.number === issueNum ? { ...i, column: colId } : i);
      } else error = (await r.json().catch(() => ({}))).error || NO_ANSWER;
    } catch { error = NO_ANSWER; }
    dragIssue = null; dragOverCol = null;
  }

  // Click on the "💬 N" badge — ask the transcript to filter to rows
  // mentioning this ticket. We don't expand or scroll; the transcript
  // surfaces its own filter chip with an [×] to clear.
  function onBadgeClick(num, ev) {
    ev?.stopPropagation?.();
    try {
      window.dispatchEvent(new CustomEvent('chepherd-transcript-filter', {
        detail: { repo: repoUrl, num },
      }));
    } catch {}
  }

  // Focus event from transcript: scroll the card into view + pulse highlight.
  function focusCard(num) {
    if (!num) return;
    highlightedNum = num;
    setTimeout(() => {
      const el = cardEls[num];
      if (el && el.scrollIntoView) {
        el.scrollIntoView({ behavior: 'smooth', block: 'center' });
      }
    }, 30);
    setTimeout(() => {
      if (highlightedNum === num) highlightedNum = null;
    }, 2000);
  }

  // The same for the ticket that a link in a message leads to, as soon as its card is here.
  $effect(() => {
    const work = wanted();
    if (!isPast() && work?.ticket && work.repo === repoUrl && !loading && issues.length) untrack(() => { want(null); focusCard(work.ticket); });
  });

  onMount(() => {
    loadMentions();
    const id = setInterval(loadMentions, 30000);
    const onFocus = (ev) => {
      const d = ev.detail || {};
      if (!d.num) return;
      focusCard(d.num);
    };
    window.addEventListener('chepherd-ticket-focus', onFocus);
    return () => {
      clearInterval(id);
      window.removeEventListener('chepherd-ticket-focus', onFocus);
    };
  });

  // When the team prop changes, reload mention counts.
  $effect(() => {
    team;
    loadMentions();
  });
</script>

{#if isPast()}<PastBoard team={team === 'default' ? '' : team} />{:else}
<div class="kanban">
  <div class="toolbar">
    {#if repoUrl}
      <span class="repo-hint" title={repoUrl}>{titled ? project : ''}</span>
    {:else}
      <span class="repo-hint muted">Choose an agent to see the tickets of its project.</span>
    {/if}
    <button class="reload" onclick={loadIssues} title="Load them again" aria-label="Load the tickets again" disabled={loading || !repoUrl}><Icon name="reload" size={16} /></button>
  </div>

  {#if error}
    <p class="err" role="alert" data-testid="kanban-error">{error}</p>
  {/if}

  {#if more && !loading && !error}
    <p class="hint" data-testid="kanban-more">The oldest tickets are not here. They are only at {server}.</p>
  {/if}

  {#if loading}
    <p class="hint">Loading the tickets…</p>
  {:else if issues.length || !error}
    <div class="board">
      {#each COLUMNS as col}
        <div
          class="col"
          class:drop-target={dragOverCol === col.id}
          ondragover={(e) => { e.preventDefault(); onDragOver(col.id); }}
          ondrop={(e) => { e.preventDefault(); onDrop(col.id); }}
          ondragleave={() => { if (dragOverCol === col.id) dragOverCol = null; }}
        >
          <div class="col-head"><i style:background={col.color}></i>
            <span class="col-label">{col.label}</span>
            <span class="col-count">{colIssues(col.id).length}</span>
          </div>
          <div class="col-body">
            {#each colIssues(col.id) as issue (issue.number)}
              <div
                class="card"
                class:highlighted={highlightedNum === issue.number}
                draggable="true"
                bind:this={cardEls[issue.number]}
                data-testid="kanban-card"
                data-issue-num={issue.number}
                ondragstart={() => onDragStart(issue)}
                ondragend={onDragEnd}
              >
                <div class="card-title">{issue.title}</div>
                <div class="card-meta">
                  <span class="card-num">#{issue.number}</span>
                  {#if mentionCounts[String(issue.number)] > 0}
                    <button
                      class="mention-badge"
                      title="Show the messages that name #{issue.number}"
                      data-testid="mention-badge"
                      onclick={(e) => onBadgeClick(issue.number, e)}
                    ><Icon name="chat" size={13} />{mentionCounts[String(issue.number)]}</button>
                  {/if}
                  {#each (issue.labels || []).filter(l => !l.name.startsWith('status/')) as lbl}
                    <span class="label-chip" style="background: #{lbl.color || '555'}">{lbl.name}</span>
                  {/each}
                </div>
              </div>
            {/each}
            {#if colIssues(col.id).length === 0}
              <div class="empty-col">Nothing here</div>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>
{/if}

<style>
  .kanban { display: flex; flex-direction: column; height: 100%; overflow: hidden; background: var(--calm-surface); color: var(--calm-fg); }
  .toolbar { display: flex; align-items: center; gap: 0.5rem; min-height: 44px; padding: 0 0.9rem 0 1.4rem; }
  .repo-hint { flex: 1; font-size: 0.92rem; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .repo-hint.muted { font-weight: 400; color: var(--calm-fg-muted); }
  .reload { display: inline-grid; place-items: center; width: 34px; height: 34px; padding: 0; border: 0; border-radius: 9px; background: transparent; color: var(--calm-fg-muted); cursor: pointer; }
  .reload:hover:not(:disabled) { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .err { margin: 0; padding: 0.4rem 1.4rem; color: var(--calm-danger-text); font-size: 0.86rem; }
  .hint { margin: 0; padding: 0.4rem 1.4rem; color: var(--calm-fg-muted); font-size: 0.86rem; }
  .board { flex: 1; min-height: 0; display: flex; gap: 0.7rem; padding: 0.2rem 1.2rem 1.1rem; overflow-x: auto; overflow-y: hidden; }
  .col { flex: 1 0 200px; display: flex; flex-direction: column; min-height: 0; border-radius: 12px; background: var(--calm-surface-2); }
  .col.drop-target { background: color-mix(in srgb, var(--calm-accent) 12%, var(--calm-surface-2)); }
  .col-head { display: flex; align-items: center; gap: 0.5rem; padding: 0.75rem 0.85rem 0.45rem; font-size: 0.86rem; }
  .col-head i { flex: 0 0 auto; width: 9px; height: 9px; border-radius: 50%; }
  .col-label { font-weight: 600; }
  .col-count { color: var(--calm-fg-muted); font-size: 0.8rem; }
  .col-body { flex: 1; min-height: 0; overflow-y: auto; padding: 0.2rem 0.55rem 0.6rem; display: flex; flex-direction: column; gap: 0.5rem; }
  .empty-col { padding: 0.6rem 0.3rem; color: var(--calm-fg-muted); font-size: 0.82rem; }
  .card { padding: 0.65rem 0.75rem; border: 1px solid var(--calm-border); border-radius: 10px; background: var(--calm-surface); cursor: grab; user-select: none; transition: box-shadow 0.15s, border-color 0.15s; }
  .card:active { cursor: grabbing; }
  .card:hover { border-color: var(--calm-border-strong); box-shadow: var(--calm-shadow-sm); }
  .card.highlighted { border-color: var(--calm-accent); box-shadow: 0 0 0 3px color-mix(in srgb, var(--calm-accent) 30%, transparent); }
  .card-title { font-size: 0.88rem; line-height: 1.4; overflow-wrap: anywhere; }
  .card-meta { display: flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; margin-top: 0.4rem; }
  .card-num { font-size: 0.78rem; color: var(--calm-fg-muted); }
  .mention-badge { display: inline-flex; align-items: center; gap: 0.25rem; padding: 0.1rem 0.45rem; border: 0; border-radius: 7px; background: var(--calm-chip); color: var(--calm-fg-muted); font: inherit; font-size: 0.74rem; cursor: pointer; }
  .mention-badge:hover { background: var(--calm-chip-hover); color: var(--calm-fg); }
  .label-chip { padding: 0.08rem 0.45rem; border-radius: 7px; font-size: 0.72rem; font-weight: 500; color: #fff; }
  @media (max-width: 719px) { .toolbar { padding: 0 0.6rem 0 0.9rem; } .board { padding: 0.2rem 0.7rem 0.8rem; scroll-snap-type: x mandatory; } .col { flex: 0 0 78vw; scroll-snap-align: center; } }
</style>
