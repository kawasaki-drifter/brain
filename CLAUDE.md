# brain — standing rules for every Claude Code context in this repo

You are working in `~/code/ai-root/brain`, a Go product built on a pinned copy of the superConductor core.
Read `docs/00-PRODUCT.md` (the constitution: it outranks any brief), `docs/01-ARCHITECTURE.md`,
`docs/CORE-IMPORT.md` and the `docs/design/` specs before changing anything.

## Hard rules

1. **Never touch `~/code/ai-root/superConductor` or any `superConductor-*` folder.** Read it for reference if
   you must; never write, never run git commands that write (status refreshes the index: use
   `git -C ../superConductor log` / `show` only). superConductor is paused and its installed app is live.
2. **Never use superConductor's state.** No `~/.superconductor`, no `SC_*` variables, no superConductor keychain
   tag or access group, no port 11434 (that is the host's / superConductor's Ollama). brain's are `~/.brain`,
   `BRAIN_*`, its own tag/group, its own Ollama port when one is needed.
3. **brain publishes nothing over any wire.** No CoT, chat or SA to a TAK server or mesh; nothing produced to
   Kafka; no Mumble transmit. A design that needs to send is wrong.
4. **Never `git push`. Never touch `/Applications`. No `sudo`. No `launchctl`. No `ollama pull`.**
5. **Synthetic, or openly licensed real data that is credited and kept outside the repo** (ruled
   2026-12-10). Real footage/datasets are allowed only when openly licensed, cited in
   `docs/DATA-SOURCES.md`, and stored under `~/.brain/datasets/` — never committed. No real callsigns
   or places otherwise; no footage fetched without a clear licence and credit.
6. **Licences.** No GPL/AGPL code linked into brain. OpenTAKServer may run as a separate process in a
   container for tests. New Go dependencies are vendored (`go mod vendor`) and recorded in the phase report.
7. **Commits.** Small, on the phase branch, with a clear message ending:
   ```
   Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
   Claude-Session: https://claude.ai/code/session_01NFca7gvjSEe3LhU1GsW3Py
   ```
8. **Reports are files.** Whatever you conclude goes in the phase's `ops/phase-N/` folder and is committed.
9. **No questions to the operator.** He is at his day job. Make the best call, record it with its reason in
   your report, and carry on. Stop only if continuing would break a rule above.

## Environment (the M5 Pro)

- Go 1.26.4 at `~/.local/go/bin/go`. Build offline from `vendor/` (`-mod=vendor` is the default here).
- Containers: colima is running (containerd). Use `colima nerdctl -- <args>` (there is no `docker`
  binary; `nerdctl.lima` does not work on this machine — its plain rootless mode isn't set up
  against colima's root-owned containerd).
- Python 3 is available for test harness scripts.
