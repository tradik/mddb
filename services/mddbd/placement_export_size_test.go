package main

import (
	"bytes"
	"context"
	"testing"
	"time"

	proto "mddb/proto"
)

// A copy of a collection with large values reaches the node that asks for it
// over a real connection: no message is larger than that node accepts.
func TestPlacementExportOfLargeValues(t *testing.T) {
	tp := startTestPlacement(t, map[string]int{"meta": 1, "g2": 1}, "meta")
	src := tp.leader("g2")
	c := nameIn(t, src.s.placement, "g2")
	const images = 9
	for i := range images {
		if err := src.s.putImageBytes(c, genID(c, string(rune('a'+i)), "en"), bytes.Repeat([]byte{byte(i)}, 1<<20)); err != nil {
			t.Fatal(err)
		}
	}
	client, err := tp.leader("meta").s.placement.leaderClient("g2")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stream, err := client.ExportKeys(withReplicationSecret(ctx), &proto.ExportKeysRequest{Collection: c})
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	for {
		chunk, err := stream.Recv()
		if err != nil {
			t.Fatalf("after %d images: %v", got, err)
		}
		if chunk.SnapshotDone {
			break
		}
		for _, e := range chunk.Entries {
			if e.BucketName == string(bucketImages) && len(e.Value) == 1<<20 {
				got++
			}
		}
	}
	if got != images {
		t.Fatalf("copied %d of %d images", got, images)
	}
}

// The copy ends when a message cannot be sent, a full one or the rest.
func TestEntryBatchStopsWhenAMessageCannotBeSent(t *testing.T) {
	stream := &fakeServerStream[proto.ExportKeysChunk]{ctx: context.Background(), failAt: 1}
	batch := entryBatch{out: chunkSender{stream}}
	entry := func(size int) *proto.BinlogEntryProto { return &proto.BinlogEntryProto{Value: make([]byte, size)} }
	// A value too large for a shared message goes alone.
	for _, size := range []int{10, exportChunkBytes} {
		if err := batch.add(entry(size)); err != nil {
			t.Fatal(err)
		}
	}
	if len(stream.sent) != 1 || len(stream.sent[0].Entries) != 1 || len(batch.entries) != 1 {
		t.Fatalf("%d messages sent, %d entries waiting", len(stream.sent), len(batch.entries))
	}
	if err := batch.add(entry(10)); err == nil {
		t.Fatal("a message that was not sent went unnoticed")
	}
}
