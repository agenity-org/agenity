<!--
  WsTried: the first person has tried a sign-in service in this tab, and is back. What came of it stands in the tab in which they began
  (connectors/SignIn), so there is nothing to do here.
-->
<script>
  import Door from '../../frame/Door.svelte';
  import Button from '../../parts/Button.svelte';
  import { w } from '../../words/index.js';
  const t = w.signin;
  // A browser closes only a tab that a page has opened. In any other one the page goes on.
  function closes() { window.close(); if (!window.closed) location.replace(`${location.pathname}#/connectors`); location.reload(); }
</script>

<Door title={t.tried} data-testid="tried">
  <p>{t.triedWhy}</p>
  <Button full onclick={closes}>{t.close}</Button>
</Door>
