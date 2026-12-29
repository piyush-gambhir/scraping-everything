package worker

import (
	"encoding/json"
	"net/url"
)

// The addresses travel as text. As it is, a url.URL holds the bytes behind "%E9", which JSON cannot.

type plainJob Job

type jobWithText struct {
	*plainJob
	Requested, URL string
}

// MarshalJSON writes the job for a worker.
func (job *Job) MarshalJSON() ([]byte, error) {
	return json.Marshal(jobWithText{(*plainJob)(job), job.Requested.String(), job.URL.String()})
}

// UnmarshalJSON reads what MarshalJSON has written.
func (job *Job) UnmarshalJSON(raw []byte) error {
	text := jobWithText{plainJob: (*plainJob)(job)}
	err := json.Unmarshal(raw, &text)
	if err == nil {
		job.Requested, err = url.Parse(text.Requested)
	}
	if err == nil {
		job.URL, err = url.Parse(text.URL)
	}
	return err
}
