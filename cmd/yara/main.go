package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Elsayed91/yara/internal/bridge"
	"github.com/Elsayed91/yara/internal/cli"
	"github.com/Elsayed91/yara/internal/cli/commands"
	"github.com/Elsayed91/yara/internal/diaglog"
	"github.com/Elsayed91/yara/internal/engine"
	"github.com/Elsayed91/yara/internal/events"
	"github.com/Elsayed91/yara/internal/execution"
	"github.com/Elsayed91/yara/internal/hitl"
	"github.com/Elsayed91/yara/internal/monitor"
	"github.com/Elsayed91/yara/internal/signals"
	"github.com/Elsayed91/yara/internal/ui"
)

func main() {
	diaglog.Init()
	defer diaglog.Close()

	signals.Global().Setup()

	// NOTE: signal cleanup runs in LIFO order (last registered = first to run).
	// Register monitor finalize first (runs second) so KillAllProcesses (registered
	// second, runs first) stops engine subprocesses before we flush any state.
	signals.Register(func() error {
		monitor.FinalizeMonitor("interrupted")
		return nil
	})
	signals.Register(func() error {
		engine.KillAllProcesses()
		return nil
	})


	// Handle `yara emit` early — it's a standalone IPC command, not a loop.
	if len(os.Args) > 1 && os.Args[1] == "emit" {
		os.Exit(commands.RunEmit(os.Args[2:]))
	}

	result, err := cli.ParseArgs(os.Args[1:])
	if err != nil {
		ui.LogError(err.Error())
		os.Exit(1)
	}

	if err := run(result); err != nil {
		ui.LogError(err.Error())
		os.Exit(1)
	}
}

func run(result *cli.ParseResult) error {
	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current directory: %w", err)
	}

	if result.InitMode {
		return commands.RunInit(workDir)
	}
	if result.ShowConfig {
		return commands.ShowConfig(workDir)
	}
	if result.AddRule != "" {
		return commands.AddRuleCommand(result.AddRule, workDir)
	}
	if result.Task == "monitor" {
		return commands.RunMonitor()
	}
	if result.Task == "server" {
		return commands.RunServer(result.ServerPort)
	}
	if result.Task == "clean-worktrees" {
		return commands.RunCleanWorktrees(workDir, result.CleanTarget, result.CleanAll)
	}
	if result.Task == "track" {
		return commands.RunTrack(workDir)
	}
	if result.Task == "untrack" {
		return commands.RunUntrack(workDir)
	}
	if result.Task == "profile" {
		return commands.RunProfileShow(workDir)
	}
	if result.Task == "profile-edit" {
		return commands.RunProfileEdit(workDir)
	}

	// Initialize legacy web monitor.
	monitor.InitMonitor(
		result.Options.AIEngine,
		result.Options.Parallel,
		result.Options.MaxParallel,
	)
	execution.SetWriteAgentMetaFn(monitor.WriteAgentMeta)
	execution.SetUpdateAgentStatusFn(monitor.UpdateAgentStatus)
	engine.SetMonitorDir(monitor.GetMonitorDir())
	defer func() {
		monitor.FinalizeMonitor("completed")
	}()

	// Auto-start dashboard server if not already running (unless --no-ui).
	serverAddr := os.Getenv("YARA_SERVER_ADDR")
	if !result.NoUI {
		addr := serverAddr
		if addr == "" {
			addr = bridge.DefaultServerAddr
		}
		if conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond); err != nil {
			// Server not reachable — start it in the background.
			selfBin, _ := os.Executable()
			cmd := exec.Command(selfBin, "server")
			cmd.Stdout = nil
			cmd.Stderr = nil
			if err := cmd.Start(); err == nil {
				ui.LogInfo(fmt.Sprintf("Auto-started dashboard server (pid %d)", cmd.Process.Pid))
				// Detach so it survives after this process exits.
				cmd.Process.Release()
				// Give the server a moment to bind.
				for i := 0; i < 10; i++ {
					if c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
						c.Close()
						break
					}
					time.Sleep(100 * time.Millisecond)
				}
			}
		} else {
			conn.Close()
		}
	}
	{
		projectName := filepath.Base(workDir)
		mode := "sequential"
		if result.Options.Parallel {
			mode = "parallel"
		}

		taskCount := 0
		if result.Options.TaskFile != "" {
			taskCount = countTasksFromFile(result.Options.TaskFile)
		}

		sink := bridge.AutoConnect(serverAddr, events.LoopRegisteredPayload{
			ProjectDir:     workDir,
			ProjectName:    projectName,
			Engine:         result.Options.AIEngine,
			Mode:           mode,
			MaxParallel:    result.Options.MaxParallel,
			TaskCount:      taskCount,
			TaskFile:       result.Options.TaskFile,
			ContinueLoopID: os.Getenv("YARA_CONTINUE_LOOP_ID"),
		})

		if client, ok := sink.(*bridge.Client); ok {
			loopID := client.LoopID()
			execution.SetEventSink(&bridgeAdapter{sink: sink, loopID: loopID}, loopID)

			// Wire pause/resume/stop commands from dashboard to execution layer.
			cmdCh := client.CommandChan()
			if cmdCh != nil {
				// Convert daemon.LoopCommand channel to string channel.
				strCh := make(chan string, 8)
				go func() {
					for cmd := range cmdCh {
						strCh <- string(cmd)
					}
					close(strCh)
				}()
				execution.SetCommandChan(strCh)
			}

			// Wire HITL: tee bridge messages to HITL channel and guidance channel.
			rawHumanCh := client.HumanChan()
			bridgeHumanCh := make(chan hitl.BridgeMessage, 16)
			guidanceCh := make(chan execution.GuidanceMessage, 16)
			go func() {
				for msg := range rawHumanCh {
					if msg.Type == "human_guidance" {
						guidanceCh <- execution.GuidanceMessage{Text: msg.Text, Source: msg.Source}
					} else {
						bridgeHumanCh <- hitl.BridgeMessage{
							QuestionID: msg.QuestionID,
							Response:   msg.Response,
							Decision:   msg.Decision,
						}
					}
				}
				close(bridgeHumanCh)
				close(guidanceCh)
			}()
			execution.SetGuidanceChan(guidanceCh)
			execution.SetHITLService(hitl.NewBridgeService(client, bridgeHumanCh, loopID))

			// Wire engine JSONL streaming lines to dashboard events.
			engine.SetStreamLineCallback(func(agentID, line string) {
				execution.ParseStreamLine(agentID, line)
			})

			defer client.Close()
			// Also register with signal handler so Ctrl+C closes the bridge
			// (defer won't run when os.Exit is called by the signal handler).
			signals.Register(func() error {
				client.Close()
				return nil
			})
			if serverAddr == "" {
				serverAddr = bridge.DefaultServerAddr
			}
			ui.LogInfo(fmt.Sprintf("Connected to dashboard at %s (loop %s)", serverAddr, loopID))
		}
	}

	if result.Task != "" {
		return commands.RunTask(result.Task, workDir, result.Options)
	}

	return commands.RunLoop(workDir, result.Options)
}

// countTasksFromFile attempts to count tasks from a PRD file without fully loading the task source.
func countTasksFromFile(prdFile string) int {
	data, err := os.ReadFile(prdFile)
	if err != nil {
		return 0
	}
	content := string(data)
	count := 0
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		// Markdown: - [ ] task
		if strings.HasPrefix(line, "- [ ]") || strings.HasPrefix(line, "- [x]") || strings.HasPrefix(line, "- [X]") {
			count++
		}
		// YAML: - id: or - title: (top-level list items under tasks:)
		if strings.HasPrefix(line, "- id:") || strings.HasPrefix(line, "- title:") {
			count++
		}
	}
	if count == 0 {
		count = 1 // Fallback
	}
	return count
}

// bridgeAdapter wraps a bridge.EventSink to implement execution.EventSink.
type bridgeAdapter struct {
	sink   bridge.EventSink
	loopID string
}

func (b *bridgeAdapter) Emit(eventType string, loopID string, payload any) {
	bridge.EmitHelper(b.sink, b.loopID, events.EventType(eventType), payload)
}
