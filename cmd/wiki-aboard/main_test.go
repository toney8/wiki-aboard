package main

import (
	"slices"
	"testing"
)

func TestDropLoaderArg(t *testing.T) {
	for _, c := range []struct{ in, want []string }{
		{[]string{"./w", "/data/w", "serve", "a.pack"}, []string{"/data/w", "serve", "a.pack"}},
		{[]string{"/data/w", "serve", "/x/a.pack"}, []string{"/data/w", "serve", "/x/a.pack"}},
		{[]string{"w"}, []string{"w"}},
	} {
		if got := dropLoaderArg(slices.Clone(c.in)); !slices.Equal(got, c.want) {
			t.Errorf("dropLoaderArg(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
