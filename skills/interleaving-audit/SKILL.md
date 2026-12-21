---
name: interleaving-audit
description: Audit one risky flow by reading its code for defects that appear only when steps run in a bad order, and report each finding as a replayed step sequence.
disable-model-invocation: true
argument-hint: "Which flow should I audit?"
metadata:
  invocation: user
  opencode/autoinvoke: "false"
---

# Interleaving Audit

A test runs the orders someone thought to write. Production runs the rest: two runs of a job overlap, a second instance starts, the process dies between two steps, a commit fails after the work it covers, a check and its write are two actions with time between them. This skill reads one flow, lists its actors and steps, and hunts for an order of steps that breaks a promise the flow makes to users. It is a one-off audit: it leaves a report and nothing to maintain.

## Boundaries

Reading only. Run no service, open no connections, and leave product code, tests, and fixes untouched unless the user asks for them. Repository history is not needed. When a fact decides a finding and the code cannot show it (how many instances run, whether reads go to a replica, how often a schedule fires, how long a run takes), ask the user, and keep the finding conditional until they answer.

## Choose the target

When the user names a flow or a bug, start there. Otherwise choose from the code: the flow where a bad order harms users most and tests reach least, such as a scheduled job that moves money or counts items, a worker that claims queued rows, or a status that several actors write. Audit one flow. Name the runner-up in the report instead of auditing it too.

## Method

Write each part down before starting the next, and cite `file:line` for every claim.

1. **Actors.** List everything that can run at the same time or repeatedly in this flow: scheduled jobs, the threads, goroutines, or tasks they start, workers, callbacks, and a second process instance. For each, say what starts it, what stops it, whether a run can overlap the next run or a run on another instance, and which lock it holds and for exactly how long. Mark each lock in-process only or shared across instances, and note when it is released before the work it started has finished.
2. **Shared state.** List each piece of state that more than one actor reads or writes: database rows and columns (statuses, cursors, positions, counts), in-memory maps, caches. For each, name who reads it and who writes it.
3. **Steps.** For each actor, write its steps in order as a numbered list in the code's own words. Mark each step indivisible (one atomic SQL statement or compare-and-swap that no other actor can interleave with) or divisible. List each statement inside a transaction as its own step and mark which transaction owns it: a transaction on its own handle commits or rolls back its database writes together, but concurrent transactions still interleave between its statements unless explicit locks or `SERIALIZABLE` isolation prevent it. Then run every check below on every step it applies to:
   - Inside a transaction callback, which handle does each database call use, the transaction's or the outer one? A call on the outer handle commits on its own, even when the transaction later fails.
   - In each read-check-write sequence, does the read lock the row, and does the write repeat its condition (`WHERE status = 'ready'`)?
   - Is shared state read before the lock that guards it is taken?
   - If the process dies, times out, or returns early at this step boundary, what is left behind, and does anything ever read that state again?
   - Would a second instance, or a read served by a lagging replica, change what this step sees?
   - Does this step ask for a second connection while it holds a transaction's connection, with no timeout?
   - Does this step act outside the database: a call to another service, a message published or consumed? What does the code do when that call fails or times out after the effect already happened, and can the same request or message arrive twice?
4. **Promises.** State, one sentence each, what must always hold for users here: nothing counted twice, nothing lost, nothing processed twice, a final state stays final. Derive them from the code and its comments.
5. **Interleavings.** For each promise, try to break it with two actors, two runs of one actor, or one actor plus a crash or failed commit at each step boundary. Use only the step boundaries from part 3. Write each candidate as a numbered sequence of steps (actor, step, `file:line`). Then replay it against the code: for every step, look for a lock, condition, unique key, or check that makes that step impossible in that order. A candidate is wrong until every step is shown possible. Drop it when one step is not, and record which step and why.
6. **Promises that hold.** List each promise you could not break and the lock, condition, or key that holds it.

The audit is complete when every promise from part 4 appears in a surviving finding, in part 6, or in both.

## Report

- **Findings**: for each, the step sequence in the code's words with `file:line`, the harm in one sentence, the condition it needs in practice (two instances, a run longer than the schedule interval, a failed commit), and its status: **confirmed** (every step and trigger condition is established from the code) or **conditional** (depends on a deployment or runtime fact only the user knows; name that fact). For example: "1. Run A reads `last_order_id` (`settle_orders.go:41`) before it takes the lock. 2. Run B takes the lock, settles orders 101 to 200, saves `last_order_id = 200`, and releases the lock. 3. Run A takes the lock and settles from 101 again. Harm: orders 101 to 200 are settled twice. Needs: a run that outlasts the schedule interval. Status: conditional (whether a run can outlast the schedule interval)."
- **Replay**: which code each finding was replayed against, step by step, showing why each step can happen in that order.
- **Dropped**: each candidate dropped on replay, with the step that cannot happen and the reason.
- **Holds**: each promise that held, and why.
- **Questions**: the facts only the user can supply, and which findings each answer confirms or clears.
- **Scope**: the flow, actors, and files read, and what was left out.

Say what the report is not. It is not a proof: it covers the orders this reading found, and a different reader may find a different set. It does not guard future changes; that takes fixes and tests, which the user decides on and this audit does not make.

## When not to use

Single-threaded pure logic has no interleavings to find; read or test it directly. For style review or a general review of a diff, use the `code-review` skill.
