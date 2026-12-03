package server

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestAssetEndpoints(t *testing.T) {
	ts, _ := newTestServer(t)
	auth := map[string]string{"Authorization": "Bearer " + testToken}
	decode := func(body io.Reader, v any) {
		t.Helper()
		if err := json.NewDecoder(body).Decode(v); err != nil {
			t.Fatal(err)
		}
	}
	var c struct{ ID string }
	decode(do(t, ts, "POST", "/studio/courses", `{"title":"Media"}`, auth).Body, &c)
	var l struct{ ID string }
	decode(do(t, ts, "POST", "/studio/courses/"+c.ID+"/lessons", `{"title":"Pics","type":"article"}`, auth).Body, &l)
	base := "/studio/courses/" + c.ID + "/lessons/" + l.ID + "/assets"

	res := do(t, ts, "POST", base+"?name=Clip.MP4", "0123456789", auth)
	if res.StatusCode != 201 {
		t.Fatalf("upload: %d", res.StatusCode)
	}
	var a struct {
		Path  string
		Video bool
	}
	decode(res.Body, &a)
	if a.Path != "clip.mp4" || !a.Video {
		t.Fatalf("uploaded: %+v", a)
	}
	if res := do(t, ts, "POST", base+"?name=evil.html", "<script>", auth); res.StatusCode != 400 {
		t.Fatalf("html upload: %d", res.StatusCode)
	}

	// Served with the token in the URL (as <video src> does), with Range.
	url := "/courses/" + c.ID + "/lessons/" + l.ID + "/assets/clip.mp4"
	res = do(t, ts, "GET", url+"?token="+testToken, "", map[string]string{"Range": "bytes=2-5"})
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 206 || string(body) != "2345" || res.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("range: %d %q %q", res.StatusCode, body, res.Header.Get("Content-Type"))
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("headers: %v", res.Header)
	}
	if res := do(t, ts, "GET", url, "", nil); res.StatusCode != 401 {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	if res := do(t, ts, "GET", "/courses/"+c.ID+"/lessons/"+l.ID+"/assets/..%2Fconfig.json?token="+testToken, "", nil); res.StatusCode != 404 {
		t.Fatalf("traversal: %d", res.StatusCode)
	}
	if res := do(t, ts, "GET", "/courses/"+c.ID+"/assets/clip.mp4?token="+testToken, "", nil); res.StatusCode != 403 {
		t.Fatalf("shared while off: %d", res.StatusCode)
	}

	var list struct{ Lesson []struct{ Path string } }
	decode(do(t, ts, "GET", base, "", auth).Body, &list)
	if len(list.Lesson) != 1 {
		t.Fatalf("list: %+v", list)
	}
	if res := do(t, ts, "DELETE", base+"/clip.mp4", "", auth); res.StatusCode != 204 {
		t.Fatalf("delete: %d", res.StatusCode)
	}
	if res := do(t, ts, "GET", url+"?token="+testToken, "", nil); res.StatusCode != 404 {
		t.Fatalf("after delete: %d", res.StatusCode)
	}

	// Bundled courses can't take uploads.
	if res := do(t, ts, "POST", "/studio/courses/getting-started/lessons/06-theory-article/assets?name=x.png", "x", auth); res.StatusCode != 403 {
		t.Fatalf("bundled upload: %d", res.StatusCode)
	}
}
