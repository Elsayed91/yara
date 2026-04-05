package ui

import (
	"fmt"

	"github.com/gen2brain/beeep"
)

// notifyFn is the underlying notification function, replaceable for testing.
// Uses Alert (not Notify) to play a sound, matching the TS reference which uses
// node-notifier with sound: true.
var notifyFn = func(title, message string) error {
	return beeep.Alert(title, message, "")
}

// Notify sends a desktop notification.
func Notify(title, message string) {
	_ = notifyFn(title, message)
}

// NotifyTaskComplete sends a notification that a task completed.
func NotifyTaskComplete(task string) {
	Notify("Yara", fmt.Sprintf("Task completed: %s", task))
}

// NotifyAllComplete sends a notification that all tasks completed.
func NotifyAllComplete(count int) {
	Notify("Yara", fmt.Sprintf("All %d tasks completed!", count))
}

// NotifyTaskFailed sends a notification that a task failed.
func NotifyTaskFailed(task, errMsg string) {
	Notify("Yara - Error", fmt.Sprintf("Task failed: %s\n%s", task, errMsg))
}
