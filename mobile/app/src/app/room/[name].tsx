// What the agents of a project write each other. One reads it here; who wants to say something
// opens the chat with one of them.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { memo, useEffect, useMemo } from 'react';
import { FlatList, Pressable, View } from 'react-native';
import frame from '../../../../../web/src/words/frame.js';
import { nameColor } from '../../names';
import { Empty } from '../../parts/Empty';
import { Face } from '../../parts/Face';
import { Head } from '../../parts/Head';
import { LineNote } from '../../parts/LineNote';
import { B, Text } from '../../parts/Text';
import { Waiting } from '../../parts/Waiting';
import { Words } from '../../parts/Words';
import { chatOf, loadRoom, useApp, useCalled, type Said } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { clock, dayOf } from '../../when';
import { w } from '../../words';

const FACE = 36;
const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, list: { paddingHorizontal: SIZE.side, paddingVertical: SPACE[3] }, day: { alignSelf: 'center', marginTop: SPACE[4], marginBottom: SPACE[1] },
  one: { marginTop: SPACE[3] }, top: { minHeight: SIZE.tap, flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, to: { flex: 1 }, words: { paddingStart: FACE + SPACE[2] }, none: { padding: SIZE.side },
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
      <Head title={frame.room} more={name} />
      <LineNote />
      {rows.length ? <FlatList inverted data={rows} keyExtractor={(m) => m.id} contentContainerStyle={s.list} role="log" renderItem={({ item }) => <One m={item} team={name} />} />
        : <View style={s.none}>{all ? <Empty title={w.room.none}>{w.room.noneWhy}</Empty> : up ? <Waiting what={w.room.what} /> : null}</View>}
    </View>
  );
}

const One = memo(function One({ m, team }: { m: Said & { day: string }; team: string }) {
  const s = useStyles(), router = useRouter();
  const chat = useApp((a) => chatOf(a.chats, m.author)), called = useCalled();
  const you = m.author === 'operator', to = (m.recipients ?? []).filter((r) => r !== m.author).map((r) => (r === 'operator' ? w.room.toYou : called(r)));
  const top = <><Face of={{ name: you ? w.room.you : m.author, team, lead: chat?.lead, state: chat?.state }} size={FACE} /><Text of="small" style={!you && { color: nameColor(m.author, s.c.names) }}><B>{you ? w.room.you : called(m.author)}</B></Text><Text of="small" soft style={s.to} numberOfLines={1}>{to.length ? w.room.to(to) : ''}</Text><Text of="tiny" soft>{clock(m.created_at)}</Text></>;
  return (
    <View>
      {m.day ? <Text of="tiny" soft style={s.day}><B>{m.day}</B></Text> : null}
      <View style={s.one}>
        {chat ? <Pressable style={s.top} role="button" onPress={() => router.push({ pathname: '/chat/[name]', params: { name: m.author } })}>{top}</Pressable> : <View style={s.top}>{top}</View>}
        <View style={s.words}><Words text={m.body} /></View>
      </View>
    </View>
  );
});
