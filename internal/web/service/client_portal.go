package service

import (
	"errors"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// Run after merging a partial update. Omitted reverse has its stored value by then,
// while nil forwardedPorts still means the field will not be written.
func portalClientFieldError(current *model.ClientRecord, incoming model.Client) error {
	if current == nil {
		current = &model.ClientRecord{}
	}
	if incoming.ForwardedPorts != nil && strings.TrimSpace(*incoming.ForwardedPorts) != strings.TrimSpace(current.ForwardedPorts) {
		return errors.New("portal tokens cannot change forwardedPorts")
	}
	var before, after string
	if stored := current.ToClient().Reverse; stored != nil {
		before = stored.Tag
	}
	if incoming.Reverse != nil {
		after = incoming.Reverse.Tag
	}
	if before != after {
		return errors.New("portal tokens cannot change reverse")
	}
	return nil
}
