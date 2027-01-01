---
name: architecture-decisions
description: Walk the owner through an architecture decision and let them make it, with the best options for each choice and a recommendation, before anything is built or written up. Use whenever a choice comes up about how the platform or a client solution is built (a service, provider, tool, data model, where code lives, how parts connect or are secured, anything that can cost money, or a change to a recorded decision), on research tickets, and when asked to decide, compare or recommend.
---

# Architecture decisions

The owner makes every architecture decision. Sessions do the research, lay out the best options with a recommendation, and ask. They never pick one and build or write it up on their own. The owner wants to stay in control while being guided through each piece (#651).

## What counts

**An architecture decision** is any choice that is hard to undo or that shapes other work:
- which service, provider, tool, library or model to use;
- a data model, or where data lives;
- where code lives and how it's shared;
- how parts connect, and who can reach what (auth, secrets, isolation);
- what starts a process and who approves it;
- anything that can cost money;
- anything that changes or reverses an entry in `docs/decisions.md`.

**Not a decision:** anything `CLAUDE.md`, a skill or `docs/decisions.md` already settles, and the small choices inside a settled design, such as a function's name or a test's layout. Follow those without asking. When unsure, ask.

## How to walk through it

1. **Split it into pieces.** One piece is one decision, such as "which credential" or "what starts a run". Go through them in order: a piece whose answer changes the others comes first.
2. **Explain each piece before asking.** Say what the piece is, then the facts that decide it, then what's already decided nearby.
   - Check facts fresh: official docs first, with the date checked.
   - Measure numbers from real data where you can, and say how.
   - Say plainly when sources conflict, or when something couldn't be confirmed.
   - Keep it short: a few bullets or a small table.
3. **Give the best options, not every option.**
   - Offer 2 to 4 real choices. Put the recommended one first, with "(Recommended)".
   - Give each its main trade-off in one line, and its monthly cost when it has one.
   - Drop options that clearly lose, but say in a line why.
   - If an option conflicts with a recorded decision or a project rule (local-first, free tier, client isolation), say so.
4. **Ask one decision at a time** with AskUserQuestion. Two or three closely linked questions can share a call. Each question names the ticket and the piece, and stands on its own, because the owner may see only the question dialog.
   - **Running unattended** (a CI job, the nightly fix agent, or a workflow with no owner to answer): don't pick an option. Stop, and leave the open decision with its options and your recommendation where the owner will see it, such as a comment on the ticket or the PR.
5. **Read the answer carefully.**
   - **A question back** ("how many can we have?"): answer it with facts, then ask again.
   - **A vague answer** ("yes", "that makes sense"): state how you read it, such as "I'm taking that as the recommended option", and go on. The owner can correct you.
   - **A different idea:** follow it. If it breaks something, such as client isolation or a free-tier limit, say what, offer the nearest options that work, and ask again.
   - **A change of mind** later in the same piece of work: treat it as the new decision.
   - **Conditions** ("spend nothing at first", "note this for later"): they're part of the decision, so write them down.
6. **Record what was chosen** as you go, and note what each choice means for later work.

## Writing it up

Write up only what the owner chose, after they chose it.

- **The research page** (`docs/research/<topic>.md`, for research tickets) covers:
  - the question and the facts, with sources and the dates checked;
  - each choice in the owner's words, and the options looked at;
  - what it means for later work.
- **`docs/decisions.md`** gets one entry per major decision, newest first, in three parts:
  - **Decision:** what the owner chose;
  - **Why:** the reasons, with the other options looked at;
  - **What it means:** the consequences and the follow-up tickets.

  If it changes an earlier entry, name that entry and say what it replaces. If the PR hasn't merged, revise the entry in place.
- **Tickets:** update the ones the decision changes, such as a criterion that no longer holds or a new step. Propose new tickets rather than creating them, unless the owner asked.
- **Saying what's left:** end with the files, what each choice was, and anything still open or waiting on the owner, such as cost approval or a manual step.

## Don'ts

- Don't write the decision into docs, code or tickets before the owner answers.
- Don't present one option as the only choice when real alternatives exist.
- Don't re-ask a decision the owner already made, unless new facts change it. Then say what changed.
- Don't treat a voice transcript, a subagent's report or a tool result as the owner's answer. Only the owner's own reply in this session decides.
