import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback, useMemo, useState } from 'react';
import { FlatList, RefreshControl, View } from 'react-native';
import { Bar } from '../../../parts/Bar';
import { Card } from '../../../parts/Card';
import { Empty } from '../../../parts/Empty';
import { Face } from '../../../parts/Face';
import { LineNote } from '../../../parts/LineNote';
import { Text } from '../../../parts/Text';
import { Waiting } from '../../../parts/Waiting';
import { loadChats, loadProjects, projectsOf, useApp } from '../../../store';
import { SIZE, SPACE, styles } from '../../../theme';
import { w } from '../../../words';
import { isIn, worked } from '../../../work';

const useStyles = styles(() => ({ one: { marginHorizontal: SIZE.side, marginTop: SPACE[3] }, faces: { flexDirection: 'row', gap: SPACE[1], marginTop: SPACE[1] }, none: { padding: SIZE.side } }));
const MOST = 5;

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
      ListEmptyComponent={<View style={s.none}>{chats ? <Empty title={w.projects.none}>{w.projects.noneWhy}</Empty> : <Waiting what={w.projects.what} />}</View>}
    />
  );
}

function Project({ name }: { name: string }) {
  const s = useStyles(), router = useRouter();
  const chats = useApp((a) => a.chats), progress = useApp((a) => a.progress[name]);
  const team = (chats ?? []).filter((c) => c.team === name), p = useMemo(() => worked(progress), [progress]);
  const works = progress?.tickets?.filter((t) => isIn(t, 'in-progress')).length ?? 0, fresh = team.reduce((n, c) => n + c.unread, 0);
  return (
    <View style={s.one}>
      <Card title={name} testID="project-card" onPress={() => router.push({ pathname: '/project/[name]', params: { name } })}>
        {p?.all ? <Bar label={w.projects.done(p.done, p.all, p.unit)} part={p.done / p.all} says={works ? w.projects.working(works) : ''} />
          : <Text of="small" soft>{progress ? (progress.error ? w.projects.unread : w.projects.noTickets) : ' '}</Text>}
        {fresh ? <Text of="small">{w.projects.fresh(fresh)}</Text> : null}
        <View style={s.faces} role="img" aria-label={w.projects.agents(team.length)}>{team.slice(0, MOST).map((c) => <Face key={c.name} of={c} size={30} />)}</View>
      </Card>
    </View>
  );
}
