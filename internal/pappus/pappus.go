// Package pappus reads and writes .pappus files: everything needed to replay one failing run (CP19, ADR 0028).
package pappus

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"

	"github.com/ru-dr/diaspore/internal/config"
	"github.com/ru-dr/diaspore/internal/protocol"
	"github.com/ru-dr/diaspore/internal/run"
)

// Version is the only .pappus format this Diaspore reads and writes.
const Version = 1

// File is one .pappus file. It holds no wall-clock time, so the same failure always gives the same bytes.
type File struct {
	Pappus    int            `json:"pappus"`
	Diaspore  string         `json:"diaspore"`   // the version that found the failure
	Protocol  int            `json:"protocol"`   // the floret protocol version
	Seed      uint64         `json:"seed"`       // master seed
	Dir       string         `json:"dir"`        // the config's folder, relative to where the sweep ran; floret commands start there
	Config    *config.Config `json:"config"`     // the full resolved config
	Programs  []Program      `json:"programs"`   // every file the floret command names, with its hash
	TraceHash string         `json:"trace_hash"` // sha256 of the trace, as trace.Writer.Sum gives it
	Failure   Failure        `json:"failure"`
}

// Program is one file the floret command names: the program itself, and any argument that is a file, such as ring.js.
type Program struct {
	Path   string `json:"path"`   // as written in the config
	SHA256 string `json:"sha256"` // hex
}

// Failure says what went wrong. Checker is the checker's name, or "run" when the run itself failed,
// such as a floret that crashed on its own, hung, or broke the protocol.
type Failure struct {
	Checker string `json:"checker"`
	Time    uint64 `json:"time"` // virtual microseconds: when the violating get ended, or when the run stopped
	Reason  string `json:"reason"`
	Count   int    `json:"count,omitempty"` // how many violations the checker found; the reason describes the first
}

// CheckerRun is Failure.Checker for a run that failed before its checkers could run.
const CheckerRun = "run"

// Describe turns a finished run into a Failure, and reports false when the run passed.
func Describe(res run.Result, runErr error) (Failure, bool) {
	if runErr != nil {
		return Failure{Checker: CheckerRun, Time: uint64(res.Sim.Time), Reason: runErr.Error()}, true
	}
	for _, c := range res.Checks {
		if c.Passed() {
			continue
		}
		v := c.Violations[0]
		return Failure{Checker: c.Checker, Time: uint64(v.Get.End), Reason: v.String(), Count: len(c.Violations)}, true
	}
	return Failure{}, false
}

// New builds the .pappus for seed s of cfg. wd is the folder the sweep runs in; Dir is stored relative to it,
// so a replay from the same place in another checkout finds the same programs.
func New(diaspore string, cfg *config.Config, s uint64, wd string, traceHash string, f Failure) (*File, error) {
	progs, err := Programs(cfg)
	if err != nil {
		return nil, err
	}
	dir := cfg.Dir
	if rel, err := filepath.Rel(wd, cfg.Dir); err == nil {
		dir = filepath.ToSlash(rel)
	}
	return &File{
		Pappus: Version, Diaspore: diaspore, Protocol: protocol.Version, Seed: s, Dir: dir,
		Config: cfg, Programs: progs, TraceHash: traceHash, Failure: f,
	}, nil
}

// Programs hashes every file the floret command names: the program, found as the OS would find it, and every
// argument that names a regular file under the config's folder. The list is sorted by path.
func Programs(cfg *config.Config) ([]Program, error) {
	if len(cfg.Nodes.Command) == 0 {
		return nil, errors.New("pappus: the config has no floret command")
	}
	argv := cfg.Argv()
	prog, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, fmt.Errorf("pappus: floret program %q: %w", cfg.Nodes.Command[0], err)
	}
	sum, err := hashFile(prog)
	if err != nil {
		return nil, err
	}
	out := []Program{{Path: cfg.Nodes.Command[0], SHA256: sum}}
	for _, arg := range cfg.Nodes.Command[1:] {
		path := arg
		if !filepath.IsAbs(path) {
			path = filepath.Join(cfg.Dir, arg)
		}
		if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
			continue
		}
		sum, err := hashFile(path)
		if err != nil {
			return nil, err
		}
		out = append(out, Program{Path: arg, SHA256: sum})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("pappus: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("pappus: %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Changed compares the programs a .pappus recorded with the ones cfg names now, and returns one line per difference.
func (p *File) Changed(now []Program) []string {
	was := map[string]string{}
	for _, pr := range p.Programs {
		was[pr.Path] = pr.SHA256
	}
	var out []string
	seen := map[string]bool{}
	for _, pr := range now {
		seen[pr.Path] = true
		old, ok := was[pr.Path]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("%s was not in the .pappus", pr.Path))
		case old != pr.SHA256:
			out = append(out, fmt.Sprintf("%s changed: sha256 %s, the .pappus has %s", pr.Path, short(pr.SHA256), short(old)))
		}
	}
	for _, pr := range p.Programs {
		if !seen[pr.Path] {
			out = append(out, fmt.Sprintf("%s is in the .pappus but not found now", pr.Path))
		}
	}
	return out
}

func short(sum string) string {
	if len(sum) > 12 {
		return sum[:12]
	}
	return sum
}

// Encode writes p as indented JSON with a final newline.
func (p *File) Encode() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Write writes p to path, creating its folder.
func (p *File) Write(path string) error {
	data, err := p.Encode()
	if err != nil {
		return fmt.Errorf("pappus: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("pappus: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("pappus: %w", err)
	}
	return nil
}

// Decode reads a .pappus. It refuses another format version and a file with fields it does not know,
// so a newer file is never replayed as something else.
func Decode(data []byte) (*File, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p File
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("pappus: %w", err)
	}
	if p.Pappus != Version {
		return nil, fmt.Errorf("pappus: format version %d, this Diaspore reads only version %d", p.Pappus, Version)
	}
	if p.Config == nil {
		return nil, errors.New("pappus: no config")
	}
	if p.Config.Version != config.Version {
		return nil, fmt.Errorf("pappus: config version %d, this Diaspore reads only version %d", p.Config.Version, config.Version)
	}
	if len(p.Config.Nodes.Command) == 0 || p.Config.Nodes.Count < 1 {
		return nil, errors.New("pappus: the config has no nodes")
	}
	if p.TraceHash == "" {
		return nil, errors.New("pappus: no trace hash")
	}
	return &p, nil
}

// Read reads the .pappus at path.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("pappus: %w", err)
	}
	return Decode(data)
}

// Resolve gives the config ready to run: its Dir is dir when set, or else p.Dir taken from the working directory wd.
func (p *File) Resolve(wd, dir string) (*config.Config, error) {
	if dir == "" {
		dir = filepath.FromSlash(p.Dir)
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(wd, dir)
	}
	cfg := *p.Config
	cfg.Dir = filepath.Clean(dir)
	return &cfg, nil
}

// Name is the file name a sweep gives the .pappus for seed s.
func Name(s uint64) string {
	return fmt.Sprintf("seed-%d.pappus", s)
}
