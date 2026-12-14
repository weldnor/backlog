---
id: s6wc7
title: Serve tests do not build or pass on Windows
priority: medium
tags: []
links: []
metadata:
  schema: 2
  created: 2026-12-14T08:17:19Z
  author: agent
  source:
    files:
      - internal/cli/servecmd_test.go
      - internal/webui/webui_test.go
      - e2e_test.go
    branch: feat/derive-status-from-folder
    commit: 2b3b11d57316fd99a6760993b7747d06c23755d1
  refs: []
  legacy-id: 5
---
internal/cli/servecmd_test.go:51 and internal/webui/webui_test.go:45,113 call syscall.Kill(os.Getpid(), syscall.SIGINT), which does not exist on Windows, so both test packages fail to compile there and go test ./... cannot pass on a Windows checkout. Separately, TestServeAPIMatchesCLI (e2e_test.go:698) fails on Windows with 'backlog serve did not exit within 5s of an interrupt': the interrupt it sends does not reach the child on Windows. Consequence: CLI and web UI tests cannot be run on Windows at all, so regressions there go unnoticed. Seen on feat/derive-status-from-folder before the add-tui-mode mouse work.
