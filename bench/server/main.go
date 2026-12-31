// The pretend storage account that every program calls: it says always the same, as fast
// as it can. Prints its port.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
)

const size = 67_108_864

func main() {
	var list strings.Builder
	list.WriteString("\ufeff<?xml version=\"1.0\" encoding=\"utf-8\"?><EnumerationResults ServiceEndpoint=\"http://127.0.0.1/\" ContainerName=\"menus\"><Blobs>")
	for i := range 1000 {
		fmt.Fprintf(&list, "<Blob><Name>2026/carte-été-%d.pdf</Name><Properties><Creation-Time>Fri, 26 Jun 2026 23:39:12 GMT</Creation-Time><Last-Modified>Fri, 26 Jun 2026 23:39:12 GMT</Last-Modified><Etag>0x8D%dC</Etag><Content-Length>%d</Content-Length><Content-Type>application/pdf</Content-Type><Content-Encoding /><Content-Language /><Content-CRC64 /><Content-MD5>sQqNsWTgdUEFt6mb5y4/5Q==</Content-MD5><Cache-Control /><Content-Disposition /><BlobType>BlockBlob</BlobType><AccessTier>Hot</AccessTier><AccessTierInferred>true</AccessTierInferred><LeaseStatus>unlocked</LeaseStatus><LeaseState>available</LeaseState><ServerEncrypted>true</ServerEncrypted></Properties><OrMetadata /></Blob>", i, i, i+1)
	}
	list.WriteString("</Blobs><NextMarker /></EnumerationResults>")
	all := []byte(list.String())
	small := []byte(strings.Repeat("bonjour ", 128))
	big := make([]byte, size)
	missing := []byte("\ufeff<?xml version=\"1.0\" encoding=\"utf-8\"?><Error><Code>BlobNotFound</Code><Message>The specified blob does not exist.\nRequestId:7\nTime:2026-12-31T00:00:00Z</Message></Error>")

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("x-ms-request-id", "11111111-2222-3333-4444-555555555555")
		h.Set("x-ms-version", "2025-11-05")
		h.Set("ETag", "\"0x8D1\"")
		h.Set("Last-Modified", "Fri, 26 Jun 2026 23:39:12 GMT")
		h.Set("x-ms-blob-type", "BlockBlob")
		if !strings.Contains(r.URL.RawQuery, "sig=") && !strings.HasPrefix(r.Header.Get("Authorization"), "SharedKey ") {
			http.Error(w, "who are you?", 401)
			return
		}
		switch {
		case r.Method == "PUT":
			io.Copy(io.Discard, r.Body)
			w.WriteHeader(201)
		case strings.Contains(r.URL.RawQuery, "comp=list"):
			h.Set("Content-Type", "application/xml")
			w.Write(all)
		case strings.HasSuffix(r.URL.Path, "/gone"):
			h.Set("Content-Type", "application/xml")
			h.Set("x-ms-error-code", "BlobNotFound")
			w.WriteHeader(404)
			w.Write(missing)
		default:
			body := small
			if strings.HasSuffix(r.URL.Path, "/big") {
				body = big
			}
			h.Set("Content-Type", "application/octet-stream")
			asked := r.Header.Get("x-ms-range")
			if asked == "" {
				asked = r.Header.Get("Range")
			}
			if asked == "" {
				h.Set("Content-Length", strconv.Itoa(len(body)))
				w.Write(body)
				return
			}
			ends := strings.Split(strings.TrimPrefix(asked, "bytes="), "-")
			first, _ := strconv.Atoi(ends[0])
			last, err := strconv.Atoi(ends[1])
			if err != nil || last >= len(body) {
				last = len(body) - 1
			}
			h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, last, len(body)))
			h.Set("Content-Length", strconv.Itoa(last-first+1))
			w.WriteHeader(206)
			w.Write(body[first : last+1])
		}
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	fmt.Println(l.Addr().(*net.TCPAddr).Port)
	http.Serve(l, nil)
}
