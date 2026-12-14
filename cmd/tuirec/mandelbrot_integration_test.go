//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Set TUIREC_UICATALOG_DLL to a Terminal.Gui build with the Kitty APC probe.
// Set TUIREC_WITHOUT_KITTY_REPLY to a tuirec binary built before APC replies
// were added to also exercise the Sixel fallback.
func TestMandelbrotAutoGraphics(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ConPTY strips terminal graphics sequences")
	}
	catalog := os.Getenv("TUIREC_UICATALOG_DLL")
	if catalog == "" {
		t.Skip("set TUIREC_UICATALOG_DLL to run the Mandelbrot graphics tests")
	}
	catalog, err := filepath.Abs(catalog)
	if err != nil {
		t.Fatal(err)
	}
	dotnet, err := exec.LookPath("dotnet")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("KittyPreferred", func(t *testing.T) {
		recorder := buildtuirec(t, repoRoot(t))
		assertMandelbrotAutoGraphics(t, recorder, dotnet, catalog, true)
	})
	t.Run("SixelFallback", func(t *testing.T) {
		recorder := os.Getenv("TUIREC_WITHOUT_KITTY_REPLY")
		if recorder == "" {
			t.Skip("set TUIREC_WITHOUT_KITTY_REPLY to exercise the DA1-only fallback")
		}
		recorder, err := filepath.Abs(recorder)
		if err != nil {
			t.Fatal(err)
		}
		assertMandelbrotAutoGraphics(t, recorder, dotnet, catalog, false)
	})
}

func assertMandelbrotAutoGraphics(t *testing.T, recorder, dotnet, catalog string, wantKitty bool) {
	t.Helper()
	dir := t.TempDir()
	cast := filepath.Join(dir, "mandelbrot.cast")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, recorder, "record", "--binary", dotnet,
		"--trim=false", "--output=", "--cast-output", cast, "--keystrokes", "wait:10000,Esc",
		"--", catalog, "--driver", "ansi", "Mandelbrot")
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("record Mandelbrot: %v\n%s", err, output)
	}
	output := mandelbrotCastOutput(t, cast)
	if !strings.Contains(output, "◉ Auto") {
		t.Fatal("Mandelbrot did not show Auto selected")
	}
	var probes, displays int
	apc := regexp.MustCompile(`\x1b_G([^\x1b]*)\x1b\\`)
	for _, command := range apc.FindAllStringSubmatch(output, -1) {
		header, _, _ := strings.Cut(command[1], ";")
		for _, field := range strings.Split(header, ",") {
			switch field {
			case "a=q":
				probes++
			case "a=T", "a=p":
				displays++
			}
		}
	}
	sixel := regexp.MustCompile(`\x1bP[0-9;]*q[^\x1b]*\x1b\\`)
	sixelBlocks := len(sixel.FindAllStringIndex(output, -1))
	t.Logf("Kitty probes: %d, Kitty displays: %d, Sixel blocks: %d", probes, displays, sixelBlocks)
	if probes == 0 || (wantKitty && (displays == 0 || sixelBlocks != 0)) ||
		(!wantKitty && (displays != 0 || sixelBlocks == 0)) {
		t.Fatalf("unexpected raster output with Kitty replies enabled=%t", wantKitty)
	}
}

func mandelbrotCastOutput(t *testing.T, path string) string {
	t.Helper()
	cast, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, events, _ := bytes.Cut(cast, []byte("\n"))
	var output strings.Builder
	for _, line := range bytes.Split(bytes.TrimSpace(events), []byte("\n")) {
		var event []json.RawMessage
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("decode cast event: %v", err)
		}
		if len(event) != 3 || string(event[1]) != `"o"` {
			continue
		}
		var chunk string
		if err := json.Unmarshal(event[2], &chunk); err != nil {
			t.Fatalf("decode cast output: %v", err)
		}
		output.WriteString(chunk)
	}
	return output.String()
}
