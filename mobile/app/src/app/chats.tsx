import { useRouter } from 'expo-router';
import { useState } from 'react';
import { FlatList, Platform, Pressable, RefreshControl, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { Button } from '../parts/Button';
import { Empty } from '../parts/Empty';
import { Face } from '../parts/Face';
import { Head } from '../parts/Head';
import { LineNote } from '../parts/LineNote';
import { Offer } from '../parts/Offer';
import { Text } from '../parts/Text';
import { Trouble } from '../parts/Trouble';
import { Waiting } from '../parts/Waiting';
import { itself, loadChats, titleOf, useApp, wake, type Chat } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { talkWith } from '../voice/talk';
import { when } from '../when';
import { w } from '../words';

const useStyles = styles((c) => ({
  row: { flexDirection: 'row', alignItems: 'center', gap: SPACE[3], paddingHorizontal: SIZE.side, paddingVertical: SPACE[3] }, pressed: { backgroundColor: c.tint },
  middle: { flex: 1, gap: 2 }, top: { flexDirection: 'row', alignItems: 'baseline', gap: SPACE[2] }, name: { flexShrink: 1 }, team: { flex: 1 },
  below: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, last: { flex: 1 }, fresh: { color: c.ink },
  count: { minWidth: 21, minHeight: 21, borderRadius: 11, paddingHorizontal: 5, backgroundColor: c.ink, alignItems: 'center', justifyContent: 'center' }, n: { color: c.ground },
  line: { height: 1, marginStart: SIZE.side + SIZE.tap + SPACE[3], backgroundColor: c.line }, none: { padding: SIZE.side },
  talk: { position: 'absolute', end: SIZE.side },
}));

export default function Chats({ tab }: { tab?: boolean }) {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const chats = useApp((a) => a.chats), line = useApp((a) => a.line), trouble = useApp((a) => a.trouble);
  const [pulls, pull] = useState(false);
  const above = itself(chats);
  // Agenity itself is always the first: one begins there.
  const all = chats ? [...chats.filter((c) => c.itself), ...chats.filter((c) => !c.itself)] : [];
  const none = chats ? <Empty title={w.chats.none}>{w.chats.noneWhy}</Empty>
    : line.state === 'up' && trouble ? <Trouble title={w.chats.trouble} why={trouble} onagain={loadChats} />
    : line.state === 'away' || line.state === 'out' ? <Trouble title={w.chats.trouble} why={line.why} onagain={wake} /> : <Waiting what={w.chats.what} rows={4} />;
  return (
    <View style={{ flex: 1 }}>
      <Head title={w.chats.title} noback={tab} />
      <FlatList
        data={all} keyExtractor={(c) => c.name} contentInsetAdjustmentBehavior="automatic" contentContainerStyle={{ paddingBottom: 110 }}
        ListHeaderComponent={<>{chats ? <LineNote /> : null}<Offer /></>} ItemSeparatorComponent={() => <View style={s.line} />}
        refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={async () => { pull(true); await loadChats(); pull(false); }} />}
        ListEmptyComponent={<View style={s.none}>{none}</View>}
        renderItem={({ item }) => <One chat={item} onPress={() => router.push({ pathname: '/chat/[name]', params: { name: item.name } })} />}
      />
      {above ? <View style={[s.talk, { bottom: Platform.OS === 'ios' ? edge.bottom + SPACE[4] : SPACE[4] }]}><Button full sun sign="wave" label={w.head.talk} size={64} onPress={() => { talkWith(above.name, true); router.push('/live'); }} /></View> : null}
    </View>
  );
}

function One({ chat, onPress }: { chat: Chat; onPress(): void }) {
  const s = useStyles(), fresh = chat.unread > 0;
  const last = chat.state === 'works' ? w.chats.works : chat.last ? (chat.last.by_person ? w.chats.you(chat.last.text) : chat.last.text) : chat.itself ? w.chats.firstItself : w.chats.first;
  return (
    <Pressable onPress={onPress} role="button" testID="chat-row" aria-label={w.chats.row(titleOf(chat), chat.itself ? '' : chat.team, chat.unread, last)} style={({ pressed }) => [s.row, pressed && s.pressed]}>
      <Face of={chat} />
      <View style={s.middle}>
        <View style={s.top}>
          <Text of="strong" style={s.name} numberOfLines={1}>{titleOf(chat)}</Text>
          <Text of="small" soft style={s.team} numberOfLines={1}>{chat.itself ? '' : chat.team}</Text>
          {chat.last ? <Text of="tiny" soft style={fresh && s.fresh}>{when(chat.last.at)}</Text> : null}
        </View>
        <View style={s.below}>
          <Text of="small" soft style={[s.last, fresh && s.fresh]} numberOfLines={2}>{last}</Text>
          {fresh ? <View style={s.count}><Text of="tiny" style={s.n}>{chat.unread}</Text></View> : null}
        </View>
      </View>
    </Pressable>
  );
}
