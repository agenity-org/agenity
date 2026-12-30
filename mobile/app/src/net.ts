// For the tests of the screens in a browser.
export const net = {
  online: () => navigator.onLine,
  /** Calls when that changes. What it returns ends it. */
  heard(change: (online: boolean) => void) {
    const say = () => change(navigator.onLine);
    for (const kind of ['online', 'offline']) addEventListener(kind, say);
    return () => { for (const kind of ['online', 'offline']) removeEventListener(kind, say); };
  },
};
