//go:build windows

package winsys

import "testing"

// TestGetDrives memastikan enumerasi drive fixed bekerja dengan data nyata.
// Hanya membaca kapasitas (tidak menyentuh file), jadi aman dijalankan.
func TestGetDrives(t *testing.T) {
	drives, err := GetDrives()
	if err != nil {
		t.Fatalf("GetDrives: %v", err)
	}
	if len(drives) == 0 {
		t.Fatal("tidak ada drive fixed terdeteksi")
	}
	for _, d := range drives {
		t.Logf("%s: %s (%s) %.1f%% terpakai", d.Letter, d.Label, d.FileSystem, d.UsedPercent)
	}

	for _, d := range drives {
		if d.Letter == "" || len(d.Letter) != 1 {
			t.Errorf("huruf drive tidak valid: %q", d.Letter)
		}
		if d.TotalBytes <= 0 {
			t.Errorf("drive %s: TotalBytes tidak valid: %d", d.Letter, d.TotalBytes)
		}
		if d.FreeBytes < 0 || d.FreeBytes > d.TotalBytes {
			t.Errorf("drive %s: FreeBytes tidak valid: %d dari %d", d.Letter, d.FreeBytes, d.TotalBytes)
		}
		if d.UsedBytes != d.TotalBytes-d.FreeBytes {
			t.Errorf("drive %s: UsedBytes tidak konsisten", d.Letter)
		}
		if d.UsedPercent < 0 || d.UsedPercent > 100 {
			t.Errorf("drive %s: UsedPercent tidak valid: %f", d.Letter, d.UsedPercent)
		}
		if d.FileSystem == "" {
			t.Errorf("drive %s: FileSystem kosong", d.Letter)
		}
		if d.Label == "" {
			t.Errorf("drive %s: Label kosong", d.Letter)
		}
		switch d.Status {
		case "ok", "warning", "critical":
		default:
			t.Errorf("drive %s: status tidak dikenal: %q", d.Letter, d.Status)
		}
	}
}
