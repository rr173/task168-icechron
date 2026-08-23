package ordering

import (
	"testing"
	"task168-icechron/internal/model"
)

func TestBug07_SingleAdjacentInversionIsReported(t *testing.T) {
	bs := []*model.Boundary{
		{ID: "a", Interval: model.Interval{Min: 0, Max: 10}},
		{ID: "b", Interval: model.Interval{Min: 5, Max: 6}},
	}
	if err := Validate(bs); err == nil { t.Fatal("single adjacent inversion was ignored") }
	if len(FindInversions(bs)) == 0 { t.Fatal("API inversion report was empty") }
}
