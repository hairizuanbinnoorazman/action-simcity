package main

import (
	"fmt"
	"reflect"
	"testing"
)

func TestGoodsRouterSparseResetMatchesFreshQueries(t *testing.T) {
	for _, size := range supportedMapSizes {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			w := newWorld(size)
			y := size / 2
			for x := 21; x <= 45; x++ {
				put(t, w, x, y, "road")
			}
			for _, p := range []struct {
				x int
				k string
			}{{20, "power"}, {21, "water"}, {22, "farm"}, {23, "factory"}, {24, "home"}, {26, "shop"}, {35, "factory"}} {
				put(t, w, p.x, y-1, p.k)
			}
			put(t, w, 40, y-1, "road")
			put(t, w, 41, y-1, "road")
			put(t, w, 40, y-3, "cargoAirport")
			for x := 74; x <= 76; x++ {
				put(t, w, x, y, "road")
			}
			put(t, w, 74, y-1, "shop")
			put(t, w, 30, y, "rail")
			for x := 32; x <= 34; x++ {
				put(t, w, x, y, "avenue")
			}
			left, right, shop, airport, island := (y-1)*size+23, (y-1)*size+35, (y-1)*size+26, (y-3)*size+40, (y-1)*size+74
			a := Analyze(w)
			if !a.Status[left].Active || !a.Status[right].Active {
				t.Fatal("sources not operational")
			}
			router := newGoodsRouter(w)
			for _, car := range []bool{false, true, false} {
				router.car = car
				for _, pair := range [][2]int{{left, shop}, {right, airport}, {left, island}, {airport, left}, {left, shop}} {
					fresh := newGoodsRouter(w)
					fresh.car = car
					expected, time := fresh.path(pair[0], pair[1])
					actual, actualTime := router.path(pair[0], pair[1])
					if !reflect.DeepEqual(actual, expected) {
						t.Fatalf("reused path changed: %v != %v", actual, expected)
					}
					closeNumber(t, actualTime, time)
				}
				cases := []struct {
					stocks  []GoodsStock
					to      int
					purpose string
					only    int
				}{
					{[]GoodsStock{{left, "factory", 8}, {right, "factory", 9}}, shop, "shop", -1},
					{nil, shop, "shop", -1},
					{[]GoodsStock{{right, "factory", 9}}, shop, "shop", -1},
					{[]GoodsStock{{left, "factory", 8}, {right, "factory", 9}}, airport, "air export", right},
					{[]GoodsStock{{left, "factory", 8}}, island, "shop", -1},
					{[]GoodsStock{{left, "factory", 8}, {right, "factory", 9}}, shop, "shop", right},
				}
				for _, c := range cases {
					w.GoodsStocks = c.stocks
					w.Goods = 100
					fresh := newGoodsRouter(w)
					fresh.car = car
					origin, path, minutes := fresh.nearestReference(a, c.to, c.purpose, c.only)
					got, route, elapsed := router.nearest(a, c.to, c.purpose, c.only)
					if got != origin || !reflect.DeepEqual(route, path) {
						t.Fatalf("stale origin/target state: origin %d/%d route %v/%v", got, origin, route, path)
					}
					closeNumber(t, elapsed, minutes)
					// Exercise path targets after origin searches and stock compaction.
					expected, time := fresh.path(right, shop)
					actual, actualTime := router.path(right, shop)
					if !reflect.DeepEqual(actual, expected) {
						t.Fatal("origin search leaked into later path")
					}
					closeNumber(t, actualTime, time)
				}
			}
		})
	}
}
