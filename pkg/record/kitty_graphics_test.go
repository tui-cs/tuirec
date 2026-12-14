package record

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestKittyGraphicsQueryReply(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		body string
		id   string
	}{
		{"Terminal.Gui RGB", "a=q,i=8724,t=d,f=24,s=1,v=1;AAAA", "8724"},
		{"spec RGB", "i=31,s=1,v=1,a=q,t=d,f=24;AAAA", "31"},
		{"default RGBA", "v=1,a=q,s=1,i=4294967295;AAAAAA==", "4294967295"},
		{"missing ID", "a=q,f=24,s=1,v=1;AAAA", ""},
		{"zero ID", "a=q,i=0,f=24,s=1,v=1;AAAA", ""},
		{"ID overflow", "a=q,i=4294967296,f=24,s=1,v=1;AAAA", ""},
		{"duplicate ID", "a=q,i=1,i=2,f=24,s=1,v=1;AAAA", ""},
		{"display", "a=T,i=31,f=24,s=1,v=1;AAAA", ""},
		{"quiet", "a=q,i=31,q=1,f=24,s=1,v=1;AAAA", ""},
		{"file", "a=q,i=31,t=f,f=24,s=1,v=1;AAAA", ""},
		{"more chunks", "a=q,i=31,m=1,f=24,s=1,v=1;AAAA", ""},
		{"wrong pixel count", "a=q,i=31,f=24,s=2,v=1;AAAA", ""},
		{"invalid base64", "a=q,i=31,f=24,s=1,v=1;!!!!", ""},
		{"action in payload", "i=31;AAAA,a=q", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := ""
			if tt.id != "" {
				want = "\x1b_Gi=" + tt.id + ";OK\x1b\\"
			}
			if got := kittyGraphicsQueryReply(tt.body); got != want {
				t.Fatalf("reply = %q, want %q", got, want)
			}
		})
	}
}

func TestKittyGraphicsReplyPrecedesDA1(t *testing.T) {
	t.Parallel()

	const probe = "\x1b_Ga=q,i=8724,t=d,f=24,s=1,v=1;AAAA\x1b\\"
	const display = "\x1b_Ga=T,f=24,s=1,v=1;AAAA\x1b\\"
	for _, da1 := range []string{"\x1b[c", "\x1b[0c"} {
		output := display + probe + da1 + sixelPayload
		want := "\x1b_Gi=8724;OK\x1b\\" + string(da1Response)

		// Exercise every single read boundary, including the split before ST
		// and both queries arriving together.
		for split := 0; split <= len(output); split++ {
			readers := io.MultiReader(strings.NewReader(output[:split]), strings.NewReader(output[split:]))
			var replies bytes.Buffer
			reader := newSixelInterceptor(readers, &replies, 120, 30, 8, 18)
			got, err := io.ReadAll(reader)
			if err != nil || string(got) != output {
				t.Fatalf("split at %d: output = %q, err = %v", split, got, err)
			}
			if replies.String() != want {
				t.Fatalf("split at %d: replies = %q, want %q", split, replies.String(), want)
			}
		}
	}
}

func TestUnterminatedKittyGraphicsDoesNotSwallowDA1(t *testing.T) {
	t.Parallel()

	for _, body := range []string{"a=q,i=31;", strings.Repeat("A", 9000)} {
		var replies bytes.Buffer
		reader := newSixelInterceptor(strings.NewReader("\x1b_G"+body+"\x1b[c"), &replies, 120, 30, 8, 18)
		if _, err := io.ReadAll(reader); err != nil {
			t.Fatal(err)
		}
		if replies.String() != string(da1Response) {
			t.Fatalf("replies = %q, want %q", replies.String(), da1Response)
		}
	}
}
