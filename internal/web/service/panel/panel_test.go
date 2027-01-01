package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/util/version"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"v2.9.4", "2.9.3", true},
		{"v2.10.0", "2.9.9", true},
		{"v2.9.3", "2.9.3", false},
		{"v2.9.2", "2.9.3", false},
		{"v3.0.0", "2.9.3", true},
	}

	for _, tc := range cases {
		if got := isNewerVersion(tc.latest, tc.current); got != tc.want {
			t.Fatalf("isNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote("/usr/bin/curl"); got != "'/usr/bin/curl'" {
		t.Fatalf("unexpected quote result: %s", got)
	}
	if got := shellQuote("/tmp/a'b"); got != "'/tmp/a'\\''b'" {
		t.Fatalf("unexpected quote result with single quote: %s", got)
	}
}

// TestUpdateProxyEnvVars covers the bug this function fixes: ambient proxy
// vars must reach update.sh's systemd-run child, which inherits nothing.
func TestUpdateProxyEnvVars(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows env var names are case-insensitive, so both spellings resolve; the updater runs only on Linux")
	}
	allKeys := []string{"https_proxy", "HTTPS_PROXY", "all_proxy", "ALL_PROXY", "http_proxy", "HTTP_PROXY", "no_proxy", "NO_PROXY"}
	clearAll := func(t *testing.T) {
		t.Helper()
		for _, key := range allKeys {
			t.Setenv(key, "")
		}
	}

	t.Run("nothing set returns nil", func(t *testing.T) {
		clearAll(t)
		if got := updateProxyEnvVars(); got != nil {
			t.Fatalf("updateProxyEnvVars() = %v, want nil", got)
		}
	})

	t.Run("forwards each set var under its own name", func(t *testing.T) {
		clearAll(t)
		t.Setenv("https_proxy", "socks5://127.0.0.1:10808")
		t.Setenv("no_proxy", "10.0.0.0/8,localhost")
		got := updateProxyEnvVars()
		want := []string{"https_proxy=socks5://127.0.0.1:10808", "no_proxy=10.0.0.0/8,localhost"}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("updateProxyEnvVars() = %v, want %v", got, want)
		}
	})

	// A deliberately HTTP-only proxy config must not silently gain HTTPS traffic.
	t.Run("http_proxy is not promoted to https_proxy", func(t *testing.T) {
		clearAll(t)
		t.Setenv("http_proxy", "http://127.0.0.1:8080")
		got := updateProxyEnvVars()
		want := []string{"http_proxy=http://127.0.0.1:8080"}
		if len(got) != len(want) || got[0] != want[0] {
			t.Fatalf("updateProxyEnvVars() = %v, want %v", got, want)
		}
	})
}

func resetUpdateSlot(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		updateMu.Lock()
		updateRunning = false
		updateRunID = 0
		updatePID = 0
		updateMu.Unlock()
	})
}

// writeStatusFile hand-writes the status file in the exact wire format
// update.sh itself produces (a bare printf, not Go's json.Marshal), since
// that's the real cross-language contract this package reads in production.
func writeStatusFile(t *testing.T, path string, runID int64, state string) {
	t.Helper()
	body := fmt.Sprintf(`{"runId":"%d","state":"%s","exitCode":0,"finishedAt":%d}`, runID, state, time.Now().Unix())
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAcquireUpdateSlot(t *testing.T) {
	resetUpdateSlot(t)

	if !acquireUpdateSlot(1) {
		t.Fatal("first acquire: got false, want true")
	}
	if acquireUpdateSlot(2) {
		t.Fatal("second acquire while first is held: got true, want false")
	}
	releaseUpdateSlot()
	if !acquireUpdateSlot(3) {
		t.Fatal("acquire after release: got false, want true")
	}
	releaseUpdateSlot()
}

func TestAcquireUpdateSlotExpiresAfterStaleWindow(t *testing.T) {
	resetUpdateSlot(t)

	if !acquireUpdateSlot(1) {
		t.Fatal("first acquire: got false, want true")
	}
	updateMu.Lock()
	updateStarted = time.Now().Add(-(updateStaleAfter + time.Second))
	updateMu.Unlock()

	if !acquireUpdateSlot(2) {
		t.Fatal("acquire after stale window elapsed: got false, want true")
	}
	releaseUpdateSlot()
}

// TestAcquireUpdateSlotWaitsForAliveProcessPastStaleWindow is the regression
// test for the concurrency bug an upstream review found: past
// updateStaleAfter, the old logic freed the slot purely on elapsed time, even
// if the process it launched was still genuinely running (not crashed) --
// update.sh's own package-manager step plus several downloads can plausibly
// run long on a slow host with nothing actually wrong. Now a confirmed-alive
// PID keeps the slot held past the stale window.
func TestAcquireUpdateSlotWaitsForAliveProcessPastStaleWindow(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("processAlive is a no-op stub on non-Linux; this test only exercises real liveness checking on Linux")
	}
	resetUpdateSlot(t)

	if !acquireUpdateSlot(1) {
		t.Fatal("first acquire: got false, want true")
	}
	recordUpdatePID(os.Getpid()) // the test process itself: guaranteed alive
	updateMu.Lock()
	updateStarted = time.Now().Add(-(updateStaleAfter + time.Second))
	updateMu.Unlock()

	if acquireUpdateSlot(2) {
		t.Fatal("acquire past the stale window while the recorded PID is still alive: got true, want false")
	}
	releaseUpdateSlot()
}

// TestAcquireUpdateSlotHardCeilingOverridesLiveness confirms the absolute
// backstop: even a confirmed-alive process can't hold the slot forever, so a
// genuinely wedged run can't lock out retries permanently.
func TestAcquireUpdateSlotHardCeilingOverridesLiveness(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("processAlive is a no-op stub on non-Linux; this test only exercises real liveness checking on Linux")
	}
	resetUpdateSlot(t)

	if !acquireUpdateSlot(1) {
		t.Fatal("first acquire: got false, want true")
	}
	recordUpdatePID(os.Getpid())
	updateMu.Lock()
	updateStarted = time.Now().Add(-(updateHardCeiling + time.Second))
	updateMu.Unlock()

	if !acquireUpdateSlot(2) {
		t.Fatal("acquire past the hard ceiling despite a live PID: got false, want true")
	}
	releaseUpdateSlot()
}

// TestAcquireUpdateSlotReleasesOnTerminalStatus is the regression test for the
// bug adversarial review found: a fast failure used to still lock out retries
// for the full updateStaleAfter window, because acquireUpdateSlot only looked
// at the in-memory started-at timestamp, never at the status file's own
// terminal state.
func TestAcquireUpdateSlotReleasesOnTerminalStatus(t *testing.T) {
	t.Setenv("XUI_DB_FOLDER", t.TempDir())
	resetUpdateSlot(t)
	path := config.GetUpdateStatusFilePath()

	if !acquireUpdateSlot(111) {
		t.Fatal("first acquire: got false, want true")
	}
	writeStatusFile(t, path, 111, updateStateFailed)

	if !acquireUpdateSlot(222) {
		t.Fatal("acquire after the in-flight run reported failed: got false, want true (should not wait out updateStaleAfter)")
	}
	releaseUpdateSlot()
}

// TestAcquireUpdateSlotIgnoresStaleUnrelatedStatus confirms the terminal-state
// check is scoped to the run it actually launched: a status file left behind
// by some earlier, unrelated run (different runID) must not be mistaken for
// this run finishing.
func TestAcquireUpdateSlotIgnoresStaleUnrelatedStatus(t *testing.T) {
	t.Setenv("XUI_DB_FOLDER", t.TempDir())
	resetUpdateSlot(t)
	path := config.GetUpdateStatusFilePath()

	writeStatusFile(t, path, 999, updateStateSuccess)
	if !acquireUpdateSlot(111) {
		t.Fatal("first acquire: got false, want true")
	}

	if acquireUpdateSlot(222) {
		t.Fatal("acquire while status file only reflects an unrelated older runID: got true, want false")
	}
	releaseUpdateSlot()
}

// TestAcquireUpdateSlotConcurrency proves the check-then-set is actually
// atomic under real concurrent access, not just correct when called
// sequentially. A prior version of this test suite only ever called
// acquireUpdateSlot from a single goroutine, so it gave no signal if the
// mutex's core promise (only one concurrent launch wins) were broken.
func TestAcquireUpdateSlotConcurrency(t *testing.T) {
	resetUpdateSlot(t)

	const attempts = 200
	var wins atomic.Int32
	var wg sync.WaitGroup
	wg.Add(attempts)
	for i := range attempts {
		go func(runID int64) {
			defer wg.Done()
			if acquireUpdateSlot(runID) {
				wins.Add(1)
			}
		}(int64(i))
	}
	wg.Wait()

	if got := wins.Load(); got != 1 {
		t.Fatalf("concurrent acquireUpdateSlot: %d of %d attempts won, want exactly 1", got, attempts)
	}
	releaseUpdateSlot()
}

func TestGetUpdateStatus(t *testing.T) {
	t.Setenv("XUI_DB_FOLDER", t.TempDir())
	path := config.GetUpdateStatusFilePath()
	svc := &PanelService{}

	if got := svc.GetUpdateStatus(); got.State != updateStatePending {
		t.Fatalf("missing status file: State = %q, want %q", got.State, updateStatePending)
	}

	writeStatusFile(t, path, 1735689600123456789, updateStateSuccess)
	got := svc.GetUpdateStatus()
	if got.RunID != "1735689600123456789" {
		t.Fatalf("RunID = %q, want %q (must round-trip as a decimal string, not a JSON number, or it loses precision past 2^53 in JS)", got.RunID, "1735689600123456789")
	}
	if got.State != updateStateSuccess {
		t.Fatalf("State = %q, want %q", got.State, updateStateSuccess)
	}

	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetUpdateStatus(); got.State != updateStatePending {
		t.Fatalf("corrupt status file: State = %q, want %q", got.State, updateStatePending)
	}

	writeStatusFile(t, path, 1, "some-unrecognized-state")
	if got := svc.GetUpdateStatus(); got.State != updateStatePending {
		t.Fatalf("unrecognized state normalizes to pending: State = %q, want %q", got.State, updateStatePending)
	}
}

func TestStartDetachedUpdateRecordsAndReapsPID(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("detached update launcher only runs on Linux")
	}
	t.Setenv("XUI_DB_FOLDER", t.TempDir())
	resetUpdateSlot(t)
	if !acquireUpdateSlot(1) {
		t.Fatal("first acquire: got false, want true")
	}
	defer releaseUpdateSlot()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	t.Cleanup(func() {
		_ = r.Close()
		_ = w.Close()
	})

	cmd := exec.Command("sh", "-c", "read _")
	cmd.Stdin = r
	pid, err := startDetachedUpdate(cmd, 1)
	_ = r.Close()
	if err != nil {
		t.Fatalf("startDetachedUpdate: %v", err)
	}
	if pid <= 0 {
		t.Fatalf("startDetachedUpdate returned pid %d, want > 0", pid)
	}

	updateMu.Lock()
	gotPID := updatePID
	updateStarted = time.Now().Add(-(updateStaleAfter + time.Second))
	updateMu.Unlock()
	if gotPID != pid {
		t.Fatalf("recorded updatePID = %d, want %d", gotPID, pid)
	}
	if acquireUpdateSlot(2) {
		t.Fatal("acquire past stale window while updater is alive: got true, want false")
	}

	_ = w.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		updateMu.Lock()
		gotPID = updatePID
		updateMu.Unlock()
		if gotPID == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if gotPID != 0 {
		t.Fatalf("updatePID after child exited = %d, want 0 (child was not reaped/cleared)", gotPID)
	}
	if !acquireUpdateSlot(2) {
		t.Fatal("acquire past stale window after updater exited without status: got false, want true")
	}
}

func TestStartUpdateRefusesDockerImage(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dbDir)
	t.Setenv("XUI_IN_DOCKER", "true")
	dbtest.InitDB(t, filepath.Join(dbDir, "x-ui.db"))
	resetUpdateSlot(t)

	statusPath := config.GetUpdateStatusFilePath()
	sentinel := `{"runId":"88","state":"success","exitCode":0,"finishedAt":1700000000}`
	if err := os.WriteFile(statusPath, []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}

	var downloads atomic.Int32
	origDownload := downloadPanelUpdaterFn
	downloadPanelUpdaterFn = func() (string, error) {
		downloads.Add(1)
		return "", errors.New("unexpected downloader call")
	}
	t.Cleanup(func() { downloadPanelUpdaterFn = origDownload })

	svc := &PanelService{}
	settings := &service.SettingService{}
	for _, tc := range []struct {
		name string
		call func() (int64, error)
	}{
		{
			name: "default_stable",
			call: func() (int64, error) {
				if err := settings.SetDevChannelEnable(false); err != nil {
					t.Fatal(err)
				}
				return svc.StartUpdate()
			},
		},
		{name: "explicit_stable", call: func() (int64, error) { return svc.StartUpdateChannel(false) }},
		{name: "explicit_dev", call: func() (int64, error) { return svc.StartUpdateChannel(true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runID, err := tc.call()
			want := errDockerImageUpdate
			if tc.name == "explicit_dev" {
				want = service.ErrStableUpdatesOnly
			}
			if !errors.Is(err, want) {
				t.Fatalf("error = %v, want %v", err, want)
			}
			if runID != 0 {
				t.Fatalf("run ID = %d, want 0", runID)
			}
		})
	}

	if got := downloads.Load(); got != 0 {
		t.Fatalf("downloadPanelUpdater called %d times, want 0", got)
	}
	if !acquireUpdateSlot(99) {
		t.Fatal("update slot was held after Docker refusal, want free")
	}
	releaseUpdateSlot()
	gotStatus, err := os.ReadFile(statusPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotStatus) != sentinel {
		t.Fatalf("status file mutated on refusal: got %s, want %s", gotStatus, sentinel)
	}
}

func fakeLatestRelease(t *testing.T, tag *atomic.Value) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/latest" {
			t.Errorf("unexpected release lookup %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"tag_name":%q}`, tag.Load().(string))
	}))
	t.Cleanup(srv.Close)
	origURL, origPage := githubReleaseBaseURL, githubReleasePageURL
	githubReleaseBaseURL, githubReleasePageURL = srv.URL, srv.URL+"/"
	t.Cleanup(func() { githubReleaseBaseURL, githubReleasePageURL = origURL, origPage })
}

func TestGetUpdateInfoDockerImage(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "x-ui.db"))
	var tag atomic.Value
	tag.Store("v99.0.0-oidc.1")
	fakeLatestRelease(t, &tag)
	svc := &PanelService{}
	for _, docker := range []bool{true, false} {
		t.Setenv("XUI_IN_DOCKER", fmt.Sprint(docker))
		info, err := svc.GetUpdateInfo()
		if err != nil {
			t.Fatal(err)
		}
		if info.Channel != "stable" || info.DockerImage != docker || info.LatestVersion != tag.Load() || !info.UpdateAvailable {
			t.Fatalf("unexpected stable metadata %+v, docker=%v", info, docker)
		}
		raw, err := json.Marshal(info)
		if err != nil || !strings.Contains(string(raw), fmt.Sprintf(`"dockerImage":%t`, docker)) {
			t.Fatalf("missing Docker status: %s (%v)", raw, err)
		}
	}
}

func TestGetUpdateInfoForChannelReadsFreshMetadataAndIsolatesErrors(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dbDir)
	t.Setenv("XUI_IN_DOCKER", "true")
	dbtest.InitDB(t, filepath.Join(dbDir, "x-ui.db"))
	var tag atomic.Value
	tag.Store("v9.8.7-oidc.1")
	fakeLatestRelease(t, &tag)
	svc := &PanelService{}
	for _, ch := range []version.PanelChannel{version.ChannelDev, version.ChannelUnknown} {
		if _, err := svc.GetUpdateInfoForChannel(ch); !errors.Is(err, service.ErrStableUpdatesOnly) {
			t.Fatalf("channel %q: %v", ch, err)
		}
		if _, err := svc.LatestPublishedVersion(t.Context(), ch); !errors.Is(err, service.ErrStableUpdatesOnly) {
			t.Fatalf("channel %q: %v", ch, err)
		}
	}
	info, err := svc.GetUpdateInfoForChannel(version.ChannelStable)
	if err != nil || info.Channel != "stable" || info.LatestVersion != tag.Load() || !info.DockerImage {
		t.Fatalf("info = %+v, %v", info, err)
	}
	tag.Store("v9.8.7-oidc.2")
	info, err = svc.GetUpdateInfo()
	if err != nil || info.LatestVersion != tag.Load() || !info.DockerImage {
		t.Fatalf("fresh info = %+v, %v", info, err)
	}
	if v, err := svc.LatestPublishedVersion(t.Context(), version.ChannelStable); err != nil || v != tag.Load() {
		t.Fatalf("node lookup = %q, %v", v, err)
	}
	for _, invalid := range []string{"dev-latest", "v3.13.5", "v3.13.5-oidc.0", "v3.13.5-oidc.2147483648"} {
		tag.Store(invalid)
		if _, err := svc.GetUpdateInfo(); err == nil {
			t.Fatalf("accepted non-fork or invalid release %q", invalid)
		}
	}
}
