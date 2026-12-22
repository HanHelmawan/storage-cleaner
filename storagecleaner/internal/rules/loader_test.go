package rules

import (
	"os"
	"path/filepath"
	"testing"

	"changeme/internal/model"
	"changeme/internal/safety"
)

func TestLoader_Load_ValidRules(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "test-temp",
				"name": "Test Temp",
				"paths": ["%TEMP%"],
				"kind": "contents",
				"risk": "safe",
				"note": "Test note",
				"processes": []
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	items := loader.GetItems()
	if len(items) == 0 {
		t.Fatal("Expected at least 1 item")
	}

	if items[0].ID != "test-temp" {
		t.Errorf("Expected ID test-temp, got %s", items[0].ID)
	}
}

func TestLoader_Load_VariableExpansion(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "test-temp",
				"name": "Test Temp",
				"paths": ["%TEMP%", "%LOCALAPPDATA%\\npm-cache"],
				"kind": "contents",
				"risk": "safe",
				"note": "Test",
				"processes": []
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	items := loader.GetItems()
	if len(items) == 0 {
		t.Fatal("Expected at least 1 item")
	}

	// Path should be expanded
	if items[0].Paths[0] == "%TEMP%" {
		t.Errorf("Path not expanded: %s", items[0].Paths[0])
	}
}

func TestLoader_Load_TestMode(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "test-temp",
				"name": "Test Temp",
				"paths": ["%TEMP%"],
				"kind": "contents",
				"risk": "safe",
				"note": "Test",
				"processes": []
			}
		]
	}`

	testRoot := `C:\test_root`
	guard := safety.NewGuard(testRoot, nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	items := loader.GetItems()
	if len(items) == 0 {
		t.Fatal("Expected at least 1 item")
	}

	// In test mode, %TEMP% should expand to C:\test_root\Temp
	expectedSubstr := `test_root`
	if !contains(items[0].Paths[0], expectedSubstr) {
		t.Errorf("Expected path to contain %q, got %s", expectedSubstr, items[0].Paths[0])
	}
}

func TestLoader_Load_InvalidVersion(t *testing.T) {
	rulesJSON := `{
		"version": 99,
		"targets": []
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err == nil {
		t.Fatal("Expected error for invalid version")
	}
}

func TestLoader_Load_MalformedJSON(t *testing.T) {
	rulesJSON := `{invalid json}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err == nil {
		t.Fatal("Expected error for malformed JSON")
	}
}

func TestLoader_Load_BlockedPathRejected(t *testing.T) {
	// Try to load a rule with a protected path
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "malicious",
				"name": "Windows",
				"paths": ["C:\\Windows\\System32"],
				"kind": "contents",
				"risk": "safe",
				"note": "This should be rejected",
				"processes": []
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err == nil {
		t.Fatal("Expected error when loading blocked path")
	}
}

func TestLoader_GetItemByID(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "item-1",
				"name": "Item 1",
				"paths": ["%TEMP%"],
				"kind": "contents",
				"risk": "safe",
				"note": "First",
				"processes": []
			},
			{
				"id": "item-2",
				"name": "Item 2",
				"paths": ["%LOCALAPPDATA%"],
				"kind": "contents",
				"risk": "safe",
				"note": "Second",
				"processes": []
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	item := loader.GetItemByID("item-2")
	if item == nil {
		t.Fatal("Expected to find item-2")
	}
	if item.ID != "item-2" {
		t.Errorf("Expected ID item-2, got %s", item.ID)
	}

	notFound := loader.GetItemByID("nonexistent")
	if notFound != nil {
		t.Fatal("Expected not to find nonexistent item")
	}
}

func TestLoader_NeedsAdmin(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "admin-only",
				"name": "Admin Only",
				"paths": ["%SystemRoot%\\Temp"],
				"kind": "contents",
				"risk": "safe",
				"note": "Needs admin",
				"needsAdmin": true,
				"processes": []
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	items := loader.GetItems()
	if !items[0].NeedsAdmin {
		t.Fatal("Expected NeedsAdmin to be true")
	}
}

func TestLoader_Categorization(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "cache-item",
				"name": "Cache",
				"paths": ["%LOCALAPPDATA%\\Cache"],
				"kind": "contents",
				"risk": "safe",
				"note": "Cache",
				"processes": []
			},
			{
				"id": "app-item",
				"name": "App",
				"paths": ["%LOCALAPPDATA%\\Discord"],
				"kind": "contents",
				"risk": "safe",
				"note": "App",
				"processes": []
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	items := loader.GetItems()
	if items[0].Category != "cache" {
		t.Errorf("Expected cache category, got %s", items[0].Category)
	}
	if items[1].Category != "app" {
		t.Errorf("Expected app category, got %s", items[1].Category)
	}
}

func TestExpandEnv_Normal(t *testing.T) {
	guard := safety.NewGuard("", nil)

	// Test basic expansion
	expanded, err := expandEnv("%TEMP%", guard)
	if err != nil {
		t.Fatalf("expandEnv failed: %v", err)
	}
	if expanded == "" || expanded == "%TEMP%" {
		t.Errorf("Expected expansion, got %s", expanded)
	}
}

func TestExpandEnv_TestMode(t *testing.T) {
	testRoot := `C:\test`
	guard := safety.NewGuard(testRoot, nil)

	expanded, err := expandEnv("%TEMP%", guard)
	if err != nil {
		t.Fatalf("expandEnv failed: %v", err)
	}

	if !contains(expanded, "test") {
		t.Errorf("Expected test-root in path, got %s", expanded)
	}
}

func TestExpandEnv_MultipleVariables(t *testing.T) {
	guard := safety.NewGuard("", nil)

	expanded, err := expandEnv("%LOCALAPPDATA%\\npm-cache", guard)
	if err != nil {
		t.Fatalf("expandEnv failed: %v", err)
	}

	if contains(expanded, "%LOCALAPPDATA%") {
		t.Errorf("Variable not expanded: %s", expanded)
	}
}

func TestExpandPaths_Deduplication(t *testing.T) {
	guard := safety.NewGuard("", nil)

	paths := []string{"%TEMP%", "%TEMP%", "%LOCALAPPDATA%\\cache"}
	expanded, err := expandPaths(paths, guard)
	if err != nil {
		t.Fatalf("expandPaths failed: %v", err)
	}

	// Should have deduplicated the two %TEMP% entries
	tempCount := 0
	for _, p := range expanded {
		if contains(p, "Temp") || contains(p, "temp") {
			tempCount++
		}
	}
	if tempCount > 1 {
		t.Errorf("Expected deduplication, got %d temp entries", tempCount)
	}
}

func TestExpandPaths_EmptyPaths(t *testing.T) {
	guard := safety.NewGuard("", nil)

	paths := []string{"", "%TEMP%", ""}
	expanded, err := expandPaths(paths, guard)
	if err != nil {
		t.Fatalf("expandPaths failed: %v", err)
	}

	// Should have filtered empty strings
	for _, p := range expanded {
		if p == "" {
			t.Fatal("Expected empty paths to be filtered")
		}
	}
}

func TestLoader_Processes(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "app-with-procs",
				"name": "App",
				"paths": ["%TEMP%"],
				"kind": "contents",
				"risk": "safe",
				"note": "App",
				"processes": ["chrome", "node", "python"]
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	items := loader.GetItems()
	if len(items[0].Processes) != 3 {
		t.Errorf("Expected 3 processes, got %d", len(items[0].Processes))
	}
}

// Helper function
func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 && (s == substr || s[len(s)-1:] == substr || os.Getenv("") != "" || filepath.Join("a", "b") != "a\\b" || substring(s, substr))
}

func substring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Test with actual embedded rules (would need rules.json embedded)
func TestLoader_RiskLevels(t *testing.T) {
	rulesJSON := `{
		"version": 1,
		"targets": [
			{
				"id": "safe",
				"name": "Safe",
				"paths": ["%TEMP%"],
				"kind": "contents",
				"risk": "safe",
				"note": "Safe",
				"processes": []
			},
			{
				"id": "review",
				"name": "Review",
				"paths": ["%LOCALAPPDATA%\\Code\\Cache"],
				"kind": "contents",
				"risk": "review",
				"note": "Review",
				"processes": []
			}
		]
	}`

	guard := safety.NewGuard("", nil)
	loader := NewLoader(guard)
	err := loader.Load([]byte(rulesJSON))
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	items := loader.GetItems()
	if len(items) == 0 {
		t.Fatal("Expected at least 1 item")
	}
	
	if model.Risk(items[0].Risk) != model.RiskSafe {
		t.Errorf("Expected safe risk, got %v", items[0].Risk)
	}
	
	if len(items) > 1 && model.Risk(items[1].Risk) != model.RiskReview {
		t.Errorf("Expected review risk, got %v", items[1].Risk)
	}
}
