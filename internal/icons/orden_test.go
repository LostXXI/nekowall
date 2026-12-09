// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"fmt"
	"strings"
	"testing"
)

// Sacado de un std::unordered_map<std::string, int> de verdad (libstdc++): orden en que se recorre tras insertar
// «fichero ñ<i·7919>», con «.txt» si i no es múltiplo de 3.
var realOrders = []struct {
	n     int
	order string
}{
	{1, "0"},
	{5, "4 3 2 1 0"},
	{12, "10 9 7 6 8 5 11 4 3 2 1 0"},
	{13, "10 9 12 7 6 8 5 11 4 3 2 1 0"},
	{14, "13 0 1 3 4 2 6 5 7 12 11 8 9 10"},
	{30, "29 10 9 8 11 27 7 6 2 4 12 5 0 26 13 18 3 15 19 24 16 17 20 1 14 21 22 28 23 25"},
	{60, "59 25 28 21 14 1 20 51 16 24 19 52 15 3 17 44 18 41 13 35 43 26 0 5 49 2 6 56 7 42 55 27 4 53 23 11 39 8 34 9 22 10 29 30 54 31 37 32 33 36 38 12 40 46 47 48 45 50 57 58"},
	{150, "149 148 146 143 142 141 139 138 136 131 130 135 128 57 50 45 81 86 96 47 46 12 38 107 36 33 140 70 109 32 37 31 40 54 71 29 10 61 102 9 8 39 23 53 97 27 144 30 55 133 103 74 84 93 56 6 67 73 49 58 5 95 26 82 60 125 147 22 35 13 41 72 18 34 2 78 44 4 0 3 15 52 19 64 24 137 77 16 51 85 20 76 17 14 21 28 25 59 42 69 63 65 132 66 116 87 75 79 80 83 88 89 91 117 1 62 106 92 98 99 145 120 7 100 134 129 90 101 105 43 121 108 110 127 111 113 114 48 68 104 115 94 118 124 119 11 112 122 123 126"},
}

func TestUnorderedMapOrderIsTheRealOne(t *testing.T) {
	for _, c := range realOrders {
		var names []string
		index := map[string]int{}
		for i := range c.n {
			name := fmt.Sprintf("fichero ñ%d", i*7919)
			if i%3 != 0 {
				name += ".txt"
			}
			names = append(names, name)
			index[name] = i
		}
		var got []string
		for _, n := range unorderedMapOrder(names) {
			got = append(got, fmt.Sprint(index[n]))
		}
		if s := strings.Join(got, " "); s != c.order {
			t.Errorf("con %d:\n%s\nreal:\n%s", c.n, s, c.order)
		}
	}
}
