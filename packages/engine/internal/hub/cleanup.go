package hub

import (
	"errors"
	"fmt"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/models"
)

// CleanupModel is a Cleanup LLM as the Settings screen's model picker sees
// it.
type CleanupModel struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	VRAM        int64  `json:"vram"`       // estimated GPU memory
	Speed       string `json:"speed"`      // fastest, fast, moderate or slow
	OverBudget  bool   `json:"overBudget"` // needs more VRAM than the Cleanup budget
	Installed   bool   `json:"installed"`
	Selected    bool   `json:"selected"` // the configured cleanup_model
	Downloading bool   `json:"downloading"`
	Done        int64  `json:"done"`
	Total       int64  `json:"total"`
	Error       string `json:"error"`
}

// speed is a rough label for a Cleanup LLM's latency, which grows with its
// size; the catalogue's VRAM estimate stands in for size.
func speed(m models.Model) string {
	switch {
	case m.VRAM <= 1200<<20:
		return "fastest"
	case m.VRAM <= 2000<<20:
		return "fast"
	case m.VRAM <= models.CleanupVRAMBudget:
		return "moderate"
	}
	return "slow"
}

// CleanupModels lists the Cleanup LLMs, smallest first, with their install
// and download state.
func (s *Settings) CleanupModels() ([]CleanupModel, error) {
	c, err := config.Load(s.path)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []CleanupModel
	for _, m := range models.CleanupModels() {
		cm := CleanupModel{
			ID: m.ID, Name: m.Name, Size: m.Size, VRAM: m.VRAM, Speed: speed(m),
			OverBudget: m.VRAM > models.CleanupVRAMBudget, Installed: s.store.Installed(m),
			Selected: m.ID == c.CleanupModel,
		}
		if d := s.downloads[m.ID]; d != nil {
			cm.Downloading, cm.Done, cm.Total, cm.Error = d.running, d.done, d.total, d.err
		}
		out = append(out, cm)
	}
	return out, nil
}

func cleanupLLM(id string) (models.Model, error) {
	m, ok := models.Lookup(id)
	if !ok || m.Kind != models.KindCleanupLLM {
		return models.Model{}, fmt.Errorf("unknown Cleanup model %q", id)
	}
	return m, nil
}

// DownloadCleanup starts downloading a Cleanup LLM; CleanupModels reports
// the progress.
func (s *Settings) DownloadCleanup(id string) error {
	m, err := cleanupLLM(id)
	if err != nil {
		return err
	}
	return s.download(m)
}

// UseCleanup selects the Cleanup LLM; a running service switches to it.
func (s *Settings) UseCleanup(id string) error {
	m, err := cleanupLLM(id)
	if err != nil {
		return err
	}
	if !s.store.Installed(m) {
		return fmt.Errorf("%s is not downloaded", id)
	}
	if err := config.Set(s.path, "cleanup_model", id); err != nil {
		return err
	}
	_, err = s.reload()
	return err
}

// DeleteCleanup removes a downloaded Cleanup LLM, freeing its disk space.
// The one in use while Cleanup is on is kept.
func (s *Settings) DeleteCleanup(id string) error {
	m, err := cleanupLLM(id)
	if err != nil {
		return err
	}
	c, err := config.Load(s.path)
	if err != nil {
		return err
	}
	if c.CleanupLLM && c.CleanupModel == id {
		return errors.New("this Cleanup model is in use; turn Cleanup off or select another one first")
	}
	s.mu.Lock()
	busy := s.downloads[id] != nil && s.downloads[id].running
	s.mu.Unlock()
	if busy {
		return fmt.Errorf("%s is downloading", id)
	}
	return s.store.Remove(m)
}
