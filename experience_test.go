package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestExperiencePersistsOnboardingAndUpdateReminder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "app-state.json")
	s := &experienceStore{path: path}
	state, err := s.load()
	if err != nil || state.OnboardingShown {
		t.Fatalf("first launch state=%+v err=%v", state, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	var wg sync.WaitGroup
	for _, change := range []func(*experienceState){
		func(s *experienceState) { s.OnboardingShown = true },
		func(s *experienceState) { s.LastUpdateCheck = now; s.LatestVersion = "v0.3.0" },
		func(s *experienceState) { s.NotifiedVersion = "v0.3.0" },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.update(change); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	reopened := &experienceStore{path: path}
	state, err = reopened.load()
	if err != nil {
		t.Fatal(err)
	}
	if !state.OnboardingShown || !state.LastUpdateCheck.Equal(now) || state.LatestVersion != "v0.3.0" || state.NotifiedVersion != "v0.3.0" {
		t.Fatalf("state did not survive restart: %+v", state)
	}
}

func TestOldConfigEnablesUpdateChecksAndOptOutPersists(t *testing.T) {
	s := &configStore{path: filepath.Join(t.TempDir(), "config.json")}
	if err := os.WriteFile(s.path, []byte(`{"slot_width":12}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.load()
	if err != nil || !cfg.CheckUpdates {
		t.Fatalf("existing config=%+v err=%v", cfg, err)
	}
	cfg.CheckUpdates = false
	if err := s.save(cfg); err != nil {
		t.Fatal(err)
	}
	cfg, err = s.load()
	if err != nil || cfg.CheckUpdates {
		t.Fatalf("opt-out not preserved: %+v, %v", cfg, err)
	}
}
