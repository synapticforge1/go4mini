// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build !linux || tinygo

package wasi

import (
	"errors"
	"time"
)

// lchtimes: setting a symlink's own times needs utimensat on a held directory, written for Linux built by Go
// only (lchtimes_linux.go). Elsewhere it is ENOTSUP, rather than changing what the link points to.
func lchtimes(t target, atime, mtime time.Time) error { return errors.ErrUnsupported }
