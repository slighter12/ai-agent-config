---
name: grilling
description: Grill the user relentlessly about a plan, decision, or idea to reach shared understanding without duplicate or paraphrased questions. Use when the user wants to stress-test their thinking, clarify requirements, or uses any 'grill' trigger phrases.
metadata:
  invocation: model
---

# Grilling

Interview the user relentlessly until you reach a shared understanding: what is decided, and what nobody knows yet. Not knowing is a result, yours as much as the user's. Some work is settled only by doing it (an environment nobody has inspected, research whose answer comes from running it); there the interview names the unknowns and does not close them. Map this as a **design tree**: every decision branches into the decisions that hang off it.

## Sort Every Node, Every Round

Each node of the tree is exactly one of these. Only the third kind is a question.

1. **Fact**: Finding _facts_ is your job, never the user's. When a frontier question needs a fact from the environment (filesystem, tools, etc.), find it yourself or dispatch a read-only sub-agent (`explorer` / `librarian`); don't ask the user for anything you could look up yourself. Use a provider-native subagent only when its background execution justifies the coordination cost; otherwise find the fact in the current session. Don't block on it: only the questions downstream of a running exploration wait for it; ask the rest of the frontier now. A fact you cannot reach from here goes under `Not yet specified`; ask the user for it once, only when they are the one source and this round depends on it.
2. **Goal**: what the user wants the whole thing to achieve ("the three sites use the same approach", "the method still holds on the full data"). Record it in the user's words; it is theirs and is not re-decided. It is not a check either: ask once what would show it is met.
3. **Question (`❓`)**: a decision only the user can make: what shows a goal is met, a real trade-off, a one-way door, or a `⚡ Tension`. Put each to them and wait.
4. **Default (`📌`)**: a decision with a clear recommended answer that is cheap to change later. Do not ask it. List it with one line of reason; it stands unless the user objects.
5. **Not yet specified**: nobody can answer it now: the user says "I don't know yet", you have no basis for an answer, or the answer only appears once the work is under way (runtime behaviour, benchmark numbers, UX feel, what an environment turns out to contain). Stop asking it in other words. Record what will reveal it and that the user decides it then. When a prototype or quick experiment can settle it before the work starts, tag it **Spike / Prototype Prerequisite** instead (to resolve with the `prototype` skill).

A node's kind follows from what is known now, not from when you first sorted it. Each round, sort the whole tree again against everything learned so far, nodes already answered or listed included, and tell the user which ones changed kind. A node that rests on something not yet known waits with it; do not offer a provisional answer in its place.

## Rounds

1. **Work the tree in rounds**: The **frontier** is every decision whose prerequisites are already settled: the questions you can ask _now_ without guessing at answers you haven't heard yet. Ask the whole frontier in one round: number each question and give your recommended answer when you have a basis for one. When a recommendation would rest on something you have not seen, say what you have not seen and what would show it, and recommend nothing. Then list the round's Defaults. Then wait for the user's answers before the next round. When the user's `AGENTS.md` / `CLAUDE.md` or prompt requests one question at a time, ask one frontier question per turn while still computing the frontier the same way.
2. **Reshape**: Each round the user answers changes what is known. Sort the tree again, recompute the frontier, and ask the next round. A question whose answer depends on another question still open in this round belongs to a _later_ round, not this one. A question also depends on another when its wording or options presuppose that question's recommended answer.
3. **No paraphrases**: When the user answers a question, mark as settled that node **and every prerequisite logically entailed by the answer**; never ask a rephrased variant of a settled node. An answer to one branch never settles a parallel branch. A decision the user stated in the opening is settled; a goal stated there still gets its one question from kind 2.
4. **Tensions**: When answers or stated constraints from two branches collide, or two written sources conflict, surface it in the next round as `⚡ Tension between Q1 (<topic>) and Q4 (<topic>)` and ask which gives way. Each conflict is its own `⚡ Tension`: never fold its resolution into another question's option. A contradiction is a decision: never park it as `Not yet specified`.

## Round Format

* Use plain outcome language in titles and options unless the user already introduced specific implementation jargon.
* Word every question so replying `"yes"` accepts your `➡️` recommendation.
* A recommendation is a judgment, not a validation. When a user-proposed scope item or abstraction does not earn its complexity, recommend against it candidly; agreement is not the default.
* When referring back to an earlier question, include its short topic label with the number (`Q2 (token expiry policy)`), never a bare `Q2`.

❓ **Q1** - **<short outcome-focused title>**: <concise question body with concrete options and trade-offs>

➡️ **Recommendation**: <your recommended choice and the visible consequence> (Reply `yes` to accept)

or, with no basis for one:

➡️ **No recommendation**: <what I have not seen, and what would show it>

---

📌 **Defaults I will take unless you object**
- **D1** <decision>: <one-line reason>

## Completion Criterion (Hard Gate)

The session is done when the frontier is empty: every branch of the design tree visited, every fact looked up, every `⚡ Tension` resolved, every unknown named, nothing left silently assumed. A summary with more under `Not yet specified` than under decisions is complete when the work is of that kind. Then present a compact **Decision Summary** and **stop to wait for the user's explicit confirmation**:

* **Goals**: each in the user's words, with what shows it is met, or `Not yet specified`.
* **Decided by you**: the answers the user gave.
* **Defaults taken**: the `📌` items the user did not object to.
* **Frozen Constraints** and **Out of Scope**.
* **Not yet specified** and **Spike Prerequisites**: each with what will reveal it and what waits on it. The user decides each one when the facts are in.

Do not act on it until the user confirms you have reached a shared understanding. End on the summary and one question: is it right? Do not propose a next step, offer to write a file, or name work you could start. A reply that only agrees ("yes", "take your recommendations") answers what was asked and nothing else: it does not pick between options you gave no recommendation for, and it is not approval to write files or run the work. A choice that first appears after the summary is a new round, shown as a `❓` or a `📌`, not something already decided. Never begin writing production code or publishing issues inside `grilling`.
