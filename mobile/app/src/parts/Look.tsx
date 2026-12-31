// Look: something that an agent shows the person (docs/adr/0031). They keep it for the project, for themselves, or not at
// all; then it says where it lies. A file is looked at on the computer: an agent made it, and the app runs nothing of it.
import { useState } from 'react';
import { View } from 'react-native';
import t from '../../../../web/src/words/home.js';
import { keepIt, type Item } from '../home';
import { SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Card } from './Card';
import { Text } from './Text';
import { Words } from './Words';

type Whom = 'project' | 'me' | 'nobody';
/** What has become of it, in one sentence. */
export const keptAs = (l: Item) => (l.how === 'kept' ? `${t.keptProject} ${l.where || t.inRepo}` : l.how === 'kept for me' ? w.places.keptMe : t.notKept);
const useStyles = styles((c) => ({ all: { gap: SPACE[2] }, wrong: { color: c.red } }));
/** Without who it stands in the chat, which shows that and the words already. */
export function Look({ l, who = '', when = '', past, onkept }: { l: Item; who?: string; when?: string; past?: boolean; onkept?(is: Item): void }) {
  const s = useStyles(), [waits, setWaits] = useState<Whom | ''>(''), [done, setDone] = useState<Item | null>(null), [wrong, setWrong] = useState('');
  async function keep(whom: Whom) {
    if (waits) return;
    setWaits(whom); setWrong('');
    const got = await keepIt(l.id, whom);
    setWaits(''); setWrong(got.error);
    if (got.item) { setDone(got.item); onkept?.({ ...l, ...got.item }); } // also when another device was faster: then it says what is so
  }
  const choice = (whom: Whom, words: string, full = false) => <Button full={full} busy={waits === whom} disabled={!!waits && waits !== whom} onPress={() => keep(whom)}>{waits === whom ? t.keeping : words}</Button>;
  return (
    <Card testID="look" actions={past || done ? undefined : <>{choice('project', t.keepProject, true)}{choice('me', t.keepMe)}{choice('nobody', t.keepNo)}</>}>
      <View style={s.all}>
        {who ? <><Text of="small" soft>{t.of(who, when)}</Text><Words text={l.text} repo={l.repo} /></> : null}
        {l.files?.length ? <Text of="small" soft>{`${l.files.map((f) => f.name).join(', ')}. ${w.places.onlyComputer(l.files.length)}`}</Text> : null}
        {done ? <Text of="strong" role="status">{keptAs(done)}</Text> : null}
        {wrong ? <Text of="strong" role="alert" style={s.wrong}>{wrong}</Text> : null}
      </View>
    </Card>
  );
}
