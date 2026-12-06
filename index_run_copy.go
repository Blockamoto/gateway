package main

import "slices"

// Copy the mutable parts of an in-memory run without encoding it while
// holding indexRunMu. Persistence and checksums still use the JSON schema.
func cloneIndexRunDocument(d indexRunDocument) indexRunDocument {
	d.Prepared = cloneRunRequest(d.Prepared)
	if d.Run == nil {
		return d
	}
	r := *d.Run
	d.Run = &r
	r.Request = cloneRunRequest(r.Request)
	r.ParcelDistrict = cloneRunValue(r.ParcelDistrict)
	r.SourceFactErrors = append([]indexRunSourceFactError(nil), r.SourceFactErrors...)
	r.Consumers = slices.Clone(r.Consumers)
	for i := range r.Consumers {
		p := &r.Consumers[i]
		p.Recipe = cloneRunValue(p.Recipe)
		p.ParcelDiscoveryHeight = cloneRunValue(p.ParcelDiscoveryHeight)
		p.ParcelValidatedHeight = cloneRunValue(p.ParcelValidatedHeight)
		p.MissingRanges = append([]heightInterval(nil), p.MissingRanges...)
		p.EffectiveFrom = cloneRunValue(p.EffectiveFrom)
		p.OriginHeight = cloneRunValue(p.OriginHeight)
		p.NextRequiredHeight = cloneRunValue(p.NextRequiredHeight)
		p.Source = cloneRunValue(p.Source)
		p.Dependencies = slices.Clone(p.Dependencies)
		p.StagedHeight = cloneRunValue(p.StagedHeight)
		p.LogicalBatchFrom = cloneRunValue(p.LogicalBatchFrom)
		p.LogicalBatchTo = cloneRunValue(p.LogicalBatchTo)
	}
	return d
}

func cloneRunValue[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneRunRequest(r indexRunRequest) indexRunRequest {
	r.In = cloneRunValue(r.In)
	r.Out = cloneRunValue(r.Out)
	r.Consumers = slices.Clone(r.Consumers)
	for i := range r.Consumers {
		c := &r.Consumers[i]
		c.Options = cloneRunValue(c.Options)
		for _, o := range []*indexRunOptions{&c.indexRunOptions, c.Options} {
			if o == nil {
				continue
			}
			o.RetainOutputValues = cloneRunValue(o.RetainOutputValues)
			o.RetainOutputScripts = cloneRunValue(o.RetainOutputScripts)
			o.ConventionalIDs = cloneRunValue(o.ConventionalIDs)
			o.RebuildSnapshot = cloneRunValue(o.RebuildSnapshot)
		}
	}
	return r
}
