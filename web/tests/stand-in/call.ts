// One call of the page, as the parts of the stand-in get it, and what they give back.
import type { IncomingMessage, ServerResponse } from 'node:http';

/** `path` is without /api/v1: "/inbox/7". */
export type Call = { method: string; path: string; query: URLSearchParams; body: any; req: IncomingMessage; res: ServerResponse };
/** [answer, status], or true when it wrote to call.res itself (a stream), or undefined when it is not its call. */
export type Says = [answer: unknown, status?: number] | true | undefined;
