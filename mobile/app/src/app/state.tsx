// State: how far the project is, at every moment since its first ticket, and the answers to what a person asks of it (docs/adr/0037).
// It is the head of Home, one tap below it (docs/adr/0038), and has an address of its own.
import frame from '../../../../web/src/words/frame.js';
import { Hero } from '../parts/Hero';
import { Place } from '../parts/Place';
import { OldState } from '../parts/OldState';
import { Questions } from '../parts/Questions';
import { useProject } from '../parts/Which';
import { useCourse } from '../course';

export default function State() {
  const { team } = useProject(), known = useCourse(team);
  return <Place title={frame.state} back which>{team ? known?.old ? <OldState team={team} /> : <><Hero key={team} team={team} /><Questions key={`${team} asks`} team={team} /></> : null}</Place>;
}
