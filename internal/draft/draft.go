// Package draft holds a script that keeps a half-finished form. The kept demo
// uses it, so it is put through every mishap on each test run.
package draft

import _ "embed"

//go:embed keep.js
var Script string
