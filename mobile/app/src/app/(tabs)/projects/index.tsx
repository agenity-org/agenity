import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback, useMemo, useState } from 'react';
import { FlatList, Pressable, RefreshControl, Text, View } from 'react-native';
import { Bar, LineNote } from '../../../parts/basics';
import { Face } from '../../../parts/Face';
import { loadChats, loadProjects, projectsOf, useApp } from '../../../store';
import { styles } from '../../../theme';
import { isIn, worked } from '../../../work';

const useStyles = styles((c) => ({
  card: { backgroundColor: c.card, borderRadius: 18, padding: 18, marginHorizontal: 16, marginTop: 12, gap: 12 }, pressed: { opacity: 0.75 },
  top: { flexDirection: 'row', alignItems: 'center', gap: 10 }, name: { flex: 1, color: c.text, fontSize: 19, fontWeight: '700', letterSpacing: -0.3 },
  faces: { flexDirection: 'row' }, face: { marginLeft: -8, borderRadius: 16, borderWidth: 2, borderColor: c.card, backgroundColor: c.card },
  says: { color: c.quiet, fontSize: 15, lineHeight: 20 }, strong: { color: c.text, fontWeight: '600' }, asks: { color: c.warn, fontWeight: '600' },
  none: { padding: 40 }, noneText: { color: c.quiet, fontSize: 16, lineHeight: 23, textAlign: 'center' },
}));

export default function Projects() {
  const s = useStyles();
  const chats = useApp((a) => a.chats);
  const names = useMemo(() => projectsOf(chats), [chats]);
  const [pulls, pull] = useState(false);
  useFocusEffect(useCallback(() => { loadProjects(); }, []));
  return (
    <FlatList
      data={names} keyExtractor={(n) => n} contentInsetAdjustmentBehavior="automatic" contentContainerStyle={{ paddingBottom: 100 }} ListHeaderComponent={LineNote}
      refreshControl={<RefreshControl refreshing={pulls} onRefresh={async () => { pull(true); await loadChats(); await loadProjects(); pull(false); }} />}
      renderItem={({ item }) => <Project name={item} />}
      ListEmptyComponent={chats ? <View style={s.none}><Text style={s.noneText}>There is no project yet. Tell Agenity in the chat what you want to get done, and it starts one.</Text></View> : undefined}
    />
  );
}

function Project({ name }: { name: string }) {
  const s = useStyles(), router = useRouter();
  const chats = useApp((a) => a.chats), progress = useApp((a) => a.progress[name]);
  const team = (chats ?? []).filter((c) => c.team === name), p = useMemo(() => worked(progress), [progress]);
  const works = progress?.tickets?.filter((t) => isIn(t, 'in-progress')).length ?? 0, fresh = team.reduce((n, c) => n + c.unread, 0);
  return (
    <Pressable role="button" testID="project-card" style={({ pressed }) => [s.card, pressed && s.pressed]} onPress={() => router.push({ pathname: '/project/[name]', params: { name } })}>
      <View style={s.top}>
        <Text style={s.name} numberOfLines={2}>{name}</Text>
        <View style={s.faces} aria-label={`${team.length} ${team.length === 1 ? 'agent' : 'agents'}`}>{team.slice(0, 4).map((c) => <View key={c.name} style={s.face}><Face of={c} size={28} /></View>)}</View>
      </View>
      {p?.all ? <Bar part={p.done / p.all} /> : null}
      <Text style={s.says}>
        {p?.all ? <><Text style={s.strong}>{p.done} of {p.all}</Text> {p.unit} done{works ? ` · ${works} in progress` : ''}</> : progress ? (progress.error ? 'Its tickets cannot be read now.' : 'No tickets yet') : ' '}
        {fresh ? <Text style={s.asks}> · {fresh} new for you</Text> : null}
      </Text>
    </Pressable>
  );
}
