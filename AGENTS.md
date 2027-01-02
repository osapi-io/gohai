# AGENTS.md

Test: `just test` | Before you commit: `just ready`

Read [CONTRIBUTING.md](CONTRIBUTING.md) first. It gives:

- the prerequisites and the setup
- the code style and the test conventions
- the pull request workflow

These rules apply to agents and to people. This file has only the rules that are
specific to agents. They apply to each coding agent.

## Run tools

Run tools through `mise`, not from your path:

```bash
mise exec -- just test
```

`mise` is active in the shell of a person. It supplies the versions that
`.mise.toml` declares. The shell of an agent does not activate `mise`. Thus a
bare `just` runs the version that is installed globally. That version is usually
older.

The symptom is a check that fails here but passes in CI, on a file that nobody
changed. If this occurs, find the version that ran. Do this before you accept
the failure as real.

## Before you write a collector

Read [docs/methodology.md](docs/methodology.md) before you write or change a
collector. These parts of it are mandatory:

- The decision order for backing libraries.
- The three-tier ladder for field names.
- The rule to compare with Ohai's data sources.

A reviewer returns a collector that does not follow them.

## Skills

The skills of gohai are in the binary, under `internal/skills/resources/`.
`gohai skill list` lists them, `gohai skill get --name <skill>` prints one, and
`gohai skill install` writes them into a repository for Claude Code or Codex,
with the gohai section of `AGENTS.md`, from `internal/skills/section.md`. Each
skill sends the agent to the commands of the binary, such as
`gohai extension spec get --json`. Do not copy the output of a command into a
skill.

| Skill                                                                 | Use it to                                                         |
| --------------------------------------------------------------------- | ----------------------------------------------------------------- |
| [gohai](internal/skills/resources/gohai/SKILL.md)                     | Read the facts of a host, and validate them                       |
| [gohai-extension](internal/skills/resources/gohai-extension/SKILL.md) | Write a collector outside gohai, test it, and build gohai with it |

## Where the rules come from

[CONTRIBUTING.md](CONTRIBUTING.md#before-you-start) names the design pages. If a
rule here and a design page do not agree, obey the design page. Say that they do
not agree. Do not use the code to decide.

The decisions of the organization are ADRs in
[adr/ of specs](https://github.com/osapi-io/specs/tree/main/adr). Read the ADRs
of an area before you change or review it. An accepted ADR is settled. If you do
not agree with it, write a note that proposes a new ADR.

Build each concept one way everywhere. A change deletes what it makes
unnecessary, in the same change.
[Design](https://github.com/osapi-io/specs/blob/main/CONSTITUTION.md#design) in
the constitution has the rules.

## Track work in issues

Work that you agree to do later is an issue in the repository where the change
goes. A problem that you find during a different change is also an issue. Open
the issue when you agree to the work or find the problem. Before you open it,
look for an issue that has the work.

An independent agent checks your findings before you open the issue or start the
work. Use a new agent, not a fork, because a fork has your context. Give it the
goal, the files and your list. Do not give it your reasons. The agent finds what
the list does not have or has incorrectly. It measures each claim with a
command. Decide which of its findings are valid. Change the list. Send the list
to the agent again for a review. Stop when the agent approves the list, or after
three rounds. Then open the issue or start the work. Write the rounds of the
check in the body of the issue or of the pull request. Write each finding that
is still open there too. A finding of a reviewer does not need this check,
because the reviewer is an independent agent.

Your task list, your memory and the text of the session are not records. They
stop when the session stops, and nobody else can read them. Use a task list only
for the steps of the change that you do now. Each item that is not done when the
change merges becomes an issue, or you delete it.
[Tracking](https://github.com/osapi-io/specs/blob/main/CONSTITUTION.md#tracking)
has the rule.

## Commit trailer

When an agent writes a commit, end the commit message with a trailer that names
the agent. Use the trailer that the documentation of the agent gives.

## Design pages

**The design is in the design pages.** Write or change the page in
[osapi-io/specs](https://github.com/osapi-io/specs) before you build. If the
build shows that the page is wrong, correct the page. A design page in this
repository becomes incorrect when the code changes. No check finds the
difference.
