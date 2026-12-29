// "Deutsch (Österreich)" for "de-AT", in the language itself, so that everybody finds their own.
export function languageName(code: string) {
  try {
    const name = new Intl.DisplayNames([code], { type: 'language' }).of(code);
    if (name && name !== code) return name[0].toLocaleUpperCase(code) + name.slice(1);
  } catch { /* this phone knows no names */ }
  return code;
}
/** That of the phone, when none is chosen. */
export const phoneLanguage = () => { try { return Intl.DateTimeFormat().resolvedOptions().locale; } catch { return 'en-US'; } };
