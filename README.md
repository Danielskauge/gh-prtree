# gh prtree

Shows your open pull requests in the current repo as a stack tree, with a
short colored word for anything that needs attention.

```
#246739 [lldb] Fix escaping in generated command option descriptions  rebase
└ #246740 [lldb] Declare UUID/Architecture option groups in TableGen
  └ #246757 [lldb] Declare OptionGroupPlatform options in TableGen    ci-fail review
#241681 [RuntimeLibcalls] Add wchar_t support                         ready
```

## Install

Needs the [GitHub CLI](https://cli.github.com), logged in.

```
gh extension install Danielskauge/gh-prtree
```

Update with `gh extension upgrade prtree`.

## Use

```
gh prtree            # show the tree
gh prtree open 123   # open PR #123 in the browser
```

## Words

| | |
|---|---|
| `draft` | still a draft |
| `conflict` | merge conflicts |
| `changes` | changes requested |
| `ci-fail` | a check failed |
| `review` | waiting on a reviewer |
| `no-reviewer` | review required, nobody requested |
| `rebase` | behind its base branch |
| `ci-running` | checks still running |
| `ready` | can be merged now |

A PR stacked on another open PR never shows `ready`, since it can't merge
first. `*` marks the PR for your checked-out branch.
