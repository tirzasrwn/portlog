package main

import "testing"

func TestFollowFilter(t *testing.T) {
	const (
		t1 = "2026-12-03T10:00:00.100000000Z"
		t2 = "2026-12-03T10:00:00.200000000Z"
		t3 = "2026-12-03T10:00:00.300000000Z"
	)

	tests := []struct {
		name  string
		first []string
		polls [][]string
		want  []string
	}{
		{
			name:  "first batch prints every line once",
			first: []string{t1 + " a", t1 + " b", t2 + " c"},
			want:  []string{"a", "b", "c"},
		},
		{
			name:  "boundary second is re-sent and not duplicated",
			first: []string{t1 + " a"},
			polls: [][]string{{t1 + " a", t2 + " b"}},
			want:  []string{"a", "b"},
		},
		{
			name:  "new lines sharing newest timestamp all print",
			first: []string{t2 + " first"},
			polls: [][]string{{t2 + " first", t2 + " second X", t2 + " second Y"}},
			want:  []string{"first", "second X", "second Y"},
		},
		{
			name:  "strictly newer line prints",
			first: []string{t1 + " a"},
			polls: [][]string{{t2 + " b"}},
			want:  []string{"a", "b"},
		},
		{
			name:  "older line is suppressed",
			first: []string{t2 + " b"},
			polls: [][]string{{t1 + " a"}},
			want:  []string{"b"},
		},
		{
			name:  "identical duplicates are consumed then replenished",
			first: []string{t1 + " x", t1 + " x"},
			polls: [][]string{
				{t1 + " x", t1 + " x"},            // boundary re-send: both consumed
				{t1 + " x", t1 + " x", t1 + " x"}, // one new copy prints
			},
			want: []string{"x", "x", "x"},
		},
		{
			name:  "two new identical copies in one poll at the boundary both print",
			first: []string{t1 + " old"},
			polls: [][]string{{t1 + " old", t1 + " new", t1 + " new"}},
			want:  []string{"old", "new", "new"},
		},
		{
			name:  "three new identical copies in one poll at the boundary all print",
			first: []string{t1 + " old"},
			polls: [][]string{{t1 + " old", t1 + " new", t1 + " new", t1 + " new"}},
			want:  []string{"old", "new", "new", "new"},
		},
		{
			name:  "multiple new identical copies beyond a known copy all print",
			first: []string{t1 + " x"},
			polls: [][]string{{t1 + " x", t1 + " x", t1 + " x"}},
			want:  []string{"x", "x", "x"},
		},
		{
			name:  "empty first batch then new lines",
			polls: [][]string{{t1 + " a", t1 + " b"}},
			want:  []string{"a", "b"},
		},
		{
			name:  "all-unparseable first batch keeps zero boundary",
			first: []string{"garbage one", "garbage two"},
			polls: [][]string{{t1 + " a"}},
			want:  []string{"garbage one", "garbage two", "a"},
		},
		{
			name:  "zero-time timestamp after empty first batch does not panic",
			polls: [][]string{{"0001-01-01T00:00:00Z zero"}},
			want:  []string{"zero"},
		},
		{
			name:  "newer timestamp resets boundary multiset",
			first: []string{t1 + " a"},
			polls: [][]string{
				{t2 + " b", t2 + " b"},
				{t2 + " b", t2 + " b"},
				{t2 + " b", t2 + " b", t2 + " c"},
			},
			want: []string{"a", "b", "b", "c"},
		},
		{
			name:  "unparseable lines pass through",
			first: []string{"garbage line"},
			polls: [][]string{{"garbage line", t1 + " a"}},
			want:  []string{"garbage line", "garbage line", "a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var f followFilter
			var got []string
			for _, line := range tt.first {
				got = append(got, f.prime(line))
			}
			for _, poll := range tt.polls {
				got = append(got, f.poll(poll)...)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %q, want %q", got, tt.want)
				}
			}
		})
	}
}
