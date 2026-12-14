---
name: warm
description: Report the Cache Keeper hook result for an explicit standalone $warm, $warm status or $warm off request. Skip ordinary questions about caches or performance.
---

Report only the Cache Keeper status supplied by the current UserPromptSubmit hook.
If absent, say the request was not confirmed and suggest checking plugin hook trust.
A status request is a new turn and cancels a pending ping.
Never send a ping yourself, resume a session, start a timer, or run a command.
