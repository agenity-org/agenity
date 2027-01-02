// WaitStrip: how much waits for the person, the first three of it, and the way to all of it in the Inbox. Nothing waits: there is
// no strip. Which kinds stand here is their own choice, and Agenity counts them. As the page's (web/src/parts).
//
//   project   only of this one, '' for all of them
//   count     how many wait, as Home says it: while the Inbox is not there, or cannot be asked now
//   items     and which
import { useRouter } from 'expo-router';
import { Pressable, View } from 'react-native';
import { listAt } from '../../../../web/src/lib/inbox.js';
import type { List } from '../inbox';
import { useReads } from '../reads';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { MessageSign } from './MessageSign';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { marginHorizontal: SIZE.side, marginTop: SPACE[3], gap: SPACE[2], paddingVertical: SPACE[3], paddingHorizontal: SPACE[4], borderWidth: 1, borderColor: c.edge, borderRadius: ROUND.round, backgroundColor: c.warnWash },
  one: { minHeight: SIZE.tap, flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, title: { flex: 1 }, pressed: { opacity: 0.6 },
}));
type One = { id: string; kind: string; title: string };
export function WaitStrip({ project, count, items }: { project: string; count: number; items: One[] }) {
  const s = useStyles(), router = useRouter(), { is } = useReads<List>(listAt({ on: 'home', project }));
  const n = is ? is.all : count, all: One[] = is?.items ?? items;
  if (!n) return null;
  return (
    <View style={s.all} role="region" aria-label={w.parts.waitForYou(n)} testID="waits-for-you">
      <Text of="strong" role="heading">{w.parts.waitForYou(n)}</Text>
      <View role="list">
        {all.slice(0, 3).map((i) => <View key={i.id} role="listitem"><Pressable role="button" onPress={() => router.push(is ? { pathname: '/inbox/[id]', params: { id: i.id } } : '/inbox')} style={({ pressed }) => [s.one, pressed && s.pressed]}><MessageSign kind={i.kind} /><Text numberOfLines={1} style={s.title}>{i.title}</Text></Pressable></View>)}
      </View>
      <Button onPress={() => router.navigate('/inbox')}>{w.parts.allInInbox}</Button>
    </View>
  );
}
