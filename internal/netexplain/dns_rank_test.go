package netexplain

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestResolverRanking(t *testing.T) {
	names := []string{"a", "b", "c"}
	order := []string{}
	ops := make([]func(context.Context) error, 0, len(names))
	for _, name := range names {
		ops = append(ops, func(context.Context) error {
			order = append(order, name)
			if name == "b" {
				return errors.New("fixture failure")
			}
			return nil
		})
	}
	got := rankResolvers(t.Context(), "example.test.", names, ops)
	if !slices.Equal(order, []string{"a", "b", "c", "b", "c", "a", "c", "a", "b"}) {
		t.Fatal(order)
	}
	for i, result := range got.Results {
		if result.Name != names[i] || result.Summary.Attempted != 3 {
			t.Fatal(result)
		}
	}
	if got.Results[1].Summary.Failed != 3 || got.Results[1].Summary.Median != nil || got.Results[0].Summary.Succeeded != 3 {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got = rankResolvers(ctx, "example.test.", names, ops)
	if got.Results[0].Summary.Attempted != 0 {
		t.Fatal(got)
	}
}

func TestPublicDNSName(t *testing.T) {
	for _, raw := range []string{"my.local", "router.HOME.ARPA", "foo.internal", "x.lan", "x.localhost", "invalid"} {
		if _, err := publicDNSName(raw); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	if name, err := publicDNSName("example.com"); err != nil || name != "example.com." {
		t.Fatal(name, err)
	}
}
