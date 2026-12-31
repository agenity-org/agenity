// The way to Agenity, as the screens know it. On a phone it is the Go code of mobile/core
// (line.native.ts), in the tests of the screens a plain address (line.web.ts).
export type State = 'calling' | 'up' | 'away' | 'out';
export type Heard = { state(state: State, why: string): void; news(kind: string, data: string): void };
export type Answer = { status: number; text: string };

export interface Line {
  isCode(link: string): boolean;
  /** Uses a code. What it returns opens the line from then on, and belongs in the safe place of the phone. */
  connect(link: string, name: string): Promise<string>;
  /** Ends the connect that runs. Its answer can come all the same. */
  giveUp(): void;
  open(connection: string, heard: Heard): void;
  ask(method: string, path: string, body: string): Promise<Answer>;
  /** Asks for a picture. Its bytes come as Base64, as an Image takes them. */
  picture(path: string): Promise<{ status: number; body: string }>;
  /** Asks for a sound, or sends one. After so many milliseconds it is over, also at Agenity. before is in letters that a header may have. */
  sound(path: string, kind: string, body: Uint8Array, most: number, before?: string): Promise<{ status: number; body: Uint8Array }>;
  /** newest is when the newest message was written that the person has seen in the list. */
  sleep(newest: string): void;
  wake(): void;
  close(): void;
}

import { line } from './here';
export { line };
