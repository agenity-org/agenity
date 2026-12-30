import { NativeModule, requireNativeModule } from 'expo';

type Heard = { state(e: { state: string; why: string }): void; news(e: { kind: string; data: string }): void; net(e: { online: boolean }): void };

declare class AgenityCore extends NativeModule<Heard> {
  isCode(link: string): boolean;
  languageName(code: string, inThe: string): string;
  connect(link: string, name: string): Promise<string>;
  giveUp(): void;
  open(connection: string): void;
  ask(method: string, path: string, body: string): Promise<{ status: number; text: string }>;
  sound(path: string, kind: string, before: string, body: Uint8Array, most: number): Promise<{ status: number; body: Uint8Array }>;
  /** newest is when the newest message was written that the person has seen in the list. */
  sleep(newest: string): void;
  wake(): void;
  close(): void;
  /** Whether the phone has a network. It says "net" when that changes. */
  online(): boolean;
  // Only on Android, see closed.native.ts.
  tell(connection: string, quiet: boolean): void;
  tellNoMore(): void;
  askToStayAwake(): void;
}

export default requireNativeModule<AgenityCore>('AgenityCore');
