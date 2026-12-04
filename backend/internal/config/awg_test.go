package config

import "testing"

func TestAWGValidateDisabled(t *testing.T) {
	if err := (&StealthAWGConfig{}).Validate(); err != nil {
		t.Fatalf("disabled awg must be valid: %v", err)
	}
	if err := (*StealthAWGConfig)(nil).Validate(); err != nil {
		t.Fatalf("nil awg must be valid: %v", err)
	}
}

func TestAWGValidateJc(t *testing.T) {
	base := func() StealthAWGConfig {
		return StealthAWGConfig{Enabled: true, Jc: 4, Jmin: 40, Jmax: 70, S1: 84, S2: 0}
	}
	a0 := base()
	if err := a0.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	a := base()
	a.Jc = 0
	if err := a.Validate(); err != nil {
		t.Fatalf("jc=0 must be valid: %v", err)
	}
	for _, jc := range []int{-1, 129} {
		a := base()
		a.Jc = jc
		if err := a.Validate(); err == nil {
			t.Fatalf("jc=%d must be rejected", jc)
		}
	}
}

func TestAWGValidateJminJmax(t *testing.T) {
	a := StealthAWGConfig{Enabled: true, Jc: 4, Jmin: 70, Jmax: 40, S1: 84}
	if err := a.Validate(); err == nil {
		t.Fatal("jmin > jmax must be rejected")
	}
}

func TestAWGValidateS1S2(t *testing.T) {
	base := func() StealthAWGConfig {
		return StealthAWGConfig{Enabled: true, Jc: 4, Jmin: 40, Jmax: 70, S1: 84}
	}
	// S2 == 0 is allowed (no response padding).
	a := base()
	a.S2 = 0
	if err := a.Validate(); err != nil {
		t.Fatalf("s2=0 must be valid: %v", err)
	}
	// S1+56 == S2 must be rejected (same padded size on init/response).
	a.S2 = a.S1 + 56
	if err := a.Validate(); err == nil {
		t.Fatalf("s2 == s1+56 must be rejected")
	}
	// Any other S2 is fine.
	a.S2 = a.S1 + 55
	if err := a.Validate(); err != nil {
		t.Fatalf("distinct s2 must be valid: %v", err)
	}
}
