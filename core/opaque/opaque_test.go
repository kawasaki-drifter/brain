package opaque

import (
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// secret is the shape the finding is about: a document IDENTITY, not its contents.
const secret = "/corpus/OPORD-BRAVO-KANDAHAR-TS-SCI-20260801.pdf"

// TestEveryVerbIsOpaque is the whole claim of this package, and it is asserted by EXECUTION rather than by
// reading fmt's documentation: fmt consults Formatter before Stringer and before reflection, so %#v — the
// one that prints struct fields, and the one a Stringer would NOT have covered — must be opaque too.
func TestEveryVerbIsOpaque(t *testing.T) {
	r := Wrap(secret)
	for _, format := range []string{"%v", "%s", "%q", "%d", "%x", "%#v", "%+v", "%8v", "%-40s"} {
		got := fmt.Sprintf(format, r)
		if strings.Contains(got, secret) {
			t.Errorf("%s LEAKED the mission-derived value: %s", format, got)
		}
		if !strings.Contains(got, "24SPILL-P1") {
			t.Errorf("%s did not render the withheld form: %s", format, got)
		}
	}
	// %T is the one verb fmt answers WITHOUT consulting Formatter — it prints the type name and never the
	// value. Asserted separately rather than excluded silently, so the exception is on the record.
	if got := fmt.Sprintf("%T", r); got != "opaque.Ref" {
		t.Errorf("%%T = %q, want opaque.Ref", got)
	}
	// Through a slice, a map and a struct field — the shapes a caller reaches for without thinking.
	for _, got := range []string{
		fmt.Sprintf("%v", []Ref{r}),
		fmt.Sprintf("%v", map[string]Ref{"k": r}),
		fmt.Sprintf("%+v", struct{ R Ref }{r}),
		fmt.Sprintf("%#v", struct{ R Ref }{r}),
		r.String(),
		fmt.Sprint(r),
		fmt.Sprintln(r),
	} {
		if strings.Contains(got, secret) {
			t.Errorf("LEAKED through a container/Sprint route: %s", got)
		}
	}
}

// hiddenRef reaches its Ref through an UNEXPORTED name. This is the axis prover pass 81 walked through, and
// it is here because leaving this file as it was would leave the package's own test AGREEING with the defect
// it shipped.
type hiddenRef struct{ r Ref }

type nestedHiddenRef struct{ Inner hiddenRef }

// TestUnexportedContainersDoNotDiscloseEither is 24SPILL-P5, asserted where it was missed.
//
// WHY THE ORIGINAL CONTROL ABOVE MISSED IT, AND IT WAS A GOOD CONTROL. It varies nine VERBS and four
// CONTAINERS — and every one of its container cases holds field visibility fixed at EXPORTED, because
// `struct{ R Ref }` is what real code looks like and lower-casing the field reads as a pointless variation
// until you know it is the whole defect. fmt consults Formatter only when `value.CanInterface()`, which is
// false for a field reached through an unexported name; it then falls to reflection, and reflection read the
// value straight out of the struct. The lesson is not "add this case" — it is that a method cannot be a wall,
// so the value is no longer in a field at all.
//
// gates/opaque G-OPQ-a is the authority here and crosses three axes over ~250 cells. This is the package's
// own copy of the same question, kept small and kept honest by the control below.
func TestUnexportedContainersDoNotDiscloseEither(t *testing.T) {
	r := Wrap(secret)
	h := hiddenRef{r: r}
	for _, c := range []struct {
		name string
		v    any
	}{
		{"struct, UNEXPORTED field", h},
		{"pointer to struct, UNEXPORTED field", &h},
		{"slice of struct, UNEXPORTED field", []hiddenRef{h}},
		{"map of struct, UNEXPORTED field", map[string]hiddenRef{"k": h}},
		{"nested: exported outer, UNEXPORTED inner", nestedHiddenRef{Inner: h}},
		{"interface holding a struct with an UNEXPORTED field", any(h)},
		{"error wrapping a struct with an UNEXPORTED field", fmt.Errorf("op failed: %v", h)},
	} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
			got := fmt.Sprintf(format, c.v)
			if strings.Contains(got, secret) {
				t.Errorf("%s of %s LEAKED the mission-derived value: %s", format, c.name, got)
			}
			// Hex is disclosure too — reversible by anyone, including whoever captured the box.
			if strings.Contains(strings.ToLower(got), hex.EncodeToString([]byte(secret))) {
				t.Errorf("%s of %s LEAKED the value HEX-ENCODED: %s", format, c.name, got)
			}
		}
	}
}

// TestTheUnexportedCheckBites is the per-shape control, and it is the clause that stops the test above being
// satisfied for free: a plain carrier of the same shape must disclose in every one of those cells. Without
// it, "no leaks" would also be the answer if reflection could not reach an unexported field at all — which
// is precisely what the original test assumed and precisely what is false.
func TestTheUnexportedCheckBites(t *testing.T) {
	type hiddenString struct{ s string }
	h := hiddenString{s: secret}
	bit := 0
	for _, v := range []any{h, &h, []hiddenString{h}, map[string]hiddenString{"k": h},
		struct{ Inner hiddenString }{h}, any(h), fmt.Errorf("op failed: %v", h)} {
		if strings.Contains(fmt.Sprintf("%+v", v), secret) {
			bit++
		}
	}
	if bit != 7 {
		t.Fatalf("the unexported-field detector does not bite: only %d/7 raw-carrier shapes disclosed, so\n"+
			"TestUnexportedContainersDoNotDiscloseEither proves nothing about unexported containers", bit)
	}
}

// TestTheValueIsNotInAReflectableField asserts the MECHANISM the fix rests on, separately from its effect,
// because the effect above is a sample of routes and this is the reason the unsampled ones are safe too:
// reflection over a Ref can reach a code pointer and the handle, and there is no string in there to find.
func TestTheValueIsNotInAReflectableField(t *testing.T) {
	v := reflect.ValueOf(Wrap(secret))
	for i := 0; i < v.NumField(); i++ {
		f := v.Type().Field(i)
		if f.Type.Kind() == reflect.String {
			// The handle is a string and is meant to be — it is the one thing safe to publish. Anything
			// ELSE of string kind is a place the value could come to rest.
			if f.Name != "handle" {
				t.Errorf("Ref carries a reflectable string field %q: reflection reads unexported strings "+
					"perfectly well, which is 24SPILL-P5", f.Name)
			}
		}
	}
	if got := v.FieldByName("handle").String(); strings.Contains(got, secret) {
		t.Errorf("the handle field itself carries the value: %q", got)
	}
}

// TestTheCheckBites is the control: the same assertions over the RAW string must fail every one of them.
// Without it, "no verb leaked" is satisfiable by a test that is not looking at anything (docs/04 #3).
func TestTheCheckBites(t *testing.T) {
	leaked := 0
	for _, format := range []string{"%v", "%s", "%q", "%#v", "%+v"} {
		if strings.Contains(fmt.Sprintf(format, secret), secret) {
			leaked++
		}
	}
	if leaked != 5 {
		t.Fatalf("the leak detector does not bite: only %d/5 raw-string renderings contained the secret, so "+
			"TestEveryVerbIsOpaque proves nothing", leaked)
	}
}

// TestHandleIsStableWithinAProcessAndUnguessableWithoutTheKey.
func TestHandleIsStableAndKeyed(t *testing.T) {
	if Wrap(secret).Handle() != Wrap(secret).Handle() {
		t.Error("two Refs over the same value carry different handles — correlation between the operator's " +
			"channel and the diagnostic channel is then impossible, which is what the handle is for")
	}
	if Wrap(secret).Handle() == Wrap(secret+"x").Handle() {
		t.Error("distinct values collide in one boot")
	}
	// KEYED, not a bare digest: a second key must move the handle. This is the property that stops a
	// filename being confirmed by guessing.
	saved := handleKey
	defer func() { handleKey = saved }()
	before := Wrap(secret).Handle()
	handleKey = mintHandleKey()
	if Wrap(secret).Handle() == before {
		t.Error("the handle does not depend on the key, so it is a bare digest and a low-entropy " +
			"mission-derived value can be confirmed by guessing")
	}
}

func TestRevealIsTheOnlyWayOut(t *testing.T) {
	if got := Wrap(secret).Reveal(); got != secret {
		t.Errorf("Reveal did not return the value: %q", got)
	}
	// And the rendering carries the count 24SPILL-P1's resolution asks for, without an exported accessor.
	if want := fmt.Sprintf("%d bytes", len(secret)); !strings.Contains(fmt.Sprintf("%v", Wrap(secret)), want) {
		t.Errorf("the rendering does not carry %q", want)
	}
}

func TestZeroRefIsEmptyNotBroken(t *testing.T) {
	var r Ref
	got := fmt.Sprintf("%v", r)
	if !strings.Contains(got, "0 bytes") || !strings.Contains(got, "0 line(s)") {
		t.Errorf("the zero Ref renders as %q; it must read as obviously empty rather than as a value", got)
	}
}

func TestLineCount(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{{"", 0}, {"a", 1}, {"a\n", 1}, {"a\nb", 2}, {"a\nb\n", 2}} {
		if got := lines(Wrap(c.in).plain()); got != c.want {
			t.Errorf("lines(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
