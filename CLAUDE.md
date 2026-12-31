Read CONTRIBUTING.md first; it is how we work.

- Work in your own git worktree on your own branch cut from origin/dev. Related tasks may share one branch and PR (one theme); unrelated work gets its own. Never commit to dev or main.
- Every task has an issue (create one with the Task form if none exists). The PR closes each issue it covers (`Closes #1, closes #2`), is assigned to Fouchger, targets dev, and names which developer you are. Ask which developer you are if not told.
- Do not change docs/ in a code PR. Hand documentation to the Docs & Wiki session after the code merges.
- Do not merge PRs or change repository settings; Fouchger does that.
- The host has no python or node. Use Docker for anything else.
