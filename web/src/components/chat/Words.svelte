<!--
  Words: what an agent wrote, with its lists, tables, code and links. The text is only read
  (marked.lexer) and drawn piece by piece, so nothing in it becomes HTML of this page.

  Props:
    text     Markdown
    repo     the address of the repository that #12 leads to, "" for none
    by       the agent that wrote it: what it links to in the built-in Git server, or in its own
             folder, opens here in Agenity (lib/work.svelte.js)
-->
<script>
  import { marked } from 'marked';
  import { page } from '../../lib/chats.svelte.js';
  import { repoHere, workAt } from '../../lib/work.svelte.js';

  let { text = '', repo = '', by = '' } = $props();
  const parts = $derived.by(() => { try { return marked.lexer(text, { gfm: true, breaks: true }); } catch { return [{ type: 'text', text }]; } });
  const web = (to) => (/^(https?:\/\/|mailto:)[^\s]+$/i.test(to || '') ? to : '');
  const at = $derived((repo || repoHere(by)).replace(/\/+$/, ''));
  const tickets = $derived(/^https?:\/\/[^\s"'<>`\\]+$/.test(at) ? at : '');
  /** A text in pieces, so that the numbers of tickets in it become links. */
  const pieces = (words) => (tickets ? words.split(/((?<![\w&/])#\d+\b)/) : [words]);
</script>

{#snippet out(to, inside, plain)}
  {@const work = by && to ? workAt(to, by) : undefined}
  {#if work}<a href={work.ticket ? '#board' : '#changes'} onclick={(e) => { e.preventDefault(); page.showsWork(work); }}>{#if plain === to}{work.name}{:else if inside?.length}{@render line(inside)}{:else}{plain}{/if}</a>{:else if web(to) && work !== null}<a href={web(to)} target="_blank" rel="noopener noreferrer">{#if inside?.length}{@render line(inside)}{:else}{plain}{/if}</a>{:else if inside?.length}{@render line(inside)}{:else}{plain}{/if}
{/snippet}

{#snippet line(list)}{#each list as t}{#if t.type === 'strong'}<strong>{@render line(t.tokens)}</strong>{:else if t.type === 'em'}<em>{@render line(t.tokens)}</em>{:else if t.type === 'del'}<del>{@render line(t.tokens)}</del>{:else if t.type === 'codespan'}<code>{t.text}</code>{:else if t.type === 'br'}<br />{:else if t.type === 'link'}{@render out(t.href, t.tokens, t.text)}{:else if t.type === 'image'}{@render out(t.href, null, t.text || t.href)}{:else if t.type === 'checkbox'}{t.checked ? '☑ ' : '☐ '}{:else if t.tokens?.length}{@render line(t.tokens)}{:else}{#each pieces(t.text ?? t.raw ?? '') as p, i}{#if i % 2}{@render out(`${tickets}/issues/${p.slice(1)}`, null, p)}{:else}{p}{/if}{/each}{/if}{/each}{/snippet}

{#snippet block(list)}
  {#each list as t}
    {#if t.type === 'space' || t.type === 'def'}<!-- nothing to see -->
    {:else if t.type === 'heading'}<p class="head" class:big={t.depth < 3} role="heading" aria-level={Math.min(t.depth + 2, 6)}>{@render line(t.tokens)}</p>
    {:else if t.type === 'code'}<pre tabindex="-1"><code>{t.text}</code></pre>
    {:else if t.type === 'blockquote'}<blockquote>{@render block(t.tokens)}</blockquote>
    {:else if t.type === 'hr'}<hr />
    {:else if t.type === 'list'}
      <svelte:element this={t.ordered ? 'ol' : 'ul'} start={t.ordered && t.start !== 1 ? t.start : undefined}>
        {#each t.items as item}<li class:task={item.task}>{@render block(item.tokens)}</li>{/each}
      </svelte:element>
    {:else if t.type === 'table'}
      <div class="wide"><table>
        <thead><tr>{#each t.header as c}<th style:text-align={c.align}>{@render line(c.tokens)}</th>{/each}</tr></thead>
        <tbody>{#each t.rows as row}<tr>{#each row as c}<td style:text-align={c.align}>{@render line(c.tokens)}</td>{/each}</tr>{/each}</tbody>
      </table></div>
    {:else if t.type === 'text' || t.type === 'checkbox'}<span>{@render line([t])}</span>
    {:else if t.type === 'paragraph'}<p>{@render line(t.tokens)}</p>
    {:else}<p>{t.raw ?? t.text}</p>{/if}
  {/each}
{/snippet}

<div class="words">{@render block(parts)}</div>

<style>
  .words { overflow-wrap: anywhere; }
  .words :global(:is(p, ul, ol, pre, blockquote, .wide)) { margin-bottom: 0.7em; }
  .words > :global(:last-child), li > :global(:last-child), blockquote > :global(:last-child) { margin-bottom: 0; }
  .head { margin-top: 1.1em; font-weight: var(--w-head); line-height: var(--l-head); }
  .head.big { font-size: 1.15em; }
  .words > .head:first-child { margin-top: 0; }
  ul, ol { padding-inline-start: 1.4em; }
  li { margin: 0.25em 0; }
  li.task { list-style: none; margin-inline-start: -1.2em; }
  code { padding: 0.1em 0.3em; background: color-mix(in srgb, currentColor 9%, transparent); font-size: 0.9em; }
  pre { max-width: 100%; overflow-x: auto; padding: var(--s3); border: 1px solid var(--line); background: var(--tint); line-height: 1.5; }
  pre code { padding: 0; background: none; overflow-wrap: normal; }
  a { color: inherit; font-weight: var(--w-strong); text-underline-offset: 3px; }
  blockquote { padding-inline-start: 0.9em; border-inline-start: 4px solid var(--line); }
  hr { height: 1px; margin: 1em 0; border: 0; background: var(--line); }
  .wide { overflow-x: auto; }
  table { border-collapse: collapse; }
  th, td { padding: 0.4em 0; padding-inline-end: 0.8em; border-bottom: 1px solid var(--line); text-align: start; vertical-align: top; overflow-wrap: normal; }
  th { font-weight: var(--w-strong); }
</style>
