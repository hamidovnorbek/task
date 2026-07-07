package models

import "testing"

func TestStatusIsValid(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   bool
	}{
		{"active", StatusActive, true},
		{"inactive", StatusInactive, true},
		{"blocked", StatusBlocked, true},
		{"empty", Status(""), false},
		{"unknown", Status("deleted"), false},
		{"wrong case", Status("Active"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.status.IsValid(); got != tt.want {
				t.Errorf("Status(%q).IsValid() = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}
