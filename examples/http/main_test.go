package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	fireflower "github.com/evertondays/fire-flower-go"
)

func TestHandler(t *testing.T) {
	engine, err := fireflower.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	server := httptest.NewServer(handler(engine))
	defer server.Close()

	for _, c := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"POST", "/docs", `[{"ID": 1, "Title": "Planeta Terra", "Label": "terra.md"}]`, 200, `"Docs":1`},
		{"GET", "/search?q=planeta", "", 200, `"Label":"terra.md"`},
		{"GET", "/search?q=%FF", "", 400, "FF_ARGUMENT"},
		{"POST", "/docs", `[{"Text": "sem ID"}]`, 400, "FF_ARGUMENT"},
		{"POST", "/docs", `{`, 400, ""},
	} {
		req, err := http.NewRequest(c.method, server.URL+c.path, strings.NewReader(c.body))
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != c.status || !strings.Contains(string(body), c.want) {
			t.Errorf("%s %s: %d %s", c.method, c.path, res.StatusCode, body)
		}
	}
}
