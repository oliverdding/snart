package history

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStorePersistsOrderAndLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	s, err := Open(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"one", "two", "three", "four"} {
		if _, err := s.Add(Entry{SkillName: "Translate", Input: text, Result: "r:" + text}); err != nil {
			t.Fatal(err)
		}
	}
	list := s.List()
	if len(list) != 3 {
		t.Fatalf("len = %d, want 3", len(list))
	}
	if list[0].Input != "four" || list[2].Input != "two" {
		t.Fatalf("order/trim wrong: %+v", list)
	}
	for _, e := range list {
		if e.ID == "" || e.Time.IsZero() {
			t.Errorf("entry missing id/time: %+v", e)
		}
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("history file perms: %v %v", fi, err)
	}

	s2, err := Open(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.List(); len(got) != 3 || got[0].Input != "four" {
		t.Fatalf("reloaded store: %+v", got)
	}
	reloaded := s2.List()
	if err := s2.Delete(reloaded[1].ID); err != nil {
		t.Fatal(err)
	}
	if got := s2.List(); len(got) != 2 || got[0].Input != "four" || got[1].Input != "two" {
		t.Fatalf("after delete: %+v", got)
	}
	if err := s2.Clear(); err != nil {
		t.Fatal(err)
	}
	if len(s2.List()) != 0 {
		t.Fatal("clear left entries")
	}
	s3, err := Open(path, 3)
	if err != nil || len(s3.List()) != 0 {
		t.Fatalf("cleared history not persisted: %v %v", s3.List(), err)
	}
}

func TestSetLimitAndMemoryStore(t *testing.T) {
	s := NewMemory(5)
	for i := 0; i < 4; i++ {
		if _, err := s.Add(Entry{Input: string(rune('a' + i))}); err != nil {
			t.Fatal(err)
		}
	}
	s.SetLimit(2)
	if got := s.List(); len(got) != 2 || got[0].Input != "d" || got[1].Input != "c" {
		t.Fatalf("set limit: %+v", got)
	}
	// A corrupt file is kept as a backup and yields an empty usable store.
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	if err := os.WriteFile(path, []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	s4, err := Open(path, 10)
	if err == nil || s4 == nil || len(s4.List()) != 0 {
		t.Fatalf("corrupt open: s=%v err=%v", s4, err)
	}
	if _, statErr := os.Stat(path + ".bak"); statErr != nil {
		t.Errorf("missing backup: %v", statErr)
	}
	if _, err := s4.Add(Entry{Input: "ok"}); err != nil {
		t.Fatalf("usable after corrupt open: %v", err)
	}
}
