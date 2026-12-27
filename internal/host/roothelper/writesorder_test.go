package roothelper

import (
	"fmt"
	"testing"
	"time"
)

func TestWritesOrderTellsOrderFilesByContent(t *testing.T) {
	const id = "20260304T120000.000000Z-0123ab"
	service, timer, _ := Orders{}.paths(id)
	at := time.Date(2026, 3, 4, 12, 5, 0, 0, time.UTC)
	for path, content := range map[string]string{
		service: fmt.Sprintf(revertService, id),
		timer:   timerText(id, at, true),
	} {
		if !WritesOrder(path, []byte(content)) {
			t.Errorf("%s is not known", path)
		}
		if WritesOrder(path, []byte(content+"ExecStart=/tmp/x\n")) {
			t.Errorf("%s with a further line is known", path)
		}
	}
}
