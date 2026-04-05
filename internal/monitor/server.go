package monitor

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

//go:embed index.html
var indexHTML []byte

// AgentTail tracks the state of an agent's JSONL file.
type AgentTail struct {
	ID          string                   `json:"id"`
	ByteOffset  int64                    `json:"byteOffset"`
	PartialLine string                   `json:"partialLine"`
	Events      []map[string]interface{} `json:"events"` // ring buffer, last 200
	Meta        map[string]interface{}   `json:"meta"`
}

var (
	agentTails   = make(map[string]*AgentTail)
	agentTailsMu sync.RWMutex
	wsClients    = make(map[*websocket.Conn]bool)
	wsClientsMu  sync.RWMutex
	upgrader     = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	lastSessionJSON = ""
)

// parseLine parses a single JSONL line and extracts relevant events.
// Matches the TypeScript implementation exactly.
func parseLine(line string) map[string]interface{} {
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(line), &obj); err != nil {
		return nil
	}

	msgType, _ := obj["type"].(string)

	if msgType == "assistant" {
		message, ok := obj["message"].(map[string]interface{})
		if !ok {
			return nil
		}
		content, ok := message["content"].([]interface{})
		if !ok {
			return nil
		}

		events := []map[string]interface{}{}
		for _, blockIface := range content {
			block, ok := blockIface.(map[string]interface{})
			if !ok {
				continue
			}
			blockType, _ := block["type"].(string)

			if blockType == "tool_use" {
				events = append(events, map[string]interface{}{
					"type":  "tool_use",
					"tool":  block["name"],
					"id":    block["id"],
					"input": block["input"],
				})
			} else if blockType == "text" {
				if text, ok := block["text"].(string); ok && text != "" {
					events = append(events, map[string]interface{}{
						"type": "text",
						"text": text,
					})
				}
			} else if blockType == "thinking" {
				if thinking, ok := block["thinking"].(string); ok && thinking != "" {
					events = append(events, map[string]interface{}{
						"type": "thinking",
						"text": thinking,
					})
				}
			}
		}

		if len(events) == 1 {
			return events[0]
		}
		if len(events) > 1 {
			return map[string]interface{}{
				"type":   "multi",
				"events": events,
			}
		}

		// Check for usage
		if usage, ok := message["usage"].(map[string]interface{}); ok {
			return map[string]interface{}{
				"type":          "usage",
				"inputTokens":   getInt(usage, "input_tokens"),
				"outputTokens":  getInt(usage, "output_tokens"),
				"cacheRead":     getInt(usage, "cache_read_input_tokens"),
				"cacheCreation": getInt(usage, "cache_creation_input_tokens"),
			}
		}
		return nil
	}

	if msgType == "user" {
		message, ok := obj["message"].(map[string]interface{})
		if !ok {
			return nil
		}
		content, ok := message["content"].([]interface{})
		if !ok {
			return nil
		}

		for _, blockIface := range content {
			block, ok := blockIface.(map[string]interface{})
			if !ok {
				continue
			}
			blockType, _ := block["type"].(string)
			if blockType == "tool_result" {
				contentVal := ""
				if str, ok := block["content"].(string); ok {
					if len(str) > 500 {
						contentVal = str[:500]
					} else {
						contentVal = str
					}
				} else {
					contentVal = "result"
				}
				return map[string]interface{}{
					"type":        "tool_result",
					"tool_use_id": block["tool_use_id"],
					"content":     contentVal,
				}
			}
		}
		return nil
	}

	if msgType == "result" {
		usage, _ := obj["usage"].(map[string]interface{})
		resultStr := ""
		if res, ok := obj["result"].(string); ok {
			if len(res) > 200 {
				resultStr = res[:200]
			} else {
				resultStr = res
			}
		}
		return map[string]interface{}{
			"type":         "result",
			"inputTokens":  getInt(usage, "input_tokens"),
			"outputTokens": getInt(usage, "output_tokens"),
			"result":       resultStr,
		}
	}

	return nil
}

func getInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	if val, ok := m[key].(float64); ok {
		return int(val)
	}
	return 0
}

// discoverAgents scans the monitor directory for new agent meta files.
func discoverAgents(monitorDir string) {
	files, err := os.ReadDir(monitorDir)
	if err != nil {
		return
	}

	agentTailsMu.Lock()
	defer agentTailsMu.Unlock()

	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".meta.json") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(f.Name(), "agent-"), ".meta.json")
		if _, exists := agentTails[id]; exists {
			continue
		}

		meta := make(map[string]interface{})
		metaPath := filepath.Join(monitorDir, f.Name())
		if data, err := os.ReadFile(metaPath); err == nil {
			_ = json.Unmarshal(data, &meta)
		}

		agentTails[id] = &AgentTail{
			ID:          id,
			ByteOffset:  0,
			PartialLine: "",
			Events:      []map[string]interface{}{},
			Meta:        meta,
		}
	}
}

// tailAllAgents reads new lines from all agent JSONL files.
func tailAllAgents(monitorDir string) {
	agentTailsMu.Lock()
	defer agentTailsMu.Unlock()

	for id, tail := range agentTails {
		// Refresh meta
		metaPath := filepath.Join(monitorDir, fmt.Sprintf("agent-%s.meta.json", id))
		if data, err := os.ReadFile(metaPath); err == nil {
			var newMeta map[string]interface{}
			if err := json.Unmarshal(data, &newMeta); err == nil {
				oldStatus, _ := tail.Meta["status"].(string)
				tail.Meta = newMeta
				newStatus, _ := newMeta["status"].(string)
				if newStatus != oldStatus {
					broadcastMsg := map[string]interface{}{
						"type":  "meta",
						"agent": id,
					}
					for k, v := range newMeta {
						broadcastMsg[k] = v
					}
					broadcast(broadcastMsg)
				}
			}
		}

		// Tail JSONL
		jsonlPath := filepath.Join(monitorDir, fmt.Sprintf("agent-%s.jsonl", id))
		info, err := os.Stat(jsonlPath)
		if err != nil {
			continue
		}

		size := info.Size()
		if size <= tail.ByteOffset {
			continue
		}

		file, err := os.Open(jsonlPath)
		if err != nil {
			continue
		}

		chunk := make([]byte, size-tail.ByteOffset)
		_, err = file.ReadAt(chunk, tail.ByteOffset)
		file.Close()
		if err != nil {
			continue
		}

		tail.ByteOffset = size

		// Prepend any partial line from last read
		text := tail.PartialLine + string(chunk)
		lines := strings.Split(text, "\n")

		// Last element is either "" (chunk ended with \n) or a partial line
		if len(lines) > 0 {
			tail.PartialLine = lines[len(lines)-1]
			lines = lines[:len(lines)-1]
		}

		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			parsed := parseLine(trimmed)
			if parsed == nil {
				continue
			}

			// Store in ring buffer
			tail.Events = append(tail.Events, parsed)
			if len(tail.Events) > 200 {
				tail.Events = tail.Events[len(tail.Events)-200:]
			}

			// Push to all connected clients
			broadcast(map[string]interface{}{
				"type":  "event",
				"agent": id,
				"data":  parsed,
			})
		}
	}
}

// readSession reads the session.json file.
func readSession(monitorDir string) map[string]interface{} {
	sessionPath := filepath.Join(monitorDir, "session.json")
	data, err := os.ReadFile(sessionPath)
	if err != nil {
		return map[string]interface{}{"status": "no_session"}
	}
	var session map[string]interface{}
	if err := json.Unmarshal(data, &session); err != nil {
		return map[string]interface{}{"status": "no_session"}
	}
	return session
}

// broadcast sends a message to all connected WebSocket clients.
func broadcast(msg map[string]interface{}) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	wsClientsMu.RLock()
	defer wsClientsMu.RUnlock()

	for ws := range wsClients {
		if err := ws.WriteMessage(websocket.TextMessage, data); err != nil {
			// Client will be removed by the handler goroutine
		}
	}
}

// sendBacklog sends the full state to a newly connected client.
func sendBacklog(ws *websocket.Conn, monitorDir string) {
	// Session info
	session := readSession(monitorDir)
	sessionMsg := map[string]interface{}{"type": "session"}
	for k, v := range session {
		sessionMsg[k] = v
	}
	if data, err := json.Marshal(sessionMsg); err == nil {
		ws.WriteMessage(websocket.TextMessage, data)
	}

	// Agent list with meta
	agentTailsMu.RLock()
	agentList := []map[string]interface{}{}
	for id, tail := range agentTails {
		agentInfo := map[string]interface{}{"id": id}
		for k, v := range tail.Meta {
			agentInfo[k] = v
		}
		agentList = append(agentList, agentInfo)
	}
	agentTailsMu.RUnlock()

	if data, err := json.Marshal(map[string]interface{}{
		"type": "agents",
		"list": agentList,
	}); err == nil {
		ws.WriteMessage(websocket.TextMessage, data)
	}

	// Full event backlog per agent
	agentTailsMu.RLock()
	for id, tail := range agentTails {
		for _, evt := range tail.Events {
			if data, err := json.Marshal(map[string]interface{}{
				"type":  "event",
				"agent": id,
				"data":  evt,
			}); err == nil {
				ws.WriteMessage(websocket.TextMessage, data)
			}
		}
	}
	agentTailsMu.RUnlock()
}

// pushSessionIfChanged pushes session and agent list if changed.
func pushSessionIfChanged(monitorDir string) {
	session := readSession(monitorDir)
	data, err := json.Marshal(session)
	if err != nil {
		return
	}
	jsonStr := string(data)

	if jsonStr != lastSessionJSON {
		lastSessionJSON = jsonStr
		sessionMsg := map[string]interface{}{"type": "session"}
		for k, v := range session {
			sessionMsg[k] = v
		}
		broadcast(sessionMsg)
	}

	// Also push agent list for newly discovered agents
	agentTailsMu.RLock()
	agentList := []map[string]interface{}{}
	for id, tail := range agentTails {
		agentInfo := map[string]interface{}{"id": id}
		for k, v := range tail.Meta {
			agentInfo[k] = v
		}
		agentList = append(agentList, agentInfo)
	}
	agentTailsMu.RUnlock()

	broadcast(map[string]interface{}{
		"type": "agents",
		"list": agentList,
	})
}

// StartServer starts the monitor HTTP + WebSocket server.
func StartServer(port string) error {
	monitorDir := GetMonitorDir()
	if monitorDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to get home directory: %w", err)
		}
		monitorDir = filepath.Join(home, ".yara", "monitor")
	}

	// Initial discovery
	discoverAgents(monitorDir)

	// Start periodic loops
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			discoverAgents(monitorDir)
		}
	}()

	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			tailAllAgents(monitorDir)
		}
	}()

	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			pushSessionIfChanged(monitorDir)
		}
	}()

	// HTTP handlers
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(indexHTML)
			return
		}
		http.NotFound(w, r)
	})

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("WebSocket upgrade failed: %v", err)
			return
		}

		wsClientsMu.Lock()
		wsClients[ws] = true
		wsClientsMu.Unlock()

		// Send backlog
		sendBacklog(ws, monitorDir)

		// Read loop (no client->server messages expected, but keep connection alive)
		go func() {
			defer func() {
				wsClientsMu.Lock()
				delete(wsClients, ws)
				wsClientsMu.Unlock()
				ws.Close()
			}()

			for {
				if _, _, err := ws.ReadMessage(); err != nil {
					break
				}
			}
		}()
	})

	addr := "localhost:" + port
	log.Printf("Yara Monitor running at http://%s\n", addr)
	log.Printf("WebSocket at ws://%s/ws\n", addr)
	log.Printf("Watching: %s\n", monitorDir)

	return http.ListenAndServe(addr, nil)
}
