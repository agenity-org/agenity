// Place: one of the five, or State below Home, with its name, the moment that is shown when that is over, and the project.
//
//   title      its name
//   back       it lies below another one, and has the way back
//   top        what stands under its name, above all else
//   which      it shows one project: a way to another one, and what to say where there is none
//   needs      the projects in which an agent needs the person: they have a dot
//   still      what stands in it scrolls by itself
//   past       what it shows while the app shows a moment that is over, where it does not go back in time
//   children
import { useRouter } from 'expo-router';
import type { ReactNode } from 'react';
import { ScrollView, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useCourse } from '../course';
import { useHomeWatched } from '../home';
import { itself, useApp } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { AsOf } from './AsOf';
import { Button } from './Button';
import { Empty } from './Empty';
import { LineNote, Under } from './LineNote';
import { PastBar } from './PastBar';
import { Text } from './Text';
import { Waiting } from './Waiting';
import { useProject, Which } from './Which';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, head: { minHeight: 56, flexDirection: 'row', alignItems: 'center', paddingHorizontal: SIZE.side }, below: { paddingLeft: SPACE[2] }, name: { flex: 1 }, none: { margin: SIZE.side }, in: { flex: 1 },
}));
type Props = { title: string; back?: boolean; top?: ReactNode; which?: boolean; needs?: Set<string>; still?: boolean; past?: string; children: ReactNode };
export function Place({ title, back, top, which, needs, still, past, children }: Props) {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets(), { team, known } = useProject(), above = useApp((a) => itself(a.chats));
  useHomeWatched(false); // it knows the projects, also one whose agents are stopped, and which ticket waits for the person
  const none = which && !team, course = useCourse(which ? team : '');
  const inside = none ? <View style={s.none}>{known ? <Empty title={w.places.noProject} action={above ? <Button full onPress={() => router.push({ pathname: '/chat/[name]', params: { name: above.name } })}>{w.places.talk}</Button> : undefined}>{w.places.noProjectWhy}</Empty> : <Waiting what={w.projects.what} rows={4} />}</View> : children;
  return (
    <View style={s.paper}>
      <PastBar over={s.c.ground} says={past} />
      <View style={[s.head, back && s.below]}>{back ? <Button sign="back" label={w.head.back} onPress={() => (router.canGoBack() ? router.back() : router.replace('/home'))} /> : null}<Text of="title" role="heading" style={s.name}>{title}</Text></View>
      {top}
      {which ? <Which needs={needs} /> : null}
      <LineNote />
      {course?.kept && !course.failed ? <AsOf at={course.at} /> : null}
      <Under>{still ? <View style={s.in}>{inside}</View> : <ScrollView contentInsetAdjustmentBehavior="never" keyboardShouldPersistTaps="handled" contentContainerStyle={{ paddingBottom: edge.bottom + SPACE[6] }}>{inside}</ScrollView>}</Under>
    </View>
  );
}
