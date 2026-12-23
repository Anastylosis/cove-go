package cove_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	cove "github.com/Anastylosis/cove-go"
)

func Example() {
	ctx := context.Background()
	c := cove.NewClient("http://localhost:5073", cove.WithAPIToken("your token"))

	s, err := c.Status(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if s.Version != cove.TestedCoveVersion {
		log.Printf("Cove %s; cove-go is tested against %s", s.Version, cove.TestedCoveVersion)
	}

	v, err := c.FindVideoByPath(ctx, "/media/clip.mp4")
	if errors.Is(err, cove.ErrNotFound) {
		log.Fatal("Cove has not scanned it")
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println("video", v.ID, "has", len(v.Files), "files")
}

func ExampleClient_FindVideos() {
	ctx := context.Background()
	c := cove.NewClient("http://localhost:5073", cove.WithAPIToken("your token"))

	unlinked := false
	videos, total, err := c.FindVideos(ctx,
		cove.VideoFilter{PathIncludes: "/media/", HasRemoteID: &unlinked},
		cove.ListOptions{PerPage: 50, Sort: "created_at", Desc: true})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("the newest %d of %d videos without a metadata-server link\n", len(videos), total)
}

// Fields left nil stay as they are.
func ExampleClient_UpdateVideo() {
	ctx := context.Background()
	c := cove.NewClient("http://localhost:5073", cove.WithAPIToken("your token"))

	v, err := c.UpdateVideo(ctx, 7, cove.VideoUpdate{
		Title: new("Better Title"),
		Date:  new("2026-03"),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(*v.Title)
}

// Adding tags leaves the ones the video has.
func ExampleClient_AddVideoTags() {
	ctx := context.Background()
	c := cove.NewClient("http://localhost:5073", cove.WithAPIToken("your token"))

	tag, err := c.FindTagByName(ctx, "example")
	if errors.Is(err, cove.ErrNotFound) {
		tag, err = c.CreateTag(ctx, cove.TagCreate{Name: "example"})
	}
	if err != nil {
		log.Fatal(err)
	}
	if err := c.AddVideoTags(ctx, 7, tag.ID); err != nil {
		log.Fatal(err)
	}
}

// Scans, generation and other long work are jobs.
func ExampleClient_WaitJob() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	c := cove.NewClient("http://localhost:5073", cove.WithAPIToken("your token"))

	id, err := c.StartScan(ctx, cove.ScanOptions{Paths: []string{"/media/new"}})
	if err != nil {
		log.Fatal(err)
	}
	job, err := c.WaitJob(ctx, id, 2*time.Second)
	var failed *cove.JobError
	if errors.As(err, &failed) {
		log.Fatal("the scan failed: ", failed)
	} else if err != nil {
		log.Fatal(err)
	}
	fmt.Println(job.Status)
}
