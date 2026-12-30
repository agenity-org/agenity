/** What a language is called, in that one or another language. "" when the phone does not know it. */
export const called = (code: string, inThe: string) => new Intl.DisplayNames([inThe], { type: 'language' }).of(code) ?? '';
