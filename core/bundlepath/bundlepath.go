// Package bundlepath derives superd's install-location-specific configuration — the run directory it
// rendezvouses in and the argv of the child it supervises — from the running executable's own path.
//
// It exists because of a measured failure, not a preference (REPORT-BUNDLE-SKELETON.md §5 Finding B,
// measured on the box 2026-07-28): the app-sandboxed shell cannot spawn /bin/launchctl setenv, so the
// SUPERD_TARGET_CMD / SUPERD_RUN_DIR that superd used to REQUIRE are never injected — an
// SMAppService-activated superd Fatalfs on missing env and KeepAlive-thrashes, which is the v1
// crash-loop-forever failure (docs/02 §4.1) re-created by configuration instead of by code. And the
// shell's run dir is inside its sandbox container while superd, a non-sandboxed LaunchAgent, uses the
// real ~/Library/Application Support: two processes that each believe they are rendezvousing and are not.
//
// Operator decision (Dave, 2026-07-28, BUILD-QUEUE.md Q3, option (b)): superd derives both from its own
// executable path; the environment variables are demoted to optional DEV OVERRIDES, never required.
//
// The rule this package enforces is "never guess". A guess is how a supervisor supervises the wrong
// binary and reports success. There is no fallback to the bare sibling, to $PWD, or to .run/ — an
// underivable target is ErrNotBundled and the caller must fail closed.
//
// L0 core: stdlib only (the core-is-the-floor depguard rule, .golangci.yml). Implemented to
// gates/superd-resolve/CONTRACT.md, which was written without reading this file.
package bundlepath

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Layout is superd's install-location-specific configuration, derived rather than injected.
type Layout struct {
	// RunDir is the absolute shared rendezvous dir. superd creates it if absent — but only after every
	// value validates, never before (a run dir left behind by a daemon that never ran reads to an
	// operator as a working install).
	RunDir string
	// Target is the argv of the supervised process; Target[0] is an absolute path. An argv and not a
	// string so a bundle installed at a path containing a space ("~/Downloads/superConductor 2.app",
	// what macOS produces from a second download) is not word-split into a command that cannot exist.
	Target []string
}

// ErrNotBundled is returned when the executable is not inside a superConductor bundle and no override
// supplies the value. Callers match it with errors.Is; every return wraps it with the path that was
// examined, because an operator on an air-gapped box must learn WHERE superd looked, not merely that it
// refused.
var ErrNotBundled = errors.New("not inside a superConductor bundle")

// Resolve derives the Layout from the running executable's own path and the user's home directory. Both
// are parameters rather than read from the process so this is drivable hermetically.
//
// execPath must be the REAL executable — os.Executable() with symlinks resolved. Not os.Args[0] and not
// os.Getwd(): launchd controls neither, so neither is evidence of anything.
//
// Only the TARGET can be underivable. RunDir follows from homeDir alone, so it is populated on the error
// return too — that is what lets a caller whose target comes from an override (the gates/superd and
// gates/superd-deploy families, which drive superd from a plain build directory) treat the refusal as moot.
//
// Those drivers were first written here as "scripts/run.sh, the gates/superd family". RETRACTED
// (gates/superd-resolve/CONTRACT.md change-log row 2, builder finding F-Q3-2, measured twice): nothing in
// scripts/ or the justfile launches superd at all. The conclusion is unaffected — the overrides stay, and
// RunDir is still populated on the error return — but "the dev launcher uses them" and "only two gate
// families use them" are materially different premises for whoever next decides whether they may be dropped.
func Resolve(execPath, homeDir string) (Layout, error) {
	if homeDir == "" {
		return Layout{}, errors.New("cannot derive the run dir: no home directory")
	}
	// The real, non-sandboxed rendezvous dir that superd and the scd it spawns share. That pair is the whole
	// claim. This line also asserted agreement with the shell's own runDir (Anchors.swift) and dated any
	// divergence to a hypothetical future Apple relocation; RETRACTED (gates/superd-resolve/CONTRACT.md
	// change-log row 3) — MEASURED FALSE, and false NOW: the shell ships ENABLE_APP_SANDBOX = YES and the
	// App Sandbox redirects HOME itself, so the same expression evaluated in Swift resolves inside the
	// shell's container (24BUNDLE-P1, both sides executed on the box 2026-07-28). The derivation below is
	// unchanged and correct for superd<->scd, which is what this package owns; the shell's half of the
	// rendezvous is broken today and its remedy is an open operator design decision, not a value to agree with.
	lay := Layout{RunDir: filepath.Join(homeDir, "Library", "Application Support", "brain", "run")}

	// The bundle shape: <root>/Contents/MacOS/<exe>.
	macOS := filepath.Dir(execPath)
	if filepath.Base(macOS) != "MacOS" || filepath.Base(filepath.Dir(macOS)) != "Contents" {
		return lay, fmt.Errorf("%w: %s does not sit at <bundle>/Contents/MacOS/", ErrNotBundled, execPath)
	}

	// The NESTED scd.app's main executable — not the bare Contents/MacOS/scd sibling. That is not
	// cosmetic: a bare nested Mach-O carrying the keychain entitlement is AMFI-SIGKILLed at exec (Finding
	// A, proven on the box 2026-07-28), so resolving to the sibling ships a supervisor whose child dies on
	// every single spawn — supervision that looks alive and delivers nothing.
	target := filepath.Join(macOS, "scd.app", "Contents", "MacOS", "scd")
	// The shape is not the evidence; the target existing is. A bundle-shaped path pointing at nothing (a
	// partial or broken install) is precisely the guess this package exists to refuse.
	if st, err := os.Stat(target); err != nil || st.IsDir() {
		return lay, fmt.Errorf("%w: %s is bundle-shaped but has no helper executable at %s",
			ErrNotBundled, execPath, target)
	}

	lay.Target = Compose(target, lay.RunDir)
	return lay, nil
}

// Compose builds the supervised child's argv: the one place that knows the shape of the command superd
// spawns. It is the same argv shape scripts/run.sh:151 uses to launch scd — `scd --run-dir <dir>`, verified
// at acceptance — so a developer's scd and a supervised one are handed their rendezvous dir the same way.
//
// It was also described here as matching the SUPERD_TARGET_CMD Anchors.swift composes. RETRACTED
// (gates/superd-resolve/CONTRACT.md change-log row 3): the value the shell composes is fed to the launchctl
// setenv path that is measured dead under the App Sandbox, so agreeing with it is evidence of nothing.
//
// It is exported because the run dir may be overridden independently of the target (SUPERD_RUN_DIR alone
// is a supported dev configuration), and the argv must then carry the OVERRIDDEN dir. A caller that
// composed against the derived dir and overrode RunDir afterwards would leave superd supervising out of
// one directory while the child it spawned writes to another — Finding B re-created inside one process.
// Composing from one function makes that a thing you cannot express rather than a thing you must remember.
func Compose(targetExec, runDir string) []string {
	return []string{targetExec, "--run-dir", runDir}
}
