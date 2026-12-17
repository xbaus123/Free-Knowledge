package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"freeknowledge/engine/internal/progress"
)

func TestVocabEndpoints(t *testing.T) {
	ts, _ := newTestServer(t)
	auth := map[string]string{"Authorization": "Bearer " + testToken}
	const path = "/courses/getting-started/vocab" // a course with no words of its own

	res := do(t, ts, "POST", path, `{"term":"Packet","definition":"A chunk of data."}`, auth)
	var e progress.VocabEntry
	if err := json.NewDecoder(res.Body).Decode(&e); err != nil || res.StatusCode != 201 || e.ID == 0 {
		t.Fatalf("add: %d %+v %v", res.StatusCode, e, err)
	}
	one := fmt.Sprintf("%s/%d", path, e.ID)
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", path, `{"term":"packet","definition":"again"}`, 409},
		{"POST", path, `{"term":"","definition":"x"}`, 400},
		{"POST", "/courses/nope/vocab", `{"term":"a","definition":"x"}`, 404},
		{"PUT", path + "/9999", `{"term":"a","definition":"x"}`, 404},
		{"PUT", path + "/abc", `{"term":"a","definition":"x"}`, 404},
		{"PUT", one, `{"term":"packet","definition":"Better."}`, 200},
	} {
		if res := do(t, ts, c.method, c.path, c.body, auth); res.StatusCode != c.want {
			t.Errorf("%s %s %s: %d, want %d", c.method, c.path, c.body, res.StatusCode, c.want)
		}
	}
	if res := do(t, ts, "GET", path, "", nil); res.StatusCode != 401 {
		t.Errorf("no token: %d", res.StatusCode)
	}

	list := func(path string) (v []progress.VocabEntry) {
		if err := json.NewDecoder(do(t, ts, "GET", path, "", auth).Body).Decode(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := list(path); len(v) != 1 || v[0].Definition != "Better." {
		t.Fatalf("list: %+v", v)
	}
	if v := list("/courses/assembly/vocab"); len(v) != 0 {
		t.Fatalf("other course: %+v", v)
	}
	if res := do(t, ts, "DELETE", one, "", auth); res.StatusCode != 204 {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	if v := list(path); len(v) != 0 {
		t.Fatalf("after delete: %+v", v)
	}
}

func TestCourseVocab(t *testing.T) {
	ts, _ := newTestServer(t)
	auth := map[string]string{"Authorization": "Bearer " + testToken}
	const path = "/courses/internetworking/vocab"
	find := func(term string) (found []vocabEntry) {
		var all []vocabEntry
		if err := json.NewDecoder(do(t, ts, "GET", path, "", auth).Body).Decode(&all); err != nil {
			t.Fatal(err)
		}
		for _, e := range all {
			if e.Term == term {
				found = append(found, e)
			}
		}
		return found
	}

	original := find("Frame Check Sequence")
	if len(original) != 1 || original[0].ID >= 0 || !original[0].FromCourse || len(original[0].Aliases) != 1 {
		t.Fatalf("course word: %+v", original)
	}
	// Adding a word the course has, under any of its names, needs override.
	if res := do(t, ts, "POST", path, `{"term":"fcs","definition":"mine"}`, auth); res.StatusCode != 409 {
		t.Fatalf("add an alias: %d", res.StatusCode)
	}
	if res := do(t, ts, "POST", path, `{"term":"Frame Check Sequence","definition":"mine","override":true}`, auth); res.StatusCode != 201 {
		t.Fatalf("override: %d", res.StatusCode)
	}
	mine := find("Frame Check Sequence")
	if len(mine) != 1 || mine[0].ID <= 0 || mine[0].Definition != "mine" || !mine[0].FromCourse || len(mine[0].Aliases) != 1 {
		t.Fatalf("overridden: %+v", mine)
	}
	do(t, ts, "DELETE", fmt.Sprintf("%s/%d", path, mine[0].ID), "", auth)
	if back := find("Frame Check Sequence"); len(back) != 1 || back[0].Definition != original[0].Definition {
		t.Fatalf("after deleting the override: %+v", back)
	}
}
