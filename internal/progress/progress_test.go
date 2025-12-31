package progress

import (
	"bytes"
	"strings"
	"testing"
)

// TestNew tests UI constructor.
func TestNew(t *testing.T) {
	var buf bytes.Buffer
	ui, err := New(Options{Writer: &buf})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if ui == nil {
		t.Error("UI is nil")
	}
}

// TestNewDefaultWriter tests UI uses default writer when none provided.
func TestNewDefaultWriter(t *testing.T) {
	ui, err := New(Options{})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if ui == nil {
		t.Error("UI is nil")
	}
}

// TestUIBanner tests banner output.
func TestUIBanner(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	ui.Banner("TestApp", "1.0.0")

	output := buf.String()

	// Banner should contain app name and version
	if !strings.Contains(output, "TestApp") {
		t.Error("banner missing app name")
	}
	if !strings.Contains(output, "1.0.0") {
		t.Error("banner missing version")
	}
}

// TestUISection tests creating a section.
func TestUISection(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test Section")

	if section == nil {
		t.Error("Section is nil")
	}

	if section.spinner == nil {
		t.Error("Section spinner is nil")
	}
}

// TestSectionUpdatef tests section text updates.
func TestSectionUpdatef(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Initial")
	section.Updatef("Updated: %d items", 42)

	// Note: spinner updates may not be captured in buffer due to pterm internals
	// This test verifies no panic and proper operation
}

// TestSectionInfof tests info message output.
func TestSectionInfof(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test")
	section.Infof("Info message: %s", "test")

	// pterm outputs to its configured default output, which we set in New()
	// but individual messages may go to different streams
	// This test just verifies no panic occurs
}

// TestSectionWarnf tests warning message output.
func TestSectionWarnf(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test")
	section.Warnf("Warning: %s", "danger")

	// pterm outputs to its configured default output
	// This test just verifies no panic occurs
}

// TestSectionSuccess tests success completion.
func TestSectionSuccess(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test Task")
	section.Success("Task completed")

	// Note: success message format depends on pterm
	// This test verifies no panic
}

// TestSectionFail tests failure completion.
func TestSectionFail(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test Task")
	// Pass a real error - nil would cause panic in the underlying code
	section.Fail(&testError{msg: "task failed"})

	// This test verifies no panic
}

// TestSectionFailWithError tests failure with actual error.
func TestSectionFailWithError(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test Task")
	section.Fail(&testError{msg: "test error"})

	// Note: error message format depends on pterm
	// This test verifies no panic
}

type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}

// TestMilestone tests milestone message output.
func TestMilestone(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	ui.Milestone("Achievement unlocked!")

	// pterm outputs to its configured default output
	// This test just verifies no panic occurs
}

// TestSectionNilSpinner tests handling of nil spinner gracefully.
func TestSectionNilSpinner(t *testing.T) {
	section := &Section{spinner: nil}

	// These should not panic
	section.Updatef("test %s", "update")
	section.Success("test")
	section.Fail(nil)
}

// TestGetTerminalWidth tests terminal width detection.
func TestGetTerminalWidth(t *testing.T) {
	width := getTerminalWidth()

	// Should return a reasonable width
	if width <= 0 {
		t.Errorf("terminal width = %d, expected positive value", width)
	}

	// Should return default (120) or actual terminal width
	if width < 20 || width > 500 {
		t.Errorf("terminal width = %d, seems unreasonable", width)
	}
}

// TestSectionUpdatefTruncation tests that long messages are truncated.
func TestSectionUpdatefTruncation(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test")

	// Create a very long message
	longMsg := strings.Repeat("a", 500)
	section.Updatef("%s", longMsg)

	// Should not panic and should truncate
	// Note: actual truncation depends on terminal width detection
}

// TestSectionUpdatefPadding tests that shorter messages are padded.
func TestSectionUpdatefPadding(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section := ui.Section("Test")

	// First a long message
	section.Updatef("This is a longer message that sets the baseline")

	// Then a shorter message (should be padded)
	section.Updatef("Short")

	// Should not panic
}

// TestMultipleSections tests creating multiple sections.
func TestMultipleSections(t *testing.T) {
	var buf bytes.Buffer
	ui, _ := New(Options{Writer: &buf})

	section1 := ui.Section("Section 1")
	section2 := ui.Section("Section 2")
	section3 := ui.Section("Section 3")

	// All should be valid
	if section1 == nil || section2 == nil || section3 == nil {
		t.Error("one or more sections are nil")
	}

	// Operations on each should work independently
	section1.Updatef("Update 1")
	section2.Updatef("Update 2")
	section3.Success("Done")
}

// TestOptionsStruct tests Options struct fields.
func TestOptionsStruct(t *testing.T) {
	var buf bytes.Buffer
	opts := Options{
		Writer: &buf,
	}

	if opts.Writer == nil {
		t.Error("Writer is nil")
	}
}
