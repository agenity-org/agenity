// One sentence that the page says and that goes by itself: "ann is started."
let notice = $state('');
export const says = { get now() { return notice; } };
/** quiet: it stays until the next one comes. */
export function flash(msg, { stays = false } = {}) {
  notice = msg;
  if (!stays) setTimeout(() => { if (notice === msg) notice = ''; }, Math.max(2600, msg.length * 60));
}
