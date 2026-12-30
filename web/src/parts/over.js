// Lays a dialog over the page. Gives back what takes it away: the keyboard is then where it was before. A browser does
// that by itself only for a dialog that is closed while it still stands in the page, and Svelte takes it out first.
export function over(dialog) {
  const from = document.activeElement;
  dialog.showModal();
  return () => {
    dialog.close();
    if (!document.activeElement || document.activeElement === document.body) from?.focus?.();
  };
}
