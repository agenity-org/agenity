// Top: what stands above every place: the one filter, and the picture of the person, behind which is all that has no name in the
// bar. As the page's (web/src/frame/Top.svelte, Filter.svelte). The bell of the page is not here: its number stands at the Inbox.
//
//   place, kinds, one   see ../filter.ts
import { useRouter } from 'expo-router';
import { Pressable, View } from 'react-native';
import t from '../../../../web/src/words/filter.js';
import frame from '../../../../web/src/words/frame.js';
import { PROJECT } from '../../../../web/src/lib/filter.js';
import { useKinds, useOffer, type Kind } from '../filter';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { Icon } from './Icon';
import { ProjectMark } from './ProjectMark';
import { Text } from './Text';

const useStyles = styles((c) => ({
  all: { minHeight: 56, flexDirection: 'row', alignItems: 'center', gap: SPACE[2], paddingStart: SIZE.side, paddingEnd: SPACE[3], paddingVertical: 6, borderBottomWidth: 1, borderBottomColor: c.line },
  pill: { flex: 1, minWidth: 0, minHeight: SIZE.tap, flexDirection: 'row', alignItems: 'center', borderRadius: ROUND.round, backgroundColor: c.tint },
  sign: { paddingStart: 10, paddingEnd: 6, minHeight: SIZE.tap, justifyContent: 'center' }, rest: { flexGrow: 1, flexShrink: 1, minWidth: SIZE.tap, minHeight: SIZE.tap, flexDirection: 'row', alignItems: 'center', justifyContent: 'flex-end', gap: 6, paddingEnd: 10, paddingStart: 4 },
  every: { flexGrow: 1, flexShrink: 1 }, one: { flexShrink: 1, minWidth: 0, flexDirection: 'row', alignItems: 'stretch', marginVertical: 5, borderRadius: ROUND['round-s'], backgroundColor: c.ground },
  name: { flexShrink: 1, minWidth: 0, minHeight: SIZE.tap, marginVertical: -5, flexDirection: 'row', alignItems: 'center', gap: SPACE[2], paddingStart: 10, paddingEnd: 4 }, alone: { paddingEnd: 10 }, words: { flexShrink: 1 },
  out: { width: SIZE.tap, minHeight: SIZE.tap, marginVertical: -5, alignItems: 'center', justifyContent: 'center' }, pressed: { opacity: 0.6 },
  me: { width: SIZE.tap, height: SIZE.tap, alignItems: 'center', justifyContent: 'center' }, face: { width: 36, height: 36, borderRadius: 18, alignItems: 'center', justifyContent: 'center', backgroundColor: c.sun },
}));

export function Top({ place, kinds, one }: { place: string; kinds: Kind[]; one: boolean }) {
  const s = useStyles(), router = useRouter(), { kinds: all, orders, fixed } = useKinds({ place, kinds, one });
  useOffer(place, kinds, one);
  const chosen = all.filter((kind) => kind.chosen && kind.says), [first] = chosen, more = chosen.length - 1, names = [...all, ...orders].map((kind) => kind.label);
  const opens = (kind?: string) => () => router.push({ pathname: '/filter', params: kind ? { kind } : {} });
  return (
    <View style={s.all}>
      <View style={s.pill} role="group" aria-label={t.name}>
        <Pressable onPress={opens()} style={s.sign} accessible={false} aria-hidden tabIndex={-1}><Icon name="filter" size={18} color={s.c.soft} /></Pressable>
        {first ? (
          <View style={s.one} testID="filter-by">
            <Pressable role="button" aria-label={`${first.label}: ${first.says}`} onPress={opens(first.id)} style={({ pressed }) => [s.name, first.id === PROJECT && fixed && s.alone, pressed && s.pressed]}>
              {first.id === PROJECT ? <ProjectMark name={first.value} /> : null}<Text of="strong" numberOfLines={1} style={s.words}>{first.says}</Text>
            </Pressable>
            {first.id === PROJECT && fixed ? null : <Pressable role="button" aria-label={t.out(first.says)} onPress={() => first.take(first.usual)} style={({ pressed }) => [s.out, pressed && s.pressed]}><Icon name="close" size={16} color={s.c.ink} /></Pressable>}
          </View>
        ) : null}
        <Pressable role="button" testID="filter" aria-label={more > 0 ? t.more : t.by(names)} onPress={opens()} style={({ pressed }) => [s.rest, pressed && s.pressed]}>
          {first ? null : <Text of="strong" numberOfLines={1} style={s.every}>{t.every}</Text>}
          {more > 0 ? <Text of="strong">{`+${more}`}</Text> : null}
          <Icon name="down" size={18} color={s.c.ink} />
        </Pressable>
      </View>
      <Pressable role="button" aria-label={frame.mePicture('')} testID="me" onPress={() => router.push('/more')} style={({ pressed }) => [s.me, pressed && s.pressed]}><View style={s.face}><Icon name="person" size={20} color={s.c.onSun} /></View></Pressable>
    </View>
  );
}
