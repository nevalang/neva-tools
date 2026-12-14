package lsp

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/nevalang/neva/pkg"
	"github.com/nevalang/neva/pkg/scanner"
	"github.com/tliron/commonlog"
	"github.com/tliron/glsp"
	protocol "github.com/tliron/glsp/protocol_3_16"
)

type Handler struct {
	*protocol.Handler

	GetProgramView   func(glspCtx *glsp.Context, params GetProgramViewRequest) (any, error)
	GetFileView      func(glspCtx *glsp.Context, params GetFileViewRequest) (any, error)
	ResolveEntityRef func(glspCtx *glsp.Context, params ResolveEntityRefRequest) (any, error)
	SearchEntities   func(glspCtx *glsp.Context, params SearchEntitiesRequest) (any, error)
}

func (h Handler) Handle(glspCtx *glsp.Context) (response any, validMethod bool, validParams bool, err error) {
	if !h.IsInitialized() && (glspCtx.Method != protocol.MethodInitialize) {
		return nil, true, true, errors.New("server not initialized")
	}

	switch glspCtx.Method {
	case methodGetProgramView:
		var params GetProgramViewRequest
		if len(glspCtx.Params) != 0 {
			if err := json.Unmarshal(glspCtx.Params, &params); err != nil {
				return nil, true, false, err
			}
		}
		resp, err := h.GetProgramView(glspCtx, params)
		if err != nil {
			return nil, true, true, err
		}
		return resp, true, true, nil
	case methodGetFileView:
		var params GetFileViewRequest
		if err := json.Unmarshal(glspCtx.Params, &params); err != nil {
			return nil, true, false, err
		}
		resp, err := h.GetFileView(glspCtx, params)
		if err != nil {
			return nil, true, true, err
		}
		return resp, true, true, nil
	case methodResolveEntityRef:
		var params ResolveEntityRefRequest
		if err := json.Unmarshal(glspCtx.Params, &params); err != nil {
			return nil, true, false, err
		}
		resp, err := h.ResolveEntityRef(glspCtx, params)
		if err != nil {
			return nil, true, true, err
		}
		return resp, true, true, nil
	case methodSearchEntities:
		var params SearchEntitiesRequest
		if len(glspCtx.Params) != 0 {
			if err := json.Unmarshal(glspCtx.Params, &params); err != nil {
				return nil, true, false, err
			}
		}
		resp, err := h.SearchEntities(glspCtx, params)
		if err != nil {
			return nil, true, true, err
		}
		return resp, true, true, nil
	}

	return h.Handler.Handle(glspCtx)
}

//nolint:funlen
func BuildHandler(logger commonlog.Logger, serverName string, workspaceScanner scanner.WorkspaceScanner) *Handler {
	h := &Handler{
		Handler: &protocol.Handler{},
	}

	s := Server{
		handler:          h,
		logger:           logger,
		name:             serverName,
		version:          pkg.Version,
		workspaceScanner: workspaceScanner,
		indexMutex:       &sync.Mutex{},
		index:            nil,
		problemsMutex:    &sync.Mutex{},
		problemFiles:     make(map[string]struct{}),
		activeFile:       "",
		activeFileMutex:  &sync.Mutex{},
		openDocsMutex:    &sync.Mutex{},
		openDocs:         make(map[string]string),
	}

	h.GetProgramView = s.GetProgramView
	h.GetFileView = s.GetFileView
	h.ResolveEntityRef = s.ResolveEntityRef
	h.SearchEntities = s.SearchEntities

	// Basic
	h.CancelRequest = func(_ *glsp.Context, params *protocol.CancelParams) error {
		return nil
	}
	h.Progress = func(_ *glsp.Context, params *protocol.ProgressParams) error {
		return nil
	}

	// Lifetime
	h.Initialize = s.Initialize
	h.Initialized = s.Initialized
	h.Shutdown = s.Shutdown
	h.Exit = s.Exit
	h.LogTrace = func(context *glsp.Context, params *protocol.LogTraceParams) error {
		return nil
	}
	h.SetTrace = s.SetTrace

	// Rest...
	h.WindowWorkDoneProgressCancel = func(context *glsp.Context, params *protocol.WorkDoneProgressCancelParams) error {
		return nil
	}

	h.WorkspaceDidChangeWorkspaceFolders = func(context *glsp.Context, params *protocol.DidChangeWorkspaceFoldersParams) error {
		return nil
	}
	h.WorkspaceDidChangeConfiguration = func(context *glsp.Context, params *protocol.DidChangeConfigurationParams) error {
		return nil
	}
	h.WorkspaceDidChangeWatchedFiles = func(context *glsp.Context, params *protocol.DidChangeWatchedFilesParams) error {
		return nil
	}
	h.WorkspaceSymbol = func(context *glsp.Context, params *protocol.WorkspaceSymbolParams) ([]protocol.SymbolInformation, error) {
		return []protocol.SymbolInformation{}, nil
	}
	h.WorkspaceExecuteCommand = func(context *glsp.Context, params *protocol.ExecuteCommandParams) (any, error) {
		return map[string]any{}, nil
	}
	h.WorkspaceWillCreateFiles = func(context *glsp.Context, params *protocol.CreateFilesParams) (*protocol.WorkspaceEdit, error) {
		return &protocol.WorkspaceEdit{}, nil
	}
	h.WorkspaceDidCreateFiles = func(context *glsp.Context, params *protocol.CreateFilesParams) error {
		return nil
	}
	h.WorkspaceWillRenameFiles = func(context *glsp.Context, params *protocol.RenameFilesParams) (*protocol.WorkspaceEdit, error) {
		return &protocol.WorkspaceEdit{}, nil
	}
	h.WorkspaceDidRenameFiles = func(context *glsp.Context, params *protocol.RenameFilesParams) error {
		return nil
	}
	h.WorkspaceWillDeleteFiles = func(context *glsp.Context, params *protocol.DeleteFilesParams) (*protocol.WorkspaceEdit, error) {
		return &protocol.WorkspaceEdit{}, nil
	}
	h.WorkspaceDidDeleteFiles = func(context *glsp.Context, params *protocol.DeleteFilesParams) error {
		return nil
	}
	h.WorkspaceSemanticTokensRefresh = func(context *glsp.Context) error {
		return nil
	}

	h.TextDocumentDidOpen = s.TextDocumentDidOpen
	h.TextDocumentDidChange = s.TextDocumentDidChange
	h.TextDocumentWillSave = func(context *glsp.Context, params *protocol.WillSaveTextDocumentParams) error {
		return nil
	}
	h.TextDocumentWillSaveWaitUntil = func(context *glsp.Context, params *protocol.WillSaveTextDocumentParams) ([]protocol.TextEdit, error) {
		return []protocol.TextEdit{}, nil
	}
	h.TextDocumentDidSave = s.TextDocumentDidSave
	h.TextDocumentDidClose = s.TextDocumentDidClose

	// Register supported text-document language features.
	h.TextDocumentCompletion = s.TextDocumentCompletion
	h.CompletionItemResolve = nil
	h.TextDocumentHover = s.TextDocumentHover
	h.TextDocumentSignatureHelp = nil
	h.TextDocumentDeclaration = nil
	h.TextDocumentDefinition = s.TextDocumentDefinition
	h.TextDocumentTypeDefinition = nil
	h.TextDocumentImplementation = s.TextDocumentImplementation
	h.TextDocumentReferences = s.TextDocumentReferences
	h.TextDocumentDocumentHighlight = nil
	h.TextDocumentDocumentSymbol = s.TextDocumentDocumentSymbol
	h.TextDocumentCodeAction = nil
	h.CodeActionResolve = nil
	h.TextDocumentCodeLens = s.TextDocumentCodeLens
	h.CodeLensResolve = s.CodeLensResolve
	h.TextDocumentDocumentLink = nil
	h.DocumentLinkResolve = nil
	h.TextDocumentColor = nil
	h.TextDocumentColorPresentation = nil
	h.TextDocumentFormatting = s.TextDocumentFormatting
	h.TextDocumentRangeFormatting = nil
	h.TextDocumentOnTypeFormatting = nil
	h.TextDocumentRename = s.TextDocumentRename
	h.TextDocumentPrepareRename = s.TextDocumentPrepareRename
	h.TextDocumentFoldingRange = nil
	h.TextDocumentSelectionRange = nil
	h.TextDocumentPrepareCallHierarchy = nil
	h.CallHierarchyIncomingCalls = nil
	h.CallHierarchyOutgoingCalls = nil
	h.TextDocumentSemanticTokensFull = nil
	h.TextDocumentSemanticTokensFull = s.TextDocumentSemanticTokensFull
	h.TextDocumentSemanticTokensFullDelta = nil
	h.TextDocumentSemanticTokensRange = nil
	h.TextDocumentLinkedEditingRange = nil
	h.TextDocumentMoniker = nil

	return h
}
