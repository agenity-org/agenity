// What there is to look at in a file, by its name alone.

export const PICTURES = new Map(Object.entries({
  avif: 'image/avif', bmp: 'image/bmp', gif: 'image/gif', ico: 'image/x-icon', jpeg: 'image/jpeg', jpg: 'image/jpeg', png: 'image/png', svg: 'image/svg+xml', webp: 'image/webp',
}));
export const ending = (path) => path.split('.').at(-1).toLowerCase();

/** What there is to look at in a file: "page", "picture", "words", or "" for nothing. */
export const looksLike = (path) => (PICTURES.has(ending(path)) ? 'picture' : /\.html?$/i.test(path) ? 'page' : /\.(md|markdown)$/i.test(path) ? 'words' : '');
