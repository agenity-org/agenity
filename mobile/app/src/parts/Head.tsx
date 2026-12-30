// The head of a screen that one goes into: back, who or what it is, and what one can do there.
import { useRouter } from 'expo-router';
import type { ReactNode } from 'react';
import { Pressable, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { Button } from './Button';
import { Text } from './Text';

const useStyles = styles((c) => ({
  head: { backgroundColor: c.ground, borderBottomWidth: 1, borderBottomColor: c.line },
  row: { minHeight: 56, flexDirection: 'row', alignItems: 'center', gap: SPACE[1], paddingHorizontal: SPACE[2], paddingVertical: SPACE[1] },
  who: { flex: 1, minHeight: SIZE.tap, flexDirection: 'row', alignItems: 'center', gap: SPACE[3] }, words: { flex: 1 }, start: { width: SPACE[2] },
}));
export function Head({ title, noback, more, face, right, onPress }: { title: string; noback?: boolean; more?: string; face?: ReactNode; right?: ReactNode; onPress?(): void }) {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const inside = <>{face}<View style={s.words}><Text of="name" numberOfLines={1} role="heading">{title}</Text>{more ? <Text of="tiny" soft numberOfLines={1}>{more}</Text> : null}</View></>;
  return (
    <View style={[s.head, { paddingTop: edge.top }]}>
      <View style={s.row}>
        {noback ? <View style={s.start} /> : <Button sign="back" label={w.head.back} onPress={() => (router.canGoBack() ? router.back() : router.replace('/home'))} />}
        {onPress ? <Pressable style={s.who} onPress={onPress} role="button">{inside}</Pressable> : <View style={s.who}>{inside}</View>}
        {right}
      </View>
    </View>
  );
}
