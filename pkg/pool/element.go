package pool

import (
	"context"
	"time"

	"functiond/pkg/telemetry"
	"functiond/pkg/utils"
)

type Element[V Stopable] struct {
	name     string
	val      V
	refCount int
	touched  int64
	stopErr  error
}

func NewElement[V Stopable](v V) *Element[V] {
	return &Element[V]{
		name:     utils.RandStringN(16),
		val:      v,
		refCount: 0,
		touched:  time.Now().UnixMilli(),
	}
}

func NewElementFromFactory[V Stopable](ctx context.Context, v PoolFactory[V]) (*Element[V], error) {
	ctx, span := telemetry.CreateChildSpan(ctx, "element.new_element_from_factory")
	defer span.End()

	name := utils.RandStringN(16)
	e, err := v.Create(ctx, name)
	if err != nil {
		return nil, err
	}
	return &Element[V]{
		name:     name,
		val:      e,
		refCount: 0,
		touched:  time.Now().UnixMilli(),
	}, nil
}

func (r *Element[V]) Touch() {
	r.touched = time.Now().UnixMilli()
}
