// The texts of the app, in this one folder. What the parts say is the page's (web/src/words), but for what only a phone would
// say otherwise. A sentence with a number or a name in it is a function, because another language puts them somewhere else.
import page from '../../../../web/src/words/parts.js';
import hearing from './hearing';
import live from './live';
import * as screens from './screens';

export { does } from './parts';

export const w = {
  ...screens, hearing, live,
  parts: { ...page, slow: 'This takes longer than usual. Agenity has not answered yet, and the app goes on asking.' },
};
