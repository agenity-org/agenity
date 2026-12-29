// For the tests of the screens in a browser.
const KEY = 'last';
export const memory = {
  read<T>(): T | null { try { return JSON.parse(localStorage.getItem(KEY) ?? 'null') as T | null; } catch { return null; } },
  write(what: unknown) { localStorage.setItem(KEY, JSON.stringify(what)); },
  forget() { localStorage.removeItem(KEY); },
};
