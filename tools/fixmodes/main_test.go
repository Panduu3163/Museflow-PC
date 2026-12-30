package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"testing"
)

func TestTheProgramBecomesExecutable(t *testing.T) {
	var packed bytes.Buffer
	zipped := gzip.NewWriter(&packed)
	w := tar.NewWriter(zipped)
	for _, name := range []string{"./opt/museflow/museflow", "./usr/share/applications/museflow.desktop"} {
		w.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: 3})
		w.Write([]byte("abc"))
	}
	w.Close()
	zipped.Close()

	// Members of odd length are padded, so make one.
	pkg := []byte(magic)
	for name, body := range map[string][]byte{"debian-binary": []byte("2.0\n."), "data.tar.gz": packed.Bytes()} {
		pkg = fmt.Appendf(pkg, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", name, 0, 0, 0, "100644", len(body))
		pkg = append(pkg, body...)
		if len(body)%2 == 1 {
			pkg = append(pkg, '\n')
		}
	}

	out, err := deb(pkg)
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.Index(out, []byte("data.tar.gz"))
	in, err := gzip.NewReader(bytes.NewReader(out[at+60:]))
	if err != nil {
		t.Fatal(err)
	}
	in.Multistream(false)
	r := tar.NewReader(in)
	modes := map[string]int64{}
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		modes[h.Name] = h.Mode
	}
	if modes["./opt/museflow/museflow"] != 0o755 || modes["./usr/share/applications/museflow.desktop"] != 0o644 {
		t.Fatalf("modes: %v", modes)
	}
}
