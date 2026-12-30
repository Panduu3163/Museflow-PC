// fixmodes marks the program as executable in Linux packages built on Windows.
// Windows has no such permission for mygo build to copy, so the .deb and the
// archive would otherwise install a program that cannot be run.
//
//	go run ./tools/fixmodes dist/linux-amd64/*.deb dist/linux-amd64/*.tar.gz
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
)

const program = "museflow"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: fixmodes package.deb|archive.tar.gz ...")
		os.Exit(2)
	}
	for _, file := range os.Args[1:] {
		if err := fix(file); err != nil {
			fmt.Fprintf(os.Stderr, "fixmodes: %s: %v\n", file, err)
			os.Exit(1)
		}
		fmt.Println("executable:", file)
	}
}

func fix(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var out []byte
	if strings.HasSuffix(file, ".deb") {
		out, err = deb(data)
	} else {
		out, err = archive(data)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(file, out, 0o644)
}

// runs tells which files of a package are programs.
func runs(name string) bool {
	return path.Base(name) == program || strings.HasSuffix(name, ".sh")
}

// archive rewrites a .tar.gz with its programs executable.
func archive(data []byte) ([]byte, error) {
	in, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	from, to := tar.NewReader(in), tar.NewWriter(zipped)
	found := false
	for {
		header, err := from.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeReg && runs(header.Name) {
			header.Mode = 0o755
			found = true
		}
		if err := to.WriteHeader(header); err != nil {
			return nil, err
		}
		if _, err := io.Copy(to, from); err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, errors.New("the program is not in it")
	}
	if err := errors.Join(to.Close(), zipped.Close()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

const magic = "!<arch>\n"

// deb rewrites the data.tar.gz inside a Debian package, an ar file of
// members with a 60 byte header each.
func deb(data []byte) ([]byte, error) {
	rest, ok := bytes.CutPrefix(data, []byte(magic))
	if !ok {
		return nil, errors.New("not a Debian package")
	}
	out := []byte(magic)
	found := false
	for len(rest) > 0 {
		if len(rest) < 60 {
			return nil, errors.New("the package is cut short")
		}
		header := append([]byte{}, rest[:60]...)
		size, err := strconv.Atoi(strings.TrimSpace(string(header[48:58])))
		if err != nil || size < 0 || 60+size > len(rest) {
			return nil, errors.New("the package has a damaged member")
		}
		body := rest[60 : 60+size]
		rest = rest[min(len(rest), 60+size+size%2):]
		if strings.TrimSuffix(strings.TrimSpace(string(header[:16])), "/") == "data.tar.gz" {
			if body, err = archive(body); err != nil {
				return nil, err
			}
			copy(header[48:58], fmt.Sprintf("%-10d", len(body)))
			found = true
		}
		out = append(append(out, header...), body...)
		if len(body)%2 == 1 {
			out = append(out, '\n')
		}
	}
	if !found {
		return nil, errors.New("it holds no data.tar.gz")
	}
	return out, nil
}
