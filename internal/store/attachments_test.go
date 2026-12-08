package store

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanFilename(t *testing.T) {
	cases := map[string]string{
		"report.pdf":           "report.pdf",
		"../../etc/passwd":     "passwd",
		`C:\Users\me\a.txt`:    "a.txt",
		"":                     "file",
		"..":                   "file",
		".":                    "file",
		"   ":                  "file",
		"a\x00b.txt":           "ab.txt",
		"invoice\u202Egpj.exe": "invoicegpj.exe",
		".gitignore":           ".gitignore",
		"dir/":                 "dir",
	}
	for in, want := range cases {
		if got := CleanFilename(in); got != want {
			t.Errorf("CleanFilename(%q) = %q, want %q", in, got, want)
		}
	}
	long := CleanFilename(strings.Repeat("é", 300))
	if len(long) > MaxAttachmentNameLen || !utf8.ValidString(long) {
		t.Errorf("long name not trimmed safely: %d bytes", len(long))
	}
}

func TestCleanContentType(t *testing.T) {
	cases := map[string]string{
		"text/plain; charset=utf-8": "text/plain",
		"IMAGE/PNG":                 "image/png",
		"":                          defaultContentType,
		"garbage":                   defaultContentType,
		"text/html\r\nX: y":         defaultContentType,
	}
	for in, want := range cases {
		if got := CleanContentType(in); got != want {
			t.Errorf("CleanContentType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeAttachments(t *testing.T) {
	if err := NormalizeAttachments(make([]Attachment, MaxAttachments+1)); !errors.Is(err, ErrTooManyAttachments) {
		t.Errorf("want ErrTooManyAttachments, got %v", err)
	}
	big := []Attachment{{Data: make([]byte, 3<<20)}, {Data: make([]byte, 3<<20)}}
	if err := NormalizeAttachments(big); !errors.Is(err, ErrAttachmentsTooLarge) {
		t.Errorf("want ErrAttachmentsTooLarge, got %v", err)
	}
	ok := []Attachment{{Filename: "../x.txt", ContentType: "bad", Data: []byte("hi")}}
	if err := NormalizeAttachments(ok); err != nil {
		t.Fatal(err)
	}
	if ok[0].Filename != "x.txt" || ok[0].ContentType != defaultContentType {
		t.Errorf("not normalised: %+v", ok[0])
	}
}
