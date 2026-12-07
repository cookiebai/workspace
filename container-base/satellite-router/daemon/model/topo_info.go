package model

type LinkInfo struct {
	Interface string `json:"-"`
	V6Addr    string `json:"IPV6"`
}

type EndInfo struct {
	InstanceID string `json:"instance_id"`
	Type       string `json:"type"`
}

type TopoInfo struct {
	InstanceID string               `json:"instance_id"`
	LinkInfos  map[string]*LinkInfo `json:"link_infos"`
	EndInfos   map[string]*EndInfo  `json:"end_infos"`
}
