---
id: ckhyn
title: 'Atomic writes are not flushed to the directory, so a crash can lose a just-captured task'
priority: low
tags: []
links: []
metadata:
  schema: 2
  created: 2026-08-30T23:06:11Z
  author: agent
  source:
    files:
      - internal/store/write.go
    branch: main
    commit: 42ade6e7cb1cd0d814f24d730fe7ad6184f22dc2
  refs: []
  legacy-id: 4
---
internal/store/write.go: WriteFileAtomic and Create both call f.Sync() on the file contents (writeAndClose, write.go:159) and then os.Rename (write.go:147, write.go:65), but never fsync the parent directory. f.Sync() makes the bytes durable; it does not make the rename that publishes the name durable. After a power loss immediately following 'backlog add', the new task file can be absent even though the command returned success. The doc comments frame these as atomic writes with a durability implication ('a reader sees ... the whole new one'); atomicity holds, durability does not. Low severity because the project treats a git commit as the real durability boundary and the crash window is small, but it is a concrete gap against what the comments imply. Fix: open the parent dir and Sync() it after the rename.
