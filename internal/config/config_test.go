package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func example() Profile {
	return Profile{Label: "开发机", Host: "2001:db8::1", User: "dev", Port: 2222, Color: "#3488aa"}
}
func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app", "settings.json")
	s, err := Load(path)
	if err != nil || !reflect.DeepEqual(s, Defaults()) {
		t.Fatal(s, err)
	}
	s.Profiles = append(s.Profiles, example())
	s.Size = 18
	s.ShowMenuBarIcon = true
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	bad := s
	bad.Profiles = append([]Profile{example()}, example())
	if err := Save(path, bad); err == nil {
		t.Fatal("accepted conflicting labels")
	}
	got, err := Load(path)
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatal(got, err)
	}
	f, err := os.Stat(path)
	if err != nil || f.Mode().Perm() != 0600 {
		t.Fatal(f, err)
	}
}
func TestBackup(t *testing.T) {
	ps := []Profile{example()}
	b, err := Export(ps)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Import(bytes.NewReader(b))
	if err != nil || !reflect.DeepEqual(got, ps) {
		t.Fatal(got, err)
	}
	for _, s := range []string{`{}`, `{"version":2,"profiles":[]}`, string(b) + `{}`, strings.Repeat(" ", maxBytes+1), `{"version":1,"profiles":[],"password":"abc"}`} {
		if _, err := Import(strings.NewReader(s)); err == nil {
			t.Fatal("accepted invalid backup")
		}
	}
}
func TestSSHArguments(t *testing.T) {
	p := example()
	cmd, err := p.Command()
	if err != nil || !reflect.DeepEqual(cmd, []string{"/usr/bin/ssh", "-p", "2222", "-l", "dev", "--", "2001:db8::1"}) {
		t.Fatal(cmd, err)
	}
	for _, host := range []string{"-v", "host name", "foo;bar", "host\n"} {
		p.Host = host
		if _, err := p.Command(); err == nil {
			t.Fatal(host)
		}
	}
}
