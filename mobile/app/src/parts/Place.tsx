// Place: one of the five of the bar, or what lies below one: the filter, then its name, the moment that is shown when that is
// over, its parts, and what stands in it. At its foot one can write to Agenity or to an agent (docs/adr/0089).
//
//   title      its name
//   says       a few words beside it: a number with its whole
//   place      its name for the filter; without one there is no filter above it
//   kinds      what else than the project one can filter it by
//   one        it shows one project: what to say where there is none
//   back       it lies below another one, and has the way back
//   action     the main button, in the row of the name
//   tabs       its parts
//   still      what stands in it scrolls by itself
//   past       what it shows while the app shows a moment that is over, where it does not go back in time
//   field      the field to write in stands at the foot
//   children
import { useRouter } from 'expo-router';
import type { ReactNode } from 'react';
import { Platform, ScrollView, View } from 'react-native';
import { KeyboardAvoidingView } from 'react-native-keyboard-controller';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useCourse } from '../course';
import type { Kind } from '../filter';
import { useHomeWatched } from '../home';
import { useProject } from '../project';
import { itself, useApp } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { AsOf } from './AsOf';
import { Button } from './Button';
import { Empty } from './Empty';
import { LineNote, Under } from './LineNote';
import { MessageField } from './MessageField';
import { PastBar } from './PastBar';
import { Text } from './Text';
import { Top } from './Top';
import { Waiting } from './Waiting';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, head: { minHeight: 52, paddingVertical: SPACE[1], flexDirection: 'row', alignItems: 'center', alignContent: 'center', flexWrap: 'wrap', gap: SPACE[2], paddingHorizontal: SIZE.side }, below: { paddingStart: SPACE[2] }, beside: { flexBasis: '60%' }, name: { flexGrow: 1, flexShrink: 1, flexDirection: 'row', flexWrap: 'wrap', alignItems: 'baseline', columnGap: SPACE[3] },
  tabs: { marginBottom: SPACE[2] }, none: { margin: SIZE.side }, in: { flex: 1 },
}));
const NO_KINDS: Kind[] = [];
type Props = { title: string; says?: string; place?: string; kinds?: Kind[]; one?: boolean; back?: boolean; action?: ReactNode; tabs?: ReactNode; still?: boolean; past?: string; field?: boolean; children: ReactNode };
export function Place({ title, says, place, kinds = NO_KINDS, one = false, back, action, tabs, still, past, field, children }: Props) {
  const s = useStyles(), router = useRouter(), edge = useSafeAreaInsets(), { team, known } = useProject(), above = useApp((a) => itself(a.chats));
  useHomeWatched(false); // it knows the projects, also one whose agents are stopped, and which ticket waits for the person
  const none = one && !team, course = useCourse(one ? team : ''), low = Platform.OS === 'ios' ? Math.max(edge.bottom, 10) : back ? Math.max(edge.bottom, 10) : 10; // over the bar of the places
  const inside = none ? <View style={s.none}>{known ? <Empty title={w.places.noProject} action={above ? <Button full onPress={() => router.push({ pathname: '/chat/[name]', params: { name: above.name } })}>{w.places.talk}</Button> : undefined}>{w.places.noProjectWhy}</Empty> : <Waiting what={w.projects.what} rows={4} />}</View> : children;
  return (
    <View style={s.paper}>
      <PastBar over={s.c.ground} says={past} />
      {place ? <Top place={place} kinds={kinds} one={one} /> : null}
      <View style={[s.head, back && s.below]}>{back ? <Button sign="back" label={w.head.back} onPress={() => (router.canGoBack() ? router.back() : router.replace('/home'))} /> : null}<View style={[s.name, back && s.beside]}><Text of="title" role="heading">{title}</Text>{says ? <Text of="small" soft testID="says">{says}</Text> : null}</View>{action}</View>
      {tabs ? <View style={s.tabs}>{tabs}</View> : null}
      <LineNote />
      {course?.kept && !course.failed ? <AsOf at={course.at} /> : null}
      <KeyboardAvoidingView behavior="padding" keyboardVerticalOffset={8 - low} enabled={!!field} style={s.in}>
        <Under>{still ? <View style={s.in}>{inside}</View> : <ScrollView style={s.in} contentInsetAdjustmentBehavior="never" keyboardShouldPersistTaps="handled" contentContainerStyle={{ paddingBottom: field ? SPACE[4] : edge.bottom + SPACE[6] }}>{inside}</ScrollView>}</Under>
        {field ? <MessageField low={low} /> : null}
      </KeyboardAvoidingView>
    </View>
  );
}
