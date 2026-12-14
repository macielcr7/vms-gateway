package pagination

type Pagination struct {
	Page    uint32
	PerPage uint32
	Sort    string
	Order   string
	Query   string
}

type Meta struct {
	Page        uint32
	PerPage     uint32
	Total       uint64
	UniqueUsers uint64
}
