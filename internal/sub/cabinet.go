package sub

import (
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// GetCabinetSubs keeps traffic visible without letting the signed-in browser
// bypass the subscription's device limit.
func (s *SubService) GetCabinetSubs(subID, host string) ([]string, xray.ClientTraffic, error) {
	var clients service.ClientService
	access, err := clients.ConfigAccessWithoutDevice(subID)
	if err != nil {
		return nil, xray.ClientTraffic{}, err
	}
	req := s.ForRequest(host)
	switch access {
	case service.SubConfigsNone:
		req.linkFilter = &subLinkFilter{allowInbound: func(*model.Inbound) bool { return false }}
	case service.SubConfigsHandImport:
		req.linkFilter = handImportLinkFilter()
	}
	raw, _, _, traffic, err := req.getSubs(subID)
	if err != nil || raw == nil {
		return nil, traffic, err
	}

	// Recheck after rendering, as the sub page does, in case the limit changed.
	final, err := clients.ConfigAccessWithoutDevice(subID)
	if err != nil {
		return nil, traffic, err
	}
	links := make([]string, 0, len(raw))
	if final == service.SubConfigsNone || (final == service.SubConfigsHandImport && access != final) {
		return links, traffic, nil
	}
	for _, link := range raw {
		links = append(links, splitLinkLines(link)...)
	}
	return links, traffic, nil
}
