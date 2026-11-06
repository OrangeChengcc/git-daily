package search

type Response struct {
	Query           string `json:"query"`
	Projects        []Hit  `json:"projects"`
	Mode            string `json:"mode"`
	Degraded        bool   `json:"degraded"`
	IndexedProjects int64  `json:"indexedProjects"`
}

type InspirationsResponse struct {
	Items []Inspiration `json:"items"`
}
