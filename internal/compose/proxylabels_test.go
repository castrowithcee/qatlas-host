package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const proxyID = "aaaaaaaaaaaa"

// simService is a service of a compose file: its labels and the networks it names, by the name Docker has for them.
type simService struct {
	labels   map[string]string
	networks []string
	mode     string
}

// simContainer is a container of the simulated engine.
type simContainer struct {
	project  string
	labels   map[string]string
	networks []string
}

// labelEngine simulates what Up and SyncProxy ask of docker: the networks, and the containers a rollout makes from the
// services of a stack and the file of qhost for them.
type labelEngine struct {
	t        *testing.T
	mu       sync.Mutex
	stacks   map[string]map[string]simService
	networks map[string]bool
	conts    map[string]*simContainer
	failUp   bool
	calls    []string
}

func (e *labelEngine) Run(_ context.Context, c Command) (Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, strings.Join(c.Args, " "))
	out := ""
	switch {
	case c.Args[0] == "compose":
		project := filepath.Base(c.Dir)
		if commandVerb(c.Args) == "config" {
			out = e.config(project)
		} else if commandVerb(c.Args) == "up" {
			if e.failUp {
				return Result{}, &ExitError{Code: 1}
			}
			e.up(project, c.Args)
		}
	case c.Args[0] == "ps":
		out = e.ps(c.Args)
	case c.Args[1] == "ls":
		name := strings.TrimSuffix(strings.TrimPrefix(c.Args[3], "name=^"), "$")
		if e.networks[name] {
			out = name + "\n"
		}
	case c.Args[1] == "create":
		e.networks[c.Args[len(c.Args)-1]] = true
	case c.Args[1] == "rm":
		delete(e.networks, c.Args[2])
	case c.Args[1] == "connect":
		if !e.networks[c.Args[2]] {
			return Result{}, &ExitError{Code: 1}
		}
		e.conts[c.Args[3]].networks = append(e.conts[c.Args[3]].networks, c.Args[2])
	case c.Args[1] == "disconnect":
		p := e.conts[c.Args[3]]
		p.networks = slices.DeleteFunc(p.networks, func(n string) bool { return n == c.Args[2] })
	}
	if c.Stdout != nil {
		_, _ = io.WriteString(c.Stdout, out)
		return Result{}, nil
	}
	return Result{Output: []byte(out)}, nil
}

func (e *labelEngine) config(project string) string {
	services, nets := map[string]any{}, map[string]any{"default": map[string]string{"name": project + "_default"}}
	for name, s := range e.stacks[project] {
		svc := map[string]any{"labels": s.labels}
		if s.mode != "" {
			svc["network_mode"] = s.mode
		} else {
			in := map[string]any{}
			for _, n := range s.networks {
				in[n], nets[n] = nil, map[string]any{"name": n, "external": true}
			}
			if len(in) == 0 {
				in["default"] = nil
			}
			svc["networks"] = in
		}
		services[name] = svc
	}
	b, err := json.Marshal(map[string]any{"services": services, "networks": nets})
	if err != nil {
		e.t.Error(err)
	}
	return string(b)
}

// up makes the containers of the project anew, with what the file for the labels adds.
func (e *labelEngine) up(project string, args []string) {
	maps.DeleteFunc(e.conts, func(_ string, c *simContainer) bool { return c.project == project })
	var extra struct {
		Services map[string]struct {
			Labels   map[string]string
			Networks map[string]any
		}
		Networks map[string]struct{ External bool }
	}
	for _, a := range args {
		if strings.Contains(a, "label-networks") {
			data, err := os.ReadFile(a)
			if err == nil {
				err = yaml.Unmarshal(data, &extra)
			}
			if err != nil {
				e.t.Error(err)
			}
		}
	}
	for name, s := range e.stacks[project] {
		c := &simContainer{project: project, labels: map[string]string{}, networks: slices.Clone(s.networks)}
		maps.Copy(c.labels, s.labels)
		maps.Copy(c.labels, extra.Services[name].Labels)
		for n := range extra.Services[name].Networks {
			if n == "default" {
				n = project + "_default"
			} else if !extra.Networks[n].External || !e.networks[n] {
				e.t.Errorf("%s joins %s, which is not external or not there", name, n)
			}
			c.networks = append(c.networks, n)
		}
		id := project + "-" + name
		if project == "traefik" {
			id = proxyID
		}
		e.conts[id] = c
	}
}

func (e *labelEngine) ps(args []string) string {
	filter, out := args[slices.Index(args, "--filter")+1], ""
	for _, id := range slices.Sorted(maps.Keys(e.conts)) {
		c := e.conts[id]
		switch net, byNet := strings.CutPrefix(filter, "network="); {
		case byNet && slices.Contains(c.networks, net):
			out += id + "\n"
		case filter == "label=traefik.enable=true" && c.labels["traefik.enable"] == "true":
			out += fmt.Sprintf("%s\t%s\t%s\n", c.project, c.labels["traefik.docker.network"], strings.Join(c.networks, ","))
		case strings.HasPrefix(filter, "label=com.docker.compose.project.working_dir=") && c.project == "traefik":
			out += id + "\t" + strings.Join(c.networks, ",") + "\n"
		}
	}
	return out
}

// labelWorld is an engine with the Traefik of qhost, which reads labels, and the executor for it.
type labelWorld struct {
	*labelEngine
	x    *Executor
	root string
	log  *fakeLog
}

var webLabels = map[string]string{"traefik.enable": "true", "traefik.http.routers.web.rule": "Host(`app.example.org`)"}

func newLabelWorld(t *testing.T) *labelWorld {
	t.Helper()
	root := t.TempDir()
	e := &labelEngine{t: t, stacks: map[string]map[string]simService{"traefik": {"traefik": {}}}, networks: map[string]bool{}, conts: map[string]*simContainer{}}
	w := &labelWorld{labelEngine: e, root: root, log: &fakeLog{}}
	w.x = &Executor{Runner: e, Env: []string{"PATH=/bin"}, Joins: appnet.Open(t.TempDir()), ProxyDir: filepath.Join(root, "traefik")}
	w.write("traefik", "compose.yaml", "services:\n  traefik:\n    image: traefik\n")
	w.labels(true)
	w.up("traefik")
	return w
}

func (w *labelWorld) write(stack, name, content string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Join(w.root, stack), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.root, stack, name), []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// labels sets whether the configuration of the proxy reads labels.
func (w *labelWorld) labels(on bool) {
	conf := "providers:\n  file: {}\n"
	if on {
		conf += "  docker:\n    endpoint: \"" + routes.LabelsEndpoint + "\"\n"
	}
	w.write("traefik", "traefik.yml", conf)
}

func (w *labelWorld) stack(name string) stacks.Stack {
	return stacks.Stack{Name: name, Folder: name, Dir: filepath.Join(w.root, name), ComposeFiles: []string{"compose.yaml"}}
}

// define gives the stack its services and the compose file that qhost reads for the joins of routes.
func (w *labelWorld) define(name string, services map[string]simService) {
	w.stacks[name] = services
	text := "services:\n"
	for _, s := range slices.Sorted(maps.Keys(services)) {
		text += "  " + s + ":\n    image: demo\n"
	}
	w.write(name, "compose.yaml", text)
}

func (w *labelWorld) up(name string) {
	w.t.Helper()
	if err := w.x.Up(context.Background(), w.stack(name), w.log); err != nil {
		w.t.Fatalf("up %s: %v", name, err)
	}
}

func (w *labelWorld) want(when, id string, networks ...string) {
	w.t.Helper()
	got := slices.Sorted(slices.Values(w.conts[id].networks))
	if !slices.Equal(got, slices.Sorted(slices.Values(networks))) {
		w.t.Errorf("%s: %s is in %v, want %v", when, id, got, networks)
	}
}

func TestLabelsJoinAStackToTheProxyAndEndTheJoinWithThem(t *testing.T) {
	w := newLabelWorld(t)
	w.define("shop", map[string]simService{"web": {labels: webLabels}, "db": {}})
	w.define("blog", map[string]simService{"web": {labels: webLabels, networks: []string{"blog_front"}}})
	w.up("shop")
	w.up("blog")
	w.want("labels", "shop-web", "shop_default", "qhost-proxy-shop")
	w.want("labels", "shop-db")
	w.want("labels", "blog-web", "blog_front", "qhost-proxy-blog")
	w.want("labels", proxyID, "qhost-proxy-shop", "qhost-proxy-blog")
	if l := w.conts["shop-web"].labels["traefik.docker.network"]; l != "qhost-proxy-shop" {
		t.Errorf("the network for Traefik is %q", l)
	}

	w.define("shop", map[string]simService{"web": {}, "db": {}})
	w.failUp = true
	if err := w.x.Up(context.Background(), w.stack("shop"), w.log); err == nil {
		t.Fatal("the rollout did not fail")
	}
	w.want("a failed rollout", proxyID, "qhost-proxy-shop", "qhost-proxy-blog")
	w.failUp = false
	w.up("shop")
	w.want("without labels", "shop-web")
	w.want("without labels", proxyID, "qhost-proxy-blog")
	if w.networks["qhost-proxy-shop"] || !w.networks["qhost-proxy-blog"] {
		t.Errorf("networks %v", w.networks)
	}
	calls := len(w.calls)
	w.up("shop")
	for _, c := range w.calls[calls:] {
		if strings.HasPrefix(c, "network") {
			t.Errorf("a stack without labels still asks for networks: %s", c)
		}
	}
}

func TestAStartThatCreatesContainersJoinsThemForTheirLabels(t *testing.T) {
	w := newLabelWorld(t)
	w.define("shop", map[string]simService{"web": {labels: webLabels}})
	if err := w.x.Create(context.Background(), w.stack("shop"), w.log); err != nil {
		t.Fatal(err)
	}
	w.want("a start", "shop-web", "shop_default", "qhost-proxy-shop")
	w.want("a start", proxyID, "qhost-proxy-shop")
}

func TestLabelsLeaveANetworkOfTheUserAlone(t *testing.T) {
	w := newLabelWorld(t)
	own := maps.Clone(webLabels)
	own["traefik.docker.network"] = "edge"
	w.define("shop", map[string]simService{
		"web":  {labels: own, networks: []string{"edge"}},
		"host": {labels: webLabels, mode: "host"},
		"off":  {labels: map[string]string{"traefik.enable": "false"}},
	})
	w.up("shop")
	w.want("own network", "shop-web", "edge")
	w.want("own network", proxyID)
	if len(w.networks) != 0 || w.x.Joins.HasLabels(w.stack("shop")) {
		t.Errorf("qhost made networks %v", w.networks)
	}
}

// A join in the compose file of the user has no alias but the right network, so only the label is added.
func TestLabelsUseTheJoinTheComposeFileHolds(t *testing.T) {
	w := newLabelWorld(t)
	w.define("shop", map[string]simService{"web": {labels: webLabels, networks: []string{"qhost-proxy-shop"}}})
	w.up("shop")
	w.want("join of the user", "shop-web", "qhost-proxy-shop")
	w.want("join of the user", proxyID, "qhost-proxy-shop")
}

func TestARouteKeepsTheNetworkWhenTheLabelsGo(t *testing.T) {
	w := newLabelWorld(t)
	w.define("shop", map[string]simService{"web": {labels: webLabels}})
	w.up("shop")
	if err := w.x.Joins.Set(w.stack("shop"), "web"); err != nil {
		t.Fatal(err)
	}
	if found, note, err := w.x.RemoveProxyNetwork(context.Background(), w.stack("shop"), w.log); found || note == "" || err != nil {
		t.Errorf("the network of the labels was removed: %v %q %v", found, note, err)
	}
	w.define("shop", map[string]simService{"web": {}})
	w.write("traefik", routes.OverrideFile, string(routes.RenderOverride("traefik", []string{"shop"})))
	w.up("shop")
	w.want("route", proxyID, "qhost-proxy-shop")
	if !w.networks["qhost-proxy-shop"] {
		t.Error("the network of the route is gone")
	}
}

func TestTheProxyGetsItsNetworksBack(t *testing.T) {
	w := newLabelWorld(t)
	delete(w.conts, proxyID)
	w.define("shop", map[string]simService{"web": {labels: webLabels}})
	w.define("blog", map[string]simService{"web": {labels: webLabels}})
	w.up("shop")
	w.up("blog")
	w.up("traefik")
	w.want("proxy rolled out later", proxyID, "qhost-proxy-shop", "qhost-proxy-blog")
	w.conts[proxyID].networks = nil // made anew by hand
	if err := w.x.SyncProxy(context.Background(), w.log); err != nil {
		t.Fatal(err)
	}
	w.want("proxy made anew by hand", proxyID, "qhost-proxy-shop", "qhost-proxy-blog")

	// A stopped proxy would not start again with a network that is gone.
	if err := (&Deployer{Exec: w.x}).ForgetLabels(context.Background(), w.stack("shop"), w.log); err != nil {
		t.Fatal(err)
	}
	w.want("stack removed", proxyID, "qhost-proxy-blog")
	if w.x.Joins.HasLabels(w.stack("shop")) {
		t.Error("the file of a removed stack stays")
	}
}

func TestAContainerSpeaksOnlyForTheNetworkOfItsStack(t *testing.T) {
	w := newLabelWorld(t)
	w.networks["qhost-proxy-shop"] = true
	other := map[string]string{"traefik.enable": "true", "traefik.docker.network": "qhost-proxy-shop"}
	w.define("blog", map[string]simService{"web": {labels: other, networks: []string{"qhost-proxy-shop"}}})
	w.up("blog")
	if err := w.x.SyncProxy(context.Background(), w.log); err != nil {
		t.Fatal(err)
	}
	w.want("network of another stack", proxyID)
}

func TestTurningTheLabelsOnAndOffTakesEffectWithTheNextRollout(t *testing.T) {
	w := newLabelWorld(t)
	w.labels(false)
	w.define("shop", map[string]simService{"web": {labels: webLabels}})
	w.up("shop")
	w.up("traefik")
	w.want("off", "shop-web")
	w.want("off", proxyID)
	if len(w.networks) != 0 || strings.Contains(strings.Join(w.calls, "\n"), "network connect") {
		t.Errorf("a proxy without labels was changed: %v", w.networks)
	}
	w.labels(true)
	w.up("traefik")
	w.want("on, stack not rolled out", proxyID)
	w.up("shop")
	w.want("on", proxyID, "qhost-proxy-shop")
	w.labels(false)
	w.up("traefik")
	w.up("shop")
	w.want("off again", "shop-web")
	if len(w.networks) != 0 || w.x.Joins.HasLabels(w.stack("shop")) {
		t.Errorf("left behind: %v", w.networks)
	}
}

func TestRolloutsAtTheSameTimeLeaveNoStackBehind(t *testing.T) {
	w := newLabelWorld(t)
	names := []string{"one", "two", "three", "four"}
	want := make([]string, 0, len(names))
	for _, n := range names {
		w.define(n, map[string]simService{"web": {labels: webLabels}})
		want = append(want, "qhost-proxy-"+n)
	}
	var wg sync.WaitGroup
	for _, n := range append(names, "traefik") {
		wg.Go(func() {
			if err := w.x.Up(context.Background(), w.stack(n), &fakeLog{}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	w.want("at the same time", proxyID, want...)
	for _, n := range names {
		w.want("at the same time", n+"-web", n+"_default", "qhost-proxy-"+n)
	}
}

// The engine of a rootless user has no proxy of qhost, and a project that is no stack is not for it: labels there change
// no call.
func TestAnEngineWithoutTheProxyIgnoresLabels(t *testing.T) {
	w := newLabelWorld(t)
	w.x.ProxyDir = ""
	w.define("shop", map[string]simService{"web": {labels: webLabels}})
	calls := len(w.calls)
	w.up("shop")
	w.x.ProxyDir = filepath.Join(w.root, "traefik")
	if err := (&Deployer{Exec: w.x}).ProjectUp(context.Background(), w.stack("shop"), w.log); err != nil {
		t.Fatal(err)
	}
	if got := w.calls[calls:]; len(got) != 2 || strings.Contains(got[0], "label-networks") {
		t.Errorf("calls %q", got)
	}
}
