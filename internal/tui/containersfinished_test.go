package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// finishedBackend is containersBackend with a migration that ran to its end in the own stack.
func finishedBackend() *fakeBackend {
	b := containersBackend()
	migrate := summary("demo-stack-migrate-1", "example.invalid/app:1.4.2", control.ContainerFinished, "exited", 0, 0)
	g := &b.containers.Groups[0]
	g.State, g.Containers = control.ContainerOK, []control.ContainerSummary{g.Containers[0], migrate}
	b.containerDetails[migrate.Name] = control.ContainerDetail{ContainerSummary: migrate, ID: "2123456789ab",
		Kind: control.ContainerKindOwn, Project: "demo-stack"}
	return b
}

func TestGoldenContainersFinished(t *testing.T) {
	goldenContainers(t, "containers.finished", finishedBackend, "go:containers")
}

// The languages order the groups differently, so the row is marked by its name.
func TestGoldenContainerDetailFinished(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range map[string][2]int{"narrow": {ctNarrow, ctNarrowRows}, "wide": {ctWide, ctWideRows}} {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, finishedBackend(), dim[0], dim[1])
				send(m, "go:containers")
				if !m.ctList.Select("demo-stack-migrate-1") {
					t.Fatal("no row of the finished container")
				}
				send(m, "enter")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "containers.detail.finished."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
