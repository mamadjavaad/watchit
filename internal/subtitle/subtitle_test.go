package subtitle

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestParseUTF8BOMAndTags(t *testing.T) {
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("1\r\n00:00:01,000 --> 00:00:03,500\r\n<i>{\\an8}سلام</i> &amp; خوش آمدید\r\n\r\n")...)
	cues := ParseBytes(raw)
	if len(cues) != 1 {
		t.Fatalf("expected 1 cue, got %d", len(cues))
	}
	if cues[0].Start != 1.0 || cues[0].End != 3.5 {
		t.Fatalf("unexpected timing: %+v", cues[0])
	}
	if cues[0].Text != "سلام & خوش آمدید" {
		t.Fatalf("unexpected text: %q", cues[0].Text)
	}
	if got := ActiveAt(cues, 2.0); got != "سلام & خوش آمدید" {
		t.Fatalf("ActiveAt mismatch: %q", got)
	}
	if got := ActiveAt(cues, 5.0); got != "" {
		t.Fatalf("expected empty ActiveAt outside cue, got %q", got)
	}
}

func TestDecodeWindows1256Persian(t *testing.T) {
	// Encode Persian phrase using Windows-1256 bytes:
	// پ=0x81, چ=0x8D, ژ=0x8E, گ=0x90, ک=0x98, س=0xD3, ل=0xE1, ا=0xC7, م=0xE3, ر=0xD1, ا=0xC7, ب=0xC8, ه=0xE5
	// "سلام پاییز چرا ژاپن گربه کتاب" -> verify key Persian-specific CP1256 bytes decode accurately.
	cp1256 := []byte{
		'1', '\n',
		'0', '0', ':', '0', '0', ':', '0', '2', ',', '0', '0', '0', ' ', '-', '-', '>', ' ', '0', '0', ':', '0', '0', ':', '0', '5', ',', '0', '0', '0', '\n',
		0xD3, 0xE1, 0xC7, 0xE3, ' ', // سلام
		0x81, 0xC7, ' ',             // پا
		0x8D, 0xD1, 0xC7, ' ',       // چرا
		0x8E, 0xC7, 0x81, 0xE4, ' ', // ژاپن
		0x90, 0xD1, 0xC8, 0xE5, ' ', // گربه
		0x98, 0xCA, 0xC7, 0xC8,      // کتاب
		'\n', '\n',
	}
	cues := ParseBytes(cp1256)
	if len(cues) != 1 {
		t.Fatalf("expected 1 cue, got %d", len(cues))
	}
	want := "سلام پا چرا ژاپن گربه کتاب"
	if cues[0].Text != want {
		t.Fatalf("CP1256 decode mismatch:\n got: %q\nwant: %q", cues[0].Text, want)
	}
}

func TestParseUTF16LE(t *testing.T) {
	str := "1\n00:00:04,200 --> 00:00:06,000\nتست یونیکد\n\n"
	u16 := utf16.Encode([]rune(str))
	raw := make([]byte, 2+len(u16)*2)
	raw[0], raw[1] = 0xFF, 0xFE
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(raw[2+i*2:], v)
	}
	cues := ParseBytes(raw)
	if len(cues) != 1 || cues[0].Text != "تست یونیکد" {
		t.Fatalf("UTF-16LE parse failed: %+v", cues)
	}
}

func TestParseWebVTT(t *testing.T) {
	vtt := []byte("WEBVTT\n\nNOTE ignore me\n\n01:02.500 --> 01:05.000 align:center\nHello VTT\n\n")
	cues := ParseBytes(vtt)
	if len(cues) != 1 {
		t.Fatalf("expected 1 VTT cue, got %d", len(cues))
	}
	if cues[0].Start != 62.5 || cues[0].End != 65.0 || cues[0].Text != "Hello VTT" {
		t.Fatalf("unexpected VTT cue: %+v", cues[0])
	}
}
