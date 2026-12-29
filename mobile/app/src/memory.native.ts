// What the phone shows at its start, before Agenity has answered. It lies in the folder of the app.
import { File, Paths } from 'expo-file-system';

const file = () => new File(Paths.document, 'last.json');
export const memory = {
  read<T>(): T | null { try { return JSON.parse(file().textSync()) as T; } catch { return null; } },
  write(what: unknown) { try { const f = file(); if (!f.exists) f.create(); f.write(JSON.stringify(what)); } catch { /* then it asks again */ } },
  forget() { try { const f = file(); if (f.exists) f.delete(); } catch { /* it is not there */ } },
};
