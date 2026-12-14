---
id: zz5tt
title: 'permute() drops the -- terminator, so a title or query starting with ''-'' is unusable'
priority: medium
tags: []
links: []
metadata:
  schema: 2
  created: 2026-08-30T23:06:03Z
  author: agent
  source:
    files:
      - internal/cli/cli.go
    branch: main
    commit: 42ade6e7cb1cd0d814f24d730fe7ad6184f22dc2
  refs: []
  legacy-id: 3
---
internal/cli/cli.go:189 permute() moves options ahead of operands before flag.Parse. When it sees '--' (cli.go:193) it appends the rest as operands and breaks, but it does NOT re-emit a '--' into the returned slice. flag.Parse then receives operands with no terminator, so any operand beginning with '-' is re-interpreted as a flag and the command fails with 'flag provided but not defined'. Verified: 'backlog add "-> fix the thing"' AND 'backlog add -- "-> fix the thing"' both exit 2. There is no working escape. Same root cause affects 'search' and any operand-taking command. The add path is the capture hot path and agents will produce titles beginning with '-' or '--'. Fix: have permute keep a literal '--' in front of the operand group (or otherwise pass operands through untouched).
