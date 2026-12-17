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
	const path = "/courses/internetworking/vocab"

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
	if v := list("/courses/getting-started/vocab"); len(v) != 0 {
		t.Fatalf("other course: %+v", v)
	}
	if res := do(t, ts, "DELETE", one, "", auth); res.StatusCode != 204 {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	if v := list(path); len(v) != 0 {
		t.Fatalf("after delete: %+v", v)
	}
}
