// For the tests of the screens in a browser.
export const safe = {
  get: (key: string): string | null => localStorage.getItem(key),
  set: (key: string, value: string) => localStorage.setItem(key, value),
  remove: async (key: string) => localStorage.removeItem(key),
};
