package commands

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/google/uuid"
)

var fixedExportTime = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

func TestExportRoundTrip(t *testing.T) {
	quotes := []postgres.Quote{
		{ID: uuid.New(), GuildID: "111", Quote: "first"},
		{ID: uuid.New(), GuildID: "111", Quote: "second\nwith a newline"},
		{ID: uuid.New(), GuildID: "222", Quote: "émoji 🎉"},
	}

	data, err := encodeExport(quotes, fixedExportTime)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"version": 2`, `"exported_at": "2026-11-24T10:00:00Z"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("export JSON missing %s:\n%s", want, data)
		}
	}

	got, err := decodeExport(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, quotes) {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", got, quotes)
	}
}

func TestExportFileName(t *testing.T) {
	if got, want := exportFileName(fixedExportTime), "quotebot-export-2026-11-24.json"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecodeExportEmpty(t *testing.T) {
	got, err := decodeExport(strings.NewReader(`{"version":1,"quotes":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("expected no quotes, got %v", got)
	}
}

func TestDecodeExportRejects(t *testing.T) {
	id := uuid.NewString()
	tests := map[string]string{
		"not json":        "not json",
		"future version":  `{"version":3,"quotes":[]}`,
		"bad id":          `{"version":1,"quotes":[{"id":"nope","guild_id":"1","quote":"q"}]}`,
		"nil id":          `{"version":1,"quotes":[{"id":"` + uuid.Nil.String() + `","guild_id":"1","quote":"q"}]}`,
		"missing id":      `{"version":1,"quotes":[{"guild_id":"1","quote":"q"}]}`,
		"empty guild id":  `{"version":1,"quotes":[{"id":"` + id + `","guild_id":"","quote":"q"}]}`,
		"empty quote":     `{"version":1,"quotes":[{"id":"` + id + `","guild_id":"1","quote":""}]}`,
		"other json":      `{"hello":"world"}`,
		"truncated":       `{"version":1,"quotes":[{"id":"` + id,
		"over size limit": strings.Repeat(" ", maxImportBytes+1),
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if got, err := decodeExport(strings.NewReader(input)); err == nil {
				t.Errorf("expected an error, got %v", got)
			}
		})
	}
}

func TestExportRoundTripMeta(t *testing.T) {
	created := time.Date(2026, 11, 28, 12, 30, 0, 123000, time.UTC)
	quotes := []postgres.Quote{
		{ID: uuid.New(), GuildID: "111", Quote: "q", AddedBy: "123", CreatedAt: &created, Author: "Ethan", SaidOn: "2020-03"},
	}
	data, err := encodeExport(quotes, fixedExportTime)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeExport(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d quotes", len(got))
	}
	g := got[0]
	if g.AddedBy != "123" || g.Author != "Ethan" || g.SaidOn != "2020-03" || g.CreatedAt == nil || !g.CreatedAt.Equal(created) {
		t.Errorf("metadata lost in round trip: %+v", g)
	}
}

func TestDecodeVersion1File(t *testing.T) {
	id := uuid.New()
	got, err := decodeExport(strings.NewReader(`{"version":1,"quotes":[{"id":"` + id.String() + `","guild_id":"1","quote":"q"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []postgres.Quote{{ID: id, GuildID: "1", Quote: "q"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestExportOmitsEmptyMeta(t *testing.T) {
	data, err := encodeExport([]postgres.Quote{{ID: uuid.New(), GuildID: "1", Quote: "q"}}, fixedExportTime)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"added_by", "created_at", "author", "said_on"} {
		if strings.Contains(string(data), `"`+key+`"`) {
			t.Errorf("export should omit empty %s:\n%s", key, data)
		}
	}
}

func TestDecodeBadCreatedAt(t *testing.T) {
	id := uuid.NewString()
	_, err := decodeExport(strings.NewReader(`{"version":2,"quotes":[{"id":"` + id + `","guild_id":"1","quote":"q","created_at":"yesterday"}]}`))
	if err == nil || !strings.Contains(err.Error(), "quote 1") {
		t.Errorf("want an error naming quote 1, got %v", err)
	}
}
