// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

package wasi

// WASI preview 1 rights, by bit (the spec's `rights` flags).
const (
	rightFdDatasync          = 1 << 0
	rightFdRead              = 1 << 1
	rightFdSeek              = 1 << 2
	rightFdFdstatSetFlags    = 1 << 3
	rightFdSync              = 1 << 4
	rightFdTell              = 1 << 5
	rightFdWrite             = 1 << 6
	rightFdAdvise            = 1 << 7
	rightFdAllocate          = 1 << 8
	rightPathCreateDirectory = 1 << 9
	rightPathCreateFile      = 1 << 10
	rightPathLinkSource      = 1 << 11
	rightPathLinkTarget      = 1 << 12
	rightPathOpen            = 1 << 13
	rightFdReaddir           = 1 << 14
	rightPathReadlink        = 1 << 15
	rightPathRenameSource    = 1 << 16
	rightPathRenameTarget    = 1 << 17
	rightPathFilestatGet     = 1 << 18
	rightPathFilestatSetSize = 1 << 19
	rightPathFilestatSetTime = 1 << 20
	rightFdFilestatGet       = 1 << 21
	rightFdFilestatSetSize   = 1 << 22
	rightFdFilestatSetTimes  = 1 << 23
	rightPathSymlink         = 1 << 24
	rightPathRemoveDirectory = 1 << 25
	rightPathUnlinkFile      = 1 << 26
	rightPollFdReadwrite     = 1 << 27
)

// allRights is every preview 1 right (the standard streams get it).
const allRights = 1<<29 - 1

// dirRights are what a directory fd can hold; fileRights what a regular file fd can. A preopen gets dirRights
// as its base and both as its inheriting rights; path_open gives the new fd what it asks for, narrowed to its
// parent's inheriting rights and to its type, as the legacy wasmtime host did.
const (
	dirRights = rightFdFdstatSetFlags | rightFdSync | rightFdAdvise | rightPathCreateDirectory |
		rightPathCreateFile | rightPathLinkSource | rightPathLinkTarget | rightPathOpen | rightFdReaddir |
		rightPathReadlink | rightPathRenameSource | rightPathRenameTarget | rightPathFilestatGet |
		rightPathFilestatSetSize | rightPathFilestatSetTime | rightFdFilestatGet | rightFdFilestatSetTimes |
		rightPathSymlink | rightPathRemoveDirectory | rightPathUnlinkFile | rightPollFdReadwrite
	fileRights = rightFdDatasync | rightFdRead | rightFdSeek | rightFdFdstatSetFlags | rightFdSync |
		rightFdTell | rightFdWrite | rightFdAdvise | rightFdAllocate | rightFdFilestatGet |
		rightFdFilestatSetSize | rightFdFilestatSetTimes | rightPollFdReadwrite
)

// fdflags bits.
const (
	fdflagAppend = 1 << 0
	fdflagDsync  = 1 << 1
	fdflagSync   = 1 << 4
)

// has reports whether the entry holds every right in want; a missing right is ENOTCAPABLE.
func (e *fdEntry) has(want uint64) bool { return e.base&want == want }
