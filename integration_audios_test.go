//go:build integration || integration_rw

package cove

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"path/filepath"
	"testing"
)

// noiseWAV is one second of mono 8 kHz noise.
func noiseWAV() []byte {
	pcm := make([]byte, 8000)
	_, _ = rand.Read(pcm)
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+len(pcm)))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, struct {
		Size        uint32
		Format, Ch  uint16
		Rate, Bytes uint32
		Align, Bits uint16
	}{16, 1, 1, 8000, 8000, 1, 8})
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}

func TestIntegrationAudios(t *testing.T) {
	ctx := context.Background()
	s := newScratch(t)
	c := s.c
	name := "cove-go-it-" + randHex(3)
	studio := must(c.CreateStudio(ctx, StudioCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteStudio(context.Background(), studio.ID) })
	group := must(c.CreateGroup(ctx, GroupCreate{Name: name}))(t)
	t.Cleanup(func() { _ = c.DeleteGroup(context.Background(), group.ID) })

	a := must(c.CreateAudioFromFile(ctx, s.file("a.wav", noiseWAV())))(t)
	t.Cleanup(func() { _ = c.DeleteAudio(context.Background(), a.ID, MediaDeletion{Generated: true}) })
	if len(a.Files) != 1 || a.Files[0].Duration < 0.9 || a.Files[0].AudioCodec == "" || a.HasVideoFiles {
		t.Fatalf("imported audio = %+v", a)
	}
	u := must(c.UpdateAudio(ctx, a.ID, AudioUpdate{Title: ptr(name), Code: ptr("C"), Details: ptr("D"), Date: ptr("2026-03-04"), StudioID: &studio.ID,
		URLs: []string{"https://a.test/1"}, Groups: []VideoGroupMember{{GroupID: group.ID}}}))(t)
	if *u.Title != name || *u.Date != "2026-03-04" || *u.StudioID != studio.ID || len(u.URLs) != 1 || len(u.Groups) != 1 {
		t.Errorf("updated audio = %+v", u)
	}
	f := AudioFilter{PathIncludes: s.box, TitleIncludes: name, StudioIDs: []int{studio.ID}, GroupIDs: []int{group.ID}}
	if as, total, err := c.FindAudios(ctx, f, ListOptions{PerPage: 10}); err != nil || total != 1 || as[0].ID != a.ID {
		t.Errorf("FindAudios = %+v, %d, %v", as, total, err)
	}
	if tot := must(c.AudioTotals(ctx, f))(t); tot.Count != 1 || tot.DurationSec < 0.9 || tot.FileSize == 0 {
		t.Errorf("AudioTotals = %+v", tot)
	}
	noErr(t, c.SetEntityImage(ctx, KindAudio, a.ID, bytes.NewReader(tinyJPEG(t)), "image/jpeg"))
	if got := must(c.GetAudio(ctx, a.ID))(t); got.ImagePath == nil {
		t.Error("no image path after an upload")
	}
	if img, _, err := c.EntityImage(ctx, KindAudio, a.ID, 0); err != nil || len(img) == 0 {
		t.Errorf("audio image = %d bytes, %v", len(img), err)
	}
	noErr(t, c.DeleteEntityImage(ctx, KindAudio, a.ID))
	itLikes(t, c, KindAudio, a.ID)
	noErr(t, c.ResetActivity(ctx, KindAudio, a.ID))

	rec := must(c.CreateAudio(ctx, AudioCreate{Title: name + " record", Code: "R"}))(t)
	t.Cleanup(func() { _ = c.DeleteAudio(context.Background(), rec.ID, MediaDeletion{}) })
	_ = must(c.BulkUpdateAudios(ctx, []int{rec.ID}, AudioBulkUpdate{Details: ptr("bulk"), Clear: []AudioField{AudioFieldCode}}))(t)
	if got := must(c.GetAudio(ctx, rec.ID))(t); *got.Details != "bulk" || got.Code != nil {
		t.Errorf("bulk-updated audio = %+v", got)
	}
	cl := must(c.ClearAudioFields(ctx, a.ID, audioClearable...))(t)
	if cl.Title != nil || cl.Code != nil || cl.Details != nil || cl.Date != nil || cl.StudioID != nil {
		t.Errorf("cleared audio = %+v", cl)
	}
	job, err := c.RescanAudio(ctx, a.ID)
	waitJob(t, c, job, err)
	job, err = c.DeleteAudios(ctx, []int{rec.ID}, MediaDeletion{})
	waitJob(t, c, job, err)
	noErr(t, c.DeleteAudio(ctx, a.ID, MediaDeletion{Files: true, Generated: true}))
	goneFromDisk(t, filepath.Join(s.host, "a.wav"))
	for _, id := range []int{a.ID, rec.ID} {
		if _, err := c.GetAudio(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("deleted audio %d = %v", id, err)
		}
	}
}
