package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/ru-dr/diaspore/internal/vtime"
)

// Duration is a length of virtual time, in microseconds like vtime.Time. In the file it is written
// with a unit, such as 120s, 50ms, or 1m30s.
type Duration vtime.Time

// Range is a span of virtual time to draw from, such as 1ms-50ms. A single duration such as 5s is a
// range from 5s to 5s.
type Range struct {
	Min, Max Duration
}

// ParseDuration reads a duration with a unit: h, m, s, ms, us (or µs), or ns. It must be a whole
// number of microseconds and not negative.
func ParseDuration(s string) (Duration, error) {
	d, err := time.ParseDuration(s)
	if err != nil || strings.TrimSpace(s) != s {
		return 0, fmt.Errorf("%q is not a duration; write a number and a unit with no space, like 120s, 50ms, or 1m30s", s)
	}
	if d < 0 {
		return 0, fmt.Errorf("%q is negative", s)
	}
	if d%time.Microsecond != 0 {
		return 0, fmt.Errorf("%q is finer than a microsecond, the smallest step of virtual time", s)
	}
	return Duration(d / time.Microsecond), nil
}

// ParseRange reads "min-max", such as 1ms-50ms, or a single duration.
func ParseRange(s string) (Range, error) {
	lo, hi, isRange := strings.Cut(s, "-")
	min, err := ParseDuration(lo)
	if err != nil {
		return Range{}, err
	}
	if !isRange {
		return Range{min, min}, nil
	}
	max, err := ParseDuration(hi)
	if err != nil {
		return Range{}, err
	}
	if max < min {
		return Range{}, fmt.Errorf("%q runs backwards; write the smaller duration first", s)
	}
	return Range{min, max}, nil
}

// String writes the duration so ParseDuration reads it back, such as 2m0s.
func (d Duration) String() string {
	return (time.Duration(d) * time.Microsecond).String()
}

// MarshalText writes the duration as String does, for the resolved config in a .pappus.
func (d Duration) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := ParseDuration(string(b))
	if err != nil {
		return err
	}
	*d = v
	return nil
}

// String writes the range so ParseRange reads it back.
func (r Range) String() string {
	if r.Min == r.Max {
		return r.Min.String()
	}
	return r.Min.String() + "-" + r.Max.String()
}

func (r Range) MarshalText() ([]byte, error) {
	return []byte(r.String()), nil
}

func (r *Range) UnmarshalText(b []byte) error {
	v, err := ParseRange(string(b))
	if err != nil {
		return err
	}
	*r = v
	return nil
}
