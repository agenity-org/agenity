// Velocity: what each of the last sprints of a project brought, or of its days where sprints are off. As the page's
// (web/src/components/home/Velocity.svelte).
import home from '../../../../web/src/words/home.js';
import once from '../../../../web/src/words/once.js';
import type { Its } from '../numbers';
import { Columns } from './Charts';
import { Panel } from './Panel';
import { Text } from './Text';

const n = home.numbers;
export function Velocity({ p }: { p: Its }) {
  const v = p.velocity, last = v?.last ?? [], first = p.once?.last?.[0], since = last.length && first && p.once?.since && Date.parse(p.once.since) > Date.parse(first.from) ? Date.parse(p.once.since) : 0;
  const named = last.map((value, i) => { const name = n.velocityOf({ ...v!, last }, i); return { id: i, name, short: name, values: [value] }; }), needs = v?.needs ?? 0;
  return (
    <Panel title={n.velocity} state={last.length ? n.pace(v!) : ''} testID="velocity">
      {last.length ? (
        <>
          <Columns label={n.velocityLine({ ...v!, last })} rows={named} series={[n.kindsOf.done]} mean={last.length > 1 ? v!.mean : 0} />
          <Text>{[(n.goes as Record<string, string>)[v!.trend ?? ''], needs ? n.needs(v!, p.unit) : '', needs > v!.mean * 1.1 ? n.needsMore : ''].filter(Boolean).join(' ')}</Text>
          {since ? <Text>{once.since(since)}</Text> : null}
        </>
      ) : <Text>{v?.days ? n.velocityNoneDays : n.velocityNone}</Text>}
    </Panel>
  );
}
