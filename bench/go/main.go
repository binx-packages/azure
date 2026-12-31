// The same work as ../speed.bx, with Microsoft's own library for Go.
package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/streaming"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/sas"
)

const big = 67_108_864

func report(what string, started time.Time, count int, answer int) {
	us := float64(time.Since(started).Nanoseconds()) / float64(count) / 1000
	fmt.Printf("%s|Go|%.4f|%d\n", what, us, answer)
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func sizeOf(menus *container.Client) int {
	r := must(menus.NewBlobClient("small").DownloadStream(context.Background(), nil))
	data := must(io.ReadAll(r.Body))
	r.Body.Close()
	return len(data)
}

func main() {
	ctx := context.Background()
	address := "http://127.0.0.1:" + os.Getenv("BENCH_PORT") + "/montrealshop"
	key := must(azblob.NewSharedKeyCredential("montrealshop", os.Getenv("BENCH_KEY")))
	withKey := must(container.NewClientWithSharedKeyCredential(address+"/menus", key, nil))

	at, n := time.Now(), 0
	for i := range 20_000 {
		b := withKey.NewBlobClient(fmt.Sprintf("carte-%d.pdf", i))
		if strings.Contains(must(b.GetSASURL(sas.BlobPermissions{Read: true}, time.Now().Add(time.Hour), nil)), "sig=") {
			n++
		}
	}
	report("an address signed with the key", at, 20_000, n)

	menus := must(container.NewClientWithNoCredential(address+"/menus?sv=2025-11-05&sr=c&sp=rwl&sig=x", nil))
	sizeOf(menus)
	at, n = time.Now(), 0
	for range 5_000 {
		n += sizeOf(menus)
	}
	report("a small blob", at, 5_000, n)

	sizeOf(withKey)
	at, n = time.Now(), 0
	for range 5_000 {
		n += sizeOf(withKey)
	}
	report("a small blob, signed with the key", at, 5_000, n)

	at, n = time.Now(), 0
	for range 5_000 {
		_, err := menus.NewBlobClient("gone").DownloadStream(ctx, nil)
		var e *azcore.ResponseError
		if errors.As(err, &e) && e.ErrorCode == "BlobNotFound" {
			n++
		}
	}
	report("a call that fails (404)", at, 5_000, n)

	at, n = time.Now(), 0
	for range 100 {
		page := must(menus.NewListBlobsFlatPager(nil).NextPage(ctx))
		n += len(page.Segment.BlobItems) + int(*page.Segment.BlobItems[999].Properties.ContentLength)
	}
	report("a list of 1,000 blobs", at, 100, n)

	at = time.Now()
	var sum atomic.Int64
	var wait sync.WaitGroup
	for range 32 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for range 1_000 {
				sum.Add(int64(sizeOf(menus)))
			}
		}()
	}
	wait.Wait()
	report("a small blob, 32 at a time", at, 32_000, int(sum.Load()))

	data := []byte(strings.Repeat("a", big))
	at = time.Now()
	for range 5 {
		must(menus.NewBlockBlobClient("big").UploadBuffer(ctx, data, &blockblob.UploadBufferOptions{BlockSize: 8_388_608, Concurrency: 4}))
	}
	report("64 MB up, no checksum", at, 5, 5)

	at = time.Now()
	for range 5 {
		upWithMD5(ctx, menus.NewBlockBlobClient("big"), data)
	}
	report("64 MB up, with MD5", at, 5, 5)

	at, n = time.Now(), 0
	for range 5 {
		into := make([]byte, big)
		n += int(must(menus.NewBlobClient("big").DownloadBuffer(ctx, into, &blob.DownloadBufferOptions{BlockSize: 8_388_608, Concurrency: 4})))
	}
	report("64 MB down", at, 5, n)
}

// UploadBuffer has no checksum for each block: this is how the library does it by hand.
func upWithMD5(ctx context.Context, b *blockblob.Client, data []byte) {
	const size = 8_388_608
	ids := make([]string, len(data)/size)
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range ids {
		ids[i] = base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%06d", i)))
		wait.Add(1)
		slots <- struct{}{}
		go func() {
			defer wait.Done()
			part := data[i*size : (i+1)*size]
			sum := md5.Sum(part)
			must(b.StageBlock(ctx, ids[i], streaming.NopCloser(bytes.NewReader(part)), &blockblob.StageBlockOptions{TransactionalValidation: blob.TransferValidationTypeMD5(sum[:])}))
			<-slots
		}()
	}
	wait.Wait()
	must(b.CommitBlockList(ctx, ids, nil))
}
