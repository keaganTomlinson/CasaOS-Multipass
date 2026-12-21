package multipass

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

const listFixture = `{
  "list": [
    {"name": "calm-squirrel", "state": "Running", "ipv4": ["10.218.69.109"], "release": "Ubuntu 26.04 LTS"},
    {"name": "primary", "state": "Stopped", "ipv4": [""], "release": "Ubuntu 24.04 LTS"}
  ]
}`

const infoFixture = `{
  "errors": [],
  "info": {
    "calm-squirrel": {
      "state": "Running",
      "ipv4": ["10.218.69.109"],
      "release": "Ubuntu 26.04 LTS",
      "cpu_count": 2,
      "memory": {"usage": 178364416, "total": 996544512},
      "disks": {"sda1": {"used": 2402924032, "total": 5120138752}}
    },
    "primary": {
      "state": "Stopped",
      "ipv4": [],
      "release": "Ubuntu 24.04 LTS",
      "cpu_count": "1",
      "memory": {"usage": 0, "total": 1073741824},
      "disks": [{"sda1": {"used": "0", "total": "5368709120"}}]
    }
  }
}`

const findFixture = `{
  "errors": [],
  "images": {
    "24.04": {"aliases": ["noble"], "os": "Ubuntu", "release": "24.04 LTS", "release_title": "Ubuntu 24.04 LTS", "remote": "release"},
    "26.04": {"aliases": ["resolute", "lts"], "os": "Ubuntu", "release": "26.04 LTS", "release_title": "Ubuntu 26.04 LTS", "remote": "release"},
    "debian": {"aliases": ["trixie"], "os": "Debian", "release": "Trixie", "remote": "release"}
  }
}`

type fakeHost struct {
	kvm       bool
	installed bool
	calls     []string
	fail      map[string]error
	out       map[string]string
}

func (f *fakeHost) client() *Client {
	c := New()
	c.stat = func(path string) (os.FileInfo, error) {
		switch path {
		case "/dev/kvm":
			if f.kvm {
				return fakeInfo{}, nil
			}
		case snapBinary:
			if f.installed {
				return fakeInfo{}, nil
			}
		}
		return nil, os.ErrNotExist
	}
	c.lookPath = func(name string) (string, error) {
		if name == "multipass" && f.installed {
			return "/usr/bin/multipass", nil
		}
		return "", os.ErrNotExist
	}
	c.run = func(_ context.Context, name string, args ...string) (string, error) {
		key := name + " " + strings.Join(args, " ")
		f.calls = append(f.calls, key)
		if err, ok := f.fail[argsKey(args)]; ok {
			return f.out[argsKey(args)], err
		}
		if err, ok := f.fail[key]; ok {
			return f.out[key], err
		}
		if out, ok := f.out[argsKey(args)]; ok {
			return out, nil
		}
		if out, ok := f.out[key]; ok {
			return out, nil
		}
		if len(args) > 0 {
			switch args[0] {
			case "list":
				return listFixture, nil
			case "info":
				return infoFixture, nil
			case "find":
				return findFixture, nil
			case "version":
				return "multipass  1.15.0\nmultipassd 1.15.0", nil
			}
		}
		return "", nil
	}
	return c
}

func argsKey(args []string) string {
	return strings.Join(args, " ")
}

type fakeInfo struct{}

func (fakeInfo) Name() string       { return "x" }
func (fakeInfo) Size() int64        { return 0 }
func (fakeInfo) Mode() os.FileMode  { return 0 }
func (fakeInfo) ModTime() time.Time { return time.Time{} }
func (fakeInfo) IsDir() bool        { return false }
func (fakeInfo) Sys() any           { return nil }

func TestValidName(t *testing.T) {
	for _, name := range []string{"a", "vm1", "calm-squirrel", "A1"} {
		if !ValidName(name) {
			t.Errorf("%q should be a name", name)
		}
	}
	for _, name := range []string{"", "-vm", "vm-", "1vm", "vm_1", "vm.1", "vm/1", "vm 1", "vm;rm", "../x", "vm$(id)", strings.Repeat("a", 64)} {
		if ValidName(name) {
			t.Errorf("%q should be refused", name)
		}
	}
}

func TestValidImageAndSizes(t *testing.T) {
	for _, image := range []string{"24.04", "lts", "debian", "core:core22", "daily:26.10"} {
		if !ValidImage(image) {
			t.Errorf("%q should be an image", image)
		}
	}
	for _, image := range []string{"", "-x", "img;id", "img/../x", "img name"} {
		if ValidImage(image) {
			t.Errorf("%q should be refused", image)
		}
	}
	if err := CheckMemory("1G"); err != nil {
		t.Fatal(err)
	}
	if err := CheckMemory("128M"); err == nil {
		t.Fatal("128M should be refused")
	}
	if err := CheckDisk("10G"); err != nil {
		t.Fatal(err)
	}
	if err := CheckDisk("512M"); err == nil {
		t.Fatal("512M disk should be refused")
	}
	if err := CheckCPUs(0); err != nil {
		t.Fatal(err)
	}
	if err := CheckCPUs(64); err == nil {
		t.Fatal("64 cpus should be refused")
	}
}

func TestParseListInfoFind(t *testing.T) {
	list, err := parseList(listFixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "calm-squirrel" || list[1].IPv4 != nil && len(list[1].IPv4) != 0 {
		t.Fatalf("list = %+v", list)
	}
	info, err := parseInfo(infoFixture)
	if err != nil {
		t.Fatal(err)
	}
	merged := mergeInfo(list, info)
	if merged[0].CPUs != 2 || merged[0].Memory == "" || merged[0].Disk == "" {
		t.Fatalf("merged = %+v", merged[0])
	}
	if merged[1].CPUs != 1 {
		t.Fatalf("string cpu_count: %+v", merged[1])
	}
	images, err := parseFind(findFixture)
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 3 || !imageAllowed(images, "lts") || imageAllowed(images, "nope") {
		t.Fatalf("images = %+v", images)
	}
}

func TestListMergesInfo(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true}
	got, err := host.client().List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].CPUs != 2 || got[0].IPv4[0] != "10.218.69.109" {
		t.Fatalf("%+v", got)
	}
}

func TestLaunchBuildsArgvAndRefusesUnknownImage(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true}
	c := host.client()
	err := c.Launch(context.Background(), LaunchRequest{Name: "lab", Image: "lts", CPUs: 2, Memory: "2G", Disk: "10G"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, call := range host.calls {
		if strings.Contains(call, "launch --name lab --cpus 2 --memory 2G --disk 10G lts") {
			found = true
		}
		if strings.Contains(call, ";") || strings.Contains(call, "|") {
			t.Fatalf("shell in call %q", call)
		}
	}
	if !found {
		t.Fatalf("calls = %v", host.calls)
	}
	if err := c.Launch(context.Background(), LaunchRequest{Name: "lab", Image: "nope"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown image: %v", err)
	}
	if err := c.Launch(context.Background(), LaunchRequest{Name: "bad;name"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad name: %v", err)
	}
}

func TestActionAndDelete(t *testing.T) {
	host := &fakeHost{kvm: true, installed: true}
	c := host.client()
	if err := c.Action(context.Background(), "lab", "stop", true); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), "lab"); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(host.calls, "\n")
	if !strings.Contains(joined, "stop --force lab") || !strings.Contains(joined, "delete lab") || !strings.Contains(joined, "purge") {
		t.Fatalf("calls = %v", host.calls)
	}
	if err := c.Action(context.Background(), "lab", "destroy", false); !errors.Is(err, ErrInvalid) {
		t.Fatalf("action: %v", err)
	}
}

func TestStatusWithoutKVMOrBinary(t *testing.T) {
	host := &fakeHost{}
	status := host.client().Status(context.Background())
	if status.Ready {
		t.Fatalf("%+v", status)
	}
}
