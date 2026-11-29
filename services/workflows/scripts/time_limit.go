package scripts

import (
	"context"
	"errors"
	"strconv"

	"github.com/3thanHead/consultancy/services/workflows/internal/adapter"
)

func init() {
	add("time-limit", Script{
		Description: "Fails unless seconds is at most limit.",
		Inputs: map[string]adapter.Input{
			"seconds": {Description: "How long something took, in seconds.", Required: true},
			"limit":   {Description: "The most it may take, in seconds.", Required: true},
		},
		Outputs: []string{"seconds"},
		Run: func(_ context.Context, in map[string]string) (map[string]string, error) {
			took, err := strconv.ParseFloat(in["seconds"], 64)
			if err != nil || took < 0 {
				return nil, errors.New("seconds isn't a number of seconds")
			}
			limit, err := strconv.ParseFloat(in["limit"], 64)
			if err != nil || limit < 0 {
				return nil, errors.New("limit isn't a number of seconds")
			}
			if took > limit {
				return nil, errors.New("it took longer than the limit")
			}
			return map[string]string{"seconds": strconv.FormatFloat(took, 'f', 3, 64)}, nil
		},
	})
}
