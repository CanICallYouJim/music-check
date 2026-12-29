package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDialogWindowTitles(t *testing.T) {
	for title, want := range map[string]bool{
		"Проверка музыки":            true,
		"Проверка музыки · проверка": false,
		"Проверка музыки — Терминал": false,
		"S-кривая · 4 сек":           false,
	} {
		if matchesDialogTitle("check", title) != want {
			t.Errorf("unexpected check window match for %q", title)
		}
	}
	if !matchesDialogTitle("fade", "S-кривая · 4 сек") || matchesDialogTitle("fade", "Проверка музыки") {
		t.Error("unexpected fade window match")
	}
}

func TestDialogChildHelper(t *testing.T) {
	mode := os.Getenv("TEST_DIALOG_CHILD")
	if mode == "" {
		return
	}
	if mode == "silent" {
		os.Exit(0)
	}
	if mode == "ready" || mode == "quick" {
		if err := os.WriteFile(os.Getenv("TEST_DIALOG_READY"), []byte("ready"), 0600); err != nil {
			os.Exit(8)
		}
		if mode == "ready" {
			time.Sleep(1200 * time.Millisecond)
		}
		os.Exit(0)
	}
	if mode == "sleep_only" {
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}
	if mode == "lingering" {
		if err := os.WriteFile(os.Getenv("TEST_DIALOG_READY"), []byte("ready"), 0600); err != nil {
			os.Exit(8)
		}
		child := exec.Command(os.Args[0], "-test.run=^TestDialogChildHelper$")
		child.Env = append(os.Environ(), "TEST_DIALOG_CHILD=sleep_only")
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(9)
		}
		os.Exit(0)
	}
	if mode == "blocked" {
		time.Sleep(20 * time.Second)
		os.Exit(0)
	}
	fmt.Fprintln(os.Stderr, "dialog startup failed")
	os.Exit(7)
}

func TestDialogStartupLifecycle(t *testing.T) {
	for _, mode := range []string{"ready", "quick", "lingering", "silent", "blocked", "failure"} {
		t.Run(mode, func(t *testing.T) {
			ready := filepath.Join(t.TempDir(), "ready")
			cmd := exec.Command(os.Args[0], "-test.run=^TestDialogChildHelper$")
			cmd.Env = append(os.Environ(), "TEST_DIALOG_CHILD="+mode, "TEST_DIALOG_READY="+ready)
			notified := false
			timeout := time.Second
			if mode == "blocked" {
				timeout = 100 * time.Millisecond
			}
			started := time.Now()
			output, err := waitForDialog(cmd, ready, timeout, func() { notified = true })
			switch mode {
			case "quick":
				if err != nil || !notified {
					t.Fatalf("lost Shown on quick close: %v %v", err, notified)
				}
			case "lingering":
				if err != nil || !notified {
					t.Fatalf("lingering grandchild pipe should not fail clean exit: %v %v %s", err, notified, output)
				}
			case "silent":
				if err == nil || notified || !strings.Contains(err.Error(), "до показа") {
					t.Fatalf("silent exit treated as normal close: %v %v", err, notified)
				}
			case "ready":
				if err != nil || !notified || time.Since(started) < time.Second {
					t.Fatalf("shown dialog should outlive startup deadline: %v %v %s", err, notified, output)
				}
			case "blocked":
				if err == nil || notified || !strings.Contains(err.Error(), "не открылось") || cmd.ProcessState == nil {
					t.Fatalf("timeout must reap child: %v %v", err, notified)
				}
			case "failure":
				if err == nil || notified || !strings.Contains(string(output), "dialog startup failed") {
					t.Fatalf("lost startup error: %v %s", err, output)
				}
			}
		})
	}
}
