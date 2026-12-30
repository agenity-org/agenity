import { useRouter } from 'expo-router';
import { useState } from 'react';
import { FlatList, Platform, Pressable, RefreshControl, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { LineNote, Round } from '../../../parts/basics';
import { Offer } from '../../../parts/Offer';
import { Face } from '../../../parts/Face';
import { itself, loadChats, titleOf, useApp, type Chat } from '../../../store';
import { styles } from '../../../theme';
import { talkWith } from '../../../voice/talk';
import { when } from '../../../when';

const useStyles = styles((c) => ({
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 16, paddingVertical: 11, backgroundColor: c.ground },
  pressed: { backgroundColor: c.chip },
  middle: { flex: 1, gap: 2 }, top: { flexDirection: 'row', alignItems: 'baseline', gap: 8 },
  name: { flexShrink: 1, color: c.text, fontSize: 17, fontWeight: '600' }, team: { flex: 1, color: c.quiet, fontSize: 14 },
  time: { color: c.quiet, fontSize: 13 }, timeNew: { color: c.link, fontWeight: '600' },
  below: { flexDirection: 'row', alignItems: 'center', gap: 8 }, last: { flex: 1, color: c.quiet, fontSize: 15, lineHeight: 20 }, lastNew: { color: c.text },
  count: { minWidth: 22, height: 22, borderRadius: 11, paddingHorizontal: 6, backgroundColor: c.blue, alignItems: 'center', justifyContent: 'center' }, countText: { color: c.onBlue, fontSize: 13, fontWeight: '700' },
  line: { height: 1, marginLeft: 76, backgroundColor: c.line },
  none: { padding: 40, alignItems: 'center' }, noneText: { color: c.quiet, fontSize: 16, lineHeight: 23, textAlign: 'center' },
  talk: { position: 'absolute', right: 18, borderRadius: 31, shadowColor: '#000', shadowOpacity: 0.22, shadowRadius: 12, shadowOffset: { width: 0, height: 4 }, elevation: 6 },
}));

export default function Chats() {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets();
  const chats = useApp((a) => a.chats);
  const [pulls, pull] = useState(false);
  const above = itself(chats);
  // Agenity itself is always the first: one begins there.
  const all = chats ? [...chats.filter((c) => c.itself), ...chats.filter((c) => !c.itself)] : [];
  return (
    <View style={{ flex: 1 }}>
      <FlatList
        data={all} keyExtractor={(c) => c.name} contentInsetAdjustmentBehavior="automatic" contentContainerStyle={{ paddingBottom: 110 }}
        ListHeaderComponent={<><LineNote /><Offer /></>} ItemSeparatorComponent={() => <View style={s.line} />}
        refreshControl={<RefreshControl refreshing={pulls} onRefresh={async () => { pull(true); await loadChats(); pull(false); }} />}
        ListEmptyComponent={chats ? <View style={s.none}><Text style={s.noneText}>There is nobody to talk with yet. Open Agenity on your computer and tell it what you want to get done.</Text></View> : undefined}
        renderItem={({ item }) => <One chat={item} onPress={() => router.push({ pathname: '/chat/[name]', params: { name: item.name } })} />}
      />
      {above ? (
        <View style={[s.talk, { bottom: Platform.OS === 'ios' ? edge.bottom + 16 : 20 }]}>
          <Round icon="wave" label="Talk with Agenity live" size={62} color={s.c.onBlue} ground={s.c.blue} onPress={() => { talkWith(above.name, true); router.push('/live'); }} />
        </View>
      ) : null}
    </View>
  );
}

function One({ chat, onPress }: { chat: Chat; onPress(): void }) {
  const s = useStyles();
  const fresh = chat.unread > 0;
  const last = chat.state === 'works' ? 'Working on it…' : chat.last ? (chat.last.by_person ? 'You: ' : '') + chat.last.text : chat.itself ? 'Ask me how far your projects are' : 'Say what you need';
  return (
    <Pressable onPress={onPress} role="button" testID="chat-row" aria-label={`${titleOf(chat)}${chat.itself ? '' : `, ${chat.team}`}. ${fresh ? `${chat.unread} new. ` : ''}${last}`} style={({ pressed }) => [s.row, pressed && s.pressed]}>
      <Face of={chat} />
      <View style={s.middle}>
        <View style={s.top}>
          <Text style={s.name} numberOfLines={1}>{titleOf(chat)}</Text>
          <Text style={s.team} numberOfLines={1}>{chat.itself ? '' : chat.team}</Text>
          {chat.last ? <Text style={[s.time, fresh && s.timeNew]}>{when(chat.last.at)}</Text> : null}
        </View>
        <View style={s.below}>
          <Text style={[s.last, fresh && s.lastNew]} numberOfLines={2}>{last}</Text>
          {fresh ? <View style={s.count}><Text style={s.countText} allowFontScaling={false}>{chat.unread}</Text></View> : null}
        </View>
      </View>
    </Pressable>
  );
}
