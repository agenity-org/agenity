// Checks: the checks after each push of one project (docs/adr/0030, 0039). What waits and runs, then the newest of each branch: how it
// ended, where it ran and why there. One that waits says what for and for how long. As the page's (web/src/components/project), to read.
//
//   checks   what the daemon says of them, null while nobody knows
//   alone    only the rounds, for a place that says of what they are
import { View } from 'react-native';
import { held, muteOf, roundsOf, waited, weaker } from '../../../../web/src/lib/checks.js';
import t from '../../../../web/src/words/checks.js';
import { MONO, SPACE, styles } from '../theme';
import { Part } from './Part';
import { B, Text } from './Text';

export type Round = {
  id: string; state: 'waits' | 'runs' | 'green' | 'red' | 'broke' | 'ended'; branch: string; commit: string; agent?: string; tickets?: number[]; step?: string; asked: string; words?: string; help?: string; next?: string; no_walk?: boolean; first_error?: string; limit?: unknown;
  refused?: string[]; changes?: { print: string; says: string }[]; ask?: { by: string; why?: string }; waiting?: { why?: string; help?: string; before: number; soon?: number }; where?: string; onto?: string;
};
export type Checked = { rounds?: Round[] | null; off?: string; where?: { place?: string; kind?: string; words?: string; ran?: string }; mute?: Record<string, string>; open?: string[]; clusters?: { id: string; name: string }[]; settings?: { at?: string }; own?: string };
const useStyles = styles((c) => ({
  round: { paddingVertical: SPACE[2], gap: SPACE[1], borderBottomWidth: 1, borderBottomColor: c.line }, good: { color: c.good }, red: { color: c.red }, warn: { color: c.warn }, plain: {}, code: { fontFamily: MONO },
}));
const TONE = { green: 'good', red: 'red', broke: 'red', waits: 'warn', runs: 'plain', ended: 'plain' } as const;

export function Checks({ checks, alone }: { checks: Checked | null; alone?: boolean }) {
  const s = useStyles(), rows = roundsOf(checks) as Round[], mute = muteOf(checks) as string, says = checks?.off || checks?.where?.words;
  if (!rows.length && !checks?.off) return null;
  const limits = rows.length && checks?.open?.length ? (checks.where?.place === 'box' ? t.notLimited(checks.open, t.clusters.includes(checks.where.kind ?? '')) : t.open(checks.open)) : '';
  const inside = (
    <>
      {[says, mute && t.mute(mute), limits].filter(Boolean).map((one) => <Text key={one as string} of="small" soft>{one}</Text>)}
      <View role="list">{rows.map((r) => <View key={r.id} role="listitem" style={s.round} testID="round"><One r={r} checks={checks!} /></View>)}</View>
    </>
  );
  return alone ? <View>{inside}</View> : <Part title={t.title} testID="checks">{inside}</Part>;
}

function One({ r, checks }: { r: Round; checks: Checked }) {
  const s = useStyles(), waits = r.state === 'waits' || !!held(r), is = waits ? 'waits' : r.state, soft = (says: unknown) => (says ? <Text of="small" soft>{says as string}</Text> : null), until = r.next ? (Date.parse(r.next) - Date.now()) / 1000 : 0;
  const began = waited(r) as number, off = r.state !== 'green' && !waits && r.state !== 'runs', fewer = weaker(r) as boolean;
  return (
    <>
      <Text><B style={s[TONE[is]]}>{(t.state as Record<string, string>)[is]}</B> {r.branch} <Text of="small" soft>{[r.commit.slice(0, 8), r.agent, ...(r.tickets ?? []).map((n) => `#${n}`)].filter(Boolean).join(', ')}</Text></Text>
      {waits ? soft([r.waiting?.why, r.waiting?.help, r.waiting && !held(r) && t.before(r.waiting.before), r.waiting?.soon ? t.soon(r.waiting.soon) : began > 60 ? t.waited(began) : ''].filter(Boolean).join(' '))
        : r.state === 'runs' ? soft(r.step) : r.state === 'green' ? soft(r.words || t.passed(r.no_walk)) : null}
      {off ? (
        <>
          {fewer ? <Text>{t.changes}</Text> : r.state === 'red' && !(r.limit || r.refused?.length) ? <Text>{r.step}: <Text of="small" style={s.code}>{r.first_error || r.words}</Text></Text> : <Text>{r.words}</Text>}
          {soft([r.help, r.next && t.next(until)].filter(Boolean).join(' '))}
          {r.changes?.length ? <>{fewer ? null : <Text>{t.changesToo}</Text>}{r.changes.map((c) => <Text key={c.print} of="small">{c.says}</Text>)}{r.ask?.why ? soft(t.why(r.ask.by, r.ask.why)) : null}</> : null}
        </>
      ) : null}
      {!waits && r.state !== 'runs' ? <>{r.where && r.where !== checks.where?.ran ? soft(r.where) : null}{r.onto ? soft(t.onto(r.onto.slice(0, 8))) : null}</> : null}
    </>
  );
}
