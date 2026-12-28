package scanner

import (
	"testing"
)

func TestTopN(t *testing.T) {
	tn := NewTopN(5)

	tests := []struct {
		name  string
		path  string
		size  int64
		count int
	}{
		{"add 1st", "file1.txt", 100, 1},
		{"add 2nd", "file2.txt", 200, 2},
		{"add 3rd", "file3.txt", 150, 3},
		{"add 4th", "file4.txt", 300, 4},
		{"add 5th", "file5.txt", 250, 5},
		{"add 6th (should not add)", "file6.txt", 50, 5},
		{"add 7th (should replace min)", "file7.txt", 500, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tn.Add(tt.path, tt.path, tt.size, false, 0)
			if tn.Len() != tt.count {
				t.Errorf("got len %d, want %d", tn.Len(), tt.count)
			}
		})
	}

	// Check min is at least 100 after all ops
	entries := tn.Get()
	if len(entries) > 0 && entries[0].sizeBytes < 100 {
		t.Errorf("min entry too small: %d", entries[0].sizeBytes)
	}
}

func TestAggregate(t *testing.T) {
	agg := NewAggregate()

	agg.Add("C:\\folder1", 100)
	agg.Add("C:\\folder1", 200)
	agg.Add("C:\\folder2", 300)

	data := agg.Get()
	if data["C:\\folder1"] != 300 {
		t.Errorf("got folder1 %d, want 300", data["C:\\folder1"])
	}
	if data["C:\\folder2"] != 300 {
		t.Errorf("got folder2 %d, want 300", data["C:\\folder2"])
	}

	total := agg.Total()
	if total != 600 {
		t.Errorf("got total %d, want 600", total)
	}
}

func TestCategorizer(t *testing.T) {
	cat := NewCategorizer()

	tests := []struct {
		name     string
		path     string
		filename string
		want     string
	}{
		{"video mp4", "C:\\videos", "movie.mp4", "video"},
		{"audio mp3", "C:\\music", "song.mp3", "video"},
		{"image png", "C:\\pics", "photo.png", "video"},
		{"app exe", "C:\\apps", "app.exe", "app"},
		{"doc pdf", "C:\\docs", "report.pdf", "doc"},
		{"cache", "C:\\cache\\temp", "file.txt", "cache"},
		{"cache npm-cache", "C:\\Users\\u\\AppData\\Local\\npm-cache\\abc", "data", "cache"},
		{"cache log ext", "C:\\misc", "debug.log", "cache"},
		{"cache tmp ext", "C:\\misc", "part.tmp", "cache"},
		{"login not cache", "C:\\Users\\login\\pics", "logo.png", "video"},
		{"blog not cache", "C:\\site\\blog", "post.pdf", "doc"},
		{"catalog not cache", "C:\\site\\catalog", "archive.zip", "other"},
		{"other", "C:\\misc", "random.zip", "other"},
		{"program files", "C:\\Program Files\\app", "app.exe", "app"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cat.Categorize(tt.path, tt.filename, 1000)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCategoryStats(t *testing.T) {
	cs := NewCategoryStats()

	cs.Add("video", 1000)
	cs.Add("video", 2000)
	cs.Add("app", 500)
	cs.Add("cache", 1500)

	data := cs.Get()
	if data["video"] != 3000 {
		t.Errorf("got video %d, want 3000", data["video"])
	}
	if data["app"] != 500 {
		t.Errorf("got app %d, want 500", data["app"])
	}

	cs2 := NewCategoryStats()
	cs2.Add("video", 500)
	cs2.Add("doc", 1000)

	cs.Merge(cs2)
	data = cs.Get()
	if data["video"] != 3500 {
		t.Errorf("after merge, got video %d, want 3500", data["video"])
	}
	if data["doc"] != 1000 {
		t.Errorf("after merge, got doc %d, want 1000", data["doc"])
	}
}
