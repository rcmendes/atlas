package domain

// ProductArea is one business area documented by a Knowledge repository under docs/product/areas.
type ProductArea struct {
	Name   string `json:"name"`
	Source Source `json:"source"`
}
