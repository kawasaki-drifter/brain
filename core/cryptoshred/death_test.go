package cryptoshred

// BUILDER TEST for 24STAGE-P5, defect class 11. NOT A GATE (PROMPT-BUILD §3).
//
// G-SHRED-i cannot see this one and it is honest about why: Shred's switch tests `gerr != nil` BEFORE it
// looks at `gone`, so an observe() that answered (true, err) after a death would produce a byte-identical
// report today. The property — "I could not tell" is never "it is gone" — would then be true by STATEMENT
// ORDER rather than by design, and one reordering away from false on the one irreversible path in the
// product. So it is pinned at the source instead: the value observe() returns, not what Shred does with it.

import (
	"errors"
	"testing"
)

func TestObserveThatDiedIsNeverAnAbsence(t *testing.T) {
	gone, err := observe("provisioned staging corpus", func() (bool, error) {
		panic("the observation stopped mid-walk")
	})
	if gone {
		t.Errorf("an observation that DIED reported the thing GONE (err=%v). That is the direction in which "+
			"being wrong is unrecoverable: the confirm boundary answers {\"zeroized\":true} because nobody "+
			"could look.", err)
	}
	if err == nil {
		t.Errorf("an observation that DIED reported no error at all")
	}
}

func TestADeathUnwrapsToItsCauseWhenItThrewOne(t *testing.T) {
	// A thrown error must stay reachable through errors.Is, because that is the chain gates/operator's
	// G-OP-e depends on and a death is not a reason to replace an operator's cause with a generic one.
	boom := errors.New("BUILDER-P5-thrown-error")
	err := attempt("the mission's working plaintext", "destruction", func() error { panic(boom) })
	if err == nil {
		t.Fatal("a destruction that DIED returned nil")
	}
	if !errors.Is(err, boom) {
		t.Errorf("the thrown cause is not reachable through errors.Is: %v", err)
	}
	// ...and a thrown value that is NOT an error has nothing to unwrap to, which must not be a nil-pointer
	// dereference at the confirm boundary.
	if u := errors.Unwrap(attempt("x", "destruction", func() error { panic(42) })); u != nil {
		t.Errorf("a non-error panic value unwrapped to %v; it has no cause to reach", u)
	}
}
