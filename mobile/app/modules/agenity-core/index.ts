import { NativeModule, requireNativeModule } from 'expo';

type Heard = { state(e: { state: string; why: string }): void; news(e: { kind: string; data: string }): void; net(e: { online: boolean }): void; ends(): void };

declare class AgenityCore extends NativeModule<Heard> {
  isCode(link: string): boolean;
  languageName(code: string, inThe: string): string;
  connect(link: string, name: string): Promise<string>;
  giveUp(): void;
  open(connection: string): void;
  ask(method: string, path: string, body: string): Promise<{ status: number; text: string }>;
  /** GET, and its answer in Base64. */
  picture(path: string): Promise<{ status: number; body: string }>;
  sound(path: string, kind: string, before: string, body: Uint8Array, most: number): Promise<{ status: number; body: Uint8Array }>;
  /** newest is when the newest message was written that the person has seen in the list. */
  sleep(newest: string): void;
  wake(): void;
  close(): void;
  /** Whether the phone has a network. It says "net" when that changes. */
  online(): boolean;
  // What calls the person while nobody looks at the app, see closed.native.ts.
  tell(connection: string, quiet: boolean): void;
  tellNoMore(): void;
  /** Only on Android. */
  askToStayAwake(): void;
  // Only on an iPhone.
  mayTell(): Promise<boolean>;
  count(questions: number): void;
  /** One has left the app and speaks on, with the one of this title. "ends" says that somebody has tapped "End" on its note. */
  stays(title: string, newest: string): void;
  /** What GET /chats has said meanwhile, as it came. */
  hears(chats: string, partner: string): void;
}

export default requireNativeModule<AgenityCore>('AgenityCore');
