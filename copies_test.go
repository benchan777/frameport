package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyDestination(t *testing.T) {
	old, pref, dir, phoneCheck := cam, preference, folder, verifyMobile
	defer func() { cam, preference, folder, verifyMobile = old, pref, dir, phoneCheck }()
	preference = filepath.Join(t.TempDir(), "prefs")
	folder = t.TempDir()
	verifyMobile = nil
	cam = &camera{name: "X-E5", ids: []uint32{10, 11}}
	stamp := "20261215T100012"
	raw := cam.identify(10, "A.RAF", libraryInfo("A.RAF", stamp, 4096))
	jpeg := cam.identify(11, "A.JPG", libraryInfo("A.JPG", stamp, 5))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(cam.historyPath(), []byte(jpeg.key+"\n"), 0600))
	q := request{Action: "localCopies", Indices: []int{0, 1}, Version: version}
	check := func(r, j string) {
		t.Helper()
		v, e := localCopies(q)
		must(e)
		if v[0] != r || v[1] != j {
			t.Fatalf("got %v, want %q %q", v, r, j)
		}
	}
	check("", "")
	sub, e := datedFolder(folder, raw.Day)
	must(e)
	j := filepath.Join(sub, "A.JPG")
	must(os.WriteFile(j, []byte("short"), 0600))
	check("", j)
	if !cam.recordCopy(raw.key, "A (1).RAF", 7, folderKey(folder)) {
		t.Fatal("tracking failed")
	}
	cam.importHistory = nil
	r := filepath.Join(folder, "A (1).RAF")
	must(os.WriteFile(r, []byte("1234567"), 0600))
	check(r, j)
	other := t.TempDir()
	original := folder
	folder = other
	must(os.WriteFile(filepath.Join(folder, filepath.Base(r)), []byte("1234567"), 0600))
	check("", "")
	folder = original
	check(r, j)
	must(os.Remove(j))
	check(r, "")
	outside := filepath.Join(other, "moved.RAF")
	must(os.Rename(r, outside))
	check("", "")
	must(os.Symlink(outside, r))
	check("", "")
	must(os.Remove(r))
	must(os.WriteFile(r, []byte("short"), 0600))
	check("", "")
	must(os.Rename(outside, r))
	check(r, "")
	folder = filepath.Join(other, "missing")
	check("", "")
	folder = original
	verifyMobile = func(items []savedCopy) (map[int]string, error) {
		if len(items) != 2 || items[0].Index != 0 || items[0].Name != "A (1).RAF" || items[0].Size != 7 || items[1].Day != "2026-12-15" || items[1].Size != 5 {
			t.Fatalf("bad candidates: %v", items)
		}
		return map[int]string{1: "verified"}, nil
	}
	check("", "verified")
	verifyMobile = nil
	if _, e := localCopies(request{Version: version + 1}); e == nil {
		t.Fatal("stale session")
	}
	_, e = action(request{Action: "clearHistory"})
	must(e)
	check("", "")
	cam.importHistory = nil
	check("", "")
	_, e = os.Stat(r)
	must(e)
}
