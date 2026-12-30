<!--
  HomeView reads the first page from the daemon and shows it: a project, all of them, or the only one there
  is. What is new shows by itself, and it goes with the page through the past (lib/moment.svelte.js).

  Props:
    project            its name, or null for all of them. Without it the one that was chosen here last
    onproject(name)    the person wants another one
    onwork(name)       they want to see what an agent does
    pane               it stands beside others, and not beside the conversation
    hero, state, corner, sheetOf  see Home. The hero stands there only when the project has tickets, else the sentence
-->
<script>
  import { itself, page } from '../../lib/chats.svelte.js';
  import { courseOf, follow } from '../../lib/courses.svelte.js';
  import { onDestroy, untrack } from 'svelte';
  import { onHome, watchHome } from '../../lib/home.svelte.js';
  import { seen } from '../../lib/moment.svelte.js';
  import Home from './Home.svelte';

  let { project = undefined, onproject = () => {}, onwork = () => {}, hero = null, state: charts = null, corner = null, pane = false, sheetOf = undefined } = $props();

  const KEY = 'ws-home';
  let last = $state((() => { try { return localStorage.getItem(KEY); } catch { return null; } })()); // null: all of them
  const chosen = $derived(project === undefined ? last : project);
  function show(name) {
    last = name;
    onproject(name);
    try { if (name === null) localStorage.removeItem(KEY); else localStorage.setItem(KEY, name); } catch {}
  }

  let home = $state.raw(null), trouble = $state('');
  let watch = null;
  $effect(() => {
    home = null;
    watch = watchHome(chosen, (got, why, gone) => {
      if (gone) { show(null); return; }
      if (got) home = got;
      trouble = why;
    }, untrack(seen));
    return () => watch.end();
  });
  $effect(() => watch?.goTo(seen()));
  // In a moment that is over nothing can be answered here.
  $effect(() => { if (!pane) onHome.shows(home ? (home.past ? [] : [...home.questions, ...home.look].map((q) => q.id)) : trouble ? [] : null); });
  onDestroy(() => { if (!pane) onHome.shows([]); });

  const one = $derived(hero && home && !home.all ? home.name : ''), known = $derived(courseOf(one));
  $effect(() => follow(one));
</script>

<Home {home} {trouble} hero={!known || known.course?.many ? hero : null} state={charts} {corner} {sheetOf} {onwork} onproject={show} onchat={(name) => page.showsChat(name || itself()?.name || '')} onsent={() => watch?.again()} />
