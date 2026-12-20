package search

import (
	"context"
	"testing"
)

func TestStaticRecordsQueries(t *testing.T) {
	s := &Static{Result: Result{Answer: "Acme"}}
	res, err := s.Search(context.Background(), "plumbers")
	if err != nil || res.Answer != "Acme" || len(s.Queries()) != 1 || s.Queries()[0] != "plumbers" {
		t.Errorf("got %+v, %v, queries %q", res, err, s.Queries())
	}
}
