// Quality: how good the work is, on some axes from 0 to 100 (docs/adr/0047). Of all projects their shapes, and of one its scores, each
// with what takes the most from it; a tap opens what it is made of. As the page's (web/src/components/home/Shapes.svelte, components/state/Scores.svelte).
import { useState } from 'react';
import { View } from 'react-native';
import { unitOf } from '../../../../web/src/lib/course.js';
import { fewOf, scoresAt } from '../../../../web/src/lib/scores.js';
import home from '../../../../web/src/words/home.js';
import words from '../../../../web/src/words/scores.js';
import { useCourse, type Course } from '../course';
import { useMoment } from '../moment';
import type { Its } from '../numbers';
import { SIZE, SPACE, styles } from '../theme';
import t from '../words/home.js';
import { axisName, Spider, type Axis } from './Charts';
import { Panel } from './Panel';
import { Part } from './Part';
import { Row, Rows } from './Row';
import { Text } from './Text';

const n = home.numbers, WEEKS = 8;
const useStyles = styles(() => ({ says: { marginHorizontal: SIZE.side, marginTop: SPACE[3] }, tail: { alignItems: 'flex-end' }, made: { gap: SPACE[3] } }));
const inWords = (axes: Axis[]) => axes.map((a) => `${axisName(a.axis)}: ${a.score ?? n.scoreNone}${a.score !== null && a.few !== null ? `, ${words.few(a.few)}` : ''}`).join('. ');

export function Shapes({ projects }: { projects: Its[] }) {
  const s = useStyles();
  return (
    <View testID="shapes">
      <Text style={s.says}>{n.scoresOf}</Text>
      {projects.map((p) => {
        const axes = (p.scores ?? []).map((a): Axis => ({ axis: a.axis, score: a.score ?? null, few: fewOf(a) }));
        return <Panel key={p.name} title={t.called(p.name)}>{axes.some((a) => a.score !== null) ? <Spider axes={axes} label={inWords(axes)} /> : <Text>{p.trouble ? (n.trouble as Record<string, string>)[p.trouble] : n.noScores}</Text>}</Panel>;
      })}
    </View>
  );
}

type Made = { part: string; score: number | null; n?: number; of?: number; why?: string };
type One = { axis: string; score: number | null; held?: string; low?: string; gap?: string; of?: number; parts: Made[] };
type Is = { axes: One[]; rule: { axes: { hold?: number; parts: { part: string; weight?: number }[] }[] }; day: { begins: number } | null };
export function Scores({ team }: { team: string }) {
  const course = useCourse(team)?.course, at = useMoment();
  return course?.scores ? <All scores={course.scores} at={at} unit={unitOf(course)} /> : null;
}
function All({ scores, at, unit }: { scores: NonNullable<Course['scores']>; at: number; unit: string }) {
  const s = useStyles(), [open, setOpen] = useState(''), is = scoresAt(scores, at) as unknown as Is | null;
  if (!is) return <Part title={words.title}><Text>{!at ? words.none : scores.days.length >= WEEKS * 7 ? words.tooOld(WEEKS) : words.early}</Text></Part>;
  /** What stands below its name: why there is no score, or what takes the most from it. For a day that is over nobody noted the second. */
  const says = (a: One, i: number) => (a.score === null ? words.why(a.parts.find((p) => p.part === a.gap) ?? a.parts.find((p) => p.why) ?? ({} as Made), !!is.day) : a.held ? words.held(a.held, is.rule.axes[i].hold) : a.low ? words.low(a.low) : is.day ? '' : words.full);
  const axes = is.axes.map((a): Axis => ({ axis: a.axis, score: a.score, few: fewOf(a) })), rule = words.rule as Record<string, string>, not = words.not as Record<string, string>;
  return (
    <Part title={words.title} testID="scores">
      <Text>{[words.lede, is.day ? words.then(is.day.begins) : ''].filter(Boolean).join(' ')}</Text>
      <Spider axes={axes} label={inWords(axes)} />
      <Rows label={words.list}>
        {is.axes.map((a, i) => {
          const few = axes[i].few, opens = open === a.axis;
          return (
            <Row key={a.axis} testID={`score-${a.axis}`} title={axisName(a.axis)} more={says(a, i)} aria-label={words.row(axisName(a.axis), a.score, says(a, i), (a.score === null ? null : few) as null)} aria-expanded={opens} beside onPress={() => setOpen(opens ? '' : a.axis)}
              tail={a.score === null ? words.noScore : <View style={s.tail}><Text of="name">{a.score}</Text>{few === null ? null : <Text of="small" soft>{words.few(few)}</Text>}</View>}>
              {opens ? (
                <View style={s.made} testID="made-of">
                  <Text of="small">{[rule[a.axis], not[a.axis]].filter(Boolean).join(' ')}</Text>
                  <Rows label={words.made}>{a.parts.map((p, k) => <Row key={p.part} title={words.part(p.part)} more={[p.score === null ? words.why(p, !!is.day) : words.is(p, is.rule, unit), words.weight(is.rule.axes[i].parts[k]?.weight)].join(' · ')} beside tail={p.score === null ? words.noScore : String(p.score)} />)}</Rows>
                </View>
              ) : null}
            </Row>
          );
        })}
      </Rows>
    </Part>
  );
}
