// The end of a turn of OpenCode, for Agenity. OpenCode has no hook in its settings that calls a tool,
// as Claude Code and Codex have, but it asks its plugins before a session goes idle, and waits for
// them. So this one calls agenity.said with the last words of the turn. When something is missing it
// gives the agent the answer, and the same turn goes on with that (internal/runtime/last_words.go).
// OpenCode does not ask after a turn that somebody has stopped or that has failed.
//
// An error in here would end the turn as a failure, and what is printed would stand in the middle of
// the screen: so it does neither.

// OpenCode wakes the session when one of these has finished, and asks again then. A shell in the
// background can be a server that never ends.
const comesBack = ["subagent", "image", "video", "codemode"]

const words = (message) =>
  message.content
    .filter((part) => part.type === "text")
    .map((part) => part.text)
    .join("\n")

// A message to somebody is talk, all else that a model calls is work.
const worked = (message) =>
  message.type === "compaction" ||
  (message.type === "assistant" && message.content.some((part) => part.type === "tool" && !part.name.endsWith("send_to_session")))

export default {
  id: "agenity",
  setup: async (ctx) => {
    if (process.env.AGENITY_OVER_ACP) return // there OpenCode itself says when a turn ends (docs/adr/0041)
    const { url, agent } = ctx.options
    const said = async (input) => {
      const answer = await fetch(url, {
        method: "POST",
        headers: { "Content-Type": "application/json", Authorization: `Bearer ${process.env.CHEPHERD_TOKEN}`, "X-Chepherd-Agent": agent },
        body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "agenity.said", arguments: input } }),
        signal: AbortSignal.timeout(20_000),
      })
      return JSON.parse((await answer.json()).result.content[0].text)
    }
    await ctx.session.hook("experimental.idle", async ({ sessionID, background }) => {
      try {
        if (background.some((work) => work.sessionID === sessionID && comesBack.includes(work.kind))) return
        if ((await ctx.session.get({ sessionID })).parentID) return // a part of the turn of another one
        const all = await ctx.session.context({ sessionID })
        const last = all.findLast((message) => message.type === "assistant")
        const work = all.findLast(worked)
        const { decision, reason } = await said({
          text: last ? words(last) : "",
          // How long ago, and not when: it can run on another computer with another clock.
          worked: work && (Date.now() - work.time.created) / 1000,
        })
        if (decision === "block") await ctx.session.synthetic({ sessionID, text: reason })
      } catch {
        // Then the still screen says that the step is over.
      }
    })
  },
}
