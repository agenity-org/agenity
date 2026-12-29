// The head of a screen that one goes into: back, who or what it is, and what one can do there.
import { useRouter } from 'expo-router';
import type { ReactNode } from 'react';
import { Pressable, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { styles } from '../theme';
import { Round } from './basics';

const useStyles = styles((c) => ({
  head: { backgroundColor: c.card, borderBottomWidth: 1, borderBottomColor: c.line },
  row: { minHeight: 56, flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: 6 },
  who: { flex: 1, minHeight: 44, flexDirection: 'row', alignItems: 'center', gap: 10 }, words: { flex: 1 },
  title: { color: c.text, fontSize: 17, fontWeight: '600' }, more: { color: c.quiet, fontSize: 13, marginTop: 1 },
}));
export function Head({ title, more, face, right, onPress }: { title: string; more?: string; face?: ReactNode; right?: ReactNode; onPress?(): void }) {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  return (
    <View style={[s.head, { paddingTop: edge.top }]}>
      <View style={s.row}>
        <Round icon="back" label="Back" onPress={() => (router.canGoBack() ? router.back() : router.replace('/chats'))} />
        <Pressable style={s.who} disabled={!onPress} onPress={onPress} role={onPress ? 'button' : undefined}>
          {face}
          <View style={s.words}>
            <Text style={s.title} numberOfLines={1} role="heading">{title}</Text>
            {more ? <Text style={s.more} numberOfLines={1}>{more}</Text> : null}
          </View>
        </Pressable>
        {right}
      </View>
    </View>
  );
}
