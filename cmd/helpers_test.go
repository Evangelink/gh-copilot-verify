package cmd

import (
	"flag"
	"reflect"
	"testing"
)

func TestReorderFlagsFirst(t *testing.T) {
	t.Parallel()

	newFS := func() *flag.FlagSet {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.Bool("last", false, "")
		fs.Bool("verbose", false, "")
		fs.String("out", "", "")
		fs.Int("n", 0, "")
		return fs
	}

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "already flags first",
			args: []string{"--out=foo.html", "abc123"},
			want: []string{"--out=foo.html", "abc123"},
		},
		{
			name: "flag after positional with equals",
			args: []string{"abc123", "--out=foo.html"},
			want: []string{"--out=foo.html", "abc123"},
		},
		{
			name: "flag after positional with space-separated value",
			args: []string{"abc123", "--out", "foo.html"},
			want: []string{"--out", "foo.html", "abc123"},
		},
		{
			name: "bool flag does not steal next arg",
			args: []string{"--last", "abc123"},
			want: []string{"--last", "abc123"},
		},
		{
			name: "bool flag interleaved",
			args: []string{"abc123", "--last", "--verbose"},
			want: []string{"--last", "--verbose", "abc123"},
		},
		{
			name: "double-dash terminates flag parsing",
			args: []string{"--out=foo.html", "--", "--not-a-flag"},
			want: []string{"--out=foo.html", "--not-a-flag"},
		},
		{
			name: "unknown flag treated as value-bearing (safe default)",
			args: []string{"--unknown", "v", "abc"},
			want: []string{"--unknown", "v", "abc"},
		},
		{
			name: "int flag with space value",
			args: []string{"abc", "-n", "5"},
			want: []string{"-n", "5", "abc"},
		},
		{
			name: "empty",
			args: nil,
			want: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reorderFlagsFirst(newFS(), tc.args)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("reorderFlagsFirst(%v) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
