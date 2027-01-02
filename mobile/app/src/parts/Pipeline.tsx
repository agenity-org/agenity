// Pipeline: what somebody has begun and no release has yet: each ticket with the eight steps of its way, and how each of them is
// (docs/adr/0082). Above it where each part runs, below it the checks after each push. As the page's (web/src/components/board), to
// read: what happened at a step stands in the sheet of the ticket, and a check is asked for again on the page.
import { Pressable, useWindowDimensions, View } from 'react-native';
import { waitsForMe } from '../../../../web/src/lib/backlog.js';
import places from '../../../../web/src/words/places.js';
import w from '../../../../web/src/words/board.js';
import { useReads } from '../reads';
import { chosen, standsAt, type Stand, type Table, type Ticket } from '../table';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { Checks, type Checked } from './Checks';
import { Empty } from './Empty';
import { Icon, type Sign } from './Icon';
import { KindSign } from './KindSign';
import { Part } from './Part';
import { StepSign } from './StepSign';
import { Text } from './Text';
import { useOpens } from './TicketRow';
import { Trouble } from './Trouble';

const LARGE = 1.3; // with larger letters than this two steps stand beside each other, not four, and then a letter may be as large as it is set
const useStyles = styles((c) => ({
  where: { marginHorizontal: SIZE.side, marginTop: SPACE[2], borderRadius: ROUND.round, borderWidth: 1, borderColor: c.line, flexDirection: 'row', flexWrap: 'wrap', paddingHorizontal: SPACE[3], paddingVertical: SPACE[2], rowGap: SPACE[2] },
  place: { width: '50%', flexDirection: 'row', alignItems: 'flex-start', gap: SPACE[2], paddingEnd: SPACE[2] }, whole: { width: '100%' }, words: { flex: 1, minWidth: 0 },
  none: { margin: SIZE.side }, ticket: { paddingVertical: SPACE[3], gap: SPACE[3], borderBottomWidth: 1, borderBottomColor: c.line }, pressed: { backgroundColor: c.tint }, name: { flexDirection: 'row', alignItems: 'flex-start', gap: SPACE[2] },
  steps: { flexDirection: 'row', flexWrap: 'wrap', rowGap: SPACE[3] }, step: { width: '25%', alignItems: 'center', gap: SPACE[1], paddingHorizontal: 2 }, half: { width: '50%' }, said: { textAlign: 'center' },
  legend: { flexDirection: 'row', flexWrap: 'wrap', columnGap: SPACE[4], rowGap: SPACE[2], marginHorizontal: SIZE.side, marginTop: SPACE[4] }, one: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] },
}));
const NAMES = w.stepShort as Record<string, string>, IS = w.stepIs as Record<string, string>, LACKS = w.noStep as Record<string, string>;
const onWay = (cards: Ticket[]) => {
  const all = chosen(cards, { show: 'all' });
  return [...all.filter((c) => ['work', 'built'].includes(c.column)).sort((a, b) => Number(waitsForMe(b)) - Number(waitsForMe(a))), ...all.filter((c) => c.column === 'proven' && c.passed)]; // the log says of a proven one what is behind it as long as it waits for its release
};

export function Pipeline({ team, table }: { team: string; table: Table }) {
  const s = useStyles(), { is, trouble, again } = useReads<{ checks?: Checked | null }>(`/teams/${encodeURIComponent(team)}/progress`), checks = is?.checks ?? null;
  const cards = onWay(table.cards), has = new Set(cards.flatMap((c) => standsAt(c, table.steps).map((x) => x.is)));
  const where: { id: string; sign: Sign; is?: string | null }[] = [
    { id: 'git', sign: 'project', is: table.server },
    { id: 'checks', sign: 'check', is: checks && (checks.off ? LACKS.checked : places.runsAt(checks)) },
    { id: 'tests', sign: 'test', is: checks && (places.testsAt(checks) || LACKS.tried) },
    ...(table.steps.includes('rolled_out') ? [] : [{ id: 'release', sign: 'news' as Sign, is: LACKS.rolled_out }]), // what brings it out is a step with a key, and the phone does not know those
  ];
  const wide = useWindowDimensions().fontScale > LARGE;
  return (
    <View testID="pipeline">
      <View role="list" aria-label={w.whereRuns} style={s.where} testID="where-runs">{where.map((p) => <View key={p.id} role="listitem" style={[s.place, wide && s.whole]}><Icon name={p.sign} size={20} color={s.c.soft} /><View style={s.words}><Text of="small" soft>{(places.parts as Record<string, string>)[p.id]}</Text><Text of="strong">{p.is || '…'}</Text></View></View>)}</View>
      {cards.length ? <Part><View role="list" aria-label={w.onWay}>{cards.map((c) => <View key={c.number} role="listitem"><OnWay team={team} card={c} steps={standsAt(c, table.steps)} wide={wide} /></View>)}</View></Part> : <View style={s.none}><Empty title={w.noneOnWay}>{w.noneOnWayWhy}</Empty></View>}
      {cards.length ? <View style={s.legend} aria-hidden>{Object.keys(IS).filter((x) => has.has(x)).map((x) => <View key={x} style={s.one}><StepSign is={x} /><Text of="small" soft>{IS[x]}</Text></View>)}</View> : null}
      {trouble && !is ? <View style={s.none}><Trouble title={w.checksFailed} why={trouble} onagain={again} /></View> : null}
      <Checks checks={checks} />
    </View>
  );
}

/** A ticket with its steps. The whole of it opens its sheet, where each step has its words. */
function OnWay({ team, card: c, steps, wide }: { team: string; card: Ticket; steps: Stand[]; wide: boolean }) {
  const s = useStyles(), opens = useOpens(team), title = c.title || w.ticket(c.number);
  return (
    <Pressable role="button" aria-label={`${title}, #${c.number}. ${steps.filter((x) => x.is !== 'lacks').map((x) => `${NAMES[x.step]}: ${IS[x.is]}`).join(', ')}`} testID="on-way" onPress={() => opens(c.number)} style={({ pressed }) => [s.ticket, pressed && s.pressed]}>
      <View style={s.name}><KindSign kind={c.kind} /><View style={s.words}><Text of="strong">{title} <Text of="small" soft>#{c.number}</Text></Text></View></View>
      <View style={s.steps}>{steps.map(({ step, is }) => <View key={step} style={[s.step, wide && s.half]} testID={`step-${step}`}>{is === 'lacks' ? null : <StepSign is={is} />}<Text of="tiny" maxFontSizeMultiplier={wide ? undefined : LARGE} soft={!['now', 'asks', 'failed', 'runs'].includes(is)} style={s.said}>{is === 'lacks' ? LACKS[step] : NAMES[step]}</Text></View>)}</View>
    </Pressable>
  );
}
