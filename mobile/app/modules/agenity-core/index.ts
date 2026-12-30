import { NativeModule, requireNativeModule } from 'expo';

type Heard = { state(e: { state: string; why: string }): void; news(e: { kind: string; data: string }): void };

declare class AgenityCore extends NativeModule<Heard> {
  isCode(link: string): boolean;
  languageName(code: string, inThe: string): string;
  connect(link: string, name: string): Promise<string>;
  open(connection: string): void;
  ask(method: string, path: string, body: string): Promise<{ status: number; text: string }>;
  sleep(): void;
  wake(): void;
  close(): void;
}

export default requireNativeModule<AgenityCore>('AgenityCore');
