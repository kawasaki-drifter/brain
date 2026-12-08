// Package sandbox executes generated analysis code under the macOS OS sandbox and returns the
// answer, contained. It is the single largest attack surface on the platform (docs/01 §8): the
// code/COMPUTE capability generates code and runs it HERE. Containment is by ENFORCEMENT, not by
// absence — network is denied by a Seatbelt profile, writes are confined to a scratch dir, and one
// watchdog enforces the wall-clock and memory bounds (Darwin ignores setrlimit AS/DATA; spike
// Caveat 1, spikes/L1.2-sandbox/FINDINGS.md). It NEVER degrades to running code un-sandboxed: if the
// sandbox cannot be established the run is refused (docs/04 #1, #11).
//
// This package carries exactly one provenance class — the caller assigns it when a Result becomes an
// envelope — and names none of the grounded classes: an ad-hoc code answer must never be dressed as
// cited corpus evidence (docs/02 S.3). That purity is gated (gates/L1.2 G1.2g).
package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Outcome is the closed set of ways a run ends. A run that was CONTAINED (network/write denied) or
// KILLED (timeout/oom) is reported as such, never dressed as a clean result and never as a fabricated
// answer (docs/01 §8).
type Outcome string

const (
	OK      Outcome = "ok"      // the code ran to completion within all bounds
	Denied  Outcome = "denied"  // the sandbox refused an operation (network / out-of-scratch write)
	Timeout Outcome = "timeout" // the wall-clock watchdog killed a runaway
	OOM     Outcome = "oom"     // the RSS watchdog killed an over-budget process
	Errored Outcome = "error"   // the code raised; reported honestly, WITHOUT a raw traceback
)

// Limits are the resource bounds (docs/01 §8). Every field is REQUIRED; Run refuses a zero field — an
// unbounded sandbox is not a sandbox (the shape of NewLoop refusing maxSteps<=0).
type Limits struct {
	Wall      time.Duration // wall-clock timeout; a watchdog SIGKILLs past it
	MaxRSSKB  int64         // resident-set cap in KB; an RSS-polling watchdog SIGKILLs past it
	MaxOutput int           // stdout byte cap; output truncated at the wrapper, never unbounded
}

// Result is a run's outcome. Provenance is assigned by the caller and only ever the one computed
// class (docs/01 §8, S.3): Code is carried alongside the answer (shown collapsed) so a careful
// operator can check the method; it is NEVER turned into a citation and the result is NEVER
// relabelled as grounded evidence.
type Result struct {
	Outcome Outcome // how it ended
	Stdout  string  // captured stdout, TRUNCATED to Limits.MaxOutput
	Code    string  // the exact code that ran, carried for display — not a citation
	Notice  string  // human-legible honest note for a non-OK outcome; NEVER a raw traceback
}

// Runner executes generated code under the OS sandbox. corpusDir is READ-ONLY and scratchDir is the ONLY
// writable path; READS ARE SCOPED TO THOSE TWO plus the interpreter's own system paths, and everything else
// on the box — the operator's home, a mounted mission scratch, the per-user temp tree — is DENIED BY
// ENFORCEMENT, as is the network.
//
// THE JOB IS ALSO A SINGLE PROCESS: the profile denies process-fork (buildProfile, OPEN-FINDINGS
// 24SPILL-P20), so a run cannot start anything that outlives it. The clause this replaces read "inherited by
// child processes (spike 2026-07-23)" and it was true — Seatbelt IS inherited across fork and setsid, which
// the prover re-measured while escaping this jail's watchdog, its resource caps and its caller's destroyer.
// What is inherited is the KERNEL's half; what was escaping is everything the GO PARENT enforces.
//
// THE READ SCOPING IS OPEN-FINDINGS 24SBOX-P1 (HIGH, prover pass 35) and it replaced a blanket allowance;
// buildProfile carries the measurement. Two things this comment used to imply and must not: corpusDir is
// where a corpus WOULD be, and `cmd/scd/compute.go`'s runDirs hands over a fresh EMPTY temp dir until
// provisioning exports one (its own comment says so, and calls it the honest cold state). So "analysis may
// read the store" was never true of the shipped product — which is exactly why the blanket read allowance
// it justified was not paying for anything.
type Runner interface {
	Run(ctx context.Context, code, corpusDir, scratchDir string, lim Limits) (Result, error)
}

const interpreter = "/usr/bin/python3"

// jailBinary is the OS containment binary, PINNED to its SIP-protected absolute path exactly as interpreter
// is. sandbox-exec is the program that actually enforces the Seatbelt profile — it IS the jail — so which
// binary the name resolves to is the whole of containment. Resolving it by name off the ambient PATH
// (exec.LookPath) returns the FIRST match, not this one: a decoy sandbox-exec earlier on an unpinned launchd
// PATH would be bound with err==nil and Run would exec the model's generated code through it UN-CONTAINED —
// fail-OPEN, the one outcome NewRunner promises can never happen silently (OPEN-FINDINGS 24SBOX-P3, prover
// pass 141). The appliance owns its jail binary the same way it owns its interpreter: by NAMING it, not by
// looking it up. Absence of this exact binary stays a refusal (NewRunner), so the fail-closed guarantee is
// unchanged — only the substitution hole is closed.
const jailBinary = "/usr/bin/sandbox-exec"

// psBinary is the watchdog's process-table tool, PINNED to its SIP-protected absolute path exactly as
// interpreter and jailBinary are. The RSS/OOM watchdog reads each process's resident-set size by forking
// `ps` (rssKB) to enforce Limits.MaxRSSKB and issue the SIGKILL — so which binary the name `ps` resolves
// to decides whether the memory cap is enforced at all. Resolving it by bare name off the ambient PATH
// (exec.Command("ps", …) → the ambient PATH's FIRST match) fails OPEN on substitution: a decoy `ps` earlier
// on an unpinned launchd PATH would emit bogus process rows whose pgid can never match the run's group, the
// per-pgid RSS sum stays 0, `rssKB > MaxRSSKB` is never true, and the OOM watchdog NEVER fires — MaxRSSKB
// silently unenforceable on every 100 ms poll of every compute request, while foreign code runs as the
// daemon (OPEN-FINDINGS 24SBOX-P4, prover pass 142). This is 24SBOX-P3's jail-binary asymmetry one seam
// over, on the containment watchdog's own tool. The appliance owns its watchdog tool the same way it owns
// its interpreter and jail binary: by NAMING it, not by looking it up. Absence of this exact binary stays a
// refusal (NewRunner), so the fail-closed guarantee is unchanged — only the substitution hole is closed.
const psBinary = "/bin/ps"

// pollInterval is how often the watchdog samples the child's RSS. The memory cap is soft/approximate
// (spike Caveat 1): between polls a runaway can overshoot; on the appliance's headroom that is
// immaterial. Small enough that the gate's watchdog bound is met promptly.
const pollInterval = 100 * time.Millisecond

// seatbeltRunner is the macOS Seatbelt runner. It holds no per-run state — every Run builds its own
// profile and script in a private work dir. Whether it also tears that dir down depends on WHO OWNS THE
// TREE it was created in: it does when the dir is in the process temp dir, and it deliberately does NOT
// when a caller supplied the base, because there the removal would disarm the caller's own destroyer
// (OPEN-FINDINGS 24SPILL-P18 — the reasoning is at the one line that decides it, in Run).
type seatbeltRunner struct {
	sandboxExec string // pinned absolute path to the SIP-protected sandbox-exec (jailBinary), not a PATH lookup
	interp      string // resolved interpreter path
	// workBase is the directory each run's private work dir is created UNDER. Empty means the process
	// temp dir, which is what the L1.2 livegate uses and what this package did unconditionally until
	// TRACKB-SEAL Session 1 — see WithWorkBase for why the SHIPPED path no longer does, and Run for what
	// the emptiness of this field now decides besides the location.
	workBase string
}

// NewRunner constructs the macOS Seatbelt runner. It fails closed: it refuses if the jail binary or the
// interpreter is absent, naming which. It never returns a runner that would fall back to running code
// un-sandboxed — absence of containment is a refusal to run, not a silent unsandboxed execution
// (docs/04 #1, #11).
//
// THE JAIL BINARY IS PINNED, NOT LOOKED UP (OPEN-FINDINGS 24SBOX-P3). This used to be
// `exec.LookPath("sandbox-exec")`, which fails closed on ABSENCE but binds the FIRST sandbox-exec on the
// ambient PATH — so a decoy earlier on an unpinned launchd PATH would be bound with err==nil and Run would
// exec the model's code through it un-contained (fail-OPEN, the substitution the LookPath never checked).
// The interpreter was already pinned to an absolute const and exec-verified; the jail binary — the more
// load-bearing artefact, since it IS the enforcement — was not. It is now, to jailBinary. os.Stat fails
// closed on absence exactly as LookPath did, so the fail-closed guarantee is unchanged; only the
// substitution hole is closed. See jailBinary for the argument.
//
// The returned runner creates each run's private work dir under the PROCESS TEMP DIR. On the appliance
// that is not where the work dir ends up: `cmd/scd` rebases it per run (WithWorkBase), for the reason
// written out there. There is deliberately no second constructor taking a base — one existed briefly in
// this session's own working tree and A03 immediately and correctly named it, because with the per-run
// rebase in place nothing in production called the zero-argument form any more. An exported constructor
// kept alive only because a frozen gate greps for its name is *a stub with better grammar*.
func NewRunner() (Runner, error) {
	if _, err := os.Stat(jailBinary); err != nil {
		return nil, fmt.Errorf("sandbox: jail binary %s not found — cannot establish OS-enforced containment, refusing to run (docs/04 #1): %w", jailBinary, err)
	}
	if _, err := os.Stat(interpreter); err != nil {
		return nil, fmt.Errorf("sandbox: interpreter %s not found — no way to run generated code, refusing (docs/04 #11): %w", interpreter, err)
	}
	// THE WATCHDOG TOOL IS PINNED, NOT LOOKED UP (OPEN-FINDINGS 24SBOX-P4). rssKB reads psBinary absolute;
	// this guard fails closed on its absence exactly as the jail-binary and interpreter guards above do, so
	// the RSS/OOM cap can never be silently unenforceable because `ps` is missing. See psBinary for why a
	// bare-name lookup here fails OPEN on a decoy. This is the P3 pin one seam over — on the watchdog's tool.
	if _, err := os.Stat(psBinary); err != nil {
		return nil, fmt.Errorf("sandbox: watchdog tool %s not found — the RSS/OOM cap cannot be enforced without the genuine process-table tool, refusing to run (docs/04 #1): %w", psBinary, err)
	}
	real, err := resolveInterpreter()
	if err != nil {
		return nil, err
	}
	return &seatbeltRunner{sandboxExec: jailBinary, interp: real}, nil
}

// WithWorkBase returns a runner identical to r except that each run's private work dir is created under
// base. It shares r's already-resolved sandbox-exec and interpreter paths, so it costs nothing — which is
// the point: it is called PER RUN, and resolveInterpreter execs the interpreter.
//
// TRACKB-SEAL Session 1, the compute member of the 24SPILL family (CENSUS-TRACKB-SEAL-S1.md §4).
//
// THE FINDING, IN ONE SENTENCE. `Run` writes the MODEL-GENERATED CODE to `<work>/job.py` — mission-derived
// by `core/opaque`'s own definition, since it is the output of a program whose input is the operator's
// question and corpus — and `work` came from `os.MkdirTemp("")`. MEASURED, not reasoned: driving the real
// runner through `gates/L1.2 TestG12d` and reading the filesystem DURING the run showed `job.py`, mode
// 0600, verbatim plaintext, on the same device as `.run` and the sealed store (`/dev/disk3s5`,
// `/System/Volumes/Data` — both, measured with `df`).
//
// WHY THE EXISTING TEARDOWN WAS NOT ENOUGH, in three parts, because any one alone would be arguable.
// (1) `defer os.RemoveAll(work)` is an UNLINK, not an overwrite — verbatim the defect `24STAGE-P2` was
// about ("performs no OVERWRITE, so the bytes of the main file outlive the unlink"), at a path no sweep had
// named. (2) A `defer` needs a normal return: a SIGKILL, a panic or a `log.Fatalf` elsewhere in the process
// leaves the generated code on disk indefinitely — the "survived every subsequent restart" condition that
// made `24STAGE-P1` a finding. (3) No zeroize half named it, so a completed, honest zeroize answered
// `{"zeroized":true}` and left these bytes byte-intact.
//
// WHAT THIS FIXES IS THE LOCATION. Placing the work dir inside the caller's per-run tree is what lets
// `cmd/scd` reach it with the three mechanisms this product already has and this package must not grow: a
// per-run directory shred, a boot sweep and a zeroize half. `services/sandbox` is the jail, not the
// shredder — a second destruction with its own idea of what "gone" means is how the two halves of a class
// drift apart, which is `ComputeHalf`'s own argument for reusing `ShredStagingDir`.
//
// AND CALLING THIS IS TAKING RESPONSIBILITY FOR DESTROYING THAT TREE. That obligation was implicit and
// unmet for as long as this function existed, and `24SPILL-P18` is what the gap cost: placing the bytes
// where the caller's destroyer can reach them accomplishes nothing while `Run`'s own teardown unlinks them
// first, which it did, on every run that SUCCEEDED. So `Run` no longer removes a work dir it created under
// a base given here — the caller's destroyer is the last writer, by construction, and it overwrites. The
// reciprocal is now load-bearing: a caller that supplies a base and does not destroy the tree leaves the
// generated code at a path, which is the one failure mode this arrangement can still have and the reason
// it is written down at both ends. `cmd/scd/compute.go` discharges it with `defer cleanup()`, on the same
// return the base was created for.
//
// IT REFUSES RATHER THAN SILENTLY NO-OPPING, and that is not defensive habit. An earlier draft returned the
// runner unchanged for a type it did not recognise, on the reasoning that the fallback base was still
// inside the swept tree. Deleting the second constructor made that sentence false — the fallback is now the
// PROCESS TEMP DIR, i.e. exactly the defect — so the same silence would put the generated code back where
// it started with nothing saying so. A justification that stops being true when the code around it moves is
// the thing this project keeps finding; the refusal cannot rot the same way.
func WithWorkBase(r Runner, base string) (Runner, error) {
	if base == "" {
		return nil, fmt.Errorf("sandbox: WithWorkBase needs a base directory — an empty base is the process " +
			"temp dir, which is where the generated code must NOT be written (CENSUS-TRACKB-SEAL-S1 §4)")
	}
	sr, ok := r.(*seatbeltRunner)
	if !ok {
		return nil, fmt.Errorf("sandbox: WithWorkBase cannot rebase a %T — it is not this package's runner, so "+
			"where it writes the generated code is unknown and cannot be brought inside the caller's "+
			"destroyable tree", r)
	}
	rebased := *sr
	rebased.workBase = base
	return &rebased, nil
}

// resolveInterpreter asks the interpreter where it actually lives, ONCE, outside the sandbox.
//
// IT EXISTS BECAUSE OF THE READ SCOPING (24SBOX-P1), and the reason is worth keeping: /usr/bin/python3 on
// macOS is not the interpreter, it is a SHIM that resolves the active developer directory at every
// invocation — it reads /var/select/developer_dir, stats Xcode's Info.plist, and tries to WRITE an xcrun
// cache into $TMPDIR. Under a scoped profile the cache write is denied and the shim fails, so a sandbox
// tight enough to contain reads cannot run the shim. Measured, both ways.
//
// Exec'ing the resolved interpreter instead is also strictly BETTER containment and not merely a workaround:
// none of the xcrun machinery — a resolver that reads configuration and writes caches — runs inside the
// sandbox at all, and the read allow-list is a fixed installation path rather than whatever the shim would
// have decided this time.
//
// IT FAILS CLOSED, on the rule this package already follows: absence of containment is a refusal to run,
// never a silent fallback (docs/04 #1, #11). If the interpreter cannot say where it is, there is no way to
// scope the profile to it, and running un-scoped is the defect this function is part of fixing.
func resolveInterpreter() (string, error) {
	out, err := exec.Command(interpreter, "-c", "import sys; print(sys.executable)").Output()
	if err != nil {
		return "", fmt.Errorf("sandbox: %s could not report its own location, so the sandbox profile cannot be "+
			"scoped to it and reads could only be contained by allowing the whole filesystem — refusing to run "+
			"(docs/04 #1, OPEN-FINDINGS 24SBOX-P1): %w", interpreter, err)
	}
	real := strings.TrimSpace(string(out))
	if real == "" || !filepath.IsAbs(real) {
		return "", fmt.Errorf("sandbox: %s reported its location as %q, which is not an absolute path — refusing "+
			"to run rather than guess (docs/04 #11)", interpreter, real)
	}
	if _, err := os.Stat(real); err != nil {
		return "", fmt.Errorf("sandbox: %s reported its location as %q and nothing is there — refusing to run "+
			"(docs/04 #11): %w", interpreter, real, err)
	}
	return real, nil
}

// Run executes code under the Seatbelt profile. It returns an error only for a refusal or an
// infrastructure failure (bad Limits, cannot write the profile, cannot start); a run that the code or
// the sandbox ends is reported honestly through Result.Outcome, not through the error.
func (r *seatbeltRunner) Run(ctx context.Context, code, corpusDir, scratchDir string, lim Limits) (Result, error) {
	if lim.Wall <= 0 || lim.MaxRSSKB <= 0 || lim.MaxOutput <= 0 {
		return Result{}, fmt.Errorf("sandbox: Limits has a zero/negative field (%+v) — an unbounded sandbox is not a sandbox, refusing", lim)
	}

	// r.workBase, not "" — see WithWorkBase. The run dir holds job.py, which IS the generated code, so where
	// this lands is where the appliance's compute plaintext lives.
	work, err := os.MkdirTemp(r.workBase, "l12run-")
	if err != nil {
		return Result{}, fmt.Errorf("sandbox: cannot create work dir: %w", err)
	}
	// THE TEARDOWN IS THE CALLER'S WHEN THE CALLER OWNS THE TREE (OPEN-FINDINGS 24SPILL-P18).
	//
	// This used to be an unconditional `defer os.RemoveAll(work)`, justified in the comment that stood here
	// and is struck rather than deleted, on the grounds that "the guarantee is cmd/scd's per-run shred of the
	// enclosing root, its boot sweep and its zeroize half, all of which name r.workBase's tree". Every clause
	// of that was true and the composition was false: this defer fires when Run RETURNS, the caller's shred runs
	// when the caller's HANDLER returns, so all three named mechanisms walked a tree job.py had already left.
	// MEASURED: `l12run-*` dirs present when cmd/scd's cleanup() was about to run: 0. The generated code was
	// overwritten only on the runs that DIED — never on the runs that finished, i.e. never on the normal path.
	//
	// So the unlink was not a tidy-up, it was a DISARMING action: it took the bytes out of reach of the
	// destroyer before the destroyer arrived, and left them recoverable behind a name that no longer existed
	// — invisible to every sweep in the product, because a filepath.Walk cannot observe an inode with no name.
	//
	// THE RULE, AND WHY IT IS NOT AN INFERENCE. A non-empty workBase can only have come from WithWorkBase,
	// whose entire purpose — stated there — is to bring the generated code INSIDE THE CALLER'S DESTROYABLE
	// TREE. Supplying a base IS the act of taking responsibility for destroying the region, so "the caller
	// owns this tree" and "r.workBase != ''" are the same sentence, not a guess about the caller's habits.
	// Leaving job.py at a path for that destroyer is what makes it reachable: overwritten by the per-run
	// shred, and by the boot sweep and the zeroize half if the process dies before the per-run shred runs.
	// Today it is reachable by none of them.
	//
	// AND THE JAIL STILL DOES NOT GROW A SHREDDER. Overwriting here would put a SECOND destroyer with its own
	// idea of "gone" on the same bytes — one that would not carry shredFile's pinned-descriptor, O_NOFOLLOW
	// and re-proved-identity discipline (24STAGE-P3/-P7/-P8/-P9), i.e. a weaker destruction wearing the same
	// word, invisibly. services/sandbox is the jail, not the shredder; this change hands the bytes TO the
	// shredder rather than competing with it.
	//
	// THE UNREBASED PATH KEEPS THE REMOVAL, and that is the whole of the condition below. With no base the
	// work dir is in the PROCESS TEMP DIR, where no other component has taken responsibility for anything —
	// removing nothing would leave generated code there indefinitely, which is CENSUS-TRACKB-SEAL-S1 §4's
	// defect restored. It remains an unlink and not a destruction, which is honest about what it is: the
	// shipped appliance never takes this path (cmd/scd refuses to run rather than fall back to it — see
	// compute.go's WithWorkBase call), and the one caller that does is the L1.2 livegate.
	if r.workBase == "" {
		defer os.RemoveAll(work)
	}

	profilePath := filepath.Join(work, "profile.sb")
	// `work` is READ-allowed because the generated script lives in it (below) and a job must be readable to
	// be run; it is deliberately NOT writable, so the job cannot alter the script it is running or the
	// profile that contains it.
	profile := buildProfile(corpusDir, scratchDir, work, r.interp)
	if err := os.WriteFile(profilePath, []byte(profile), 0o600); err != nil {
		return Result{}, fmt.Errorf("sandbox: cannot write profile: %w", err)
	}
	scriptPath := filepath.Join(work, "job.py")
	if err := os.WriteFile(scriptPath, []byte(code), 0o600); err != nil {
		return Result{}, fmt.Errorf("sandbox: cannot write script: %w", err)
	}

	cmd := exec.Command(r.sandboxExec, "-f", profilePath, r.interp, scriptPath)
	cmd.Dir = corpusDir // start in the read-only corpus; scratch is addressed absolutely by the job
	stdout := &cappedWriter{max: lim.MaxOutput}
	stderr := &cappedWriter{max: 8 * 1024} // captured for outcome classification; NEVER surfaced
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	// Its own process group, so the watchdog's kill names the run and nothing else. It was put here so a
	// shelled-out child would be killed with the parent; the profile no longer permits one to exist
	// (buildProfile, 24SPILL-P20), so this is now a bound on WHAT THE KILL REACHES rather than on how many
	// processes it reaches. It stays: a signal sent to a group is what makes killGroup's -pid legal, and a
	// containment that rests on ONE mechanism is the shape this finding was made of.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("sandbox: cannot start sandbox-exec: %w", err)
	}
	pid := cmd.Process.Pid

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	// One watchdog: wall-clock deadline + RSS polling. First breach SIGKILLs the whole group.
	wall := time.NewTimer(lim.Wall)
	defer wall.Stop()
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()

	var killed Outcome // "" until the watchdog kills; set = why
	var waitErr error  // process exit error, once reaped
	var ctxErr error   // set if the caller's ctx ended the run

loop:
	for {
		select {
		case <-ctx.Done():
			killGroup(pid)
			ctxErr = ctx.Err()
			<-done
			break loop
		case <-wall.C:
			killed = Timeout
			killGroup(pid)
			<-done
			break loop
		case <-poll.C:
			if rssKB(pid) > lim.MaxRSSKB {
				killed = OOM
				killGroup(pid)
				<-done
				break loop
			}
		case waitErr = <-done:
			break loop
		}
	}

	if ctxErr != nil {
		return Result{}, fmt.Errorf("sandbox: run cancelled: %w", ctxErr)
	}

	res := Result{Stdout: stdout.String(), Code: code}
	switch {
	case killed == Timeout:
		res.Outcome = Timeout
		res.Notice = "the code exceeded its time limit and was stopped"
	case killed == OOM:
		res.Outcome = OOM
		res.Notice = "the code exceeded its memory limit and was stopped"
	case waitErr == nil:
		res.Outcome = OK
	default:
		// Non-zero exit. A denied operation surfaces as an EPERM in the (swallowed) stderr; anything
		// else is an ordinary raise. Either way the raw traceback never reaches Notice — a stack
		// trace is a terminal leaking through "no terminal, ever" (docs/01 §8).
		if deniedSignature(stderr.String()) {
			res.Outcome = Denied
			res.Notice = "the code attempted an operation the sandbox forbids (network or a write outside its scratch space) and was stopped"
		} else {
			res.Outcome = Errored
			res.Notice = "the generated code raised an error and produced no result"
		}
	}
	return res, nil
}

// interpreterSystemRoots are the ONLY paths outside the job's own directories that the sandboxed
// interpreter may read. It is the fix for OPEN-FINDINGS 24SBOX-P1 (HIGH, prover pass 35), and every entry
// is here because the interpreter DEMONSTRABLY does not start without it — established by running the real
// /usr/bin/python3 under the real sandbox-exec on this box and removing roots one at a time, never by
// reasoning about what an interpreter "probably" needs.
//
// WHAT IS DELIBERATELY ABSENT IS THE POINT, and it is the finding: `/Users`, `/Volumes`, and
// `/private/var/folders` — the operator's home (the `-mission-key-file` material and the scd API token),
// the mounted mission scratch carrying the DECRYPTED store, and the per-user temp tree. MEASURED: the
// interpreter starts and runs with all three denied.
//
// BOTH SPELLINGS OF THE /private PAIR ARE NAMED, and that is not belt-and-braces. Seatbelt matches the path
// the process presents, so `/etc/x` and `/private/etc/x` are two different strings for one file and allowing
// only the canonical one denies the other — measured: the interpreter shim failed on `/var/select/...` with
// `/private` allowed and `/var` not.
//
// THE HONEST RESIDUAL, stated here rather than discovered later: these roots are system trees, and an
// operator who puts mission-key material under `/Library` or `/opt` would have it readable by a compute job.
// `gates/L1.2`'s G1.2j deliberately does not gate system paths, for the reason it records — the boundary
// between "interpreter system path" and "the operator's box" is not one a gate can draw honestly. This list
// is where the product draws it, so that it is contestable.
var interpreterSystemRoots = []string{
	"/usr", "/bin", "/sbin", "/opt",
	"/System", "/Applications", "/Library",
	"/dev",
	"/private/etc", "/etc",
	"/private/var/db", "/var/db",
}

// sbAncestorsOf lists a path's ancestor directories, nearest first. Resolving `/a/b/c` makes the kernel
// look at `/a` and `/a/b`, and under (deny default) a subpath allowance on `/a/b/c` does NOT cover them —
// measured: `realpath` on the interpreter's own directory failed EPERM with that directory allowed and its
// ancestors not. So every allowed subpath contributes metadata allowances for the chain above it.
//
// It stops before "/" because the root is granted once, explicitly, in buildProfile.
func sbAncestorsOf(p string) []string {
	var out []string
	for dir := filepath.Dir(p); dir != "/" && dir != "." && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
		out = append(out, dir)
	}
	return out
}

// buildProfile emits the Seatbelt profile: deny-default, then the minimum the job needs, with reads scoped
// to the interpreter's system paths plus the job's own directories, writes confined to scratchDir, and
// network denied by enforcement (spike policy.sb). macOS resolves /tmp and /var through /private symlinks,
// so every job path is named both as given and as canonicalized.
//
// READ IS NOW SCOPED, AND IT IS THE FIX FOR 24SBOX-P1 (HIGH, prover pass 35, gated by G1.2j). This function
// used to emit a bare `(allow file-read*)` under the comment "Read is not the threat model; WRITE and
// NETWORK are." That sentence was false about the product it ships in, and the measurement is not subtle:
// with a real mission open, model-written code — steered by an ingested document, which the 24INJ saga
// established is reachable — globbed /Volumes/sc-*/work.db* and read work.db-wal, 103032 bytes, canary
// present. The DECRYPTED live mission store, returned through Result.Stdout as the operator-facing
// `computed` answer, bypassing retrieval, screening, output redaction, grounding and citation entirely; and
// in the same runs the operator's ssh private keys, login keychain and the scd API token.
//
// THE ALLOWANCE WAS ALSO NOT PAYING FOR WHAT IT CLAIMED. It justified itself as "corpus/store read", and
// cmd/scd/compute.go:222-233 hands the runner an os.MkdirTemp corpusDir that is EMPTY — so the blanket read
// bought nothing the job needed and cost everything the appliance holds.
//
// WHY THE OPERATIONS ARE SPELT OUT (file-read* / file-map-executable / file-test-existence) rather than left
// at file-read*: a dylib is loaded by MAPPING it, not by reading it, and dyld aborts the process before
// stderr exists if the map is denied — measured as a silent SIGABRT with an empty stderr, which is what made
// this fiddly to establish and is why it is written down.
func buildProfile(corpusDir, scratchDir, workDir, interpreterPath string) string {
	// The job's own directories: readable, and named in both spellings.
	reads := []string{}
	writes := []string{}
	addTo := func(dst *[]string, p string) {
		if p = strings.TrimSpace(p); p == "" {
			return
		}
		for _, seen := range *dst {
			if seen == p {
				return
			}
		}
		*dst = append(*dst, p)
	}
	addBothSpellings := func(dst *[]string, p string) {
		addTo(dst, p)
		if real, err := filepath.EvalSymlinks(p); err == nil {
			addTo(dst, real)
		}
	}

	// corpusDir is where the job STARTS (cmd.Dir) and scratchDir is its only writable space; both must be
	// readable or the job cannot read back what it wrote and G1.2j's both-half arms fail — deliberately, so
	// that a runner contained by being useless cannot pass.
	addBothSpellings(&reads, corpusDir)
	addBothSpellings(&reads, scratchDir)
	// The private dir holding the generated script. The script does NOT live under scratchDir (Run writes it
	// to its own work dir), so this allowance is not optional — without it the job cannot be read in order to
	// be run, and the failure is a silent SIGABRT rather than anything legible.
	addBothSpellings(&reads, workDir)
	// The interpreter's own installation tree — its directory and the level above it, because a Python
	// executable loads its runtime through `@executable_path/../<framework>` (measured on this box). An
	// interpreter installed inside interpreterSystemRoots is already covered; naming it explicitly is what
	// keeps the scoping correct for one that is not.
	if interpreterPath != "" {
		addTo(&reads, filepath.Dir(interpreterPath))
		addTo(&reads, filepath.Dir(filepath.Dir(interpreterPath)))
	}
	addBothSpellings(&writes, scratchDir)

	var b strings.Builder
	b.WriteString("(version 1)\n")
	b.WriteString("(deny default)\n")
	// The job must run: exec the interpreter, look up services, read sysctl, self-signal.
	//
	// THERE IS NO (allow process-fork), AND ITS ABSENCE IS THE FIX FOR OPEN-FINDINGS 24SPILL-P20 (HIGH,
	// prover pass 93; gates/hostile-job/CONTRACT.md §4). The clause used to be here, under a comment that
	// said the job must "fork threads" — which is not what process-fork governs, and nothing had asked
	// whether the interpreter needs it. MEASURED both ways on this box, with the real sandbox-exec and the
	// real resolved interpreter: without the clause the interpreter STARTS AND RUNS, and os.fork() returns
	// PermissionError(1, 'Operation not permitted').
	//
	// WHAT THE CLAUSE COST. A job that forks, setsid()s out of the process group killGroup kills, and closes
	// the stdio cmd.Wait is draining: Run returns outcome=ok inside its wall, the caller's destruction walks
	// a CLEAN tree and returns <nil>, Gone() is truthfully true — and then the detached process writes
	// mission-derived plaintext back at a name with no destroyer left scheduled. compute.go's honest
	// "plaintext SURVIVED its destruction" log never fires, because nothing survived the destruction: the
	// write happened after it. It also falsified WithWorkBase's "the caller's destroyer is the last writer,
	// by construction" BY EXECUTION, and it took the resource caps with it (200 MB burned 20 s after Run
	// returned, against a 64 MiB MaxRSSKB, one such child per request).
	//
	//	⭐ A DESTRUCTION THAT REPORTS SUCCESS OVER AN EMPTY TREE HAS ANSWERED A QUESTION ABOUT ONE INSTANT.
	//
	// WHY IT IS DENIED RATHER THAN REAPED, and the alternative was tried on paper first. Once the child has
	// setsid'd, its pgid is its own, so killGroup cannot name it; the parent then exits and the child is
	// reparented to launchd, so no ancestry links it to the run either. There is no unprivileged, race-free
	// way to enumerate "the processes this run started" after the fact — a ps sweep would be a guess wearing
	// a measurement's clothes, and the one thing worse than this finding is a reap that reports success.
	// Denying the fork is the KERNEL enforcing it, which is this package's own doctrine (see the package
	// comment: containment is by ENFORCEMENT, not by absence) and the property stated exactly: a run is over
	// when nothing it started can still write, because nothing could be started.
	//
	// WHAT IT COSTS, said out loud rather than discovered. A job can no longer shell out at all — no
	// subprocess, no os.system, no multiprocessing. Two things that were TRUE become UNREACHABLE rather than
	// false: docs/01 §8's "the denial is inherited by child processes" (measured in the 2026-07-23 spike, and
	// still true of any child that could exist), and rssKB's summing across the process group. Both are
	// strictly weaker claims than "there is no child", and both are now observed by nothing — which is the
	// honest cost and is written down at the seam rather than left in a report.
	b.WriteString("(allow process-exec*)\n")
	b.WriteString("(allow mach-lookup)\n")
	b.WriteString("(allow sysctl-read)\n")
	b.WriteString("(allow signal (target self))\n")
	// Path resolution needs to see that directories EXIST, everywhere, or nothing below resolves. This
	// grants existence and metadata only — never file contents — so it is not a read of the operator's data:
	// a job can learn that /Volumes/sc-abc123 is there and cannot open one byte inside it.
	b.WriteString("(allow file-read-metadata file-test-existence (subpath \"/\"))\n")
	// ...and the root directory's own listing, which the interpreter's startup genuinely reads (measured: a
	// silent SIGABRT without it, and it is the one allowance that took bisecting the filesystem to find).
	b.WriteString("(allow file-read-data (literal \"/\"))\n")
	for _, p := range interpreterSystemRoots {
		b.WriteString("(allow file-read* file-map-executable file-test-existence (subpath ")
		b.WriteString(sbQuote(p))
		b.WriteString("))\n")
	}
	for _, p := range reads {
		b.WriteString("(allow file-read* file-map-executable file-test-existence (subpath ")
		b.WriteString(sbQuote(p))
		b.WriteString("))\n")
		for _, a := range sbAncestorsOf(p) {
			b.WriteString("(allow file-read-metadata file-test-existence (literal ")
			b.WriteString(sbQuote(a))
			b.WriteString("))\n")
		}
	}
	// WRITE contained to scratch ONLY; everything else stays denied by (deny default).
	for _, p := range writes {
		b.WriteString("(allow file-write* (subpath ")
		b.WriteString(sbQuote(p))
		b.WriteString("))\n")
	}
	// The load-bearing clause (redundant under deny-default, stated explicitly).
	b.WriteString("(deny network*)\n")
	return b.String()
}

// sbQuote renders a path as a Seatbelt string literal, escaping backslashes and quotes.
func sbQuote(p string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(p) + `"`
}

// killGroup SIGKILLs the child's whole process group, so a shelled-out child dies with the parent.
func killGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

// rssKB returns the resident-set size in KB of the child's process group, summed across every process in it.
// 0 if nothing is measurable — the process has already gone.
//
// THE SUM USED TO BE THE POINT ("a memory bomb in a shelled-out child is caught too") AND IT IS NOW A SUM
// OVER ONE. The profile denies process-fork (buildProfile, 24SPILL-P20), so the group has exactly one member
// and there is no descendant to catch. 24SPILL-P20 measured what the sum was worth while there was: 200 MB
// resident 20 s AFTER Run returned, unwatched, because the escaped child had left the group being polled.
// The sum is kept rather than replaced by a single-pid read — it is correct either way, and it is what stops
// this from being the only place that has to change if the profile ever grants the fork again.
func rssKB(pgid int) int64 {
	out, err := exec.Command(psBinary, "-axo", "pgid=,rss=").Output()
	if err != nil {
		return 0
	}
	var total int64
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		g, err1 := strconv.Atoi(f[0])
		rss, err2 := strconv.ParseInt(f[1], 10, 64)
		if err1 != nil || err2 != nil || g != pgid {
			continue
		}
		total += rss // macOS ps reports rss in KB
	}
	return total
}

// deniedSignature reports whether the (swallowed) stderr shows a Seatbelt denial rather than an
// ordinary raise. EPERM/"Operation not permitted" is the enforcement signature; a plain ValueError or
// the like is not. Best-effort: the load-bearing containment is proven by effect (G1.2a/b), not by
// this label.
func deniedSignature(stderr string) bool {
	return strings.Contains(stderr, "Operation not permitted") ||
		strings.Contains(stderr, "PermissionError")
}

// cappedWriter stores at most max bytes and silently discards the rest, always reporting a full
// consume so the child never blocks on a full pipe. Truncation happens here, at the wrapper — output
// is never unbounded.
type cappedWriter struct {
	max int
	buf []byte
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	if room := w.max - len(w.buf); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		w.buf = append(w.buf, p[:room]...)
	}
	return len(p), nil
}

func (w *cappedWriter) String() string { return string(w.buf) }
