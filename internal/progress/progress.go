package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pterm/pterm"
	"golang.org/x/term"
)

// Options configures the progress renderer.
type Options struct {
	Writer io.Writer
}

// UI renders banners and section-level progress updates.
type UI struct {
	opts Options
	once sync.Once
}

// New constructs a UI instance.
func New(opts Options) (*UI, error) {
	if opts.Writer == nil {
		opts.Writer = os.Stderr
	}

	ui := &UI{opts: opts}
	ui.once.Do(func() {
		pterm.SetDefaultOutput(opts.Writer)
	})

	return ui, nil
}

// Banner prints the ASCII banner for the CLI.
func (ui *UI) Banner(name, version string) {
	header := fmt.Sprintf("%s v%s", name, version)
	_ = pterm.DefaultHeader.WithMargin(1).WithBackgroundStyle(pterm.NewStyle(pterm.BgLightBlue)).Println(header)
}

// Section starts a spinner-backed section for a long-running task.
func (ui *UI) Section(title string) *Section {
	timestamp := time.Now().Format("15:04:05")
	spinner, _ := pterm.DefaultSpinner.WithRemoveWhenDone(false).WithText(fmt.Sprintf("[%s] %s", timestamp, title)).Start()
	return &Section{spinner: spinner}
}

// Milestone prints a permanent status message that won't be cleared.
// Use this for major accomplishments that should remain visible.
func (ui *UI) Milestone(message string) {
	timestamp := time.Now().Format("15:04:05")
	pterm.Success.Printfln("[%s] %s", timestamp, message)
}

// getTerminalWidth returns the current terminal width, or a default if unavailable
func getTerminalWidth() int {
	// Try to get terminal size from stderr (where spinner is typically written)
	if width, _, err := term.GetSize(int(os.Stderr.Fd())); err == nil && width > 0 {
		return width
	}
	// Try stdout as fallback
	if width, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && width > 0 {
		return width
	}
	// Default fallback for non-terminal environments
	return 120
}

// Section models a single spinner/progress block.
type Section struct {
	spinner          *pterm.SpinnerPrinter
	lastDisplayedLen int
}

// Updatef refreshes the section text with formatted details.
func (s *Section) Updatef(format string, args ...any) {
	if s.spinner == nil {
		return
	}
	text := fmt.Sprintf(format, args...)

	// Get actual terminal width and reserve space for spinner icon + margin
	termWidth := getTerminalWidth()
	maxWidth := termWidth - 10 // Reserve ~10 chars for spinner symbol, spacing, margins

	runes := []rune(text)
	if len(runes) > maxWidth {
		text = string(runes[:maxWidth-3]) + "..."
	}

	currentLen := len([]rune(text))
	if currentLen >= s.lastDisplayedLen {
		s.lastDisplayedLen = currentLen
	} else {
		text += strings.Repeat(" ", s.lastDisplayedLen-currentLen)
	}
	s.spinner.UpdateText(text)
}

// Infof prints a persistent info message that won't be cleared by spinner updates.
func (s *Section) Infof(format string, args ...any) {
	timestamp := time.Now().Format("15:04:05")
	pterm.Info.Printfln("[%s] %s", timestamp, fmt.Sprintf(format, args...))
}

// Warnf prints a persistent warning message that won't be cleared by spinner updates.
func (s *Section) Warnf(format string, args ...any) {
	timestamp := time.Now().Format("15:04:05")
	pterm.Warning.Printfln("[%s] %s", timestamp, fmt.Sprintf(format, args...))
}

// Success marks the section as successful and leaves the message visible.
func (s *Section) Success(message string) {
	if s.spinner == nil {
		return
	}
	timestamp := time.Now().Format("15:04:05")
	s.spinner.Success(fmt.Sprintf("[%s] %s", timestamp, message))
}

// Fail marks the section as failed with an error and leaves the message visible.
func (s *Section) Fail(err error) {
	if s.spinner == nil {
		return
	}
	timestamp := time.Now().Format("15:04:05")
	s.spinner.Fail(fmt.Sprintf("[%s] %s", timestamp, err.Error()))
}
