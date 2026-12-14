import { test, expect, mock } from "claude-code/testing"

const invocation = { command: "warm", args: "", origin: { kind: "composer" as const },
  presentation: { isFullscreen: false, columns: 80 } }
const session = { startedAt: 0, context: { window: 200000 }, rateLimits: [] }
const success = { exitCode: 0, stderr: "", isStdoutTruncated: false, isStderrTruncated: false }

test("one timed fork reports cache writes, reads and output", async ($, on) => {
  const clock = mock.clock(on, { now: 100000 })
  const actions: string[] = []
  const cache = { isWarm: true, ttl: "5m" as const, expiresAt: 400000 }
  on("session.id", () => ({ value: "local" }))
  on("session.model", () => ({ value: "test" }))
  on("session.usage", () => ({ value: { ...session, promptCache: cache } }))
  on("process.run", (_, e) => {
    const req = JSON.parse(String(e.init?.stdin))
    actions.push(req.action)
    if (req.action === "record") expect(req.usage).toEqual({ input: 110, cached: 100, output: 1 })
    const ticket = { key: "key", due: 340000, expires: 400000, provider: "claude", prompt: "OK" }
    return { value: { ...success, stdout: JSON.stringify(ticket) } }
  })
  let forks = 0
  on("model.fork", () => {
    forks++
    return { value: { isAnswered: true, text: "OK", usage: {
      input_tokens: 8, cache_read_input_tokens: 100, cache_creation_input_tokens: 2, output_tokens: 1
    }}}
  })
  const run = () => $.command.run(invocation)
  expect((await run()).text).toContain("One refresh")
  await clock.advance(239999)
  expect(forks).toBe(0)
  await clock.advance(100000)
  expect(forks).toBe(1)
  expect(actions).toEqual(["arm", "claim", "record"])
})

test("cold cache skips the request", async ($, on) => {
  on("session.usage", () => ({ value: { ...session, promptCache: { isWarm: false, ttl: "5m" } } }))
  const r = await $.command.run(invocation)
  expect(r.text).toContain("No warm cache")
})

test("new activity cancels the timer before a fork", async ($, on) => {
  const clock = mock.clock(on, { now: 100000 })
  const actions: string[] = []
  on("session.id", () => ({ value: "local" }))
  on("session.model", () => ({ value: "test" }))
  on("session.usage", () => ({ value: { ...session, promptCache: { isWarm: true, ttl: "5m", expiresAt: 400000 } } }))
  on("process.run", (_, e) => {
    actions.push(JSON.parse(String(e.init?.stdin)).action)
    return { value: { ...success, stdout: JSON.stringify({ key: "a", due: 340000 }) } }
  })
  on("turn.start", (_, e) => ({ turnId: e.turnId }))
  await $.command.run(invocation)
  await $.turn.start({ turnId: "new", text: "Next task" })
  await clock.advance(300000)
  expect(actions).toEqual(["arm", "cancel"])
})

test("CCR uses the latest observed request and ignores native TTL", async ($, on) => {
  const clock = mock.clock(on, { now: 100000 })
  on("session.id", () => ({ value: "routed" }))
  on("session.model", () => ({ value: "router" }))
  on("session.usage", () => ({ value: session }))
  on("turn.step", async function* (_, e) {
    return { turnId: e.turnId, index: e.index, answer: "OK", toolUses: [], stopReason: "end_turn", usage: null }
  })
  let last = 0
  on("process.run", (_, e) => {
    const req = JSON.parse(String(e.init?.stdin))
    if (req.action === "arm" && req.provider === "ccr") last = req.lastRequest
    return { value: { ...success, stdout: JSON.stringify({ key: "ccr", due: last + 23 * 60000 }) } }
  })
  const warm = () => $.command.run({ ...invocation, args: "ccr" })
  expect((await warm()).text).toContain("Wait")
  const step = $.turn.step({ turnId: "main", index: 0, model: "router", messageCount: 1 })
  expect((await step.next()).done).toBe(true)
  await clock.advance(60000)
  expect((await warm()).text).toContain("22 min")
  expect(last).toBe(100000)
  await $.command.run({ ...invocation, args: "off" })
})
