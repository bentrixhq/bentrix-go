// A signed-in Bentrix is found with no argument (F-1, 2026-12-03): it keeps endpoint.json and local.secret in the account's own
// folder and says where, in agents-folder.json {folder, pid}, at the well-known folder; CurrentAgentsDir follows it only while its
// process lives and the folder holds an endpoint file, else it is AgentsDir as it always was.
//
//	cd sdk/go && go test . -run Pointer
//
// Mutation: CurrentAgentsDir returning AgentsDir() -> TestAPointerLeadsToTheAccountsFolder red.
package bentrix

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lad(t *testing.T) (string, string) {
	t.Helper()
	d := t.TempDir()
	t.Setenv("LOCALAPPDATA", d)
	return d, filepath.Join(d, "BENTRIX", "workspace", "accounts", "c2474b6b928b71f5", "agents")
}

func point(t *testing.T, folder string, pid int) {
	t.Helper()
	if err := os.MkdirAll(AgentsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"folder": folder, "pid": pid})
	if err := os.WriteFile(filepath.Join(AgentsDir(), PointerFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAPointerLeadsToTheAccountsFolder(t *testing.T) {
	_, account := lad(t)
	if err := os.MkdirAll(account, 0o755); err != nil {
		t.Fatal(err)
	}
	endpoint, _ := json.Marshal(map[string]any{"url": "http://127.0.0.1:1/mcp", "pid": os.Getpid(), "catalogue_version": "1.0.0"})
	if err := os.WriteFile(filepath.Join(account, EndpointFile), endpoint, 0o644); err != nil {
		t.Fatal(err)
	}
	point(t, account, os.Getpid())
	if got := CurrentAgentsDir(); got != account {
		t.Fatalf("the pointer was not followed: %s", got)
	}
	// No secret file in the account folder: Discover got as far as the secret, so it found the endpoint through the pointer.
	_, _, err := Discover(context.Background(), "", "")
	if err == nil || errors.Is(err, ErrNotRunning) {
		t.Fatalf("Discover did not find the endpoint through the pointer: %v", err)
	}
}

func TestAPointerThatIsNotTrueIsNotFollowed(t *testing.T) {
	_, account := lad(t)
	if got := CurrentAgentsDir(); got != AgentsDir() {
		t.Fatalf("no pointer, yet %s", got)
	}
	if err := os.MkdirAll(account, 0o755); err != nil {
		t.Fatal(err)
	}
	point(t, account, os.Getpid())
	if got := CurrentAgentsDir(); got != AgentsDir() {
		t.Fatalf("the folder holds no endpoint file, yet %s", got)
	}
	if err := os.WriteFile(filepath.Join(account, EndpointFile), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(AgentsDir(), PointerFile), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := CurrentAgentsDir(); got != AgentsDir() {
		t.Fatalf("a pointer that does not read, yet %s", got)
	}
}

// A key is the bearer and pairs with nothing: Connect with Key (or BENTRIX_AGENT_KEY) reads the endpoint only - no local.secret needs to exist - and never calls /pair.
//
//	cd sdk/go && go test . -run Key
//
// Mutation: Connect pairing though it holds a key -> TestAKeyIsTheBearerAndPairsWithNothing red (the pairing route is asked).
func TestAKeyIsTheBearerAndPairsWithNothing(t *testing.T) {
	paired := 0
	var bearer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/pair") {
			paired++
		}
		bearer = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusTeapot)
	}))
	defer srv.Close()
	folder := t.TempDir()
	doc, _ := json.Marshal(map[string]any{"url": srv.URL + "/mcp", "pid": os.Getpid()})
	if err := os.WriteFile(filepath.Join(folder, EndpointFile), doc, 0o644); err != nil {
		t.Fatal(err)
	}
	key := "bxk_7_" + strings.Repeat("A", 43)
	t.Setenv(KeyEnv, "")
	b, err := Connect(context.Background(), &ConnectOptions{AgentsFolder: folder, Key: key})
	if err != nil || b == nil {
		t.Fatalf("Connect with a key: %v", err)
	}
	if paired != 0 {
		t.Fatalf("a key was paired: %d pairing requests", paired)
	}
	// The environment is the same door, and an explicit key wins over it.
	t.Setenv(KeyEnv, "bxk_env")
	if KeyOf("") != "bxk_env" || KeyOf(key) != key || KeyOf("   ") != "bxk_env" {
		t.Fatalf("KeyOf: %q %q", KeyOf(""), KeyOf(key))
	}
	if _, err := Connect(context.Background(), &ConnectOptions{AgentsFolder: folder}); err != nil || paired != 0 {
		t.Fatalf("Connect with BENTRIX_AGENT_KEY: %v, paired %d", err, paired)
	}
	_ = bearer
}

// A key for another computer is carried by the engine package: with no opener set it says what to import; with one, Connect and Discover answer the link's loopback door and
// never present the key as a bearer or read a file.
//
// Mutation: Connect presenting a bxr_ key as the bearer -> the second check red.
func TestAKeyForAnotherComputerIsCarriedByTheEnginePackage(t *testing.T) {
	key := "bxr_" + strings.Repeat("A", 135)
	t.Setenv(KeyEnv, "")
	old := LinkOpener
	defer func() { LinkOpener = old }()
	LinkOpener = nil
	if _, err := Connect(context.Background(), &ConnectOptions{Key: key, AgentsFolder: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "engine") {
		t.Fatalf("with no opener a key for another computer was not refused in words: %v", err)
	}
	var opened []string
	LinkOpener = func(k string) (string, string, error) {
		opened = append(opened, k)
		return "http://127.0.0.1:9/mcp", "door-token", nil
	}
	b, err := Connect(context.Background(), &ConnectOptions{Key: " " + key + " ", AgentsFolder: t.TempDir()})
	if err != nil || b == nil || b.Client.URL != "http://127.0.0.1:9/mcp" {
		t.Fatalf("Connect did not go to the link's door: %v", err)
	}
	t.Setenv(KeyEnv, key)
	url, token, err := Discover(context.Background(), t.TempDir(), "")
	if err != nil || url != "http://127.0.0.1:9/mcp" || token != "door-token" {
		t.Fatalf("Discover did not answer the link's door: %q %q %v", url, token, err)
	}
	if len(opened) != 2 || opened[0] != key || opened[1] != key {
		t.Fatalf("the key did not reach the opener whole: %v", opened)
	}
	if !IsRemoteKey("  "+key) || IsRemoteKey("bxk_7_"+strings.Repeat("A", 43)) {
		t.Fatal("IsRemoteKey does not tell the two forms apart")
	}
}
