**English** | [Русский](../../ru/development/workflow.md)

# Development workflow

Create a feature branch from `develop` in the existing checkout without a git worktree. Verify each stage before committing and pushing it. Open a final PR when the work is complete. Use `develop` as the working PR target unless the change has an agreed alternative. [OpenSpec](../../../openspec) holds requirements and tasks for active changes. After merging a proposal, archive it separately and check links from the new location.

## Working with subagents

Use Subagent Driven Development for independent stages. In a shared checkout, assign disjoint sets of files and run independent tasks in parallel when tooling and dependencies allow. Handle shared files and dependent tasks sequentially. The coordinator alone switches branches, integrates changes, commits, and pushes. If subagents or safe parallel execution are unavailable, record the reason and continue sequentially in the same checkout.

## Verification

Run the common tests, static analysis, and Windows cross-build from the repository root:

```sh
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
```

Verify native behavior on the target systems from the [runtime matrix](../../../openspec/specs/native-ui-runtime/spec.md). For GTK4, record the environment, including X11 or Xvfb. For Windows, record the OS version, architecture, and actual DPI when scaling matters. Report cross-builds, stub backend results, automated native checks, and manual confirmation separately. The [archive](../../archive/README.md) contains previous reports.

Update the Russian and English versions of current pages in the same PR. Check the language switchers, matching relative paths, anchors, and commands. Use shared link targets for code, specifications, historical reports, and evidence. Save PowerShell scripts containing Russian text as UTF-8 with a BOM, including copies in verification packages.
