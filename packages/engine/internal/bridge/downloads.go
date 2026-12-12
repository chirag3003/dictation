package bridge

import (
	"context"
	"time"
)

// ModelProgress is the models.progress Hub event (`HubEvent` in
// contract.ts). A download is under way while Done < Total with no Error;
// it has finished when Done reaches Total, and failed when Error is set.
type ModelProgress struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Error string `json:"error,omitempty"`
}

// downloadState is one model's download as the lists report it.
type downloadState struct {
	ID          string
	Downloading bool
	Done, Total int64
	Error       string
}

// downloads reads the download state of every Speech and Cleanup model.
func downloads(m ModelsAPI) ([]downloadState, error) {
	speech, err := m.Models()
	if err != nil {
		return nil, err
	}
	cleanup, err := m.CleanupModels()
	if err != nil {
		return nil, err
	}
	var out []downloadState
	for _, x := range speech {
		out = append(out, downloadState{x.ID, x.Downloading, x.Done, x.Total, x.Error})
	}
	for _, x := range cleanup {
		out = append(out, downloadState{x.ID, x.Downloading, x.Done, x.Total, x.Error})
	}
	return out, nil
}

// WatchDownloads polls the models' download state every interval (the
// Wails Hub polls about every 700 ms) and emits models.progress for each
// download under way, and once more when it finishes or fails, so the
// Hub's page needs no polling of its own. It returns when ctx is done.
func (s *Server) WatchDownloads(ctx context.Context, interval time.Duration) {
	if s.models == nil {
		return
	}
	running := map[string]bool{}
	failed := map[string]string{}
	for {
		states, err := s.models()
		if err != nil {
			s.log.Printf("polling downloads: %v", err)
		}
		for _, d := range states {
			ev := ModelProgress{Type: "models.progress", ID: d.ID, Done: d.Done, Total: d.Total}
			switch {
			case d.Downloading:
				running[d.ID] = true
				delete(failed, d.ID)
				s.Emit(ev)
			case running[d.ID] || (d.Error != "" && failed[d.ID] != d.Error):
				// It just stopped (or failed before a poll saw it run).
				delete(running, d.ID)
				if d.Error != "" {
					failed[d.ID] = d.Error
					ev.Error = d.Error
				} else {
					ev.Done = ev.Total
				}
				s.Emit(ev)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}
