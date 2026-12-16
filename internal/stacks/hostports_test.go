package stacks

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func portsOf(t *testing.T, entries string) ([]HostPort, bool) {
	t.Helper()
	return PublishedHostPorts(stackWithPorts(t, entries))
}

func stackWithPorts(t *testing.T, entries string) Stack {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "web")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"compose.yaml": "services:\n  app:\n    image: registry.example.test/app:1.0.0\n    ports:\n" + entries, ".env": "WEB_PORT=8080\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list, err := Load(root)
	if err != nil || len(list) != 1 || list[0].Err != nil {
		t.Fatalf("load = %+v, %v", list, err)
	}
	return list[0]
}

func TestHostBindingsNameTheServiceAndTheAddress(t *testing.T) {
	st := stackWithPorts(t, "      - \"127.0.0.1:9000:9000\"\n      - \"${WEB_PORT}:80\"\n  debug:\n    image: x\n    profiles: [debug]\n    ports: [\"[::1]:9001-9002:1-2/udp\"]\n")
	want := []HostBinding{{HostPort{8080, 8080, "tcp"}, "app", "", false}, {HostPort{9000, 9000, "tcp"}, "app", "127.0.0.1", false}, {HostPort{9001, 9002, "udp"}, "debug", "[::1]", true}}
	if got, complete := HostBindings(st); !complete || !slices.Equal(got, want) {
		t.Errorf("bindings = %+v, complete %v", got, complete)
	}
	st.Env["COMPOSE_PROFILES"] = "debug"
	if got, _ := HostBindings(st); got[2].Profiled {
		t.Error("a profile that .env turns on does not count")
	}
}

func TestPublishedHostPorts(t *testing.T) {
	got, complete := portsOf(t, `      - "${WEB_PORT}:80"
      - "127.0.0.1:9000:9000"
      - "[::1]:9001:9001"
      - "0.0.0.0:53:53/udp"
      - "3000"
      - "7000-7002:7000-7002"
      - {target: 443, published: 8443, protocol: tcp}
      - {target: 444, published: "8444", host_ip: 127.0.0.1}
`)
	want := []HostPort{{53, 53, "udp"}, {7000, 7002, "tcp"}, {8080, 8080, "tcp"}, {8443, 8443, "tcp"}}
	if !complete || !slices.Equal(got, want) {
		t.Fatalf("ports = %v, complete %v; want %v", got, complete, want)
	}
}

// What cannot be read may be any port, so the list says that it is not complete.
func TestPublishedHostPortsOfAnUnreadableEntryAreIncomplete(t *testing.T) {
	for _, e := range []string{`"${MISSING_PORT}:80"`, `"abc:80"`, `{target: 80, published: "${MISSING_PORT}"}`, `"80:80/sctp"`} {
		if got, complete := portsOf(t, "      - "+e+"\n"); complete || len(got) != 0 {
			t.Errorf("%s: ports = %v, complete %v", e, got, complete)
		}
	}
}
