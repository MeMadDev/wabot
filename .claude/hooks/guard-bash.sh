#!/bin/bash
# guard-bash.sh — PreToolUse hook for the Bash tool.
#
# Reads the hook JSON on stdin and DENIES (exit 2, one-line reason on stderr) only:
#   1. docker rm|stop|kill … ss-testpg      (the shared test Postgres container)
#   2. git add -A | git add --all | git add .
#   3. git stash (any form)
#   4. git reset --hard
#   5. git clean with -f / --force
#   6. git push --force | --force-with-lease | -f
#   7. `source .env` / `. .env` in the same command as `go test`
# Everything else is allowed (exit 0): git reset (mixed/soft), git add <paths>,
# docker exec/start/ps/logs ss-testpg, docker rm of any other container, …
#
# Best-effort, not a security boundary: it matches the command TEXT at command
# positions (line start, or after ; & | ( { ` then/do/else). It does not see inside
# `bash -c "…"`, scripts, aliases or xargs. Text inside an echo or a commit message
# is not matched, but a heredoc line that BEGINS with one of these commands is —
# write such text with the Write tool instead. For hard guarantees use permission
# deny rules in settings.
#
# Not wired up here on purpose: the orchestrator reviews this file and adds it to
# .claude/settings.json (PreToolUse, matcher "Bash") itself.
#
# Fails OPEN (allows) when jq is missing or the input is not the expected JSON.
#
# ── Test commands (run from the repo root) ───────────────────────────────────
#   t() { printf '%s' "$1" | jq -Rs '{tool_name:"Bash",tool_input:{command:.}}' \
#         | .claude/hooks/guard-bash.sh; echo "exit=$? :: $1"; }
#   # must DENY (exit=2)
#   t 'docker rm -f ss-testpg'
#   t 'docker stop ss-testpg'
#   t 'cd web && docker kill ss-testpg'
#   t 'git add -A'
#   t 'git add .'
#   t 'git add --all && git commit -m x'
#   t 'git stash'
#   t 'git reset --hard HEAD~1'
#   t 'git clean -fd'
#   t 'git push --force origin main'
#   t 'git push -f'
#   t 'set -a; source .env; set +a; go test ./...'
#   # must ALLOW (exit=0)
#   t 'git reset HEAD web/lib/api.ts'
#   t 'git reset --soft HEAD~1'
#   t 'git add CLAUDE.md docs/kb/INDEX.md'
#   t 'git add ./docs/kb .gitignore'
#   t 'docker exec ss-testpg psql -U postgres -c "create database t1"'
#   t 'docker start ss-testpg'
#   t 'docker rm -f ss-testpg-scratch'
#   t 'git push origin main'
#   t 'git push -u origin feature-f'
#   t 'git clean -n'
#   t 'set -a; source .env; set +a; go run ./cmd/ticket list --dev x'
#   t 'go test ./...'
#   t 'git commit -m "docs: never git add -A or git stash"'
#   t 'git status --short && git diff --stat'
# ─────────────────────────────────────────────────────────────────────────────

command -v jq >/dev/null 2>&1 || { echo "guard-bash: jq not found, guard skipped" >&2; exit 0; }

input=$(cat)
tool=$(printf '%s' "$input" | jq -r '.tool_name // empty' 2>/dev/null)
[ -n "$tool" ] && [ "$tool" != "Bash" ] && exit 0
cmd=$(printf '%s' "$input" | jq -r '.tool_input.command // empty' 2>/dev/null)
[ -z "$cmd" ] && exit 0

deny() { echo "BLOCKED by guard-bash: $1" >&2; exit 2; }
has()  { printf '%s\n' "$cmd" | grep -Eq -- "$1"; }

# A command position, then optional wrappers (sudo, env, VAR=value …).
P='(^|[;&|({`]|(^|[[:space:]])(then|do|else)[[:space:]])[[:space:]]*((sudo|command|time|exec|env|nohup)[[:space:]]+|[A-Za-z_][A-Za-z0-9_]*=[^[:space:]]*[[:space:]]+)*'
# `git`, with optional global options such as -C <dir> or -c k=v.
G="${P}git([[:space:]]+-[Cc][[:space:]]+(\"[^\"]*\"|'[^']*'|[^[:space:]]+))*[[:space:]]+"
# Any arguments that stay inside the same simple command.
A='([^;&|]*[[:space:]])?'
# End of a word.
E='([[:space:]]|$|[;&|)`])'

has "${P}docker[[:space:]]+(container[[:space:]]+)?(rm|stop|kill)[[:space:]]+${A}[\"']?ss-testpg[\"']?${E}" \
  && deny "ss-testpg is the shared test database container: never stop, kill or remove it. Create your own database inside it and drop only that (docs/kb/code/RUN.md)."

has "${G}add[[:space:]]+${A}(-A|--all|\.)${E}" \
  && deny "git add -A / --all / . stages other agents' work in the shared tree. Stage explicit paths."

has "${G}stash${E}" \
  && deny "git stash hides other agents' uncommitted work in the shared tree. Leave the tree as it is and ask the orchestrator."

has "${G}reset[[:space:]]+${A}--hard${E}" \
  && deny "git reset --hard destroys uncommitted work in the shared tree. Use git reset (mixed) on explicit paths, or ask the orchestrator."

has "${G}clean[[:space:]]+${A}(-[A-Za-z]*f[A-Za-z]*|--force)${E}" \
  && deny "git clean -f deletes other agents' untracked files. Remove only the files you created, by path."

has "${G}push[[:space:]]+${A}(--force|--force-with-lease(=[^[:space:]]*)?|--force-if-includes|-[A-Za-z]*f[A-Za-z]*)${E}" \
  && deny "force push is not allowed. Only the orchestrator pushes, without --force."

if has "(^|[;&|({\`[:space:]])(source|\.)[[:space:]]+[\"']?([^[:space:];&|\"']*/)?\.env[\"']?${E}" && has "(^|[^[:alnum:]_-])go[[:space:]]+test${E}"; then
  deny "never source .env for go test: it points DATABASE_URL at production. Use your own database in ss-testpg (docs/kb/code/RUN.md)."
fi

exit 0
