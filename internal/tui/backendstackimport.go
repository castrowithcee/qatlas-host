package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// StackImportBackend is what the import of a stack needs of a Backend: the preview of 'qhost stack import', read as the
// user of the interface. It needs the right to read the file, not root, and changes nothing. An empty folder is /srv/<stack>.
type StackImportBackend interface {
	StackImportPreview(ctx context.Context, file, passphrase, folder string) (stackimport.Preview, error)
}
