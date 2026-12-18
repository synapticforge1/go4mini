// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

//go:build tinygo && !windows

package wasi

import "os"

func hostLink(oldname, newname string) error { return os.Link(oldname, newname) }
