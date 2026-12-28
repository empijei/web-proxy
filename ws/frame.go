// Package ws implements RFC 6455 WebSocket frame parsing, SQLite persistence, and live SSE streaming.
package ws

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"unicode/utf8"
)

const (
	opcodeContinuation = 0x0
	opcodeText         = 0x1
	opcodeBinary       = 0x2
	opcodeClose        = 0x8
	opcodePing         = 0x9
	opcodePong         = 0xA

	len16Marker    = 126
	len64Marker    = 127
	maskBit        = 0x80
	opcodeMask     = 0x0F
	payloadLenMask = 0x7F
	maxFrameBytes  = 4 * 1024 * 1024
)

// Frame is a parsed RFC 6455 WebSocket frame.
type Frame struct {
	Opcode   string
	Payload  []byte
	IsBinary bool
}

func opcodeName(op byte) string {
	switch op {
	case opcodeContinuation:
		return "continuation"
	case opcodeText:
		return "text"
	case opcodeBinary:
		return "binary"
	case opcodeClose:
		return "close"
	case opcodePing:
		return "ping"
	case opcodePong:
		return "pong"
	default:
		return "unknown"
	}
}

// ReadFrames continuously reads RFC 6455 WebSocket frames from r until EOF or a framing error,
// unmasking client frames and invoking onFrame for each complete frame.
func ReadFrames(r io.Reader, onFrame func(Frame)) {
	br := bufio.NewReader(r)
	for {
		f, err := readOneFrame(br)
		if err != nil {
			return
		}
		onFrame(f)
		if f.Opcode == "close" {
			return
		}
	}
}

func readOneFrame(br *bufio.Reader) (Frame, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return Frame{}, err
	}
	op := hdr[0] & opcodeMask
	masked := (hdr[1] & maskBit) != 0
	length := uint64(hdr[1] & payloadLenMask)

	switch length {
	case len16Marker:
		var ext [2]byte
		if _, err := io.ReadFull(br, ext[:]); err != nil {
			return Frame{}, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case len64Marker:
		var ext [8]byte
		if _, err := io.ReadFull(br, ext[:]); err != nil {
			return Frame{}, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if length > maxFrameBytes {
		return Frame{}, errors.New("websocket frame exceeds max capture limit")
	}

	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(br, maskKey[:]); err != nil {
			return Frame{}, err
		}
	}

	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(br, payload); err != nil {
			return Frame{}, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= maskKey[i%4]
			}
		}
	}

	isBin := op == opcodeBinary || (op == opcodeText && !utf8.Valid(payload))
	return Frame{
		Opcode:   opcodeName(op),
		Payload:  payload,
		IsBinary: isBin,
	}, nil
}

func formatFramePayload(f Frame) string {
	if len(f.Payload) == 0 {
		return ""
	}
	if f.IsBinary || !utf8.Valid(f.Payload) {
		return hex.EncodeToString(f.Payload)
	}
	return string(f.Payload)
}
