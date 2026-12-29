package worker

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"time"
)

const (
	// hello is the first thing a worker says. It shows that the program on the other end is one, and
	// speaks the same version.
	hello = "scrape page worker 5\n"
	// maxMemory is what the work on one page may take. A real page of 20 MB stays well below it.
	maxMemory = 1 << 30
	// memoryExit is the exit code of a worker that took more.
	memoryExit = 3
	// maxJob bounds a message to a worker, and maxAnswer one from it if the job has no limit.
	maxJob    = 64 << 20
	maxAnswer = 128 << 20
)

// Serve does jobs from in until it ends, and writes the answers to out. It is the whole life of a
// worker process: it may end the process. ready runs once the limits of the process are set.
func Serve(in io.Reader, out io.Writer, ready func()) error {
	limitMemory()
	ready()
	return serve(in, out, work)
}

func serve(in io.Reader, out io.Writer, work func(*Job, string) *Answer) error {
	debug.SetMemoryLimit(maxMemory * 3 / 4) // collect garbage harder before giving up
	if _, err := io.WriteString(out, hello); err != nil {
		return err
	}
	type message struct {
		job    Job
		source []byte
		err    error
	}
	jobs := make(chan message)
	go func() {
		for {
			var m message
			m.source, m.err = receive(in, &m.job, maxJob)
			if m.err != nil {
				// Whoever wanted the answer is gone, also if we are in the middle of the work.
				if errors.Is(m.err, io.EOF) {
					os.Exit(0)
				}
				os.Exit(1)
			}
			jobs <- m
		}
	}()
	for m := range jobs {
		late := time.AfterFunc(m.job.Time+time.Second, func() { os.Exit(1) })
		done := make(chan struct{})
		go watchMemory(done)
		source, percent := string(m.source), 100
		switch {
		case m.job.PDF:
			percent = 25 // loading the parser and a long file make much garbage
		case m.job.need(source) <= ordinary:
			percent = 300 // the garbage of an ordinary page fits into what we count for it
		}
		debug.SetGCPercent(percent)
		answer := work(&m.job, source)
		if m.job.PDF {
			debug.FreeOSMemory() // the process stays for the next one
		}
		close(done)
		if err := send(out, answer, ""); err != nil {
			return err
		}
		late.Stop()
	}
	return nil
}

// watchMemory ends the process when it takes too much. The work cannot see that by itself.
func watchMemory(done chan struct{}) {
	sample := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	for {
		select {
		case <-time.After(10 * time.Millisecond):
		case <-done:
			return
		}
		metrics.Read(sample)
		if sample[0].Value.Uint64()-sample[1].Value.Uint64() > maxMemory {
			os.Exit(memoryExit)
		}
	}
}

// send writes a message: two lengths, a value as JSON and a text as it is.
func send(w io.Writer, value any, text string) error {
	var message bytes.Buffer
	message.Write(make([]byte, 8))
	e := json.NewEncoder(&message)
	e.SetEscapeHTML(false) // it makes a page much longer
	if err := e.Encode(value); err != nil {
		return err
	}
	binary.BigEndian.PutUint32(message.Bytes(), uint32(message.Len()-8))
	binary.BigEndian.PutUint32(message.Bytes()[4:], uint32(len(text)))
	if _, err := message.WriteTo(w); err != nil {
		return err
	}
	_, err := io.WriteString(w, text)
	return err
}

var errTooLong = errors.New("the message is too long")

func receive(r io.Reader, value any, limit int64) (text []byte, err error) {
	var lengths [8]byte
	if _, err := io.ReadFull(r, lengths[:]); err != nil {
		return nil, err
	}
	first, second := int64(binary.BigEndian.Uint32(lengths[:])), int64(binary.BigEndian.Uint32(lengths[4:]))
	if first+second > limit {
		return nil, errTooLong
	}
	raw := make([]byte, first+second)
	if _, err := io.ReadFull(r, raw); err != nil {
		return nil, io.ErrUnexpectedEOF
	}
	// Numbers stay as the page wrote them.
	return raw[first:], unmarshal(raw[:first], value)
}
