// Package editing — checkpoint management for undo/restore.
package editing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Checkpoint records a point-in-time snapshot of files before edits.
type Checkpoint struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	Timestamp time.Time         `json:"timestamp"`
	Files     map[string]string `json:"files"` // path → content
}

// CheckpointManager manages checkpoint creation and restoration.
type CheckpointManager struct {
	dir string
}

// NewCheckpointManager creates a manager that stores checkpoints under dir.
func NewCheckpointManager(dir string) *CheckpointManager {
	return &CheckpointManager{dir: dir}
}

// Create saves a snapshot of the given file paths.
func (cm *CheckpointManager) Create(label string, paths []string) (*Checkpoint, error) {
	if err := os.MkdirAll(cm.dir, 0o755); err != nil {
		return nil, err
	}
	cp := &Checkpoint{
		ID:        fmt.Sprintf("%d", time.Now().UnixNano()),
		Label:     label,
		Timestamp: time.Now(),
		Files:     make(map[string]string),
	}
	for _, p := range paths {
		content, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				cp.Files[p] = "" // file will be created; empty means "did not exist"
				continue
			}
			return nil, fmt.Errorf("checkpoint: read %s: %w", p, err)
		}
		cp.Files[p] = string(content)
	}
	data, err := json.Marshal(cp)
	if err != nil {
		return nil, err
	}
	cpPath := filepath.Join(cm.dir, cp.ID+".json")
	if err := os.WriteFile(cpPath, data, 0o600); err != nil {
		return nil, err
	}
	return cp, nil
}

// Restore applies a checkpoint, reverting files to their saved state.
func (cm *CheckpointManager) Restore(id string) error {
	cp, err := cm.Load(id)
	if err != nil {
		return err
	}
	for path, content := range cp.Files {
		if content == "" {
			// File did not exist at checkpoint time — remove it if it now exists.
			os.Remove(path)
			continue
		}
		if err := atomicWrite(path, content); err != nil {
			return fmt.Errorf("checkpoint: restore %s: %w", path, err)
		}
	}
	return nil
}

// Load reads a checkpoint by ID.
func (cm *CheckpointManager) Load(id string) (*Checkpoint, error) {
	data, err := os.ReadFile(filepath.Join(cm.dir, id+".json"))
	if err != nil {
		return nil, fmt.Errorf("checkpoint: not found: %s", id)
	}
	var cp Checkpoint
	if err := json.Unmarshal(data, &cp); err != nil {
		return nil, err
	}
	return &cp, nil
}

// List returns all checkpoints sorted by timestamp (newest first).
func (cm *CheckpointManager) List() ([]*Checkpoint, error) {
	entries, err := os.ReadDir(cm.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var cps []*Checkpoint
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		id := e.Name()[:len(e.Name())-5]
		cp, err := cm.Load(id)
		if err != nil {
			continue
		}
		cps = append(cps, cp)
	}
	sort.Slice(cps, func(i, j int) bool {
		return cps[i].Timestamp.After(cps[j].Timestamp)
	})
	return cps, nil
}

// Latest returns the most recent checkpoint, or nil if none exist.
func (cm *CheckpointManager) Latest() (*Checkpoint, error) {
	cps, err := cm.List()
	if err != nil || len(cps) == 0 {
		return nil, err
	}
	return cps[0], nil
}
