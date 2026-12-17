// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Test input for the go4mini VM: text/template (reflection-heavy: method calls by name).
package main

import (
	"os"
	"text/template"
)

type User struct {
	Name  string
	Roles []string
}

func (u User) Greeting() string { return "Hello, " + u.Name }

const tpl = `{{.Greeting}}!
{{range $i, $r := .Roles}}{{if $i}}, {{end}}{{$r | printf "%q"}}{{end}}
{{len .Roles}} roles; upper: {{upper .Name}}
`

func main() {
	t := template.Must(template.New("t").Funcs(template.FuncMap{
		"upper": func(s string) string {
			b := []byte(s)
			for i, c := range b {
				if c >= 'a' && c <= 'z' {
					b[i] = c - 32
				}
			}
			return string(b)
		},
	}).Parse(tpl))
	if err := t.Execute(os.Stdout, User{Name: "ada", Roles: []string{"admin", "dev"}}); err != nil {
		panic(err)
	}
}
