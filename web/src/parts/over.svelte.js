// What lies over the page. Behind the topmost dialog the browser lets nobody reach anything, so what the page says in
// between, as "Saved" or "Sign in again", stands inside of that dialog as long as there is one.
let layers = $state.raw([]);
let words = $state.raw(null);
export const overThePage = {
  /** The snippet with those words. The page shows it itself while nothing lies over it. */
  get words() { return words; }, set words(snippet) { words = snippet; },
  get nothing() { return !layers.length; },
  isTop: (dialog) => !!dialog && layers.at(-1) === dialog,
};

// Lays a dialog over the page. Gives back what takes it away: the keyboard is then where it was before. A browser does
// that by itself only for a dialog that is closed while it still stands in the page, and Svelte takes it out first.
// A menu does not say those words (`says` is false): they stay where they are, below it.
export function over(dialog, says = true) {
  const from = document.activeElement;
  dialog.showModal();
  if (says) layers = [...layers, dialog];
  return () => {
    layers = layers.filter((d) => d !== dialog);
    dialog.close();
    if (!document.activeElement || document.activeElement === document.body) from?.focus?.();
  };
}
