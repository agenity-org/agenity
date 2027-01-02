// Speed: how fast the work goes, what it takes, how much of it was done again, and who looks at it (docs/adr/0066, 0081). As the page's
// (web/src/components/home: Speed, Once, Looks, Repeats).
import { useEffect, useState } from 'react';
import { View } from 'react-native';
import { partsOf, toneOf } from '../../../../web/src/lib/once.js';
import home from '../../../../web/src/words/home.js';
import o from '../../../../web/src/words/once.js';
import type { Its, Numbers, Once } from '../numbers';
import { styles } from '../theme';
import t from '../words/home.js';
import { Bars, type One } from './Bars';
import { Button } from './Button';
import { Legend, Piles } from './Charts';
import { Panel, type Tone } from './Panel';
import { Part } from './Part';
import { Row, Rows } from './Row';
import { Text } from './Text';
import { Velocity } from './Velocity';

const n = home.numbers, FEW = 6, MORE = 24;
const useStyles = styles(() => ({ more: { alignItems: 'flex-start' } }));
type Parts = { again: number; checks: number; first: number };

export function Speed({ got, p, onticket }: { got: Numbers; p: Its | null; onticket(number: number): void }) {
  const all = partsOf(got.once) as Parts | null, looks = got.looks;
  const goes = got.projects.flatMap((x): One[] => { const is = partsOf(x.once) as Parts | null; return is ? [{ id: x.name, name: t.called(x.name), value: 100 - is.again, says: String(100 - is.again), more: x.once!.tickets < x.once!.few ? o.of(x.once!.tickets) : '' }] : []; });
  const fast = got.projects.filter((x) => x.velocity?.last?.length).map((x): One => ({ id: x.name, name: t.called(x.name), value: x.velocity!.mean * (24 / Math.max(1, x.velocity!.hours)), says: n.pace(x.velocity!), more: [(n.trend as Record<string, string>)[x.velocity!.trend ?? ''], x.unit === 'tickets' ? n.countsTickets : ''].filter(Boolean).join(', ') }));
  const cost = got.projects.filter((x) => x.price?.one).map((x): One => ({ id: x.name, name: t.called(x.name), value: x.price!.one!, says: n.priceOf(x.price!.one!) }));
  const took = (got.took ?? []).map((k): One => ({ id: k.kind, name: (n.kinds as Record<string, string>)[k.kind] ?? k.kind, value: k.half, says: k.half ? n.tookOf(k.half) : n.few, more: n.inTickets(k.tickets) }));
  const gave = [...(got.on ?? []).map((one): One => ({ id: one.id, name: one.name ? n.whoseBy(one.name, one.whose) : n.whoseGone, value: one.tokens, says: n.whoseOf(one.tokens) })), ...(got.on_nobody_knows ? [{ id: '', name: n.whoseOld, value: got.on_nobody_knows, says: n.whoseOf(got.on_nobody_knows) }] : [])];
  return (
    <View testID="speed">
      {p ? p.once ? <InOneGo p={p} once={p.once} /> : null : <Panel title={o.title} state={all ? o.state(all) : ''} testID="once">{goes.length ? <><Bars slim label={o.title} bars={goes} line={100} /><Text>{o.each}</Text></> : <Text>{o.none}</Text>}</Panel>}
      {looks ? (
        <Panel title={o.looks} testID="looks">
          {looks.by.length ? <><Rows label={o.looks}>{looks.by.map((one) => <Row key={one.who} title={(o.who as Record<string, string>)[one.who] ?? one.who} more={[o.looked(one.who, one.times), one.each ? o.one(one.each) : ''].filter(Boolean).join(', ')} tail={o.found(one.found)} />)}</Rows><Text>{o.looksSays(looks.days)}</Text></> : <Text>{o.looksNone(looks.days)}</Text>}
        </Panel>
      ) : null}
      {p ? <Velocity p={p} /> : <Panel title={n.velocity} testID="velocity">{fast.length ? <><Bars slim label={n.velocity} bars={fast} /><Text>{n.velocitySays}</Text></> : <Text>{n.velocityNone}</Text>}</Panel>}
      <Panel title={n.took} testID="took">{took.some((k) => k.value) ? <><Bars slim label={n.took} bars={took} /><Text>{n.tookSays}</Text></> : <Text>{n.tookNone}</Text>}</Panel>
      <Panel title={n.price} state={got.price?.one ? n.priceOf(got.price.one) : ''} testID="price">{!p && cost.length > 1 ? <Bars slim label={n.price} bars={cost} /> : null}<Text>{got.price?.one ? n.priceSays(got.price) : n.priceNone}</Text></Panel>
      <Panel title={n.whose} testID="whose">{gave.length ? <Bars slim label={n.whose} bars={gave} /> : <Text>{n.whoseNone}</Text>}</Panel>
      {p?.once ? <Repeats name={p.name} once={p.once} onticket={onticket} /> : null}
    </View>
  );
}

function InOneGo({ p, once }: { p: Its; once: Once }) {
  const last = once.last ?? [], days = !p.sprint && (!!p.velocity?.days || !p.velocity?.last?.length); // sprints are off, or there was none yet
  const rows = last.map((s, i) => { const ago = last.length - 1 - i + (last.at(-1)!.over ? 1 : 0), is = partsOf(s) as Parts | null; return { id: s.from, name: ago ? o.ago(ago, days) : o.now(days), parts: is, says: is ? o.parts.map(([id, name]) => `${is[id as keyof Parts]} ${name}`).join(', ') : o.nothing }; });
  const now = last.at(-1), is = now && !now.over ? partsOf(now) as Parts | null : null, few = !!is && now!.tickets < once.few, since = once.since && last[0] && Date.parse(once.since) > Date.parse(last[0].from) ? Date.parse(once.since) : 0;
  return (
    <Panel title={o.title} state={is ? [o.state(is), few ? o.of(now!.tickets) : ''].filter(Boolean).join(', ') : ''} tone={(is ? toneOf(now!, once) : '') as Tone} testID="once">
      {rows.some((r) => r.parts) ? (
        <>
          <Piles label={o.label(days)} rows={rows} />
          <Legend of={o.parts.toReversed().map(([id, name]) => ({ id, name, says: is ? String(is[id as keyof Parts]) : '', look: id === 'first' ? undefined : id as 'checks' | 'again' }))} />
          <Text>{[!is && !now!.over ? o.idle(days) : '', few ? o.few(once.few) : '', o.points].filter(Boolean).join(' ')}</Text>
          <Text>{once.read ? o.read(once.reread, once.read) : o.unread}</Text>
          {since ? <Text>{o.since(since)}</Text> : null}
        </>
      ) : <Text>{o.none}</Text>}
    </Panel>
  );
}

function Repeats({ name, once, onticket }: { name: string; once: Once; onticket(number: number): void }) {
  const s = useStyles(), list = once.list ?? [], many = once.many ?? list.length, [shown, show] = useState(FEW), rest = list.length - shown;
  useEffect(() => show(FEW), [name]);
  return (
    <>
      {once.shut?.length ? <Part title={o.shut} testID="shut"><Rows>{once.shut.map((one) => <Row key={one.place} title={one.place} more={o.shutSays(one)} onPress={() => onticket(one.anew)} />)}</Rows></Part> : null}
      <Part title={o.list} count={many ? n.inTickets(many) : ''} testID="repeats">
        {list.length ? <Rows>{list.slice(0, shown).map((one) => <Row key={one.number} title={`#${one.number} ${one.title}`} more={o.says(one)} onPress={() => onticket(one.number)} />)}</Rows> : <Text>{o.listNone}</Text>}
        {rest > 0 ? <View style={s.more}><Button onPress={() => show(shown + MORE)}>{o.more(Math.min(MORE, rest))}</Button></View> : many > list.length ? <Text>{o.moreNot(many - list.length)}</Text> : null}
      </Part>
    </>
  );
}
