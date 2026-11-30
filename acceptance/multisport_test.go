package acceptance_test

import (
	"archive/zip"
	"bytes"
	"strconv"
	"strings"
	"testing"
)

const triathlon = 10000

type zipEntry struct {
	name    string
	content []byte
}

func zipOf(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSyncOnceDeliversEveryLegOfAMultiSportZIPAsItsOwnFile(t *testing.T) {
	w := newWorld(t, 1, 1)
	id := labelID(0)
	legs := [][]byte{goldenFIT(t, "coros-outdoor-run.fit"), goldenFIT(t, "coros-strength.fit"), goldenFIT(t, "coros-indoor-run.fit")}
	served := zipOf(t,
		zipEntry{id + "_0.fit", legs[0]},
		zipEntry{id + "_1.fit", legs[1]},
		zipEntry{id + "_2.fit", legs[2]},
	)
	a := w.addActivity(id, 1, withContent(served), withName("Sprint triathlon"), withSportType(triathlon))
	w.mustRun("login")

	r := w.mustRun("sync-once")

	files := w.watchFiles()
	if len(files) != len(legs) {
		t.Fatalf("expected %d delivered files, got %v", len(legs), keys(files))
	}
	var names []string
	for i, leg := range legs {
		name := "coros_" + a.LabelID + "_" + strconv.Itoa(i+1) + ".fit"
		names = append(names, name)
		delivered, ok := files[name]
		if !ok {
			t.Fatalf("leg %d not delivered as %s, got %v", i, name, keys(files))
		}
		if got := wktNames(strictDecode(t, delivered)); len(got) != 1 || got[0] != "Sprint triathlon" {
			t.Errorf("%s wkt_name = %q, want [\"Sprint triathlon\"]", name, got)
		}
		headerSize := int(leg[0])
		if !bytes.Equal(delivered[headerSize:len(leg)-2], leg[headerSize:len(leg)-2]) {
			t.Errorf("%s changed the records COROS served", name)
		}
	}
	e := w.ledger().Activities[a.LabelID]
	if e.Status != "delivered" || e.File != strings.Join(names, ",") {
		t.Fatalf("ledger entry = %+v, want delivered with file %q", e, strings.Join(names, ","))
	}
	assertContains(t, r.stderr, "delivered", a.LabelID)
}

func TestSyncOnceDeliversAOneLegZIPUnderTheUsualName(t *testing.T) {
	w := newWorld(t, 1, 1)
	golden := goldenFIT(t, "coros-strength.fit")
	a := w.addActivity(labelID(0), 1, withContent(zipOf(t, zipEntry{labelID(0) + "_0.fit", golden})))
	w.env["WRITE_TITLE"] = "false"
	w.mustRun("login")

	w.mustRun("sync-once")

	if !bytes.Equal(w.watchFiles()["coros_"+a.LabelID+".fit"], golden) {
		t.Fatalf("delivered %v, want the ZIP's one FIT file as coros_%s.fit", keys(w.watchFiles()), a.LabelID)
	}
}

func TestSyncOnceDeliversNoLegOfAZIPWithABadLeg(t *testing.T) {
	golden := goldenFIT(t, "coros-outdoor-run.fit")
	id := labelID(0)
	contents := map[string]struct {
		served []byte
		reason string
	}{
		"a truncated leg": {zipOf(t, zipEntry{id + "_0.fit", golden}, zipEntry{id + "_1.fit", golden[:len(golden)/2]}), "truncated FIT file"},
		"no FIT file":     {zipOf(t, zipEntry{"readme.txt", []byte("hello")}), "ZIP holds no FIT file"},
		"a broken ZIP":    {append([]byte("PK\x03\x04"), make([]byte, 64)...), "ZIP"},
	}
	for name, c := range contents {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 1, 1)
			w.env["MAX_ATTEMPTS"] = "2"
			a := w.addActivity(id, 1, withContent(c.served), withSportType(triathlon))
			w.mustRun("login")

			w.mustRun("sync-once")

			w.assertNoFileInWatch()
			if e := w.ledger().Activities[a.LabelID]; e.Status != "pending" || e.Attempts != 1 || !strings.Contains(e.Error, c.reason) {
				t.Fatalf("ledger entry = %+v, want pending with %q", e, c.reason)
			}
		})
	}
}
