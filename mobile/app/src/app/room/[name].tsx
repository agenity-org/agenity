// What the agents of a project write each other. One reads it here; who wants to say something
// opens the chat with one of them.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { memo, useEffect, useMemo } from 'react';
import { FlatList, Pressable, Text, View } from 'react-native';
import { LineNote } from '../../parts/basics';
import { Face } from '../../parts/Face';
import { Head } from '../../parts/Head';
import { Words } from '../../parts/Words';
import { chatOf, loadRoom, useApp, type Said } from '../../store';
import { styles } from '../../theme';
import { clock, dayOf } from '../../when';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.card }, list: { padding: 14 }, day: { alignSelf: 'center', color: c.quiet, fontSize: 13, fontWeight: '600', marginTop: 20, marginBottom: 6 },
  one: { flexDirection: 'row', gap: 10, marginTop: 14 }, body: { flex: 1 }, top: { flexDirection: 'row', alignItems: 'baseline', gap: 6, marginBottom: 2 },
  name: { color: c.text, fontSize: 15, fontWeight: '700' }, to: { flex: 1, color: c.quiet, fontSize: 14 }, time: { color: c.quiet, fontSize: 12 },
  none: { flex: 1, justifyContent: 'center', padding: 40 }, noneText: { color: c.quiet, fontSize: 16, lineHeight: 23, textAlign: 'center' },
}));

export default function Room() {
  const s = useStyles();
  const { name } = useLocalSearchParams<{ name: string }>();
  const all = useApp((a) => a.rooms[name]), up = useApp((a) => a.line.state === 'up');
  useEffect(() => {
    if (!up) return;
    loadRoom(name);
    const again = setInterval(() => loadRoom(name), 5000);
    return () => clearInterval(again);
  }, [name, up]);
  const rows = useMemo(() => (all ?? []).filter((m) => m.body?.trim()).map((m, i, list) => ({ ...m, day: list[i + 1] && dayOf(list[i + 1].created_at) === dayOf(m.created_at) ? '' : dayOf(m.created_at) })), [all]);
  return (
    <View style={s.paper}>
      <Head title="Team room" more={name} />
      <LineNote />
      {all && !rows.length ? <View style={s.none}><Text style={s.noneText}>Nobody has written anything here yet.</Text></View>
        : <FlatList inverted data={rows} keyExtractor={(m) => m.id} contentContainerStyle={s.list} role="log" renderItem={({ item }) => <One m={item} team={name} />} />}
    </View>
  );
}

const One = memo(function One({ m, team }: { m: Said & { day: string }; team: string }) {
  const s = useStyles(), router = useRouter();
  const chat = useApp((a) => chatOf(a.chats, m.author));
  const you = m.author === 'operator', to = (m.recipients ?? []).filter((r) => r !== m.author).map((r) => (r === 'operator' ? 'you' : r));
  return (
    <View>
      {m.day ? <Text style={s.day}>{m.day}</Text> : null}
      <View style={s.one}>
        <Face of={{ name: you ? 'You' : m.author, team, lead: chat?.lead }} size={34} />
        <View style={s.body}>
          <Pressable style={s.top} disabled={!chat} role={chat ? 'button' : undefined} onPress={() => router.push({ pathname: '/chat/[name]', params: { name: m.author } })}>
            <Text style={s.name}>{you ? 'You' : m.author}</Text><Text style={s.to} numberOfLines={1}>{to.length ? `to ${to.join(', ')}` : ''}</Text><Text style={s.time}>{clock(m.created_at)}</Text>
          </Pressable>
          <Words text={m.body} />
        </View>
      </View>
    </View>
  );
});
