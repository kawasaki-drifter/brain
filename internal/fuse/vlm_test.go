package fuse

import "testing"

// TestNewVLMClient_RefusesNonLoopback is G-NET-1's code-side assertion (phase-5 brief Part B item
// 6: "the destination fixed to 127.0.0.1 from config, enforced in code and asserted by a test").
func TestNewVLMClient_RefusesNonLoopback(t *testing.T) {
	cases := []string{
		"http://10.0.0.5:11435",
		"http://example.invalid:11435",
		"http://0.0.0.0:11435",
	}
	for _, ep := range cases {
		if _, err := NewVLMClient(ep, "qwen2.5vl:7b", ""); err == nil {
			t.Errorf("NewVLMClient(%q) succeeded, want refusal (non-loopback)", ep)
		}
	}
}

func TestNewVLMClient_AcceptsLoopback(t *testing.T) {
	for _, ep := range []string{"http://127.0.0.1:11435", "http://localhost:11435", "http://[::1]:11435"} {
		if _, err := NewVLMClient(ep, "qwen2.5vl:7b", "deadbeef"); err != nil {
			t.Errorf("NewVLMClient(%q) = %v, want nil (loopback)", ep, err)
		}
	}
}

func TestNewVLMClient_RefusesEmptyModel(t *testing.T) {
	if _, err := NewVLMClient("http://127.0.0.1:11435", "", ""); err == nil {
		t.Error("NewVLMClient with no model succeeded, want refusal")
	}
}
