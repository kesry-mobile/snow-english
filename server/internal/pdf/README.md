# internal/pdf

Vendored, dependency-free copy of the pure-Go PDF reader used to extract text
from uploaded `.pdf` files.

- Upstream: https://github.com/dslipak/pdf (merged code from
  https://github.com/rsc/pdf and https://github.com/ledongthuc/pdf)
- License: BSD-3-Clause (see `LICENSE` in this directory)
- Files copied: `ascii85.go`, `lex.go`, `name.go`, `page.go`, `ps.go`,
  `read.go`, `text.go` (package `pdf`). Upstream tests and `testdata/` are not
  vendored.
- Local change: `Reader.errorf` wraps its runtime format string so `go vet`'s
  printf check accepts the code under Go 1.24.

Only text-based PDFs are supported; scanned/image-only PDFs yield no text and
the importer reports that nothing was extracted. The package has no external
dependencies beyond the Go standard library.
