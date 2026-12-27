// Stream a file through a small, versioned run-length encoding format.
package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

var magic = []byte{'G', 'R', 'L', 'E', 1}

func encode(input io.Reader, output io.Writer, limit int64) error {
	reader, writer := bufio.NewReader(input), bufio.NewWriter(output)
	if _, err := writer.Write(magic); err != nil {
		return err
	}
	var current byte
	count := uint16(0)
	var total int64
	flush := func() error {
		if count == 0 {
			return nil
		}
		var record [3]byte
		binary.LittleEndian.PutUint16(record[:2], count)
		record[2] = current
		_, err := writer.Write(record[:])
		return err
	}
	for {
		value, err := reader.ReadByte()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		total++
		if total > limit {
			return fmt.Errorf("input exceeds limit of %d bytes", limit)
		}
		if count > 0 && (value != current || count == 65535) {
			if err := flush(); err != nil {
				return err
			}
			count = 0
		}
		current = value
		count++
	}
	if err := flush(); err != nil {
		return err
	}
	return writer.Flush()
}

func decode(input io.Reader, output io.Writer, limit int64) error {
	reader, writer := bufio.NewReader(input), bufio.NewWriter(output)
	header := make([]byte, len(magic))
	if _, err := io.ReadFull(reader, header); err != nil {
		return fmt.Errorf("read header: %w", err)
	}
	if !bytes.Equal(header, magic) {
		return fmt.Errorf("not a GRLE version 1 file")
	}
	var total int64
	for {
		var record [3]byte
		_, err := io.ReadFull(reader, record[:])
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("truncated record: %w", err)
		}
		count := int(binary.LittleEndian.Uint16(record[:2]))
		if count == 0 {
			return fmt.Errorf("zero-length run is invalid")
		}
		if int64(count) > limit-total {
			return fmt.Errorf("decoded output exceeds limit of %d bytes", limit)
		}
		block := bytes.Repeat(record[2:3], count)
		if _, err := writer.Write(block); err != nil {
			return err
		}
		total += int64(count)
	}
	return writer.Flush()
}

func transform(mode, source, destination string, limit int64) (err error) {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		_ = output.Close()
		if !keep {
			if cleanupErr := os.Remove(destination); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("remove partial output: %w", cleanupErr))
			}
		}
	}()
	if mode == "compress" {
		err = encode(input, output, limit)
	} else {
		err = decode(input, output, limit)
	}
	if err != nil {
		return err
	}
	if err = output.Close(); err != nil {
		return err
	}
	keep = true
	return nil
}

func run(args []string) error {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println("Usage: rle-codec compress|decompress -in FILE -out NEW_FILE [-limit-mib 64]")
		return nil
	}
	if len(args) == 0 || (args[0] != "compress" && args[0] != "decompress") {
		return fmt.Errorf("choose compress or decompress; use --help")
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	source := flags.String("in", "", "source file")
	destination := flags.String("out", "", "new output file; existing files are refused")
	limit := flags.Int64("limit-mib", 64, "maximum original size, 1..256 MiB")
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *source == "" || *destination == "" || *limit < 1 || *limit > 256 || flags.NArg() != 0 {
		return fmt.Errorf("provide -in and -out; limit-mib must be 1..256")
	}
	if err := transform(args[0], *source, *destination, *limit*1024*1024); err != nil {
		return err
	}
	fmt.Println("Created:", *destination)
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
