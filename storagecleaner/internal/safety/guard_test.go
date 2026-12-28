package safety

import (
	"testing"
)

func TestGuardNormalizePath(t *testing.T) {
	g := NewGuard()

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"valid path", "C:\\Users\\test\\file.txt", false},
		{"empty path", "", true},
		{"relative path", "Users\\test", true},
		{"no drive", "\\test\\file", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := g.normalizePath(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestGuardProtectedPaths(t *testing.T) {
	g := NewGuard()

	tests := []struct {
		name       string
		path       string
		wantStatus string
		wantErr    bool
	}{
		{"windows system", "C:\\Windows\\System32", "protected", false},
		{"program files", "C:\\Program Files\\App", "protected", false},
		{"temp contents", "C:\\Windows\\Temp\\file.txt", "safe", false},
		{"user desktop", "C:\\Users\\test\\Desktop\\file.txt", "protected", false},
		{"user documents", "C:\\Users\\test\\Documents\\file.txt", "protected", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, err := g.Status(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
			if status != tt.wantStatus {
				t.Errorf("got status %q, want %q", status, tt.wantStatus)
			}
		})
	}
}

func TestGuardTestRoot(t *testing.T) {
	g := NewGuardWithTestRoot("D:\\testdata")

	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"inside test root", "D:\\testdata\\Temp", false},
		{"outside test root", "C:\\Windows", true},
		{"outside test root 2", "E:\\other", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := g.Check(tt.path)
			if (err != nil) != tt.wantErr {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}
