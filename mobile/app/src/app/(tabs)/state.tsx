// State: how far the project is, at every moment since its first ticket, and what is in work at that moment (docs/adr/0037).
import { useRouter } from 'expo-router';
import { memo, useDeferredValue } from 'react';
import { View } from 'react-native';
import { momentAt, sinceWhen, ticketsAt } from '../../../../../web/src/lib/course.js';
import t from '../../../../../web/src/words/state.js';
import { Group } from '../../parts/Group';
import { Hero } from '../../parts/Hero';
import { Place } from '../../parts/Place';
import { OldState } from '../../parts/OldState';
import { Row, Rows } from '../../parts/Row';
import { Text } from '../../parts/Text';
import { useProject } from '../../parts/Which';
import { useCourse } from '../../course';
import { useFocused } from '../../focus';
import { useMoment } from '../../moment';
import { w } from '../../words';

export default function State() {
  const { team } = useProject(), known = useCourse(team);
  return <Place title={w.tabs.state} which>{team ? known?.old ? <OldState team={team} /> : <><Hero key={team} team={team} /><InWork team={team} /></> : null}</Place>;
}
const MOST = 12;
/** The list follows the finger where there is time for it. The picture and its numbers go first. */
const InWork = ({ team }: { team: string }) => <InWorkAt team={team} at={useDeferredValue(useMoment(useFocused()))} />;
const InWorkAt = memo(function InWorkAt({ team, at }: { team: string; at: number }) {
  const router = useRouter(), course = useCourse(team)?.course;
  if (!course?.many) return <View />;
  const place = momentAt(course, at), until = at || Date.now();
  const all = (ticketsAt(course, place) as { number: number; title: string; place: string; name: string; model: string }[]).filter((x) => x.place === 'work');
  return (
    <Group title={at ? t.inWorkThen : t.inWorkNow}>
      {all.length ? <Rows>{all.slice(0, MOST).map((x) => <Row key={x.number} title={x.title || `Ticket ${x.number}`} more={t.since([x.name, x.model].filter(Boolean).join(', '), until - sinceWhen(course, course.byNumber.get(x.number)!, place))} onPress={() => router.push({ pathname: '/ticket', params: { team, number: x.number } })} />)}{all.length > MOST ? <Row title={t.others(all.length - MOST)} onPress={() => router.navigate('/board')} /> : null}</Rows> : <Text of="small" soft>{t.nobody}</Text>}
    </Group>
  );
});
