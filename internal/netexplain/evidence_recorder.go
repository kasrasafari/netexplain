package netexplain

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

type evidenceSession struct {
	id        uint64
	plan      evidencePlan
	state     string
	started   time.Time
	ended     *time.Time
	rounds    []evidenceRound
	incidents []evidenceIncident
	marks     []time.Time
	cancel    context.CancelFunc
}

type evidenceView struct {
	ID        uint64             `json:"id"`
	Plan      evidencePlan       `json:"plan"`
	State     string             `json:"state"`
	Started   time.Time          `json:"started_at"`
	Ended     *time.Time         `json:"ended_at,omitempty"`
	Count     int                `json:"count"`
	From      int                `json:"from"`
	Rounds    []evidenceRound    `json:"rounds"`
	Incidents []evidenceIncident `json:"incidents"`
	Marks     []time.Time        `json:"marks"`
}

type evidenceRecorder struct {
	mu       sync.Mutex
	parent   context.Context
	busy     chan struct{}
	sample   func(context.Context, evidencePlan) evidenceRound
	interval time.Duration
	admit    func() bool // only under busy
	finished func()      // only under busy
	current  *evidenceSession
	nextID   uint64
}

func (s *evidenceSession) view(from int) evidenceView {
	return evidenceView{
		ID: s.id, Plan: s.plan, State: s.state, Started: s.started, Ended: s.ended,
		Count: len(s.rounds), From: from, Rounds: slices.Clone(s.rounds[from:]),
		Incidents: slices.Clone(s.incidents), Marks: slices.Clone(s.marks),
	}
}

func (r *evidenceRecorder) start(p evidencePlan) (evidenceView, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.parent.Err() != nil {
		return evidenceView{}, http.StatusServiceUnavailable
	}
	select {
	case r.busy <- struct{}{}:
	default:
		return evidenceView{}, http.StatusConflict
	}
	if !r.admit() {
		<-r.busy
		return evidenceView{}, http.StatusTooManyRequests
	}
	ctx, cancel := context.WithTimeout(r.parent, p.budget)
	r.nextID++
	s := &evidenceSession{id: r.nextID, plan: p, state: "running", started: time.Now().UTC(), cancel: cancel}
	r.current = s
	view := s.view(0)
	go r.run(ctx, s)
	return view, http.StatusOK
}

func (r *evidenceRecorder) run(ctx context.Context, s *evidenceSession) {
	defer s.cancel()
	var baseline evidenceBaseline
	for i := 0; i < s.plan.maxRounds && ctx.Err() == nil; i++ {
		round := r.sample(ctx, s.plan)
		if ctx.Err() != nil {
			break // partial/canceled rounds do not become evidence
		}
		baseline.classify(&round)
		r.mu.Lock()
		var previous *evidenceRound
		if n := len(s.rounds); n > 0 {
			previous = &s.rounds[n-1]
		}
		s.incidents = appendEvidenceIncident(s.incidents, round, previous)
		s.rounds = append(s.rounds, round)
		r.mu.Unlock()
		if i+1 == s.plan.maxRounds {
			break
		}
		timer := time.NewTimer(r.interval)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	r.mu.Lock()
	if s.state == "stopping" || r.parent.Err() != nil {
		s.state = "stopped"
	} else {
		s.state = "finished"
	}
	ended := time.Now().UTC()
	s.ended = &ended
	// Release the shared admission lock before exposing a terminal state.
	r.finished()
	<-r.busy
	r.mu.Unlock()
}

func (r *evidenceRecorder) control(command string, id uint64, from int) (evidenceView, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.current
	if s == nil {
		return evidenceView{}, http.StatusNotFound
	}
	if id != s.id && !(command == "status" && id == 0) {
		return evidenceView{}, http.StatusConflict
	}
	if from < 0 || from > len(s.rounds) {
		return evidenceView{}, http.StatusBadRequest
	}
	switch command {
	case "status":
		return s.view(from), http.StatusOK
	case "stop":
		if s.state == "running" {
			s.state = "stopping"
			s.cancel()
		}
	case "mark":
		if s.state != "running" {
			return evidenceView{}, http.StatusConflict
		}
		if len(s.marks) >= 100 {
			return evidenceView{}, http.StatusTooManyRequests
		}
		s.marks = append(s.marks, time.Now().UTC())
	case "clear":
		if s.state == "running" || s.state == "stopping" {
			return evidenceView{}, http.StatusConflict
		}
		r.current = nil
		return evidenceView{}, http.StatusOK
	default:
		return evidenceView{}, http.StatusBadRequest
	}
	return s.view(len(s.rounds)), http.StatusOK
}

func (r *evidenceRecorder) serve(w http.ResponseWriter, req *http.Request) {
	var args []string
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 9216))
	if err := decoder.Decode(&args); err != nil || len(args) < 2 || len(args) > 4 || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid recorder request", http.StatusBadRequest)
		return
	}
	var view evidenceView
	var code int
	if args[0] == "start" && len(args) == 4 {
		p, err := parseEvidencePlan(args[1], args[2], args[3])
		if err != nil {
			http.Error(w, "Invalid endpoints or duration", http.StatusBadRequest)
			return
		}
		view, code = r.start(p)
	} else if (args[0] == "status" && len(args) == 3) || (len(args) == 2 && (args[0] == "stop" || args[0] == "mark" || args[0] == "clear")) {
		id, err := strconv.ParseUint(args[1], 10, 64)
		from := 0
		if len(args) == 3 && err == nil {
			from, err = strconv.Atoi(args[2])
		}
		if err != nil {
			http.Error(w, "Invalid recorder cursor", http.StatusBadRequest)
			return
		}
		view, code = r.control(args[0], id, from)
	} else {
		http.Error(w, "Invalid recorder command", http.StatusBadRequest)
		return
	}
	if code != http.StatusOK {
		http.Error(w, http.StatusText(code), code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(view); err != nil {
		return // client disconnected; the explicitly started session remains bounded
	}
}
