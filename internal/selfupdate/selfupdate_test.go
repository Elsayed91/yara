package selfupdate

import "testing"

func TestIsNewer(t *testing.T) {
	tests := []struct {
		name      string
		current   string
		candidate string
		want      bool
	}{
		{"patch bump", "0.1.0", "0.1.1", true},
		{"minor bump", "0.1.0", "0.2.0", true},
		{"major bump", "0.9.9", "1.0.0", true},
		{"equal", "1.2.3", "1.2.3", false},
		{"older candidate", "1.2.3", "1.2.2", false},
		{"v prefix on candidate", "0.1.0", "v0.2.0", true},
		{"v prefix on both", "v1.0.0", "v1.0.0", false},
		{"dev superseded by release", "0.1.0-dev", "0.1.0", true},
		{"release not superseded by dev", "0.1.0", "0.1.0-dev", false},
		{"prerelease ordering", "1.0.0-alpha.1", "1.0.0-alpha.2", true},
		{"newer core beats prerelease state", "1.0.0", "1.0.1-rc.1", true},
		{"double-digit segments", "0.9.0", "0.10.0", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNewer(tt.current, tt.candidate); got != tt.want {
				t.Errorf("IsNewer(%q, %q) = %v, want %v", tt.current, tt.candidate, got, tt.want)
			}
		})
	}
}
