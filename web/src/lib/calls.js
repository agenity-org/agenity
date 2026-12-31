// Every call of the page to its daemon carries the sign-in and says that it is the page. Whether somebody answered goes to line.svelte.js.
// Import it once, before the first call.
import { answered, failed } from './line.svelte.js';

// A gate in front of nobody answers with 502 and up, and in its own words. When the daemon says itself that something else does not answer, it says so in JSON.
const nobody = (r) => r.status >= 502 && !r.headers.get('content-type')?.includes('json');

if (typeof window !== 'undefined' && !window.__chepherdFetchPatched) {
  window.__chepherdFetchPatched = true;
  const _origFetch = window.fetch.bind(window);
  window.fetch = (input, init) => {
    const url = typeof input === 'string' ? input : (input?.url || '');
    const api = url.startsWith('/api/') || url.startsWith('/api-v');
    if (api || url === '/healthz') {
      let tok = '';
      try { tok = localStorage.getItem('chepherd-token') || ''; } catch {}
      init = init || {};
      init.headers = new Headers(init.headers || (typeof input !== 'string' ? input.headers : undefined));
      // A sign-in gate in front answers this with 401. What does not ask for JSON it may
      // send on to a page on another host, and then the call fails without a reason.
      init.headers.set('Accept', 'application/json');
      // By this the daemon knows its own page where the browser does not say it, as an older
      // Safari behind such a gate. A page from somewhere else gets no permission to send it.
      init.headers.set('X-Agenity-Page', '1');
      if (api && tok && !init.headers.has('Authorization')) init.headers.set('Authorization', 'Bearer ' + tok);
    }
    if (!api && url !== '/healthz') return _origFetch(input, init);
    const began = Date.now(), goes = _origFetch(input, init);
    goes.then((r) => (nobody(r) ? failed(began) : answered()), (e) => { if (e?.name !== 'AbortError') failed(began); });
    return goes;
  };
}
