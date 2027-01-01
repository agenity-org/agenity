/** A tick of a skill of a role holds at once. Where it was not taken, the box is as it was. `roles` gives them as they are when its turn comes. */
export async function tick(e, { role, skill, roles, does }) {
  const box = e.currentTarget, on = box.checked;
  const got = await does('/rules/roles', 'PUT', () => {
    const has = (roles().find((one) => one.id === role)?.skills ?? []).filter((one) => one !== skill);
    return { role, skills: on ? [...has, skill] : has };
  });
  if (!got) box.checked = !on;
}
