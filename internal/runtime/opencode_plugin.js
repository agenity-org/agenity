// The end of a turn of OpenCode, for Agenity. OpenCode has no hook in its settings that calls a tool,
// as Claude Code and Codex have, but it asks its plugins before a session goes idle, and waits for
// them. So this one calls agenity.said with the last words of the turn. When something is missing it
// gives the agent the answer, and the same turn goes on with that (internal/runtime/last_words.go).
// Before them it hands over each answer behind which somebody has written: the model went on with
// that, and those who had asked before wait for theirs. OpenCode does not ask after a turn that
// somebody has stopped or that has failed.
//
// Where Agenity speaks with OpenCode over ACP, OpenCode itself says when a turn ends (docs/adr/0041), and
// this one hands over the conversation: the home of OpenCode can end with its container, and the next one
// goes on with that copy (docs/adr/0063).
//
// An error in here would end the turn as a failure, and what is printed would stand in the middle of
// the screen: so it does neither.

import { promisify } from "node:util"
import { gzip } from "node:zlib"

const packed = promisify(gzip)
const again = 5_000 // while Agenity is away
const endWaits = 10_000 // the end of a turn, for the copy to be there

// keeps hands the conversation over as `opencode session export` writes it: before each call of the model, and at
// the end of a turn, which waits for that. Only the newest state of one counts.
const keeps = async (ctx) => {
  const { talk } = ctx.options
  if (!talk) return
  const waits = new Map()
  let sends
  let later
  const all = async () => {
    try {
      for (const [id, text] of waits) {
        const answer = await fetch(`${talk}?id=${id}`, {
          method: "PUT",
          headers: { "Content-Type": "application/gzip", Authorization: `Bearer ${process.env.CHEPHERD_TOKEN}` },
          body: await packed(text),
          signal: AbortSignal.timeout(60_000),
        })
        await answer.arrayBuffer()
        if (answer.status >= 500) throw new Error(answer.statusText)
        if (waits.get(id) === text) waits.delete(id) // else there is a newer one, and it comes next
      }
    } catch {
      later = setTimeout(send, again)
      later.unref()
    }
    sends = undefined // in the same breath as the last look at what waits
  }
  const send = () => {
    clearTimeout(later)
    return (sends ??= all())
  }
  const give = async (sessionID) => {
    const info = await ctx.session.get({ sessionID })
    if (info.parentID) return // what a helper says for itself is not in it
    const messages = await ctx.session.context({ sessionID })
    waits.delete(sessionID) // so that it stands at the end, also for one that is just being sent
    waits.set(sessionID, JSON.stringify({ info, messages }))
    return { done: send() }
  }
  await ctx.session.hook("experimental.step", async ({ sessionID }) => {
    await give(sessionID).catch(() => {})
  })
  await ctx.session.hook("experimental.idle", async ({ sessionID }) => {
    const given = await give(sessionID).catch(() => {})
    let ends
    await Promise.race([given?.done, new Promise((done) => (ends = setTimeout(done, endWaits)))])
    clearTimeout(ends)
  })
  if (process.env.AGENITY_TALK) give(process.env.AGENITY_TALK).catch(() => {})
}

// OpenCode wakes the session when one of these has finished, and asks again then. A shell in the
// background can be a server that never ends.
const comesBack = ["subagent", "image", "video", "codemode"]

// The line with which a message of Agenity comes, see internal/runtime/knock and wholeMessage.
const brought = /\[(?:agenity|chepherd)-(?:knock taskID=|message )([\w-]+) from=/g

const words = (message) =>
  message.content
    .filter((part) => part.type === "text")
    .map((part) => part.text)
    .join("\n")

// A message to somebody is talk, all else that a model calls is work.
const worked = (message) =>
  message.type === "compaction" ||
  (message.type === "assistant" && message.content.some((part) => part.type === "tool" && !part.name.endsWith("send_to_session")))

const nameOf = (message) => message.id ?? message.time.created
const calls = (message) => message.content.some((part) => part.type === "tool")

// answers are what the model has said to its end, the last one too, each with the messages that it answers.
// Words beside a call are one only when nothing follows them, or somebody has written meanwhile. Then
// those who wait get the next one as well.
const answers = (all) => {
  const found = []
  let asks = []
  let open
  const ends = () => {
    if (!open) return
    found.push({ message: open, to: asks })
    if (!calls(open)) asks = []
    open = undefined
  }
  for (const message of all) {
    if (message.type === "user") {
      ends()
      asks = [...asks, ...[...(message.text ?? "").matchAll(brought)].map((is) => is[1])]
    }
    if (message.type !== "assistant") continue
    if (words(message).trim()) open = message
    else if (calls(message)) open = undefined // it has worked on since
  }
  const last = open
  ends()
  return { found, last }
}

export default {
  id: "agenity",
  setup: async (ctx) => {
    if (process.env.AGENITY_OVER_ACP) return keeps(ctx)
    const { url, agent } = ctx.options
    const began = Date.now() // what stands there from before was another one's to hand over
    const told = new Set()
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
        if ((await ctx.session.get({ sessionID })).parentID) return // a part of the turn of another one
        const goesOn = background.some((work) => work.sessionID === sessionID && comesBack.includes(work.kind))
        const all = await ctx.session.context({ sessionID })
        const { found, last } = answers(all)
        for (const { message, to } of found) {
          if ((message === last && !goesOn) || told.has(nameOf(message)) || message.time.created < began) continue
          await said({ text: words(message), id: message.id, to, goesOn: true })
          told.add(nameOf(message))
        }
        if (goesOn) return // it speaks once more when that is done
        const work = all.findLast(worked)
        const now = last && !told.has(nameOf(last)) ? { text: words(last), id: last.id, to: found.at(-1).to } : { text: "" }
        const { decision, reason } = await said({
          ...now,
          // How long ago, and not when: it can run on another computer with another clock.
          worked: work && (Date.now() - work.time.created) / 1000,
        })
        if (last) told.add(nameOf(last))
        if (decision === "block") await ctx.session.synthetic({ sessionID, text: reason })
      } catch {
        // Then the still screen says that the step is over.
      }
    })
  },
}
