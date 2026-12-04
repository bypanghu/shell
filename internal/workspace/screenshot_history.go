package workspace

import (
	"image"
	"slices"
)

// A revision contains the crop and the annotations in paint order. Revisions
// share unchanged annotations; their geometry and point slices are immutable.
// The document retains derived blur pixels only for the current revision.
type shotRevision struct {
	bounds image.Rectangle
	layers []*shotEdit
}

type shotDocument struct {
	original *image.RGBA
	history  []shotRevision
	cursor   int
	nextID   int
	blurs    map[int]shotBlurPatch
}

func (s shotDocument) current() shotRevision {
	if s.cursor == 0 {
		return shotRevision{bounds: s.original.Bounds()}
	}
	return s.history[s.cursor-1]
}

func (s shotDocument) bounds() image.Rectangle { return s.current().bounds }

func (s shotDocument) commit(m shotEdit) shotDocument {
	next := s.current()
	switch {
	case m.tool == shotCrop:
		next.bounds = m.rect()
	case m.id == 0:
		s.nextID++
		m.id = s.nextID
		next.layers = append(slices.Clone(next.layers), &m)
	default:
		i := next.annotationIndex(m.id)
		if i < 0 {
			return s
		}
		next.layers = slices.Clone(next.layers)
		next.layers[i] = &m
	}
	return s.record(next)
}

func (s shotDocument) remove(id int) shotDocument {
	next := s.current()
	i := next.annotationIndex(id)
	if i < 0 {
		return s
	}
	next.layers = slices.Delete(slices.Clone(next.layers), i, i+1)
	return s.record(next)
}

func (s shotDocument) record(next shotRevision) shotDocument {
	// The displayed revision stays readable while the replacement's blurs are
	// generated in a worker. Do not mutate its history or layer slice.
	s.history = append(slices.Clone(s.history[:s.cursor]), next)
	s.cursor++
	return s
}

func (r shotRevision) annotationIndex(id int) int {
	i, ok := slices.BinarySearchFunc(r.layers, id, func(m *shotEdit, id int) int { return m.id - id })
	if ok {
		return i
	}
	return -1
}

func (r shotRevision) annotation(id int) *shotEdit {
	if i := r.annotationIndex(id); i >= 0 {
		return r.layers[i]
	}
	return nil
}
