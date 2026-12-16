package rpc

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/rpc/jsonrpc"
	"time"
)

/*
	Wrapper for jsonrpc.ServeConn that simplifies its usage.
*/

type rpcRequest struct {
	r    io.Reader
	rw   *syncBuffer
	done chan bool
}

// Close is part of the codec interface ServeConn expects; it is called when the
// read loop ends.
func (r *rpcRequest) Close() error {
	r.done <- true
	return nil
}

func (r *rpcRequest) Read(p []byte) (n int, err error) {
	return r.r.Read(p)
}

func (r *rpcRequest) Write(p []byte) (n int, err error) {
	return r.rw.Write(p)
}

// syncBuffer is the response sink and signals every Write, so Call() can tell
// when the codec has actually flushed something.
type syncBuffer struct {
	bytes.Buffer
	written chan struct{}
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	n, err := b.Buffer.Write(p)
	select {
	case b.written <- struct{}{}:
	default:
	}
	return n, err
}

// hasCompleteJSON reports whether the buffer holds at least one complete JSON
// value. A valid JSON object cannot be a strict prefix of itself, so this is a
// reliable "response fully written" signal for the single-value responses of
// this RPC surface.
func (r *rpcRequest) hasCompleteJSON() bool {
	dec := json.NewDecoder(bytes.NewReader(r.rw.Bytes()))
	var v json.RawMessage
	return dec.Decode(&v) == nil
}

const (
	// hard cap for a single RPC call; every method here is fast (queue/memory
	// operations), this only guards against a wedged codec
	responseMaxWait = 15 * time.Second
	// once ServeConn ends, how long to wait for a dispatched call to finish
	// writing its response
	responseGrace = 750 * time.Millisecond
)

// newRequest builds a request around a reader (an *http.Request body, a
// websocket message reader, ...).
func newRequest(r io.Reader) *rpcRequest {
	return &rpcRequest{
		r:    r,
		rw:   &syncBuffer{written: make(chan struct{}, 4)},
		done: make(chan bool),
	}
}

// Call performs the JSON-RPC call and returns the buffer holding the response.
//
// net/rpc dispatches every method call in its own goroutine and the codec's
// Close() fires as soon as the read loop hits EOF, which can happen BEFORE the
// response is written. Waiting for Close() alone therefore returned empty or
// partial buffers: responses were randomly lost, and the UI only saw changes on
// the next poll tick (new tasks appearing seconds late, deleted ones
// lingering). Call() now waits until the buffer holds a complete JSON value.
func (r *rpcRequest) Call() io.Reader {
	go jsonrpc.ServeConn(r)

	deadline := time.Now().Add(responseMaxWait)

	for time.Now().Before(deadline) {
		if r.hasCompleteJSON() {
			// let ServeConn finish (codec.Close) so nothing writes after the
			// response has been handed over
			select {
			case <-r.done:
			case <-time.After(responseGrace):
			}
			return r.rw
		}

		select {
		case <-r.rw.written:
			// (partial) response written: loop and re-check completeness
		case <-r.done:
			// ServeConn ended; a dispatched call may still be writing its
			// response, so give it a short grace period instead of returning
			// an empty buffer
			select {
			case <-r.rw.written:
			case <-time.After(responseGrace):
			}
			return r.rw
		case <-time.After(25 * time.Millisecond):
		}
	}

	slog.Warn("rpc request did not produce a complete response in time")
	return r.rw
}
