package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MiguelRodo/repos/v2/internal/parser"
)

// workspaceFolder represents a single entry in the VS Code workspace folders array.
type workspaceFolder struct {
	Path string `json:"path"`
}

// workspaceFile is the top-level VS Code .code-workspace JSON structure.
// Unknown keys are preserved via the extra map so round-trips don't lose data.
type workspaceFile struct {
	Folders []workspaceFolder      `json:"folders"`
	Extra   map[string]interface{} `json:"-"`
}

// MarshalJSON emits folders first, then any additional keys from Extra.
func (w workspaceFile) MarshalJSON() ([]byte, error) {
	m := make(map[string]interface{}, 1+len(w.Extra))
	for k, v := range w.Extra {
		m[k] = v
	}
	m["folders"] = w.Folders
	return json.Marshal(m)
}

// UnmarshalJSON reads a raw object, extracts "folders", and keeps everything
// else in Extra so we don't silently drop extension settings, etc.
func (w *workspaceFile) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if foldersRaw, ok := raw["folders"]; ok {
		if err := json.Unmarshal(foldersRaw, &w.Folders); err != nil {
			return err
		}
		delete(raw, "folders")
	}
	if len(raw) > 0 {
		w.Extra = make(map[string]interface{}, len(raw))
		for k, v := range raw {
			var val interface{}
			if err := json.Unmarshal(v, &val); err != nil {
				return err
			}
			w.Extra[k] = val
		}
	}
	return nil
}

// findWorkspaceFile returns the path to an existing .code-workspace file in dir.
// It checks for "entire-project.code-workspace" first (canonical), then
// "EntireProject.code-workspace" (legacy), then a single existing
// "*.code-workspace" file in dir. If none (or multiple custom files) exist, the
// canonical path is returned so the caller can create it.
func findWorkspaceFile(dir string) string {
	canonical := filepath.Join(dir, "entire-project.code-workspace")
	legacy := filepath.Join(dir, "EntireProject.code-workspace")
	if _, err := os.Stat(canonical); err == nil {
		return canonical
	}
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	if matches, err := filepath.Glob(filepath.Join(dir, "*.code-workspace")); err == nil && len(matches) == 1 {
		return matches[0]
	}
	return canonical
}

// resolveWorkspaceOutputFile resolves the target .code-workspace path from an
// explicit flag value, REPOS_WORKSPACE_FILE / REPOS_WORKSPACE environment
// variables, or auto-detection in cwd. If the resolved path is a directory,
// findWorkspaceFile is used inside that directory.
func resolveWorkspaceOutputFile(explicit, cwd string) string {
	candidate := strings.TrimSpace(explicit)
	if candidate == "" {
		candidate = strings.TrimSpace(os.Getenv("REPOS_WORKSPACE_FILE"))
	}
	if candidate == "" {
		candidate = strings.TrimSpace(os.Getenv("REPOS_WORKSPACE"))
	}
	if candidate == "" {
		return findWorkspaceFile(cwd)
	}
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return findWorkspaceFile(candidate)
	}
	if strings.HasSuffix(candidate, "/") || strings.HasSuffix(candidate, string(os.PathSeparator)) {
		return findWorkspaceFile(candidate)
	}
	return candidate
}

// readWorkspace reads and parses a .code-workspace file.
// If the file does not exist it returns an empty workspace (no error).
func readWorkspace(path string) (workspaceFile, error) {
	var ws workspaceFile
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ws, nil
		}
		return ws, fmt.Errorf("reading workspace file: %w", err)
	}
	if err := json.Unmarshal(data, &ws); err != nil {
		return ws, fmt.Errorf("parsing workspace file %s: %w", path, err)
	}
	return ws, nil
}

// writeWorkspace serialises ws to path with 2-space indentation.
func writeWorkspace(path string, ws workspaceFile) error {
	data, err := json.MarshalIndent(ws, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling workspace: %w", err)
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating directory for workspace file %s: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("writing workspace file %s: %w", path, err)
	}
	return nil
}

// runWorkspace dispatches workspace sub-commands.
func runWorkspace(args []string) error {
	if len(args) > 0 && args[0] == "add" {
		return runWorkspaceAdd(args[1:])
	}
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		workspaceUsage()
		return nil
	}
	return runWorkspaceGenerate(args)
}

func runWorkspaceGenerate(args []string) error {
	// Pre-process --debug-file to support the optional-value form.
	processedArgs, autoDebugPath, err := preProcessDebugFileFlag(args)
	if err != nil {
		return err
	}
	if autoDebugPath != "" {
		fmt.Fprintf(os.Stderr, "Debug output will be written to: %s\n", autoDebugPath)
	}

	fs := flag.NewFlagSet("workspace", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	reposFile := fs.String("file", "", "path to repos list file or directory (default: $REPOS_LIST or repos.list)")
	fs.StringVar(reposFile, "f", "", "path to repos list file or directory")
	outputFile := fs.String("output", "", "path to .code-workspace file or directory (default: auto-detect in current directory)")
	fs.StringVar(outputFile, "o", "", "path to .code-workspace file or directory")
	fs.StringVar(outputFile, "workspace", "", "alias for --output")
	debug := fs.Bool("debug", false, "enable debug output")
	debugFile := fs.String("debug-file", "", "write debug output to file (auto-generate temp if no path given)")
	help := fs.Bool("help", false, "show help")
	fs.BoolVar(help, "h", false, "show help")
	if err := fs.Parse(processedArgs); err != nil {
		return err
	}
	if *help {
		workspaceUsage()
		return nil
	}
	if fs.NArg() != 0 {
		workspaceUsage()
		return errors.New("workspace takes no positional arguments")
	}

	// A non-empty --debug-file implies --debug.
	if *debugFile != "" {
		*debug = true
	}

	debugWriter, closeDebug, err := openDebugWriter(*debugFile)
	if err != nil {
		return err
	}
	defer closeDebug()

	dbg := func(format string, a ...any) {
		if !*debug {
			return
		}
		w := debugWriter
		if w == nil {
			w = os.Stderr
		}
		fmt.Fprintf(w, "[DEBUG workspace-go] "+format+"\n", a...)
	}

	listPath := resolveReposListFile(*reposFile)
	dbg("using repos list: %s", listPath)
	file, err := os.Open(listPath)
	if err != nil {
		return err
	}
	defer file.Close()

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}
	base := filepath.Base(cwd)
	dbg("cwd=%s", cwd)
	instructions, err := parser.ParseList(file, parser.Options{
		InitialFallbackRemote: base,
		InitialBaseDir:        base,
	})
	if err != nil {
		return err
	}

	wsPath := resolveWorkspaceOutputFile(*outputFile, cwd)
	wsAbs, err := filepath.Abs(wsPath)
	if err != nil {
		wsAbs = wsPath
	}
	wsDir := filepath.Dir(wsAbs)
	relFolder := func(target string) string {
		absTarget := target
		if !filepath.IsAbs(absTarget) {
			absTarget = filepath.Join(cwd, target)
		}
		if rel, rerr := filepath.Rel(wsDir, absTarget); rerr == nil {
			return filepath.ToSlash(rel)
		}
		return filepath.ToSlash(target)
	}

	folders := []workspaceFolder{{Path: relFolder(".")}}
	for _, ins := range instructions {
		folderPath := relFolder(ins.TargetDir)
		dbg("adding folder: %s", folderPath)
		folders = append(folders, workspaceFolder{Path: folderPath})
	}

	dbg("workspace file: %s", wsPath)
	ws, err := readWorkspace(wsPath)
	if err != nil {
		return err
	}
	ws.Folders = folders
	if err := writeWorkspace(wsPath, ws); err != nil {
		return err
	}
	fmt.Printf("Updated '%s'.\n", wsPath)
	return nil
}

// runWorkspaceAdd implements `repos workspace add <path> [--file <workspace>]`.
func runWorkspaceAdd(args []string) error {
	fs := flag.NewFlagSet("workspace add", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	workspaceFlag := fs.String("file", "", "path to .code-workspace file (default: auto-detect in current directory)")
	fs.StringVar(workspaceFlag, "f", "", "path to .code-workspace file")
	help := fs.Bool("help", false, "show help")
	fs.BoolVar(help, "h", false, "show help")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if *help {
		workspaceAddUsage()
		return nil
	}

	remaining := fs.Args()
	if len(remaining) != 1 {
		workspaceAddUsage()
		return errors.New("exactly one path argument is required")
	}
	addPath := remaining[0]

	// Determine workspace file location.
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("getting working directory: %w", err)
	}
	wsPath := resolveWorkspaceOutputFile(*workspaceFlag, cwd)

	ws, err := readWorkspace(wsPath)
	if err != nil {
		return err
	}

	// Check for duplicates.
	for _, f := range ws.Folders {
		if f.Path == addPath {
			fmt.Printf("Path '%s' is already present in %s\n", addPath, wsPath)
			return nil
		}
	}

	ws.Folders = append(ws.Folders, workspaceFolder{Path: addPath})

	if err := writeWorkspace(wsPath, ws); err != nil {
		return err
	}
	fmt.Printf("Added '%s' to %s\n", addPath, wsPath)
	return nil
}

func workspaceUsage() {
	fmt.Print(`Usage: repos workspace [options]

Generate or refresh the VS Code workspace file from repos.list.

Options:
  -f, --file <file|dir>         Path to repository list file or directory
                                (default: $REPOS_LIST, repos.list, repos-to-clone.list, or .repos.list)
  -o, --output, --workspace <file|dir>
                                Path to .code-workspace file or directory to write
                                (default: $REPOS_WORKSPACE_FILE, $REPOS_WORKSPACE,
                                entire-project.code-workspace, EntireProject.code-workspace,
                                or a single *.code-workspace file in current directory)
  --debug                       Enable debug output to stderr.
  --debug-file [file]           Enable debug output to file (auto-generate temp if no path given).
  -h, --help                    Show this help message.

Legacy subcommand:
  repos workspace add <path> [--file <workspace-file>]
`)
}

func workspaceAddUsage() {
	fmt.Print(`Usage: repos workspace add <path> [--file <workspace-file>]

Arguments:
  <path>   Folder path to add to the workspace (e.g. "../my-repo")

Options:
  -f, --file <file>   Path to the .code-workspace file.
                      Defaults to 'entire-project.code-workspace' (or
                      'EntireProject.code-workspace') in the current directory,
                      creating it if it does not exist.
  -h, --help          Show this help message.
`)
}
