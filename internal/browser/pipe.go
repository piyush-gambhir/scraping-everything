package browser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

// maxMessage bounds one message from a browser, besides the page that we ask for. A page decides how
// long the messages about its requests are.
const maxMessage = 8 << 20

var errGone = errors.New("the browser went away")

// pipe speaks the DevTools protocol over the two pipes that --remote-debugging-pipe uses. Unlike a
// port, nobody else on the machine can reach it, and the browser exits when we do.
type pipe struct {
	mu      sync.Mutex
	lastID  int64
	waiting map[int64]chan message
	onEvent func(session, method string, params json.RawMessage)
	queue   [][]byte
	wake    chan struct{}
	done    chan struct{}
	stop    sync.Once
	// limit is the longest message to accept. After a longer one the browser is given up.
	limit atomic.Int64
}

type message struct {
	ID        int64           `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func newPipe(r io.Reader, w io.Writer) *pipe {
	p := &pipe{waiting: map[int64]chan message{}, wake: make(chan struct{}, 1), done: make(chan struct{})}
	p.limit.Store(maxMessage)
	go p.readAll(r)
	go p.writeAll(w)
	return p
}

func (p *pipe) close() { p.stop.Do(func() { close(p.done) }) }

func (p *pipe) readAll(r io.Reader) {
	defer p.close()
	br := bufio.NewReaderSize(r, 64<<10)
	for {
		var raw []byte
		for {
			part, err := br.ReadSlice(0)
			raw = append(raw, part...)
			if err == nil {
				break
			}
			if !errors.Is(err, bufio.ErrBufferFull) || int64(len(raw)) > p.limit.Load() {
				return
			}
		}
		var m message
		if json.Unmarshal(raw[:len(raw)-1], &m) != nil {
			return
		}
		p.mu.Lock()
		reply, onEvent := p.waiting[m.ID], p.onEvent
		delete(p.waiting, m.ID)
		p.mu.Unlock()
		switch {
		case reply != nil:
			reply <- m
		case m.Method != "" && onEvent != nil:
			onEvent(m.SessionID, m.Method, m.Params)
		}
	}
}

func (p *pipe) writeAll(w io.Writer) {
	defer p.close()
	for {
		p.mu.Lock()
		queue := p.queue
		p.queue = nil
		p.mu.Unlock()
		for _, raw := range queue {
			if _, err := w.Write(raw); err != nil {
				return
			}
		}
		select {
		case <-p.wake:
		case <-p.done:
			return
		}
	}
}

// send queues a command. It never blocks, so event handlers may use it. A nil reply means that
// nobody waits for the answer.
func (p *pipe) send(session, method string, params any, reply chan message) int64 {
	raw, err := json.Marshal(params)
	if err != nil {
		panic(err) // parameters are our own literals
	}
	p.mu.Lock()
	p.lastID++
	id := p.lastID
	if reply != nil {
		p.waiting[id] = reply
	}
	raw, _ = json.Marshal(message{ID: id, SessionID: session, Method: method, Params: raw})
	p.queue = append(p.queue, append(raw, 0))
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return id
}

// call sends a command and waits for its answer. result may be nil.
func (p *pipe) call(ctx context.Context, session, method string, params, result any) error {
	reply := make(chan message, 1)
	id := p.send(session, method, params, reply)
	select {
	case m := <-reply:
		if m.Error != nil {
			return fmt.Errorf("%s: %s", method, m.Error.Message)
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(m.Result, result)
	case <-p.done:
		return errGone
	case <-ctx.Done():
		p.mu.Lock()
		delete(p.waiting, id)
		p.mu.Unlock()
		return context.Cause(ctx)
	}
}
