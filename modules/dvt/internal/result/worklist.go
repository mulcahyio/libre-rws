package result

// Directions of a DIMSE message (DVT-SRS-196).
const (
	DirOut = "out" // LibreDVT to the target
	DirIn  = "in"
)

// DIMSEInfo holds the facts of one DIMSE message (evidence-model.md §8).
type DIMSEInfo struct {
	MessageID      int    `json:"message_id"`
	Status         string `json:"status,omitempty"`
	ErrorComment   string `json:"error_comment,omitempty"`
	ErrorID        *int   `json:"error_id,omitempty"`
	SOPClassUID    string `json:"sop_class_uid,omitempty"`
	SOPInstanceUID string `json:"sop_instance_uid,omitempty"`
}

// Worklist is what a Modality Worklist query asked and got back. With
// Masked no item holds a value (DVT-SRS-192).
type Worklist struct {
	Keys    []WorklistKey  `json:"keys"`
	Profile string         `json:"profile,omitempty"` // source of the profile's return keys (DVT-SRS-207)
	Masked  bool           `json:"masked"`
	Items   []WorklistItem `json:"items"`
}

// WorklistKey is one matching key that was sent.
type WorklistKey struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// WorklistItem is one returned item.
type WorklistItem struct {
	Index      int                 `json:"index"`
	Attributes []WorklistAttribute `json:"attributes,omitempty"` // none when the identifier was not readable
}

// WorklistAttribute is one requested return key of an item.
type WorklistAttribute struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
	Empty   bool   `json:"empty"`
	Matched *bool  `json:"matched,omitempty"` // only for keys that were sent
	Value   string `json:"value,omitempty"`   // lab targets only
}

// WorkflowStatement is the sentence every report shows with workflow
// results (DVT-SRS-198).
const WorkflowStatement = "These results are what the target answered in this run. They are not proof of IHE conformance."

// holdsValue reports whether any item holds a returned value.
func (w *Worklist) holdsValue() bool {
	for _, it := range w.Items {
		for _, a := range it.Attributes {
			if a.Value != "" {
				return true
			}
		}
	}
	return false
}
