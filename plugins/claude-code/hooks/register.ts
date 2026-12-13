import type { EngineInterface, On, Timer } from "claude-code"

type Ticket = {
  key: string
  state: string
  due: number
  expires: number
  provider: string
  model: string
  prompt?: string
  stats: { attempts: number, measured: number, input: number, cached: number, output: number }
}

async function core($: EngineInterface, action: string, fields: Record<string, unknown> = {}): Promise<Ticket> {
  const stdin = JSON.stringify({ action, session: await $.session.id(), ...fields })
  const result = await $.process.run([`${$.plugin.root}/bin/cache-keeper`, "claude"], { stdin, timeoutMs: 5000 })
  if (result.exitCode !== 0) throw new Error(result.stderr.trim() || "Cache Keeper unavailable")
  return JSON.parse(result.stdout)
}

let pending: { ticket: Ticket, timer: Timer } | undefined
let lastRequest = 0
let generation = 0
let running: AbortController | undefined

async function cancel($: EngineInterface) {
  generation++
  running?.abort()
  const current = pending
  pending = undefined
  current?.timer.cancel()
  if (current) await core($, "cancel", { key: current.ticket.key })
}

async function fire($: EngineInterface, ticket: Ticket) {
  if (pending?.ticket.key !== ticket.key) return
  const model = await $.session.model()
  if (ticket.provider === "claude") {
    const cache = (await $.session.usage()).promptCache
    if (!cache?.isWarm || cache.expiresAt !== ticket.expires) {
      if (pending?.ticket.key === ticket.key) await cancel($)
      return
    }
  }
  const { key } = ticket
  const claim = await core($, "claim", { key, model })
  if (pending?.ticket.key !== key) return
  pending = undefined
  if (!claim.prompt) return

  const controller = new AbortController()
  running = controller
  const timeout = $.clock.after(60000, () => controller.abort())
  let usage
  try {
    const result = await $.model.fork({ prompt: claim.prompt }, { signal: controller.signal })
    const u = "usage" in result && result.usage
    if (u) usage = {
      input: u.input_tokens + u.cache_creation_input_tokens + u.cache_read_input_tokens,
      cached: u.cache_read_input_tokens,
      output: u.output_tokens
    }
  } finally {
    timeout.cancel()
    if (running === controller) running = undefined
    await core($, "record", { key, usage })
  }
}

async function command($: EngineInterface, args: string) {
  if (args === "off") {
    await cancel($)
    return "Refresh cancelled."
  }
  if (args === "stats" || args === "status") {
    const s = await core($, "status")
    const u = s.stats
    const state = s.state === "armed" && pending?.ticket.key !== s.key ? "inactive" : s.state
    return `${state}. Attempts: ${u.attempts}, measured: ${u.measured}. Input: ${u.input}, cached: ${u.cached}, output: ${u.output}.`
  }
  if (args !== "" && args !== "ccr") return "Usage: /warm [ccr|off|status|stats]"
  if (args === "ccr" && !lastRequest) return "Wait for a routed turn before arming."
  await cancel($)
  const version = generation
  const cache = (await $.session.usage()).promptCache
  if (!args && !cache?.isWarm) return "No warm cache reported."
  const ticket = await core($, "arm", {
    model: await $.session.model(), provider: args || "claude",
    ttl: cache?.ttl, expires: cache?.expiresAt, lastRequest
  })
  const delay = ticket.due - await $.clock.now()
  if (version !== generation || delay <= 0) {
    await core($, "cancel", { key: ticket.key })
    return "Refresh skipped."
  }
  const timer = $.clock.after(delay, () => fire($, ticket).catch(() => {
    $.ui.toast("Cache Keeper could not finish the refresh. No retry.")
  }))
  pending = { ticket, timer }
  return `One refresh in ${Math.ceil(delay / 60000)} min. A new turn cancels it.`
}

export function register(on: On) {
  on("session.start", async ($, e, next) => {
    await $.command.register({ name: "warm", description: "Schedule one refresh, or use ccr, off, status or stats" })
    await $.command.register({ name: "cache-stats", description: "Show refresh usage for this session" })
    return next(e)
  })

  on("turn.start", async ($, e, next) => {
    if (!e.agentId) {
      lastRequest = 0
      await cancel($).catch(() => $.ui.toast("Cache Keeper could not update status"))
    }
    return next(e)
  })

  on("turn.step", async function* ($, e, next) {
    const started = e.agentId ? 0 : await $.clock.now()
    const result = yield* next(e)
    if (!e.agentId) lastRequest = result.stopReason ? started : 0
    return result
  })

  on("session.end", async ($, e, next) => {
    await cancel($).catch(() => {})
    return next(e)
  })

  on("command.run", { command: "warm" }, async ($, e) => {
    try { return { text: await command($, e.args.trim()) } }
    catch (error) { return { text: String(error) } }
  })
  on("command.run", { command: "cache-stats" }, async $ => ({ text: await command($, "stats") }))
}
