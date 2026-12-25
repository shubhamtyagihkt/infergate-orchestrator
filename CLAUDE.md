# infergate-orchestrator

## Pull requests and commits

- Small PRs, stacked on each other when they depend on each other. A person reviews and merges; never merge yourself.
- Short, descriptive PR descriptions: what changed, why, and how it was checked.
- No `Co-Authored-By` trailers and no "Generated with" lines, in commits or PRs.
- Never expose secrets, personal or sensitive information in commits or PRs: code, tests, fixtures, logs, screenshots, messages, local paths. Check each diff for them before pushing.
- Public repos: commit with the GitHub noreply email.

## Code

- Keep it clean and simple.
- Every change or new feature has unit tests.
- Service level tests (SLTs) cover each feature of this backend.
