// For the tests of the screens in a browser.
const KEY = 'last ';
export const memory = {
  read<T>(what: string): T | null { try { return JSON.parse(localStorage.getItem(KEY + what) ?? 'null') as T | null; } catch { return null; } },
  write(what: string, is: unknown) { localStorage.setItem(KEY + what, JSON.stringify(is)); },
  forget() { for (const key of Object.keys(localStorage)) if (key.startsWith(KEY)) localStorage.removeItem(key); },
};
