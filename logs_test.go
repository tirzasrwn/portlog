package main

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// frame builds one Docker multiplexed frame: streamType(1) + padding(3) + size(4) + payload.
func frame(stream byte, payload string) []byte {
	b := make([]byte, 8+len(payload))
	b[0] = stream
	binary.BigEndian.PutUint32(b[4:8], uint32(len(payload)))
	copy(b[8:], payload)
	return b
}

func TestParseLogBody(t *testing.T) {
	tests := []struct {
		name string
		body []byte
		want []string
	}{
		{
			name: "json array",
			body: []byte(`["one","two"]`),
			want: []string{"one", "two"},
		},
		{
			name: "empty body",
			body: nil,
			want: nil,
		},
		{
			name: "one multiplexed frame with two lines",
			body: frame(1, "line one\nline two\n"),
			want: []string{"line one", "line two"},
		},
		{
			name: "split line across frames has no inserted newline",
			body: append(frame(1, "hello "), frame(1, "world\n")...),
			want: []string{"hello world"},
		},
		{
			name: "raw tty body is not treated as framing",
			body: []byte("plain text line one\nplain text line two\n"),
			want: []string{"plain text line one", "plain text line two"},
		},
		{
			name: "frame size larger than remaining body",
			body: []byte{1, 0, 0, 0, 0, 0, 0, 99, 'h', 'i'},
			want: []string{"\x01\x00\x00\x00\x00\x00\x00c" + "hi"},
		},
		{
			name: "stdout and stderr keep delivered order",
			body: append(append(frame(1, "out1\n"), frame(2, "err1\n")...), frame(1, "out2\n")...),
			want: []string{"out1", "err1", "out2"},
		},
		{
			name: "interior empty lines kept, final newline adds none",
			body: frame(1, "a\n\nb\n"),
			want: []string{"a", "", "b"},
		},
		{
			name: "trailing partial line without newline is kept",
			body: frame(1, "a\nb"),
			want: []string{"a", "b"},
		},
		{
			name: "valid frame plus garbage tail keeps the frame",
			body: append(frame(1, "good\n"), 0xde, 0xad, 0xbe),
			want: []string{"good", "\xde\xad\xbe"},
		},
		{
			name: "valid frame plus partial header tail keeps the frame",
			body: append(frame(1, "good\n"), 1, 0, 0, 0, 0, 2),
			want: []string{"good", "\x01\x00\x00\x00\x00\x02"},
		},
		{
			name: "zero-size frames only fall back to raw",
			body: make([]byte, 8),
			want: []string{"\x00\x00\x00\x00\x00\x00\x00\x00"},
		},
		{
			name: "zero-size frame before a payload frame is accepted",
			body: append(frame(1, ""), frame(1, "a\n")...),
			want: []string{"a"},
		},
		{
			name: "invalid stream type falls back to raw",
			body: []byte{9, 0, 0, 0, 0, 0, 0, 2, 'h', 'i'},
			want: []string{"\t\x00\x00\x00\x00\x00\x00\x02hi"},
		},
		{
			name: "nonzero padding falls back to raw",
			body: []byte{1, 7, 0, 0, 0, 0, 0, 2, 'h', 'i'},
			want: []string{"\x01\x07\x00\x00\x00\x00\x00\x02hi"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseLogBody(tc.body)
			if err != nil {
				t.Fatalf("parseLogBody: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("lines = %q, want %q", got, tc.want)
			}
		})
	}
}
