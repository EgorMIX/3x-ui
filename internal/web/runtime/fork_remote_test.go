package runtime

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/mhsanaei/3x-ui/v3/internal/util/wirecodec"
	"github.com/mhsanaei/3x-ui/v3/internal/util/wirecodec/nodepb"
)

func TestRemoteUpdateOverridesSavedDevOnOlderNodes(t *testing.T) {
	for _, format := range []string{"form", "protobuf"} {
		t.Run(format, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if format == "protobuf" {
					data, err := io.ReadAll(req.Body)
					var body nodepb.UpdatePanelRequest
					if err != nil || proto.Unmarshal(data, &body) != nil || body.Dev == nil || *body.Dev {
						t.Error("an older protobuf node would follow its saved dev channel")
					}
					w.Header().Set("Content-Type", wirecodec.MediaTypeProtobuf)
					reply, err := proto.Marshal(&nodepb.Envelope{Success: true})
					if err != nil {
						t.Error(err)
					}
					_, _ = w.Write(reply)
					return
				}
				if req.PostFormValue("dev") != "false" {
					t.Error("an older form node would follow its saved dev channel")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"success":true}`))
			}))
			defer srv.Close()
			peer := NewRemote(nodeForPlainServer(t, srv, "verify", "tok"), nil)
			if format == "protobuf" {
				caps := http.Header{}
				caps.Set(wirecodec.CapsHeader, wirecodec.CapProtobuf)
				peer.recordCaps(caps)
			}
			if err := peer.UpdatePanel(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
