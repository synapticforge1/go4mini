// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// Test input for the go4mini VM: encoding/json, reflect, maps, sorting, interfaces.
package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

type Item struct {
	Name  string            `json:"name"`
	Price float64           `json:"price"`
	Tags  []string          `json:"tags,omitempty"`
	Attrs map[string]any    `json:"attrs"`
	Next  *Item             `json:"next,omitempty"`
	Count map[string]uint16 `json:"count"`
}

type Shape interface{ Area() float64 }
type Rect struct{ W, H float64 }
type Circle struct{ R float64 }

func (r Rect) Area() float64   { return r.W * r.H }
func (c Circle) Area() float64 { return 3 * c.R * c.R }
func (r Rect) Scale(k float64) Rect {
	return Rect{r.W * k, r.H * k}
}

func main() {
	it := Item{Name: "widget", Price: 9.99, Tags: []string{"a", "b"}, Attrs: map[string]any{"z": 1, "a": true, "m": nil},
		Next: &Item{Name: "inner", Count: map[string]uint16{"x": 3}}, Count: map[string]uint16{"k": 65535}}
	b, err := json.Marshal(it)
	fmt.Println(string(b), err)
	var back Item
	err = json.Unmarshal(b, &back)
	fmt.Println(back.Name, back.Price, back.Tags, back.Next.Name, back.Next.Count["x"], back.Attrs["a"], err)
	var generic map[string]any
	_ = json.Unmarshal([]byte(`{"n":1.5,"s":"x","l":[1,"two",null,{"k":false}]}`), &generic)
	keys := make([]string, 0, len(generic))
	for k := range generic {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%s=%v (%T)\n", k, generic[k], generic[k])
	}

	shapes := []Shape{Rect{2, 3}, Circle{1}, Rect{1, 1}}
	sort.Slice(shapes, func(i, j int) bool { return shapes[i].Area() < shapes[j].Area() })
	for _, s := range shapes {
		fmt.Printf("%T %v\n", s, s.Area())
	}
	v := reflect.ValueOf(Rect{2, 5})
	m := v.MethodByName("Scale")
	out := m.Call([]reflect.Value{reflect.ValueOf(3.0)})
	fmt.Println(out[0].Interface(), v.NumField(), v.Type().Field(1).Name, v.Kind())

	var sb strings.Builder
	for i := 0; i < 5; i++ {
		fmt.Fprintf(&sb, "[%d]", i)
	}
	fmt.Println(sb.String(), strings.ToUpper("mixed Case"), strings.Fields(" a  b c "))
}
