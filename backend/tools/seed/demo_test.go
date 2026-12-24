package main

import (
	"slices"
	"testing"
)

// featuredLimit is shop.FeaturedLimit: an online shop shows at most this
// many featured products.
const featuredLimit = 8

func TestFeaturedPicks(t *testing.T) {
	names := map[string]bool{}
	mainCount := 0
	for _, p := range mintoMartData().products {
		names[p.name] = true
		if p.featured {
			mainCount++
		}
	}
	if mainCount == 0 || mainCount > featuredLimit {
		t.Errorf("main store: %d featured products, want 1 to %d", mainCount, featuredLimit)
	}
	if n := len(branchFeatured); n == 0 || n > featuredLimit {
		t.Errorf("second store: %d featured products, want 1 to %d", n, featuredLimit)
	}
	seen := map[string]bool{}
	for _, n := range branchFeatured {
		if seen[n] {
			t.Errorf("%q is featured twice in the second store", n)
		}
		seen[n] = true
		if !slices.Contains(branchStockNames, n) {
			t.Errorf("%q is featured in the second store but not stocked there", n)
		}
	}
	for _, n := range branchStockNames {
		if !names[n] {
			t.Errorf("%q is stocked in the second store but is not a Minto Mart product", n)
		}
	}
}
