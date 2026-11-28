package server

import "encoding/json"

type StopServerError struct {
	StopServerError error `json:",omitempty"`
}

func (e *StopServerError) String() string {
	b, _ := json.Marshal(e)
	return string(b)
}

func (e *StopServerError) Error() string {
	return e.String()
}
