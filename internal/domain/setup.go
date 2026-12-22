package domain

import (
	"fmt"
	"sort"

	"zenvosoft.com/fabric-inspection-app/internal/platform/fault"
	"zenvosoft.com/fabric-inspection-app/internal/platform/store"
)

// SaveSettings replaces the scoring scale for new deliveries.
func (s *Service) SaveSettings(actor string, in Scale) error {
	if in.Len1 <= 0 || in.Len2 <= in.Len1 || in.Len3 <= in.Len2 {
		return fault.Invalid("len2", "The three lengths must rise.")
	}
	return s.db.Update(func(tx *store.Tx) error {
		v, ok := s.settings.First(tx, nil)
		v.Scale = in
		var err error
		if ok {
			err = s.settings.Update(tx, &v)
		} else {
			err = s.settings.Insert(tx, &v)
		}
		if err != nil {
			return err
		}
		return s.audit.Add(tx, actor, "changed", "settings", v.ID, fmt.Sprintf("points per %s, lengths %g / %g / %g mm, hole %g mm", in.AreaUnit(), in.Len1, in.Len2, in.Len3, in.Hole))
	})
}

// LimitSets lists the sets of limits by name.
func (s *Service) LimitSets(activeOnly bool) ([]LimitSet, error) {
	var out []LimitSet
	err := s.db.View(func(tx *store.Tx) error {
		out = s.limits.List(tx, func(l LimitSet) bool { return l.Active || !activeOnly })
		return nil
	})
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, err
}

// LimitSetByID returns one set of limits.
func (s *Service) LimitSetByID(id int64) (LimitSet, error) {
	var l LimitSet
	err := s.db.View(func(tx *store.Tx) (err error) {
		l, err = s.limits.Get(tx, id)
		return err
	})
	return l, err
}

func (l Limits) text() string {
	return fmt.Sprintf("roll %g, delivery %g, sample %g %%, short %g %%, narrow %g cm", l.MaxRoll, l.MaxLot, l.SamplePct, l.ShortPct, l.NarrowCM)
}

// SaveLimitSet adds a set (id 0) or changes one. Existing deliveries keep the
// limits they were created with.
func (s *Service) SaveLimitSet(actor string, id int64, in LimitSet) error {
	return s.db.Update(func(tx *store.Tx) error {
		if _, dup := s.limits.First(tx, func(l LimitSet) bool { return code(l.Name) == code(in.Name) && l.ID != id }); dup {
			return fault.Invalid("name", "Limits with the name %s exist already.", in.Name)
		}
		action := "changed"
		if id == 0 {
			action, in.Active = "created", true
			if err := s.limits.Insert(tx, &in); err != nil {
				return err
			}
		} else {
			old, err := s.limits.Get(tx, id)
			if err != nil {
				return err
			}
			in.Meta = old.Meta
			if err := s.limits.Update(tx, &in); err != nil {
				return err
			}
		}
		return s.audit.Add(tx, actor, action, "limits", in.ID, in.Name+": "+in.text())
	})
}

// Types lists the defect types by name.
func (s *Service) Types(activeOnly bool) ([]DefectType, error) {
	var out []DefectType
	err := s.db.View(func(tx *store.Tx) error {
		out = s.types.List(tx, func(t DefectType) bool { return t.Active || !activeOnly })
		return nil
	})
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, err
}

// TypeByID returns one defect type.
func (s *Service) TypeByID(id int64) (DefectType, error) {
	var t DefectType
	err := s.db.View(func(tx *store.Tx) (err error) {
		t, err = s.types.Get(tx, id)
		return err
	})
	return t, err
}

// SaveType adds a defect type (id 0) or changes one. Whether it is a hole is
// fixed once it was used, because the points depend on it.
func (s *Service) SaveType(actor string, id int64, in DefectType) error {
	in.Code = code(in.Code)
	return s.db.Update(func(tx *store.Tx) error {
		if _, dup := s.types.First(tx, func(t DefectType) bool { return t.Code == in.Code && t.ID != id }); dup {
			return fault.Invalid("code", "Defect type %s exists already.", in.Code)
		}
		action := "changed"
		if id == 0 {
			action, in.Active = "created", true
			if err := s.types.Insert(tx, &in); err != nil {
				return err
			}
		} else {
			old, err := s.types.Get(tx, id)
			if err != nil {
				return err
			}
			if old.Hole != in.Hole && s.defects.Count(tx, func(d Defect) bool { return d.TypeID == id }) > 0 {
				return fault.Invalid("hole", "Defects of this type exist. Add a new type instead.")
			}
			in.Meta = old.Meta
			if err := s.types.Update(tx, &in); err != nil {
				return err
			}
		}
		return s.audit.Add(tx, actor, action, "defect type", in.ID, in.Code+" "+in.Name)
	})
}

// AddCommonTypes adds a starting list of defect types that are not there yet.
func (s *Service) AddCommonTypes(actor string) (int, error) {
	n := 0
	err := s.db.Update(func(tx *store.Tx) error {
		for _, t := range []DefectType{
			{Code: "HOLE", Name: "Hole", Hole: true}, {Code: "SLUB", Name: "Slub"}, {Code: "THICK", Name: "Thick yarn"}, {Code: "MISS", Name: "Missing yarn"},
			{Code: "DROP", Name: "Dropped stitch"}, {Code: "NEEDLE", Name: "Needle line"}, {Code: "KNOT", Name: "Knot"}, {Code: "STAIN", Name: "Stain"},
			{Code: "OIL", Name: "Oil spot"}, {Code: "CREASE", Name: "Crease mark"}, {Code: "DYE", Name: "Dye spot"}, {Code: "BAR", Name: "Barre or stripe"},
			{Code: "PRINT", Name: "Print fault"},
		} {
			if _, there := s.types.First(tx, func(x DefectType) bool { return x.Code == t.Code }); there {
				continue
			}
			t.Active = true
			if err := s.types.Insert(tx, &t); err != nil {
				return err
			}
			n++
		}
		if n == 0 {
			return fault.Invalid("", "The common types are all there.")
		}
		return s.audit.Add(tx, actor, "added common types", "defect type", 0, fmt.Sprintf("%d types", n))
	})
	return n, err
}
