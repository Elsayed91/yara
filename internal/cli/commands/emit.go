package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Elsayed91/yara/internal/config"
)

// EmitQuestion is the file format for .yara/pending-question.json.
type EmitQuestion struct {
	ID        string `json:"id"`
	Question  string `json:"question"`
	Timeout   int    `json:"timeout"`
	Timestamp string `json:"timestamp"`
}

// EmitResponse is the file format for .yara/question-response.json.
type EmitResponse struct {
	ID        string `json:"id"`
	Response  string `json:"response"`
	Decision  string `json:"decision"`
	Timestamp string `json:"timestamp"`
}

// RunEmit implements the `yara emit "question"` command.
// It writes a question file, polls for a response, and prints the answer to stdout.
func RunEmit(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: yara emit \"your question\"")
		return 1
	}

	// Parse flags: question text is first arg, optional --timeout N
	question := args[0]
	timeout := 0

	for i := 1; i < len(args); i++ {
		if args[i] == "--timeout" && i+1 < len(args) {
			fmt.Sscanf(args[i+1], "%d", &timeout)
			i++
		}
	}

	// Load default timeout from profile if not specified.
	if timeout == 0 {
		workDir, _ := os.Getwd()
		if p := config.LoadProfile(workDir); p != nil && p.HITL.DefaultTimeout > 0 {
			timeout = p.HITL.DefaultTimeout
		}
	}
	if timeout == 0 {
		timeout = 300
	}

	workDir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	yaraDir := filepath.Join(workDir, ".yara")
	questionFile := filepath.Join(yaraDir, "pending-question.json")
	responseFile := filepath.Join(yaraDir, "question-response.json")
	tmpFile := questionFile + ".tmp"

	// Generate unique ID.
	qID := fmt.Sprintf("emit-%d", time.Now().UnixNano())

	q := EmitQuestion{
		ID:        qID,
		Question:  question,
		Timeout:   timeout,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	data, _ := json.Marshal(q)

	// Write atomically.
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "error writing question: %v\n", err)
		return 1
	}
	if err := os.Rename(tmpFile, questionFile); err != nil {
		fmt.Fprintf(os.Stderr, "error writing question: %v\n", err)
		os.Remove(tmpFile)
		return 1
	}

	// Clean up on exit.
	cleanup := func() {
		os.Remove(questionFile)
		os.Remove(responseFile)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		cleanup()
		os.Exit(1)
	}()

	// Poll for response.
	deadline := time.Now().Add(time.Duration(timeout) * time.Second)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if time.Now().After(deadline) {
				fmt.Fprintln(os.Stderr, "timeout: no response received")
				cleanup()
				return 1
			}

			respData, err := os.ReadFile(responseFile)
			if err != nil {
				continue // File doesn't exist yet.
			}

			var resp EmitResponse
			if err := json.Unmarshal(respData, &resp); err != nil {
				continue
			}

			if resp.ID != qID {
				continue // Response is for a different question.
			}

			// Print response to stdout (agent captures this).
			fmt.Print(resp.Response)
			cleanup()
			return 0
		}
	}
}
