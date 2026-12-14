package lsp

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	neva "github.com/nevalang/neva/pkg"
	"github.com/nevalang/neva/pkg/scanner"
	"github.com/tliron/commonlog"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

// TestIndexAndNotifyProblemsWorkspaceWithoutRootMainPackage ensures workspace scans
// do not require a Main package at module root (only in subpackages).
func TestIndexAndNotifyProblemsWorkspaceWithoutRootMainPackage(t *testing.T) {
	t.Parallel()

	workspace := t.TempDir()
	writeWorkspaceTestFile(t, filepath.Join(workspace, "neva.yml"), fmt.Sprintf("neva: %s\n", neva.Version))
	writeWorkspaceTestFile(t, filepath.Join(workspace, "pkg", "main.neva"), `def Main(start any) (stop any) {
	:start -> :stop
}
`)

	idx, err := scanner.NewWithDefaults(commonlog.GetLoggerf("neva-lsp.workspace_indexing_test"))
	if err != nil {
		t.Fatalf("create workspaceScanner: %v", err)
	}

	srv := &Server{
		workspacePath:    workspace,
		logger:           commonlog.GetLoggerf("neva-lsp.workspace_server_test"),
		workspaceScanner: idx,
		indexMutex:       &sync.Mutex{},
		problemsMutex:    &sync.Mutex{},
		problemFiles:     make(map[string]struct{}),
		activeFileMutex:  &sync.Mutex{},
	}

	diagnostics := make([]protocol.PublishDiagnosticsParams, 0)
	notify := func(method string, params any) {
		if method != protocol.ServerTextDocumentPublishDiagnostics {
			return
		}
		published, ok := params.(protocol.PublishDiagnosticsParams)
		if !ok {
			t.Fatalf("unexpected diagnostics payload type: %T", params)
		}
		diagnostics = append(diagnostics, published)
	}

	if err := srv.indexAndNotifyProblems(notify); err != nil {
		t.Fatalf("indexAndNotifyProblems: %v", err)
	}

	build, ok := srv.getBuild()
	if !ok {
		t.Fatal("expected build snapshot after indexing")
	}

	entryMod, ok := build.Modules[build.EntryModRef]
	if !ok {
		t.Fatal("expected entry module in indexed build")
	}
	if _, ok := entryMod.Packages["pkg"]; !ok {
		t.Fatalf("expected package %q in entry module; got %v", "pkg", mapsKeys(entryMod.Packages))
	}

	for _, published := range diagnostics {
		for _, diag := range published.Diagnostics {
			if diag.Message == "main package not found" {
				t.Fatalf("unexpected workspace diagnostic %q for %s", diag.Message, published.URI)
			}
		}
	}
}

func TestIndexAndNotifyProblemsUsesUnsavedOpenDocument(t *testing.T) {
	t.Parallel()

	workspace := t.TempDir()
	mainPath := filepath.Join(workspace, "main.neva")
	writeWorkspaceTestFile(t, filepath.Join(workspace, "neva.yml"), fmt.Sprintf("neva: %s\n", neva.Version))
	writeWorkspaceTestFile(t, mainPath, `def Main(start any) (stop any) {
	:start -> :stop
}
`)

	idx, err := scanner.NewWithDefaults(commonlog.GetLoggerf("neva-lsp.unsaved_diagnostics_test"))
	if err != nil {
		t.Fatalf("create workspaceScanner: %v", err)
	}

	srv := &Server{
		workspacePath:    workspace,
		logger:           commonlog.GetLoggerf("neva-lsp.unsaved_diagnostics_server_test"),
		workspaceScanner: idx,
		indexMutex:       &sync.Mutex{},
		problemsMutex:    &sync.Mutex{},
		problemFiles:     make(map[string]struct{}),
		activeFileMutex:  &sync.Mutex{},
		openDocsMutex:    &sync.Mutex{},
		openDocs:         make(map[string]string),
	}

	var diagnostics []protocol.PublishDiagnosticsParams
	notify := func(method string, params any) {
		if method != protocol.ServerTextDocumentPublishDiagnostics {
			return
		}
		published, ok := params.(protocol.PublishDiagnosticsParams)
		if !ok {
			t.Fatalf("unexpected diagnostics payload type: %T", params)
		}
		diagnostics = append(diagnostics, published)
	}

	if err := srv.indexAndNotifyProblems(notify); err != nil {
		t.Fatalf("initial indexAndNotifyProblems: %v", err)
	}
	initialBuild, ok := srv.getBuild()
	if !ok {
		t.Fatal("expected valid workspace build before unsaved edit")
	}
	if _, err := srv.findFile(initialBuild, pathToURI(mainPath)); err != nil {
		t.Fatalf("initial build does not contain open file: %v", err)
	}

	srv.setOpenDocument(pathToURI(mainPath), "def Broken(start) (stop) {}\n")
	if err := srv.indexAndNotifyProblems(notify); err != nil {
		t.Fatalf("unsaved indexAndNotifyProblems: %v", err)
	}
	if len(diagnostics) != 1 || len(diagnostics[0].Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one compiler diagnostic", diagnostics)
	}
	if diagnostics[0].URI != pathToURI(mainPath) {
		t.Fatalf("diagnostic URI = %q, want %q", diagnostics[0].URI, pathToURI(mainPath))
	}
	if diagnostics[0].Diagnostics[0].Source == nil || *diagnostics[0].Diagnostics[0].Source != "compiler" {
		t.Fatalf("diagnostic source = %#v, want compiler", diagnostics[0].Diagnostics[0].Source)
	}
	retainedBuild, ok := srv.getBuild()
	if !ok {
		t.Fatal("expected to retain last valid build after unsaved compiler error")
	}
	if _, err := srv.findFile(retainedBuild, pathToURI(mainPath)); err != nil {
		t.Fatalf("retained build does not contain open file: %v", err)
	}

	diskText, err := os.ReadFile(mainPath)
	if err != nil {
		t.Fatalf("read workspace source: %v", err)
	}
	if string(diskText) != "def Main(start any) (stop any) {\n\t:start -> :stop\n}\n" {
		t.Fatalf("indexing modified workspace source: %q", diskText)
	}
}

func writeWorkspaceTestFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
}

func mapsKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}

	return keys
}
