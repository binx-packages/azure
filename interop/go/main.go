// Signatures made by Microsoft's own library for Go, for tests/signing_test.bx to compare
// with: requests with an account's key, and signed addresses of every kind. Nothing is
// sent: the transport only writes down what it gets.
//
//	go run . > ../../tests/data/signatures.json
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/streaming"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/sas"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/service"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azqueue"
	qsas "github.com/Azure/azure-sdk-for-go/sdk/storage/azqueue/sas"
)

const (
	account = "montrealshop"
	key     = "bW9udHJlYWwtcXVlYmVjLWxhdmFsLWdhdGluZWF1LXNoZXJicm9va2Utc2FndWVuYXktbGV2aXMtdHJvaXM="
)

type sent struct {
	Method        string            `json:"method"`
	Path          string            `json:"path"`
	Query         string            `json:"query"`
	Headers       map[string]string `json:"headers"`
	Length        int64             `json:"length"`
	Authorization string            `json:"authorization"`
}

type signed struct {
	What  string `json:"what"`
	Query string `json:"query"`
}

type book struct{ all []sent }

const delegation = `<?xml version="1.0" encoding="utf-8"?><UserDelegationKey><SignedOid>oid-1</SignedOid><SignedTid>tid-1</SignedTid><SignedStart>2026-12-31T00:00:00Z</SignedStart><SignedExpiry>2027-01-05T00:00:00Z</SignedExpiry><SignedService>b</SignedService><SignedVersion>2025-11-05</SignedVersion><Value>` + key + `</Value></UserDelegationKey>`

func (b *book) Do(r *http.Request) (*http.Response, error) {
	h := map[string]string{}
	for name, values := range r.Header {
		h[strings.ToLower(name)] = strings.Join(values, ",")
	}
	auth := h["authorization"]
	delete(h, "authorization")
	b.all = append(b.all, sent{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, h, r.ContentLength, auth})
	body := ""
	status := 201
	if strings.Contains(r.URL.RawQuery, "userdelegationkey") {
		body, status = delegation, 200
	}
	if r.Method == "GET" && strings.Contains(r.URL.RawQuery, "comp=list") {
		body, status = `<?xml version="1.0"?><EnumerationResults><Blobs/><NextMarker/></EnumerationResults>`, 200
	}
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/xml"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

type token struct{}

func (token) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{Token: "x", ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// enc gives the query of a signature.
func enc[T any](v T, err error) string {
	if err != nil {
		panic(err)
	}
	return any(&v).(interface{ Encode() string }).Encode()
}

func main() {
	ctx := context.Background()
	b := &book{}
	options := azcore.ClientOptions{Transport: b, Retry: policy.RetryOptions{MaxRetries: -1}}
	cred := must(azblob.NewSharedKeyCredential(account, key))
	client := must(service.NewClientWithSharedKeyCredential("https://montrealshop.blob.core.windows.net/", cred, &service.ClientOptions{ClientOptions: options}))
	c := client.NewContainerClient("menus")
	file := c.NewBlockBlobClient("2026/carte été (1)+$.pdf")

	c.Create(ctx, &container.CreateOptions{Metadata: map[string]*string{"City": to.Ptr("Laval   QC"), "a": to.Ptr("")}})
	file.Upload(ctx, streaming.NopCloser(bytes.NewReader([]byte("bonjour"))), &blockblob.UploadOptions{
		HTTPHeaders:      &blob.HTTPHeaders{BlobContentType: to.Ptr("application/pdf")},
		Tags:             map[string]string{"city": "Laval QC"},
		AccessConditions: &blob.AccessConditions{ModifiedAccessConditions: &blob.ModifiedAccessConditions{IfNoneMatch: to.Ptr(azcore.ETagAny)}},
	})
	file.GetProperties(ctx, &blob.GetPropertiesOptions{AccessConditions: &blob.AccessConditions{ModifiedAccessConditions: &blob.ModifiedAccessConditions{
		IfMatch: to.Ptr(azcore.ETag(`"0x1"`)), IfModifiedSince: to.Ptr(time.Unix(1_700_000_000, 0)), IfUnmodifiedSince: to.Ptr(time.Unix(1_800_000_000, 0))}}})
	file.StageBlock(ctx, "YmxvY2stMDAx", streaming.NopCloser(bytes.NewReader([]byte("block"))), nil)
	file.CommitBlockList(ctx, []string{"YmxvY2stMDAx"}, nil)
	pages := c.NewListBlobsFlatPager(&container.ListBlobsFlatOptions{Prefix: to.Ptr("2026/"), Include: container.ListBlobsInclude{Metadata: true, Snapshots: true}})
	pages.NextPage(ctx)
	file.Delete(ctx, nil)

	qcred := must(azqueue.NewSharedKeyCredential(account, key))
	queues := must(azqueue.NewServiceClientWithSharedKeyCredential("https://montrealshop.queue.core.windows.net/", qcred, &azqueue.ClientOptions{ClientOptions: options}))
	queues.NewQueueClient("commandes").EnqueueMessage(ctx, "bonjour", &azqueue.EnqueueMessageOptions{TimeToLive: to.Ptr(int32(60))})

	starts := time.Date(2026, 12, 31, 1, 2, 3, 0, time.UTC)
	ends := starts.Add(time.Hour)
	var all []signed
	add := func(what, query string) { all = append(all, signed{what, query}) }

	blobValues := sas.BlobSignatureValues{Protocol: sas.ProtocolHTTPSandHTTP, StartTime: starts, ExpiryTime: ends, ContainerName: "menus", BlobName: "2026/carte été.pdf",
		Permissions: (&sas.BlobPermissions{Read: true, Add: true, Create: true, Write: true, Delete: true, DeletePreviousVersion: true, PermanentDelete: true, Tag: true, Move: true, Execute: true, SetImmutabilityPolicy: true}).String()}
	add("blob by key", enc(blobValues.SignWithSharedKey(cred)))
	v := blobValues
	v.Protocol = sas.ProtocolHTTPS
	v.IPRange = sas.IPRange{Start: net.ParseIP("203.0.113.5"), End: net.ParseIP("203.0.113.20")}
	v.CacheControl, v.ContentDisposition, v.ContentEncoding, v.ContentLanguage, v.ContentType = "no-cache", `attachment; filename="carte.pdf"`, "gzip", "fr-CA", "application/pdf"
	v.EncryptionScope = "shop"
	add("blob by key, everything", enc(v.SignWithSharedKey(cred)))

	snapshot := blobValues
	snapshot.SnapshotTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	add("snapshot by key", enc(snapshot.SignWithSharedKey(cred)))
	version := blobValues
	version.BlobVersion = "2026-01-02T03:04:05.0000000Z"
	add("version by key", enc(version.SignWithSharedKey(cred)))

	whole := sas.BlobSignatureValues{Protocol: sas.ProtocolHTTPS, StartTime: starts, ExpiryTime: ends, ContainerName: "menus",
		Permissions: (&sas.ContainerPermissions{Read: true, Add: true, Create: true, Write: true, Delete: true, DeletePreviousVersion: true, List: true, Tag: true, FilterByTags: true, Move: true, Execute: true, SetImmutabilityPolicy: true}).String()}
	add("container by key", enc(whole.SignWithSharedKey(cred)))
	byPolicy := sas.BlobSignatureValues{Protocol: sas.ProtocolHTTPS, ContainerName: "menus", Identifier: "readers"}
	add("container by policy", enc(byPolicy.SignWithSharedKey(cred)))

	tokens := must(service.NewClient("https://montrealshop.blob.core.windows.net/", token{}, &service.ClientOptions{ClientOptions: options}))
	udc := must(tokens.GetUserDelegationCredential(ctx, service.KeyInfo{Start: to.Ptr("2026-12-31T00:00:00Z"), Expiry: to.Ptr("2027-01-05T00:00:00Z")}, nil))
	v.CorrelationID = "journal-7"
	add("blob by delegation", enc(v.SignWithUserDelegation(udc)))
	add("container by delegation", enc(whole.SignWithUserDelegation(udc)))
	add("snapshot by delegation", enc(snapshot.SignWithUserDelegation(udc)))

	acct := sas.AccountSignatureValues{Protocol: sas.ProtocolHTTPS, StartTime: starts, ExpiryTime: ends, EncryptionScope: "shop",
		Permissions:   (&sas.AccountPermissions{Read: true, Write: true, Delete: true, DeletePreviousVersion: true, PermanentDelete: true, List: true, Add: true, Create: true, Update: true, Process: true, Tag: true, FilterByTags: true, SetImmutabilityPolicy: true}).String(),
		ResourceTypes: (&sas.AccountResourceTypes{Service: true, Container: true, Object: true}).String()}
	add("account", enc(acct.SignWithSharedKey(cred)))

	q := qsas.QueueSignatureValues{Version: "2025-11-05", Protocol: qsas.ProtocolHTTPS, StartTime: starts, ExpiryTime: ends, QueueName: "commandes",
		Permissions: (&qsas.QueuePermissions{Read: true, Add: true, Update: true, Process: true}).String()}
	add("queue by key", enc(q.SignWithSharedKey(qcred)))

	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	out.SetEscapeHTML(false)
	out.Encode(map[string]any{"requests": b.all, "signatures": all})
}
