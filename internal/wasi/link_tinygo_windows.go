// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build tinygo

package wasi

import "errors"

// hostLink: TinyGo 0.45's os has no Link on Windows, so path_link is ENOTSUP there.
func hostLink(oldname, newname string) error { return errors.ErrUnsupported }
