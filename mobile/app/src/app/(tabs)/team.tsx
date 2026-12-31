// Team: who works on a project, and what an agent needs from the person.
import { Place } from '../../parts/Place';
import { Others, Team as Of, useNeeding } from '../../parts/Team';
import { useProject } from '../../parts/Which';
import { useApp } from '../../store';
import { w } from '../../words';

export default function Team() {
  const { team } = useProject(), needs = useNeeding(), alone = useApp((a) => !!a.chats?.some((c) => !c.itself && !c.team));
  return <Place title={w.tabs.team} which={!!team || !alone} needs={needs} past={w.places.teamNow}>{team ? <Of key={team} team={team} /> : null}<Others /></Place>;
}
