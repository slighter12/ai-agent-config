---
name: ketchup
description: "Catch the user up on what changed in this chat since their last message, in plain words. List every item waiting on them with what they need to decide it from the reply alone."
disable-model-invocation: true
metadata:
  invocation: user
  opencode/autoinvoke: "false"
---

# Ketchup

Catch the user up on what changed in this chat since the last message they wrote before `/ketchup`, and help them understand each change, not only where it stands. Then lay out every call waiting on them so they can make it from your reply alone. Notifications and subagent results are not their messages. Assume the user remembers their last message and nothing after it.

Use plain words, short sentences, no jargon, like one person catching up another. Say what changed for the user, not how you did it. Say "the tests pass", not "CI is green". Leave out hashes, file paths, commands, build numbers, and test counts unless the user needs one to act. Call each PR, branch, or agent by a name the user would know, not by a label you invented. If a fact needs context to make sense, give the context or leave the fact out.

## Gather what changed

Keep this turn read-only: do not change code, start an app or a job, or post anything. Collect your own work since that message, reports from subagents, and messages from anyone else in this chat. Check the current state of each PR, CI run, or agent this chat touched. Check each number you will show against the facts it comes from, and say so when you correct one.

An action item is a call or step only the user can take, such as a product choice, an approval, an irreversible action, or access you lack. Include any still waiting on the user, even one raised before their last message. Work you can still do yourself is not an action item. Never make up a call to fill the reply.

## Write the reply

1. **Open** with one short sentence that names what waits on the user, or says nothing does. If nothing happened and nothing waits on the user, say so and stop.
2. **What happened**, under 100 words: one short bullet per thing the user asked for, with what came of it, and whether it is done, still running, failed, or not checked. Name any bug found and fixed on the way. Never mark something done that still waits on the user, and leave out anything the action items say. Then name in one line any work left that you can do yourself.
3. **Action items**, about 30 words each, riskiest first: the call, your pick, what it changes for users, the evidence behind your pick, and its risk. Give each item's risk even when it is low. Anything that must happen first, and anything that cannot be undone, goes in your pick. For a call between options, give every option the work weighed, each with what it gets the user and what it costs.

Never cut an action item to stay under a word count. Write "unknown" for a fact the call needs that you do not know. A link can add depth, but the reply alone must be enough to decide.
