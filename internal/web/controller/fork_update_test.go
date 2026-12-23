package controller

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

type forkReleaseTransport func(*http.Request) (*http.Response, error)

func (f forkReleaseTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestForkUpdateLookup(t *testing.T) {
	const base = "https://github.com/EgorMIX/3x-ui/releases/"
	const api = "https://api.github.com/repos/EgorMIX/3x-ui/releases/latest"
	const tag = "v99.1.0-oidc.2"
	const validJSON = `{"tag_name":"v99.1.0-oidc.2"}`
	for _, tc := range []struct {
		name, location, body  string
		savedDev, wantSuccess bool
	}{
		{"handles GitHub API rate limits", base + "tag/" + tag, "", false, true},
		{"migrates a saved dev choice to stable", base + "tag/" + tag, "", true, true},
		{"falls back when HEAD is unavailable", "", validJSON, false, true},
		{"ignores an unrelated redirect and uses API", "https://example.org/tag/v55.1.0-oidc.1", validJSON, false, true},
		{"rejects a foreign release if the API is down", "https://github.com/other/3x-ui/releases/tag/" + tag, "", false, false},
		{"never treats dev as the latest stable build", base + "tag/dev-latest", `{"tag_name":"dev-latest"}`, false, false},
		{"does not claim the panel is current during an outage", "", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newHostTestDB(t)
			if tc.savedDev {
				if err := database.GetDB().Create(&model.Setting{Key: "devChannelEnable", Value: "true"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			old := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = old })
			http.DefaultTransport = forkReleaseTransport(func(req *http.Request) (*http.Response, error) {
				resp := &http.Response{Request: req, Header: make(http.Header), StatusCode: http.StatusForbidden, Body: http.NoBody}
				switch {
				case req.Method == http.MethodHead && req.URL.String() == base+"latest":
					if tc.location != "" {
						resp.StatusCode = http.StatusFound
						resp.Header.Set("Location", tc.location)
					}
				case req.Method == http.MethodGet && req.URL.String() == api:
					if tc.body != "" {
						resp.StatusCode = http.StatusOK
						resp.Body = io.NopCloser(strings.NewReader(tc.body))
					}
				default:
					t.Errorf("unexpected request %s %s", req.Method, req.URL)
					return nil, fmt.Errorf("unexpected request")
				}
				return resp, nil
			})
			engine := gin.New()
			engine.GET("/version", (&ServerController{}).getPanelUpdateInfo)
			env := doPanelUpdateReq(t, engine, http.MethodGet, "/version")
			if env.Success != tc.wantSuccess {
				t.Fatalf("success=%v, obj=%s", env.Success, env.Obj)
			}
			if !tc.wantSuccess {
				return
			}
			var got struct {
				Channel, LatestVersion string
				UpdateAvailable        bool
			}
			if err := json.Unmarshal(env.Obj, &got); err != nil {
				t.Fatal(err)
			}
			if got.Channel != "stable" || got.LatestVersion != tag || !got.UpdateAvailable {
				t.Fatalf("unexpected update info: %+v", got)
			}
		})
	}
}

func TestForkRefusesDevChannelChange(t *testing.T) {
	newHostTestDB(t)
	engine := gin.New()
	engine.POST("/channel", (&ServerController{}).setUpdateChannel)
	for _, dev := range []string{"true", "false"} {
		req := httptest.NewRequest(http.MethodPost, "/channel", strings.NewReader("dev="+dev))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		var got hostEnvelope
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Success != (dev == "false") {
			t.Errorf("dev=%s: %s", dev, w.Body)
		}
	}
}

func TestForkUpdateDevRejectedBeforeDownload(t *testing.T) {
	newHostTestDB(t)
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = forkReleaseTransport(func(req *http.Request) (*http.Response, error) {
		t.Errorf("unexpected updater request %s", req.URL)
		return nil, fmt.Errorf("updater unavailable in tests")
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/panel/api/server/updatePanel", strings.NewReader("dev=true"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	newPanelUpdateTestEngine().ServeHTTP(w, req)
	var got hostEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Success || !strings.Contains(got.Msg, "stable") {
		t.Fatalf("expected stable-only error, got %s", w.Body)
	}
}
