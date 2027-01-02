// EightSteps: the way of a ticket in its sheet (docs/adr/0082): each step with its sign, its name and one fact about it. A step opens, and
// says what happened there; one that failed or waits for a person is open. As the page's (web/src/components/board/Way.svelte), to read.
//
//   sheet   what Agenity says of the ticket (sheet.ts)
//   by      (by): who that was, in words
import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { factOf, stepsOf } from '../../../../web/src/lib/way.js';
import w from '../../../../web/src/words/board.js';
import scores from '../../../../web/src/words/scores.js';
import { useCalled } from '../store';
import type { By, Mark, Told } from '../sheet';
import { SIZE, SPACE, styles } from '../theme';
import { Checks } from './Checks';
import { StepSign } from './StepSign';
import { B, Text } from './Text';

type Step = { step: string; is: string; marks: Mark[] };
const useStyles = styles((c) => ({
  step: { borderBottomWidth: 1, borderBottomColor: c.line }, head: { minHeight: SIZE.tap, paddingVertical: SPACE[2], flexDirection: 'row', alignItems: 'center', gap: SPACE[3] }, pressed: { backgroundColor: c.tint },
  words: { flex: 1, minWidth: 0, flexDirection: 'row', flexWrap: 'wrap', alignItems: 'baseline', justifyContent: 'space-between', columnGap: SPACE[3] }, room: { width: 28 }, in: { paddingBottom: SPACE[3], paddingStart: 28 + SPACE[3], gap: SPACE[1] }, warn: { color: c.warn }, asks: { color: c.red },
}));
export function EightSteps({ sheet, by }: { sheet: Told; by(by: By): string }) {
  const s = useStyles(), called = useCalled(), [opened, open] = useState<Record<string, boolean>>({});
  return (
    <View role="list" testID="way">
      {(stepsOf(sheet) as Step[]).map((x) => {
        const on = opened[x.step] ?? ['failed', 'asks'].includes(x.is), fact = factOf(x, sheet, called) as string, name = (w.stepShort as Record<string, string>)[x.step];
        const words = <><View style={s.room}>{x.is === 'lacks' ? null : <StepSign is={x.is} />}</View><View style={s.words}><Text of="strong">{name}</Text><Text of="small" soft={!['failed', 'asks'].includes(x.is)} style={x.is === 'failed' ? s.warn : x.is === 'asks' && s.asks}>{fact}</Text></View></>;
        return (
          <View key={x.step} role="listitem" style={s.step} testID={`way-${x.step}`}>
            {x.is === 'lacks' ? <View style={s.head}>{words}</View> : <Pressable role="button" aria-expanded={on} onPress={() => open({ ...opened, [x.step]: !on })} style={({ pressed }) => [s.head, pressed && s.pressed]}>{words}</Pressable>}
            {on && x.is !== 'lacks' ? <View style={s.in}><Inside x={x} sheet={sheet} by={by} /></View> : null}
          </View>
        );
      })}
    </View>
  );
}

/** What happened at a step, or what it is as long as nothing has. */
function Inside({ x: { step, is, marks }, sheet, by }: { x: Step; sheet: Told; by(by: By): string }) {
  const second = step === 'read' && sheet.second_reader && (sheet.second_reader.now || !marks.length) ? sheet.second_reader : null, release = step === 'rolled_out' ? (w.releaseIs as Record<string, string>)[is] : '';
  const round = sheet.round && step === (sheet.round.step === 'safe' && sheet.round.state !== 'green' ? 'safe' : 'checked') ? sheet.round : null; // what security has stopped has its words there
  const out = step === 'rolled_out' && is === 'passed' ? sheet.out : null;
  return (
    <>
      {out ? <><Text of="small">{w.outBy(out)}</Text>{out.commit ? <Text of="small" soft>{w.outCommit(out.commit.slice(0, 8))}</Text> : null}</>
        : second ? <Second of={second} /> : marks.map((m, i) => <Text key={i} of="small"><Text of="small" soft>{w.when(new Date(m.at))}</Text> {[w.mark(m), m.by && by(m.by)].filter(Boolean).join(', ')}</Text>)}
      {step === 'safe' ? (sheet.looked ?? []).map((m) => <Text key={m.name} of="small"><B>{scores.part(m.name)}:</B> {m.state === 'measured' ? scores.is({ part: m.name, n: m.value, of: m.of, by: m.parts }) : scores.why({ why: m.why })}</Text>) : null}
      {release ? <Text of="small">{release}</Text> : null}
      {round ? <Checks checks={{ rounds: [round] }} alone /> : null}
      {!marks.length && !second && !release && !round && !out ? <Text of="small" soft>{(w.stepSays as Record<string, string>)[step]}</Text> : null}
    </>
  );
}

/** The step “Second reader” (docs/adr/0085): whether somebody reads it who has not worked at it and why, and what they have said. */
function Second({ of: { now, word, why } }: { of: NonNullable<Told['second_reader']> }) {
  const called = useCalled(), t = w.second, says = (one: string, soft = false) => <Text of="small" soft={soft}>{one}</Text>;
  return (
    <>
      {word ? says(word.yes ? t.wanted(word.by) : t.unwanted(word.by)) : null}
      {now?.state === 'passed' ? <>{says(t.passed(called(now.who), now.at))}{says(t.commit(now.commit ?? ''), true)}</>
        : now?.state === 'returned' ? <>{says(t.returned(called(now.who), now.at))}{(now.points ?? []).map((p, i) => <Text key={i} of="small">{p.file ? <B>{p.file}{p.line ? `:${p.line}` : ''} </B> : null}{p.what}</Text>)}{says(t.again, true)}</>
        : now ? <>{says(now.person ? t.yours : now.state === 'reads' ? t.reads(called(now.by)) : t.waits)}{word?.yes || !now.why ? null : says(t.because(now.why), true)}</>
        : why ? <>{says(t.soon)}{word ? null : says(t.because(why), true)}</>
        : word ? null : <>{says(t.spared)}{says(t.later, true)}</>}
    </>
  );
}
