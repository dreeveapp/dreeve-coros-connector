package cli

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/xballoy/dreeve-coros-connector/internal/fit"
)

const (
	maxLegs     = 16
	maxLegBytes = 64 << 20
)

var (
	zipMagic  = []byte("PK\x03\x04")
	errNoLegs = errors.New("ZIP holds no FIT file")
)

func fitFiles(data []byte) ([][]byte, error) {
	if !bytes.HasPrefix(data, zipMagic) {
		if err := checkFIT(data); err != nil {
			return nil, err
		}
		return [][]byte{data}, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("ZIP: %w", err)
	}
	var legs [][]byte
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.EqualFold(path.Ext(f.Name), ".fit") {
			continue
		}
		if len(legs) == maxLegs {
			return nil, fmt.Errorf("ZIP holds more than %d FIT files", maxLegs)
		}
		leg, err := readLeg(f)
		if err != nil {
			return nil, fmt.Errorf("ZIP entry %q: %w", f.Name, err)
		}
		legs = append(legs, leg)
	}
	if len(legs) == 0 {
		return nil, errNoLegs
	}
	return legs, nil
}

func readLeg(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxLegBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxLegBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(io.LimitReader(rc, maxLegBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxLegBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxLegBytes)
	}
	if err := checkFIT(b); err != nil {
		return nil, err
	}
	return b, nil
}

func checkFIT(b []byte) error {
	_, err := fit.Walk(b, func(fit.Message) error { return nil })
	return err
}

func legName(labelID string, i int) string {
	return "coros_" + labelID + "_" + strconv.Itoa(i+1) + ".fit"
}
