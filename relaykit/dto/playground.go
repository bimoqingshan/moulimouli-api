package dto

type PlayGroundRequest struct {
	Model           string `json:"model,omitempty"`
	Group           string `json:"group,omitempty"`
	RoutingStrategy string `json:"routing_strategy,omitempty"`
}
