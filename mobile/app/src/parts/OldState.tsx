// How far a project is, from an Agenity of before every moment was kept: what is left over the time, and its pace.
import { useFocusEffect } from 'expo-router';
import { useCallback, useMemo } from 'react';
import { View } from 'react-native';
import { loadProgress, useApp } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { paceOf, worked } from '../work';
import { Bar } from './Bar';
import { Empty } from './Empty';
import { Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';
import { Way } from './Way';

const useStyles = styles(() => ({ all: { marginHorizontal: SIZE.side, marginTop: SPACE[4], gap: SPACE[3] } }));
export function OldState({ team }: { team: string }) {
  const s = useStyles(), data = useApp((a) => a.progress[team]), up = useApp((a) => a.line.state === 'up'), p = useMemo(() => worked(data), [data]);
  const load = useCallback(() => { loadProgress(team); }, [team]);
  useFocusEffect(useCallback(() => { load(); }, [load, up]));
  return (
    <View style={s.all}>
      <Text of="small" soft>{w.places.old}</Text>
      {p?.all ? <><Bar label={w.project.how} part={p.done / p.all} says={w.projects.done(p.done, p.all, p.unit)} more={paceOf(p)} />{p.left.length > 1 ? <Way p={p} /> : null}</>
        : data?.error ? <Trouble title={w.projects.unread} why={data.error} onagain={load} /> : data ? <Empty title={w.projects.noTickets}>{w.project.noTickets}</Empty> : <Waiting what={w.projects.what} />}
    </View>
  );
}
