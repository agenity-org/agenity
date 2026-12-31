// State: how far the project is, at every moment since its first ticket, and the answers to what a person asks of it (docs/adr/0037).
import { Hero } from '../../parts/Hero';
import { Place } from '../../parts/Place';
import { OldState } from '../../parts/OldState';
import { Questions } from '../../parts/Questions';
import { useProject } from '../../parts/Which';
import { useCourse } from '../../course';
import { w } from '../../words';

export default function State() {
  const { team } = useProject(), known = useCourse(team);
  return <Place title={w.tabs.state} which>{team ? known?.old ? <OldState team={team} /> : <><Hero key={team} team={team} /><Questions key={`${team} asks`} team={team} /></> : null}</Place>;
}
