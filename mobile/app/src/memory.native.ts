// What the phone shows at its start, before Agenity has answered. It lies in the folder of the app.
import { Directory, File, Paths } from 'expo-file-system';

const folder = () => new Directory(Paths.document, 'last');
const file = (what: string) => new File(folder(), `${what}.json`);
export const memory = {
  read<T>(what: string): T | null { try { return JSON.parse(file(what).textSync()) as T; } catch { return null; } },
  write(what: string, is: unknown) {
    try {
      const all = folder(), f = file(what);
      if (!all.exists) all.create();
      if (!f.exists) f.create();
      f.write(JSON.stringify(is));
    } catch { /* then it asks again */ }
  },
  forget() {
    for (const one of [folder(), new File(Paths.document, 'last.json')]) try { if (one.exists) one.delete(); } catch { /* it is not there */ } // that file is of an app before 0.37
  },
};
