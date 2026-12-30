<!--
  HomeView reads the first page from the daemon and shows it: the project that was chosen last, all of them,
  or the only one there is. What is new shows by itself.

  Props:
    onwork(name)   the person wants to see what an agent does
    hero, state    see Home
-->
<script>
  import { itself, page } from '../../lib/chats.svelte.js';
  import { watchHome } from '../../lib/home.svelte.js';
  import Home from './Home.svelte';

  let { onwork = () => {}, hero = null, state: charts = null } = $props();

  const KEY = 'ws-home';
  let chosen = $state((() => { try { return localStorage.getItem(KEY); } catch { return null; } })()); // null: all of them
  function show(name) {
    chosen = name;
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
    });
    return () => watch.end();
  });
</script>

<Home {home} {trouble} {hero} state={charts} {onwork} onproject={show} onchat={(name) => page.showsChat(name || itself()?.name || '')} onsent={() => watch?.again()} />
