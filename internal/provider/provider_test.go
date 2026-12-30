package provider

import (
	"bufio"
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"gogsp/internal/shortcuts"
	"gogsp/internal/store"
)

func startTestBus(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon not available")
	}
	cmd := exec.Command(path, "--session", "--nofork", "--print-address=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("reading bus address: %v", err)
	}
	return strings.TrimSpace(line)
}

func connect(t *testing.T, addr string) *dbus.Conn {
	t.Helper()
	conn, err := dbus.Dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Auth(nil); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	if err := conn.Hello(); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

type testPrompter struct {
	confirmCalls int
	confirmErr   error
	conflicts    []shortcuts.Conflict
	saved        []store.Shortcut
	editFunc     func([]store.Shortcut) []store.Shortcut
}

func (p *testPrompter) ConfirmReplace(appID string, conflicts []shortcuts.Conflict) error {
	p.confirmCalls++
	p.conflicts = conflicts
	return p.confirmErr
}

func (p *testPrompter) Configure(appID string, saved []store.Shortcut) ([]store.Shortcut, error) {
	p.saved = saved
	if p.confirmErr != nil {
		return nil, p.confirmErr
	}
	if p.editFunc != nil {
		return p.editFunc(saved), nil
	}
	return saved, nil
}

type testEnv struct {
	addr     string
	conn     *dbus.Conn
	manager  *shortcuts.Manager
	store    *store.Store
	prompter *testPrompter
}

func newTestProvider(t *testing.T) *testEnv {
	t.Helper()
	addr := startTestBus(t)
	conn := connect(t, addr)
	st, err := store.Open(filepath.Join(t.TempDir(), "shortcuts.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := shortcuts.New(st)
	p := &testPrompter{}
	m.SetPrompter(p)
	if _, err := Start(conn, m); err != nil {
		t.Fatal(err)
	}
	return &testEnv{addr: addr, conn: conn, manager: m, store: st, prompter: p}
}

func optionsOf(t *testing.T, sc Shortcut) map[string]any {
	t.Helper()
	out := make(map[string]any, len(sc.Options))
	for k, v := range sc.Options {
		out[k] = v.Value()
	}
	return out
}

func TestBindShortcutsAndPersist(t *testing.T) {
	env := newTestProvider(t)
	caller := connect(t, env.addr)

	requested := []Shortcut{
		{ID: "talk", Options: map[string]dbus.Variant{
			"description":       dbus.MakeVariant("Push to talk"),
			"preferred_trigger": dbus.MakeVariant("CTRL+ALT+m"),
		}},
		{ID: "show", Options: map[string]dbus.Variant{
			"description":       dbus.MakeVariant("Show window"),
			"preferred_trigger": dbus.MakeVariant([]string{"<alt>x", "<ctrl>q"}),
		}},
	}
	var results []Shortcut
	err := caller.Object(BusName, ObjectPath).Call(Interface+".BindShortcuts", 0, "com.example.App", "", requested).Store(&results)
	if err != nil {
		t.Fatal(err)
	}
	if env.prompter.confirmCalls != 0 {
		t.Fatalf("prompter called %d times for conflict-free bind, want 0", env.prompter.confirmCalls)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v", results)
	}
	if got := optionsOf(t, results[0])["description"]; got != "Push to talk" {
		t.Errorf("description = %v", got)
	}
	if got := optionsOf(t, results[0])["shortcuts"]; !reflect.DeepEqual(got, []string{"<Control><Alt>m"}) {
		t.Errorf("talk shortcuts = %v", got)
	}
	if got := optionsOf(t, results[1])["shortcuts"]; !reflect.DeepEqual(got, []string{"<Alt>x"}) {
		t.Errorf("show shortcuts = %v", got)
	}
	saved, ok := env.store.App("com.example.App")
	if !ok || len(saved.Shortcuts) != 2 {
		t.Fatalf("saved = %+v", saved)
	}
}

func TestBindShortcutsConflictDenied(t *testing.T) {
	env := newTestProvider(t)
	if err := env.store.SetShortcuts("com.example.Other", []store.Shortcut{
		{ID: "old", Description: "Old", Shortcuts: []string{"<Control><Alt>m"}},
	}); err != nil {
		t.Fatal(err)
	}
	env.prompter.confirmErr = shortcuts.ErrDenied
	caller := connect(t, env.addr)
	call := caller.Object(BusName, ObjectPath).Call(Interface+".BindShortcuts", 0, "com.example.App", "",
		[]Shortcut{{ID: "talk", Options: map[string]dbus.Variant{
			"description":       dbus.MakeVariant("Talk"),
			"preferred_trigger": dbus.MakeVariant("CTRL+ALT+m"),
		}}})
	if call.Err == nil {
		t.Fatal("BindShortcuts succeeded after denial")
	}
	var dbusErr dbus.Error
	if !errors.As(call.Err, &dbusErr) || dbusErr.Name != "org.freedesktop.DBus.Error.AccessDenied" {
		t.Errorf("error = %v, want AccessDenied", call.Err)
	}
	if env.prompter.confirmCalls != 1 || len(env.prompter.conflicts) != 1 {
		t.Errorf("confirm calls = %d, conflicts = %+v", env.prompter.confirmCalls, env.prompter.conflicts)
	}
	if _, ok := env.store.App("com.example.App"); ok {
		t.Error("denied shortcuts were stored")
	}
}

func TestConfigureShortcuts(t *testing.T) {
	env := newTestProvider(t)
	if err := env.store.SetShortcuts("com.example.App", []store.Shortcut{
		{ID: "talk", Description: "Talk", Shortcuts: []string{"<Control>m"}},
	}); err != nil {
		t.Fatal(err)
	}
	env.prompter.editFunc = func(ss []store.Shortcut) []store.Shortcut {
		ss[0].Shortcuts = []string{"<Alt>t"}
		return ss
	}
	caller := connect(t, env.addr)
	var results []Shortcut
	err := caller.Object(BusName, ObjectPath).Call(Interface+".ConfigureShortcuts", 0, "com.example.App", "").Store(&results)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].ID != "talk" {
		t.Fatalf("results = %+v", results)
	}
	if got := optionsOf(t, results[0])["shortcuts"]; !reflect.DeepEqual(got, []string{"<Alt>t"}) {
		t.Errorf("shortcuts = %v", got)
	}

	var empty []Shortcut
	err = caller.Object(BusName, ObjectPath).Call(Interface+".ConfigureShortcuts", 0, "com.example.Unknown", "").Store(&empty)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Errorf("unknown app results = %+v, want empty", empty)
	}
}

func TestBindShortcutsEmptyAppID(t *testing.T) {
	env := newTestProvider(t)
	caller := connect(t, env.addr)
	call := caller.Object(BusName, ObjectPath).Call(Interface+".BindShortcuts", 0, "", "", []Shortcut{})
	var dbusErr dbus.Error
	if call.Err == nil || !errors.As(call.Err, &dbusErr) || dbusErr.Name != "org.freedesktop.DBus.Error.InvalidArgs" {
		t.Errorf("error = %v, want InvalidArgs", call.Err)
	}
}

func TestSecondProviderFails(t *testing.T) {
	env := newTestProvider(t)
	other := connect(t, env.addr)
	if _, err := Start(other, env.manager); err == nil {
		t.Fatal("second provider claimed the bus name")
	}
}

type rebindCall struct {
	appID     string
	shortcuts []Shortcut
}

type fakeRebind struct {
	calls chan rebindCall
}

func (f *fakeRebind) RebindShortcuts(appID string, list []Shortcut) *dbus.Error {
	f.calls <- rebindCall{appID: appID, shortcuts: list}
	return nil
}

func TestRebind(t *testing.T) {
	env := newTestProvider(t)
	portal := connect(t, env.addr)
	recorder := &fakeRebind{calls: make(chan rebindCall, 1)}
	if err := portal.Export(recorder, rebindPath, rebindIface); err != nil {
		t.Fatal(err)
	}
	reply, err := portal.RequestName(portalBusName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("RequestName = %v, %v", reply, err)
	}
	if err := env.store.SetShortcuts("com.example.App", []store.Shortcut{
		{ID: "talk", Description: "Talk", Shortcuts: []string{"<Control>m"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.manager.SetShortcut("com.example.App", "talk", "Alt+T"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-recorder.calls:
		if got.appID != "com.example.App" || len(got.shortcuts) != 1 {
			t.Fatalf("rebind = %+v", got)
		}
		if s := optionsOf(t, got.shortcuts[0])["shortcuts"]; !reflect.DeepEqual(s, []string{"<Alt>t"}) {
			t.Errorf("rebound shortcuts = %v", s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("portal did not receive RebindShortcuts")
	}

	if err := env.manager.DeleteApp("com.example.App"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-recorder.calls:
		if got.appID != "com.example.App" || len(got.shortcuts) != 0 {
			t.Errorf("delete rebind = %+v, want empty", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("portal did not receive RebindShortcuts on delete")
	}
}
