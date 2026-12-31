package compatibility

import "testing"

func TestReadinessStatusEnum(t *testing.T) {
	for _, s := range []ReadinessStatus{ReadinessComplete, ReadinessIncomplete, ReadinessUnknown} {
		if !s.IsValid() || s.IsZero() || s.String() == "" {
			t.Fatalf("expected valid readiness status, got %q", s)
		}
		parsed, err := ReadinessStatusFromString(s.String())
		if err != nil || parsed != s {
			t.Fatalf("ReadinessStatusFromString(%q) = (%v, %v), want (%v, nil)", s.String(), parsed, err, s)
		}
	}
	if !ReadinessStatusUnknown.IsZero() || ReadinessStatusUnknown.IsValid() {
		t.Fatalf("expected ReadinessStatusUnknown to be zero and invalid")
	}
	for _, raw := range []string{"", "ready"} {
		if got, err := ReadinessStatusFromString(raw); err == nil || !got.IsZero() {
			t.Fatalf("ReadinessStatusFromString(%q) = (%v, %v), want zero and error", raw, got, err)
		}
	}
}
