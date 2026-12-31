// The language of these texts, and the way it is read. In a file of its own, because dates in the texts need it too.
export const lang = 'en';
export const dir = 'ltr';

/** A name in the middle of a sentence: "on the built-in Git server". */
export const within = (name) => name?.replace(/^The(?= )/, 'the') ?? '';
